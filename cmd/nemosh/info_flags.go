package main

import (
	"fmt"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/version"
)

// infoFlag answers a question about the binary itself and exits, without
// reading a script, entering the REPL, or touching the terminal. Both spellings
// have to work on a machine where stdin is not a TTY, because a package manager
// asks them during install.
//
// Reported as (handled, error) rather than by returning a sentinel, so the
// caller keeps its ordinary dispatch when the argument is not one of these.
func (c command) infoFlag(argument string) (bool, error) {
	switch argument {
	case "--version":
		fmt.Fprintln(c.stdout, version.Describe())
		// A second line rather than a longer first one. The first is what the
		// release workflow and a package manager parse, and it must not grow a
		// field that depends on how the binary was produced. Absent entirely
		// when the build did not record who made it.
		if built := version.DescribeBuild(); built != "" {
			fmt.Fprintln(c.stdout, built)
		}
		return true, nil
	case "--list":
		// One name per line, sorted, no decoration: this output generates the
		// Scoop shims, so anything else on the line becomes a broken shim.
		for _, name := range applets.DefaultRegistry.Names() {
			fmt.Fprintln(c.stdout, name)
		}
		return true, nil
	case "--help":
		// Help was asked for, so it is output: stdout and status 0. A
		// diagnostic is the other thing, and goes to stderr with a non-zero
		// status. Conflating them makes `nemosh --help | less` show nothing.
		fmt.Fprint(c.stdout, helpText())
		return true, nil
	}
	return false, nil
}

// helpText describes the binary that exists rather than a shell in general. The
// applet count is read from the registry, so adding one cannot leave this
// quietly wrong.
func helpText() string {
	return fmt.Sprintf(`nemosh - a Windows-first, BusyBox-style POSIX shell and utility bundle

Usage: nemosh [OPTION]... -c COMMAND [NAME [ARG]...]
   or: nemosh [OPTION]... [-i] [-s [ARG]...]
   or: nemosh [OPTION]... SCRIPT [ARG]...
   or: nemosh APPLET [ARG]...
   or: APPLET [ARG]...          when invoked under an applet's name

Options:
  -c COMMAND    run COMMAND and exit; NAME becomes $0 and ARG... the positionals
  -i            run interactively even when stdin is not a terminal; with -c, read
                the rc file first and go on past an error, as a prompt does
  -s            read the script from standard input; ARG... are the positionals
  -l            login shell: read /etc/profile and $HOME/.profile first
  --login       the same as -l
  --rcfile FILE read FILE in place of $ENV when interactive (or --init-file)
  --norc        read no rc file when interactive
  --noprofile   read no profiles as a login shell
  -n            parse the script and report syntax errors without running it
  -aCeEfux      the "set" options of the same letters; +LETTER turns one off
  -o NAME       the "set -o" option NAME, such as pipefail; +o NAME turns it off
  -O NAME       the "shopt" option NAME, such as nullglob; +O NAME turns it off
  - or --       end the options
  --version     print the version and exit
  --list        print every bundled applet, one per line, and exit
  --migrate [--dry-run]
                move what an older nemosh kept elsewhere: completion specs
                from %%APPDATA%%\nemosh\completions to
                ~/.config/nemosh/completions, and history from
                ~/.local/state/nemosh, where the 1.5.2 and 1.5.3 nightlies
                kept it, back to ~/.nemosh_history; with --dry-run, say what
                would move and touch nothing. Refused while another nemosh is
                running
  --terminal-profile [--dry-run] [--remove] [--all-users] [--installer]
                give Windows Terminal a profile that starts this nemosh with
                -l, as a fragment in %%LOCALAPPDATA%%\Microsoft\Windows
                Terminal\Fragments, which every Terminal reads when it starts;
                settings.json is not touched. --dry-run prints it, --remove
                takes it away, and --all-users puts it in %%ProgramData%%. Run
                by hand it is your answer to the question a session in
                Windows Terminal without one asks once, kept in
                ~/.local/state/nemosh: yes, or no with --remove. --installer,
                as Scoop's install runs it, adds none where you said no or a
                profile of your own starts nemosh
  --help        print this and exit

Nemosh is a multicall binary: invoked under an applet's name, directly or
through a shim, it runs that applet instead of the shell. %d applets are
bundled; "nemosh --list" names them. Under the name sh or bash, or as
"nemosh bash", it is the shell by that name, which is what a command named
sh or bash runs, and a #!/bin/bash script; as bash it sets BASH_VERSION and
is in bash mode, following bash where bash and busybox part.

"NAME --help" describes an applet, and "help NAME" a builtin. An option an
applet does not implement is refused by
name rather than ignored, so a script asking for it fails instead of quietly
getting something else. docs/support-matrix.md records what each applet
accepts, measured against a built binary rather than claimed.

Environment:
  NEMOSH_DEBUG=path,exec,fd     trace resolution on the named channels
  NEMOSH_OVERRIDE_APPLETS       names the shell resolves as external commands
                                rather than applets, separated by spaces,
                                commas, or semicolons. Scoped to shell lookup:
                                "nemosh cat" and a cat shim stay unconditional
  NEMOSH_CTRL_C=program|kill    Ctrl-C leaves a program to handle it in a script
                                too, or ends it at the prompt too; by default a
                                program run from the prompt handles it
  NEMOSH_CTRL_H=word|backspace  what Ctrl+Backspace, which is ^H, deletes; a word
                                by default, a character in bash mode, as Git's
                                bash has it
  NEMOSH_SHELL_INTEGRATION=never|always
                                Windows Terminal's prompt and command marks, on
                                in Windows Terminal by default
  NEMOSH_PROMPT_SP=off          a prompt after a line a command left unfinished
                                starts where the cursor is, as in bash; by
                                default the line is ended with PROMPT_EOL_MARK,
                                a reversed %%, as zsh ends it
  NEMOSH_DEFAULTS=off           a session without Ubuntu's defaults: the aliases
                                ll, la, l, and ls and grep in colour, and
                                dircolors' LS_COLORS
  NEMOSH_COMPAT=bash            the nemosh name in bash mode, as "nemosh bash" is,
                                so a session can follow Git for Windows' bash
                                with no bash.exe of its own on PATH; sh is not
                                changed

Home page: https://github.com/xiongnemo/nemosh
`, len(applets.DefaultRegistry.Names()))
}
