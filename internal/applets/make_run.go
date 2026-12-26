package applets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// make's hands: the commands it runs, the files it looks at, and what it says; see make.go.

// runCommands runs a target's commands, each `sh -c` by itself as busybox's system() runs it.
// Before a command `@` is not to print it, `-` to go on when it fails, and `+` to run it even
// under -n; one with $(MAKE) in it is run then too, so -n reaches the makefiles below.
func (m *maker) runCommands(name *makeName, commands []makeCommand) (makeResult, error) {
	var result makeResult
	defer func() { m.command = nil }()
	for index := range commands {
		m.command = &commands[index]
		m.recursive = false
		text, err := m.expand(m.command.text, false)
		if err != nil {
			return result, err
		}
		silent, quiet := m.silent || name.silent || m.touching, false
		ignore, always := m.ignoring || name.ignore, false
		for text != "" && strings.IndexByte("@-+", text[0]) >= 0 {
			quiet = quiet || text[0] == '@'
			ignore = ignore || text[0] == '-'
			always = always || text[0] == '+'
			text = strings.TrimLeft(text[1:], " \t")
		}
		runs := always || !m.touching && (!m.dryRun || m.including || m.recursive)
		switch {
		case always:
			silent = quiet || name.silent
		case !runs:
			silent = m.touching
		default:
			silent = silent || quiet
		}
		if !silent && text != "" {
			fmt.Fprintln(m.stdout, text)
		}
		if m.question && !always {
			result = makeResult{failed: true, did: true}
			continue
		}
		if runs && text != "" {
			stop, err := m.runCommand(name, text, ignore)
			if err != nil {
				return result, err
			}
			if stop {
				result.failed = true
				break
			}
		}
		if runs || m.dryRun {
			result.did = true
		}
	}
	if m.touching && !name.phony && !result.did {
		m.touch(name)
		result.did = true
	}
	return result, nil
}

// runCommand runs one, answering whether -k has the target given up on because it failed.
func (m *maker) runCommand(name *makeName, text string, ignore bool) (bool, error) {
	if m.posix && !ignore {
		text = "set -e;" + text
	}
	before := name.time
	err := m.shell(text, m.stdin, m.stdout)
	if stopped := m.ctx.Err(); stopped != nil {
		m.removeUnfinished(name, before)
		return false, stopped
	}
	status := 0
	if err != nil {
		code, carried := StatusCode(err)
		if !carried {
			return false, m.failf("couldn't execute '%s': %v", text, err)
		}
		status = code
	}
	if status == 0 || ignore {
		return false, nil
	}
	if m.including {
		// Of a makefile to be included: not made, and what include says of that is enough.
		m.warnf("failed to build '%s'", name.name)
		return false, nil
	}
	if !m.question || status == 127 {
		m.diagnose("failed to build '%s' exit %d", name.name, status)
	}
	if m.goingOn {
		return true, nil
	}
	return false, ExitStatus(2)
}

// removeUnfinished takes away a target whose command was stopped part of the way through writing
// it, which would be newer than all it is made from and never made again. Only one written since
// it was looked at, and not one .PRECIOUS names.
func (m *maker) removeUnfinished(name *makeName, before makeTime) {
	if m.precious || name.precious || name.phony {
		return
	}
	if m.look(name); !name.time.exists() || name.time == before {
		return
	}
	if native, err := m.resolve(name.name); err == nil && os.Remove(native) == nil {
		m.diagnose("'%s' removed", name.name)
	}
}

// shell runs text with sh -c where the makefile is, in the environment make was given and what
// it adds to that.
func (m *maker) shell(text string, stdin io.Reader, stdout io.Writer) error {
	items := m.view.Environ()
	for name, value := range m.environ {
		items = append(items, name+"="+value)
	}
	ctx := WithProcessView(m.ctx, newStaticProcessView(m.view, items))
	if m.directory != "" {
		native, err := m.resolve(".")
		if err != nil {
			return err
		}
		ctx = WithLaunchDirectory(ctx, native)
	}
	shell, found := programFor(ctx, "sh")
	if !found {
		return errors.New("no shell to run it with")
	}
	return shell.Run(ctx, []string{"-c", text}, stdin, stdout, m.stderr)
}

// commandOutput is what `!=` defines a macro as: a command's output, its last newline gone and
// the others blanks.
func (m *maker) commandOutput(text string) (string, error) {
	var out bytes.Buffer
	if err := m.shell(text, m.stdin, &out); err != nil {
		if _, carried := StatusCode(err); !carried || m.ctx.Err() != nil {
			return "", err
		}
	}
	value := strings.ReplaceAll(out.String(), "\r\n", "\n")
	if m.posix {
		value = strings.TrimLeft(value, " \t\n\v\f\r")
	}
	return strings.ReplaceAll(strings.TrimSuffix(value, "\n"), "\n", " "), nil
}

// touch is -t: the target's file is given the time now, and made if it is not there.
func (m *maker) touch(name *makeName) {
	if m.dryRun || !m.silent {
		fmt.Fprintf(m.stdout, "touch %s\n", name.name)
	}
	if m.dryRun {
		return
	}
	native, err := m.resolve(name.name)
	if err == nil {
		now := time.Now()
		err = os.Chtimes(native, now, now)
	}
	if errors.Is(err, fs.ErrNotExist) {
		var file *os.File
		if file, err = os.OpenFile(native, os.O_RDWR|os.O_CREATE, 0o666); err == nil {
			err = file.Close()
		}
	}
	if err != nil {
		m.warnf("touch %s failed", name.name)
	}
}

// resolve is where name is, from the directory -C went to.
func (m *maker) resolve(name string) (string, error) {
	if m.directory != "" && !filepath.IsAbs(name) && !strings.HasPrefix(name, "/") {
		name = strings.TrimSuffix(m.directory, "/") + "/" + name
	}
	return resolveHostPath(m.view, name)
}

func (m *maker) stat(name string) (os.FileInfo, error) {
	native, err := m.resolve(name)
	if err != nil {
		return nil, err
	}
	return os.Stat(native)
}

func (m *maker) readFile(name string) (string, error) {
	native, err := m.resolve(name)
	if err != nil {
		return "", err
	}
	input, err := OpenHostInput(native)
	if err != nil {
		return "", err
	}
	defer input.Close()
	data, err := io.ReadAll(contextReader{ctx: m.ctx, reader: input})
	return string(data), err
}

// look reads name's time off its file, or off the archive it is a member of.
func (m *maker) look(name *makeName) {
	name.time = makeTime{}
	archive, member, inArchive, err := m.splitArchive(name.name)
	if err != nil {
		return
	}
	if inArchive {
		name.time.sec = m.memberTime(archive, member)
		return
	}
	info, err := m.stat(archive)
	if err != nil {
		// A name Windows allows no file, `*.z`, is one that is not there, as busybox's stat has it.
		if causeText(err) != enoent {
			fmt.Fprintf(m.stderr, "%s: %v\n", m.name, cannotOpen(archive, err))
		}
		return
	}
	changed := info.ModTime()
	name.time = makeTime{changed.Unix(), int64(changed.Nanosecond())}
}

// memberTime is when an archive's member was last changed, or 0 for no such archive or member.
func (m *maker) memberTime(archive, member string) int64 {
	data, err := m.readFile(archive)
	if err != nil {
		return 0
	}
	reader := strings.NewReader(data)
	if readArMagic(reader) != nil {
		return 0
	}
	longNames := ""
	for {
		header, err := readArHeader(reader)
		if err != nil || header == nil {
			return 0
		}
		if header.name == "//" {
			body, err := readArBody(reader, *header)
			if err != nil {
				return 0
			}
			longNames = string(body)
			continue
		}
		if name, err := resolveArName(header.name, longNames); err == nil && name == member {
			return header.mtime
		}
		if skipArBody(reader, *header) != nil {
			return 0
		}
	}
}
