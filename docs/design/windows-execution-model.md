# Windows Execution Model

This document records initial Windows command lookup and process-launch decisions
for Nemosh. It is a design draft, not final implementation code.

## Goals

- Follow busybox-w32 behavior and implementation choices as the primary native
  Windows reference unless a subsystem explicitly chooses otherwise.
- Preserve Nemosh shell semantics while accepting necessary Windows execution
  boundaries.
- Avoid MSYS2-style argv rewriting for ordinary external program arguments.

## Command Lookup

Default lookup order should be BusyBox-style but configurable:

1. Shell functions and POSIX special builtins.
2. Regular shell builtins.
3. Bundled Nemosh applets.
4. External programs found through `PATH`.

Users must be able to override selected bundled applets with external programs,
similar in spirit to busybox-w32 `BB_OVERRIDE_APPLETS`. Nemosh spells it
`NEMOSH_OVERRIDE_APPLETS` and reproduces busybox's grammar
(`libbb/appletlib.c:296`) exactly:

| Value | Meaning |
| --- | --- |
| unset or empty | Bundled applets win, the default. |
| `-` | Every applet loses; only functions, builtins, and `PATH` remain. |
| `+` | An applet loses wherever an external program of that name exists. |
| a list | Names before the first `;` lose outright; names after it lose only where an external program of that name exists. |

List separators are space, comma, and semicolon — not tab — and a name matches
only when both of its ends land on a separator or the end of the value, so
`concat` in the list does not disable `cat`.

`make` is the one applet that loses to a program of its name without being asked
(`applets.YieldsToProgram`): what `PATH` has is GNU make, almost always, and so are most
makefiles, so a machine with GNU make keeps it and one without still has a make. busybox-w32
runs its own first, as it does every applet's. `pdpmake`, its other name for it, is always the
applet, and env, xargs, nohup and drop ask the same question the shell does.

Two deliberate differences from busybox:

- The value is read from the shell's own variable table, the way `PATH` already
  is, so a plain assignment takes effect. busybox has to read the process
  environment because `prefer_applet` lives in libbb rather than in ash, and ash
  mirrors the variable into the environment on export (`shell/ash.c:2976`) to
  bridge the gap — which means an unexported assignment silently does nothing
  there.
- The override is scoped to shell lookup. `nemosh <applet>` and applet-name
  shims stay unconditional, because a shim has no external counterpart to fall
  back to and would simply stop working. busybox routes even its multi-call
  entry through the check (`libbb/appletlib.c:279`).

An applet that loses is reported as absent, so lookup falls through to `PATH` on
its own and `command -v` keeps telling the truth about what would run. If
nothing on `PATH` answers, the shell reports the ordinary `not found`.

## Applet Dispatch And Distribution

Nemosh should ship as a BusyBox-style multi-call binary and support Scoop-first
Windows distribution. The busybox-w32 Scoop manifest downloads one `busybox.exe`,
creates a shim for `busybox`, runs `busybox --list`, and creates a shim for each
defined applet name. Nemosh should follow the same distribution shape unless a
future installer target requires hardlinks or symlinks.

Required invocation forms:

- `nemosh <applet> ...`
- applet-name shims such as `cat`, `ls`, and `grep` pointing to `nemosh.exe`
- shell standalone lookup preferring bundled applets unless overridden

### An applet never spawns a process

**Launching a process belongs to the shell runtime, and only to it.** Every production
`os/exec` import in the tree is under `internal/shell/runtime` -- `external.go`,
`external_batch.go`, `external_launch_windows.go`, `external_launch_other.go` -- because
that is where the Windows machinery lives: suffix search, `ComSpec` for batch files,
argument quoting, the long-path fallback, context cancellation, and the job scope a
background child is registered in. None of it is duplicated in `internal/applets`, and
none of it should be.

An applet that needs to run something **asks the shell for it**. `commandFor`
(`internal/applets/program_runner.go`) looks the name up in the registry first, as busybox-w32
prefers an applet, and otherwise asks the `applets.ProgramRunner` the runtime puts in the
context, which hands back an Applet whose Run launches the program through the machinery
above. env, xargs, `find -exec` and `-ok`, and awk's `system()`, `print | cmd` and `cmd |
getline` all go that way, so `xargs git add` and `"git log -1" | getline` run git.

That was a refusal until 2026-10-08 (e6bdf090): the name was looked up in the registry
alone and anything else was `not found`, whatever PATH held. The boundary held either way --
what changed is that the applet now asks the one launcher there is instead of having none.
Shell syntax in an awk command, `"a; b"` or `"x | y"`, was refused until 2026-12-27; it is now
handed to `sh` through the same runner, which runs this binary as sh, as busybox's popen and
system hand it to `sh -c` and busybox-w32 runs itself.

This was true long before it was written down, which is how it nearly got crossed: the
obvious way to give `awk` a `system()` is an `exec.Command` in the applet, and it would
work, and it would quietly put a second process launcher in the tree beside the one that
already handles every hard case. `TestApplets_doNotSpawnProcesses` enforces it now.

The rule is about *spawning*, not about `syscall`. Applets use `syscall` and
`golang.org/x/sys/windows` constantly for file metadata and process **inspection** --
`file_details_windows.go`, `id_windows.go`, `process_view.go` -- and that is reading, not
launching. The first draft of the guard banned those packages outright and immediately
reported eight files, correctly: it had banned the wrong thing.

## Windows Suffix Search

When a command name has no explicit executable suffix, Nemosh should follow the
busybox-w32 suffix order rather than arbitrary `PATHEXT` order:

```text
.com
.exe
.sh
.bat
.cmd
```

This makes command lookup deterministic across Windows machines while preserving
the main busybox-w32 behavior.

The suffix list alone is not the whole rule. busybox `add_win32_extension`
(`win32/mingw.c:2237`) tries the **bare name first** and appends suffixes only
when the name has neither an executable suffix nor a trailing dot — the dot
matters because Windows drops a trailing one when opening, so appending to it
would name a different file. A name like `notes.txt` is therefore still eligible
for `notes.txt.exe`, while `run.` is not.

Since Windows has no execute bit, a bare name is accepted when it carries an
executable suffix or when its first bytes say it is runnable (`win32/mingw.c:779`
with `has_exec_format` at `win32/mingw.c:487`). Nemosh implements the pragmatic
subset of that sniff — at least four bytes, then `#!` or `MZ`, with `.dll`
excluded by name — and deliberately does not walk the PE header. This is what
makes an extensionless shebang script findable at all.

As implemented: `internal/shell/runtime/external.go` and `external_format.go`.

## Batch Files

`.bat` and `.cmd` files are supported as external Windows commands by default.
They are not Nemosh scripts.

Execution should cross an explicit `cmd.exe`/`ComSpec` boundary, so batch file
syntax, variable expansion, quoting, and control operators are documented as cmd
semantics, not Nemosh semantics.

The boundary is spelled:

```text
"<ComSpec>" /d /s /c "<script> <arg> <arg>…"
```

`/d` suppresses AutoRun, and `/s` makes cmd strip exactly the outer quote pair
and take the remainder verbatim. `ComSpec` comes from the runtime environment
table, falling back to `%SystemRoot%\System32\cmd.exe`.

The script path and each argument are quoted **only when cmd's own parsing would
otherwise take them apart** — when the operand is empty, or contains a space, a
tab, or one of `& | < > ^ ( )`. An embedded `"` is doubled, which is cmd's
convention and not argv's `\"`.

Quoting unconditionally was the first implementation and it was wrong. `%1`
arrived as `"release"` rather than `release`, so `if "%1"=="release"` compared
`""release""` against `"release"` and never matched — and that comparison is the
commonest thing a batch file does with its arguments. cmd.exe puts quotes in
`%1` only when the caller typed them, and busybox holds the same line on the
CommandLineToArgvW side of its own boundary: `int quoted = !*arg;` and then only
a space or tab sets it (`win32/process.c:123-128`). The original coverage all
read `%~1`, whose whole purpose is to strip quotes, which is why it could not
have caught this; the cases that pin it now read `%1`.

The whole line is handed to Windows through `syscall.SysProcAttr.CmdLine` rather
than through `exec.Cmd.Args`, because Go's `syscall.EscapeArg` emits `\"` and cmd
does not understand that escape. Go's own documentation names this case
(`os/exec`: "Notable exceptions are msiexec.exe and cmd.exe (and thus, all batch
files), which have a different unquoting algorithm").

Note that this boundary is not what makes a batch file *launch* — `CreateProcess`
already routes `.bat`/`.cmd` through the command processor implicitly, and that
implicit path reports exit status correctly. What it fixes is argument fidelity:
measured against a batch that reports `%~1` and `%*`, the implicit path lets an
argument containing `&` split the command line (the injection shape of
CVE-2024-24576), leaks Go's `\"` into `%~1` verbatim, and leaves AutoRun in play.

busybox-w32 cannot be copied here: it never reads `%COMSPEC%` for launch, relying
instead on MSVCRT `spawnve`, which Go has no equivalent for.

Two operand shapes cannot be carried across this boundary at all and are refused
with a diagnostic and status 126, before anything runs:

- a line break, `\r` or `\n`, which cmd has no way to represent in one command;
- two or more `%`, because a `%NAME%` pair naming a *defined* variable expands
  and then splits across argv. A lone `%` is provably literal and passes through;
  whether a name is defined is not knowable from the operand alone, so the second
  `%` is the deterministic tripwire.

There is no behavior-corpus fixture for batch: the corpus executor replaces the
child environment wholesale (`internal/testutil/behavior/sandbox.go:42-47`), so a
fixture would have to hardcode `COMSPEC` for one machine. Coverage is in
`internal/shell/runtime/external_batch_windows_test.go` instead.

As implemented: `internal/shell/runtime/external_batch.go` and
`external_launch_windows.go`.

Nemosh may adjust the executable path / `argv[0]` at the Windows process-launch
boundary when required by Windows APIs. It must not perform general path
auto-conversion on ordinary argv elements.

## Shell Scripts

`.sh` files and shebang scripts are handled separately from batch files. A `.sh`
file executes through Nemosh, and a shebang script through the interpreter it
names.

Shebang handling should follow busybox-w32's pragmatic behavior: parse `#!`, map
Unix-style interpreter names such as `/bin/sh` through Nemosh's applet/interpreter
lookup where appropriate, and run `.sh` files without shebang through Nemosh by
default.

The grammar is `parse_interpreter` (`win32/process.c:66`), reproduced exactly:

- The first 99 bytes are the whole window (busybox's `interp->buf[100]` less the
  NUL). A first line that does not end inside it is not a shebang.
- At least four bytes, then a literal `#!`, then a `\n` within the window.
- The interpreter is the first `" \t\r\n"`-delimited token, and its basename must
  be non-empty.
- At most **one** option follows, taken as a single argument up to `\r` or the
  newline and trimmed; `#!/bin/sh -x -y` passes `-x -y` as one word, as on Linux.
- A `.sh` file (case-insensitive) with no usable shebang falls back to `/bin/sh`.

Mapping is `mingw_spawn_interpreter` (`win32/process.c:301`) with `unix_path`
(`win32/mingw.c:2569`). An interpreter whose dirname is `/bin`, `/usr/bin`,
`/sbin`, or `/usr/sbin` names the Unix world rather than the filesystem, so it is
answered without touching disk:

- `sh` or `nemosh` re-enters this binary against the script. POSIX says a script
  run as a command executes in a new shell, and since Windows has no `fork`, that
  is a child process — which is why ordinary `nemosh script.sh [args]` dispatch is
  a prerequisite for this whole section.
- Any other registered applet name is handed to this binary as that applet.

Anything else resolves through ordinary lookup: the path as written first, then,
for a Unix path, a `PATH` search by basename. argv is rebuilt busybox-style as
`[option?, absolute script path, arguments…]` with the caller's `argv[0]` dropped,
and a chain of interpreters gives up at the fifth (busybox's `++level > 4` ELOOP
guard), reported as status 126. An interpreter that cannot be found is 127.

`#!/usr/bin/env NAME` is read as `#!/usr/bin/NAME`: `sh` and `bash` are this shell, an
applet is the applet, and anything else is NAME on `PATH`, so `#!/usr/bin/env python3`
runs python3. That is
where busybox-w32's `env` finds the program it runs. Nemosh's `env` ran applets
only (`internal/applets/env.go`), so this shebang was handed to it and reported
`python3: not found` whatever `PATH` held. An option to `env`, or a NAME with more
words after it, still goes to `env`, which now runs a program too (see
`internal/applets/program_runner.go`), and so does a NAME found nowhere, which `env`
reports as before.

A bare `sh` or `bash` is this shell, whether it is a command, `sh -c ...` or `bash
build.sh`, or the interpreter `#!/bin/bash` and `#!/usr/bin/env bash` name: busybox-w32
has both names for its own shell, as applets, which run before `PATH` is asked. The
child is launched as `nemosh bash ARGS` (or `sh`), which the binary reads as that shell
reading ARGS, as busybox reads `busybox bash`; run as bash it sets `BASH_VERSION` and
`BASH_VERSINFO`, so a script's `exec bash "$0"` guard ends. Until 2026-11-20 a program on
`PATH` won, which on a machine with WSL was `System32\bash.exe`, running the script in
Linux. `NEMOSH_OVERRIDE_APPLETS=bash` puts `PATH` first again, and with nothing there the
name is still this shell. `command -v bash` names this binary, since it is what runs
(`internal/shell/runtime/shell_fallback.go`).

As implemented: `internal/shell/runtime/external_script.go`, with end-to-end
coverage in `tests/behavior/shell/windows/script-sh-dispatch.toml` and
`shebang-applet-interpreter.toml`.

Shell script input should follow busybox-w32's tolerant CRLF behavior:

- Accept both LF and CRLF in script files and parser input.
- Normalize CRLF pairs to LF before shell grammar processing.
- Remove `\r` only when it is part of a `\r\n` pair; preserve lone `\r` as data
  unless a more specific rule applies. Normalization runs exactly once, at the
  entry to parsing (`normalizeLineEndings`, `internal/shell/runtime/syntax_scan.go`),
  because `strings.ReplaceAll` is not idempotent over a run of carriage returns:
  `one\r\r\n` collapses to `one\r\n` on a first pass and loses the surviving `\r`
  on a second. Trimming a logical line uses the cutset `" \t\n"` rather than
  `strings.TrimSpace`, whose cutset would eat a leading or trailing lone `\r`.
  A trailing lone `\r` does end line-continuation detection in
  `syntax_continuation.go`, and that is correct — bash treats `\r` as an ordinary
  word character, so `echo a &&\r` is not a continued line there either.
- Do not enable global Windows text mode for all file and applet I/O. Applets
  remain byte-oriented by default and implement text behavior individually.

## Environment Variables

Nemosh should keep POSIX shell variable semantics inside the shell and apply
Windows-specific normalization only at import/export boundaries.

Shell variable namespace:

- Case-sensitive.
- `foo`, `FOO`, and `Foo` are distinct shell variables.
- `export` marks the exact shell variable name; it does not merge names that
  differ only by case.

Initial Windows environment import:

- Follow busybox-w32's spirit by canonicalizing normal Windows environment names
  into shell-friendly spellings, especially mixed-case names such as `Path`,
  `ComSpec`, and `ProgramData`.
- Prefer canonical exported spellings for known Windows variables such as
  `PATH`, `COMSPEC`, `SYSTEMROOT`, `WINDIR`, `TEMP`, `TMP`, `USERPROFILE`,
  `APPDATA`, `LOCALAPPDATA`, `PROGRAMDATA`, and `PATHEXT`.
- `TMPDIR` may fall back to `TMP` then `TEMP`; `HOME` may fall back to the user's
  Windows profile/home mapping.

Child process environment construction:

- Build a Windows environment block with case-insensitive deduplication.
- Known canonical Windows names win over non-canonical spellings.
- For unknown names that collide only by case, use deterministic last
  assignment/export wins behavior.
- Do not warn by default for case collisions; reserve diagnostics for strict or
  debug modes.

Nemosh bundled applets should use the shell environment view when invoked
in-process. External native programs receive the Windows-deduplicated child
environment block.

`PATH` on Windows should use semicolon-separated Windows syntax at the shell
boundary. Nemosh command lookup must understand `;` as the Windows `PATH`
separator instead of trying to use POSIX `:`, which conflicts with drive paths
such as `C:/...`.

A script written for Unix still writes `PATH=$dir:$PATH`, so an assignment to
`PATH`, `CDPATH` or `MANPATH` rewrites each `:` that separates directories into
`;`, as busybox-w32's `fix_pathvar` does (its `shell/ash.c`): a colon after a
single letter at the start of a directory is that drive's and stays, and every
other one becomes `;`. Lookup still splits on `;` alone, and a program the shell
starts is handed a list it can read. The rule is busybox-w32's to the letter, so
a one-letter directory first in a list reads as a drive there too:
`PATH=e:$PATH` keeps the colon after `e`. See `path_list.go`.

## Job Control And Signals

Native Windows v0 should follow the lightweight busybox-w32 direction. The
busybox-w32 ash source explicitly notes that job control does not work even
though the `jobs` builtin is available. Nemosh v0 should support asynchronous
commands and waiting without promising full POSIX terminal job control:

- Support `cmd &` for background process launch.
- Support `wait` for known child processes.
- Support a basic `jobs` view for shell-launched background jobs.
- Defer `fg`, `bg`, stopped jobs, foreground terminal process groups, and ConPTY
  integration to the interactive/PTY milestone.

Trap/signal support should be useful but honest on Windows:

- Implement `trap ... EXIT`.
- Map console Ctrl-C to shell-level `INT` for the current Nemosh foreground
  execution or `wait`, then create a fresh context for the next interactive entry.
- Go on Windows cannot direct `os.Interrupt` to one child or process group, and
  does not need to: the console sends Ctrl-C to every process on it, the program in
  the foreground with the shell. What the shell does with that program decides
  whether the program's own handling of it gets to run. busybox-w32 ends it, in a
  script and at `-ic` alike, measured on 2026-11-16 with FRP-6354
  (`cmd/nemosh/ctrlc_console_windows_test.go` runs both shells in a console of their
  own and presses Ctrl-C): a ping lost its statistics, and a nested cmd, pwsh or
  python at the prompt was closed with what it was running. So nemosh leaves a
  program run from the prompt to end by itself, as cmd and bash do, and waits for
  it; one run by a script is ended, as busybox ends it, so that Ctrl-C stops a
  script at once. `NEMOSH_CTRL_C=program` leaves it to the program everywhere and
  `NEMOSH_CTRL_C=kill` ends it everywhere. A program not attached to the console --
  a GUI one, which the Ctrl-C did not reach -- is ended whatever is set, as is one
  the shell stops for any other reason: `timeout`, a closed pipe, `kill`.
- An applet is a goroutine of the shell, not a process the console's Ctrl-C ends, and a
  goroutine waiting in a Windows call does not see its context end: Ctrl-C one second
  into `ls //192.0.2.30/share/x`, a share that never answers, gave the prompt back
  102.4 s later, where busybox-w32's came back in 17 ms. So what Ctrl-C ends -- the line
  at the prompt, a script's commands, each stage of a pipeline, an applet run directly
  -- runs on a goroutine pinned to its thread, and the context ending cancels the call
  that thread waits in, with `CancelSynchronousIo` (`internal/cancelio`), at once and
  again every 10 ms until the command returns. A pinned goroutine's wait on a channel
  costs 11.8 us where a free one's costs 0.46, so the shell lets its thread go while it
  waits for a pipeline's stages (`cancelio.Unpinned`), and a pinned read needs no
  watcher of its own (`cancelio.Covers`); a pipe's reads cost what they did. Traps run
  after, unpinned, and `tee -i`, which goes on through the interrupt, runs unpinned too.
  `NEMOSH_PIN=off` pins nothing.
- Windows `CTRL_BREAK_EVENT` can target an isolated process group. On the tested
  Windows/Go toolchain it reaches Go's `os.Interrupt` notification channel.
  Automated acceptance uses this only as a production `signal.Notify` boundary
  test; it is not a promise of POSIX SIGINT delivery to one external child.
- Ctrl-C while Nemosh is idle in prompt/input reading is not a P0.4 guarantee;
  active foreground execution and `wait` are the supported interruption points.
- P0.4 supports exactly `EXIT` and `INT` traps. It does not promise `TERM`, POSIX
  signal delivery, process groups, Job Objects, or ConPTY terminal job control.
  `ERR` has joined them since: it is a condition the shell itself detects, not a
  signal, so it needs nothing from the platform.
- Shell close seals new root-job launches but does not implicitly wait for, cancel,
  or kill existing root jobs. Process exit still ends in-process job supervision,
  so post-process-exit survival is not promised.

## Fd Table And Shell State

Nemosh should own a POSIX-like fd table instead of relying on incidental Go or
Windows process-global handle behavior. The fd table maps shell fd numbers to
Windows handles, Go files, pipes, consoles, and virtual devices. It is the basis
for redirection, pipelines, `exec 3>file`, child handle inheritance, and
`/dev/fd/N`.

Because native Windows has no `fork`, subshells, command substitution, and
pipeline segments should run against explicit shell-state snapshots. Variables,
functions, options, cwd/root state, traps, and fd mappings must be copied or
derived deliberately so child execution does not leak state back to the parent
unless POSIX shell semantics require it.

## Pipeline Status

Default pipeline exit status should follow POSIX: the pipeline status is the
status of the last command. Provide `set -o pipefail` as an opt-in extension.

## Parser Strategy

The current chosen direction is to write a Nemosh parser rather than adopting
`mvdan/sh/syntax` as the implementation parser. `mvdan/sh/syntax` and ash remain
important references for grammar coverage, test cases, and AST/runtime boundary
design.

## Unicode And Long Paths

Nemosh should use UTF-8 as its shell, script, applet, and diagnostic encoding.
At the Windows API boundary it should call wide-character UTF-16 APIs and convert
to/from UTF-8. This avoids ANSI code page dependence while keeping shell scripts
portable and readable.

Nemosh can force UTF-8 for its own parser, applets, config files, diagnostics,
and internal path model. It cannot force arbitrary external native programs to
interpret argv, stdin, stdout, or files as UTF-8. For child processes, Nemosh may
provide a UTF-8-friendly environment and console setup, but external program
behavior is program-specific.

Long Windows paths should be handled internally. Users continue to write Nemosh
paths such as `/c/...`, native forward-slash paths such as `C:/...`, and UNC
paths such as `//host/share/...`. When Windows APIs require an extended-length or
NT-style prefix, Nemosh should add it at the platform boundary rather than
exposing `\\?\` syntax as the normal shell path form.

As implemented, most of that comes for free. Nemosh's cwd is a value in
`pathState` rather than the process's own, so it is not bound by
`SetCurrentDirectory`'s MAX_PATH — which is exactly what stops busybox-w32 from
reaching a directory this deep at all (`win32/mingw.c:1703`). Everything past
the shell goes through Go's `os` package, which applies the extended-length
prefix itself, so applets, redirection, and `cd`/`pwd` all work well past
MAX_PATH without Nemosh writing a prefix anywhere.

One Win32 boundary the prefix cannot widen is a child process's working
directory. `CreateProcess` takes `lpCurrentDirectory` as an ordinary MAX_PATH
buffer; measured on Windows 10 19045, 258 characters launch and 259 fails with
`The directory name is invalid`, and prefixing the directory with `\\?\` fails
identically. The one spelling it does accept past that point is the 8.3 short
name, so a directory over the limit is retried as its short form and only then
given up on, with a diagnostic naming the length rather than Windows' opaque
message. 8.3 generation can be disabled per volume, and that case is what the
diagnostic is for. The short name is queried with the extended-length prefix,
because the query is itself MAX_PATH-bound without it, and the prefix is
stripped from the answer so the child does not inherit — and report from
`getcwd` — a `\\?\` working directory.

The limit is spent in UTF-16 code units, not in the UTF-8 bytes Nemosh holds: a
642-byte directory of 258 CJK characters launches, so counting bytes would
reject paths Windows accepts.

As implemented: `internal/shell/runtime/external_directory.go` and
`external_launch_windows.go`, with `long_path_windows_test.go` pinning the
filesystem side and `external_directory_windows_test.go` the launch side.
Non-ASCII operands are covered by
`tests/behavior/shell/posix/utf8-non-ascii-operands.toml` for the filesystem
round trip and `external_encoding_test.go` for argv and the child environment
block, which is built separately from argv.

## Error Diagnostics

Default errors should be concise and shell-like, with optional hints when Nemosh
can identify a Windows-specific mistake. Detailed path/exec/fd diagnostics should
be gated behind debug flags.

Recommended layers:

- First line: POSIX-style terse error, suitable for scripts and tests.
- Optional hint line: actionable Nemosh/Windows hint for common mistakes, such as
  host-only UNC paths, unquoted backslashes, disabled virtual roots, or applet
  override behavior.
- Debug mode: verbose details controlled by a flag or environment variable such
  as `NEMOSH_DEBUG=path,exec,fd`, including Win32 error codes, resolved native
  paths, lookup candidates, and handle inheritance choices.

## Startup Configuration

Configuration should combine a Nemosh-native config with ash-style `ENV` support:

- Load system and user Nemosh config, including `~/.nemoshrc`, for Nemosh-specific
  options such as path aliases and virtual roots. Done for the rc file on
  2026-11-15: a session reads `~/.nemoshrc` where `ENV` is not set at all.
- In interactive shell mode, support POSIX/ash-style `ENV` expansion to select an
  rc file.
- Optionally try `.profile` for login/profile behavior, but do not claim `.bashrc`
  or `.zshrc` compatibility.

## Globbing And Permissions

Windows glob matching should be filesystem-aware: follow the directory's actual
case-sensitivity behavior where possible. Ordinary Windows directories are
case-insensitive; case-sensitive directories should be respected.

Permission support should expose native ACL-aware applets over time. Basic
BusyBox-style synthesized mode bits may still be needed for POSIX-facing applets,
but Windows ACL inspection/modification should be treated as the truthful native
backend rather than pretending that POSIX mode bits fully describe access.

## Correctness Tests

The v0 correctness strategy should use a differential behavior corpus backed by
golden tests. Compare POSIX-facing behavior against references such as
busybox-w32 ash, BusyBox ash, dash, and bash where applicable. Windows-specific
behavior must be marked explicitly in test metadata so native Windows semantics
are not mistaken for portable POSIX requirements.

## Applet Scope

The applet roadmap should start broader than shell builtins: include coreutils
and script-critical utilities early enough that Nemosh behaves like a real
BusyBox-style bundle. The exact v0 cut still needs a milestone list, but the
direction is broader coreutils coverage rather than shell-only.

## Error Diagnostics: Layers And NEMOSH_DEBUG

A failure is reported in up to three layers, because the three have different
readers.

```text
<script>: line <N>: <command>: <first line>
hint: <what to do instead>
debug: <channel>: <detail>
```

The **first line** is what a script greps. It begins as bash's does: the file
the failing command is in (the script, a sourced file, or the file a function
was defined in), or `$0` for a command string, which is `nemosh` unless an
operand gave one; then that command's line; then the command's name where a
command failed. At a prompt the line is the one just typed, so the prefix is
`nemosh: ` alone, and a script that does not parse is named without a line,
because its message says where. A program's own messages, an applet's among
them, are its own and carry none of this. The wording after the prefix does
not change once published.

The **hint** is for a person, and appears by default. It is written only where
there is something useful to say — "try again" is not a hint — so its absence
carries information too. A hint is targeted at the actual cause: a name with a
path separator in it was never a `PATH` lookup, so it is told that rather than
being sent to look at `PATH`; a refusal under `set -C` names `>|`.

The **debug** lines are for whoever is debugging the shell, and stay off until
asked for. `NEMOSH_DEBUG` is a comma-separated list of channels:

| Channel | Answers |
| --- | --- |
| `path` | how an operand became a host path: the working directory, the canonical form, the native spelling |
| `exec` | what lookup did: the `PATH` entries searched in order, the suffixes appended |
| `fd` | the descriptor table: which descriptors are open when a redirection failed |
| `all` | every channel |

An unrecognised channel name is reported once, because a misspelling that
silently produced nothing would look exactly like a shell with nothing to say.

Debug output is off by default for two reasons beyond noise. It names host
paths, which the applet diagnostics deliberately keep out of anything a script
compares; and the behavior corpus compares stderr byte for byte, so detail that
varied with the machine would make every case machine-specific.
