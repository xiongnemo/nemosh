# Support Matrix

Everything here was **measured against a built binary on 2026-08-07**, not read
off the source or carried from an earlier document. The probe ran each applet
with an option it could not possibly implement (`-%`), then with each plausible
option letter, and recorded what came back. Where this table says an option is
unsupported, that is an observation.

Re-measure this file rather than editing it by hand when applet coverage
changes; see AGENTS.md, Documentation Hygiene.

## Platforms

Windows is the only platform, from 2026-11-17. Nemosh does not build for
anything else: there is no `_other.go` half of a platform split, and a Windows
API is called directly where one does the job, as busybox-w32 does.

| Platform | Status | What that means |
| --- | --- | --- |
| `windows/amd64` | **Supported** | The target. Bugs here are bugs. Behavior corpus, differential suite against busybox-w32/ash, Oils spec suite, and native path, launch, device, and interrupt tests all run here. |
| `windows/arm64` | **Supported** | Built, published, and the whole suite run natively on GitHub's Arm runner. Its ints and its Windows structs are amd64's. |
| `windows/386` | **Supported** | Built, published, and the whole suite run under WOW64 on the x64 runner. Where an int is 32 bits: a count, an offset or an index the references keep in 64 bits is 64 bits here too. |
| `windows/arm` | **Not a target** | Go has had no 32-bit Arm port for Windows since 1.26. |

Until then `linux/amd64` and `darwin/arm64` ran the full suite on CI,
`linux/arm64` and `darwin/amd64` were cross-compiled, and all four were published
as an unsupported convenience, the Linux ones also as `.deb`, `.rpm` and `.apk`.
The release v1.4.0 and the nightly `v1.4.66-master-b9608f763100` are the last
that have them.

Go 1.26, `CGO_ENABLED=0`, single binary, no runtime sidecars.

## Shell

Implemented and covered by the behavior corpus (145 cases) and the differential
suite: sequential lists, pipelines with `!` negation, `&&`/`||`, brace groups,
subshells, functions, `if`/`elif`, `for`, `while`/`until`, `case` including the
one-line forms, heredocs, redirections including `>|` and `<>`, background jobs
with `jobs` and `wait`, traps, parameter expansion with the selected operators,
field splitting, pathname expansion, arithmetic expansion, command substitution
in both spellings, aliases, and `local`.

### Refused on purpose, with a reason and a non-zero status

A capability that is absent fails loudly rather than approximating. Each of
these names why, and names what busybox-w32 does with the same name.

| Name | Status | Why |
| --- | --- | --- |
| `ulimit` | 126 | Windows has no `getrlimit`. busybox-w32 does not implement it either — it keeps the name and returns 1 with no message. |
| `fg`, `bg` | 126 | They resume a *suspended* job and nothing here can suspend one — see **Process control** below, which is the long answer. busybox-w32 compiles both out under `#if JOBS`. These two say **"not implemented, and will not be"** where the rows above say only "not implemented", because they are settled rather than pending. |
| `suspend` | 126 | bash's, which stops the shell itself; nothing here can suspend a process, this shell included. It said `not found`, 127. |
| `enable -n`, `-f`, `-d` | 2 | A builtin here is part of the shell, so there is none to switch off and none to load; a program of the same name runs when it is named by its path. `enable` itself lists the builtins as bash does, `-s` the special ones, and says `not a shell builtin` of a name that is not one. |
| `set -b` | 2 | Completion is already reported at the next prompt, which is the default behaviour it would be switching off. What `-b` asks for is the report *immediately*, mid-command, and there is no notification channel to switch on for that. |
| `set -m`, `set -o monitor` | 2 | There is no job control to switch on: nothing here can stop a job and resume it, which is what `fg` and `bg` are refused for too. busybox-w32 accepts the option, with job control compiled out. |

The shell's own command line takes what busybox's does:
`nemosh [-ils] [-|+aCeEfnuvx] [-|+o NAME]... [-c COMMAND [NAME [ARG]...] | SCRIPT [ARG]...]`.
The letters mean what `set` makes them mean, so `nemosh -eu -o pipefail script` works,
and so does a script that begins `#!/bin/sh -e`, which is launched as `nemosh -e script`.
Only `-c` and `-i` were read before, and only as the first argument; every other
option was "invalid". `-l` reads `/etc/profile` and `$HOME/.profile` first. A
session then reads `$ENV`, as busybox does, or `~/.nemoshrc` where `ENV` is not set
at all, as mksh reads `~/.mkshrc`; an `ENV` set to nothing reads nothing, and
`--rcfile FILE` and `--norc` take bash's meaning. `docs/examples/nemoshrc` is one to
start from. Each of these files is read as `.` reads one, so a `return` at its top level
leaves the file and the shell goes on, as bash and busybox's ash have it; it ended the
shell. An interactive shell has `PS1` and `PS2` before any of them run, unexported, the
default prompts it draws, as bash's has, so a file that asks `[ -z "${PS1-}" ]` whether
it is interactive -- Ubuntu's `/etc/bash.bashrc` returns at once when it is empty, and its
`/etc/profile` reads `/etc/bash.bashrc` only when it is not -- is told yes. A script has
neither, as in bash. `TERM` is not set, by design and as busybox-w32 sets none: it says what
the terminal is, which only the terminal knows, and conhost and Windows Terminal set none. A
session is the Windows console's even when the environment brought one, as Git's bash
exports xterm-256color: that is set aside before the startup files run -- so its children
and nemosh's own full-screen applets take the console for what it is -- and, unless they set
one again, the session says `nemosh: set aside inherited TERM=xterm-256color; export TERM in
~/.nemoshrc to keep it`. `NEMOSH_DEFAULTS=off` keeps it, and a script passes its environment
through as any shell does. tcell reads the process's `TERM` where the shell's is the one that
counts, so a full-screen applet makes the two the same before it starts.
`docs/examples/nemoshrc` shows the line for a terminal that draws xterm's sequences, and what
it changes. And `[ -x /usr/bin/tput ]` is false, by design: `/usr/bin/NAME` is an applet only as
a command's name or after `#!`, as in busybox-w32, `ls /usr/bin` listing nothing. **Before its startup files, a login shell's profiles among them, a session has Ubuntu's aliases**, which its `~/.bashrc` gives
every account: `ll='ls -alF'`, `la='ls -A'`, `l='ls -CF'`, and `ls`, `grep`, `egrep` and
`fgrep` with `--color=auto`; and an exported `LS_COLORS`, what `eval "$(dircolors -b)"`
leaves from coreutils 9.4's database, unless the environment had one. A script has none, the rc file can `unalias` any, and
`NEMOSH_DEFAULTS=off` in the environment is a session without them. Before each prompt a
session sets `COLUMNS` and `LINES` to the terminal's size, as bash's `checkwinsize` does,
which was recorded and did nothing; `shopt -u checkwinsize` leaves them alone. And a line the
last command left unfinished -- `printf abc`, or a program killed mid-line -- is ended before
the prompt with a reversed `%`, zsh's PROMPT_SP and its mark, so the prompt starts a row of its
own: `PROMPT_EOL_MARK` takes the mark's place, expanded as PS1 is, set empty leaves the line
feed alone, and `NEMOSH_PROMPT_SP=off` draws the prompt where the cursor is, as bash and busybox
do. `-n`
parses the script and runs none of it. `$-` has `c` for a command string, `s` for
commands read from standard input, and `i` and `s` for a session, among the letters
that are on in busybox's order, from the end of its option table: `set -eu` under `-c`
is `uce`. A name `-o` does not have exits 2, bash's answer. busybox reports it and then
exits 0.

busybox-w32's other options are here too:
- `set -o ignoreeof` (`-I`) refuses an end of input at the prompt. It prints
  `Use "exit" to leave shell.`, and the fiftieth in a row leaves anyway, as
  busybox's does.
- `set -o nohiddenglob` keeps files with the Windows Hidden attribute out of
  pathname expansion.
- `set -o nohidsysglob` keeps out only those that are Hidden and System, the pair
  on `desktop.ini`.

Both glob options are off by default, as they are in busybox.

busybox-w32's `title` builtin is here: `title TEXT` sets the console's title, the tab's in
Windows Terminal, and `title` alone prints it. Only the first operand is taken, and no option
is read, `title -x` setting the title to `-x`, as busybox has it. Where busybox answers 0 and
says nothing when the console cannot be asked, this says why and answers 1.

Beyond POSIX, `history`, `which` and `set -o nocaseglob` are implemented, both
following busybox.

History survives the session. `HISTFILE` names the file, exported or not, and a
prompt sets it to `~/.nemosh_history` once the rc file has run without setting it,
as busybox sets `~/.ash_history`; a file where the 1.5.2 and 1.5.3 nightlies kept it,
`~/.local/state/nemosh/nemosh_history`, is used and said when it is the only one
there, and `nemosh --migrate` moves it back; `HISTFILESIZE` caps it at 500 lines by default; setting
either to nothing turns saving off, which is bash's rule and busybox's. Lines
are appended one at a time in a single write, so a session that is killed still
leaves what it ran and two windows interleave whole lines rather than
overwriting each other, and the file is rewritten only once it has grown to four
times the cap (`libbb/lineedit.c:1826`, `:1841`).

`history`'s options are bash's, busybox's taking none: `history N` lists the newest
N; `-c` clears; `-d` takes out a position, one counted back from the end (`-1`), or a
range (`2-4`); `-s` adds its words as one entry in place of the line that ran it; `-p`
prints its words history-expanded; and `-a`, `-n`, `-r` and `-w` append to, read on
from, read and write FILE or `HISTFILE`. `-a` writes only the lines the file has not
got, which at a prompt is what `history -s` added, every typed line being written as
it runs.

`fc` is bash's, busybox having none. `-l` lists, `-n` without numbers and `-r` newest
first; FIRST and LAST are numbers, numbers counted back from the newest, or the newest
entry that starts with a word, read by bash's rules to the quirk (a FIRST naming the
newest entry lists from the oldest). `-s [pat=rep] [command]`, and `-e -`, runs an
entry again in place of the `fc` line. Without `-l` the entries go to a file and to
`-e`'s editor, or `FCEDIT`'s, or `EDITOR`'s, or `vi`, this shell's, and what the file holds when
the editor succeeds is said on standard error and run. On Windows `fc` was the file
compare, `fc.exe`, which that name still runs.

Tab completion and the inline suggestion offer host names for `ssh`, read from
`~/.ssh/config`; the Windows hosts file is not read. See
`docs/design/completion.md`, Host names, for what is read and what deliberately
is not.

### Process control — what is implemented, and what will not be

One table, because the line between the two halves is a single distinction and
it is easier to see them together.

| | Implemented | Why it can be |
| --- | --- | --- |
| `jobs`, `wait`, `wait %N ...`, `wait -n` | yes | bookkeeping over the shell's own job table. Several operands answer the last one's status; `wait -n` answers whichever job ends first; one the shell does not know is 127. A pid that is no child is passed over in silence and leaves the status as it was, 127 before any other, as busybox's waitcmd leaves it; it said bash's `pid N is not a child of this shell`. `jobs` in a pipeline stage or a command substitution lists the shell's jobs, as both references do, so `jobs -p \| wc -l` and `kill $(jobs -p)` work; they saw an empty table before. At a prompt and in bash mode a job's line ends with its command, on one line where bash writes a compound one over several, and in bash mode the order and the columns are bash's; a busybox script writes no command. `%name` and `%?text` find a job by it, and one two jobs answer to finds none. With `shopt -s checkjobs` an `exit` at a prompt lists the jobs still running and stays, the first time. In a subshell `( )` the table is its own, and empty, as in both |
| `disown`, `disown -a -r -h`, `disown %N` or a pid | yes | bash's, which busybox has not got: the job leaves the table, so `jobs`, `wait` and `%N` no longer see it. It is not ended, and it would not have been: a job here outlives the shell disowned or not, since the shell sends no hangup when it exits, which is why `-h` keeps the job and does nothing more. Closing the console window ends every process attached to it, a disowned job too, as Windows does it. After `disown`, `wait PID` answers 127, where bash can still wait for the process, which is its child |
| `logout` | yes | `exit` in a login shell (`nemosh -l`); elsewhere bash's `not login shell: use 'exit'`, status 1, and the shell goes on |
| `kill %N` | yes | a job is a process: the signal goes over its control pipe, and KILL ends its Job Object. A goroutine job (`NEMOSH_JOBS=goroutine`) is ended by cancelling its context |
| `coproc cmd`, `coproc NAME { ...; }` | yes | bash's, which busybox-w32 has not got: a background job with a pipe to its stdin and one from its stdout. The shell's ends are `${NAME[1]}` and `${NAME[0]}`, on 60 and 63 as bash puts them. `$NAME_PID` is the job's `$!`. `exec {NAME[1]}>&-` ends its input, and the `wait` that reaps it closes both ends and unsets both names. NAME is COPROC unless the command is a compound one (a group, a subshell, a loop, an if or a case), as in bash. It runs under either launcher, since it is an ordinary job whose group redirects its 0 and 1. It used to be refused with 126 |
| `kill PID`, `kill -l` | yes | `TerminateProcess` |
| `pgrep`, `pkill` | yes | `CreateToolhelp32Snapshot` lists, the above terminates |
| **`fg`, `bg`** | **no, and not planned** | they resume a *suspended* job, and nothing here can suspend one |
| **Ctrl-Z as suspend** | **no** | same primitive. At the prompt Ctrl-Z turns the line's backslashes into slashes, as busybox-w32's editor does, so a pasted `C:\Users\nemo` becomes `C:/Users/nemo`; `NEMOSH_CTRL_Z=eof` makes it end input on an empty line instead, as it did until 2026-11-15 |

**The distinction is direction, not difficulty.** Ending something and cancelling
a context are both one-way doors, so `kill %N` is an honest implementation of the
real thing. Suspension needs a door that opens both ways — stop now, continue
later from exactly here — and there is no such door at any layer beneath this
shell:

1. **Go cannot suspend a goroutine from outside.** The runtime parks one only when
   the goroutine itself blocks — a channel, a mutex, a syscall, a sleep. There is
   no `runtime.Suspend`. And cancellation is not a substitute: it sets a flag, the
   goroutine notices at a checkpoint it chose, and unwinds. The stack is gone;
   there is no un-cancelling.
2. **A cooperative pause would be a lie.** A pause channel checked at loop
   boundaries would stop only where an applet chose to look, so a tight loop would
   ignore Ctrl-Z silently, every applet would have to implement it, and an
   external process in a background job could not be paused this way at all.
   Silent partial obedience is worse than a refusal.
3. **Windows has no `SIGSTOP` even for real processes.** `NtSuspendProcess` is
   undocumented; `SuspendThread` is documented and warned against, because
   suspending a thread that holds the heap lock deadlocks the process; debuggers
   use `DebugActiveProcess`, which is different semantics. There is no supported
   stop-and-continue primitive to build on.

busybox-w32 reaches the same conclusion, and its own comment draws the same line:
`JOBS` is `0` under `ENABLE_PLATFORM_MINGW32` (`shell/ash.c:247-253`), where the
comment reads *"JOBS_WIN32 doesn't enable job control, just some job-related
features"*. Those job-related features are precisely the top half of the table
above. Measured: `SIGSTOP`, `SIGTSTP` and `SIGCONT` appear nowhere in its `win32/`
layer.

Background jobs are real child processes now (below), so making `fg` work would
come down to gambling on `SuspendThread` against the heap lock — trading a
property that holds for a feature that might.

**Background jobs are processes, as busybox-w32's are.** It has no fork either:
`spawn_forkshell` (`shell/ash.c:17040`) copies the shell's state into a file
mapping with an inheritable handle and launches a fresh `sh --fs <handle>`, which
maps it and carries on, and `forkparent` sets `$!` from `GetProcessId`. Here a
`cmd &` starts this binary as `nemosh --job <handle>` and sends it the job's state
and program over an inherited pipe (docs/design/background-processes.md). What that
buys is a real pid, a `wait` over process handles, a `kill` that can tell one
signal from another (below), and a KILL that takes the programs the job started with
it. What it does not buy is suspension — the three reasons above are about Windows
and Go, not about goroutines. It costs about 4-6 ms a job and 11 MB while one runs
(startup-and-footprint.md). `NEMOSH_JOBS=goroutine` is the way back to the goroutine
each job used to be, which starts in microseconds and whose `$!` is `%1`.

### `kill`

A builtin, as busybox's is (`shell/ash.c:12096`), and for the same reason: `%N`
names a job and only the shell has the job table. busybox's `killcmd` does
nothing but translate `%N` into that job's pids and hand them to the ordinary
`kill` (`:4787-4830`).

Here `%N` and a job's pid both reach the job's record, and the record knows how
to reach the job. A job that is a process is sent the signal as a message on a
control pipe, so its own trap can run, and KILL ends its Job Object, which is the
job and every program it started. A job that is a goroutine (`NEMOSH_JOBS=goroutine`)
has no pid; what it has is its own context, so a signal nothing catches arrives as a
cancellation, and an external command in the job, launched with
`exec.CommandContext` under that context, is terminated with it.

| Form | Behaviour |
| --- | --- |
| `kill %N` | **a trap the job set for the signal runs**, once the command in progress has finished, and then the job carries on; `trap '' TERM` makes it ignore the signal. That is bash's behaviour, for every signal `kill -l` lists but KILL. busybox-w32 cannot deliver a signal to a trap, so every kill there ends the job. A signal the job does not catch ends it, and its EXIT trap still runs. KILL is never caught. The status says which signal it was, as busybox's does: `wait` answers 128 plus the signal -- 137 for KILL, 143 for TERM -- and `jobs` names it `Killed` or `Terminated` rather than `Done(1)`, which is what it used to say. `wait %N` and `wait PID` say the word on stderr too, but not for INT or PIPE, and a `wait` with no operands says nothing, as busybox's says nothing. The words are libc's, `Segmentation fault`, as bash and busybox on Linux print them; busybox-w32's own table names all but KILL and TERM bare, `SEGV`. |
| `trap … SIGNAL`, sent by another process | runs, as bash's does, whichever nemosh sends it: `kill $(cat pid)` in another window, `(sleep 5; kill -ALRM $$) &` in the script itself, a job being a process. It ended the shell on the spot with no trap run, as busybox-w32's kill does. A command in progress finishes first; `wait` ends at once with 128 and the signal, and `read` goes on once the trap has run, so `trap cleanup TERM; while :; do sleep 60 & wait $!; done` stops when it is told to. With no trap for it but one for EXIT, HUP, INT, QUIT or TERM ends the script there and the EXIT trap runs. Each signal caught is a named event, `Global\nemosh-signal-PID-N`, and a shell that catches nothing has none; another program's kill -- busybox's, `taskkill` -- still ends the shell. At a prompt that waits for a line the trap runs after the line |
| `trap … CHLD` | runs once for each child that ends, as bash 5.2's does: a program, a subshell, a command substitution, each stage of a pipeline, a background job, also in the middle of a `wait`. An applet counts where bash would have forked, so `cat f` does and `echo` does not |
| `trap … WINCH` | runs when the console has another size, which is looked at after each command and four times a second while `read` or `wait` waits; Windows tells only whoever reads the console's input. bash runs it at once |
| `trap … TERM` in a script | runs as well when Windows itself ends the script. That is the console closing, the user logging off or the machine shutting down, which Go reports as TERM. Windows ends every process on the console within seconds of that, so the script is stopped where it is: its TERM trap runs, then its EXIT trap, and it exits by the signal. A prompt ignores TERM, as bash's does |
| `trap … PIPE` | SIGPIPE is what a write into a pipe no one reads raises: the shell, a subshell or a pipeline stage whose own write it is ends there with 141, and a program it runs ends alone, as in both references. `trap '' PIPE` (or `13`) ignores it, as bash's does: the write fails instead and says so, `echo: write error: Broken pipe` and status 1, the shell goes on, and a program sees its failed write the same way. A trap for it runs once the command in progress has finished, after the same failed write, while a program still ends of it. A subshell or a stage keeps it ignored and drops a trap for it, as POSIX has it. busybox-w32 takes the trap too. `kill -PIPE` sends it like any other signal: a job's or the shell's trap for it runs, and with none the job ends with 141, which `wait` does not say, as busybox's does not |
| `kill PID` | `TerminateProcess`. busybox-w32 uses `TerminateProcess` only for KILL; every other signal injects a thread into the target that calls `ExitProcess(signal << 24)` (`win32/process.c:862-909`), so the parent sees which signal ended it |
| `kill -9`, `kill -TERM`, `kill -SIGTERM` | all accepted; a script writes the number and a person writes the name |
| `kill -0 %N`, `kill -0 PID` | **asks, and changes nothing**: 0 while the job or process is running, 1 once it has ended. It used to be one more signal, so the question ended what it asked about |
| `kill 13`, a pid no process has | **No such process.** Windows ignores a pid's low two bits, so `OpenProcess` of 13 opens 12, and until 2026-11-20 `kill 13` ended whatever ran as 12; busybox-w32's still does. The process opened is checked against the pid, by kill, pkill, killall, timeout, top, `tail --pid` and top's priority keys alike |
| `kill -STOP`, `-CONT`, `-TSTP` (or 18–22, but 22 on Windows is ABRT) | **refused by name**, status 1. Nothing here can suspend a process, and delivered the way every other signal is, STOP would end it. busybox-w32 has neither name either. `pkill` and `killall` refuse them too: all three read one table, `internal/proc/signal.go` |
| `kill -l` | lists the signals this shell can act on, not the whole POSIX set: busybox-w32's table, HUP, INT, QUIT, ILL, FPE, KILL, SEGV, PIPE, TERM and ABRT, and Linux's USR1, USR2, ALRM, CHLD and WINCH, which busybox-w32 calls bad names. Those five are messages: a script or a job of nemosh's with no trap for one does as on Linux, ended by USR1, USR2 or ALRM and not by the others, but a program is not ended by any, `kill -USR1` of a server being how it is asked to reopen its log; `kill` says it catches no such signal, status 1. ABRT is 22, as MinGW numbers it and busybox-w32 lists it, and 6 is read as it too. The rest of Linux's, TSTP and CONT among them, are never sent here, and `kill` refuses them; `trap` takes and lists one, as it does KILL, so `trap '' INT TSTP` under `set -e` goes on. Each was a signal `trap` did not support, status 1. `trap` lists the traps in busybox's order, EXIT, the signals by number, then ERR, with bash's DEBUG and RETURN either side of it. A trap for KILL is taken and listed, as in both, and never runs, since nothing catches KILL. `trap -p` is bash's, and lists as bash's does: `trap -- 'echo INT' SIGINT` |
| a pid that has already exited | refused, not reported as killed — the check busybox makes with `GetExitCodeProcess` first |
| a job that has already ended | refused the same way. Both references accept `kill %1` for a job that has ended but not been reported; they refuse `kill $pid` once the process is gone, and here `$!` is `%1`, so the second is what a script is writing |
| pid `0` or negative | refused: those mean process groups, which Windows has not got in the POSIX sense |
| its failures | busybox's statuses, in this shell's words. No operand is `expected a job or a process id`, 1, where bash prints its usage with 2; a signal it does not know is `invalid signal 'X'`; an operand that is no number is `invalid pid 'X'`; one it could not signal is `cannot signal pid N: No such process` (or `Permission denied`), in strerror's words, where Windows said `The parameter is incorrect.`; and the status is how many operands failed, as busybox counts them, 255 at most. A job spec that names no job is 2, and since every spec is found before anything is sent, nothing is signalled. `%%` and `%-` with no such job are `No current job` and `No previous job`, as every ash says them |

`kill` does not claim the job, so a later `wait %N` still finds it.

### `timeout`

A builtin, so that `timeout 5 cmd` is busybox's applet (`coreutils/timeout.c`) and not
System32's timeout.exe, a different program. `timeout [-s SIG] [-k SECS] SECS PROG` runs PROG,
a function or a builtin too, and ends it as Ctrl-C ends one; the status is 124 once the time
is up, 137 for KILL, and PROG's own when it finishes first. A bad option, signal or duration
is 125, as busybox answers on Windows.

GNU's options, which busybox's has not, are taken too: `--preserve-status` answers 128 and the
signal once the time is up, as GNU's does on Linux; `-v` and `--verbose` write
`timeout: sending signal TERM to command 'PROG'` to stderr; `--signal` and `--kill-after` are
`-s` and `-k`, a long name by any unique beginning; and `--foreground` is taken as describing
what happens anyway, PROG keeping the console and PROG alone being ended.

### Elevation

A program whose manifest demands administrator — `WinSAT`, `bcdedit`, `sfc` —
cannot be started from here. `CreateProcess` refuses it with
`ERROR_ELEVATION_REQUIRED` (740), and there is no flag that changes that:
Windows elevates through `ShellExecuteEx` with the `runas` verb, or through a
COM elevation moniker, and neither is a variant of `CreateProcess`.

```console
$ WinSAT
WinSAT: requires administrator, and this shell does not elevate on its own
hint: start an elevated shell and run it there, or launch it through a tool that elevates (`gsudo WinSAT ...`). See docs/support-matrix.md, Elevation
$ echo $?
126
```

**busybox-w32 does the opposite**, and this is a deliberate divergence rather
than a gap. Its `mingw_execve` retries through `ShellExecuteEx` with `runas`
when the launch comes back with 740 (`win32/process.c:560-566`, `shell_execute`
at `:514`). Two reasons not to follow it:

1. **`ShellExecuteEx` cannot pass handles to the child.** The elevated process
   gets a new console, so every redirection and pipe in the command is silently
   ignored. `WinSAT formal > report.txt` would leave an empty file and put the
   real output in a window that closes when it finishes. That is the same silent
   partial obedience refused under **Process control**, and it is no better for
   being convenient.
2. **A consent dialog that appears because a name was typed is a dialog people
   learn to dismiss.** Elevation is worth asking for on purpose.

What works today: run an already-elevated shell, or put an elevating tool in
front of the command. `gsudo` is the usual one on Windows and does the part that
is genuinely hard — an elevated helper relaying stdio back over a named pipe, so
redirection keeps working.

**The deliberate route is `su`, and it is implemented.** busybox-w32 answered this
question first and answered it with `su` (`loginutils/suw32.c`, applet-odd-named
from `suw32`), so that is the name here too. It is **not POSIX** — checked
against POSIX.1-2024, which has a `newgrp` page and no `su` page at all — so the
reference is the whole of the specification.

What it does *not* do is the important part: it does not elevate a command
inside the current pipeline. It launches **a new elevated shell in its own
console** through `ShellExecuteEx`/`runas`, and `su -c CMD` runs `CMD` in that
shell rather than in this one.

| Form | Behaviour |
| --- | --- |
| `su`, `su root` | an elevated `nemosh -i` **in the console you are already in**, starting in the current directory |
| `su -c CMD` | that shell runs `CMD`, in the same console |
| `su -s SHELL` | launches `SHELL` instead. `cmd.exe` is given `/c`, everything else `-c`, matching busybox (`suw32.c:118-120`) |
| `su -W` | waits and reports the shell's exit status; without it `su` returns as soon as the shell is launched, having nothing to report |
| `su -t` | test mode: the `open` verb instead of `runas`, so the whole path runs with no elevation and no consent dialog. This is what makes any of it testable |
| `su USER` for any other user | refused. There is no user database here; `root` is the name this shell gives an elevated token, not an account |
| `su -N` | holds the console open at exit, so the output of `-c` survives the shell it ran in. Only meaningful where a window is going to close, so it is dropped on the in-place path; the shell grew a leading `-N` for it, as busybox's ash did (`shell/ash.c:13442`, `:16371`) |
| the consent dialog answered "no" | status 1, `elevation was refused` — a decision, not a fault |

The working directory is passed explicitly and canonicalised first, because a
directory reached through a mapped network drive may not exist under the
elevated token — drive mappings belong to a logon session (`suw32.c:96-113`).
Measured: without it, ShellExecuteEx decides for itself.

#### Running in the current console

busybox always gives its elevated shell a window of its own. This one does not,
and the reason is what the symptom was: a new console is a *plain* console.
Nothing has turned on `ENABLE_VIRTUAL_TERMINAL_PROCESSING` in it, so a shell
that draws in colour draws escape codes as text instead, and the size, font and
scrollback are not the ones being used.

**The launcher still cannot hand its console over.** Only the AppInfo service can
create an elevated process, and it is reached through `ShellExecuteEx` or a COM
elevation moniker, neither of which takes a `STARTUPINFO`. That much of the
original reasoning stands.

**The child can take it.** `AttachConsole` attaches the caller to another
process's console, and an elevated process attaching to a medium-integrity one is
allowed — privilege runs the other way. So the handover happens on the far side:
the shell is launched with `SEE_MASK_NO_CONSOLE`, given `--attach-console PID`,
and joins before it reads a stream. `CONIN$` and `CONOUT$` are opened *after* the
attach, because a process launched without a console has no valid standard
handles to inherit. This is what `gsudo` does, and it is why `gsudo` can run a
command in place where `ShellExecuteEx` alone cannot.

Two consequences, enforced rather than merely documented:

- **`-W` is implied.** Two shells attached to one console would both read the
  keyboard. The one that launched waits, and does not read, until the elevated
  one exits.
- **`-s SHELL` keeps its own window.** "Join this console" is an option of *this*
  shell; a foreign program has no equivalent to be told.

Where there is no console to join — a service, a CI runner — the plan falls back
to a window, which is the old behaviour and the only one available.

Separately and underneath all of this: the shell now turns
`ENABLE_VIRTUAL_TERMINAL_PROCESSING` on for its own output at startup and puts
the mode back on the way out. It never did, and only ever worked because ConPTY
turns it on for everything Windows Terminal runs. Measured on this machine: a
handle opened on `CONOUT$` reports mode `0x0003`, with `0x0004` clear. Anyone
running `nemosh.exe` from a classic console window was seeing literal escapes.

Ctrl-C while `-W` is waiting stops the wait and says so; it cannot stop the
shell. Terminating a high-integrity process from a medium-integrity one is
refused by the same mechanism that made elevation necessary in the first place.

`su` is registered **on Windows only**. Unix already has a real `su` in
util-linux, and an applet of that name would shadow it while doing none of what
it does — no setuid, no user database, no password. busybox-w32 makes the same
split, building `suw32` under `PLATFORM_MINGW32` alone.

`su` is not `sudo`: Windows 11 24H2 ships a real `sudo.exe`, and the name
promises one command in the current console with its streams intact — which is
precisely what `su` cannot deliver. An SSH session can, below, and there `sudo`
is this shell's; elsewhere `sudo` is the PATH's, `sudo.exe`, given every argument
as it came.

#### SSH sessions: unelevated, with `sudo`

Windows's sshd gives an administrator's session the elevated token, and no linked
unelevated one, so everything typed over ssh ran as administrator. A program that
refuses to run elevated refused to run at all: a ChatGPT or Codex client's app
server checks both ends of its control socket (`codex-rs/uds/src/windows_peer.rs`)
and refuses a token Windows calls elevated.

So a nemosh that sshd starts elevated runs the session as a child of its own, with
the token `drop` gives, and stays behind, elevated, to lend it back. It knows the
session by sshd's `SSH_CONNECTION` or `SSH_CLIENT`.

| Form | Behaviour |
| --- | --- |
| any session, `ssh host`, `ssh host command`, scp, sftp | runs unelevated: all of them pass through the default shell, so a file only an administrator may write is refused, as for any other user |
| an interactive session | says so once, on stderr; a command's stderr is the client's, so `ssh host command` says nothing |
| `sudo COMMAND` | the session's elevated nemosh runs `COMMAND` through `exec "$@"`, with sudo's stdin, stdout and stderr, its directory and its environment, and sudo exits with its status |
| `sudo`, `sudo -s`, `sudo -i` | an elevated nemosh, named as the session's was, so bash mode carries over; it reads sudo's stdin, a terminal or not |
| `sudo -E`, `sudo -n` | taken, and change nothing: the environment always goes, and there is no password to ask for |
| `sudo -u root` | taken; any other user refused, `root` being the name this shell gives an elevated token |
| `NEMOSH_SSH_ADMIN=keep` | in the user's environment, keeps every session elevated, with no lender. Windows's sshd takes no variable from the client (`AcceptEnv` is not in Microsoft's build), so the switch lives on the server |

There is no password because the session's key was it, and **this is not a
security boundary**: any process in the session can ask, as any can under sudo
with `NOPASSWD`. What it guards against is a mistake, and a program that will not
run elevated. The request goes over a named pipe whose name is in `NEMOSH_SUDO`.
It lets in this logon session alone, by its logon SID, at medium integrity so the
session's unelevated processes may write to it, and refuses remote clients.

`sudo` asks the lender to take its standard handles from it. Inside the shell an
applet's streams are the shell's, not handles, so sudo runs itself once more as a
process of its own, and that process asks. The command ends if that sudo does.

#### The other way: `drop`, `cdrop` and `pdrop`

busybox-w32 ships the complement, `drop` (`miscutils/drop.c`), with `cdrop` and
`pdrop` for cmd.exe and PowerShell, and so does this shell. `drop COMMAND` runs a
command without administrator rights. `drop` alone runs this shell that way, and
`drop -c CMD` runs CMD in it; `-s SHELL` names another shell, and cmd.exe is given
`/c`. The command keeps the console and the streams, since no elevation boundary
is crossed: the shell starts it itself, with a restricted copy of its own token.

**Windows calls this token unelevated, and it called busybox's elevated.**
busybox computes SAFER's normal-user token at medium integrity. Over an sshd
session, whose token is elevated and has no linked token to fall back on, that
left `NT AUTHORITY\Local account and member of Administrators group` (S-1-5-114)
enabled, and `TokenElevation` still read 1. A program that refuses to run
elevated, as Codex's app server does, refused it too. Here both administrators
groups are kept only to deny, every privilege but traversal goes, and the
integrity falls to medium: `TokenElevation` reads 0, measured on 2026-11-25.

What such a token's processes make is owned by the user, under a default DACL
that lets the user and SYSTEM in. An elevated token's objects belong to the
Administrators group, which the restricted token may no longer use, so without
this a dropped command could not start a program of its own (access denied).

`USER` and `LOGNAME` become the account's name where they are unset or `root`,
as busybox's `setenv_name`. Options end at the command, so `drop ls -l` runs `ls
-l`. busybox's read on past the command and refused `-l` as one of its own.

### Beyond POSIX, on purpose

**Brace expansion.** `{a,b}`, `pre{a,b}post`, `{1..5}`, `{5..1}`, `{a..e}`,
`{01..03}`, `{1..10..3}`, and any nesting or product of those. dash has none of
it; this follows bash, measured case by case, because it is what fingers do.

It runs **before every other expansion**, which is the fact that decides the
implementation rather than a detail of it: with `x=1`, `echo {$x,2}` prints
`1 2`, so the split cannot be done on expanded text. It therefore works on the
word's *parts* -- each unquoted literal contributes characters, and a parameter,
a substitution, an escape or anything quoted becomes one opaque atom no brace can
be found inside. `"{a,b}"` and `\{a,b\}` come out literal from that alone,
without a special case.

Where it deliberately does nothing, all measured against bash: a group with
neither a comma nor a range (`{a}`, `{}`), an unmatched brace (`echo {a,b`), a
range whose endpoints are not both numeric or both alphabetic (`{1..x}`,
`{a..3}`), and a case pattern -- there the pattern is the point, the same reason
pathname expansion is kept away from it.

**Process substitution.** `<(cmd)` and `>(cmd)`, bash's, which busybox-w32 has not got. bash
hands each out as `/dev/fd/63`, a path Windows cannot give, so there are three ways here:

| | |
| --- | --- |
| `cmd < <(list)`, `done < <(list)`, `exec 3< <(list)` | a pipe, read while list runs, as in bash. list goes on after its reader has gone, until it ends or writes again; one still going when the shell ends is given 0.2 seconds and ended, where bash's, a process, stays |
| `diff <(a) <(b)`, a `<(list)` that is an argument | a temporary file: list runs to its end first, so `<(yes)` never comes back, and the file can be read twice and by any program |
| `tee >(list)`, `exec > >(list)` | a named pipe, and list runs beside its writer. The shell waits for it before it ends, so its output is all there |

`$!` is not set by any of them, as bash sets it to the last one's pid: none is a process.

**`[[ ]]`, the conditional expression.** Not POSIX -- dash has only `[` -- and
this follows bash, measured case by case.

The reason it exists is the reason it cannot be an applet: inside `[[ ]]` a word
is neither split nor globbed, so `[[ $x == "a b" ]]` works where
`[ $x = "a b" ]` becomes `[ a b = a b ]` and is a usage error. An applet receives
words that have already been split; by then the information is gone. So `[[` is
a reserved word, and its expression is read with the script, as bash's parser
reads it, its words still unexpanded -- which also supplies the other thing an
applet could not know: whether the right-hand side was quoted, and therefore
whether `==` compares a pattern or a literal. Each operand is expanded when its
test is made: `[[ -z $x || $(f) ]]` runs `f` only when `x` is not empty.

| | |
| --- | --- |
| `==`, `=`, `!=` | the right side is a **pattern** unless quoted. `[[ abc == a* ]]` is true, `[[ abc == "a*" ]]` is false |
| `=~` | an extended regular expression, anchored nowhere |
| `<`, `>` | lexical comparison, **not redirection** -- which is a lexer question, and the reason `[[` had to become known to the lexer |
| `-eq -ne -lt -le -gt -ge` | numeric |
| unary tests, `-nt -ot -ef` | `test`'s own, through one exported entry point, because two copies of `-f` would drift |
| `&&`, `||`, `!`, `( )` | the conditional's own grammar, not the shell's, and operators only as written: `op='=='; [[ a $op a ]]` is a syntax error, as in bash |
| a malformed expression | a **syntax error** before anything runs, status 2, as bash's parser has it: `[[ -z ]]`, `[[ a b ]]`, `[[ ]]` |
| a test that cannot be made | **status 2**, so "that was not an answer" stays distinguishable from "the answer is no": `[[ a -lt 1 ]]` |

The expression goes on past the end of a line, as bash's does, and `[[` alone on
its line begins one. Its operators end the word before them -- `[[ b>a ]]` --
and a `]]` before the shell's own ends it: `[[ $x ]]|| echo empty`,
`[[ $x ]]>log`. A reserved word may follow `]]` with no separator,
`if [[ $x ]] then`.
`[[` is only a conditional at the **start of a command** -- `echo [[` prints two
ordinary words. Where busybox reads a binary test that bash's parser refuses,
`[[ -f == -f ]]` and `[[ ! == x ]]`, the strings are compared, as busybox has it.
`set -x` traces each test as it is made, as bash does: `+ [[ 5 == 5 ]]`. In bash mode the whole
trace is bash 5.2's: its quoting (`'c'\''d'`, `'~'`, `$'e\Ec'`), a line for each assignment, for a
loop's turn and for a case, a test's sides bare, and PS4's first character once more for what an
eval, a source, a trap or a substitution runs (`++ echo sub`). As nemosh and sh it is busybox's.

**Indexed arrays.** `a=(one two three)`, `${a[0]}`, `${a[@]}`, `${a[*]}`,
`${#a[@]}`, `${#a[0]}`, `${!a[@]}`, `a[1]=x`, `a+=(four)`, `a=()`. Neither dash
nor ash has them; this follows bash, measured case by case.

The distinction that carries the feature is `"${a[@]}"` against `"${a[*]}"`: the
first is one word per element, so an element containing a blank survives, and the
second is a single word joined by IFS. Without the first there would be no reason
to have arrays at all -- a string would do.

Storage is separate from the scalar variables rather than packed into one string
with a separator, because that representation cannot hold an element containing
the separator, which is exactly the case arrays exist for. A bare `$a` is element
zero, as in bash.

Assignment is settled **before expansion**, like `[[ ]]` and for the same reason:
`a=(one "two words" three)` is three elements, and by the time a word has been
expanded the quotes are gone.

`a=(...)`'s parenthesis is part of a word rather than a subshell, and **four
layers had to learn that** -- the logical-line scanner, the group parser, the
deferred scan, and the lexer. Each refused it with a different message on the way
(`syntax error: unexpected )`, then `unsupported syntax: grouping`), and there is
a test for each ordinary use of parentheses -- subshell, command substitution,
arithmetic, function definition -- so that none of them moved.

All of `declare -A`, slices (`${a[@]:1}`), negative indices and `unset a[i]` work. This
paragraph said none of them did, which had been wrong for some time -- the first three
landed without it being updated, and the fourth landed on 2026-09-12.

A slice's negative length counts back from the end of a string, and one that ends before
the offset is bash's `substring expression < 0`, as a negative length of a list always is:
the rest of the line is not run and the script goes on with the next, status 1, under
`set -e` too, as bash goes on. The list's ended the script, and the string's was empty.

`declare -a a`, `declare -A m` and `local -a a` with no value leave the array declared
and unset, as bash leaves it: `declare -p` writes `declare -a a`, where `a=()` is
`declare -a a=()`, and anything stored in it makes it set. Under `set -u` an element that
is not there is unset, `${a[5]}` or `${m[k]}`, and so is the count of a name never set or
only declared, `${#a[@]}`, in busybox's words for any unset parameter; `${a[@]}`, an
operator's word and `${#a[5]}` of an array that has values stay quiet, as in bash.

`unset a[i]` **leaves a gap** rather than compacting, which is bash's behaviour and the
only safe one: compacting would shift every later index and silently change what every
subsequent read means. Until it was implemented it returned 0 and did nothing at all, so
a script that removed an element and carried on was quietly wrong -- the failure mode
AGENTS.md singles out.

**`UID`, `EUID` and `OSTYPE`** are bash's, which busybox does not set. `UID` and `EUID` are
read-only integers, the uid `id -u` answers: 0 only when the shell is elevated, and
busybox-w32's 4095 otherwise, so `[ "$EUID" -ne 0 ]` asks what it asks on Linux. `OSTYPE` is
`msys`, the value scripts test to know Git Bash (whose bash 2.55 says `cygwin`); one already
set is kept. None is exported. `HOSTTYPE` and `MACHTYPE` are the processor and
`x86_64-pc-msys`, `DIRSTACK` what `dirs` prints, `GROUPS` the one group `id -g` answers,
`HISTCMD` the line's number in the history, and setting `BASH_ARGV0` sets `$0`; a script's own
variable by one of these names is its own. `BASH` is this program's file in bash mode alone,
since a script asks after it to know bash, and a command that is `$BASH` runs as bash.

**`sh` and `bash` are this shell**, as both are busybox-w32's names for its own, applets there
and so run before `PATH` is asked: `sh -c ...`, `bash build.sh`, and a script that begins
`#!/bin/bash` or `#!/usr/bin/env bash`. Until 2026-11-20 a `PATH` program won, so the same
script ran under Git's bash, under WSL's `System32\bash.exe` in Linux, or here, by what was
installed. Run as bash -- a command or a `#!` naming bash, `nemosh bash ARGS`, or this binary
named `bash.exe` -- `BASH_VERSION` is `5.2.37(1)-release` and the read-only `BASH_VERSINFO`
bash 5.2's, neither exported, so `[ -z "$BASH_VERSION" ] && exec bash "$0" "$@"` runs a script
once more and then goes on. `$0` is `bash` or `sh` where it would be `nemosh`.
`NEMOSH_OVERRIDE_APPLETS=bash`, or `sh`, runs `PATH`'s again; `command -v bash` names this
binary otherwise.

### The builtins that are bash's

busybox-w32 has none of these, and each is here under every name, in bash mode or not. What
one does not do it refuses by name; `help NAME` says what it takes.

| builtin | |
| --- | --- |
| `declare`, `typeset` | `-aAfFgilnprtux`, and `+` before one takes it away, but from an array and a readonly name, as in bash |
| `mapfile`, `readarray` | `-t -d -n -O -s -u`, and `-C CALLBACK -c QUANTUM` |
| `read`'s `-a -d -e -i -N -u` | see **`read -e` and `-i`** |
| `shopt` | every name bash 5.3 has is known; which act is under **Known divergences** |
| `complete`, `compgen`, `compopt` | see **Programmable completion** |
| `bind`, `history`, `fc` | see **`bind`** and **History** |
| `pushd`, `popd`, `dirs` | the directory stack, `+N` and `-N` too |
| `disown`, `coproc`, `logout`, `caller`, `builtin`, `enable` | as bash's, but `enable -n`, `-f` and `-d` |
| `exec -a NAME -c -l`, `export -f` | in bash mode; `exec -a` as nemosh and sh too, as busybox's |
| `trap` | `DEBUG`, `ERR` and `RETURN`, and the signals of Linux's a Windows shell can be sent, `USR1`, `USR2`, `ALRM`, `CHLD` and `WINCH`; the others are taken and never come |
| `hash -t -d -l -p`, `help -s -d` | |

### Bash mode

Run as bash, the shell is in **bash mode**, and where bash and busybox part it follows bash,
as Git for Windows' bash 5.3 does, measured; run as nemosh or sh it keeps busybox's way. The
nemosh name is in bash mode too with **`NEMOSH_COMPAT=bash`** in the environment, read once as
the shell starts, so a terminal's profile can run `nemosh` that way with no `bash.exe` of this
shell's on PATH, where it would stand in front of Git's own; `$0` stays `nemosh`, and `sh` is
not changed by the variable. A value it does not know is said on stderr. A subshell and a
background job are in the mode their shell is in.

Three other kinds of difference are not a question of mode, and are the same under every name:
a defect both references agree on is fixed; what only bash has -- arrays, `[[ ]]`, the DEBUG
trap, `PS0` -- is bash's; and what Windows cannot do, or only MSYS's runtime does, stays out
under both. In particular bash mode converts no arguments, as MSYS does for a program it
starts, so `uname -s` says `Windows_NT` and a path is spelled `C:/Users` in it as elsewhere.

Where bash mode follows bash, one place at a time as each is measured:

| | nemosh and sh | bash mode |
| --- | --- | --- |
| `BASH_VERSION`, `BASH_VERSINFO` | unset | bash 5.2.37's |
| a session's rc file | `$ENV`, or `~/.nemoshrc` | `~/.bashrc`, or `--rcfile`'s, and then `$ENV` or `~/.nemoshrc` |
| a login session's profile | `/etc/profile`, `~/.profile` | `/etc/profile`, then the first of `~/.bash_profile`, `~/.bash_login` and `~/.profile`; then nemosh's rc file |
| readline's inputrc | not read | `$INPUTRC`, or `~/.inputrc`, or `/etc/inputrc`, read before the startup files, as readline has read it by the time a bashrc's `bind` runs |
| history | `~/.nemosh_history` | `~/.bash_history`, which Git's bash shares; `~/.nemosh_history` is read after it before the first prompt, and written to no more |
| PS1 and PS2 | expanded, then their escapes decoded, busybox's order, so a `\n` that `$(...)` prints is a newline | decoded, then expanded, bash's, so what `$(...)` prints stays as printed: a `C:\new` is drawn so |
| PS4 | expanded | decoded and expanded, as bash's |
| `export -a`, `export -A` | an illegal option, which ends the script, busybox's answer | bash's: a name is exported as any is, `=(...)` assigns an array, and with no names the exported arrays of the kind are listed |
| `export -f`, and functions in the environment | an illegal option, which ends the script, busybox's answer; a `BASH_FUNC_name%%` that comes in is passed on as it came | bash's: the function is passed on as `BASH_FUNC_name%%=() { ... }`, written from it when a program starts, so `xargs bash -c fn` and Git's bash have it; `-fn` takes it back, `declare -fx` and `declare -f +x` do the same, and with no names the exported functions are listed. One that comes in is taken as a function when it starts `() {` and reads as that function and nothing more; anything else, shellshock's shape, is said and left out |
| a double quote in `$((...))` | a syntax error, busybox's answer | removed, so `$(("1+2"*3))` is 7; `(( ))`, `for (( ))` and a subscript remove it under both names, being bash's alone |
| `eval -- CODE` | runs a command named `--`, status 127, busybox's answer | `--` ends eval's options, as starship's init writes it |
| `exec -c`, `exec -l`, another option to exec | an illegal option, which ends the script, busybox's answer; `-a NAME` is busybox's too, under both names: a program is run with NAME for its argv[0], and an applet, a builtin or a function keeps its own, as busybox's applets do | bash's: `-c` runs the program with an empty environment but the SYSTEMROOT Windows needs, `-l` puts a dash before its argv[0], and another letter is `exec: -x: invalid option` and its usage, status 2, going on |
| a write to a read-only variable | `x: is read only`, and the script ends, status 2, wherever it is made, except `read` and `((...))`, which answer 2 | `x: readonly variable`: an assignment statement, or one in `$((...))`, abandons the rest of its line, status 1; `x=2 cmd` runs cmd; export, readonly, declare, local, unset (`cannot unset`), `for`, `read` and `((...))` answer 1 and the line goes on; under `set -o posix`, bash's POSIX mode, any of them ends the script, 1 |
| an operand that is no name, to export, readonly, local or unset | `export: 1x: bad variable name`, and the script ends, status 2 | `` export: `1x=2': not a valid identifier ``, the operand as written; the other operands are dealt with, status 1, and the line goes on. `unset 1x`, which may name a function, is no error; `unset -v 1x` is |
| `. FILE` of a file not there, a syntax error in eval's or `.`'s text, `set -Z`, local outside a function | busybox's words, and the script ends, status 2 | bash's: `FILE: No such file or directory` 1, the syntax error 2, `set: -Z: invalid option` and the usage 2, `local: can only be used in a function` 1, and the line goes on |
| an expansion that fails: `$((1/0))`, `${x!y}`, `${1:=x}` | busybox's words, and the script ends, status 2 | the rest of the line abandoned, status 1, and the next line runs: an arithmetic error whatever `set -e` says, the others unless `set -e` ends the script; `${x!y}: bad substitution`, `$1: cannot assign in this way` |
| an unset name arithmetic reads under `set -u`: `$((x+1))`, `((y++))`, `$((a[0]))` | 0, busybox's | `x: unbound variable`, and the script ends, as below; `let` and `((` contain it no more than the rest |
| `${x?}`, and an unset name under `set -u` | the script ends, status 2; `x: parameter not set` | the script ends, status 1, and a `-c` command string with 127, outside a subshell, as bash 5.3's; `x: unbound variable` |
| builtins' failures: cd, type, command -V and -v, kill, alias, unalias, getopts, trap, read, wait | busybox's words and statuses: `cd: cannot cd to DIR`, 2; type's and command -V's `x: not found` on stdout, 127; `trap foo` an invalid signal specification, 1; read's bad `-n`, `-u` or `-t` value 2; `wait zzz` `Illegal number`, 2, and a pid that is no child unsaid | bash's: `cd: DIR: No such file or directory`, 1, and `cd: too many arguments`, 2; type's and command -V's on stderr, 1, command -v 1; kill's usage, 2, and `` `x': not a pid or valid job spec ``; `alias: x: not found`; getopts's usage; trap's usage for one operand that names no condition, 2; read's bad value 1, an unknown option with its usage, 2, a bad name `` `1x': not a valid identifier ``; `wait zzz` `` `zzz': not a pid or valid job spec ``, 1, `pid N is not a child of this shell`, 127, an unknown option with wait's usage |
| exit, return, shift, break with an operand that is no number | `Illegal number: x`; exit and return end the script | `x: numeric argument required`, status 2: exit goes on with the line, return returns, shift goes on; break and continue end the script |
| the other operands of exit, return, shift, break and continue | `--` is no number; a second operand ignored; `break 0` and `shift -1` `Illegal number`, ending the script; break in a function breaks its caller's loop | bash 5.3's: `--` passed over; a second operand `too many arguments`, the rest of the line abandoned, status 2, whatever `set -e` says, and a `-c` command string ended, 1; `break 0` `loop count out of range`, status 1, every loop left; `shift -1` `shift count out of range`, 1; a function sees none of its caller's loops |
| return outside a function or a sourced file | ends a script as exit does, and is said at a prompt | `` return: can only `return' from a function or sourced script ``, status 2, and the line goes on |
| break or continue outside a loop | nothing, status 0 | ``break: only meaningful in a `for', `while', or `until' loop``, status 0 |
| `. FILE ARGS` whose FILE sets the positional parameters | the caller's come back | a list FILE set with `set --` stays; after a shift alone the caller's come back |
| a `$((` that does not close as arithmetic, `$((which x \|\| echo y)2>/dev/null)` | `unterminated arithmetic expansion`, none of the script run, busybox's | a command substitution whose command begins with a subshell, bash's |
| PPID and `$_` as the shell starts | PPID takes an assignment, `$_` unset until a command has run, busybox's | PPID an integer and read-only, `declare -ir PPID`, `$_` the path that ran the shell, bash's |
| `type time`, `type -t time`, `command -V time` | `time is a builtin applet`, `builtin`, busybox's | `time is a shell keyword`, `keyword`, bash's reserved word |
| `${@-word}`, `${*+word}` with no positional parameters | `$@` and `$*` set, `${@-minus}` nothing, busybox's | unset, `${@-minus}` minus and `${@+plus}` nothing, bash's; one empty parameter is set in both |
| break and continue in a subshell, `( continue )`, or a pipeline's stage | the shell's loop's, ending the subshell, busybox's | no loop's, `continue: only meaningful in a ... loop`, and the subshell goes on, bash's; a `$(...)` sees the loops in both |
| `eval -z`, an option to eval | a command named -z, `not found`, 127, busybox's | `eval: -z: invalid option` and its usage, status 2, bash's; `eval --` ends the options in bash mode already |
| a command that cannot be run | `x: not found`, `./d: Permission denied` for a directory too, busybox's, and nemosh's hint after them | `x: command not found`, `./x: No such file or directory`, `./d: Is a directory`, bash's, with no hint; NEMOSH_DEBUG's details still |
| a redirection's failure | `cannot create x/y: nonexistent directory`, `cannot open f: no such file`, `cannot create f: File exists` under set -C, `dup2(9,1): Bad file descriptor`, busybox's | `x/y: No such file or directory`, `f: cannot overwrite existing file`, `9: Bad file descriptor`, bash's, with no hint after them |
| an arithmetic error's words | `arithmetic syntax error: unexpected "2"`, `divide by zero`, busybox's, with `for:`, `array subscript "...":` or the integer name before them | bash's: `1 2 : arithmetic syntax error in expression (error token is "2 ")`, `1/0 : division by 0 (error token is "0 ")`, the expression and where in it; `let:` and `((:` before them, an arithmetic for loop's `((:` too, and an error in a variable's value or a subscript naming that expression alone. A substring's offset is not told its parameter's name, which bash puts first |
| the order of a pattern's matches | by byte whatever the locale, busybox's | as the locale collates them, LC_ALL over LC_COLLATE over LANG, set or exported, through Windows as Git bash collates, so en_US is not glibc's order; by byte with none set or C, C.UTF-8 or POSIX, bash's |
| `$[expr]` | text, `$[1+2]`, busybox's | `$((expr))`, bash's older spelling of it, in a word, in double quotes and in a here-document's body; declare -f lists it as `$((expr))`, where bash keeps what was written, and one left open is text rather than bash's syntax error |
| a here-document whose word holds a `$(...)` or `$((...))`, `cat <<$(a)` | a syntax error at the `(`, none of the script run, busybox's | the word as written ends the body, bash's; bash reprints a `$(...)` in it as it would list it, which nemosh does not |
| a function whose name has an expansion or quoting in it, `$foo-bar() {...}`, `foo-$(echo hi)() {...}` | a syntax error as the script is read, none of it run, as Oils has ash do | refused when the definition runs, the name as written, `not a valid identifier`, status 1, nothing defined and the script going on, bash's; under `set -o posix` it ends, 2. The `function` keyword's form, and a header whose body is on the next line, are still syntax errors |
| a for or select loop whose variable is no name, `for i.j in`, `for "q" in` | a syntax error as the script is read, none of it run, busybox's; a quoted one taken | refused when the loop runs, the name as written, `not a valid identifier`, status 1, and the script goes on, bash's; under `set -o posix` it ends, 2 |
| readonly and export with no names, `-p` | `readonly q='it'"'"'s'`, `export v='333'`, busybox's | declare's lines, `declare -r q="it's"`, `declare -x v="333"`, bash's; under `set -o posix` `readonly q="it's"`, `readonly -a arr=(...)`, `export v="333"` |
| `set` with no arguments | every value single-quoted, `a='spam'`, busybox's showvars; no function | a value bare when it reads back as itself, `a=spam`, quoted as bash quotes it otherwise, `$'...'` for a control character, and the functions after, as declare -f prints them, but under `set -o posix` |
| a subshell in a function, `( local x )`, `$(...)` | in no function: `local: not in a function`, busybox's | in the function still, bash's: local works there, and the caller's locals are a copy the subshell can change or unset alone. A job run as a process has no copy |
| the assignments before eval, `.`, source and unset, and a function call's, under local and unset | eval's and source's applied to a copy of the shell and merged back, unset's applied for good; a call's prefix value is what local finds | a scope of their own for the builtin's run, bash's tempenv: `local v` there is the scope's and goes with it, `x=t unset x` takes away its own x and shows the one it hid, a call's prefix binding is what unset takes away to show what was beneath, and local over an outer call's prefix starts with its value. Under `set -o posix` a special builtin's prefix stays, as bash's does |
| unset of a variable a caller made local; `shopt localvar_unset` | left unset until that caller returns, busybox's; the option on, and settable | the caller's local taken away and what it hid the variable's again, bash's with localvar_unset off, which bash mode starts with |
| `cd nonexistent/..` | the `..` taken away first, and cd goes to where the path ends, busybox's | `No such file or directory`, 1: each directory before a `..` has to be there, bash's |
| a stray `{` in a word with a brace group, `{{a,b}`, `{a,{b,c}` | the word left as written from the stray `{` on, what busybox, with no brace expansion, prints | passed over for the next `{`, bash's: `{a {b`, `{a,b {a,c` |
| a special builtin's redirection that fails, `: > /no/dir/f`, `exec 3> /no/dir/f`; set -u under `command eval` | the script ends, status 1; `command` keeps the script going, busybox's | status 1 and the script goes on, bash's outside its POSIX mode; `command` contains no error that ends a bash script; under `set -o posix` busybox's |
| an assignment in front of a special builtin, `x=1 eval ...`, `x=1 export y`, `x=1 local v` | stays after it, as POSIX has it, busybox's | the builtin's alone, seen while it runs and gone after, bash's outside its POSIX mode; under `set -o posix` it stays |
| a compound command's redirection that fails, `{ cat; } < nofile`, a loop's, an if's | status 1, and the script goes on, busybox's, with no ERR trap; said near the line the command begins on | bash 5.2's: the ERR trap runs, and `set -e` ends the script, outside a condition and the left of `&&` and `\|\|`; said on the line it is written on, the closer's, `done < nofile`, and a function body's on the line its definition begins on |
| a tilde in an argument like an assignment, `make PREFIX=~/x` | left as written, as POSIX has it, busybox's | expanded after the `=` and after each `:`, as an assignment's are, bash's outside its POSIX mode; not in `--prefix=~` |
| echo -e's escapes | busybox's: `\1` and `\123` octal as well as `\0101`, no `\E` | bash's: octal only with its 0, `\0101`, `\1` left as written, `\E` escape as `\e` is |
| test and `[` | busybox's: `[ -a / ]` and `[ -z -a ] ]` an unknown operand, 2; `a: bad number`, `x: unknown operand`, `missing ]` | bash 5.3's test.c: by how many arguments, -a and -o between two words their AND and OR, bash's grammar past four, unary -a for -e, -N; `a: integer expected`, `x: unary operator expected`, `y: binary operator expected`, `too many arguments`, `` missing `]' ``, after the shell's prefix |
| `[[ A -eq B ]]` and the other numeric tests | A and B are numbers, `x+1: bad number` | A and B are arithmetic expressions, `[[ x+1 -eq 3 ]]` |
| `&` in `${x/pattern/[&]}` | itself; `shopt -s patsub_replacement` makes it the match | the text that matched, bash 5.2's; quoted or after a backslash it is itself |
| `$'...'` in a default in double quotes, `"${x:-$'a\tb'}"` | left as written; `shopt -s extquote` reads it | read, bash's extquote, on as there |
| `read 'a[1]'`, `read 'h[key]'` | `a[1]: not a valid variable name` | the element is assigned |
| `kill -l 128`, `kill -l 70` | EXIT, and the number back | `128: invalid signal specification`, status 1: only a signal, or the status one leaves |
| `trap` listing a signal | `trap -- 'cmd' INT` | `trap -- 'cmd' SIGINT`, as `trap -p` lists it under both |
| `unset f` with no variable f | the function f stays | the function f is unset |
| `x=1 >/no/such/dir/f`, assignments and a redirection that fails | nothing is assigned | x is assigned, status 1 |
| a function whose name holds a slash, `a/b() { ...; }` | defined, and `a/b` is a path, never the function | `a/b` calls it |
| `$-` | busybox's letters, its table backwards: `set -eu` under -c is `uce` | bash's: every short option on, `-h` and `-B` on from the start, in bash's order: `hBc`, `set -eu` makes `ehuBc`; a session `hiBHs` |
| `set -o`, `set +o` listings | busybox's table, in its order, rows `%-15s %s` | bash's names by name, rows `%-15s\t%s`; busybox-w32's glob options left out of them |
| alias listing | `a='it'"'"'s'` | `alias a='it'\''s'`, all or one |
| getopts | busybox's: OPTIND past a word as its first letter is read, a flag's OPTARG empty, `set --` and shift starting the parse again, a parse past the words starting again, `Illegal option -z` | bash's sh_getopt: OPTIND names the word until its last letter is read, a flag's OPTARG unset, `set --` and shift leaving the parse where it was, a parse past the words ending with OPTIND one past them, `$0: illegal option -- z`, a name that is no variable's status 1 |
| type and command -V of an alias and a function | `ll is an alias for ls -l`; `f is a function` | ``ll is aliased to `ls -l'``; `f is a function` and its definition, as declare -f prints it |
| type of a special builtin; command -v and -V of several names | `eval is a special shell builtin`, local and times too; the first name described | `eval is a shell builtin`, and under `set -o posix` POSIX's special ones `special`; every name described, 0 when any was found, an alias quoted `alias a='it'\''s'` |
| a script, `-c` or stdin with a syntax error later in it, or over the parser's 1 MiB | refused before its first line runs, status 2 | read a command at a time, as bash reads it: what comes before the error runs, the error ends the script there, status 2, its EXIT trap run; text after an `exit` is never read, so an installer's archive after `exit 0` is no error; eval's text and a sourced file are read so too, what comes before their error running |
| aliases in a script or `-c` | expanded, as in a session | not expanded until `shopt -s expand_aliases`, as bash's non-interactive shell; a session expands them from the start |
| an alias that is syntax: `alias LEFT='{'`, a keyword, half a loop | a syntax error: an alias is substituted as its command runs, and has to be whole commands there | substituted as the text is read, before its structure is decided, as bash and busybox read it, so `alias e_='for i in 1 2 3; do echo '` and `e_ $i; done` is a loop; one defined is in force from the next command, the rest of the text read again from there, and a function's body keeps the aliases it was read with |
| a background job's traps | what the shell ignores, which the job lists and keeps ignoring, as busybox's lists it; no other | the shell's others listed as well, not run, as bash's subshell lists them; under `set -E` the ERR trap runs for the commands inside the job, `{ false; } &`, though not for the job's own failure, `false &` |
| printf of a number not read whole, or too large | zero written, `printf: invalid number '3abc'`, status 1, busybox's | what was read written, `3abc` 3 and `0x1g` 1, as strtoimax and strtold read it, and the largest the conversion holds for one too large; `3abc: invalid number`, `09: invalid octal number`, `Numerical result out of range`, `` `k': invalid format character ``, after the shell's prefix, as bash's builtin says them |
| umask | starts at 0002, busybox-w32's; a symbolic mode is busybox's: a clause naming no class filtered through the mask, `u=g` copying what `=` cleared, X looking at the mode as it stands, s and t refused, an empty clause skipped, `illegal mode`, 2 | starts at 0022, Git for Windows' bash's; bash 5.3's: a clause naming no class means all three, `u=g` copies the class as the operand found it, X too, s and t taken and left out; `` `,': invalid symbolic mode operator ``, `08: octal number out of range`, 1; `-S` with a mode prints the new one |
| unquoted `$@` and `$*` where IFS has a character not blank | each parameter split on its own, an empty one gone, busybox's: with IFS=x, `set -- ax '' b` is a and b | the parameters joined by IFS's first character and split, bash's: a, an empty field, an empty field and b; an array's unquoted `${a[@]}` and `${a[*]}` so under both names, being bash's alone |
| a redirection's word | one path: parameters, substitutions, a tilde and quote removal, no splitting, globbing or braces, busybox's: `> $f` with f='a b' writes `a b` | expanded as an argument is, bash's: braces, splitting and globbing too, a pattern matching nothing kept as written; none or more than one word is `$f: ambiguous redirect`, status 1, and the command does not run. A colon in IFS splits nothing there, as a drive's path has one where MSYS's never does. Under `set -o posix` one path, as bash's POSIX mode neither splits nor globs it |
| `$@` where nothing splits it: an assignment, a case word, `[[ ]]`, a here-string, an operator's word | joined by IFS's first character, as `$*` is, busybox's: with IFS=: `s="$@"` over x and y is `x:y` | joined by a space whatever IFS is, bash's: `x y`; `$*` still by IFS's first character |
| a job a subshell, a `$(...)` or a pipeline stage puts in the background, at a prompt | announced, `[1] PID`, as busybox-w32 announces it | not announced, as bash announces only the session's own; atuin backgrounds one before every prompt |
| what nemosh's rc file changes of bash's | -- | said on one line of stderr: `nemosh: ~/.nemoshrc changed what ~/.bashrc set: PS1, alias ll, function f`, the first five and how many more; a variable only added to, `PATH=$PATH:...`, is not counted |

`tests/oils/baseline-sh.json` holds the sh name to what it did, so a change made for bash
mode that moves sh fails the build.

**`time` is busybox's command and, before a compound command, bash's keyword.** `time
[-pa] [-f FMT] [-o FILE] PROG ARGS` times one command, as busybox-w32's does; `time {
make; make test; }`, `time ( ... )`, `time for ...`, `time if ...`, `time case ...` and
`time -p while ...` time the compound and the rest of its pipeline, as bash's keyword does,
where busybox, whose time is a command only, gives a syntax error. Both report in the
command's form, `$TIME`'s or busybox's, `-p` POSIX's.

### The line editor's history keys

Three ways to reach history, answering three questions, which is why there are three:

| Key | Walks | The question it answers |
| --- | --- | --- |
| Up / Down | everything, in order | the command was recent |
| `^R` | anywhere in the line, incrementally | a word from the middle is remembered |
| Page Up / Page Down | entries beginning with the text left of the cursor | how the command *started* is remembered |

The third is zsh's `history-beginning-search-backward`, and it is an **extension**:
busybox's line editor binds Page Up to nothing at all, so there is no parity to match here.
It earns its place because how a command started is how it is usually remembered — `git c`
and Page Up beats pressing Up eleven times.

The prefix is what lies **left of the cursor**, not the whole line, which is what makes the
key repeatable: the cursor stays where it was, so a second press narrows from the same
prefix. An empty prefix makes it Up, as it does in zsh. Nothing matching leaves the line
alone — a key that cleared what you had typed because it could not find it would be worse
than one that did nothing.

### The line editor's kill ring

`^K` kills to the end of the line, `^U` to the start, `^W` the word before the cursor, and
**`^Y` puts back** what any of them took. `^U` and `^W` existed and simply destroyed what
they removed, which is the half that makes them frightening to use -- nobody asks for a
kill ring by name, they notice that `^U` lost something and stop pressing it.

`^U` changed meaning with this: it now kills **backwards to the start of the line**, which
is readline's unix-line-discard, so `^U` with the cursor in the middle keeps the tail. It
cleared the whole line before -- a more destructive gesture wearing the same key.

The ring is readline's: the last ten kills, `M-d` (kill-word) among the keys that fill it,
and a kill straight after another joined to it, so two `^W` are one entry that `^Y` puts
back whole. **`M-y` straight after `^Y`** takes the yank back out and puts in the kill
before it, round the ring, and the ring stays turned for the next `^Y`, until a kill. It
held one entry, the newest, until 2026-10-02.

### The line editor's other readline keys

- `^B`, `^F`, `^P` and `^N` are the arrows, as busybox's editor and readline bind them.
  Like Right, `^F` at the end of the line takes the suggestion.
- The rest are bash's, since busybox's editor has none of them:
  - `^T` is transpose-chars. The character before the cursor goes over the one at it, and
    at the end of the line the two before the cursor swap.
  - `M-.` and `M-_` are yank-last-arg. They put in the last word of the line before, as
    `!$` would have it. Pressed again straight away, each reaches one line further back,
    and past the oldest line it puts in nothing.
  - `M-u`, `M-l` and `M-c` put the rest of the next word in upper case, lower case, or
    capitalised, a word being letters and digits as readline's are.
  - `C-_` and `C-x C-u` are undo: each takes back the last change to the line, and
    pressed again the one before. Characters typed one after another are one change, up
    to twenty of them, as readline joins them, and a key that only moves the cursor is
    none. `M-r` is revert-line, every change taken back. A line recalled from history
    starts its own undo.
  - `C-x C-e` is edit-and-execute-command: the line goes to a file and the file to
    `VISUAL`, or `EDITOR`, or `emacs` (`vi` in vi mode), and what the editor leaves is
    said on standard error and run as though typed, kept in history in the line's place.
    An editor that fails runs nothing.
- The Windows keys: Ctrl+Backspace deletes the word before the cursor, into the kill ring as
  `^W` puts it, and Ctrl+Delete and Alt+Delete the word after it, as they do in PowerShell
  and a Windows edit box. A terminal sends Ctrl+Backspace as `^H`, which a terminal set to
  erase with `^H` -- an ssh client's, say -- sends for Backspace too, and the two cannot be told
  apart, so `NEMOSH_CTRL_H=backspace` makes `^H` a Backspace. In bash mode it is a Backspace unless `NEMOSH_CTRL_H=word`, as Git's bash has it. Shift+Left and Shift+Right move a
  character, where every modified arrow moved a word; Ctrl and Alt still do. busybox-w32's
  editor deletes a character on Ctrl+Backspace and ignores Ctrl+Delete and the Shift arrows.
  What a console sends for each was measured from one, by writing the key events into it.

### `bind`

bash's, which busybox has not got: `bind [-lpsvPSVX] [-m KEYMAP] [-f FILE] [-q NAME] [-u NAME]
[-r KEYS] [-x KEYS:COMMAND] [LINE ...]`, each form printing what bash 5.3's prints. A LINE is
readline's init syntax -- `"\C-o": beginning-of-line`, `"\C-x\C-y": "a macro"`, `Control-o:
...`, `set completion-ignore-case off` -- and the key sequences are readline's notation, `\C-x`,
`\M-x` and `\e`, the C escapes, octal and hex. The line editor reads the keys bind set before
its own: a sequence bound to a function is that function's key, one bound to a macro types the
macro's keys, one that begins a longer bound sequence waits for the next key, and `-r` takes
one away. The keymaps are emacs, vi-insert and vi-command, under bash's names for them
(emacs-standard, emacs-meta, emacs-ctlx, vi, vi-move); with no `-m` the keymap is the one the
editor is in.

`bind -f FILE` reads a file as readline reads an inputrc: its lines, `set keymap NAME` for the
lines after it, `$if mode=`, `term=`, `Bash`, `version` or a variable's value, `$else`, `$endif`
and `$include`. In bash mode a session reads its inputrc so (see Bash mode).

`bind -l` and `bind -p` name all of readline's functions; the ones this editor carries out are
the keys above, `self-insert`, and readline's functions a macro reaches, each on bash's keys:
`set-mark` (`C-@`, `M-SPC`), `exchange-point-and-mark` (`C-x C-x`), `shell-expand-line` (`M-C-e`,
the line's parameters and substitutions expanded as the inside of double quotes is),
`redraw-current-line`, `vi-editing-mode` (`M-C-j`), `emacs-editing-mode`, `vi-movement-mode` and
`vi-insertion-mode`. fzf's Alt-C is a macro of these, run as bash runs it. A key bound to a function readline has and this editor does
not carry out is refused, status 1, since it would do nothing where bash's does something; one
bound to no function at all binds nothing, status 0, as in bash. `-v` lists readline's variables
with this editor's values, `completion-ignore-case on` and `show-all-if-ambiguous on` among them;
`set editing-mode vi` is `set -o vi`, and the rest are kept and listed. A key `bind -x` bound
runs its command in the session, the terminal given back while it runs, with `READLINE_LINE` the
line and `READLINE_POINT` the cursor, in characters, and `READLINE_MARK`; what the command leaves
in the first two is the line after, drawn again where it was, and all three are unset after it,
as bash 5 unsets them. That is how fzf's Ctrl-T puts in the file it picked. `-X` lists them. `^D` is left out
of `-p`: the editor ends input on it, where readline's `delete-char` ends input only on an empty
line.

### The line editor's vi mode

`set -o vi` is busybox's vi editing mode, from the next line on, and `set -o emacs` or
`set +o vi` leaves it; vi and emacs turn each other off, as bash's two modes do. A line
starts in insert mode, where the keys are the ones above. Escape goes to command mode, one
character back, and there the keys are busybox's (libbb/lineedit.c):

| Keys | Do |
| --- | --- |
| `i` `I` `a` `A` | insert at the cursor, at the start, after the cursor, at the end |
| `x` `X` | delete the character under the cursor, or the one before it |
| `w` `W` `e` `E` `b` `B` | the word motions: `w`, `e` and `b` stop at punctuation, the capitals only at blanks |
| `0` `$` `h` `l` Space Backspace | the start, the end, left and right |
| `j` `k` | the next and the previous history line |
| `d` or `c` with `w` `W` `e` `E` `b` `B` Space `$` | delete over the motion, and `c` goes on to insert; `dd` and `cc` take the whole line |
| `D` `C` | delete to the end, and `C` goes on to insert |
| `p` `P` | put back what the last deletion took, after the cursor or at it |
| `r` | replace the character under the cursor with the next key |

The rest are readline's, which bash's `set -o vi` has and busybox's has not:

| Keys | Do |
| --- | --- |
| a number | before a command or its motion, how often: `3w`, `2dw`, `d2w`, `4x`, `3k` |
| `u` `U` | take back the last change, or every one since the line was typed; an insertion is one |
| `.` | make the last change again, with its count or the one typed now |
| `f` `F` `t` `T` and a character, `;` `,` | to it, ahead or behind, or one short of it; again, and the other way |
| `^` `%` `\|` | the first character not blank, the bracket that matches, the column the count says |
| `y`, `yy`, `Y` | copy over a motion, the line, or to the end, for `p`; `d`, `c` and `y` take every motion |
| `s` `S` `~` | `cl`, `cc`, and the other case |
| `/` then `n` `N` | look back through the history, as Ctrl-R does; the next older line, the next newer |
Enter, `^C`, `^D`, `^L`, `^U`, `^W`, `^N`, `^P`, Delete, the arrows, Home and End, Ctrl-Left
and Ctrl-Right, and Page Up and Page Down do what they do in insert mode. Any other key does
nothing in command mode, so a mistyped letter never lands in the line. A history line is
shown with the cursor at its start, in either mode, as busybox has it.

busybox-w32 reads the console's key events, where Escape is always a key of its own. This
editor reads what a terminal sends, which begins its sequences with Escape. So an Escape is
read with the next byte only when that is `[` or `O`, and one that nothing follows within
50 ms is the key on its own, the wait busybox's read_key makes on a terminal. Alt and a
letter arrives as Escape and the letter, so in vi mode it is the two keys. The cursor may stand
past the last character, as in busybox and not in bash, so a second `x` there does nothing.

### A Windows Terminal profile

`nemosh --terminal-profile` gives Windows Terminal a profile named `nemosh` that starts the
nemosh it was run as, with `-l`, in `%USERPROFILE%`. It writes a
[JSON fragment](https://learn.microsoft.com/windows/terminal/json-fragment-extensions), as Git
for Windows adds Git Bash, to `%LOCALAPPDATA%\Microsoft\Windows Terminal\Fragments\nemosh`,
and nothing in `settings.json` is changed. Every Terminal reads that folder when it loads its
settings: the Store's and Windows 11's own, which are one package, the unpackaged one, and the
portable one, whose settings live beside it. Every window of a Terminal is one process, which
loaded them when it started, so writing the fragment and taking it away set the last-write time
of each running Terminal's `settings.json` -- beside a portable one's executable, in its
package's `LocalState` for one from `WindowsApps`, in `%LOCALAPPDATA%\Microsoft\Windows
Terminal` for the unpackaged one -- and Terminal, which watches that, loads its settings and
the fragments again: the profile is listed, or dropped, at once, and nemosh says `Windows
Terminal reads its settings again`. One it cannot reach lists it once it starts again. CI's
terminal job holds this against a portable Terminal 1.25 started for it. The profile's GUID is `{408b06c3-03d1-5a0a-9bce-a63a033e4076}`, the one Terminal derives
for it, and a nightly's, named `nemosh nightly`, is `{1d1ab3a3-ed0f-50f6-b4c3-4ad1f2ea17a9}`,
so both can be installed. A fragment cannot choose the default profile; Terminal's settings
do. `--dry-run` prints the fragment, `--remove` takes it away, and `--all-users` uses
`%ProgramData%`, which Terminal reads for everyone. Run by hand it is also the answer to the
question below, kept as it is: `yes`, or `no` with `--remove`, which an update respects.
Scoop's manifests run it with `--installer` on install and update, which adds nothing where the
answer kept is `no` or `own`, and `--remove --installer` on uninstall and before an update,
which keeps no answer.

A session at a prompt in Windows Terminal (`WT_SESSION` set) with no such fragment, and not
started by a profile that runs nemosh -- nemosh's own (`WT_PROFILE_ID`), or one written into
`settings.json` by hand, known by `WindowsTerminal.exe` being the first process above the
session that is not a `nemosh.exe`, which Scoop's shim is -- asks before its first prompt, once:
`add "nemosh"? (asked only once) [y/N]`. `y` writes the fragment; anything else, Enter or
Ctrl+C says how to add it later. That it asked is kept in
`$XDG_STATE_HOME/nemosh/terminal-profile-asked`, by default
`~/.local/state/nemosh/terminal-profile-asked`, written before the answer, so a window closed
on the question is not asked again; delete the file to be asked again. A profile found is
remembered too, as `present`, or `own` for one of the user's, so each session after it stops
at that file. Beside the user's own, a fragment an install wrote -- nothing answered yes to it
-- is a second entry for the same shell, and the session takes it away, the user's but not
every user's, and says so once; a Terminal running drops it at once, as above. Over ssh and in
conhost, which set no `WT_SESSION`, and with stdin not a terminal, nothing is asked. A profile
written by hand is known only from a session it started: nemosh typed in another tab first is
asked once.

### Windows Terminal's shell integration

In Windows Terminal, which says it is there with `WT_SESSION`, a session writes the marks
its [shell integration](https://learn.microsoft.com/windows/terminal/tutorials/shell-integration)
reads, when the prompt goes to a terminal: OSC 133;A where a prompt starts and B where it
ends, C where a command starts to run, before PS0, and D where it finished with its status,
written before the next prompt, or D alone after a line that ran nothing; and OSC 9;9 with
the directory, so that a duplicated tab or a split pane opens there. With them the scrollbar
marks each command, coloured by how it ended, and a command and its output can be jumped to
and selected. A continuation prompt is not marked. `NEMOSH_SHELL_INTEGRATION=never` writes
none, and `always` writes them in any terminal. busybox writes none; it is this shell's, as a
prompt written to send them would be. A PS1 that already sends its own marks wants `never`.

### Tab: descriptions and a menu

Tab says beside each candidate what it is -- an option's gloss from the command's help, a command's
first line, a variable's value -- and a second Tab opens a menu under the line, zsh's and fish's:
Tab, Shift-Tab and the arrows go through it, Enter keeps the one chosen and runs nothing, another
key keeps it and is itself, and `^G`, `^C`, Escape or Backspace put back what was typed. readline's
`menu-complete` and `menu-complete-backward` are functions `bind` can put on a key, the second on
Shift-Tab already, where bash has it on none. `docs/design/completion.md` has the rest.

### Programmable completion

**`complete`, `compopt` and `compgen` are bash's**, busybox having no programmable
completion. `complete` keeps a specification per command -- its actions, `-W`, `-G`,
`-F`, `-C`, `-X`, `-P`, `-S` and `-o` options, and `-D`, `-E` and `-I` -- and
`complete -p` prints them back as bash does, so the output reads in again; `-r`
removes them. `compopt` turns a specification's `-o` options on and off, the running
completion's when it names none. A tool's completion script -- `gh completion -s
bash`, rustup's, npm's, git's -- runs to its end; each stopped at its first
`complete`, which was not found. Unlike bash, a `complete` in a subshell is the
session's too.

**Tab asks them first.** For an operand of a command with a specification -- its
own, its last path component's, or `-D`'s; `-E`'s on an empty line -- the line
editor runs it as bash's programmable completion does: its actions, `-G`, `-W`,
`-F` and `-C`, then `-X`, `-P` and `-S`. The function is called with the command,
the word and the word before it, and `COMP_WORDS`, `COMP_CWORD`, `COMP_LINE`,
`COMP_POINT`, `COMP_TYPE` and `COMP_KEY` set as bash sets them: the line split at
`COMP_WORDBREAKS`, which a session starts with bash's value, so `--opt=va` is three
words and the word is `va`. A function answering 124 has loaded a specification,
and it is looked up again. What `COMPREPLY` holds is put in as readline puts it:
one candidate whole, as it is unless `-o filenames` says it is a name, then followed
by a blank, or not under `-o nospace`; several as far as they agree, and listed,
unsorted under `-o nosort`. When it answers nothing, `-o default` and `-o
bashdefault` complete as the editor does without a specification, which is what
happens for a command with none.

**The bash-completion helpers the generated scripts call are builtins.** cobra's
scripts -- `gh`, `kubectl`, `docker`, `helm` -- read the line with
`_get_comp_words_by_ref` when the bash-completion package's `_init_completion` is
not there, and complete files with `_filedir`; neither is bash's, and on Windows the
package is seldom installed. `_get_comp_words_by_ref`, `_init_completion`,
`_filedir` and `__ltrim_colon_completions` are the package's 2.12 `_comp_get_words`,
`_comp_initialize`, `_comp_compgen_filedir` and `_comp_ltrim_colon_completions` under
the names the scripts call, setting `cur`, `prev`, `words` and `cword` in the calling
function's own variables. A function of the same name, as the package defines one,
is called in their place. `source <(gh completion -s bash)` completes `gh`'s
subcommands, flags and flag values.

### History, and `$!`

`HISTCONTROL` honours `ignorespace`, `ignoredups`, `ignoreboth` and `erasedups`, and
`HISTSIZE` caps the list, keeping the newest. Both were settable and had **no effect
whatever** until 2026-09-13, which matters more than the size of the change: a leading
space is how everyone keeps a token out of their history, so ` export TOKEN=...` silently
wrote the secret to disk. A feature that is absent is noticed; a habit that does nothing
is trusted anyway. Until 2026-10-02 it still did, half: such a line was kept out of
`history` but written to the history file and walked by the arrows. HISTCONTROL now
decides for all three. An unknown `HISTCONTROL` word and an unusable `HISTSIZE` are both
ignored rather than refused, so an rc file shared with bash cannot stop this shell
starting.

`HISTIGNORE` is bash's too, from 2026-11-15: a colon-separated list of shell patterns,
each matched against the whole line, leading blanks and all, `&` in one standing for the
line kept before and `\:` for a colon. A line one matches is kept out of all three places,
as HISTCONTROL keeps one out. It had been settable with no effect, as HISTCONTROL had.

`HISTTIMEFORMAT` is bash's too: set, even to nothing, it has each command written to the
history file with its time on the line before, `#` and the seconds, and `history` print
the time through strftime before each command. A command of several lines is written
whole then, since the times say where it ends; without them it is still kept out of the
file, where it would read back as several. A file is read in bash's format either way,
so `~/.bash_history` named as `HISTFILE` loads its commands and not its timestamps.

**`$!` is the job's pid**, as in both references: a background job is a process
(docs/design/background-processes.md), and `wait $!`, `kill $!`, `tasklist` and `taskkill`
all take the pid. The pid variables answer as bash's do. `$$` and `$PPID` inside a job are
still the shell's. `$BASHPID` is the job's own pid, the same one `$!` names; busybox has no
`$BASHPID`. `jobs -l` adds each job's pid (`[1] 12345 Running`), and `jobs -p` prints the
pids alone. A subshell, a substitution and a pipeline's stage are not processes of their own
here, and each has a number for `$BASHPID` that is no process's, since every pid of Windows'
is a multiple of four and it is not. The shell's `kill` knows whose it is: `kill $BASHPID` in a
subshell ends the subshell, 143, or runs the trap it has set, as in bash. Until 2026-12-27 it
was the shell's own pid, and the kill ended the shell.

**A job outlives the shell that started it**, as in both references: after `exit`, or at
the end of a script, it runs on, and a console window stays open until the jobs attached
to it have ended, which busybox-w32 does too (measured in conhost). **Except after
Ctrl-C.** A script that Ctrl-C ends takes its jobs, and their programs, with it -- once its
own INT and EXIT traps have run -- which is busybox-w32's answer, measured by pressing
Ctrl-C in its console with the job waited for and with it running beside a foreground
command. bash leaves them running, since POSIX has an asynchronous list ignore SIGINT, and
since either answer can surprise someone used to the other, the shell says which it gave
whenever there was a job to end:

    nemosh: Ctrl-C ended the script, and the background job it had running: [1] 3140
    hint: busybox ends a script's jobs on Ctrl-C too; bash would have left them running

On the shell's own stderr, where the person who pressed the key is, and not at all when no
job was running. A Ctrl-C at a prompt interrupts only what is in the foreground, and the
jobs carry on.

**A program run from the prompt is left to handle Ctrl-C**, which the console sends it as it
sends the shell, and the shell waits for it to end: ping prints its statistics, and a nested
cmd, pwsh or python stops what it is running and stays. busybox-w32 ends the program, in a
script and at the prompt alike, and nemosh did; a script's program is still ended so, which
stops a script at once. `NEMOSH_CTRL_C=program` leaves the program to it in a script too, and
`NEMOSH_CTRL_C=kill` ends it at the prompt as busybox does. A program not on the console, a GUI
one, never had the Ctrl-C and is ended whatever is set.

**Ctrl-C ends an applet waiting in a call Windows has not answered** -- an open or a read of a
share that has stopped answering -- and the prompt is back 5 to 21 ms after it. It came back
when Windows gave up: 102 s after the Ctrl-C, on a share that never answered. busybox-w32's applet is
a process, which the Ctrl-C ends in 17 ms; nemosh's runs in the shell, on a goroutine held to
its thread while the command runs, and the interrupt cancels the call that thread is waiting in
(`CancelSynchronousIo`), and each one after it that begins to wait, until the command returns.
The command says nothing of the call, as a busybox applet the Ctrl-C ends says nothing, and a
trap runs afterwards as before: a `read` in an INT trap waits for its answer, and `tee -i`,
which goes on through the interrupt, is not cancelled. A goroutine an applet starts of its own
is not held, and a call it makes waits as it did. Windows ends most such waits but not every
one: on the CI runners a stat of the same dead share, cancelled a second in, ended in 10 ms on
arm64 and 386 and went on waiting on amd64, and a wait Windows does not end lasts as it did.
`NEMOSH_PIN=off` leaves every call to wait for Windows.

**Under `NEMOSH_JOBS=goroutine` a job is a goroutine** in the shell's own process, the way
every job was before the default changed, and it has no pid to report. `$!` is then a job
specification, `%1`, which keeps the two things `$!` is used for working, since `kill $!`
and `wait $!` both take `%N`; a number would have been a pid-shaped lie that `kill` would
apply to some other process. `jobs -p` prints `%1` too, and `$BASHPID` inside the job is the
shell's pid. The same holds for a runtime embedded with applets of its own, whose jobs
cannot be reproduced in another process.

**Backgrounding announces the job at a prompt.** A job that is a process is announced as
busybox announces one, `[1] 19676`. A goroutine job is announced as `[1] started; kill %1
to stop it`: it has no pid, and `%1` is not what someone who has only ever killed a pid
would guess. On stderr, where busybox also puts it, so that `x=$(cmd &)` collects nothing;
and only at a prompt, since a script wants its output rather than a commentary.

**A finished job is reported once**, at the next prompt. POSIX 2.9.3 removes a job from
the list once the shell has reported its status, so naming a job `Done` is what consumes
it: the notice before a prompt, or `jobs`, whichever asks first. A second `jobs` says
nothing, and `wait %N` afterwards answers 127: the job is not known any more, and 127 is
what POSIX gives a process id the shell does not know, and what busybox answers for
`wait $pid` here. It used to be 2.

The notice is bash's and busybox's default behaviour and needs no `set -b`; what `set -b`
asks for is the report *immediately*, in the middle of whatever is running, and that is
the part with no channel behind it and is still refused.

### History expansion

bash's, on interactive input only: readline's histexpand.c under the settings bash gives
it, ported rather than recalled, and measured against bash 5.3. busybox has none. It is a
textual rewrite done before the line is parsed, so the shell proper never sees an
unexpanded `!`. The expanded line is echoed on **stderr** before it runs, which is what bash
does and what keeps a redirected stdout holding only what the command wrote.

- **Events:** `!!`, `!n`, `!-n`, `!string`, `!?string?`, and `!#`, the line so far.
- **Word designators**, after a `:`, or without one when they begin with `^ $ * - %`:
  - `0`, `n`, `^`, `$`, `x-y`, `x*`, `x-` and `*`;
  - `%`, the word the last `!?string?` matched.

  The words are the shell's, so quotes stay in their word and an operator is a word of
  its own: `!$` of `echo "a b"|wc` is `wc`, and `!:1` is `"a b"`.
- **Modifiers**, each after a `:`:
  - `h t r e` take a path apart.
  - `q` and `x` quote.
  - `p` prints the line, records it, and does not run it.
  - `s/old/new/` substitutes, with `&` for old, any delimiter, and the last one optional at
    the end. An empty old is the last one.
  - `&` repeats the last substitution.
  - `g` or `a` repeat along the line, and `G` repeat in each word.
- `^old^new^` at the start of a line is `!!:s^old^new^`.

What is not an expansion is bash's too:
- **Single quotes protect and double quotes do not.** `echo '!!'` is two characters;
  `echo "!!"` is the previous command. The asymmetry looks like a bug until you rely on it.
- **A backslash protects the `!` after it**, and stays for the shell to remove.
- **A `!` that begins nothing is text:** at the end of the line, or before a blank, `=`
  or an operator. That is what keeps `[ x != y ]` working.
- **Nor is a `!` the shell uses:** `$!`, `${!name}` and `[!...]`, or one inside single
  quotes within a `$(...)`.
- A `#` that begins a word ends expansion for the rest of the line.

A reference that cannot be resolved is an **error and the line does not run**. The reason
is in bash's words: `event not found`, `bad word specifier`, `substitution failed`,
`unrecognized history modifier` or `no previous substitution`. Leaving the text as typed
would send `!vim` to PATH as a command name.

It also fixed something else: the **non-terminal interactive loop recorded no history at
all**, so `history` was empty whenever the shell was interactive without a terminal. Both
loops record the whole command now, as the edited one always did.

### Known divergences from bash/dash/ash

- **Parse before effects.** A syntax error anywhere in a script means none of it
  runs. bash and dash execute up to the error. `{echo bad;}` produces no output
  here; both references print nothing either but reach the command first. A heredoc
  the end of a script reaches before its delimiter is no error: it ends there, as in
  both references, and bash's warning, `here-document at line N delimited by
  end-of-file`, is said before the script runs. At a prompt the body goes on at the
  next line read.
- `TZ`, exported or set for one command, is the zone every command writes a time in and reads one
  in, and the prompt's, history's and `printf %(...)T`'s: a name of the IANA database, `Asia/Tokyo`,
  with its history, or POSIX's `EST5EDT,M3.2.0,M11.1.0`. One that names none is UTC, as in glibc.
  Without it the zone is Windows'. busybox-w32 has POSIX's form alone, with America's rules.
- `~user` is the home of the two users `id` knows, this session's account and root, the
  profile directory Windows gives the account whatever `HOME` says, as busybox-w32's passwd has
  them; the name of nobody is left as written. `~` and `~/path` work.
- `command_not_found_handle`, as in bash, runs in a subshell in place of `not found`,
  given the name and its arguments, and answers the command's status. A command the
  handler itself cannot find is reported, not handed back to the handler: bash hands it
  back, a subshell deeper each time, and measured on 2026-11-15 printed about a thousand
  lines before it stopped. At a prompt, though not in a script, `not found` names up to
  three commands one or two edits away (``hint: did you mean `git`?``), and a `NAME.ps1` on
  PATH, or a `.ps1` run by its path, is named as a PowerShell script with how to run it.
- A backslash outside quotes is an escape, as in both references, and one before a
  character that needs none -- a letter, a digit, `.`, `_`, or one past ASCII -- is simply
  removed: `.\logs` is `.logs`, and `C:\x\y` is `C:xy`. At a prompt, though not in a script,
  each word one was removed from is named before the command runs, with the path written
  with `/` and with the backslash kept: `hint: a backslash outside quotes is an escape, so
  .\logs is .logs; write ./logs for a path, or .\\logs to keep the backslash`. Nothing is
  said of one first in a word, as `\ls` keeps an alias from a command, of one in quotes or
  a heredoc, or of one in a `[[ =~ ]]` regular expression, where it makes the character
  literal. Bash mode says it too, as it says the prompt's other hints. cd's own hint of
  such a path, `C:Users`, is left for a backslash the prompt could not see, an alias's or a
  function's. Ctrl-Z at the prompt turns a pasted path's backslashes into slashes.
- A paste at the prompt goes into the line as it is, tabs and newlines too, and runs at Enter,
  where the terminal marks it, as Windows Terminal does. Windows 10's own console sends it as
  keys, and so does an ssh session to it, whatever the terminal: each newline is Enter there, and
  a tab with more of the paste behind it is a tab, told from one somebody pressed by how fast the
  keys came (`lineedit_arrival.go`). Until 2026-12-29 it asked for a completion.
- Windows gives a process no umask, so a shell's starts at 0002, busybox-w32's
  DEFAULT_UMASK, and `ls -l` and `stat` show a file 0664 and a directory 0775 as busybox's
  do; Git for Windows's bash starts at 0022, and so does bash mode.
- A name `type` or `command -V` does not find is `x: not found` on stdout and 127, and
  `command -v`'s is 127, as busybox answers them; bash says `type: x: not found` on
  stderr, with 1, and its options to type keep its answer. A read-only variable refused is
  `x: is read only`, busybox's words for every refusal, where bash says `readonly
  variable`.
- Where a program was found on PATH is remembered, as busybox's ash remembers it, and not
  looked for again: `hash` lists the paths, in ash's order, each starred after a `cd` until
  it is checked again; `hash -r` and any assignment to PATH, of the same value too, forget
  them, and `PATH=x prog` does not; `command -v`, `type` and `hash NAME` remember what they
  find, and `which` does not; a subshell starts with the shell's and changes only its own.
  An entry is believed once stat says the program is still there, where busybox finds out
  at exec and goes on along PATH; and a pipeline's stage remembers what it ran for itself,
  so `git | cat; hash` lists nothing here and git in busybox. As in both references, a
  program put in an earlier directory of PATH is not what runs until `hash -r`. bash's
  options are taken under every name: `hash -t NAME` prints where one was found, `-d` forgets
  it, `-p PATH NAME` says where it is, and `-l` writes each as the command that puts it back.
- `help NAME` describes a builtin, an applet or a word of the grammar, `help if`, and bash's
  `-s` and `-d` print a line of each; NAME may be a pattern.
- `name() command`, a function whose body is a simple command, is taken in bash mode too, as
  busybox takes it; bash has it a syntax error. A NUL in `$'...'`, `$'a\0b'`, is dropped there
  as in busybox, where bash ends the string at it.- An alias is substituted as its command runs, not as its line is read: its value is
  read as shell text there, with the rest of the command after it, as both references
  read it. So one defined earlier on the same line, or after a function that uses it
  was defined, is in force here and not yet in theirs, and a value holding `;` keeps
  to its own command's place: in `x | wc -l` all of x's commands are piped, where
  theirs pipe only the last. In bash mode it is substituted as the text is read, as both
  references read it; see Bash mode.
- So an alias that is part of a command's syntax -- `alias LEFT='{'`, a reserved word, half
  a loop -- is a syntax error where it is used, on purpose, as Oils has it: POSIX allows
  reading one so, and bash's manual and ShellCheck's SC2262 counsel against relying on it.
  The error is followed by a hint naming the alias and bash mode, which reads it as bash
  and busybox do.
- `${#@}` is not pinned; POSIX leaves it unspecified and the references disagree.
- A command name with a slash is a path, as busybox and POSIX have it, so a function
  defined with one -- ble.sh's `ble/is-array` -- is never what runs, and `type` and
  `command -v` say so. bash looks the name up among the functions first and calls it.
- Every name bash's `shopt` has is known, since a script's first lines are often `shopt -s` of
  several under `set -e`. These act: `autocd`, `cdable_vars`, `cdspell` (at a prompt),
  `checkjobs`, `checkwinsize`, `dotglob`, `execfail`, `expand_aliases`, `extdebug`, `extquote`,
  `failglob`, `globstar`, `histverify`, `inherit_errexit`, `lastpipe`, `localvar_inherit`,
  `localvar_unset`, `nocaseglob`, `nocasematch`, `nullglob`, `patsub_replacement`,
  `promptvars`, `shift_verbose`, `sourcepath`, `varredir_close` and `xpg_echo`. These have the
  one value here, and asking for the other is refused with the reason, status 1:
  `extglob`, `globasciiranges` and `globskipdots` on, `array_expand_once`,
  `assoc_expand_once`, `bash_source_fullpath`, `compat31` to `compat44`, `gnu_errfmt` and
  `noexpand_translation` off. The rest, which are about history, completion, mail and the
  hangup of jobs, are remembered and reported and change nothing; `shopt -p NAME` says what
  each is set to.
- `$"..."` is the double-quoted string, as bash reads it with no message catalog to
  translate it from: the `$` goes, in an operator's word too. busybox has no such string,
  and reads a `$` and a double-quoted string.
- A `$((` that no `))` closes is a syntax error, busybox's `missing '))'`; bash reads it
  again as a command substitution holding a subshell, so `$((cmd) 2>&1)` runs cmd.
- `exec CMD >log 2>&1` runs CMD with its redirections made, as both references do; until
  2026-12-27 they were passed over. A CMD that is not there is `exec: CMD: not found`, 127, and
  ends a script with its EXIT trap run, as in both, but not a session, nor under bash's
  `shopt -s execfail` a script.
- `set -v`, and `nemosh -v SCRIPT`, write each line of a script on standard error before what
  it holds runs, comments and blank lines with it, as both references write them as they
  read; a file's lines alone, busybox's, and in bash mode eval's text and `-c`'s too. A
  syntax error ends the script before any line, as it does without `-v`, but in bash mode.
- What `exec` does with only redirections, inside a function, eval, `.` or a group, is
  still in force after it, as in both references: `f() { exec 3>log; }; f; echo x >&3`
  writes to log. Not when the call has redirections of its own: after `f 2>/dev/null`
  f's fd 3 is gone here, where busybox restores only the descriptors the call redirected
  and keeps the rest.

## Applets

All 194 registered applets ship. **Name presence is not option parity**, and the
column that matters is the third one.

Every applet answers `NAME --help` with its options and `NAME --version` with a line,
`ls (nemosh) v1.10.0`, both with status 0, but `echo`, `test`, `[`, `true` and `false`, to
which either is data; `sed --version` is busybox's `This is not GNU sed`. Either is asked for
only where NAME would read an option: not after `--`, not as another option's value,
`grep -e --help`, not after the program that `env`, `nice`, `nohup`, `sudo` or `xargs` runs, nor
after awk's; and `printf`, `expr` and `find` answer only when it is their one argument.

### Devices

The device model exists because Windows has no `/dev`, so the shell provides one,
`/dev/clipboard` among it.

The **descriptor aliases** -- `/dev/stdin`, `/dev/stdout`, `/dev/stderr`,
`/dev/fd/N` -- are not hardware. They name *this shell's* descriptors, which after a
redirect are not the process's, and which its fd table may hold as something that
is not an operating-system file at all: a pipe it made, a buffer, the clipboard.
bash documents both routes for itself, using the platform's special files where
they exist and emulating them where they do not; emulating is what keeps the fd
table authoritative. `device_platform_windows_test.go` holds the model.

`/dev` is a set of names rather than a directory. Each is openable, and since
Stage 1 of `docs/design/device-filesystem.md` each is also *observable*: `test -e`
and `ls -l` answer for it.

| path | read | write | `ls -l` |
| --- | --- | --- | --- |
| `/dev/null` | end of file | discards | `crw-rw-rw- 0,   0` |
| `/dev/zero` | endless zero bytes | discards | as above |
| `/dev/random`, `/dev/urandom` | random bytes | discards | as above |
| `/dev/clipboard` | the Windows clipboard as text | sets it; `>>` appends | as above |
| `/dev/tty` | the console, `CONIN$` | the console, `CONOUT$` | as above |
| `/dev/stdin`, `/dev/stdout`, `/dev/stderr`, `/dev/fd/N` | this process's own descriptor | same | reported as a device |

`ls -l /dev/null` matches busybox-w32 to the column, including the major and minor
numbers where a size would be. Both are zero and honestly so: these are provided
by the shell rather than by a driver.

`/dev/tty` is the console the shell is attached to, opened as the console's own handles, so a
program given `</dev/tty` or `>/dev/tty` -- fzf, zoxide's interactive pick -- has the terminal
itself rather than a pipe, as it would in Git's bash. busybox-w32 has none. With no console, a
service's or a CI runner's, it is Git's bash's `No such device or address`.

`/dev/random` and `/dev/urandom` are the same source. They differ on Linux because
one can block waiting for entropy; Windows has one source that does not block, so
the distinction has nothing to represent. Writing to zero or random is taken and
dropped, as Linux takes it and busybox-w32's `> /dev/zero` does; it was refused.

A name under `/dev` that is none of these is not there, to an applet, a redirection,
`ls` and `test` alike -- `cat: cannot open '/dev/nosuch': No such file or directory`,
`cannot create /dev/nosuch: nonexistent directory` -- as busybox-w32 answers; it was
"unsupported device". `/dev` itself is a directory, so reading it is `Is a directory`.

**`ls /dev` lists, and busybox answers `No such file or directory`.** This is the
one deliberate divergence in the device model, and the reason is discoverability:
without a listing the only way to learn which devices exist is to read this table,
and a shell whose own features are documented rather than visible has hidden them.
`echo /dev/*` expands for the same reason, and `/dev/<TAB>` completes.

`/dev` is read-only -- mode `dr-xr-xr-x` -- because nothing can be created in it.
`/dev/fd` is listed as a name and not enumerated: its contents change with every
redirect, and a listing that depends on how it was invoked is one nobody can rely
on. A name under `/dev` that is not a device -- `/dev/nosuchthing` -- does not
exist, so the namespace has not been made to swallow everything, and nothing lives
under a device: `/dev/null/x` is not a path.

`find /dev`, `du -s /dev` and `grep -r /dev` all work, and `find -type c` selects
the devices. Two notes on the walkers:

- **`grep -r` never reads a device.** `/dev/zero` returns bytes for ever, so a
  recursive grep that read it would not return. GNU grep skips devices when
  recursing for the same reason, and only when recursing: `grep x /dev/clipboard`
  still reads the clipboard.
- **`find /` does not reach `/dev`**, because `/` here is the current drive's root
  -- it resolves to `/c` -- so `/dev` is a sibling top-level name rather than a
  directory inside `/`. On Linux `/dev` is under `/` and a root walk descends into
  it; this is a platform difference rather than a decision, and it is why walking
  the device tree needed no traversal of the real filesystem.

`realpath` answers for a device -- `realpath /dev/../dev/zero` is `/dev/zero` --
because a device has a canonical spelling and canonicalising one is what realpath
is for. A name under `/dev` that is not a device reports `No such file or
directory`.

**`cd /dev` is refused**, and it is the one place this model says no to something a
Linux user can do. A working directory needs a native form, because launching a
child process sets one, and `/dev` has none; a `cd` that succeeded would leave
every external command running in the previous directory while `pwd` said `/dev`.
`/tmp` is the contrast that makes this a rule rather than an inconsistency --
`cd /tmp` works, because `/tmp` has a native mapping behind it. The message gives
that reason rather than saying "not a directory", which would contradict
`test -d /dev`.

A device is not a program: `/dev/null` as a command is refused as not executable,
and a device entry in `PATH` is skipped. A device path passed as an *argument* to
an external program goes through unconverted, which is the argv rule
`docs/design/v0-scope.md` states -- what a Windows program makes of
`/dev/clipboard` is its own business, and converting it would be the MSYS2
behaviour this shell deliberately does not have.

An applet's options may follow its operands, as busybox's getopt lets them: `ls dir -l` is
`ls -l dir`, and `grep TODO *.go -n` numbers its matches. A `--` ends them, and so does the
first operand when `POSIXLY_CORRECT` is set. The applets busybox reads in order still do:
`xargs`, `tr` and `basename`, whose getopt strings begin with `+`, and `dirname`, `head`,
`stty` and `killall`, which read their own.

| Applet | Options implemented | Unknown option is |
| --- | --- | --- |
| `base64` | `-d -i -w`, and GNU's long names for them; wraps at 76 like GNU, `-w0` not at all. `-d` refuses a character outside the alphabet, `invalid input` and 1, as GNU's does, unless `-i`; busybox's skips it and decodes the rest | refused by name |
| `ar` | verbs `x p t r`, GNU's `q` and `d`, plus `-o -v`, GNU's `u`, and `c`, `D` and `U`, taken and ignored; `r` puts a file in the place of the member of its name and adds the rest, a name too long for a header in GNU's table. `s`, the index of an object library's symbols, `ar rcs lib.a x.o`, is the compiler's `ar`'s to make, the one on PATH, and refused with none there; an index an archive had is left out of it when this ar changes it, and that is said | refused by name |
| `ascii` | none; the character table, read down in eight columns | refused by name |
| `arch` | none; the same name `uname -m` gives | refused by name |
| `cal` | `-m -y`, and `[[MONTH] YEAR]`; September 1752 is short, as in every cal. `-j`, busybox's, numbers the days from 1 January, two months to a row for a year, and does not count the days September 1752 left out. Debian's `-3`, the month before and the month after too, laid out as `-y` lays its rows, from December 0 to January 10000 as ncal's goes, and `-1`, the later of the two counting; `-3` with a year and no month is refused in ncal's words | read as a number, so a bad one is refused |
| `dd` | `if= of= bs= ibs= obs= count= skip= seek= conv= status=`, and GNU's `iseek=` and `oseek=`; busybox's `iflag=skip_bytes,count_bytes,fullblock` and `oflag=seek_bytes,append`, and GNU's `sync` and `dsync`, each write on the disk before the next, `nonblock`, `noatime` and `nocache`, which are hints Windows has no use for, and a `B` after a count for bytes; `conv=notrunc,sync,ucase,lcase,swab,noerror,fsync` and GNU's `fdatasync nocreat excl sparse`; `status=none,noxfer` and GNU's `progress`, a line of how much every second and at the end. An unknown operand is refused, where busybox shows its usage | refused by name, and `direct` with the reason: Windows takes only aligned buffers past its cache |
| `ed` | `-s -p`; addresses including `/re/` and marks, and `a i c d p n l = s g v m t j k r w e f q Q h H`. Follows GNU, not busybox. A file whose every line ends in CRLF is read without its carriage returns and written back with them, so `s/$/!/` lands before the ending and a line added is CRLF too; busybox-w32's keeps them in its lines, so a line added there is LF. A mixed file goes back byte for byte. `l` writes every byte that prints nothing as POSIX has it | refused by name |
| `dc` | `-e -f -x`; the stack machine, registers as stacks, `[strings]` and the conditionals. `DC_LINE_LENGTH` is how long a line of digits is, 70 without it and no limit for 0, a digit more than bc's, as busybox's has it. `?` reads a line of standard input and runs it; GNU's `!COMMAND` runs one through `sh -c`, and `!<r`, `!>r` and `!=r` are the tests turned round | refused by name |
| `bc` | the POSIX language; `-s -q -w`, and `-l`, which loads upstream's maths library (gavinhoward/bc's, which busybox's bc ports) and sets scale to 20, so `s c a l e j` answer as busybox's do to the last digit. A number of one digit is that digit whatever ibase is, so `ibase=A` is ten. `read()` takes the next line of stdin, the program's too when that is where it comes from; an obase above 16, to busybox's 999, prints each digit in decimal, POSIX's way; `print` has GNU's escapes, `\n` among them; and `BC_LINE_LENGTH` is how long a line of digits is, 0 for no limit | refused by name |
| `df` | `-h -H -k -m -B SIZE -P -T -t TYPE`, `-a` taken; the last of `-k -m -B` counts, `POSIXLY_CORRECT` counts 512-byte blocks, and blocks round to nearest, all as busybox has them. A drive letter is a filesystem, mounted at its root, and `-T` names what Windows calls it, NTFS or FAT32; a FILE that is not there has no mount point, status 1, as busybox says. GNU's as well: `-t` more than once, `-x TYPE` to leave a type out, either matched without regard to case; `--output[=FIELDS]` and `-i`, GNU's columns as wide as what is in them, the inode fields `-` as GNU prints them for a filesystem with none, Windows keeping no inode count an unelevated session may read; and the long names | refused by name, and a field `--output` has not got |
| `stty` | `size`, `echo`, `-echo`, `sane` (echo, lines and Ctrl-C in the input, and a line feed that returns in the output), `-a`, and `-g`, the console's input and output modes as one word, `1f7:7`, which `stty WORD` puts back, as atuin's init saves and restores the terminal; `raw`, `cooked`, `icanon`, `cbreak` and `isig`, each with a `-` too, which are the console's modes, and `min 1`, `time 0`, `-ixon` and `erase ^?`, which are what a console does; everything else refused by name | refused by name |
| `getconf` | `NAME [PATH]` and `-a`: `_NPROCESSORS_ONLN`, `PAGESIZE`, `LONG_BIT`, `_PHYS_PAGES`, `ARG_MAX`, `NAME_MAX`, `PATH_MAX` and the like; another name is glibc's `Unrecognized variable`, status 2. busybox-w32 has no getconf | refused by name |
| `getopt` | `-o -l -n -q -Q -u -a -T -s`, and the old form where the first operand is the option string; `-s csh` quotes a blank and a `!` for csh as well, as busybox's | refused by name |
| `ipcalc` | `-b -n -m -p -h -s`, and busybox's long options; a non-contiguous netmask is used as given; with neither -b, -n nor -p, an -m or -h is wanted and no NETMASK, asked before the address as busybox asks it | refused by name |
| `groups` | none; one name, the one `id -gn` gives, for oneself or a USER `id` knows | refused by name |
| `killall` | `-l -q`, and a leading `-SIGNAL`; the name is matched whole, not as a pattern | refused by name |
| `crond` | busybox's, for the crontab of who runs it, `$XDG_CONFIG_HOME/nemosh/crontabs/USER` or in `-c`'s DIR: once a minute, by `sh -c` or `SHELL=`'s, at home, with the crontab's variables; one still running is not started again, a crontab changed is read again, and a clock that moves by more than an hour runs nothing for the time between. It stays in the foreground, `-f` or not, and `-b` is refused with `nohup crond &`; `-S` too, there being no syslog. `-l`, `-d` and `-L` are the log's, where what a job prints goes, there being no mail. A second for the same crontab is refused | refused by name |
| `crontab` | busybox's `FILE`, `-`, `-l`, `-e` by VISUAL, EDITOR or vi, `-r`, `-c DIR`, and `-u` for oneself. Lines are five times, or `@daily` and its like and `@reboot`, and a command, or NAME=VALUE; ranges may go round, 22-2, and a `%` is a `%`, busybox's. A line that cannot be read is named and nothing is installed, Debian's, and it is said when no crond is running. Alone it is refused, where busybox reads stdin. busybox-w32's own installs a crontab once: a second is `setegid: Function not implemented`, and `-r` removes nothing | refused by name |
| `inotifyd` | busybox-w32's: `inotifyd PROG DIR[:MASK]...`, the events c, x, y, m, n and d, each `PROG EVENT DIR NAME`, waited for, or printed with `-` for PROG; it ends when every DIR is gone. From ReadDirectoryChangesW, so of a directory and not of what is under it, nor of a file, as there. A colon after one letter is a drive's and no MASK, as there; a MASK letter that is no event is refused, where busybox passes it over, a PROG that is not found ends it, where busybox says nothing, and more changes at once than Windows keeps end it, some being lost | refused by name |
| `jn` | busybox-w32's: `jn DIR JUNC` makes a junction, which needs no privilege; DIR is followed and kept whole, and JUNC must not be there. A share is refused, a junction leading to this machine alone. See **Junctions** | refused by name |
| `link` | none; an existing LINK is refused rather than replaced | refused by name |
| `locale` | glibc's: the variables and what they come to, `-a`, `-m`, and a name's value, `charmap`, `decimal_point`, `d_fmt` and a few more, with `-k` and `-c`. Characters are UTF-8 here and names in byte order whatever the variables say, so `charmap` is `UTF-8`. busybox-w32 has no locale | refused by name; a name it does not know, `unknown name`, status 1 |
| `logname` | none; the login account, which under elevation differs from `whoami` | refused by name |
| `less` | `-N -I -E -F -R -h`; `-S` and `-~`; `-M -m` accepted, the prompt having their line numbers and percentage always; GNU's `+G`, `+g`, `+/PATTERN`, `+?PATTERN`, `+N` and `+F` to start with, a search or line waiting for its line on a pipe; `F` follows the end, a FILE read on past its end as it grows, until ^C; several FILEs are paged one at a time, `:n`, `:p`, `:x`, each kept where it was, where busybox's and this one ran them together. It draws what has arrived while more is coming, and with no terminal it is `cat`, a line written as it comes. `-R` draws colour sequences as colour, as GNU's does -- the attributes, the 16, 256 and RGB colours -- where busybox's takes them out, and a search reads the text without them; any other escape is still its controls, and with no terminal `-R` copies them through. Without it a control character is its letter reversed, ESC a `[`. `LESS` holds options read before the command line's, as GNU's less reads it, each word with its dash or without, so `LESS=R` keeps colour without `-R` and git's `LESS=FRX` is `-F -R -X`; a letter this less has no use for is passed over, an option that takes a value takes the rest of its word, and the variable is read only to page, never when less is `cat`. A tab goes to the next stop of eight and a wide character takes two columns. A long line goes on in the rows below, as in every less, the view moving by rows, and `-S` cuts it at the edge; until 2026-12-27 it was always cut. The left and right arrows move the text by half a screen, and `-S`, `-N`, `-I` or `-~` typed in it turns that option round, GNU's. GNU's `-X` leaves the last screen on the terminal when less quits, the alternate screen never entered, and the prompt row cleared for the shell's; `-K` quits on ^C, while following too, with status 2; `-r` is `-R`; `-i` ignores case unless the pattern has a capital. `-F` with a text that fits writes it without taking the screen at all, as GNU's has since 530, so with `-X` nothing is cleared | refused by name |
| `nproc` | `--all --ignore=N`; the answer never drops below 1 | refused by name |
| `pidof` | `-s -o PID[,PID]`, `-o` more than once, and `%PPID` for the shell that ran pidof, as busybox's; the name is matched whole, not as a pattern | refused by name |
| `truncate` | `-s SIZE` with `K M G` and `KB MB GB`, and before it GNU's `+` `-`, `<` at most, `>` at least, `/` and `%` down and up to a multiple; `-r FILE`, that file's size, and `-c`; and their long names | refused by name |
| `sync` | none; on Windows each volume is flushed, which takes an elevated session, as busybox-w32's does | ignored with every other argument, and that is said, as busybox's plain `sync` says it |
| `shred` | `-f -u -z -n N -s SIZE`, `-v -x` taken, and GNU's long names; random passes then zeros, each flushed, and `-s` past the end too. A FILE that cannot be opened ends it, as busybox's xopen does | refused by name |
| `fsync` | `-d`, which is the same here; on Windows a file that cannot be written passes unflushed, as busybox-w32's does | refused by name |
| `ts` | `-i -s`, and a strftime FORMAT operand, with either as without, in which `%.S`, `%.s` and `%.T` are the time with its millionths | refused by name |
| `reset` | none; on a terminal busybox-w32's sequence, then `stty sane`, and nothing when its output is not one | not read, as busybox reads none |
| `pipe_progress` | none; the input passes through whole, a dot on stderr for each read that comes in a later second than the one before, and a newline at the end, as busybox's | not read, as busybox reads none |
| `ttysize` | none; `[w] [h]` operands, and `80 24` without a terminal, as busybox's | an operand like any other, which prints nothing |
| `unlink` | none; a directory is refused | refused by name |
| `usleep` | none; a microsecond count | read as a number, so a bad one is refused |
| `uuidgen` | none; a version 4 identifier from a cryptographic source | refused by name |
| `uptime` | `-s`, the time the machine started, and procps-ng's `-p`, how long in words, `up 2 weeks, 3 days, 22 hours, 15 minutes`, counted as its sprint_uptime counts them; `--pretty` and `--since`. The line is busybox's, ` 06:26:42 up 23 days,  7:15,  load average: 0.00, 0.00, 0.00`. Windows keeps no load average, and busybox-w32 says 0.00 for each, as this does there | refused by name |
| `base32` | `-d -i -w`, and GNU's long names for them; wraps at 76 like `base64` | refused by name |
| `cksum` | none; `<crc> <size> <name>`, the POSIX CRC | refused by name |
| `crc32` | none; eight hex digits, the IEEE CRC | refused by name |
| `basename` | `-a -s`, GNU's `-z` and long names, and the `basename PATH [SUFFIX]` form, a third operand refused | refused by name |
| `bzip2`, `bunzip2`, `bzcat` | `-c -d -f -k -t -z -s -q -v -1`..`-9` and bzip2's long names, and `-` for standard input; bzip2 compresses at 9 unless a level says otherwise, as busybox's does, through dsnet/compress, the standard library having only a reader | refused by name |
| `xz`, `unxz`, `xzcat`, `lzma`, `unlzma`, `lzcat` | `-c -d -z -f -k -t -l -q -v -e -0`..`-9`, `-T N`, `-S SUFFIX`, `-F xz\|lzma`, `-C none\|crc32\|crc64\|sha256` and xz-utils' long names, and `-` for standard input. They compress, where busybox's only read: a level is how far back the encoder looks, 256 KB to 64 MB, and one thread does it whatever `-T` says. A stream cut short is `corrupted data` and an lzma header that will not read `bad lzma header`, busybox's words; data that is not xz at all is `invalid magic`, where busybox's xzcat writes nothing and exits 0. A FILE named .xz is passed over by xz, status 2, as xz's own does. Through ulikunitz/xz | refused by name |
| `cat` | `-n -b -v -e -t -A`, `-u` taken and ignored, and GNU's `-s`, which prints a run of empty lines as one, across files, a line ending in CR not being empty; GNU's long names, `--number`, `--number-nonblank`, `--show-all`, `--show-nonprinting` and `--squeeze-blank` | refused by name |
| `chown`, `chgrp` | GNU's: `[OWNER][:[GROUP]]`, `-R -h -v -c -f`, `--reference=FILE` and the long names; `-H -L -P` taken, a link met on the way never followed. root and 0 are the Administrators group, whose files `ls -l` shows as root's, this session's account and its number itself, and another name one Windows knows. A file that is the OWNER's already is left as it is; an ordinary session may give a file to no one else, `Operation not permitted`, and one run as administrator to anyone. `-R` of a whole drive is refused without `--no-preserve-root`. busybox-w32 has neither | refused by name |
| `chmod` | `-R -c -v -f`, GNU's long names and `--reference=FILE`; octal and symbolic modes, `u+x,go-w`, and options after the operands unless `POSIXLY_CORRECT` is set. On Windows only the owner's write bit is kept, as the read-only attribute | read as the MODE, as busybox reads `-w`, so `-Z` is an invalid mode |
| `clear` | none; it writes `ESC[H ESC[J`, as busybox-w32's does, and Ctrl-L at the prompt writes the same | refused by name |
| `cmp` | `-s -l -n`, `--bytes --quiet --silent --verbose`, FILE2 stdin when it is not given, and SKIP1 SKIP2 with K M G; `a b differ: byte 5, line 2` on stdout, and `cmp: EOF on FILE` on stderr, as busybox's editors/cmp.c has them; 0 the same, 1 different, 2 trouble | refused by name |
| `comm` | `-1 -2 -3`, and GNU's `-z`, `--output-delimiter=STR`, `--total` and `--check-order`; without the last a file out of order is not said to be, as busybox says nothing | refused by name |
| `expand` | `-t -i`, `--tabs --initial`, columns counted in the cells a terminal draws | refused by name |
| `ftpget` | `-c -u -p -P -v`; a LOCAL of `-` is standard output, as busybox's. `-c` continues a local file that is there and not empty with SIZE, REST and RETR, appending, as busybox's does, and fetches the whole file when the server will not start there; a file that is not there is fetched whole, where busybox's ends at its `stat` | refused by name |
| `ftpput` | `-u -p -P -v -c`, `-c` doing nothing, as busybox's; a LOCAL of `-` is standard input, as busybox's | refused by name |
| `factor` | none; numbers from operands or stdin | refused by name |
| `fold` | `-w -s -b`, and GNU's long names, `-w` from 1 to 10000 as busybox's reads it; columns counted as busybox's adjust_column counts them, a tab to the next multiple of eight, a backspace back one, a carriage return to the start, and `-b` every byte one; a UTF-8 character is one column, where busybox-w32's build counts its bytes | refused by name |
| `flock` | `-s -x -u -n`, and their long forms; `flock FD`, a descriptor the shell holds, `exec 9>lock; flock -n 9`, and `flock FILE [-c] PROG ARGS`, which runs a command, a function or builtin too, or with `-c` a line of shell text, while FILE is locked. A builtin, since both forms need the shell. `-n` and a lock held elsewhere is 1, said nothing of. On Windows the lock is LockFileEx's on one byte far past any data: a Windows lock is mandatory, and busybox-w32 locks the file's bytes, so under `flock f cat f` the command cannot read f, and an empty lock file it locks not at all, so two flocks of one both go ahead. So this flock and busybox-w32's, holding one file, do not keep each other out | refused by name |
| `free` | `-b -k -m -g -h`, the first of them given choosing the unit as busybox's first argument does, values rounded to the nearest and `-h` in busybox's `63.7G`; busybox's columns, free being memory with nothing in it, the standby list the cache's, and available the two together. Swap is what the page file adds, none without one. procps-ng's `-t`, a Total row of memory and swap, `-w`, buffers and cache apart (buffers zero, Windows keeping none apart from its cache), `-s SEC` and `-c N`, the table again every SEC seconds or N times, a blank line between, and the long forms | refused by name |
| `cpio` | `-t -i -o -d -m -v -u -0 -F -H -L -R USER[:GROUP]`, GNU's `-p DIRECTORY`, `-O` and `-I`, and busybox's long options, `--quiet` and `--to-stdout` among them; `newc`, its CRC variant, `odc` and the old binary format, which GNU's writes unless told, are read, and `newc` and `-H odc` written, `-o` needing the `-H`; `-o` wins over `-t`, and `-t` over `-i`, as in busybox. `-H` takes its format spelled out, as GNU's does; busybox's takes its first letter, `-H n` | refused by name |
| `cp` | `-a -d -P -L -H -p -f -i -n -l -s -T -t -u -v -r -R`, and busybox's long forms; GNU's `--preserve[=LIST]` and `--no-preserve=LIST`, mode, ownership, timestamps, links or all, read in order with `-p` and `-a`, `links` keeping a file with two names one file in the copy, and `-a` is GNU's `-dR --preserve=all`, links too; `context` and `xattr` asked for by name are refused, GNU's words for the first, and passed over under `all`; GNU's `-b`, `--backup[=CONTROL]` and `-S SUFFIX`, what is replaced renamed first, `NAME~` or `NAME.~1~`, as `VERSION_CONTROL` and `SIMPLE_BACKUP_SUFFIX` have it too, `--update=older\|none\|all` and `--strip-trailing-slashes`; `--reflink` and `--sparse` taken with `auto` and `never` and refused with `always`; a file is never copied onto itself, and a destination that is there is replaced, read-only or not, as busybox-w32 replaces it. `-r` follows symbolic links and junctions, where busybox copies them as links, making one needing a privilege on Windows; a link back to a directory being copied is `cannot copy cyclic symbolic link`, GNU's words, and the rest is copied. A file of 4 MiB or more is copied by CopyFile2 on local drives, and a megabyte at a time to or from a share, so that a copy a lost link cuts short is a short file, as busybox's is, and Ctrl-C ends it at the next megabyte | refused by name |
| `cut` | `-b -c -f -F -d -O -s -D -n`, `--output-delimiter`, and GNU's `--complement`, what LIST does not name, `-z` and long names; `-c` counts bytes, as busybox's does, `-F` splits where an extended regular expression matches, and a `-d` of a newline cuts lines | refused by name |
| `cygpath` | `-u -w -m -a -p` and their long forms: Git for Windows' cygpath, MSYS2's, over this shell's path model, as Git's 3.6 converts each -- `-u` `/c/Users`, the default, `-w` `C:\Users`, `-m` `C:/Users`; a relative path respelled unless `-a`; `-p` a list, a Unix one at `:` for `-w` and `-m` and a Windows one at `;` for `-u`. For a script written for Git's bash, as zoxide's init is. busybox has none. `/usr/bin` is this model's, not Git's install | refused by name, Git's `-l -s` and its special folders among them |
| `date` | `-d -D -I -r -R -u`, busybox's long forms and GNU's, `--iso-8601[=PRECISION]` and `--rfc-3339=PRECISION` among them; TIME in every form busybox's parse_datestr reads, and where none reads it GNU's, all of parse_datetime's: `2020-01-01T00:00:00Z`, `20200101`, `1/2/2020`, `Jan 1, 2020`, `1 Jan 2020 3pm`, a mail's `Wed, 01 Jan 2020 00:00:00 +0000`, `@1.5`, a zone by name or offset or a `TZ="..."` before it, and the relative items, `yesterday`, `N UNIT [ago]`, `next`/`last`/`this` UNIT or day of the week, a day of the week alone. A number with a sign after a time is its zone, so `10:00 +1 day` is 10:00 +01:00 and a day on, GNU's. busybox's reading comes first where both have one: 30 February is 1 March, and an empty TIME is an invalid date. `J` for local time is not read. `%N` in FORMAT, with glibc's flags and widths, `%-d %_H %^a %10Y`, and `%q`. Setting the clock, `-s` or a TIME operand, is refused, as it takes an administrator and Set-Date does it; busybox-w32 sets it | refused by name |
| `diff` | `-u -U -q -s -i -w -b -B -d -N -L -T -t -a -r -S`, `--binary` taken, files being read as bytes, GNU's `-x PATTERN` and `-X FILE`, `-y` and `-W`, `--suppress-common-lines`, `--left-column`, `--color` and GNU's long names for the letters; unified unless `-y`; the edit script found as busybox's is, by its Unix diff of Hunt and McIlroy ported -- lines classed by its hash, stone trying at most max(256, √n) lines of a class but under `-d` -- so the output is busybox's, and memory is linear in the lines; `-i` lowers A to Z alone; two directories compared as busybox's diffdir does (`Only in`, `Common subdirectories`, `-r`, `-N`, `-S`), and a directory against a file as the file of that name in it; a last line without a newline is another line, and said to have none; files holding a NUL only `differ`, but under `-a`; `-w`, `-b` and `-B` read lines as busybox's read_token does, so `-w` passes over all white space, `-b` a change in how much of it there is, and `-B` a hunk of empty lines only | refused by name |
| `dirname` | GNU's `-z`; every NAME, as GNU's takes them, for `xargs dirname`, where busybox's refuses a second | refused by name |
| `dos2unix` | `-u -d`; converts **in place** with a file operand | refused by name |
| `du` | `-a -s -d -c -h -k -m -b -l -x -H -L`; what the filesystem allocated, in kilobytes, each directory printed after what it holds and in the order it lists them. A directory and a file with several links are counted once unless `-l`, and a junction is a link as a symbolic link is. On Windows a plain file's size and identity are what its directory's listing says, with no stat, which can be behind a write still under way, as Explorer's are; busybox stats each. Of `-h -k -m`, `-H -L` and `-s -d` the last wins. GNU's long options as well: each letter's (`--max-depth=N`, `--summarize`, `--all`, `--total`, `--human-readable`, `--bytes`, `--count-links`, `--one-file-system`, `--dereference`, `--dereference-args`), and three busybox's has not got: `--apparent-size`, what files hold rather than what they take, rounded up to the unit at the end as GNU's is; `--exclude=PATTERN`, an entry whose name, or for a pattern with a slash the path printed, matches, counted nowhere; and `-X FILE` or `--exclude-from=FILE`, its patterns a line each | refused by name |
| `echo` | `-n -e` | treated as text, which is what `echo` does |
| `env` | `-i -0 -u` and a lone `-`, their long forms, GNU's `-C DIR` and `-S STRING`, split as GNU's splits it, quotes, escapes, `${NAME}` and a comment read, and `NAME=VALUE command`: an applet, or else a program, looked for on the PATH env gives it and launched by the shell, as a command is. A script's `#!/usr/bin/env NAME` does not come here: NAME is found as `#!/usr/bin/NAME` is, this shell for `sh`, an applet, then a program on PATH | refused by name |
| `expr` | none; every argument is a term, and busybox's `quote WORD` and GNU's `+ WORD` make a value of one that is an operator or a function | read as a term, so a bad one is a syntax error |
| `find` | `-name -iname -path -ipath -wholename -regex -type f\|d\|l\|c\|b\|p\|s -size -mtime -atime -ctime -mmin -amin -cmin -newer -anewer -cnewer -newerXY -empty -perm -inum -samefile -links -user -group -uid -gid -fstype -executable -prune -quit -print -print0 -printf -ls -exec -ok -delete -maxdepth -mindepth -depth -xdev -follow`, `-H -L -P` before the PATHs, and the operators `-a -o ! -not -and -or ( )`. `-newerXY`, `-anewer`, `-cnewer`, `-fstype` and `-ls` are GNU's: a TYPE is Windows' name in any case, `ntfs`, `fat32` (or `vfat`), `exfat`, which `-printf`'s `%F` prints; X and Y of `a B c m`, Y `t` for a date read as `date -d` reads one, `c` and `B` the creation time; `-ls` the fields `-printf` gives, in GNU's columns | refused **before the walk** |
| `zgrep`, `zegrep`, `zfgrep` | gzip's zgrep, which busybox has not got: grep's options but `-r`, which is refused as gzip's refuses it, over FILEs whose data, when it begins with gzip's, bzip2's or xz's magic, is read through zcat's decompressor and otherwise as it is, as `gzip -cdf` passes it; standard input as well. A fault in the data names its FILE | refused by name |
| `grep`, `egrep`, `fgrep` | `-i -n -v -r -R -l -L -c -q -w -x -F -o -s -h -H -E -G -m -A -B -C -e -f -a -I`, and GNU's `--include`, `--exclude` and `--exclude-dir` for what `-r` reads, `--color[=WHEN]`, which colours as GNU's does, `auto` at a terminal only, `--binary-files=TYPE`, and GNU's long name for each letter, `--ignore-case`, `--count`, `--max-count=N`, by any beginning no other shares. A binary file -- a NUL in it -- that matches is said to on stderr, `grep: FILE: binary file matches`, as GNU 3.5 and later say it, rather than printed; `-a` prints it and `-I` reads it as holding no match. busybox has none of these. A pattern is a POSIX basic expression, with GNU's `\+ \? \| \w \s \b \< \>` and back-references, unless `-E`, or `-P`, Perl's syntax as PCRE reads it: `\d \w \s \h \b`, lazy and possessive counts, `(?i)` and `(?x)`, named groups, `(?=` `(?!` `(?<=` `(?<!`, `\K`, back-references by number and by name, atomic groups, `\Q...\E` and `\p{Han}`. RE2 matches what it can read in a line of ASCII, and a matcher of this project's the rest; there a word is Unicode's and `\d` 0 to 9, as GNU's is with PCRE2 10.43. Recursion, conditions, `\X` and `(*VERB)` are refused by name, and a pattern that goes back over a line past PCRE's limit is said to, status 2. `--line-buffered` is taken: each line is written as it is found anyway. GNU's `-z`/`--null-data` reads and writes lines ended by a NUL, which then makes nothing binary, and `-b`/`--byte-offset` puts each line's offset, or with `-o` each match's, before it, a CRLF counted as the two bytes it is. `egrep` is `grep -E` and `fgrep` is `grep -F`, as in busybox | refused by name |
| `gzip`, `gunzip`, `zcat`, `uncompress` | `-c -d -f -k -t -l -n -N -r -q -v -S SUFFIX -1`..`-9` and GNU's long names, and `-` for standard input; zcat's and uncompress's data chooses gzip, compress's .Z, bzip2 or xz by its first bytes, as busybox's zcat does, and gunzip reads a .Z too. Nothing writes one. The file made has the other's time, in all three families, as GNU's programs keep it; busybox's has its own. A FILE that is not compressed is said and the next one read, status 1 at the end, as GNU's gzip does; busybox's stops at it | refused by name |
| `hd`, `hexdump` | `-b -c -d -o -x -C -v -e -f -n -s`, each format added in the order given; `-e`'s units and every conversion busybox's dump takes, `%_a %_A %_c %_p %_u` among them; `hd` is `-C` first | refused by name |
| `httpd` | `-p -h -a -v`; `-f` accepted, this always runs in the foreground; `-c FILE`, busybox's httpd.conf, `H: I: A: D: E404: /path:user:password .ext:type`, `P:` and `*.ext:` refused, and `-r REALM`; a file's type by its extension from busybox's table and a web page's, not the registry's; `-d STRING` and `-e STRING`, busybox's, which write a string decoded from a URL or encoded for a page and serve nothing | refused by name |
| `zip` | Info-ZIP's: `-r -q -j -D -@ -0`...`-9` and `-x PATTERN...` to the next option, `*` crossing `/`; `  adding: NAME (deflated N%)`, `(stored 0%)` where deflating would not make an entry smaller; `.zip` added to a name with no extension; an archive there updated, its other entries copied as they are and a name in it again `updating:`; a NAME that matches nothing warned of, `Nothing to do!` status 12; an ARCHIVE of `-` is standard output, a NAME of `-` standard input, and `-@` reads NAMEs from it; a file that cannot be read is passed over, status 18, and two that would have one name are refused, 16. The percent is this deflate's, not zlib's. busybox-w32 has unzip and no zip | refused by name |
| `make`, `pdpmake` | busybox-w32's, which is pdpmake: `-C DIR -f FILE -n -k -S -i -s -q -t -e -r -p -x PRAGMA --posix`, `-j JOBS` accepted, macros and targets mixed on the command line. POSIX's make with `:=`, `::=`, `:::=`, `+=`, `?=` and `!=`, `ifdef`, `ifndef`, `ifeq`, `ifneq` and `else`, `include` and `-include`, each file made first where there is a rule for it, double-colon rules, wildcards, `lib(member)`, `$^` and `$+`, the D and F forms, `$(X:.c=.o)` and `$(X:%.c=o/%.o)`, and suffix rules that chain, busybox's built in; `.POSIX:` first in the makefile, or `--posix`, keeps to POSIX's alone. Each command is `sh -c`, in this binary's shell. **`make` is left to a make on `PATH`**, which is GNU's, almost always, as most makefiles are; `pdpmake` is always this one, and is `$(MAKE)` where the two differ. GNU's functions and pattern rules are refused by name, where busybox's expands `$(wildcard *.c)` to nothing and makes a file called `%.o`. An `else ifeq` that is false skips its lines, and `ifeq (a, b)` leaves out the blank, as GNU's do; busybox's takes the first's lines and refuses a second blank. A target half written when Ctrl-C stops its command is removed, as pdpmake removes it elsewhere and busybox-w32's cannot | refused by name |
| `man`, `apropos`, `whatis`, `info` | this shell's own help as man-db would put it: `man NAME` is `help NAME`, paged by less on a terminal; a SECTION answers for 1 and 8; `man -k` and `apropos` search names and summaries by regular expression, `man -f` and `whatis` a name, in man-db's `NAME (1)               - description`; `-a` is taken, there being one page, and `-w` prints where it is, this program's path; a page that is not here is `No manual entry for NAME`, status 16. `info` is the same, as GNU info falls back to a man page. busybox-w32's man formats man pages, of which Windows has none | refused by name |
| `mdcat` | nemosh's own, which busybox has no counterpart to, with the Rust mdcat's spellings where it has them: `-c -C -P -p -w N`, `--color[=WHEN]`, `--columns=N`, `--theme=dark` or `light`. CommonMark 0.31.2 with GitHub's tables, task lists, strikethrough, autolinks, footnotes and alerts -- the 652 and 24 examples of the two specs all parse as they say, and the 29 of cmark-gfm's 30 extension tests that cmark-gfm itself passes, the 30th's expectation being older than its own footnote fix (`tests/commonmark`) -- drawn as Codex's TUI draws an answer: headings keep their `#`, bullets, task boxes, `> ` quotes, `———` rules, code highlighted where its language is one the editor knows, `text (url)` links, and tables in Codex's grid or, too narrow for it, as records. A footnote reference is `[1]` and the footnotes come last, under a rule, which Codex does not draw; an alert, `> [!NOTE]`, is a quote titled `Note`, its bar in the colour GitHub gives it. Catppuccin Mocha's colours, or Latte's, on a terminal only unless `-C`; NO_COLOR turns off auto. More than a screenful at a terminal is paged by `less -R` | refused by name |
| `tput` | ncurses', with xterm-256color's terminfo, the VT dialect the Windows console speaks, whatever TERM says: `setaf`, `setab` in their three ranges, the attributes, `sgr0`, `clear`, `el`, `ed`, `cup`, `hpa`, `vpa`, the cursor's moves and modes, `smcup`, `rmcup`, `longname`; `cols` and `lines` from COLUMNS and LINES, the terminal, or 80 by 24; `colors` 256; `-T` xterm-256color or xterm. An unknown capability is status 4 | refused by name |
| `tty` | coreutils': `-s`; `not a tty` and status 1 from a file or a pipe. A terminal's name is `/dev/tty`, whichever console it is, since Windows gives one no path of its own and that one opens it | refused by name |
| `file` | file(1)'s, in Debian's libmagic 5.44's words: `-b -i -L -N -h`, `--mime-type` and the long names; text by ascmagic's classes -- ASCII, `Unicode text, UTF-8 text`, the BOM and UTF-16 forms, ISO-8859 -- with its line terminators, very long lines, escapes and overstriking; a script by its `#!`; a Windows executable in full as the msdos magic says it, the subsystem, machine, `(stripped to external PDB)`, Mono/.Net and the sections; an ELF's class, byte order, type, machine and ABI; gzip, bzip2, xz, zstd, zip, 7-zip, tar, PNG, GIF, JPEG, WebP, PDF and SQLite by their first words and the header fields named. What libmagic says beyond those -- an ELF's linking, an SQLite file's version, a JPEG's density -- is left out rather than guessed at. The names are aligned after their colons. busybox-w32 has no file | refused by name |
| `pstree` | psmisc's: `-p -a -c -A -U -l -n -T` and a PID, drawn as dump_tree draws, the first child on its parent's line, identical siblings folded into `N*[...]`, other threads as `{name}`; UTF-8 on a terminal and ASCII into a pipe, lines cut at COLUMNS, the terminal or 132 with a `+` but with `-l`. Parentage is proc.Tree's, a parent older than its child, since Windows reuses a pid and keeps an orphan's. Threads stay folded under `-p`, having no tid to show. `pstree USER` is each tree whose topmost process is that user's, a process whose owner Windows will not show being nobody's. busybox-w32 has no pstree | refused by name |
| `column` | util-linux's: `-t -x -L -d -s -o -c -R -N -l` and the long names; without `-t` the lines filled into columns down and then across, or across with `-x`, tab stops apart, as wide as `-c`, the terminal, COLUMNS or 80 says; with `-t` a table split at runs of white space or at each of `-s`'s characters, so an empty field stays one, joined by two spaces or `-o`, the last column not padded; widths counted in display columns. busybox-w32 has no column | refused by name |
| `ping` | iputils': `-c -i -W -w -s -t -q -n -O -4 -6`, by IcmpSendEcho2 and Icmp6SendEcho2, which need no administrator; iputils' words, a reply's time to three places under a millisecond, two under ten, one under a hundred, `From X icmp_seq=N Destination Host Unreachable`, the statistics after a blank line with the loss as `%g` writes it and rtt min/avg/max/mdev to the microsecond, timed by QueryPerformanceCounter, Windows reporting a round trip in whole milliseconds. A name is looked up and each reply named but with `-n` or an address for HOST; an IPv6 reply has no `ttl=`, Windows not saying its hop limit. An echo is waited for `-W` seconds or an interval's, a second at least, where iputils waits until the end. Status 0, 1 when nothing answered, 2 on an error. busybox-w32 has no ping; it takes the name of Windows' PING.EXE, which still runs as `ping.exe`, and a second word or `/t` is pointed to it | refused by name |
| `lsof` | Victor Abell's: `-i [46][PROTOCOL][@HOST][:PORTS]`, `-sTCP:STATE`, `-t`, `-P`, `-n`, `-w`, `FILE`, and `-p`, `-c` and `-u` under `-a`. The sockets are `ss`'s, from Windows' tables, one no process owns, a TIME-WAIT, left out; who has a FILE open is asked of the Restart Manager, which needs no administrator and says nothing of a directory. FD and DEVICE are `-`, there being no descriptor to name, and a blank in a program's name is `\x20`, as lsof writes it, so the pid is the second field. Every file a process has open is told only to an administrator's tools, so `lsof` alone, and `-p PID` without `-a` and `-i`, are refused with the reason; so are `+D`, `-F` and `-r`. Status 1 when something asked for is not found. busybox-w32 has none | refused by name |
| `ss` | iproute2's: `-t -u -l -a -n -p -4 -6 -H`, from GetExtendedTcpTable and GetExtendedUdpTable, which say who owns every socket without an administrator; the Netid column when both kinds are listed, UDP first; by default the connected sockets but TIME-WAIT and SYN-RECV, `-l` the listening ones, which for UDP are all, `-a` every one; ports named from Windows' services file but with `-n`; `-p` `users:(("NAME",pid=N))`, there being no fd. Recv-Q and Send-Q are `-`, Windows saying them of no socket without an administrator's tracing; the columns are as wide as what is in them, where ss widens them to the screen. `-s` and a filter expression are refused with the reason. busybox-w32 has no ss, and Windows' netstat answers `-tulpn` with its usage | refused by name |
| `ip` | iproute2's, to read with: `address`, `link`, `route` and `neigh` and their beginnings, `show [dev] NAME`, `route get ADDRESS`, `-4`, `-6`, `-br`, `-o` and `-s`, whose counts Windows does not keep are `-`, field by field as ipaddress.c and iproute.c print them, from GetAdaptersAddresses and GetIpForwardTable2; adapters under the names Windows gives them, `-br`'s columns counted in display columns. No qdisc, group or qlen, Windows having nothing behind them; UP and LOWER_UP are the link's state, Windows keeping no administrative one apart. The routes are Linux's main table's -- own host routes, broadcasts, multicast and the loopback's left out -- with the route's and the adapter's metric together. A change is refused with the PowerShell command that makes it, and another object by name. busybox-w32 has no ip | refused by name |
| `hostname` | Debian's: the DNS host name, `-s` cut at a dot, `-f` the fully qualified name, `-d` the domain, `-i` what the name resolves to, `-I` every address of every adapter that is up but the loopback's and IPv6's link-local ones, the IPv4 ones first, `-A` their names, each followed by a space as Debian prints them, and the long names; busybox-w32 has no hostname. It takes the name of Windows' `hostname.exe`, which prints the name alone and still runs as `hostname.exe`. Setting the name, `NAME` or `-F`, is refused: it is Rename-Computer's, an administrator's, with a restart; `-y` too, Windows having no NIS domain | refused by name |
| `head` | `-n -c -q -v`, GNU's `-z` and `--lines --bytes --quiet --silent --verbose`, the `-N` form, and an attached value (`-n2`); a count may end in `b`, `k` or `m`, for 512, 1024 or 1048576, as busybox's | refused by name |
| `id` | `-u -g -G -n -r`, their clusters and GNU's long names, for oneself or a USER, which is root or this session's account, the two busybox-w32's passwd has, and any other `unknown user`; `-r` is the same id, Windows having no real one apart, and alone is refused as busybox refuses it | refused by name |
| `install` | `-c -d -D -p -s -v -o -g -m -t` and busybox's long forms, and GNU's `-b`, which busybox takes and ignores, `--backup[=CONTROL]`, `-S` and `-C`, a DEST with the same bytes left as it is; the mode is 0755 or `-m`'s, whatever the umask. `-o` and `-g` take a number or a name, on Windows this session's account or root, and change nothing there, as busybox-w32's chown does not. `-s` runs the strip on PATH, and one that fails, or that is not there, leaves the copy and the status 1 | refused by name |
| `ln` | `-s -f -n -b -S -v -T`; `TARGET... DIR`, and a lone `TARGET` linked into the working directory; and GNU's `-t DIR`, `-i`, `-r`, a symbolic link holding the way from it to its target, `-L`, `-P`, `--backup[=CONTROL]` and long names | refused by name |
| `iconv` | `-f -t -l -c -o` | refused by name |
| `join` | `-a -v -e -o -t -1 -2 -j`; two files sorted on their join fields, merged a key at a time as busybox's are, so lines out of order are not paired | refused by name |
| `ls` | busybox-w32's: `-1AaCxdgLHRFplinshrSXvctuQqk`, `-w N` (0 for no limit), `-T N`, `--full-time`, `--group-directories-first`, `--color[=always\|never\|auto]` in busybox's three colours, or with `LS_COLORS` set in GNU's way, by type and by suffix (`tw`, `ow`, `st`, `su`, `sg`, `ca` taken and not applied, Windows having none of those bits), and GNU's `--time-style=full-iso\|long-iso\|iso\|locale\|+FORMAT`, a newline in FORMAT parting the format of an old file from that of a recent one, and GNU's `--sort=none\|time\|size\|extension\|version`, `--time=atime\|ctime\|birth\|mtime` and their kin, `-U`, `-m`, `-b`, `-I PATTERN`, `--hide=PATTERN`, `-B`, `-o`, `-G`, `-f`, `-N`, `--format`, `--indicator-style`, `--file-type`, `--block-size=SIZE`, `--si` and `--zero`, and the long names of the letters, `--all`, `--reverse`, `--human-readable` and the rest, by any beginning no other shares; of `-C -x -l` the last wins, columns are as wide as busybox's, `total` counts blocks, and a directory's links on Windows are two and its subdirectories. The mode column is made up as `stat`'s is, busybox-w32's: read and write for everyone less the umask's group and other write, and run for a directory or a program. A file Windows calls hidden is left out of a directory's listing as a name with a dot is, busybox-w32's way, Explorer's and dir's: `-a` and `-A` list it, and `-aa` and `-AA` list it unless it is a system file too; a file named is listed whatever it is | refused by name |
| `micro` | `-H -R`; one file at a time | refused by name |
| `mkdir` | `-m -p -v` and their long forms; `-v` names each directory made, a parent with its slash | refused by name |
| `mktemp` | `-d -q -u -t -p DIR`, and a template of at least three X's, text after the last X kept as its suffix, as GNU keeps it; GNU's `--suffix=SUFFIX`, refused with a directory in it or after a template not ending in X whatever `-q` says, `--tmpdir[=DIR]`, `--directory`, `--dry-run` and `--quiet`; the name is printed as its directory was written, `-p .` giving `./tmp.AbCdEf` | refused by name |
| `mv` | `-f -i -n -T -t -v` and busybox's long forms, and GNU's `-u`/`--update`, which moves only over an older file or where there is none and says nothing of one it leaves, `-v` or not; GNU's `-b`, `--backup[=CONTROL]`, `-S SUFFIX` and `--strip-trailing-slashes`, as `cp`'s; of `-f -i -n` the last wins, and a read-only destination is replaced as busybox-w32 replaces one. Across volumes each file is copied by CopyFile2 with its alternate data streams, attributes and time, what a rename keeps, and Ctrl-C ends the copy | refused by name |
| `nano` | `-H -R`, and `+LINE`, `+LINE,COLUMN` or `+,COLUMN` before the file, as nano's; one file at a time | refused by name, and `+/STRING` |
| `nc` | `-l -p -w`, and netcat-openbsd's `-z`, whether each PORT or range LOW-HIGH takes a connection, nothing sent, status 0 when any does, and `-v`, said on stderr in openbsd's words; `-e` **refused by name** | refused by name |
| `nl` | `-b a\|t\|n\|pBRE -i -s -v -w -p` and their long forms; numbers carry on from one file to the next, and `pBRE` is GNU's | refused by name |
| `nice` | `-n N`, `--adjustment=N`, `-N`, coreutils', and with no command its own nice value; the command starts in the priority class Cygwin takes the value for: 12 to 19 idle, 4 to 11 below normal, -4 to 3 normal, -12 to -5 above normal, -19 to -13 high, and a class reads back as 16, 8, 0, -8 or -16. An applet is started as a program, a priority being a process's; 125, 126 and 127 as coreutils' | refused by name |
| `renice` | util-linux's: `N PID...`, `-n N`, the value itself where busybox's -n adds it, `--relative N`, `-p`; the value it had and the one it has are said, by nice's classes | refused by name, `-g` and `-u` with `pgrep -u` in their place |
| `nohup` | none, as busybox's, which busybox-w32 does not build: a terminal on stdin becomes the null device, one on stdout `nohup.out`, appended to here or else in `$HOME` and said on stderr, and one on stderr stdout; 127 for a command not found, as busybox's. The command leaves every Job Object that lets it, as an sshd session does, which ends everything in it when it closes, and runs on a console of its own that no one sees, so neither the session's end nor its console closing ends it; where a Job Object lets nothing leave, that is said and the command runs all the same. An applet runs as this program launched with its name. KILL of a `nohup ... &` job ends nohup and not the command, which has left the job | not read, as busybox reads none |
| `od` | `-a -b -c -d -D -f -h -H -i -I -l -L -o -O -B -s -x -X -v`, `-t` of every kind and size busybox's has (`d o u x` of 1 2 4 8 bytes or `C S I L`, `f` of 4 or 8 or `F D`, `a`, `c`, and `z` after), `-A -N -j -S -w`, their long forms, and `--traditional`'s OFFSET and LABEL; each type a line of its own, several in columns as GNU od lays them out | refused by name |
| `paste` | `-s -d`, and GNU's `-z` and long names; the delimiter list cycles, its escapes read as busybox's (`\t`, `\n`, `\\`, and `\0` for no delimiter) | refused by name |
| `pgrep` | procps-ng's `-l -a -x -v -f -u -U -n -o -c -d -i -P PPID`, `-e` taken; a regular expression on the process name, or with `-f` the command line, which `-P`, `-u` or `-U` make optional. A process whose command line or owner Windows will not show is matched by its name under `-f`, printed by its name under `-a`, and chosen by no `-u` | refused by name |
| `pkill` | `-x -v -e -l -f -u -U -n -o -i -P PPID` and a leading `-SIG`; selects as `pgrep` does. `-e` says `NAME killed (pid N)`, and `-l` lists the signals | refused by name |
| `patch` | `-R -u -p -i -N -E -f -g`, `--dry-run` and busybox's long forms; `[ORIGFILE [PATCHFILE]]`; a /dev/null side creates or empties a file, and without -p a name is its last component; no fuzz | refused by name |
| `posixpath` | none | treated as a path operand |
| `printenv` | GNU's `-0`, before the first NAME | treated as a variable name |
| `ps` | procps-ng's: `-e -A -f -o -p -q -u -U -C -N -H -w`, BSD's `a x u f w h r o p U k` and a bare pid list (`ps aux`, `ps axf`, `ps 4`), `-aux` as `aux`, `--pid --ppid --user --User --sort --format --forest --deselect --no-headers --width`; procps' columns, headers, widths and time formats for `-o` and `--sort`, `NAME:WIDTH=HEADER` each; nothing selected is status 1. Without a format `PID PPID THR RSS TIME COMMAND` of every process, as before. USER is `?` and the command `[NAME]` where the process may not be opened, TTY is `?`, STAT is derived from the threads; a line is cut at a terminal's width, as procps cuts it | refused by name; `-l` refused with the reason, its F, PRI, NI, ADDR and WCHAN having nothing behind them |
| `top` | `-b -n N -d SEC -s COL -f TEXT -o COLS -H -t`, bundled as getopt has them (`-bn1`), and procps-ng's `-p PIDLIST`, `-u`/`-U USERLIST`, which a process whose owner Windows will not show is in no list of, and `-o FIELD`: an upper-case procps field, `%CPU`, `%MEM`, `PID`, `RES`, `VIRT`, `TIME+` and the rest, after `+` or `-` for its direction, is the sort, where this top's lower-case columns are the layout; F7, F8 and F9 on the screen act on every process Space has tagged, or the one under the cursor | refused by name, and a procps field this top has no column for (`SHR`, which Windows does not keep) |
| `printf` | format string | treated as the format, which is correct |
| `pwd` | `-L -P` both accepted | accepted |
| `readlink` | `-n -f -v`, and `-s -q`, the quiet that is the default; `-f` prints what `realpath` does, and FILE need not exist if its directory does; and GNU's `-e`, `-m`, `-z`, long names and more than one FILE | refused by name |
| `rev` | none; reverses runes, not bytes | refused by name |
| `realpath` | GNU's `-e -m -s -q -z`, `--relative-to=DIR`, `--relative-base=DIR` and the long forms, which busybox's has not got: every word was a path. Without `-e` or `-m` a link's target need not be there and the FILE must, as busybox's has it | refused by name; `--` before a FILE that begins with a dash |
| `rm` | `-f -i -r -R -v`, GNU's long names, `-d`, an empty directory without `-r`, `--interactive=never\|once\|always`, and `-I`, which asks once before removing more than three FILEs or removing recursively, `rm: remove 4 arguments?`, and removes nothing, status 0, unless told yes; of `-f`, `-i` and `-I` the last wins, `.` and `..` are refused, `-r` of a whole drive or share, `C:/`, is refused without `--no-preserve-root`, which busybox's removes, and a read-only file is removed as busybox-w32 removes one; a file named `nul.sh` or `dot.`, as Git's bash and WSL make one, is removed, where busybox's finds none, and not the `dot` Windows reads the name as | refused by name |
| `rmdir` | `-p -v`, `--ignore-fail-on-non-empty` and the other long forms; `-v` names each directory before it is removed | refused by name |
| `sha1sum`, `sha256sum`, `sha384sum`, `sha512sum` | `-b -c -s -t -w`, as `md5sum` | refused by name |
| `sha3sum` | `-a 224\|256\|384\|512` (default 224), `-b -c -s -t -w`, as `md5sum` | refused by name |
| `sum` | `-r` (BSD, the default), `-s` or `--sysv` (System V) | refused by name |
| `shuf` | `-n -e -i -z -o`, and GNU's `-r`, a line picked anew each time, and long names; `-o FILE` is opened once the input is read, so it may be the input, as busybox's is | refused by name |
| `strings` | `-n -t -o -a -f`, and GNU's long names; `-f` puts `FILE: ` before each string, `{standard input}` for standard input, as busybox's does | refused by name |
| `awk` | the POSIX language; `-F -v -f --`, and busybox's `-e PROGRAM` (read with any `-f` in the order given, as one program), `-E FILE` (`-f` that ends the options) and `-W` (said to be ignored); operands mixing files and `VAR=VALUE` | refused by name |
| `sed` | `s/// p d q y = a i c h H g G x n N P D b t T : {} r w l`, GNU's `Q R W z F v e` and a status for `q` and `Q` and a length for `l`, `#` comments, s's flags `g p N i m w`, and GNU's `e`, which runs the line as a command through `sh -c` and takes its output in its place (`Ng` is the Nth match and every one after it, as GNU's is, where busybox's replaces them all), addresses (`N`, `$`, `/re/`, `\cREc`, the empty `//`, which is the last pattern used, ranges, busybox's `addr,+N`, GNU's `0,/re/`, a range the first line can end, `first~step`, `addr,~N`, `/re/I` and `/re/M`, `!`), in a replacement GNU's `\U \L \u \l \E` and `\xHH \oNNN \dNNN \cX`, `-n -e -E -r -f -i[SUFFIX]`, GNU's `-s`, `-u` and `-l N`, `--posix` and `--follow-symlinks`, which change nothing, `--sandbox`, and `--version`, which says it is not GNU sed as busybox's does, and busybox-w32's `-b`, which keeps a line's carriage return as part of it, so `sed -b -i` writes a CRLF file back as CRLF; and GNU's `-z`/`--null-data`/`--zero-terminated`, a line ended by a NUL, read and written, the pattern space joined and parted by it, `= a i c l` ended by a newline still, as GNU's execute.c has them | refused by name |
| `seq` | `-w -s`, and `LAST`, `FIRST LAST`, `FIRST INCREMENT LAST` as strtod reads them, fractions included; a zero increment refused. GNU's `-f FORMAT`, one `%e %f %g %a` directive with C's flags, width and precision, `%g` with C's six digits, and the number just past `LAST` printed if it prints as `LAST`, as GNU prints it; and `--format`, `--separator`, `--equal-width` | refused by name |
| `sleep` | duration operand; `sleep infinity` sleeps until it is stopped, as does any first operand beginning with inf in any case, as busybox's reads it | reported as an invalid duration |
| `ssl_client` | `-s -h -n`; `-e` accepted; the certificate is always verified | refused by name |
| `sha256sum`, `md5sum` | `-b -c -s -t -w`, as busybox's: `-b` marks a name with `*`, and `-c` reads the two-space, the `*` and the one-space spellings, counts every line, and ends a list with a failure with `WARNING: N of M computed checksums did NOT match`; `-s` and `-w` need `-c`. GNU's long names, `--check`, `--status`, `--warn`, `--binary` and `--text`, and three with no letter: `--quiet` leaves out the OK lines, `--ignore-missing` passes over a file that is not there, a list in which nothing was verified failing with `no file was verified`, and `--strict` is what `-c` does anyway; without `-c` those three are refused by name, as GNU's are. sha1sum, sha384sum, sha512sum and sha3sum take the same | refused by name |
| `sort` | busybox's `-n -g -h -M -V -u -c -s -z -b -r -d -f -i -o -k -t`, keys with character offsets and their own letters; `-m -S -T` taken and ignored; and GNU's `-R`, an order by a hash of each key seeded afresh each run, equal keys kept together, an ordering as `-n` is, so `-nR` is refused; and GNU's long names, `-C`, a check that says nothing, `--sort=WORD`, and `--parallel`, taken and ignored | refused by name |
| `stat` | `-c -t -L -f`: busybox's layout, its terse line, and every letter of its `-c` and `-f` formats, each with printf's flags, width and precision; GNU's `--printf=FORMAT`, `-c` with its backslash escapes read and no newline after, and `--format`, `--terse`, `--dereference`, `--file-system`. On Windows the values are busybox-w32's: the volume's serial number for the device, the file's index for the inode, 4095 for the account's own files and 0 for a system account's, the mode made up as `chmod` makes it up, and the creation time for the change time | refused by name |
| `split` | `-l -b -a`, `-b` with `b k m g`; the bytes as they come, and as many letters as `-a` asks, `aa` upwards by default. GNU's `-n N`, `l/N`, `r/N` and `K/N` of each, as coreutils 9.7 splits them, a pipe read to its end first; `-d`, `-x`, `--numeric-suffixes[=FROM]`, `--hex-suffixes[=FROM]`, digits widening past `x89` to `x9000` with no `-a`; `-e`, `--additional-suffix`, and the long names. `-n` with `-l` or `-b` refused, as GNU refuses it | refused by name |
| `su` | `-c -s -t -W -N`; Windows only, see **Elevation** | refused by name |
| `sudo` | `-s -i -E -n -u root`; in an SSH session this shell runs unelevated, the command run elevated by the session's own nemosh, with sudo's streams; elsewhere the PATH's sudo, given every argument. Windows only, see **Elevation** | refused by name where a session lends; elsewhere the PATH's sudo's to refuse |
| `drop`, `cdrop`, `pdrop` | `-c`, and `-s` for `drop`; a command, or a shell, run with a token Windows calls unelevated, in this console with these streams; options end at the command; Windows only, see **Elevation** | refused by name |
| `lsattr` | `-R -a -d -l`; Windows only, see **`lsattr` and `chattr`** | refused by name |
| `chattr` | `-R`, and `-` or `+` with `r h s a t n`; Windows only, see **`lsattr` and `chattr`** | refused by name |
| `tac` | none | refused by name |
| `tree` | tree(1)'s: `-a -d -f -i -l -F -L -I -P -p -u -g -s -h -D -r -U`, `--dirsfirst`, `--noreport` and `--charset`; the lines tree draws in a UTF-8 locale, a bar and two no-break spaces, ├── and └──, or `|-- ` under `--charset=ascii`; names in byte order, dotfiles but with `-a`, and `N directories, M files` after a blank line, from tree's source. busybox-w32 has no tree. It takes the name of Windows' `tree.com`, which still runs as `tree.com`, and `/F` and `/A` are pointed to it. `-C` colours names as `LS_COLORS` has it, or by tree's own list with none, `-n` does not, and with neither a terminal has colours when `LS_COLORS` is set | refused by name |
| `tsort` | none; its words are paired across lines and an odd one out refused, and a cycle is said, `cycle at NAME`, and broken, the rest written with status 1, as busybox's does; one FILE. Items with no order between them come out in the order they were first read, an order of its own: busybox and GNU each have theirs | refused by name |
| `tar` | `-c -t -x -r -u -v -z -j -J -Z -a -O -f -C -k -m -o -p -h -T -X`, `-Z` reading a `.tar.Z` and not writing one, busybox's long options, `--lzma`, `--exclude`, `--strip-components`, `--no-recursion` and `--overwrite` among them, and a good part of GNU's, see **What `tar` takes of GNU's**, each by any beginning no other shares, `--strip=1`, and a first argument without a dash as its letters, `tar cf a.tar dir`, as busybox's; `-f` a device too; the FILEs name what is listed or extracted, see **The archivers** | refused by name |
| `tail` | `-n -c -q -v -f -F -s`, GNU's `-z`, long options and `--pid` (see **`head` and `tail`**), the `-N` form, `+N` as the first argument, and an attached value (`-n2`, `-n+2`); a count may end in `b`, `k` or `m`, for 512, 1024 or 1048576, as busybox's; every FILE opened before any is printed, headers counted from the ones that opened, as busybox's tail_main has it; `-f` reads a FILE from its start again when it shrinks, and `-F` follows one replaced by its name | refused by name |
| `test`, `[` | POSIX expressions; on Windows `-x` is busybox-w32's execute bit: a directory, a name ending `.com .exe .sh .bat .cmd`, or a file that begins `#!` or is a program image, and not a DLL whatever it is called | an operand, per the POSIX one-argument rule |
| `tee` | `-a -i`, and GNU's `-p`, on with the rest once one output takes no more; `-` is stdout, and a file that cannot be opened is named while the rest are written | refused by name |
| `touch` | `-a -c -d -f -h -m -r -t`, busybox's long forms and GNU's `--time=WORD`; DATE is read as `date -d` reads it, GNU's relative items with it; `-t`'s STAMP takes none, as GNU's does not | refused by name |
| `tr` | `-d -s -c`, GNU's `-C`, `-t` and long names, ranges, backslash escapes, the POSIX classes (`[:upper:]` and the rest, in code order), `[=c=]`, and in SET2 POSIX's `[c*n]` and `[c*]`, `tr -cs A-Za-z '[\n*]'` a word a line, which busybox's reads as the characters written. One operand without `-d` or `-s` is `missing operand`, 1, as GNU's is; busybox's copies its input as it is | refused by name, a class it does not know too |
| `true`, `false` | none, by definition | ignored, which POSIX requires |
| `uname` | `-a -i -m -n -o -p -r -s -v` | refused by name |
| `uniq` | `-c -d -u -i -z -f -s -w`, an OUTPUT operand, and GNU's `-D`, `--all-repeated[=METHOD]`, `--group[=METHOD]` and long names | refused by name |
| `unexpand` | `-t -a -f`, `--tabs --all --first-only`; busybox's expand.c: -t converts throughout unless -f, and a line that begins with a word has the run after it converted too | refused by name |
| `unix2dos` | `-d -u`; converts **in place** with a file operand | refused by name |
| `unzip` | `-l -v -t -p -j -n -o -q -K -d DIR -x`, an option anywhere, and after `-x` the members left out, as busybox reads them; with neither `-n` nor `-o` it asks about a file that is there, in busybox's words, and with no answer to read leaves it and the rest, as Info-ZIP does | refused by name |
| `uudecode` | `-o`; `-o -` writes to stdout | refused by name |
| `uuencode` | `[FILE] NAME`, and `-m` for busybox's `begin-base64` form, which `uudecode` reads back | refused by name |
| `vi` | `-H -R -b -c COMMAND`, and vim's `+LINE`, `+`, `+/PATTERN` and `+COMMAND` before the files, `$EXINIT` or else `~/.exrc` read first, as busybox reads them; several files, `:n :N :prev :rew :wn`, `:q` saying `1 more file(s) to edit`, `:e[!] [FILE \| #]` with `[New file]`, `:f NAME`, `:r FILE` and `:0r`, and `:!COMMAND` and vim's `:r !COMMAND` run with `sh -c` through the shell, `%` and `#` the file names, `:!` giving the console back until Enter, busybox's `[Hit return to continue]`. busybox-w32's vi (`editors/vi.c`), with vim's ways where the two differ (see **vi**): a count before a command, `h j k l`, the arrows, `Enter + -`, `0 ^ $ |`, `f F t T ; ,`, `w b e W B E`, `{ } %`, `G gg H M L`, `^F ^B ^D ^U ^E ^Y z. z- z<Enter>`, `/ ? n N` with a POSIX basic regular expression as busybox's GNU `re_search` reads one, wrapping with busybox's `search hit BOTTOM, continuing at TOP`, and vim's `* #` for the word at the cursor, each landing where busybox's and vim's do -- vim's where they differ on `b` from a line's start, which busybox stops on the line before's last character, and on a count past the first or last line, which busybox does not move at all, and on searching, where busybox runs a `/` line on Escape, its `?` passes over a match just before the cursor, and `/b/` looks for the slash too -- the operators `d c y < >` over any of those, doubled for lines, and over vim's text objects, `iw aw iW aW`, the quotes, the brackets with `ib` and `iB`, and `ip ap`, in visual mode too, `x X s S D C Y r R ~ J p P o O`, registers `"a` to `"z` (`"A` to `"Z` appending, vim's) and marks, `m`, `'` and the backtick, and a quote twice to go back, each leaving the buffer and the cursor as busybox's and vim's do, and vim's where busybox's `dW` and `cW` take a one-letter last word, `cw` on blanks runs into the next word, `5dd` with fewer lines left refuses, `J` puts a space where vim does not and joins one line more for a count, `j` after `d$` goes to the next line's end, and `S` is not implemented; the cursor opens on the first character that is not a blank, vim's -- `u` and vim's `^R` redo, as many as there were changes, a command or an insert to its Escape being one, `[Modified]` going when undo reaches what was written, `U` for a line, which `U` takes back, vim's, and `.`, busybox's, with its count or a new one; busybox has no redo, its `^R` redrawing, and undoes a `cw`, `o` or `p` in two steps -- vim's visual mode, which busybox has not got: `v`, `V` and `^V`'s block, `^Q` beginning one too since Windows Terminal takes `^V` for its paste, `o` and `O` to the other ends, `gv` to select again, `d x y c s > < ~ u U J r p` on the selection, `X D Y C S R` on its lines, `I` and `A`, which a block puts on each of its lines, and `:` beginning `:'<,'>`, the selection in reverse and `-- VISUAL --` on the status line; `>` and `<` of a block are not here, and the dot does not repeat a change made in it -- and `i a I A`, Escape or `^C` to leave an insert, busybox's `^V`, `^D`, autoindent (an Escape taking it off a line left with nothing else), expandtab and showmatch, `R` with Backspace putting back what it replaced and the Insert key between the two, and vim's `^W` and `^U`, which busybox puts in as characters; ex addresses as busybox's `get_address` reads them, `. $ N 'a /pat/ ?pat? +N -N % , ;`, and `:N :d :y :s :p :l := :set`, vim's `:g/PAT/CMD`, `:g!` and `:v`, `:m :t :co :j :> :< :normal :u :redo`, `:&`, `:&&` and `&` for the last `:s` again, `|` between two commands, `:map` and its kin with `nore` and `un` in them, and `:ab`; macros, `q` to record, `@a`, `@@` and `@:` to run; where vim's are `:s`'s `i` and `I` flags, `&` for the match and `\r` for a line break in its replacement, its `g` matching `^` once (busybox's matched it again at each place it went on from), `:10` going to the last of fewer lines, which busybox refuses, `:d 2` taking two lines, which busybox's ignores, `:p` printing, where busybox's went to the previous file, `:=` the last line's number, and `:set nu`; several lines printed wait for Enter, busybox's `[Hit return to continue]`; `:w :w! :w FILE :wq :x :q :q! ZZ ZQ`, `^G ^L`, and the status line and messages in busybox's words, `:s`'s `c` flag asking `replace with X (y/n/a/q/l)?` as vim's does; any other key says `'K' is not implemented`. A file whose every line ends in CRLF goes back with CRLF, a mixed one as it came, a new one with LF where busybox-w32 writes CRLF; `[Modified]` shows as soon as the buffer changes, where busybox's waits for its undo queue to commit. Escape and `O` typed within 50 ms of each other are read by tcell as the start of a terminal's key sequence and lost, as vim with `esckeys` loses them. `NEMOSH_OVERRIDE_APPLETS=vi` runs PATH's | refused by name |
| `view` | vim's `vi -R`: the same vi, opening read-only, `:w!` writing all the same; see **vi** | refused by name |
| `wget` | `-c -o -O -P -U -T -t -Y -q -S --header --post-data --post-file --spider`, busybox's long names for the letters, any unique beginning of one, and options anywhere on the line; `-nc`, `-nv`, `-nH` and `-np`, of which busybox heeds none and here `-nc` leaves a file `-O` names alone and `-nv` draws no meter; `--no-cache` asks a cache on the way to fetch anew. `http_proxy`, `https_proxy` and `no_proxy`. Without `-O` a file that is there is not written over, `File exists`, busybox's `O_EXCL`; until 2026-12-27 it was. A download that breaks off is asked for again from where it stopped, `-t` times, 20 unless it says, as busybox's; a POST is sent once. A POST answered 301 or 302 is followed with a GET, as GNU's and curl's, where busybox posts again. `--no-check-certificate` is refused with the reason and the way to trust a server of your own. `-O` is opened as written, a device such as `/dev/null` too; without it the URL's last element names the file and is checked as an archive entry's name is, and `-P` leads to that name, in a directory that must be there, as busybox's. busybox's progress meter is drawn on a console unless `-q`; busybox draws it on a pipe too. `-c` asks for the rest of a file that is there with a `Range` and appends the 206 it gets, writes a 200 from the start with busybox's `restart failed`, and fails on the 416 a whole file is answered with, leaving it as it was; a download it continues that breaks off is kept rather than removed. `-o FILE` takes the messages and any failure, as busybox's standard error goes there | refused by name |
| `wc` | `-c -l -w -m -L`, and GNU's long names, `--total=WHEN` and `--files0-from=FILE` | refused by name |
| `watch` | `-n SEC -t -x -d`; every SEC seconds, two by default, it clears the screen, heads it `Every 2.0s: CMD` with the date at the right, and runs CMD, its words joined and read as shell text in a subshell, or with `-x` as the words they are, until it is interrupted. `-d` shows in reverse video each character of the output that differs from the run before, as GNU's watch does, where busybox's takes it and does nothing; under it a run's output is shown once the run has ended, and `-x` runs in a subshell too. A builtin, since it runs a command line as the shell runs one | refused by name |
| `whois` | `-h -p -i`, busybox's: IANA is asked, or `-h`'s server, and then whoever the answer refers to, the last answer alone shown, or each with `-i`; ten referrals at most. An answer about addresses is followed as well as one about a domain | refused by name |
| `whoami` | none | refused by name |
| `winpath` | none | treated as a path operand |
| `xargs` | `-0 -a -E -e -I -i -n -P -p -r -s -t -x` and `--no-run-if-empty`, and GNU's `-d DELIM`, an item ended at DELIM alone, an empty one too, DELIM one character or an escape, `-L N` and `-l[N]`, the words of N lines that are not blank, a trailing blank going on into the next line, the later of `-L` and `-n` counting, and GNU's long names for the letters; busybox's quoting of words, `-I` reading lines, `-P` running commands side by side, an applet or else a program on PATH, and busybox's statuses: 123, 124, 127 | refused by name |
| `xxd` | `-a -c -g -i -l -o -p -r -s`, busybox's formats over libbb's dump, `-i`'s C array, and `-r` with and without `-p`, seeking where stdout is a file and writing zeros up to an address elsewhere, as busybox does (busybox-w32's seek on a pipe succeeds without moving, and loses the gap) | refused by name |
| `yes` | none | treated as the string to repeat |

The six most recently added -- `tac`, `rev`, `nl`, `base64`, `sha256sum`,
`md5sum` -- were measured against **GNU coreutils**, not busybox: busybox's are
the small versions, and the behaviour people rely on, including the checksum
format printed in every release note, is GNU's. Each carries the observed output
in its test table. The checksum format is busybox's as well, and `-c`, `-s` and
`-b` have since been measured against busybox-w32 and follow it.

These diverge from GNU on purpose, and say so where it matters. `du` was one: it counts what
the filesystem allocated now, as GNU's does, and `-b` the apparent size.

- **`ps` prints `?` for what it may not read.** It printed `PID` and `COMMAND` and
  nothing else once, on the grounds that a column of `?` would be worse than none;
  the system table gave it every column but two since, and `ps aux` is what people
  type. The two are the owner and the command line, which need a handle on the
  process that Windows refuses an unelevated session for another account's:
  measured, 180 of 524 processes. Those print as procps prints what it cannot
  have, USER `?` and the command its image name in brackets, where busybox-w32
  prints `root` for an owner it never read. Windows has no controlling terminal,
  so TTY is `?` throughout, and a process has no state of its own, so STAT is
  derived from its threads', as `top`'s S is. VSZ is the address space reserved,
  as Linux's is, which for a 64-bit process on Windows is some 2 TiB.

### Line endings, and which applets keep them

**The shell reads a Windows program's CRLF as a newline**, as busybox-w32 does: a
command substitution's trailing newlines go with the CR of each CRLF among them --
bash on Windows does that too -- so `v=$(cmd /c ver)` ends where its text does, and
a field split from an unquoted expansion ends before a CRLF's CR, so `set -- $(where
git)` has no CR on its words. A CR anywhere else is a character.

Settled on 2026-08-23, after seven applets were found wrong at once. Every
expectation below was measured against busybox **and** GNU, which agree with each
other.

**The rule is per applet and it has two halves.** An applet whose output is a *copy*
of its input keeps the endings it was given; one whose output is a *new document*
normalises to LF and terminates the last line.

| Keeps the input's endings | Normalises to LF |
| --- | --- |
| `cat` `rev` `head` `tail` `fold` `expand` `unexpand` | `nl` `sort` `uniq` `cut` `grep` |

`tac` is in neither column because it reorders: an unterminated final line becomes
the *first* output line and the terminator lands at the end, so `a\nb` answers
`ba\n`. The endings stay where the endings were rather than travelling with their
lines. Odd, and what busybox does.

**What was wrong.** `sed`, `rev`, `head`, `tail`, `fold`, `expand` and `unexpand`
added a newline to a file whose last line had none, and six of them turned every
CRLF into LF. The root cause was one shared helper: `eachLine` used
`bufio.ScanLines`, which throws the terminator away, so it reported `"\n"` for every
line -- including a final line that had none and a CRLF line whose `\r` had already
been eaten. Its own comment claimed "the final line's ending is not knowable from
Scanner", and that was the mistake: it is knowable, by keeping the terminator in the
token.

**The second half mattered more on this platform than the first.** A Windows-first
shell that rewrites every CRLF file it filters is corrupting the common case --
`head build.log > first.txt` should not change the line endings of the copy.

**Nothing caught it because no fixture in the suite lacked a trailing newline.**
There is now one property test over every line-oriented applet and all three ending
shapes. Its fixtures are written as bytes from Go rather than by a shell, and that
is not fussiness: Git Bash turns `printf 'a\nb' > f` into `a\r\nb`, and measuring
against that fixture produced two wrong conclusions before it was noticed.

**`sed`'s rule is per command, not per line**, which is why it has its own writer,
busybox's puts_maybe_newline. The pattern space printed at the end of a cycle, and by
`n`, `q`, `s///p` and `w`, ends as its input line did; `p`, `P`, `=`, `i`, `c`, `a` and
`r`'s lines always end theirs; `G` and `x` make the pattern space an ended line. A
newline an unterminated line did not get is paid before anything else is written:

```console
$ printf 'a\nb' | sed p
a
a
b
b      <- no newline here: the printed b ends as it came, p's b above ends
$ printf 'a\nb' | sed -n p
a
b
       <- p ends its line
```

`sed 2d` on `a\nb` deletes the second line, so the last output came from the first,
which *was* terminated, and both references answer `a\n`. The writer held every
newline back until the next write and forgave the last when the input's last line
had none: the printed pattern space came out the same, but `sed -n p` lost the
newline busybox ends the `b` with, and two outputs sharing a destination, as
`w /dev/stdout` shares the standard output's, would put two lines on one. busybox's `=` is not followed where it prints past an owed newline:
after a FILE whose last line had none, `sed = f1 f2` runs that line into the next
number there.

One case where the references disagree: on `a\nb`, `sed 2q` gives `a\nb` from busybox
and `a\nb\n` from GNU. **busybox is followed** -- it is the primary reference, and
adding a byte to a file that did not have one is the behaviour this change removes.

And one measured behaviour that is *not* a defect, recorded because it surprises:
**`sed -i` on a CRLF file rewrites it as LF**, six bytes to four. GNU and busybox do
exactly the same. So `sed -i 's/x/y/' notes.txt` changes every line ending in the
file even when nothing matched.

### Text Encodings

Measured against busybox-w32 on the same files, because "supports Unicode" is not
a claim anyone can check.

| encoding | `grep` matches | `wc -m` | copied byte-exact |
| --- | --- | --- | --- |
| UTF-8 | yes | characters | yes |
| UTF-8 with BOM | yes, and the mark is consumed | characters, mark counted | yes |
| UTF-16 LE or BE **with a BOM** | **yes** | bytes | yes |
| UTF-16 LE or BE **without a BOM** | no | bytes | yes |
| GBK, Big5, Shift-JIS, EUC-KR | bytes | bytes | yes |

`wc -m` counts characters where the reference counts bytes -- busybox answers 22
for a file this answers 18 for -- which is a deliberate divergence and the reason
the column is there at all.

Three decisions are worth stating, because each is a refusal as much as a feature.

**A byte-order mark, and no heuristics.** Windows writes UTF-16LE constantly:
Notepad's "Unicode", PowerShell 5.1's `>` redirection, registry exports. All of
them write a BOM, which is the writer declaring what it wrote, and that can be
trusted. Deciding an encoding for a file that declared nothing is how a binary
eventually gets rewritten, so UTF-16 without a BOM stays unread. ripgrep draws
this line in the same place.

**Only the applets that interpret text.** `grep` decodes, because a regular
expression cannot match across UTF-16 code units and finding nothing in a file
full of the word you searched for is the least useful answer available. `cat`,
`head`, `tail`, `base64` and the rest stay byte-exact, because `cat a > b` has to
copy a file rather than reinterpret one.

**What `grep` prints is UTF-8.** A decoded line comes back decoded, so
`grep x u16.txt > out.txt` writes UTF-8 rather than UTF-16. That is the only
answer that does not require every applet to remember what it read, and it is
better said here than discovered.

Both of these were carried as outstanding for the same reason -- they would have to
choose an output encoding for a file they rewrite -- and both are **done as of
2026-08-27**. `iconv` had already settled the question on 2026-08-22 and nobody went back
to collect: an encoding is named, never guessed. The name here is the file's own
byte-order mark, which is the writer stating what it wrote, so re-encoding to it is not a
guess either.

- **`sed` decodes, and `-i` writes the same encoding back.** It used to match nothing on a
  UTF-16 file and copy it through, because a regular expression cannot match across UTF-16
  code units. It now substitutes, and `sed -i` puts the file back as UTF-16LE or UTF-16BE
  with its mark, so a file Notepad wrote is still a file Notepad can open. Printed output
  is UTF-8, the rule `grep` already follows. A file with **no** mark is not decoded and so
  is not re-encoded -- `encodingBytes` has the identity for both directions, which keeps
  the byte-exact path exact rather than merely equivalent.

  (The older note here is still true and still worth keeping: until 2026-08-23 `sed -i`
  over a UTF-16 file *appended a byte*, because such a file's last byte is a NUL rather
  than a newline and every line-oriented filter terminated its output unconditionally. A
  24-byte file came back as 25.)
- **`wc -m` counts characters and `-c` still counts bytes.** The objection was that one
  pass cannot honestly do both. It can: the raw bytes are tallied on the way *into* the
  decoder, so `-c` comes from the tally and `-m`, `-l`, `-w` and `-L` from the decoded
  text, which is the only view in which they mean anything.

  A byte-order mark is not a character. `-c` counts its bytes and `-m` does not count it
  as one, which is the same rule `grep` follows when it strips a mark rather than trying
  to match `^` after it. GNU counts it; this is a deliberate divergence, and the reason is
  that a mark is the file saying what it is rather than part of what it says.

Measured against both references on a 26-byte UTF-16LE file holding `hello
world
`:

| | lines | words | chars | bytes |
| --- | --- | --- | --- | --- |
| nemosh | 2 | 2 | **12** | 26 |
| busybox-w32 | 2 | 2 | 26 | 26 |
| GNU coreutils | 2 | 2 | 26 | 26 |

Twelve is the number of characters in the file. The references say 26 because they do not
decode; on a plain ASCII file all three agree exactly, which is the property that matters
for every script that already exists. `busybox sed -i s/hello/goodbye/` over the same file
leaves it unchanged; this one substitutes and keeps the mark.

busybox-w32 reads none of these, so this is a feature beyond the reference rather
than a divergence from it.

### Options a script is most likely to reach for and not find

The list used to be `xargs -0`, `xargs -n`, `sort -k`, `grep -r` and `tail -c`.
All five are implemented, measured against GNU. What is still absent:

- **Nothing of `ls`.** This bullet listed `-i -n -u -c` as absent and was stale from
  2026-10-01 (958ce8c3), when ls took busybox-w32's options: `-i` prints the file ID
  NTFS keeps, `-n` the numeric owner and group, and `-u` and `-c` show and sort by the
  access and change times. Each line is byte for byte busybox-w32 FRP-6354's, measured
  on 2026-11-16.
- **Nothing of `sed`.** This bullet listed `-i`, `-f`, `a i c y` and the hold space
  as absent and was simply stale: all of them landed on 2026-08-22 along with `{}`
  blocks, the multiline commands and branching. Measured against the built binary
  rather than trusted.
- **Nothing of `grep`.** `--include` and `--exclude` landed on 2026-11-16, with `--exclude-dir`,
  `-a` and `-I`; `-A -B -C -e -f -L` on 2026-08-22; `-z` and GNU's long names on 2026-12-27, and
  `-P`'s look-around.
- **`cp -r` follows symbolic links** rather than copying them, which needs no privilege; `cp -a`,
  `-d` and `-P` copy them. Hard links need none and are kept: a file with two names in the tree is
  one file with two names in the copy, where GNU's and busybox-w32's `-r` make two files.
  `--no-preserve=links` has it their way, and a disk without hard links, exFAT, gets two files.

An option that is not here is refused by name, so a script asking for it fails rather than
quietly getting something else.

Two deliberate near-misses worth naming:

- **A regular expression is POSIX's, read by one parser** (posix_regex_parse.go)
  for grep, sed, awk, ed, vi, expr, `find -regex`, `nl -bp` and `[[ =~ ]]`, as
  regcomp reads one: the leftmost match and the longest of those, back-references,
  `\<` and `\>` each at its own side of a word. Go's RE2 does the matching, and
  what it cannot say -- a back-reference, a `\<` with no word written after it --
  a matcher of this project's, which tries no state twice (posix_regex_match.go).
  Until 2026-12-27 a basic expression was rewritten for RE2 and an extended one
  given to it as it was, so `sed -E 's/a|ab/X/'` on `ab` left the b, `s/\</[/g`
  marked both ends of a word, `grep -E '\<foo\>'` looked for the text `<foo>`,
  `[\\]` was refused, `a{,3}` was itself, and a back-reference refused by name.
  Where the references part, busybox-w32 is followed: `grep -E '*x'` is an invalid
  expression, which GNU's reads with a warning. `\n`, `\t` and `\r` outside a
  bracket are the characters in grep too, where regcomp has them as letters.
  `[[:alpha:]]` and `\w` are ASCII's.
- **`wc -m` counts runes.** GNU said 19 where this says 18 for the same input,
  which is a locale artifact rather than a disagreement: with no locale set a
  character is a byte, and under `LC_ALL=C.UTF-8` GNU says 18 too. Runes are what
  everything else here measures in.

v1.1 shipped on 2026-08-22 and the applet work after it closed the archive,
compression, text and networking groups; see `docs/design/v1-scope.md` and the
per-applet tables in `docs/testing/applet-test-inventory.md` for what is left.

### `find`

**Operators.** `-a`, `-o`, `!`, their long spellings `-and`, `-or`, `-not`, and
parentheses, with POSIX precedence: `-a` binds tighter than `-o`, `!` binds
tighter than both, and adjacency is an implicit `-a`.

Until 2026-08-22 there were none, which made `find` a single-predicate filter
rather than find. `!` was worse than absent: it does not begin with a dash, so
path collection took it as a *path operand* and `find . ! -name x` answered
`find: !: No such file or directory` — blaming a file for an operator, the same
failure shape `stream_options.go` exists to prevent for `cat -n f.txt`. Path
collection now stops at `!`, `(` and `)`.

**Tests.** `-name`, `-iname`, `-path` and its other name `-wholename`, `-ipath`, `-type`, `-size`, `-mtime`,
`-atime`, `-ctime`, `-mmin`, `-amin`, `-cmin`, `-newer`, `-empty`, `-perm`, `-inum`,
`-samefile`, `-links`, `-executable`. The time tests hold the age in whole seconds
against N days or minutes, as busybox's time_cmp does; the change time is the
creation time on Windows, which keeps no change time. `-perm`, `-inum`, `-samefile`
and `-links` ask what `stat` says: busybox-w32's made-up mode, the volume serial and
the file index, the count of hard links. `-executable` is `test -x`'s judgement.
`-user` and `-group` take a NAME as `ls -l` prints it in its owner and group columns, which are
one column on Windows: the owning account, a number for one this machine cannot name, or `root`
for an owner that is no user's, SYSTEM or Administrators; in any case, as Windows matches a
name, or a number, the uid `ls -n` prints. `-uid` and `-gid` take a number with `+` or `-`, as
GNU's do. busybox's `-user` asks a getpwnam that knows only this account and root, so
`-user Administrators` found nothing it could explain; a NAME that is no account is GNU's
`'NAME' is not the name of a known user`, before the walk.

**`-printf FORMAT`** is GNU's, which busybox's find has not got, measured against GNU
findutils 4.11.0: `%p %f %h %P %H %d %y %Y %s %k %b %S %m %M %u %g %U %G %n %i %l %D`, the times
`%t %a %c` in ctime's layout and `%Tk %Ak %Ck` as strftime's `%k`, `%T@`, `%TS`, `%TT` and `%T+`
with GNU's ten digits of fraction; a width and a precision on each, as on a string, so `%-8.1s`
of 5000 is `5`; and the escapes, `\c` ending the entry's output. An escape or a directive GNU
does not know is written as it is, with GNU's warning. What stat would say is what `stat` says
here -- `%u` the owner `ls -l` prints, `%M` its mode, the change time the creation time -- and
`%F` Windows' name for the file system -- and `%Z`, its SELinux context, is refused before the
walk, there being nothing true to print for it.
`-name` matches the basename, not the path, because busybox
uses `fnmatch` without `FNM_PATHNAME` and a basename carries no separator for
`*` to cross; `-path` matches the whole path *with* the separator crossable, for
the same reason in reverse — which is why `-name` uses Go's `path.Match` and
`-path` cannot, since `path.Match` hard-codes a non-crossing `*`.
`-type` classifies `f`, `d`, `l`, and `c`; busybox also accepts `b`, `s`, and
`p`, refused by name here rather than answered as though a block device could
never match.

**Actions.** `-print`, `-print0`, `-quit`, `-exec`, `-ok` and `-delete`. An action
anywhere suppresses the implicit `-print`, which is what stops `find . -name x
-print` printing twice. `-exec CMD ARGS ;` runs CMD once for each entry, every `{}`
in ARGS that entry's path, and is true when CMD ends 0; `-exec CMD ARGS {} +` runs
it with the entries gathered, as many as a 30720-byte command line holds, the word
with the `{}` once for each, and a failure of the last run is find's status 1. `-ok`
asks first, the command line and `?` on stderr, an answer beginning `y` on stdin.
CMD is an applet or else a program on PATH, as `xargs`'s and `env`'s is, the program
launched by the shell as a command is; a name neither has is `find: CMD: No such file
or directory` and false. `-delete`
removes an entry -- a directory only when it is empty, and never `.` -- and walks a
directory's entries before it, as `-depth` does; a failure is said and find goes on,
status 0, as busybox's does.

**Global options.** `-maxdepth` and `-mindepth`, which bound the traversal rather
than filter it: `-maxdepth 1` stops the walk from *reading* a subdirectory
instead of reading it and discarding the entries. `-depth` walks a directory's
entries before the directory itself, and `-xdev` goes into no directory on a volume
none of the PATHs is on, the volume serial number busybox-w32's stat reports. `-L` and
`-follow` follow every symbolic link and `-H` the PATHs alone, as busybox stats them; a
link back to a directory above is not gone into again, where busybox goes round until
the path is too long.

`-prune` is true and keeps the walk out of a directory it is true of, and `-regex`
matches the whole path against a basic regular expression, both as busybox's.

**What it does not know is refused before the first directory is read**: `-context`,
`-regextype` and what else GNU's has and this one has not.

```console
$ find . -regextype posix-egrep
find: unrecognized: -regextype
$ echo $?
1
```

That ordering is the fix, not a detail. Until 2026-08-07 `find` honoured no
expression at all: it walked the whole tree, printed every path, and only then
reported the predicate as a missing file. `find . -name '*.tmp' | xargs rm`
therefore received every file.

Output follows POSIX rather than being cleaned: the path operand is written
exactly as given, then a slash, then the rest. `find .` yields `./a.txt`, not
`a.txt`.

#### Two deliberate divergences from busybox-w32

**`-size` divides and rounds up; busybox compares raw bytes.** POSIX states it
outright — the size "divided by 512 and rounded up to the next integer" — and GNU
applies the same rounding to every unit suffix. busybox-w32 compares
`st_size` against `N * unit` instead. Measured 2026-08-22 in a tree holding files
of 0, 1, 100 and 3000 bytes:

| | busybox-w32 | nemosh (POSIX/GNU) |
| --- | --- | --- |
| `-size 1c` | the 1-byte file | the 1-byte file |
| `-size 1k` | **nothing** | the 1-byte and 100-byte files |
| `-size +1` | the 3000-byte file | the 3000-byte file |

busybox's reading makes an exact-match `-size` with a unit suffix nearly
unusable, since it demands a file of exactly 1024 bytes. `+` and `-`
comparisons agree either way, which is most real use.

**`-newer` keeps NTFS's full timestamp precision; busybox truncates to whole
seconds.** Measured 2026-08-22: files created within one second of each other
are all "not newer" under busybox, while nemosh orders them. Given a file
clearly older, the two agree exactly. GNU find also compares at full precision.

### `diff` and `patch`

Added 2026-08-23, and kept as a pair: shipping `patch` against a `diff` whose
output shape later changed would break it silently, so the tests round-trip the
two against each other rather than testing each alone. They also interoperate in
both directions with busybox's own `diff` and `patch`.

`diff` completes a family that was already half here -- `cmp` compares bytes,
`comm` compares sorted lines -- and is absent from stock Windows entirely.

- **The output is unified unless `-y`**, which is busybox's default and *not* GNU's:
  GNU prints the older "normal" format unless asked. 8 of 8 measured forms agree
  with busybox byte for byte.
- **No timestamps in the header**, again following busybox, so two runs over
  unchanged files produce identical output.
- Common prefix and suffix are stripped before the
  longest-common-subsequence table is built. That is not tidiness: the table is
  O(n*m), and two versions of a real file usually differ in a few lines out of
  thousands, so without it a large pair costs gigabytes.
- `-i`, `-w` and `-B` change what "the same line" *means* rather than how the diff
  is computed.
- **`-y`, GNU's side-by-side format**, which busybox's has not got, as GNU's side.c lays it
  out, byte for byte against GNU diffutils 3.12: the columns padded with tabs unless `-t`, the
  gutter at `(half + column2 - 1) / 2`, `|` `<` `>`, and `\` or `/` where only one of two lines
  ends with a newline; a line cut at the half width counted in columns, a wide character two.
  `-W` is the width, 130 by default. Both files are written whole even when they are the same,
  as GNU's are. Under `-B` a change of empty lines alone is still marked, where GNU's prints it
  as the same and drops what has no partner.
- **`--color[=WHEN]`** is GNU's palette: a header bold, `@@` cyan, removed red, added green,
  reset before the newline, and under `-y` the `<` and `>` lines only, reset after it. Plain
  `--color` is `auto`, as GNU's is, where `ls`'s is `always`.

`patch` **refuses a hunk that does not match, naming the hunk, the line, and the
text it found instead.** There is deliberately no fuzz: shifting a hunk up and
down until the context happens to line up is how a patch lands somewhere it was
never meant to, and the wrong place usually still compiles. A failed patch leaves
the file untouched.

The names in a diff come from whoever wrote it, so `patch` checks them with the
same containment helper the archivers use -- `--- ../../etc/passwd` is the same
attack a tar entry would be.

The rest is busybox's: `patching file F`, `creating F` and `removing F` go to
stdout; a file whose old side is /dev/null, or dated 1970 as `diff -N` dates one,
is created with its directories, and one whose new side is /dev/null is emptied,
or removed under -E; the file is the one `+++` names, `---`'s under -R; `\ No
newline at end of file` is honoured either way; and when a file's hunk fails the
next file is patched still, with the status 1 at the end. Two things are not
busybox's: its patch searches forward for a hunk's context, and it answers 0 to
input that holds no diff at all, which is refused here as GNU refuses it. An
empty patch changes nothing and succeeds.

One consequence worth naming: **adding `diff` shadows the system's.** A test of
process substitution had been asserting GNU's normal-format output, because until
now `diff <(…) <(…)` ran whatever was on PATH. Shadowing is what a busybox-style
bundle is for, but it does change what an existing script sees.

### The dump formats, and the uu pair

`od`, `hexdump`, `hd`, `uuencode` and `uudecode`, added 2026-08-23. `xxd` already
existed, so these shapes were pinned by differential rather than invented: 21 of
21 measured forms agree with busybox byte for byte, over "hello", an
84-character line and 300 random bytes.

Three defaults distinguish the three dumpers, which is the whole reason all three
exist: `od` uses octal offsets and octal words, `hexdump` hex offsets and hex
words, and `hd` is `hexdump -C` -- hex bytes with an ASCII gutter.

Two details are worth stating:

- **The word forms read each byte pair little-endian.** `he` is `0x68 0x65` and
  prints as `6568`, not `6865`. It is the most surprising thing about either tool.
- **`hexdump` pads a short line to eight slots and `od` does not.** Trimming
  trailing whitespace is the obvious tidy-up and it silently broke `hexdump` while
  leaving `od` correct.

`od` became busybox's od_bloaty on 2026-09-30: every `-t` kind and size, the letters in
busybox's fixed order, `-N -j -S -w`, the long forms and `--traditional`. Across about 200
invocations it matches busybox-w32 byte for byte, apart from six places that are chosen:

- **Several types stand in columns, as GNU od lays them out.** `od -A n -t c -t x1` puts
  each byte's number under its character. Oils records that layout, and scripts written
  on Linux expect it. busybox leaves each line as narrow as its own fields.
- **Floats are spelled as C spells them**: `1.0000000e+00` and `inf`. busybox-w32's msvcrt
  gives `1.0000000e+000` and `1.#INF000e+000`.
- **A size may be followed by another type, or by `z`**: `-t x1z`, `-t x1c`. busybox
  reads the size with bb_strtou, which refuses a letter after the digits and reports a
  4294967295-byte type, although its own comment gives `d4afL` as a string it reads.
- **A `-S` run that `-N` cuts off is printed at the address where it begins.** busybox
  and GNU both print the address one byte earlier, which for a run starting at offset 0
  is `1777777777777777777777`.
- **`-t fL` is refused.** A long double is ten bytes held in sixteen, and busybox-w32
  prints it through msvcrt as if it were a double.
- **`-A ''` is refused**, where busybox reads past the end of its radix table.

`hexdump` and `hd` became libbb's dump on 2026-09-30. Each of `-b -c -d -o -x -C` adds its
format in the order given, `-e` adds units of busybox's own format language, and `-f` adds each
line of a file as one. It matches busybox-w32 byte for byte on about 150 invocations, and on
10 MB of random bytes under `-C` (it takes 1.6 s against busybox's 2.2), apart from four choices:

- **`%s` stops at its byte count.** busybox passes the datum to printf without a precision, so
  `2/3 "%s"` prints until it finds a NUL, somewhere past the block.
- **Floats are spelled as C spells them**, as od's are.
- **An `-s` OFFSET exactly the FILE's length skips the FILE**, as util-linux's hexdump now does.
  busybox's old `>=` test dumps the whole FILE, at address OFFSET. On a pipe, busybox-w32 seeks,
  does not move, and dumps from byte 0 under OFFSET's address; this reads OFFSET bytes past.
- **`-f FILE` names one it cannot open** `cannot open 'FILE'`, where busybox writes `can't`.

Both dumps read a FILE a buffer at a time, and stdin no further than `-N` or `-n` goes, as
busybox's od turns its buffering off for: `{ od -N 4; cat; } < f` leaves `cat` the rest. They
write a buffer at a time and write it out before each FILE is opened. A missing FILE is named
after the lines that came before it, as busybox's are on a terminal.

`uuencode` and `uudecode` carry the pre-base64 wire format. The lone backtick that
ends the body is a zero-length line spelled with a backtick rather than a space,
because trailing spaces do not survive mail. **The name in the header came from
the sender, so `uudecode` checks it with the same containment helper the archivers
use** -- `begin 644 ../../evil` is the same attack a tar entry would be, and
`-o -` is how the bytes go to stdout instead of to whatever file the sender chose.

### The editor: `nano` and `micro`

One editor under two names, added 2026-08-23. The key map is chosen by the name
it was invoked as -- how busybox varies behaviour by `argv[0]` -- because calling
something `nano` and then binding `^S` to save would be a name that lies.

| | save | quit | search | cut | paste | go to line |
| --- | --- | --- | --- | --- | --- | --- |
| `nano` | `^O` | `^X` | `^W` | `^K` | `^U` | `^_` |
| `micro` | `^S` | `^Q` | `^F` | `^K` | `^V` | `^L` |

**`-H` lists exactly what is implemented, and what is not**, in the manner of
`busybox vi -H`. The list is generated from the binding table, so it cannot claim
a key the editor does not bind -- a test walks both to check. It also names the
absences (no multiple buffers, no mouse, no configuration file, no soft wrap),
because an editor that silently lacks one is worse than one that says so, and it
names the languages it highlights for the same reason. Replace was in that list and
is bound now, `^\` in nano and `^R` in micro (`editor_replace.go`).

### vi

`vi`, and `view` for `vi -R`, are busybox-w32's `editors/vi.c` with every `FEATURE_VI_*`
its Windows build has, and vim's ways where the two differ on a key a Debian user's
fingers know -- Debian's `vi` is vim-tiny. busybox's are the command set, the status line
`- f.txt [Modified] 2/10 20%` and every message in its words, the `:set` options, and a long
line scrolled sideways rather than wrapped; vim's are each listed in the `vi` row above, and
`vi -H` says what is here. It is its own editor, not nano's under other keys
(`internal/applets/vi*.go`), drawn on tcell directly as `less` is.

What each key leaves was not taken from this vi: a console robot typed every case into
busybox-w32's vi and into vim 9.2 (`vim -u NONE -N`), read where the cursor and the text
were, and the tests hold those answers -- where the two agree, theirs; where they differ, the
one this vi follows, said in the test. Typed 15 ms apart a robot makes busybox skip the
refresh that sets the column `j` keeps, and makes vim read `<Esc>O` as a key code; the cases
that differed were typed again 80 to 250 ms apart before either was believed.

Since 2026-12-27 the cases are typed into vim without a terminal, `vim -u NONE -N -s KEYS`,
some 350 of them for what was added then: text objects, macros, `:g`, `^V`'s blocks, `:m`, `:t`, `:j` and
`:normal`, mappings and abbreviations. Every key typed goes through one queue
(`vi_queue.go`), which a macro and a mapping put theirs at the front of; one ends at the
first command in it that fails, and `^C` ends one that never would. What one typed command
sets off is one change to undo. A key that may begin a longer mapping waits a second for the
rest. `<F1>` to `<F12>`, `<C-x>` and the names of the keys with no character are read in a
mapping; `<expr>`, `<buffer>` and `<Plug>` are not. `:map` in `~/.exrc` is read, `~/.vimrc` is
not.

Not here, each saying it is not implemented: `gq`, offsets after a search (`/pat/e`),
`>` and `<` of a block, and the text objects for a sentence and a tag. A count before an insert
is ignored, as busybox ignores it, where vim types the insert that many times, and the dot
does not repeat a change made in visual mode. `vim` is not this vi: Git
ships a real one, which PATH still finds by that name.

### Syntax highlighting, and why it is written here

Added 2026-08-24 for eleven languages: **Go, C, C++, Python, shell, Haskell, Prolog,
JSON, YAML, TOML and Markdown**. `nano -H` lists them, generated from the tables so the
list cannot claim a language with no rules.

**The alternative was measured before it was rejected.** micro's `pkg/highlight` is
importable -- three files, MIT, and no tcell at all, which corrects what the editor's
own plan assumed -- and inside this binary it costs 283 KiB plus a 44 KiB YAML corpus.
The 14 MiB ceiling has room for that. What settled it was the *other* ceiling:
`gopkg.in/yaml.v2` does **262 allocations in its own package init**, which would take
the total from 2275 to 2545 against a limit of 2750 and leave 205 for everything after.

Generating Go tables from micro's YAML at build time, keeping its rules and dropping
its parser, is not possible: `Def.rules` and the `rules`, `region` and `pattern` types
are all unexported, so a `Def` can only be built by `ParseDef`, which needs the YAML.

Measured after: **114 KiB and no init allocations at all** -- 2275, unchanged, because
the tables compile behind a `sync.Once` on first use. A third of A's size for none of
its startup cost.

**Wrapping is off, and that is a requirement rather than a preference.** tview's
TextArea has one `SetTextStyle` for all of its text and no per-run styling, so
highlighting happens *after* `Draw` by re-colouring cells -- which needs a screen-cell
to buffer-line map. With wrapping off, `line = rowOffset + row`. With it on, a screen
row is a *display* row and tview's line-start table is unexported, so there is no
mapping at all. The feasibility test that guards this includes the negative control.
micro does not wrap either.

Two things that would fail silently and so are asserted on a drawn frame:

- **The advance is `uniseg`'s**, the same package and rule tview uses: cluster width
  from `boundaries >> ShiftWidth`, except a tab, which is a flat `TabSize` and *not* an
  alignment to the next stop. Anything else and the colours slip a column on every
  indented line, or on every line after a CJK character -- which on this platform is a
  common line. uniseg was already linked, so using it directly cost a line in `go.mod`
  and no bytes.
- **A cell the widget styled differently is left alone**, read back with `Get`. That is
  how the selection and the cursor stay visible without this code knowing either
  exists.

Two engine decisions worth knowing. A **line comment is a pattern, not a region**: as a
region ending at `^$` it never closed, because the scan stops at the end of the line
before an empty match can happen, so the comment carried into every following line.
Measured before the tables were written. And **regions nest where the language says
so** -- Haskell's `{- {- -} -}` is one comment and C's `/* /* */` is not.

The two languages with a trap, both of which had a sample file written before their
rules. Haskell's character literal is a bounded pattern rather than a region, because a
prime is a legal identifier character and `f x' = x'` would otherwise open a string and
swallow the file; `{-#` is a pragma and not a comment. Prolog's `0'a` is the integer for
`a`, and the quote in it is not a delimiter -- it works because the scan is left to
right and the number rule matches at the `0`, one character before a quoted-atom region
could start.

**Go's regexp is RE2 and has no lookahead**, which the YAML and TOML key rules found by
panicking at `MustCompile`. They match the delimiter too, which reads fine; the
imperfection that leaves is that in `msg: hello: world` the second `hello:` also matches,
and telling them apart needs a parser rather than a rule.

**Writing it here was not a compromise.** micro's editing core lives entirely
under `internal/`, which Go forbids importing across modules -- only
`pkg/highlight` is reachable -- and it depends on a *fork* of tcell where this
build uses upstream, and two tcells driving one Windows console is the conflict
`top_view.go:46` already documents. busybox does the same thing with `vi`: its
header reads *"tiny vi.c: A small 'vi' clone"*, about 3000 lines from scratch,
keeping the name and the key language. `nano` itself is a clone of `pico` for the
same kind of reason.

The buffer is tview's `TextArea`, which already handles a cursor, selection,
double-width characters and undo. Two things came out of using it:

- **Its offsets are byte positions, not runes.** `GetTextLength` answers 10 for
  two CJK characters plus `ab` and two newlines. Counting runes put the cursor in
  the wrong place on any line holding a multibyte character.
- `Replace` is used rather than `SetText` for the line commands, because
  `SetText` discards the undo history.

Other behaviours worth knowing:

- **Bytes are saved as they arrived.** The editor does not decode, so it cannot
  re-encode, and a UTF-16 or Latin-1 file keeps its encoding -- the same rule
  `sed -i` follows.
- **`^X` with unsaved changes asks, as nano asks**: "Save modified buffer?", `Y` to
  write it under the name `File Name to Write:` offers and leave once Enter accepts it, `N`
  to leave without, `^C` or Escape to go back; a key that answers nothing asks again, and a
  write that fails stays. `^O` asks for the name the same way, so nano's `^O` and Enter
  writes the file, and another name writes a copy, asking first before writing over a file
  that exists. micro's `^Q` asks "Save changes to NAME before closing? (y,n,esc)" and its
  `^S` writes without a question, as micro's do. Until 2026-11-16 the exit key warned once
  and discarded on the second press, and `^O` wrote at once, so the Enter of nano's `^O`
  went into the buffer as a new line.
- **`^C` never leaves.** It cancels a question or a prompt, and at the buffer says where the
  cursor is, as nano's does. tview stops an application on Ctrl-C by itself, and tcell
  makes the Windows console's Ctrl and c the same key, so until 2026-11-16 `^C` left the
  editor at once and the buffer with it.
- **A line too long for the window moves by itself in nano**, a page at a time while the cursor
  is on it, with nano's reversed `<` and `>` where a line goes on out of sight; every other line
  stays at its start, and so does this one once the cursor leaves it (`editor_sideways.go`).
  micro scrolls the whole view, as micro does. Until 2026-12-29 nano did too, and lines pasted
  with a long one last seemed to have lost the others: the short ones were off the screen.
- **A paste goes in whole**, one undo taking it back, unless a prompt is open, which takes it as
  keys, Enter and all. Taken a key at a time it cost the square of a line's length: a thousand
  lines of 80 took 3.2 s and one of 20,000 characters 53; now 0.11 and 0.04.
- **The editor uses the width it is given**, which it did not until 2026-08-24 and which
was reported from a real terminal rather than found by a test. Two things were wrong and
neither was visible at 80 columns -- the one width the harness runs at.

The key legend was laid out by `footer(80)` **exactly once**, when the view was built, so
a wider terminal kept the 80-column answer: two rows of 61 characters with everything to
the right of them empty. It is now laid out for the width it is actually given, asked
again whenever that changes. Because the row count depends on the width -- seven labels
are two rows at 80 columns and one at 120 -- the layout resizes the legend's row to
match, which happens inside a draw function and therefore settles on the second frame. A
test asserts that settling rather than leaving the one blank row a mystery.

Stretching the columns to fill the width was tried first and looked wrong: seven labels
across two hundred columns left fifty blank characters between each one, which reads as
a bug. Compact columns and more of them per row is what nano does, and a compact legend
can only be as wide as its labels -- 109 characters for seven of them, which is the
honest ceiling.

And the title is now a **bar**, with a background across the full width, which is what
nano has. Before it was twenty characters of text on an otherwise blank line, so nothing
marked the top of the window as the editor's at all -- and that, rather than the legend,
is most of why the window looked like it was not using the terminal.

**Line numbers are on by default**, in a gutter down the left. nano needs `-l` for
this and micro does not; here both have it, for the same reason this editor highlights
by default where nano needs a config file to -- a default that differs from the original
in what it *shows* costs nobody their muscle memory, unlike one that differs in what a
key does. `-l` is accepted and does nothing, so asking for what is already on is not an
error.

The gutter is drawn by the widget that draws the text, not by a second widget beside it.
That is not a style preference: a `TextView` in a Flex would need the text area's scroll
offset copied into it every frame and, sitting to its left, would read that offset
*before* the area had clamped it -- so a fast scroll would show numbers a row out from
their lines. Drawing it inside means the offset is read after `TextArea.Draw` has run,
which is the one moment it is known to be settled. The width follows the line count
(three columns at 99 lines, four at 999) and the gutter is dropped entirely rather than
squeezing the text below twenty columns.

**Both spellings of every key are accepted.** `^_` did nothing on a real Windows
keyboard, and tcell explains why: there is no VT screen on Windows, so input goes through
the console API, and for a control character with Ctrl held tcell adds `0x60` back and
posts a *rune with `ModCtrl`* rather than a `Key` constant
(`console_win.go:725-736`). Which spelling arrives for a given physical key is a property
of the console. So each binding lists both, go-to-line answers to `^/`, `^_`, `^-` and
`M-G` -- nano's own help offers `^/` beside `^_` for the same reason -- and the footer
leads with the one that works rather than the one that reads better. Shift is ignored
when matching, because `_` needs Shift on this keyboard and `/` does not: that is a fact
about the layout, not about the binding.

**Go to line needs two Key constants**, because tcell has two input paths that disagree
about which constant a control chord is. Measured, after two wrong guesses:

- On a terminal, `input.go:450-452` posts `KeyCtrlSpace+Key(r)` for a control byte.
  `KeyCtrlSpace` is 64, so `0x1F` is `Key(95)` -- `KeyCtrlUnderscore`, exactly as named.
  The original binding was right here, and `^_` has always worked on a terminal.
- On Windows there is no VT screen, so `console_win.go` handles input, and for a control
  character whose modifier mask is *exactly* Ctrl it adds `0x60` back (`:725-736`).
  `^_` typed as Ctrl+`-` becomes `0x7F`, which tcell reads as Backspace -- so it deleted a
  character rather than doing nothing. Typed as **Ctrl+Shift+`-`** the mask is Ctrl|Shift,
  the addition is skipped, and it arrives as `Key(31)` -- `KeyUS`.

Both are bound now, so `^_` works on both. Letters never had this problem: `key.go:276`
maps `a`-`z` with `ModCtrl` onto `KeyCtrlA+n`, the same 64-based numbering, so the two
paths agree for them. Punctuation has no such mapping, which is why this binding and no
other was broken. `Esc` then `G` is bound as well -- it is what `M-` means on a terminal,
tcell already implements it there (`input.go:104-110`), and it is the only meta spelling
that survives the Windows path, which reports Alt with a letter as no character at all and
drops the event (`:741-744`).

Ctrl+Backspace is deliberately not bound. It is what Ctrl+`-` degenerates into on Windows,
but it is also a real editing key, and taking it to rescue a chord the console has already
mangled would cost more than it gains.

The test that missed this pressed `KeyCtrlUnderscore`, the same constant the code bound --
it proved the code equalled itself. It presses both constants now, and
`TestTcell_theTwoInputPathsNumberControlKeysDifferently` pins the arithmetic so a tcell
upgrade that renumbers either block fails loudly.

**`^G` is a panel, not a row.** It used to write the key list onto the message row,
immediately above the legend that already shows the key list, so help drew a second row
of key names under the first. `top` made the same mistake and `c5a1a44` fixed it the same
way: the keys are already on screen, so what a legend owes the reader is what is *not* --
the absences, with reasons, and which language the buffer was lexed as.

The panel also carries a **key reader**: any key pressed while it is open is named rather
than acted on, in the terms the binding table matches (`Key` constant against rune, and
the modifier mask). That is not a debugging affordance left in by accident. Two attempts
to guess what this console sends for `^_` were both wrong, and a terminal that can be
asked turns the next such question into a measurement.

**Replace is implemented**, and `-H` no longer lists it as absent. nano binds it to `^\`
and micro to `^R`; every match is confirmed with `y`/`n`/`a`/`q`.

That confirmation is why it was deferred. The prompt the editor already had collects a
line and fires on Enter, which is right for "what shall I search for" and wrong for "shall
I replace this one" -- pressing Enter after every `y` through forty matches is not a
feature. So there are two prompt kinds now, and the single-key one is checked *first*:
while a confirmation is open every key is an answer to it, including the letters that are
otherwise bindings. Without that ordering, answering a replace could quit the editor.

**The scan starts at the top of the buffer**, where nano starts at the cursor and wraps.
Starting at the top is the answer to "fix every occurrence in this file", which is what
replace is nearly always for, and it has no wrap condition to get wrong -- no question of
whether the run has come back round to where it began, and no way to be left wondering
whether some were missed.

Replacing a string with one that contains it terminates: the scan steps past what it
*wrote*, not past what it matched, so `a` to `aa` does not find the `a` it just produced.
An unrecognised key asks again rather than guessing -- guessing `n` would be safe and
guessing `y` would not, and a prompt that silently treats every stray key as "no" is one
people learn to distrust.

**Rewriting the buffer used to delete the file's last newline.** `^K` and `^U` rebuilt it
with `strings.Join`, which is not the inverse of the line split: the split drops the empty
element a terminating newline produces, correctly, and Join has no way to know it was ever
there. So cutting a line from a file that ended in a newline and saving wrote it back one
byte short. Found while writing replace, which rebuilds the buffer the same way and would
have inherited it. There is one helper for this now rather than the rule repeated at each
call site, because the next thing that rewrites the buffer would forget it otherwise.

**A terminal is required, and merely having a file on stdin is not enough.**
  `nano file < /dev/null` leased successfully and then hung waiting for keys that
  would never arrive; the check is now whether stdin is a terminal.
- A file that does not exist opens as a new buffer rather than failing. More than
  one file is refused, since there are no buffers to put the second in.

The interactive path is tested headlessly over tcell's simulation screen, typing
keys and asserting the file on disk. That needs polling rather than assuming
synchrony: an injected key and a `QueueUpdate` callback share one select loop with
no ordering between them, so a read taken straight after a key press can see the
frame *before* it was handled.

**And polling for the right thing.** A second version of that trap cost a real
finding: a test of `^G` waited for a key label, matched it in frame zero because the
*footer* already shows every label, and then asserted against a frame that predated
the help message. Waiting for a string that was already true is not waiting. It now
waits on `Keys:`, which only the help line produces.

**The prompt is a second input mode, and that is where the tests concentrate.**
While one is open every key means something different, so search, go-to-line and
help are asserted for the thing that would be silently wrong: that the typed term
goes into the prompt and *not into the file*, that Escape restores editing and the
abandoned term never reaches disk, that Backspace edits the prompt rather than the
document behind it, and that an action key -- `^X`, which quits -- is swallowed
rather than fired.

**One defect came out of it, in line counting.**
`strings.Split("a
b
", "
")` answers three elements, because a newline is a
terminator and Split treats it as a separator. So every file ending in a newline --
which is every well-formed text file -- had one line more than it has, and
`^_ 9999` on a sixty-line file answered "Line 61". One helper now does the splitting
for both the line count and the cursor's byte arithmetic; an empty buffer stays one
empty line rather than zero, because zero would divide by the line count in the
search wrap.

### The archivers, and where an entry may land

`tar` and `unzip`, added 2026-08-22. Interoperability verified in both directions
against busybox, Windows' own `tar.exe`, and PowerShell's `Compress-Archive`.

**An archive is untrusted input that names its own destinations**, so extraction
checks every entry before creating anything, through one helper the archivers
share. `applet-test-inventory.md` names "path traversal safety" as this group's
test focus; the Windows hazard list is longer than the Unix one. An entry is
refused when it is:

| hazard | why it matters here |
| --- | --- |
| `../escape`, `a/b/../../../escape` | checked *after* cleaning, so a prefix test cannot be fooled |
| `/absolute`, `C:\x`, `C:/x` | absolute or drive-qualified |
| `C:relative` | drive-*relative*: resolved against that drive's own current directory |
| `NUL`, `nul.txt`, `sub/CON`, `COM1.tar.gz` | Windows resolves these in **every** directory, so extracting one writes to the device and silently loses the data |
| `evil.`, `evil ` | Windows strips a trailing dot or space, so these collide with `evil` |
| `FOO` beside `foo` | NTFS is case-insensitive, so the second silently overwrites the first |
| a link whose target leaves the root | a later entry writing *through* the link escapes |

Each hazard has a test with a hand-built archive, and each asserts two things: the
entry was refused **and nothing was written outside the root**. The second is the
one that matters -- a refusal reported after the file was created is no refusal. A
hostile entry is skipped rather than aborting, so one bad name does not cost the
honest ones.

**The links an archive holds are made**, by tar, cpio and unzip through one helper
(`archive_links.go`), since 2026-12-27; tar skipped each with status 0, and the others
wrote a file holding where it led. A hard link is made as it is reached, to an entry
extracted before it. Symbolic links wait until the rest is done: a target checked
against the root is checked by its name, and `here -> .` with `up -> here/..` passes
where `up/evil` written through them would not stay inside, so nothing is written
through one at all; and Windows wants to know whether a symbolic link leads to a
directory, which is only there to be asked at the end. Windows allows them to an
administrator or under Developer Mode. Where it does not, each is named with the
reason, the other files are extracted, and the status is 1; busybox-w32's tar stops at
the first it cannot make.

**Junctions** are symbolic links to every applet, as busybox-w32's `lstat` has them, since
2026-12-27: `tar`, `cpio` and `cp -a` store or copy one as a link, `find -type l` and `test -L`
find it, `find -L` goes through it, `chmod -R` and `rm -r` do not, and `ls -F` marks it `@`. Go
calls one neither a link nor a directory, so `tar` and `cpio` ended the archive at the first,
which in a pnpm `node_modules` is at once. `cp -a`, `-d` and `-P` make a junction of a junction,
where busybox tries a symbolic link and is refused the privilege. A volume mounted on a directory
is not one. `zip -r` goes through any link to a directory, as Info-ZIP does without `-y`; it ended
there. A name with a slash after it, `find link/` and `ls -ld link/`, is what the link leads to.

**Backslashes are normalised, not refused**, and that is an interoperability
decision with a measurement behind it: PowerShell's `Compress-Archive` writes
backslash-separated names -- `src\a.txt` -- against the zip specification, which
mandates `/`. Refusing them made every PowerShell-made zip completely
unextractable, and PowerShell is the most likely producer of a zip on this
platform. Normalising is not a weakening, because `a\..\..\evil` becomes
`a/../../evil` and the escape check still catches it; what it costs is that a Unix
file *literally* named `a\b` becomes `a/b`, a rare misreading with no security
consequence and the same thing every Windows unzip does.

**Listing does not check**, deliberately: `tar -t` is how somebody inspects an
archive they do not trust, so hiding the hostile entry would defeat the purpose.

`tar` reuses this build's own gzip, bzip2, xz and lzma, so `-z`, `-j`, `-J` and `--lzma`
need no second program, to write an archive or to read one. busybox's tar writes xz and lzma
through an `xz` it finds on PATH, which a Windows machine has not got, and its own `xz`
only reads. Under `-a` the name says which, gz, bz2, xz or lzma at its end, a `.tgz` as a
`.tar.gz`, as busybox reads the name. With none of them the data says, as busybox's tar
reads it: gzip's magic, bzip2's or xz's, so `tar xf a.tar.gz` needs no z. busybox reads the
magic only from a file it can seek back in, and says `invalid tar magic` of a pipe; here a
pipe is read the same way as a file. An archive that says `ustar` where a tar header does is
plain, whatever its first name begins with.

**What `tar` takes**, as busybox selects it. Listing and extracting take the
FILEs named and what is under them, each a pattern matched against as many
leading components of an entry's name as the pattern has: `src/sub` takes
`src/sub/b.log`, and `src/*.txt` takes `src/a.txt`. `--exclude` and `-X` are
matched the same way, so `*.log` there matches a first component only.
`--strip-components` shortens the names as they are written; the FILEs select by
the names the archive holds, and `tar -t` lists them whole. Creating leaves out
what an exclusion matches at the start of any component. A file already there is
removed and written anew, so a link there is replaced rather than written
through; `--overwrite` writes into it, and `-k` stops the extraction at it.
Modification times are restored but under `-m`, a directory's too, set at the end,
where busybox-w32's are changed again by what is written into them.

**What `tar` takes of GNU's**, since 2026-12-27. `-r` adds to the end of an archive and
`-u` what is newer than the archive's own copy, neither to a compressed one, which is left
as it was. `--wildcards` has a FILE matched as GNU's tar matches one, a `*` crossing any
number of components, and `--no-anchored` from the start of any; without them a FILE is a
pattern all the same, busybox's. `--exclude-vcs`, `--null` for `-T`, `--skip-old-files`,
`--keep-newer-files` and `--remove-files`, the last once the archive is whole. What a release
script says to make the same archive twice: `--sort=name`, `--owner`, `--group`,
`--numeric-owner`, `--mtime` with `--clamp-mtime`, `--format=ustar|pax|gnu`; and
`--transform 's,^,name-1.0/,'`, sed's `s` over each name and where a link leads, before
`--strip-components` as GNU has it. `-p` is busybox's and changes nothing, a mode being
restored without it. Refused by name: `-P`, `-A`, `-d`, `--delete`, `-S`, `-I`, `-b`,
`--one-top-level`, `--one-file-system`, `--same-owner`, `--totals` and the tapes.

**A mode is stored as `stat` prints it**, by tar, cpio and zip, which is busybox-w32's: a
script or a program 0755, another file 0644, or 0664 and 0775 under a umask of 002, a
read-only one 0444. tar and zip stored Go's until 2026-12-27, 0666 and 0777, which root's tar
on Linux gives the files it makes, and cpio had 0644 for a script. Extracting restores the
one permission Windows keeps, as busybox-w32 does: a file stored without its owner's write
bit is made read-only, by unzip only from an archive made on Unix, which alone has modes.
Extracting over a read-only file replaces it, where busybox's `unzip -o` stops.

A name `tar -c` cannot store -- one that is not there, a file or a directory
that cannot be read -- is said and passed over, the rest stored, and the status
is 1 after busybox's closing words, `tar: error exit delayed from previous
errors`. The archive being written is not stored in itself.

A name is stored as it is given, and what is under a directory is joined to it
as busybox joins it, so `tar cf a.tar .` holds `./f.txt`. What busybox takes off
the front of a name -- slashes, a leading `../`, everything up to the last
`/../` -- is taken off, and said the first time: `tar: removing leading '../'
from member names`. On Windows a drive is taken off too, which busybox-w32
keeps, though no tar extracts `C:/x/f.txt` where it says.

`-C` is where creating finds the names, wherever it stands among the
arguments, as busybox changes to it once the archive is open; the archive and
`-T`'s list are found where tar began. A `-C` that is not there is refused
before the archive is opened, where busybox has already emptied it.

`-v` names each entry, and a second `-v`, or `-t` with one, gives busybox's long
line: the mode as `ls -l` has it, the owner and group, the size, the local time,
the name, and where a link points. The names go to stdout, but to stderr where
stdout carries the archive or, under `-O`, the data. Two answers are not
busybox-w32's. Its build lists the owner and group by number even where the
archive names them; busybox lists the names by default, and so does this. And
under `-O` busybox mixes the names into the data.

Two answers are not busybox's. A FILE that took nothing is said and fails the
command; busybox asks instead whether an entry it took is *spelled* like the
FILE, so `tar xf a.tar 'src/*.txt'` fails there having extracted what it
matched, and only the first such FILE is named. And a directory standing where a
file is extracted is `Is a directory` here, as busybox says on Linux, where
busybox-w32 says `Permission denied`.
`unzip` requires a file operand and says why: zip keeps its central directory at
the *end* of the file, so it cannot be read from a pipe. With neither `-o` nor
`-n`, an existing file is left alone and said so -- busybox prompts, and there is
no prompt here.

What `unzip` prints is busybox's: `Archive:  NAME`, then `   creating: DIR/` and
`  inflating: NAME` on standard output, and `-l`'s and `-v`'s tables column for
column, the archive's DOS dates month first. The total counts the entries listed,
where busybox's counts every entry in the archive. NAME may leave out its `.zip`,
`-d` makes one level and then must change into it, and a pattern is fnmatch's,
which a `*` crosses a slash in.

### `cpio` and `ar`, the two with no library behind them

Added 2026-08-23. Go has no package for either format, so both headers are read
and written byte by byte here -- which is why the tests are unusually specific
about columns and padding.

**Both go through the same containment helper `tar` and `unzip` use**, and both are
run against the whole hostile-name table for exactly that reason: a shared helper
is only shared if every caller reaches it.

- **`cpio` archives a *list*, not a tree.** That is the whole reason it still
  exists: `find . -name '*.go' | cpio -o -H newc > src.cpio` takes exactly the
  names on stdin, where `tar` would descend them. It is the pair to `find`, and
  `-0` reads the NUL-separated form `find -print0` writes -- the same splitter
  `xargs -0` uses, because it means the same thing.
- **The older formats are read too**, which busybox's cpio refuses: `odc`, POSIX's and macOS's
  `.pkg`'s, and the old binary one, in either byte order, which is what Debian's
  `ls | cpio -o` writes. The magic says which. `-H odc` is written, and says so of a file its
  header has no room for; the binary format is not.
- **A missing trailer is reported.** cpio ends with an explicit `TRAILER!!!` entry,
  so truncation is knowable rather than a guess.
- **What it says is busybox's**: reading an archive ends with `N blocks` on stderr,
  unless `--quiet`, and writing one says nothing. A pattern is fnmatch's, so a `*`
  crosses a slash, and `-i --to-stdout` writes each file's data to stdout instead.
- **`ar`'s operation is a verb**, not an option: `ar t lib.a`. Only the *first word*
  is examined, and that is a fix rather than a preference -- scanning every argument
  meant a Windows temporary path, which contains a `p` in `AppData`, was read as the
  verb, had a letter removed from its middle, and came back to the option parser as
  `-C:\Users\...`. Every letter of that first word must also be one `ar` knows, which
  is what makes `ar libtest.a` refuse on its `l` the way GNU does instead of finding
  the `t` in the file name.
- **`ar r`, `q` and `d` write the archive beside the one that is there**, which gives its
  name up only to a whole one: a half-written library that looks like a real one is worse
  than none. A name longer than the header's sixteen columns goes in GNU's table. An index of
  symbols says where each member was, so it is left out of an archive changed here, and
  that is said; `s`, which makes one, is run by the compiler's `ar` on PATH.
- **A member whose name cannot be resolved is skipped, not fatal.** A stored
  `/absolute.txt` arrives here as an unreadable long-name *offset* rather than a
  path, and aborting on it would cost every honest member after it. The header gave
  the size, so the stream stays aligned across the skip.
- Two fields are synthesised rather than invented: **uid and gid are written as
  zero**, because Windows has no numeric owner and busybox-w32's own answer of 4095
  is not a user either; and the **mode** is what `stat` prints of the file, as **The
  archivers** says, or in an `ar` archive 0644 or 0444, as GNU's deterministic ar has it.

Interoperability verified in both directions against busybox-w32 v1.38.0: `cpio -t`
and `-tv` match byte for byte including the `N blocks` line, each reads the other's
archives, and a nemosh-made archive is the same 388 bytes as busybox's for the same
input -- differing only in the inode serial, the owner, and the mode, all three
documented above. `ar t`, `ar tv` and `ar p` are byte-identical.

### The compression filters

`gzip`, `gunzip`, `zcat`, `bunzip2` and `bzcat`, added 2026-08-22, and `bzip2`,
2026-10-05. Round trips verified in both directions against busybox-made archives.

**These are stream filters, and that is why `tar.exe` does not cover them.**
Stock Windows ships `tar.exe` and `curl.exe` and neither `gzip` nor `unzip`
(measured). `... | gzip > x.gz` and `zcat log.gz | grep` are pipelines; bsdtar
cannot stand in for either.

- **A file operand is replaced and the original removed**, unless `-k` or `-c`.
  That is both references' default and the behaviour that surprises people.
- **Removing the original is where Windows differs from Unix**: a file cannot be
  deleted while a handle to it is open. The first draft here held the source open
  across the remove and failed with *"The process cannot access the file because
  it is being used by another process"* — and would have passed silently on Linux,
  where the unlink succeeds regardless. The source is now closed first.
- An existing companion is not overwritten without `-f`, so a second run cannot
  silently destroy an archive; and a half-written companion is deleted on failure,
  so a truncated archive never looks like a real one.
- **A FILE is taken in busybox's order**: stat'ed, then opened, then named, and the
  companion made only where nothing is -- `cannot open 'FILE.gz': File exists`. So
  `gzip f` a second time says f is not there, which is so, and a directory is
  `cannot open 'd': Is a directory`, where busybox-w32 says `Permission denied`.
  A FILE named `-` is standard input, to standard output.
- **The companion has the original's permissions**, less the umask's, so a private
  file's archive is private too; and `gunzip` gives the file it writes the time
  the data holds, the last member's, as busybox's does.
- `.tgz` and `.tbz` stand for `.tar.gz` and `.tar.bz2`, so decompressing one
  restores the `.tar` rather than losing the extension.

**`bzip2` compresses through dsnet/compress**, since the standard library only
decompresses it; until it did, the name was left unregistered, so PATH lookup could still
find a real `bzip2.exe`. Its output is the format's and any bunzip2 reads it, busybox's
too, though it is not byte for byte busybox's. The same reasoning leaves `lzop` and the
Linux package formats unregistered.

Two divergences from busybox that writing these tests found, both in `tar` and both
cases of doing something quietly instead of refusing:

- **`tar -c -x` chose an operation instead of refusing.** A switch on the three
  letters in order meant `tar -c -x -f a.tar src` created the archive and ignored
  the `-x`, and somebody who typed both meant one of them and got the other half the
  time. busybox refuses the same invocation by printing its usage. Exactly one of
  `-c -t -x` is now required, which is also what this applet's own sibling `cpio`
  already did for `-t -i -o`.
- **`-C DIR` created the directory instead of requiring it.** The directory appeared
  as a side effect of writing the first entry into it, so `tar -xf a.tar -C /tpm`
  made a new directory rather than reporting the misspelling. The option is spelled
  "change to this directory", and changing to one that is not there is an error;
  busybox says `can't change directory to 'nope'` and GNU agrees.

**`bunzip2` and `bzcat` had no test at all until 2026-08-23** -- registered,
documented here, and run by nothing, with `tar -j` untested alongside them. They
worked when finally tried by hand, which is the bad kind of luck: a silent
regression had nowhere to be caught. Their fixtures are *literals* from busybox, so the
reader is tried on what another bzip2 wrote and not only on what this build's own writer
makes.

One divergence where the reference is broken: **busybox's `zcat` cannot read a
pipe.** `cat x.gz | busybox zcat` answers `lseek(...): Invalid seek` while
`busybox zcat < x.gz` works — it seeks on its input, which a redirect allows and a
pipe does not. This reads sequentially, so both work.

Each of the five says what busybox's says of data it cannot read, in its own name and
without the FILE's: `gunzip: invalid magic`, `corrupted data`, `unexpected end of
file`, `crc error`. `zcat` reads bzip2, xz and compress's `.Z` as well as gzip, as busybox's
does, the data's first bytes choosing, and anything else is `no gzip/bzip2/xz magic`. What follows a gzip member or a bzip2 stream, and is not another, is passed
over. Where busybox's `bunzip2` gives its decoder's return code, `bunzip error -3`,
this says what its `gunzip` says of the same fault.

### The network clients

`wget`, `nc`, `whois`, `ssl_client`, `httpd`, `ftpget` and `ftpput`, added
2026-08-23. Every test runs against a server started by the test: a test that
needs a name resolved is a test that fails on a train.

**busybox-w32 keeps only these seven**, out of the dozens busybox has, because
Windows lacks the APIs for the rest — so this is the whole networking group rather
than a selection from it.

- **The sockets are Winsock's**, from 2026-11-17, through `internal/netio`, as
  busybox-w32's are: overlapped reads and writes, ConnectEx and AcceptEx, not
  inherited by a child, and Winsock started only when a socket is wanted.
  `httpd` is its own server over them and `wget` its own client, where both were
  `net/http`'s.
- **TLS is native, so there is no `ssl_client` helper in the pipeline.** busybox's
  `wget` cannot speak TLS and shells out to `ssl_client` for it; this `wget` does
  TLS through `netio`. `ssl_client` is still here, for what the name actually means
  — `openssl s_client` on a machine with no openssl — and `wget` does not use it.
- **TLS is Schannel's**, from 2026-11-17, as busybox-w32's is: the protocols and
  cipher suites Windows has enabled, so TLS 1.3 where Windows offers it (Windows 11
  and Server 2022) and 1.2 on Windows 10. A certificate is judged by the system's
  chain engine against the system's roots, as `crypto/x509` asked it to be before,
  with no revocation check, and a refusal says why: `signed by unknown authority`,
  `not valid for NAME`, `has expired`. There is still no way to skip the check.
  When `ssl_client`'s input ends nothing is sent, as busybox's sends nothing: TLS
  can only end the whole session, and a server that takes close_notify for the end
  may not answer what it was sent. It was close_notify, `crypto/tls`'s way, before.
- **`wget` follows busybox's client**: sixteen redirects at most, a 303 as a GET,
  credentials in the URL as Basic and not to another host a redirect names; `-T` is
  how long the connection and each read after it may take, 900 seconds unless
  given, where it was thirty for the whole fetch; `-S` prints the status line and
  every header field; nothing is asked for compressed, and there is no HTTP/2.
- **A proxy is the shell's environment's**, `http_proxy` for an http URL and
  `https_proxy` for an https one, in either case, and none under `-Y off`, as busybox
  reads them — from the variables the shell exports, not from the environment nemosh
  started with. Two things busybox does not do, and `net/http` did while it fetched
  for `wget`, are kept: `no_proxy` names hosts that go direct (`*`, a name and what is
  within it, `.name` only within it, an address, a CIDR prefix, any of them with a
  port), and so does a loopback address, always; and an https URL goes through a
  CONNECT tunnel, where busybox sends the request to the proxy in the clear. The
  proxy's credentials, if its URL has them, go as `Proxy-Authorization`. An `https://`
  proxy is spoken to over TLS, and a `socks5://` one (or `socks5h://`) in SOCKS 5, the
  host looked up at its end and the URL's credentials sent; busybox speaks to neither.
- **`httpd` limits what it reads**, being the one parser a network reaches: a
  request line past 8 KiB is 414, a header past 16 KiB or 100 fields 431. One
  request a connection, 64 connections at once, ten seconds for a header. It
  answers a single range as 206 and one past the end as 416, an If-Modified-Since
  not older than the file as 304, and anything but GET and HEAD as 405 with `Allow`.
- **A name that came from the server is checked like an archive entry.** `wget`
  takes its output name from the URL's last path element, and a redirect chooses
  that; so it goes through `safeArchivePath`, the same helper `tar` and `unzip`
  use. `httpd` puts every request path through it too. A URL is untrusted input
  naming a destination, which is exactly what a tar entry is.
- **A 4xx or 5xx is a failed download**, not a file whose contents are the error
  page. Writing the body would leave something that looks like a success.
- **`--spider` is a HEAD**, not a GET with the body discarded — the caller said not
  to download it.
- **`nc -e` is refused by name.** Running a program on a connection is a remote
  shell, and this build does not offer one.
- **`ssl_client` always verifies the certificate**, with no option to skip: a TLS
  pipe that does not check the certificate is a plaintext pipe wearing a costume.
- **FTP is passive-only.** Active mode asks the server to connect *back*, which no
  machine behind a router or a Windows firewall can accept, so offering it would be
  offering something that mostly fails.
- **The two FTP argument orders are mirrors, and getting that wrong was invisible.**
  `ftpget HOST [LOCAL] REMOTE` against `ftpput HOST [REMOTE] LOCAL` -- in both, the
  file being *written* is named first. `ftpput` had them reversed, so
  `ftpput host remote.txt local.txt` read `remote.txt` from disk and uploaded it as
  `local.txt`. With one file operand the two names collapse to the same string, and
  every test that existed passed one operand or none, so nothing caught it until the
  applets were run against an FTP server the tests start.
- **`httpd` binds 127.0.0.1 unless `-a` says otherwise**, where busybox binds every
  interface, and it runs **no CGI**. Reaching the network is a decision; CGI turns a
  file server into an execution service. Both defaults are asserted by tests.
- **`nc` waits for the reply, and getting that wrong was invisible.** Copying both
  ways and returning on whichever direction finished first looks symmetric and is
  not: for a request and a response, which is most of what `nc` is for, the *write*
  side always finishes first, so `nc` exited before reading a byte. Go's `select`
  chooses uniformly among ready cases, so the passing test was a coin flip per run
  -- it took a manual `nc 127.0.0.1 8231` against this build's own `httpd` to see
  the empty output. The read side is now what ends the session, and the test's
  server reads to EOF before replying, so the old behaviour cannot pass by luck.
- Two more found in the writing, both Go-shaped rather than protocol-shaped:
  `<-ctx.Done()` in a goroutine **leaks that goroutine forever** when the context is
  never cancelled, because an uncancellable context's `Done()` is a nil channel and
  a receive from one never returns (`context.AfterFunc` now); and `httpd` served a
  directory's `index.html` **twice**, once through `http.ServeFile` with a
  fabricated request and once by writing the bytes.

**Three of these had no end-to-end test until 2026-08-23**, and saying so is more
useful than the fix: `ftpget` and `ftpput` had only a unit test on the passive-mode
reply parser, `whois` only on its server table, and `ssl_client` none at all. All
three now run against a server the test starts -- including a written-out FTP server
that answers USER, PASS, TYPE, PASV, RETR and STOR, and whose greeting is
deliberately multi-line so a client that reads only the first line of a reply goes
out of step and fails. `ssl_client` is asserted in the only direction its own design
allows: a Go test server's certificate is signed by a CA no trust store knows, so a
*successful* handshake would need the verification-skipping option this build
refuses to have, and the refusal is what gets tested.

**The bundled `completions/wget.toml` was removed in the same change.** It
described GNU wget, and its own comment said the point of the file was that one
name can be two programs. A nemosh `wget` makes it three, and `internal/capability`
— which a test binds to behaviour by running the applet — now answers for the name,
so keeping a second unverified description of it was the one thing the completions
rule forbids. `NEMOSH_OVERRIDE_APPLETS=wget` still reaches a real `wget.exe`;
`scripts/completions/generate.py wget` writes a spec for the one installed.

### The encoding tools, and the policy they settle

`dos2unix`, `unix2dos` and `iconv`, added 2026-08-22. All seven measured forms
agree with busybox byte for byte.

**`iconv` settles a question two other applets were waiting on.** `sed -i` and
`wc -m` were both recorded as outstanding on UTF-16 input, and the blocker was
the same for each: neither had a policy for which encoding to *write*. `iconv` is
the tool whose entire job is that choice, so the policy lives there and the others
can follow it:

- **An encoding is named, never guessed.** `-f` and `-t` are explicit and there is
  no detection step — the same rule `grep` follows in honouring only a byte-order
  mark and never sniffing. Guessing is how a binary gets rewritten.
- **Both default to UTF-8**, so a bare `iconv file` is a no-op rather than a
  surprise.
- **No byte-order mark is written** unless the named encoding is one of the
  explicit BOM forms. An uninvited BOM breaks `#!` lines and CSV headers.
- **A character the target cannot represent is an error**, not a silent
  substitution: `conversion error: Illegal byte sequence`, after what came before
  it is written, as busybox-w32 says it. `-c` passes over it on purpose, and over
  input that is no character.
- **The conversion is Windows's own**, from 2026-11-17, as busybox-w32's is (its
  iconv is win_iconv): MultiByteToWideChar and WideCharToMultiByte, without best fit,
  and MLang for EUC-JP and ISO-2022-JP, so every code page Windows has can be named.
  A name is one of busybox-w32's 358 aliases, whatever its case, `CP123` or `123` for
  a code page by number, and `//IGNORE`, `//TRANSLIT` and `//NOCOMPAT` may follow
  one. A name Windows has not got is `iconv_open error: Invalid argument`, busybox's
  words. It was golang.org/x/text's forty or so encodings, a megabyte of tables.

`iconv -l` is busybox-w32's list of 358, in its order, which names some code pages
a given Windows has not got: those are refused as busybox refuses them. busybox's
iconv opens its first operand again for every operand after it; each is read here.
A character split where one read ends is converted whole, which busybox's does not
do under `-c`. A run of characters is converted in one call each way, and a run with
something in it the calls refuse goes a character at a time, as win_iconv goes, so
what is written and where it stops are the same; over a 27 MB file to UTF-16LE that
is 153 ms here and 489 ms in busybox-w32.

`dos2unix` and `unix2dos` are one implementation, the direction chosen by the name
and overridable with `-u`/`-d`. Two behaviours are worth knowing:

- **A file operand is converted in place** and nothing goes to stdout. That is
  busybox's default and it is the trap in this applet.
- **A lone carriage return survives.** Only the CR of a CRLF is removed, because
  on an old Mac file a bare CR is the line ending itself and dropping it would
  join every line into one. Binary data with a stray CR is likewise untouched.
- **Running `unix2dos` twice is safe.** The input is normalised to LF first, so no
  CR is ever doubled — a bare LF-to-CRLF replacement produces CRCRLF on its second
  run.
- An unchanged file is not rewritten, so its modification time survives and a
  build system is not told it changed.

### The small text tools, and `free`

Eleven applets added on 2026-08-22: `free`, `factor`, `fold`, `tsort`, `strings`,
`ascii`, `expand`, `unexpand`, `join`, `base32`, `shuf`. **30 of 31 measured forms
agree with busybox-w32 byte for byte**; the exception is a stray operand, where
busybox silently ignores `ascii extra` and this refuses it — the same laxness
already diverged from for `find )`.

Four things here are not guessable:

- **`free`'s Swap row is Windows' commit charge**, not a swap file. There is no
  swap partition to measure, and commit is the number that says whether the next
  allocation will be refused. The `shared` column is always zero because Windows
  has no equivalent counter, and inventing one from working-set overlap would be a
  guess presented as a measurement. `free` reads the same sampler `top` draws its
  meters from, so the two cannot disagree about the machine's memory.
- **`tsort`'s order among independent items is unspecified, and all three
  implementations differ.** For `a b / b c / d e`, busybox answers `a b d e c`,
  GNU answers `a d b e c`, and this answers `a b c d e`. All three satisfy the
  constraints. The input-stable order is chosen because it is the only
  reproducible one: two runs over one file agree, so a diff between them means
  something.
- **`join` is busybox's merge join.** Each file is read a set at a time, the
  lines in a row that share a key, so the files must be sorted on their join
  fields and lines out of order are not paired, as in busybox and POSIX; a loop
  over every pair of lines paired them. `-1` and `-2` are per-file fields: `join
  -1 2 -2 1` joins the second field of the first file to the first of the
  second. `-j` sets both; it is GNU's and busybox does not have it, offered
  because refusing a standard option is the worse divergence. An `-o` list of
  nothing but `0`s prints the key once for each, where busybox reads past the
  list and prints it more.
- **`ascii`'s column spacing is busybox's hand-tuned layout** — the gaps are 11,
  11, 9, 9, 9, 10, 10 characters, so it cannot come from one format string. The
  table is read *down*: the first column is 0–15, not 0,1,2 across. Reading it
  across is the obvious implementation and gives a completely different table.

`expand` and `unexpand` count the **cells a terminal draws**, as busybox's
unicode_strwidth does, so a tab after CJK text lands where it looks like it should;
busybox-w32 counts bytes, its unicode support being off. `fold` counts **runes**, so a
wrapped line is never cut through a character.
`shuf` is the one applet whose output is deliberately not reproducible, so its
tests assert the multiset and the count rather than an order.

### The checksum family

`md5sum` and `sha256sum` were the only two. busybox-w32 also has `sha1sum`,
`sha384sum`, `sha512sum`, `sha3sum`, `cksum`, `crc32` and `sum`, and a clean
Windows machine has none of them — which is most of why anyone reaches for a
checksum tool at all. All seven landed on 2026-08-22. 58 of 58 measured forms
agree with busybox byte for byte, over `hello
`, an empty file, a single byte,
1500 zero bytes and 100 KB of random data.

Three of them are easy to get plausibly wrong, so each is stated:

- **`sha3sum` defaults to 224 bits**, not 512. Measured. And SHA-3 is not SHA-2
  truncated — SHA3-224 and SHA-224 are different functions over different
  permutations — so it cannot share a constructor with the others. All four
  widths were cross-checked against Go's `crypto/sha3` as well as against
  busybox, because a wrong constant yields a digest that looks fine and is
  useless.
- **`cksum` is not `crc32`.** POSIX's CRC walks a different polynomial
  most-significant-bit first, feeds the file *length* through the register
  afterwards, and complements the result. It cannot come from Go's `hash/crc32`,
  whose tables are all reflected: handing that package cksum's polynomial gives a
  plausible number that is not cksum. The clearest single check is an empty file,
  which answers 4294967295 — the complement of an untouched register.
- **`sum` has two incompatible algorithms.** BSD (`-r`, the default) rotates the
  accumulator right before adding each byte and counts 1024-byte blocks; System V
  (`-s`) folds a plain byte total twice into sixteen bits and counts 512-byte
  blocks. The fold is done twice because the first can itself carry out of sixteen
  bits, which is a real difference above about a megabyte.

**`sum` omits the file name for a single operand but keeps the blank before
it**, `36979     1 `, as busybox's one format prints it with an empty name; GNU
leaves the blank out, and so did this. System V's `-s` always names what it read,
standard input as `-`, and `-r` wins over `-s` whichever comes first. A `-` named
is printed as `-` by `sum`, `cksum` and `crc32` alike; only standard input read
for want of an operand goes without a name.

### `read -e` and `-i`

bash's, which busybox's read has not, and taken under every name. Where the input is a
terminal the line is read by the prompt's own editor (`cmd/nemosh/lineedit_read.go`, which
the runtime is given): its keys, `bind`'s and `set -o vi`'s among them, `-p`'s prompt before
it and `-i`'s text in it to begin with. It is no command, so nothing is coloured or suggested,
and Tab completes a file's name, as it is spelled, `read` taking no quoting off it. There is
no history to walk. Ctrl-C there stops a script, its INT trap run, as at a plain read. From a
file or a pipe neither option does anything, as in bash, and nor do they with `-s`, `-t`, `-n`,
`-N` or `-d`, where bash's still edits.

### A lone `-` is standard input

POSIX gives `-` that meaning for every utility taking file operands, and it is
how a script mixes a stream into a list of files:

```console
$ cat header.txt - footer.txt
```

**Eleven applets answered `No such file or directory` for it** until 2026-08-22 —
`cat`, `head`, `tail`, `wc`, `grep`, `sed`, `sort`, `nl`, `rev`, `base64` and the
checksums — while `cut`, `uniq`, `paste` and `comm` each carried their own
`operand == "-"` check. Four private answers and eleven omissions is what one
shared seam is for; it is `OpenProcessOperand`.

Closing the operand does not close the shell's stdin, so `cat - -` finds the
stream empty rather than closed. The wrapper forwards `ReadContext` rather than
using `io.NopCloser`, because a `NopCloser` would hide the cancellation the shell
puts there and `cat -` alone would stop being interruptible — the same
wrapper-hides-capability bug this package has had three times.

`head` and `tail` also **carry on past an unreadable operand** now, reporting it
and leaving status 1 behind, where they used to stop: `head -n1 a.txt nosuch b.txt`
silently dropped `b.txt`. The `==> name <==` header is written after the open
succeeds, so a file that could not be read no longer gets a header above the
error saying it is missing.

**The header rule is POSIX's**, taken from `head`, which specifies the shape
exactly:

> `"\n==> %s <==\n", <pathname>` — "except that the first header written shall
> not include the initial &lt;newline&gt;", and only "when more than one *file
> operand* is specified".

So the blank line belongs to the *following* header rather than trailing the
previous block, which is why there is none after the last file; and the rule keys
off how many operands were named, not how many opened. POSIX's `tail` takes a
single file operand and says nothing about headers, so the multi-file form is an
extension and follows `head`.

That leaves two places where busybox's own `head` and `tail` disagree with **each
other**, and this follows the consistent answer — which is GNU's, and busybox
`head`'s — in both:

| | busybox `head` | busybox `tail` | GNU, and here |
| --- | --- | --- | --- |
| header when one of two operands is unreadable | prints it | **prints none** | prints it |
| a `-` operand in a header | `standard input` | **`-`** | `standard input` |

`head` and `tail` disagreeing with each other is worse than one of them
disagreeing with a reference, and a bare `-` in a header would read as a file of
that name.

### Who owns the terminal, and for how long

The line editor needs raw mode to see arrows and Ctrl-R. A command needs the opposite: echo
on, lines assembled, and Ctrl-C turned into an interrupt. **The editor borrows the terminal
for one line read and gives it straight back**, so a command run between two prompts finds
the terminal it expects.

Held across a command -- which it was until this was fixed -- a terminal reader gets no echo,
never sees a line at all, because Enter arrives as a carriage return with no line discipline
to translate it, and cannot be interrupted, because `os.Interrupt` on Windows is delivered by
the console only while `ENABLE_PROCESSED_INPUT` is set. `bc` at the prompt looked frozen, and
so would `dc`, `ed`, a bare `cat`, and the shell's own `read` and `select`.

These change console state, and a test lists the files that may:

| where | for how long |
| --- | --- |
| the line editor | one line read |
| `--hold` | one key at exit, in the same function |
| virtual-terminal output mode | the whole session, deliberately: commands want colour too |
| `stty` | until told otherwise, because somebody asked |
| the prompt | before each line, putting back what a crashed program left changed |
| the Windows Terminal question | one line answered, in the same function |
| a full-screen applet's console | while its screen is up, not while a command runs under it |

Everything that reads keys -- `nano`, `micro`, `vi`, `top`, `less` -- goes through tcell, on a
console this tree opens for it (`console_tty.go`), which saves the mode it finds and restores it
on the way out. tcell's own took a key coming up for nothing, and Windows 10's console pastes a
character no key types in the release of Alt: every `“ ” — … → £` and emoji was lost from a paste
there and over ssh, though not in Windows Terminal, until 2026-12-29 (`console_keys.go`).

### Streaming, and what waits for the end of its input

An applet that reads a stream either answers as lines arrive or gathers everything first, and
which one it is decides whether `tail -f log | ...` shows anything before the log stops
growing. Measured against busybox-w32 by feeding one line down a pipe and holding it open.

**These answer as the line arrives**: `cat`, `grep`, `awk`, `tr`, `nl`, `cut`, `rev`, `tee`,
`fold`, `expand`, `unexpand`, `ts`, `head`, `sed`, `factor`, `iconv`, `less`, and the interactive `bc`,
`dc` and `ed`. `less` gathered the whole input before it drew, until 2026-11-16, and before it
wrote with no terminal.

**These gather the whole input first**, and so do busybox's: `uniq`, `sort`, `tac`,
`shuf`, `wc`, `tail`, `tsort`, `split`, `strings`, `base64`, `base32`, `od`, `hexdump`,
`xxd`, `uuencode` and the checksums. Some cannot do otherwise -- a digest has no partial
answer, and `tac` needs the end before it can start -- and the rest match the reference,
which block-buffers to a pipe the way C stdio does.

Two places this build differs from a reference, both deliberate:

- **`grep` streams where busybox's waits.** Better, and kept.
- **`awk` and `tr` stream where gawk buffers**, following busybox instead. awk flushes once
  per record to a terminal, and before it reads more to anything else, so a line that comes
  is handed on when it comes. tr flushes once per newline, *unless* the output is a regular
  file -- nobody is watching a file being written, and a write per line there would be paid
  for nothing.

**A byte-order mark is looked for only in what has already arrived.** Reading three bytes to
check for one would block a stream whose first write is shorter, which is what typing a
single character and pressing Enter is.

### `awk`

The POSIX language: patterns and actions, `BEGIN`/`END`, ranges, fields and the
built-in variables, arrays with `SUBSEP` and `delete`, every control statement,
user-defined functions, the string and numeric built-ins, `printf`/`sprintf`, all
six `getline` forms, output redirection, and `-F`/`-v`/`-f`/`--` with operands
that mix file names and `VAR=VALUE`.

Each rule below was measured against gawk 5.4.1 and busybox-w32 1.38.0 before it
was written. Where the two disagree, the one followed is named.

**Text is counted in runes, not bytes.** `length("héllo")` is 5 here, and
`index`, `substr`, `match`, `RSTART`, `RLENGTH` and `split(s, a, "")` all agree
with it. The references do not settle this: busybox always counts bytes, while
gawk counts bytes under `LC_ALL=C` and runes under a UTF-8 locale. Runes are what
`wc -m`, `rev`, `fold` and `sed`'s `y///` already count here, and byte offsets
would let `substr` cut a UTF-8 sequence in half and emit invalid output.
`toupper`/`tolower` and `printf "%c"` follow the same rule, so `printf "%c", 233`
writes `é` rather than the lone byte `0xE9`.

**A command is shell text, run by `sh -c`, as busybox's popen and system run it.**
`system()`, `print | cmd` and `cmd | getline` hand their command to sh, which is this
binary run as a process, as busybox-w32 runs itself, so it sees what the shell exported
and not its other variables, as both references' `sh -c` does: `system("echo a; echo
b")`, `"sort | head -2"`, `system("exit 3")` answering 3, and a command not found
answering 127. The launch is the shell's, since `internal/applets` never spawns an OS
process itself -- the boundary `docs/design/windows-execution-model.md` sets. A command
a shell would read as plain words, nothing in it that sh expands, and its first word an
applet or a program on PATH, runs as those words without sh, a process the fewer, as
sh would run them; so `"sort" | getline` runs the applet, and `system("git status")`
runs git, which was refused by name until 2026-10-08. Until 2026-12-27 shell syntax
was refused: an unquoted `;`, `|`, `&`, `<`, `>`, `$` or backtick was an error.

**A pipe collects and runs at close.** `print | "sort"` hands its applet
everything written to it when `close()` is called or the program ends, rather than
running concurrently. `print "x" | "sort"; print "direct"` therefore prints
`direct` first — busybox's order; gawk's is the other way round.

Where the references disagree and one was chosen:

| case | gawk | busybox | here |
| --- | --- | --- | --- |
| `gsub(/a*/, "-", "aaa")` | `1 -` | `2 --` | gawk — an empty match abutting the previous one is skipped |
| a replacement `\\` with no `&` after it | two backslashes | one | busybox, which is POSIX |
| `index(s, "")` | 1 | 0 | gawk, which is POSIX |
| `printf "%*d"` | supported | refused | gawk |
| `printf "%e"` exponent | `e+03` | `e+003` | gawk — busybox's is the MSVC runtime, not a rule |
| `printf "%d", 2147483648` | 64-bit | wraps to 32-bit | gawk |
| `printf "%.0f", 2.5` | `2` | `3` | gawk — half to even |
| a `printf` argument that is missing | fatal | empty/zero | busybox, which is POSIX |
| `"0x1A" + 0` | 0 | 26 | gawk — awk has no hex literal |
| `substr("hello", 2, 1e20)` | `ello` | empty | gawk |
| `print -2^2` | `-4` | `-4` (1.38.0) | `-4` — `^` binds tighter than unary minus |
| a missing input file | exit 2 | exit 1 | busybox: no program is broken, which this awk's other failures, gawk's 2, say |

`substr`'s out-of-range rule is the one worth stating outright, because it is not
what it looks like: **a start before the string moves to 1 and the length is
kept**, so `substr("hello", -2, 4)` is `hell` and not `h`. Arguments are truncated
toward zero rather than rounded.

**`for (k in a)` walks in insertion order.** POSIX leaves the order unspecified
and the two references answer differently; a stable order is chosen for the reason
`internal/shell/runtime/array_associative.go` gives for the shell's own arrays. A
program that depends on a *particular* order is depending on something POSIX does
not promise.

**`rand` is reproducible.** The sequence starts from seed 1 on every run, as both
references do, and `srand(x)` answers the previous seed. The numbers themselves
are this generator's and are not gawk's or busybox's — what is promised is the
range and that one seed gives one sequence.

**An `RS` of more than one character is a regular expression**, as busybox and gawk have
it, `RS="\r\n"` and `RS="\n\n+"`, where POSIX leaves it open; until 2026-12-27 the first
character of it was the separator, and nothing was said. What matches nothing separates
nothing, where busybox reads empty records for ever. gawk's `RT` is not set.

Refused by not being implemented: gawk's extensions — `asort`, `switch`,
`@include`, and true multidimensional arrays beyond `SUBSEP`. `gensub` is
busybox's as well, and is here as busybox's awk_sub has it: the third argument is
read as a number, so `"g"` and any other text are every match and N the Nth alone,
and `\0`-`\9` and `&` stand for the match and its groups. So are `systime`,
`strftime([FMT [, SECONDS [, UTC]]])` and `mktime("YYYY MM DD HH MM SS [DST]" [, UTC])`,
the UTC flags gawk's: strftime is the one `date` uses, so `%F`, `%T` and the rest work,
where busybox-w32's goes through MSVCRT and prints nothing for them, and an unknown
conversion is left as written. The default format is busybox's, `%a %b %d %H:%M:%S %Z %Y`.
mktime refuses fewer than six numbers, a month of 0 and a year from 0 to 1899 with -1,
as busybox's does, carries anything else out of range into the next field, and reads
DST as C's `tm_isdst`. `and`, `or`, `xor`, `compl`, `lshift` and `rshift` take their
operands as unsigned integers, a negative one in two's complement, at gawk's 53 bits:
busybox's C long is 32 bits on Windows, where `lshift(1, 40)` wraps to 256, and 64 on
Linux, which a double cannot hold, so `compl(5)` there has lost its low bits.
`compl(0)` is 9007199254740991, as gawk's is. A rule that begins with
gawk's `BEGINFILE` or `ENDFILE` is refused as the program is read, `BEGINFILE is
gawk's`, status 2; busybox reads one as a pattern on a variable nobody set, so the
rule never runs and nothing says so. Elsewhere either name is a variable, as in
busybox's. `PROCINFO` is an array like any other, so `PROCINFO["sorted_in"]`
orders nothing. A plain `getline` reads only the file the record loop is reading
and answers 0 at its end rather than advancing to the next operand; gawk advances.

### `sed`

**Addresses**, which is what turned `sed` from an `s///` filter into sed:

```console
$ sed -n '2,4p' s.txt      # a line range
$ sed '/x/d'               # delete every matching line
$ sed -n '$p'              # the last line
$ sed '2,$d'               # line two to the end
$ sed -n '/a/,/b/p'        # from a match on a to the next on b
$ sed -n '2!p'             # every line except two
```

Commands: `s///`, `p`, `d`, `q`, `y///`, `=`, `a`, `i`, `c`, the hold-space five
`h H g G x`, the multiline `n N P D`, the branches `b t T` with `:` labels, and
`{}` blocks, separated by `;` or a newline. Options: `-n`, `-e` (repeatable), `-E`/`-r`, `-f FILE` and
`-i[SUFFIX]`. `s///` takes `g`, a repeat count, and `i`/`I` for
case-insensitive matching. An **empty script is a valid no-op** rather than an
error, so `sed "$expr" file` still copies the file when the variable is empty. Before 2026-08-22 none of that existed — `sed -n`
was refused as an unsupported *script*, since the first argument was assumed to
be one.

Three things are worth knowing because they are not guessable:

- **Several file operands are ONE stream.** Line numbers run on across the
  boundary and `$` is the last line of the last file: `sed -n '3p' f1 f2` answers
  the third line overall. Measured. This is why the old per-file loop had to go —
  it did not matter while sed had no addresses and would have been silently wrong
  the moment it had.
- **`$` needs one line of lookahead**, not the whole input. sed is a filter, and
  reading a log into memory to find out where it ends is not what a filter does.
  Only a script that asks about `$` reads ahead: until 2026-12-27 every one did,
  and `tail -f log | sed s/a/b/` showed each line once the next had come. `-u`
  reads no more than it uses, so `(sed -u 1q; sort)` sorts under a heading.
- **Several `-e` and `-f` are one script**, each beginning a line, as POSIX has
  it: `-e '/x/{' -e p -e '}'`, and `-e 'a\' -e text`. A text goes on over lines that
  end in a backslash. `$a\` with no text ends a file's last line where it had no
  newline, GNU's; busybox writes a blank line for it.
- **`p` without `-n` prints twice**, because the pattern space is also written at
  the end of the script. That is the reference behaviour and the reason `-n`
  exists.
- **A range whose closing address never matches runs to the end**, and one whose
  numeric end has already passed is a single line: `sed -n '$,1p'` answers the
  last line.

Diagnostics match busybox to the character: `no address after comma`,
`unmatched '/'`, `unsupported command ,`. Two hundred scripts were run through
GNU sed 4.9 and busybox-w32 on 2026-12-27; where the two part, `px` for `p;x`
and a FILE that cannot be read being status 1, this one is busybox's, and an
unclosed `{` is refused as GNU's refuses it.

Address `0` is refused with `invalid usage of line address 0`, which is GNU's
answer: line numbering starts at 1. busybox instead lets `0` parse as *no*
address, so its `sed -n '0p'` prints every line — measured, and a quirk rather
than a rule worth copying.

**`{}` blocks** group commands under one address, which is what makes
`sed -n '/x/{p;q}'` apply both to the matching line and neither to any other. `d`
and `q` inside a block end the whole cycle rather than just the block.

**`y///`** transliterates, by rune rather than by byte — `y/áé/ae/` works, where
indexing bytes would replace half a character. Unequal lengths are **refused**:
busybox transliterates the pairs it has and silently ignores the rest, so its
`y/abc/xy/` leaves every `c` alone, which is a wrong answer with no diagnostic.
GNU refuses it and so does this.

**`-i`** edits in place, with `-i.bak` keeping the original. Each file is its own
stream: line numbers restart, `$` is that file's last line, and an address range
does not leak into the next file — GNU's behaviour, and the coherent reading of
what `-i` means. busybox restarts the numbering but leaves an open range running
across the boundary, so its `sed -i -n '2,3p' a b` keeps `b`'s first line because
`a`'s range never closed. The whole result is built before anything is written,
so a script that fails halfway leaves the file as it was.

The bytes written back are the bytes read, transformed; a file with UTF-16's mark is decoded,
and goes back in the encoding its mark names. See **Text Encodings**.

**`a`, `i` and `c`** append after the line, insert before it, and replace it.
Their argument is the one thing in sed that is not delimited, so it has its own
reader: the text runs to the end of the line or the end of the `-e` fragment, and
a `;` inside it is text — `sed '1a\x;p'` appends the literal `x;p`, where every
other command would have taken `p` as the next one. A leading backslash protects
the text's own leading whitespace; without one, blanks are separators. `\n` and
`\t` are interpreted, which is how a multi-line insert fits in one argument.

Three of their rules are not guessable, and each is pinned:

- **`-n` does not suppress them.** The text belongs to the script rather than to
  the line, so `sed -n '1a\text'` prints `text` and nothing else.
- **`a` survives a `d`.** The text belongs *after* the line whether or not the
  line is printed, so it is queued and flushed at the end of the cycle.
- **`c` on a range prints once**, as the range closes, not once per line:
  `sed '1,2c\once'` answers a single `once`.

**The hold space and branching** are what make sed more than a line filter, and
they are tested through the one-liners they exist for — each measured against
busybox:

```console
$ sed -n '1!G;h;$p' file          # reverse it, which is tac
$ sed ':a;N;$!ba;s/\n/ /g' file   # join every line
$ sed -n 'N;P;D' file             # a sliding two-line window
$ sed -n 'H;${x;s/\n/,/g;p}'      # collect into one comma-separated line
```

Branching forced a restructure worth naming: **the command tree is flattened into
one instruction list**, because a label can sit inside a block that a jump comes
from outside, and a recursive walk over a tree gives such a jump nowhere to land.
That is what sed itself does, and it is why `:a;N;$!ba` works. `D` uses the same
machinery — it restarts the script *without* reading a line, which is a jump to
instruction zero.

Two details that are easy to get wrong, both pinned:

- **`N` at end of input still prints the pattern space**, so
  `sed 'N;s/\n/ /'` over three lines answers `a b` and then a bare `c`. It is
  printed by `N` rather than left to the end-of-cycle print, because ending the
  run has to skip that print for `q`'s sake.
- **`N` advances the line counter**, so `$` still names the real last line. A
  consumed line that was not counted would make `$` name the wrong one.

**The file commands and `l`.** `r FILE` queues FILE's lines to be written at the end of the
cycle, as `a` queues its text, and a FILE that cannot be read queues nothing; with two
addresses it is refused, as busybox refuses it. `w FILE` and s///'s `w` flag write the pattern
space to FILE, which is made empty when the run starts whether or not a line reaches it, and is
one file for every command that names it. FILE runs to the end of the line, as busybox reads
it. `l` writes the pattern space unambiguously, POSIX's form: `\\`, `\a \b \f \n \r \t \v`,
octal for a byte that is no printable character, a split with a backslash past 69 characters,
and `$` at the end. busybox accepts `l` and prints nothing; this prints what POSIX asks.

`e COMMAND` writes a command's output before the line, and `e` alone and s///'s `e` run the pattern
space as one, GNU's; `--sandbox` refuses them with `r` and `w`.

### `grep`

**Context lines** — `-A N`, `-B N`, `-C N` — with `--` between groups that are
not contiguous. `-A` is straightforward; `-B` is the reason it needs state, since
whether a line is context is not known when it is read but only once a *later*
line matches. A line already printed as trailing context never enters the
holding ring, which is what stops an overlapping group printing anything twice.

A match and a context line are told apart by their separator, for both prefixes:
`g.txt:2:M1` against `g.txt-3-l3`.

Two rules were measured rather than chosen:

- **`-A0` prints no separator at all**, even between groups several lines apart.
  GNU does print one there; busybox does not, and busybox is the reference.
- **The separator spans files.** A `--` belongs between the last group of one
  file and the first of the next, so the printer's state has to outlive a single
  file.
- **`-c`, `-l`, `-L` and `-q` ignore context entirely** — `grep -c -A1` counts
  matches. But `-o` does *not*: it prints the matched part for a match and the
  whole line for context.
- **`-m` still owes the trailing context of its last match**, so
  `grep -A1 -m1 M` prints the match and the line after it.

**`-e` and `-f`** supply patterns, so several can be given and a pattern starting
with a dash stops looking like an option. With either present the first operand
is a file rather than the pattern. Each pattern is escaped and anchored
*separately* before being joined into an alternation, which is a correctness
matter and not a style one: `-F -e a.c` escaped as one string would escape the
`|` that joins them, and `-x -e a -e b` anchored as one alternation would give
`^a|b$`, matching any line containing `b`. An empty `-f` file means no pattern,
which matches nothing and exits 1 — the measured answer, and the opposite of
treating "no pattern" as "empty pattern".

**`-L`** is `-l` inverted, and it inverts the exit status with it: it exits 0 when
it listed something, which is when some file did *not* match.

30 of 30 measured forms agree with busybox-w32 byte for byte, exit statuses
included. Diagnostics match too: `grep -A x` answers `invalid number 'x'`.

### `head` and `tail`

**An attached value works now**: `head -n2`, `head -c2`, `tail -n+2`,
`tail -c+3`. Before 2026-08-22 `head -2` worked, `head -n 2` worked, and
`head -n2` was refused — the worst shape a gap can take, because a user cannot
predict which of three spellings the shell has.

The cause is worth recording, because it is a fork this package still has. There
are two option readers: `parseAppletOptions` is a real getopt and takes an
attached value like `chmod -m755`, while `streamOptionsAndOperands` matches whole
argument strings against a whitelist and therefore cannot express "this letter
carries a value". `head` and `tail` were built on the second. Only those two
were affected — `grep -m1` and `sort -k1` already worked, being on the first —
so the fix is `head` and `tail`'s own reader rather than a merge of the two:
neither the bare `-N` form nor the signed counts `+2` and `-2` is a getopt shape.

**More than one file operand now gets a header**, which is the other half of the
same commit:

```console
$ head -n1 a.txt b.txt
==> a.txt <==
1

==> b.txt <==
x
```

`-q` suppresses it and `-v` forces it for a single file. Before this there were
no headers at all, so `head *.log` produced lines with no way to tell which file
each came from. A single file and stdin still get none; stdin has no name to
print. The header names the operand **as spelled**, so `./a.txt` comes back as
`./a.txt`.

Diagnostics match the reference to the character, single quotes included:
`head -n2c` answers `head: invalid number '2c'` where this used to say
`invalid count: 2c`, and once a sign is taken off it is the digits that are
reported, so `head -n-x` answers `'x'` and not `'-x'`. 24 of 24 measured forms
now agree with busybox-w32 byte for byte.

`head -z` stays refused: `-z` is a GNU-only NUL-terminated-line mode that is a real
choice rather than an oversight. `tail -f` came on 2026-09-30 with busybox's answers
to what it waited for: a FILE that shrinks is read from its start again, and `-F`
reopens one that its name has come to mean, reading the old one to its end first. On
Windows the FILE is opened sharing delete, so the program writing a log can rotate it
while tail follows; busybox-w32's open does not share delete, and `mv log log.1` under
its `tail -F` is `Device or resource busy`.

Both take GNU's long options, which busybox's have not: `--lines`, `--bytes`, `--quiet`,
`--silent` and `--verbose`, and tail's `--follow`, `--retry`, `--sleep-interval` and
`--pid`. `--follow` is `-f` and `--follow=name` is `-F`, which waits for a FILE that has gone
as busybox's does, where GNU's `--follow=name` alone gives it up; `--retry` with `-f` is `-F`.
**`tail -f --pid=PID`** follows until that process has ended, then reads what it wrote and
stops with status 0, as GNU's does. The process is held open rather than its pid asked after
each time, so a pid a new process takes is not mistaken for it, and the pid is checked
against the process opened, for Windows ignores a pid's low two bits and `OpenProcess` of 13
opens 12. One this session may not open is refused, where GNU's takes `EPERM` as alive.
Without `-f`, `--pid` is said to be ignored, in GNU's words.

### `ls`

Beyond the long form and the layout options, `ls` sorts and descends: `-t` by
time, `-S` by size, `-r` reversing whichever key is in force, `-R` descending,
`-d` naming a directory instead of listing it, `-F` marking what each entry is,
and `-A` for the hidden entries without `.` and `..`. All seven were refused by
name until 2026-08-22, which meant `ls -ltr` — about as well-worn a command as
there is — failed on its options.

Three rules are worth stating because they are not guessable, and all three were
measured against busybox-w32 rather than chosen:

- **The last sort option wins.** `ls -S -t` orders by time and `ls -t -S` by
  size. GNU documents this; busybox does it.
- **`-a` beats `-A` in either order.** `ls -A -a` and `ls -a -A` both list `.`
  and `..`. GNU instead lets whichever came last win, so this follows busybox.
- **The name is the tie-break for every key**, and `-r` reverses the tie-break
  along with the key. Without that, two files of the same size in the same second
  could come out in either order and a diff between two listings of an unchanged
  directory would mean nothing.

`-R` heads each directory with its path and a colon, separates blocks with one
blank line, writes no blank line after the last block, and gives an empty
directory a header and nothing else. The header path is built from the operand
**as spelled**, so `ls -R .` says `./sub`, matching `find .` writing `./a.txt`;
`.` and `..` are listed under `-a` but never descended into. The separator is a
forward slash even on Windows, which is busybox's answer and also nemosh's
canonical path form — uutils' Windows tests assert a backslash there, and that
divergence is deliberate.

`-F` marks a directory `/`, a symlink `@`, and an executable `*`. Windows has no
execute bit, so the executable test is the same suffix list the shell uses for
command lookup. The indicator sits outside the colour escapes, where busybox puts
it, so a filter stripping the colour does not keep a stray marker.

`ls -d -l` on a directory prints the line busybox-w32 prints for it, mode, link
count and size: `drwxrwxr-x    6 nemo nemo 4096 ... docs`. This paragraph named two
differences, a mode of `drwxrwxrwx` and a link count of 1, and both went with the umask
and with ls taking busybox's links; measured again on 2026-11-16.

So does a directory's listing, line for line, measured over `C:/Windows/System32` and a home
directory on 2026-11-16. A subdirectory's size is what GetFileAttributesEx says, as
busybox's lstat asks it, where the listing's own 0 was printed; one this account cannot
open has no permissions for others, `drwxrwx---`; and a junction's links, as `stat`'s, are
its target's subdirectories and two, as count_subdirs counts what carries the directory
attribute -- scoop's `current` is 10. NTFS keeps a directory's size loosely, and two asks a
moment apart can disagree; busybox's do too.

### `lsattr` and `chattr`

The pair busybox-w32 has for Windows' file attributes rather than ext2's flags,
which busybox registers on Windows alone, as it does `su`. `lsattr` prints the same
eleven columns, `R o e c S r h s a t n` -- a reparse point, offline, encrypted,
compressed, sparse, read only, hidden, system, archive, temporary and not indexed --
and the first is `l` for a symbolic link, `j` for a junction, `m` for a volume mounted
on a folder and `A` for an app execution alias. `-l` spells them out, `Hidden,
Archive`, or `---`. A directory's entries come in the order Windows gives them, `.`
and `..` first under `-a`, as busybox's readdir gives them; at the root of a volume,
which has neither, they come last, as busybox-w32 makes them up.

`chattr` changes the six that Windows lets a program change, `-` clearing and `+`
setting: `chattr +h -a f`. An `R` among the letters after a dash is `-R`, which goes
down through directories but past no link. What it cannot change is named with
strerror's reason, `chattr: cannot set the attributes of sub: Invalid argument` for a
temporary directory, and the rest are changed. The refusals are busybox's, in this
shell's words: no letter to change, one both set and cleared, a letter it has not
got.

A junction is a link to both, so neither goes down through one, though Go calls a
junction a directory. Both answer 0 when a FILE failed, as busybox-w32 answers whatever
happened; e2fsprogs, whose options these are, says 1, and so did these. A path under
a FILE is joined with one slash, as `cp` and `rm` join them, so `lsattr 'C:\'` lists
`C:/Windows` where busybox lists `C:\/Windows`.
