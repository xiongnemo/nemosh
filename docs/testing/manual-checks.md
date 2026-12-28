# Manual Checks

What a person at a real Windows Terminal has to verify, because the suite
structurally cannot.

Nemosh has around 3,000 tests and they said nothing at all about the shell being
unusable by hand: every one of them fed input through a `strings.Reader`, which is
indistinguishable from a session that has already ended, so a prompt that held the
terminal in raw mode across every command it ran was invisible to all of them. That
bug is fixed. This list exists so the *class* is checked on purpose rather than
discovered by typing `bc` one evening.

Work down it after any change to `cmd/nemosh`'s session, the line editor, or an
applet that reads keys or lines.

## What is already covered -- do not spend time here

Measured, not assumed:

- **Raw mode entering and leaving correctly.** `raw_mode_console_windows_test.go`
  opens the real `CONIN$`, checks raw mode clears the three bits a command needs and
  that restore puts the mode back bit for bit. It skips where there is no console,
  which is every CI runner, but it **runs on the development machine** -- so
  `go test ./cmd/nemosh/` already covers it here.
- **Who is allowed to touch terminal state**, by `terminal_ownership_test.go`, and
  **for how long**, by `raw_mode_scope_test.go`.
- **A program that leaves the console's modes changed**, as btop4win does when it crashes
  over ssh. `console_modes_windows_test.go` runs the shell in a hidden console of its own,
  runs a program there that leaves the input raw, a line feed without its return and the
  cursor hidden, and checks the next prompt has the input the session had, lines at the left
  edge and the cursor shown, and that `stty -echo` on a line of its own is kept;
  `stty_sane_console_windows_test.go` checks `reset` mends the line feed. Checked against a
  built binary over ssh too, 2026-11-27, and the cursor on 2026-11-29 -- btop hides it on the
  alternate screen it never leaves, which only ConPTY shows wrong: the cursor drawn at the
  end of the prompt's first line, and after a key in the bottom right corner.
- **A prompt after a line left unfinished.** `prompt_partial_line_windows_test.go` runs the
  shell in a hidden console, ends `printf abc` with the mark, `printf def` with none under an
  empty `PROMPT_EOL_MARK`, and checks `NEMOSH_PROMPT_SP=off` leaves the prompt on the row.
  Checked over ssh too, 2026-11-29, after python killed at its `>>> `.
- **Streaming through a pipe.** Verified by timestamping arrivals: `awk`, `tr`,
  `grep` and `cat` each emit a line per second from a one-line-per-second source
  rather than holding it all to the end. A console and a pipe take the same branch
  in `writerIsRegularFile`, so the terminal half needs no separate check.
- **Full-screen applet logic** -- `nano`, `micro`, `less`, `top` -- against tcell's
  simulation screen. What that cannot see is the real terminal: colour, width,
  resize, and whether Windows Terminal delivers the keys at all.

## A. Applets that read from the terminal

The class that broke. `bc` is confirmed working as of 2026-09-13 and `bc -l` as of
2026-10-06; the rest share the shape and each has its own input loop. The four
filters and `find -ok` are v1.4's -- a filter now flushes when its input runs dry
rather than at every line -- and have not been checked by hand yet.

For each: start it at the prompt, type the input, confirm the answer comes back
**before** you send end-of-input.

| Type | Then | Expect |
| --- | --- | --- |
| `dc` | `5 3 + p` and Enter | `8` |
| `ed` | `a`, a line, `.`, `1p` | the line back |
| `cat` (no operands) | `hello` and Enter | `hello` echoed back at once |
| `grep hello` (no file) | `hello there` and Enter | the line back at once |
| `sort` (no file) | two lines, then Ctrl-Z Enter | both lines, sorted |
| `wc` (no file) | a line, then Ctrl-Z Enter | the counts |
| `bc -l` | `s(1)` and Enter, then `scale` | `.84147098480789650665` at once, then `20` |
| `tr a-z A-Z` (no file) | `hello` and Enter | `HELLO` at once |
| `cut -c1-3` (no file) | `hello` and Enter | `hel` at once |
| `head -n 2` (no file) | two lines | each back at once, and the prompt after the second |
| `sed s/o/0/` (no file) | two lines, then Ctrl-Z Enter | the first answer as the second line goes in: sed reads a line ahead to know the last, as busybox's does |
| `find . -name '*.txt' -ok echo {} \;` among a few `.txt` files | `y` or `n` and Enter at each `echo ./a.txt ?` | `y` runs it, `n` skips it |

**Broken looks like:** nothing echoes as you type; Enter does nothing; the answer
only appears after Ctrl-Z; or the applet ignores Ctrl-C.

Two answers that look wrong and are not, both checked on 2026-09-13: in `ed`, `q` on
a modified buffer answers `?` and wants a second `q` -- that is ed, and `Q` quits
outright. And the expected outputs above are what the applets really give when fed
the same input down a pipe, so a difference at the terminal is about the terminal.

`stty` is its own case -- it is *supposed* to change the terminal. Run `stty` alone
for a report, then confirm the prompt still echoes normally afterwards.

## B. The line editor, in Windows Terminal specifically

The editor decodes ANSI escape sequences (`lineedit_key.go`). Whether Windows
Terminal delivers them as expected is exactly what cannot be tested from here.

- **Arrows** left/right to move, up/down through history.
- **Home/End**, and **Ctrl-Left/Ctrl-Right** for word movement.
- **Delete** and **Backspace**.
- **Tab** completion: a command name, a path, a path containing a space, and a path
  with CJK characters in it. Twice in a row should list rather than beep forever.
- **Tab in the spellings added on 2026-11-15**, not yet checked by hand: `cd /c/Users/`
  and `ls /mnt/c/` list; `./` and Tab offers the scripts and programs beside you and not
  the text files; `ls "My Do` and Tab completes inside the quote and closes it after a
  file; `echo $HO` and Tab gives `$HOME/`; `sudo gi` and Tab gives `sudo git`.
- **A name not found**, not yet checked by hand: `gti status` at the prompt answers
  "did you mean `git`?"; with a `deploy.ps1` on PATH, `deploy` says how to run it.
- **Programmable completion**, confirmed 2026-10-06. After `source <(gh completion -s
  bash)`, `gh pr ` and Tab twice lists checkout, checks, close and the rest, and
  `gh pr ch` and Tab completes `check`, a second Tab listing checkout and checks. With
  git's `git-completion.bash` sourced, `git che` and Tab lists cherry, cherry-pick and
  checkout, and `git checkout ma` completes `master`.
- **Ctrl-R** reverse search, then Enter to accept and Ctrl-G to abort.
- **The kill ring**: Ctrl-W (word), Ctrl-U (line), Ctrl-K (to end), then **Ctrl-Y**
  to yank it back.
- **Ctrl-L** clears and redraws with the line intact, and `clear` clears. Both write
  `ESC[H ESC[J` since v1.4, so look at each in Windows Terminal and in a conhost
  window; confirmed 2026-10-06.
- **Ctrl-A / Ctrl-E** to line start and end.
- **Ctrl+Backspace and Ctrl+Delete**, not yet checked by hand: in `echo hello world`,
  Ctrl+Backspace takes `world`, and Ctrl-Y puts it back; Ctrl-A and Ctrl+Delete takes
  `echo`; Shift+Left moves one character and Ctrl+Left a word. `NEMOSH_CTRL_H=backspace`
  makes Ctrl+Backspace one character again. A conhost window measured the same bytes as the
  test's console; Windows Terminal is the one to look at.

**Worth watching for specifically, because the fix changed it:** raw mode is now
entered and left around *every single line read* rather than once per session. Type
fast, and type *while a command is still running* (start `sleep 5`, keep typing).
Keystrokes should not be lost, duplicated, or echoed strangely at the mode switch.

**Shell integration marks**, not yet checked by hand. In Windows Terminal's settings turn
`autoMarkPrompts` off, so a missing mark is not filled in by the terminal, and turn on
`showMarksOnScrollbar`. Then: `true`, `false`, an empty line, and Ctrl-C at a half-typed
line each leave a mark on the scrollbar, green after `true`, red after `false`, plain after
the other two; Ctrl-Up and Ctrl-Down (scrollToMark) jump between prompts; and
selectCommand and selectOutput take a command and its output. After `cd C:/Windows`, and
after `cd` to a directory with a space in its name, Duplicate Tab opens there. Ctrl-L, a Tab
listing and Ctrl-R leave the prompt where it was. `NEMOSH_SHELL_INTEGRATION=never` leaves
no mark, and in a conhost window, with `=always`, nothing is drawn of them.

**`title`**, not yet checked by hand. `title 构建中` names the tab in Windows Terminal, unless
the profile sets `suppressApplicationTitle`, and the window in a conhost one; `title` prints
it back. Beside busybox's `title`, `title a b` takes only `a` in both.

**`time {` over lines**, not yet checked by hand: type `time {` and Enter, and the
prompt is a continuation one; `sleep 1`, Enter, `}`, Enter, and the report comes,
`real 0m 1.0...`. The keyword over a compound is new since v1.4.0, and the prompt's
reading of where a group ends is a layer of its own.

## C. Interrupts and end of input

`os.Interrupt` on Windows is only delivered while `ENABLE_PROCESSED_INPUT` is set,
which raw mode clears -- this is half of what made `bc` look frozen.

- **Ctrl-C on an empty prompt**: new prompt, shell survives.
- **Ctrl-C part-way through a typed line**: line abandoned, shell survives.
- **Ctrl-C during `sleep 30`**: returns to the prompt promptly.
- **Ctrl-C inside `bc`**: behaves, and does not kill the shell with it.
- **Ctrl-D on an empty prompt**: the shell exits.
- **Pasting two lines at the prompt**, not yet checked by hand: say `echo one` and `echo two`,
  and both appear on the line, the second on a row of its own, with nothing run until Enter.
  A classic conhost window has no bracketed paste, and runs them line by line. That one line
  comes whole, at the prompt and in `nano`, needs no hand: `paste_console_windows_test.go`
  sends it through a console, and CI's terminal job copies and pastes it in a Windows Terminal
  (`paste_terminal_live_windows_test.go`).
- **Ctrl-Z at the prompt**, not yet checked by hand: paste `cd C:\Users\nemo`, press
  Ctrl-Z, and the line reads `cd C:/Users/nemo` with the cursor where it was; on an empty
  line nothing happens. With `NEMOSH_CTRL_Z=eof` set in `~/.nemoshrc`, Ctrl-Z on an empty
  line exits, as it did until 2026-11-15. Check the key arrives at all in a classic conhost
  window as well as in Windows Terminal.
- **Ctrl-Z then Enter** as end-of-input to an applet reading stdin (the Windows
  spelling of Ctrl-D).
- **Ctrl-C and the mouse after a program left its reports on**, not yet checked by hand in
  Windows Terminal: `printf '\e[>1u\e[?1003h\e[?1006h'` at the prompt stands in for an ssh
  session cut off with the machine asleep. At the next prompt Ctrl-C abandons the line, Ctrl-D
  exits, `sleep 30` stops at Ctrl-C, and moving the mouse types nothing. Before 2026-12-01 Ctrl-C
  and Ctrl-D did nothing there, as Terminal 1.25 sent them in the kitty protocol, and the mouse
  typed `35;10;5M`. Measured instead with Terminal's OpenConsole run headless on pipes: it passes
  the keys and reports to the session as they came, and passes on to Terminal the escapes that
  turn them off, which the prompt now writes (`terminalReportsOff`). Likewise
  `printf '\e[?9001h'`, which Codex writes on leaving: before 2026-12-18 nothing could be typed
  at the next prompt, every key reaching it in win32-input-mode; now it types, and Ctrl-C
  abandons the line. Measured on OpenConsole headless, with Codex and with the printf alone.
- **Closing the console window under a script**: run a script with
  `trap 'echo term >> log' TERM`, `trap 'echo exit >> log' EXIT` and a `sleep 20`, in a
  window of its own, and close the window. The log should say term, then exit. No test
  can close a console, so this is the only check that the trap survives Windows ending
  the process a few seconds later.

## D. Job control

- `sleep 20 &` then `jobs` -- `[1]+  Running`. A second `sleep 20 &` lists as `[2]+`
  first and `[1]-` after it; `kill %-` ends the first.
- **`$!` is a process**: `sleep 30 &`, then `tasklist /FI "PID eq $!"` names it, and
  `taskkill /PID $! /F` ends it, after which `wait $!` answers.
- **`kill -0` in a loop**: `sleep 3 & p=$!; while kill -0 $p 2>/dev/null; do echo alive;
  sleep 1; done` prints alive about three times and stops.
- **`trap TERM` inside a job**: `( trap 'echo got-term' TERM; sleep 2; echo after ) &
  sleep 1; kill $!` -- got-term, then after, and `wait $!` answers 0. The `sleep 1` is
  what gives the job time to set its trap: a `kill` straight after the `&` reaches it
  first, and it ends by the signal, as it does in bash.
- **The way back**: `NEMOSH_JOBS=goroutine nemosh -c 'sleep 1 & echo $!'` prints `%1`.
- `wait` -- returns when it finishes.
- `kill %1` on a running background job.
- `fg` and `bg` **should refuse loudly**, with a reason and a pointer to the support
  matrix. Nothing here can suspend a job, so that refusal is correct, not a bug.

## E. Full-screen applets on a real terminal

`less` on a long file, `top`, `nano` and `micro` on a file. For each:

- keys arrive (arrows, Page Up/Down, `q` or the editor's quit key),
- colour renders rather than printing escape sequences literally,
- **resizing the window** redraws instead of corrupting,
- and on exit **the terminal is given back**: the prompt echoes normally and Ctrl-C
  still works. That last one is the same bug class as A.

Since 2026-11-16 tcell links `third_party/gdamore-encoding`, whose character sets are
generated tables rather than built at start; its tests hold every byte and rune to
upstream's, but only a terminal shows the result. `top` and `less` should draw as before,
box lines and all.

An applet is handed a frame since then (`applet_frame.go`), which is its context and its
streams. Ctrl-C during `seq 1 100000000 > /dev/null` still has to stop it at once with
130, and `xargs -n1 echo < file` and `find . -exec echo {} \;` still run, since those reach
the shell through the frame.

`less` draws as its input arrives since 2026-11-16: `ping -t localhost | less` shows the
first replies at once and the bottom line says it is waiting rather than (END); `q` leaves
and the prompt comes back with ping gone. `ls --color=always | less` shows a reversed `[`
where each colour starts, and since 2026-11-20 `ls --color=always | less -R` the names in
their colours, as GNU's less draws them, as does `diff --color=always a b | less -R`; a search
for a coloured word finds it and reverses it in its colours. A file with Chinese in it lines
up, the character after a wide one in its own column. `less +F log` while something appends
to `log` shows each line as it comes under `Waiting for data... (interrupt to abort)`; ^C stops
the following and leaves less on the screen, and `q` then leaves. `less a b` shows a alone with
`(file 1 of 2)`, `:n` b, `:p` a again where it was left.

`cd D:` changes drive since 2026-11-16, on a machine with a second drive: `cd D:/somewhere`,
`cd C:/Windows`, then `cd D:` is back at D:/somewhere, `cd C:` stays, and `cmd /c "cd D:"`
prints `D:\somewhere`. `cd C:\Users` unquoted is said, before cd runs, to be `C:Users`, the
backslash an escape, and cd says nothing more of it; `cd 'C:\Users'` works.

`nano +5 file` opens with the cursor on line 5, and `^K` there cuts line 5. With
`docs/examples/nemoshrc` as `~/.nemoshrc`, a new window opens without the pause gh's and git's
completion cost, and the first `git che` and Tab offers checkout and cherry-pick.

`nano` leaves as nano does since 2026-11-16. Next to the nano Scoop installs, press the
same keys in both on a file with a change: `^X` asks "Save modified buffer?", `Y` offers
the file's name, Enter writes it and leaves; `N` leaves without writing; `^C` at the
question goes back to the buffer. `^O` then Enter writes and adds no blank line. `^C` at
the buffer must **not** leave -- it shows the cursor's line and column. The tests drive
both spellings of Ctrl-C tcell can deliver; only a real console says which one it sends.

`vi` since 2026-11-21, in Windows Terminal as well as a plain console. What a robot drove
there is covered -- moving, editing, undo, searching, `:s`, files, `:!`, visual mode, each case
against busybox-w32's vi and vim -- so look only at what a robot reads as characters: a `v`
or `V` selection shows in reverse, and a `:s/x/y/gc` question too on the bottom line; `:set nu`
puts the numbers in a column of their own; a file with Chinese in it keeps its columns, the
cursor on a wide character's first cell; after `:!dir` the console shows dir's output and
`[Hit return to continue]`, and Enter brings the buffer back as it was. Resize the window
in the middle of a long file: the screen redraws and the status line is still at the bottom.
On leaving with `:q`, the prompt echoes and Ctrl-C still works.

`watch -n 1 date`, confirmed 2026-10-06: the screen clears every second under
`Every 1.0s: date`, the date at its right edge. Widen or narrow the window and the
date moves to the new edge at the next run; one that stays near column 60 means the
width was not read. Ctrl-C gives the prompt back at once, and `$?` is 130.

## F. Windows entry points

These only exist off a GUI launch or a real clipboard, so no test reaches them.

- **`su`**, which is the only thing that exercises the other two. An elevated shell
  gets a console of its own that dies with the process, so `su` launches the child
  with `--attach-console PID` to join this one and `-N` to hold it open at exit.
  Neither is a thing to type: `--attach-console` names a console a hand-typed PID
  has no business joining, and it is deliberately absent from `--help`. Run
  `su -c 'ls'` and check the output is still readable rather than gone with the
  window.
- **`/dev/clipboard`**: `echo hi > /dev/clipboard`, then paste somewhere; and
  `cat /dev/clipboard` after copying text elsewhere. Note this overwrites whatever
  you had on the clipboard. It is also known to fail at random when a clipboard
  manager or Windows clipboard history is holding the clipboard -- see AGENTS.md.
- **The Windows Terminal profile**, in the Store's or Windows 11's own Terminal and the
  unpackaged one, not yet checked by hand. After `nemosh --terminal-profile`, or a Scoop
  install that runs it, with the Terminal open, its new-tab menu lists `nemosh` (`nemosh
  nightly` for the nightly) without starting again, and it opens a login shell in the home
  directory; `nemosh --terminal-profile --remove` takes it away again. For these two, check
  that nemosh says `Windows Terminal reads its settings again`: their settings.json is found
  by the package's folder in WindowsApps, which CI has none of. CI's terminal job starts a
  portable 1.25 and holds the rest; `terminal_profile_windows_test.go` and
  `terminal_reload_windows_test.go` hold what is written and where. Until 2026-12-01 a
  Terminal running listed it only once every window was closed. The portable 1.25,
  which Scoop installs, was checked on 2026-12-01: a copy of it in a folder of its own, which
  an unpackaged Terminal runs as an instance of its own, wrote `nemosh nightly`, source
  `nemosh-nightly` and GUID `{1d1ab3a3-ed0f-50f6-b4c3-4ad1f2ea17a9}` into the settings.json it
  made.
- **The question a session asks once in Windows Terminal**, in a Terminal window, not yet
  checked by hand: with no profile and no `~/.local/state/nemosh/terminal-profile-asked`,
  open a tab running nemosh from another profile; the question comes before the first prompt,
  `y` adds the profile, and the next tab asks nothing. `terminal_profile_offer_windows_test.go`
  holds n, a command typed straight after it, and the second session, in a hidden console.
  Ctrl+C typed there cannot be made by a test -- an injected key record is a 0x03 in the line,
  and GenerateConsoleCtrlEvent does not end the console's read -- so it was measured on
  2026-12-01 over ssh, whose ConPTY takes a 0x03 as Terminal's does: the read ended at once,
  `not added` was said on a line of its own, and `echo` typed next ran. A profile written by
  hand was measured the same day in a copy of the portable 1.25: its commandline a copy of
  Scoop's shim for nemosh, its `environment` a home of the test's own; the session asked
  nothing and remembered `present`. The first build asked: proc.List leaves out its caller, and
  it had looked itself up there.
- **Launching real programs**: an `.exe` that wants the console, since that is the half
  a pipe cannot stand in for. The rest of this was measured on 2026-09-15 and needs no
  hand: a `.bat` through ComSpec, a path with spaces in it, and a 522-character path
  all worked through `-c`, which uses the same launching and the same path handling.
- **A program an applet runs**, not yet checked by hand. `git ls-files | head -3 |
  xargs git log -1 --oneline --` and `find . -maxdepth 1 -name '*.md' -exec git log -1
  --oneline -- {} \;` print in git's colours, as git run at the prompt does, since the
  program is handed the console; and Ctrl-C during `echo 127.0.0.1 | xargs ping -n 30`
  gives the prompt back as soon as ping has printed its statistics. Until 2026-10-08
  each of these was `not found`.
- **Ctrl-C reaches the program at the prompt**, not yet checked by hand. `ping -t
  localhost` and Ctrl-C prints ping's statistics, then the prompt. In a nested `cmd`,
  `pwsh` and `python`, Ctrl-C during something long (`ping -t localhost`,
  `Start-Sleep 30`, `import time; time.sleep(30)`) stops that and leaves you in cmd,
  pwsh or python, where it closed them before. `notepad` is still ended by Ctrl-C,
  which notepad never sees. `NEMOSH_CTRL_C=kill` puts back busybox's way, so the
  nested cmd closes again; in `nemosh -c 'ping -n 30 localhost; echo after'` Ctrl-C
  ends ping without its statistics and `after` is not printed, unless
  `NEMOSH_CTRL_C=program`.
- **A `#!/usr/bin/env` script**, not yet checked by hand. A file `t.py` holding
  `#!/usr/bin/env python` and `print("hi")`, run as `./t.py`, runs the Python PATH
  finds -- and a Python that is only Windows' Store alias may open the Store instead,
  which is the thing to look for. Until 2026-10-07 it was `env: NAME: not found`. A
  `#!/usr/bin/env bash` script is this shell run as bash, Git or WSL installed or not,
  and `echo $BASH_VERSION` in it says `5.2.37(1)-release`; under
  `NEMOSH_OVERRIDE_APPLETS=bash` it runs PATH's bash again, and says that one's.
- **A path handed to a native editor**, not yet checked by hand at a prompt.
  `nvim ~/.ssh/config`, `code ~/.gitconfig` and `notepad "$(realpath README.md)"` open
  the file, and the prompt's `\w` still shortens home to `~`. Until 2026-10-19 the
  shell reported `/c/Users/...`, and nvim opened an empty `\c\Users\...` on the
  current drive; `NEMOSH_PATHS=msys` still does that, which is the thing to compare.
  Measured through a script with the built binary on 2026-10-19: `readable=1` for
  `~/.ssh/config` and for `$(realpath ...)`, `readable=0` under `NEMOSH_PATHS=msys`.
- **CJK input** typed at the prompt, and a CJK filename completed with Tab. The
  editor decodes multi-byte runes incrementally, so a character split across two
  reads is the interesting case.

## G. Two windows at once

- **`flock`**, confirmed 2026-10-06. In one window `flock "$TEMP/demo.lock" sleep 20`;
  in another, `flock -n "$TEMP/demo.lock" echo got; echo $?` prints `1` alone, and
  `flock "$TEMP/demo.lock" echo got` waits until the first is done, Ctrl-C ending the
  wait at once with 130. A busybox-w32 flock is no test of it: the two lock different
  bytes of the file, and do not keep each other out.

## H. The network, against the real one

Every network test runs against a server the test starts on loopback, so three things
no test can reach are left: a certificate a public CA signed, a real proxy, and a browser.

All of this section and the next was checked on 2026-11-18 and 2026-11-19, against v1.5.0
and v1.5.5-master-a7928c692987, by a program driving an interactive nemosh in a console of
its own: it types each line with WriteConsoleInputW, sends Ctrl-C with
GenerateConsoleCtrlEvent -- the event the console sends for the key -- and reads the screen
back, so the times below are from the Ctrl-C to the next prompt. HOME and APPDATA pointed
at a scratch directory. What is left for a person is marked.

- **`wget` over https**: `wget -O - https://example.com/ | head -3` prints the page, and a
  name the certificate does not cover (`https://wrong.host.badssl.com/`), a self-signed, an
  expired and an untrusted root each fail with the certificate's reason. Found, and fixed
  since: `-S` printed only the last response, not the redirects before it; `-O /dev/null` was
  refused as an archive entry's name would be; and a redirected download was named by where it
  ended rather than by the URL asked for.
- **Through a proxy**: against xray on 127.0.0.1, https goes through a CONNECT and http as an
  absolute-form request. Cloudflare's `/cdn-cgi/trace` reported the proxy's country through
  it, and this machine's under `-Y off` and with `no_proxy` naming the host. A `socks5://`
  proxy is refused by name, a closed port fails at once, and Ctrl-C during a download
  through the tunnel gave the prompt back in 5 ms with 130.
- **Ctrl-C during a download**, of 1 GiB from a local httpd and of a 4 GB ISO from a mirror:
  the prompt is back within 50 ms, `$?` is 130, and no partial file is left. Found, and fixed
  since: it said `wget: use of closed network connection`, where busybox says nothing.
- **`httpd` in a browser**: the listing, Chinese names, `video/mp4`, 206 for an open-ended
  range, 304, and 200 once the file changed, all checked with curl. Headless Edge played a
  100 MB video whose index is at its end, seeking to 15 s, in five requests. Left for a
  person: a video seeking in a real browser window, and the 304 in its network panel.
  Found, and fixed since: a name with `#` or `%` in it was not escaped in the listing's link.

## I. Files, against real disks and code pages

The tests make their files in the temporary directory, on one volume, in sizes a test can
afford. What needs a second drive, a share or a large file is here, checked as section H
says.

- **A large copy and Ctrl-C**: 1 GiB took 0.75 s, and Ctrl-C at 100, 200 or 300 ms gave the
  prompt back within 80 ms, with 130 and no partial copy. busybox's cp, interrupted the same
  way, leaves its partial file. Found, and fixed since: it said `cp: context canceled`.
- **mv to another drive**: D: to C: interrupted at 60 or 150 ms leaves the source as it was
  (its SHA-256 checked) and nothing at the destination; a hidden file with an alternate data
  stream keeps both there and back, which `attrib` and `dir /r /a` show.
- **A network share**: a Synology share over Tailscale, as `//host/share/...` and as a
  mapped `Z:`. cp of 1 MiB and 8 MiB, mv each way and a rename, `tail`, `chmod 444` (an append
  is then refused), `ls`, `du`, `find` and `cd` all behave as on a local disk. When the link
  goes away, every operation on the share fails together about 63 s later -- Windows' SMB
  timeout, the same for busybox -- with `No such file or directory`, busybox's word for it.
  Found, and fixed since: Ctrl-C did nothing until then. It ends the waiting call now: the
  prompt is back 21 ms after it for `ls` and 5 ms for `cat`, measured on a share that never
  answers, `//192.0.2.40/share`, where it took 102 s and busybox's took 17 ms. An outage of a
  share that had answered is not checked again yet, and is the case to try. Found, and fixed since: a cp onto the share that the
  outage ended left a file of the full size whose last 5.5 MiB were zeros, because CopyFile2
  sizes the file first and Windows closed it once the link came back; on a slow link Ctrl-C
  during a copy from the share took 24 s, for the same reason. cp copies to and from a share
  itself now; a second outage under a copy is the check that its partial file is short. Found,
  and fixed since: `ls -l` named an owner this machine cannot look up `root`, where busybox
  prints its number, `1000` on that NAS. Not the shell's: a file
  that was open for reading when the link died could not be opened for its data by anything
  for 18 minutes and more, so `ls -l` of its folder hangs in nemosh and busybox alike.
- **iconv with real text**: GBK, SHIFT_JIS, EUC-KR, BIG5, EUC-JP and GB18030 read exactly,
  and the conversion errors, `-c` and an unknown name come out byte for byte as busybox's.

## If something fails

Capture, in this order: what you typed, what appeared, and `nemosh --version`. For
anything terminal-shaped, `stty` before and after is usually the whole story --
a mode that came back different is the signature of the bug this file exists for.
