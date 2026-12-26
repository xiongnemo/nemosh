package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// tar's options: busybox's letters `ctxvzjJaOfCkmohTXp`, GNU's `-r`, `-u` and `-Z`, and the long forms,
// each of a letter but for those in tarOwnOptions, which tar_gnu.go reads.

// tarLongOptions are the long forms that stand for a letter.
const tarLongOptions = "list=t extract=x create=c directory=C file=f to-stdout=O no-same-owner=o " +
	"verbose=v keep-old=k dereference=h bzip2=j files-from=T exclude-from=X gzip=z " +
	"auto-compress=a touch=m xz=J get=x gunzip=z ungzip=z compress=Z uncompress=Z " +
	"preserve-permissions=p same-permissions=p keep-old-files=k append=r update=u"

// tarValued are the long forms that take a value.
func tarValued(name string) bool {
	switch name {
	case "directory", "file", "files-from", "exclude-from", "exclude", "strip-components",
		"sort", "format", "owner", "group", "mtime", "transform", "xform":
		return true
	}
	return false
}

// tarLongName is the long option that given names, whole or by a beginning no other shares, as
// getopt_long reads one: `--strip=1` is --strip-components.
func tarLongName(given string) (string, error) {
	names := slices.Clone(tarOwnOptions[:])
	for _, word := range strings.Fields(tarLongOptions) {
		name, _, _ := strings.Cut(word, "=")
		names = append(names, name)
	}
	return uniqueLongName(names, given)
}

// tarArguments turns the long options into letters, and takes up those that are not one.
func tarArguments(args []string, request *tarRequest) ([]string, error) {
	var words []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" || !strings.HasPrefix(arg, "--") {
			if words = append(words, arg); arg == "--" {
				return append(words, args[index+1:]...), nil
			}
			continue
		}
		given, value, valued := strings.Cut(arg[2:], "=")
		name, err := tarLongName(given)
		if err != nil {
			return nil, err
		}
		switch takesValue := tarValued(name); {
		case name == "":
			return nil, unknownLongOption(arg)
		case valued && !takesValue:
			return nil, optionTakesNoArgument(given)
		case takesValue && !valued:
			if index+1 >= len(args) {
				return nil, fmt.Errorf("option '%s' requires an argument", arg)
			}
			index++
			value, valued = args[index], true
		}
		if letter := longOptionNamed(tarLongOptions, name); letter != 0 {
			if words = append(words, "-"+string(letter)); valued {
				words = append(words, value)
			}
			continue
		}
		if err := request.own(name, value); err != nil {
			return nil, err
		}
	}
	return words, nil
}

// newTarRequest reads tar's arguments into what it was asked: the options, and the names --
// those -T FILE lists first, then the operands, as busybox gathers them -- with the patterns
// -X FILE lists beside --exclude's.
func newTarRequest(ctx context.Context, args []string, stdin io.Reader) (tarRequest, appletOptions, error) {
	request := tarRequest{selection: &tarSelection{}}
	words, err := tarArguments(tarOldStyle(args), &request)
	if err != nil {
		return request, appletOptions{}, err
	}
	options, operands, err := parseAppletOptions(ctx, words, "ctxvzjJZaOkmohpru", "fCTX")
	if err != nil {
		return request, options, err
	}
	request.toStdout = options.has('O')
	for _, letter := range options.order {
		if letter == 't' || letter == 'v' {
			request.verbose++
		}
	}
	request.gzip, request.bzip2, request.autoDetect = options.has('z'), options.has('j'), options.has('a')
	request.xz, request.lzw = options.has('J'), options.has('Z')
	if request.lzw && options.has('c') {
		return request, options, errors.New("-Z reads a .tar.Z and does not write one: -z, -j or -J compresses")
	}
	request.file, request.directory = options.value('f'), options.value('C')
	request.adding, request.updating = options.has('r') || options.has('u'), options.has('u')
	if err := request.dress.readTime(ProcessViewFromContext(ctx)); err != nil {
		return request, options, err
	}
	request.keepOld, request.keepTime, request.dereference = options.has('k'), !options.has('m'), options.has('h')
	for _, list := range options.all('T') {
		names, err := readNameList(ctx, list, stdin, request.nulNames)
		if err != nil {
			return request, options, err
		}
		request.operands = append(request.operands, names...)
	}
	for _, operand := range operands {
		request.operands = append(request.operands, tarName(operand))
	}
	for _, list := range options.all('X') {
		patterns, err := readNameList(ctx, list, stdin, false)
		if err != nil {
			return request, options, err
		}
		request.selection.reject = append(request.selection.reject, patterns...)
	}
	return request, options, nil
}

// readNameList is a -T or -X FILE's lines, each a name or a pattern; `-` is standard input. An
// empty line is a name too, one that is not there, as it is to busybox. Under --null a NUL ends each
// instead, as `find -print0` and `git ls-files -z` write them.
func readNameList(ctx context.Context, name string, stdin io.Reader, nul bool) ([]string, error) {
	file, err := OpenProcessOperand(ctx, ProcessViewFromContext(ctx), name, stdin)
	if err != nil {
		return nil, cannotOpen(name, err)
	}
	defer file.Close()
	text, err := io.ReadAll(file)
	if err != nil {
		return nil, operandFailure(name, err)
	}
	if len(text) == 0 {
		return nil, nil
	}
	ending, list := "\n", strings.ReplaceAll(string(text), "\r\n", "\n")
	if nul {
		ending, list = "\x00", string(text)
	}
	lines := strings.Split(strings.TrimSuffix(list, ending), ending)
	for index, line := range lines {
		lines[index] = tarName(line)
	}
	return lines, nil
}

// tarName is a name as busybox takes it from the command line or a list: a trailing slash taken
// off, unless the slash is all of it.
func tarName(name string) string {
	if len(name) > 1 && name[len(name)-1] == '/' {
		return name[:len(name)-1]
	}
	return name
}
