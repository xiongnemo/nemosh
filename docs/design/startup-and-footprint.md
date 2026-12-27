# Startup cost and memory footprint

Every number here was measured on the machine this was written on (Windows 10
19045, windows/amd64), with the release flags CI uses:
`CGO_ENABLED=0 go build -trimpath -ldflags "-s -w …"`. Where a figure is a
median it says so. This is a record of what was measured, what was changed, and
what was deliberately left alone with the price written next to it.

## The floor

A shell is a program you start constantly, so the question is not "is it fast"
but "how much of it is ours". Two reference points:

| binary | median startup |
| --- | --- |
| Go program whose `main` is `fmt.Println("hi")` | 4.4 ms |
| `busybox true` (scoop, 7.2 MB) | 7.8 ms |

4.4 ms is process creation plus Go runtime start. Nothing in this repository can
move it, so it is the number to measure against rather than zero.

## What was found and fixed

`nemosh --version` measured **29.2 ms** — six times the floor, and identical to
`nemosh -c 'echo hi'`, which is the tell: the cost was entirely fixed, paid
before anything looked at the arguments.

`GODEBUG=inittrace=1` located it in one package:

```
github.com/BurntSushi/toml/internal    22.000 ms clock    53,968 bytes    1,343 allocs
```

That package initialises three variables with `time.Now().Zone()`. On Windows the
first such call makes Go's runtime name the local zone by enumerating every
subkey under `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Time Zones`.
Confirmed independently by building a program whose only init is the same call:
19 ms and 1,334 allocations, the same shape.

Package init runs whether or not anything decodes a file, so `nemosh true`,
`nemosh --version` and every applet shim walked the registry for a timezone that
no completion spec has a datetime to need. `internal/completionspec` was the only
path by which the library entered the binary — `internal/testutil`, where the
behavior corpus uses it, is not linked into `nemosh` at all.

The fix is `internal/completionspec/toml.go`: a reader for the TOML the format
actually uses, with the library kept as the reference in a differential test.
See that file's comment for the design, and `toml_differential_test.go` for what
holds the subset to the real thing.

| | before | after |
| --- | --- | --- |
| startup, `--version` (median) | 29.2 ms | **6.7 ms** |
| package init, clock | 23.5 ms | 2.0 ms |
| package init, allocations | 1,675 | 322 |
| package init, bytes | 121,688 | 66,216 |
| binary, stripped | 4,740,608 | 4,518,912 |
| RSS, interactive session | 9,844 K | 9,660 K |

6.7 ms against a 4.4 ms floor accounts for itself: 2.0 ms of package init, and
about 0.3 ms of this shell's own work before the first prompt.

CI gates it. `.github/workflows/product.yml` has a **package init ceiling** on
allocations rather than on the clock, for the reason the binary size comment
gives: a wall-clock threshold on a shared runner flaps until it is ignored. The
old binary measures 1,673 against a ceiling of 900, so the gate catches exactly
the regression that motivated it.

## Measured and deliberately not taken

### Winsock, 1.5 ms and 165 KB

`net`'s init calls `poll.InitWSA()` — `WSAStartup`, which starts the Windows
socket library in a shell that never opens a socket. It is 1.5–2.0 ms across
eight samples, which is most of the 2.0 ms of init that remains.

`net` is linked for one reason: `golang.org/x/sys/windows/types_windows.go`
imports it for socket address types nothing here touches. Go links whole
packages, and package init is unconditional, so the only way out is to stop
importing `x/sys/windows` — used in ten files for about fifty symbols.

Priced: **1.5 ms of startup and 165 KB of binary** (measured by building a
program that imports `x/sys/windows` and nothing else, against the floor
program).

Not taken, because most of those symbols have `syscall` equivalents but two
groups do not, and both are the wrong things to hand-roll for 1.5 ms:

- `NewLazySystemDLL`, which loads with `LOAD_LIBRARY_SEARCH_SYSTEM32`.
  Reimplementing it is how DLL search-order hijacking gets introduced, and the
  version in `x/sys` is the reviewed one.
- `CreateWellKnownSid`, `WinBuiltinAdministratorsSid` and
  `GetCurrentProcessToken`, which are how `su` decides whether it already has
  administrator rights. A subtle mistake there does not fail loudly; it
  misreports, and `su` is the applet where that matters most.

Reversible: if `x/sys/windows` ever drops the `net` import, this cost disappears
with no work here.

**Taken another way, 2026-11-17.** Leaving `x/sys/windows` was the wrong price; dropping
the import was not, and a fork can do it without reimplementing either group above:
`third_party/x-sys` is v0.47.0 with `SocketAddress.IP`, the one method that used `net`,
left out. The applets that do open sockets speak Winsock themselves by then
(`internal/netio`), so nothing else imported `net`. `init net` is gone from
`GODEBUG=inittrace=1`; measured with `tools/startbench` against the commit before,
median of 40: `--version` 6.05 to 5.51 ms, `-c true` 8.72 to 8.07 ms, and 24 fewer init
allocations. `cmd/nemosh/release_deps_test.go` forbids `net`.

### A 32 MiB reservation from the crypto packages, gone 2026-11-17

`crypto/internal/fips140/drbg.memory` is a 33,554,432-byte scratch buffer that
the FIPS entropy source touches to expose memory-access timings. It shows up as
commit charge:

| program | RSS | commit |
| --- | --- | --- |
| live Go program, no crypto | 5.4 M | 12.2 M |
| the same plus `crypto/md5` | 5.6 M | 44.7 M |
| the same plus `crypto/rand` | 5.6 M | 45.1 M |

It is **zero resident** — the pages are committed and never touched, so it cost
no RAM, only commit charge and the alarming number Task Manager shows. And it
arrived with `crypto/md5` alone, so it was the price of shipping `md5sum` and
`sha256sum`, not of `/dev/urandom`: dropping `crypto/rand` alone bought nothing.

This said "unavoidable", and was not: it was unavoidable for as long as the
hashes, the random bytes and TLS were Go's. Each is the system's now, as
busybox-w32's are -- TLS Schannel's, random bytes RtlGenRandom's
(`internal/osrand`), MD5, SHA-1 and SHA-2 CNG's (`internal/digest`), and xz's
SHA-256 check CNG's through `third_party/ulikunitz-xz` -- and what is left of
crypto is `crypto/sha3`, which brings no entropy source. A session's commit,
which `tools/startbench` reports, went from 45.4 MiB to 13.3 on 2026-11-17.
`cmd/nemosh/release_deps_test.go` forbids every package that brought it back.

### A tighter collector for an applet run alone, 2026-11-20

Go lets the heap reach twice what it keeps before it collects, which is part of why an applet's
peak stays above busybox's. The setting is the whole process's, so the shell leaves it alone; an
applet run by itself, `nemosh awk ...` or under its own name, is the process, and could have it
tighter. Measured with `GOGC` on a release build, peak commit read once the process ended, best of
two:

| command | GOGC=100 | GOGC=50 | GOGC=25 |
| --- | --- | --- | --- |
| `awk '{c[$1]++}'`, 88 MB | 1,993 ms, 95 MiB | 1,938 ms, 76 MiB | 2,127 ms, 68 MiB |
| `awk '{a[NR]=$0}'`, 19 MB | 476 ms, 116 MiB | 507 ms, 117 MiB | 523 ms, 114 MiB |
| `diff` of 19 MB against its sort | 24.6 s, 552 MiB | 24.3 s, 520 MiB | 25.6 s, 542 MiB |
| `sort`, 88 MB | 2,171 ms, 149 MiB | 2,055 ms, 152 MiB | 2,061 ms, 151 MiB |
| `tac`, 19 MB | 503 ms, 72 MiB | 506 ms, 63 MiB | 506 ms, 63 MiB |
| `sed -E` with a group, 88 MB | 3,795 ms, 28 MiB | 4,006 ms, 28 MiB | 4,493 ms, 25 MiB |

Not taken: the bar was a third off the peak for no more than a tenth on the time, and the best
is a fifth, on one of six. Where an applet keeps its input -- sort, diff, `a[NR]` -- the peak is
what it keeps, and the collector's slack is a small part of it. `GOGC` set in the environment is
Go's own, and reaches a run as it is, for anyone who wants the trade.

## Memory footprint

RSS tracks binary size closely enough to be treated as the same lever: removing
222 KB of binary removed 184 KB of RSS, near enough 1:1. So the binary size
ceiling in CI is also the footprint ceiling, and there is no separate number to
watch.

Binary size is **not** a startup lever, which is worth knowing before anyone
spends a day on it for the wrong reason. Padding the floor program with a 2.9 MB
array to match this shell's image size left its startup unchanged — 4.6 ms
median at 4,567,040 bytes against 4.9 ms at 1,667,072, which is inside the noise
and nominally the wrong way round. Windows demand-pages the image, so the pages
a run never touches cost nothing to launch. The 165 KB priced above is therefore
worth 165 KB of footprint and no milliseconds; the 1.5 ms next to it is Winsock
initialising, not the image being larger.

Where the interactive session's 9.66 MB goes: 5.4 MB is the floor for any live
Go process, and most of the rest is image pages for a 4.5 MB binary. Of that
binary, `runtime` and `runtime.pclntab` are 2.9 MB and 1.35 MB; everything under
`internal/` is about 700 KB together. There is no allocation to reclaim here,
only features to delete.

## Completion, and why there is nothing to unload

Worth stating plainly, because "lazily loaded, and cached forever" sounds like a
leak and is not one here.

- The bundled specs are **18,957 bytes total**, embedded by `go:embed` as
  read-only image data. They are not on the heap; the OS pages them in on demand
  and can drop them again, and they are shared between concurrent `nemosh`
  processes because the image is.
- Nothing is parsed at startup, and no directory is scanned. `Registry.Lookup`
  keys on the file name, so a lookup is one `stat` and at most one open, and it
  happens on the first Tab **for that command**. A session that never completes
  `adb` never reads `adb.toml`.
- The cache holds only what was used, which in a real session is nought or one
  spec of a few hundred bytes. Evicting that would trade a measurable saving of
  nothing for re-reading a file on the keystroke path.

So the answer to "should completion unload" is that the thing that would be
unloaded is smaller than the bookkeeping to unload it, and it is not heap in the
first place.

## The keystroke path

Measured because a suggestion is recomputed after every character typed, which
is the one place in this shell where being slow is felt directly rather than
merely being slow. Ceilings live in `cmd/nemosh/perf_keystroke_test.go`.

| | time | allocations |
| --- | --- | --- |
| a line already in history | 556 ns | 0 |
| a full scan of 1,200 command names | 35 µs | 1 |
| twelve keystrokes of a whole word | — | 11 |

Nothing was changed here: it was already at 0–1 allocations per keystroke,
because `candidates()` hands back the index's slice rather than copying it and
the sources are all in memory. The measurements are kept so that stays true — a
stray `os.Stat` on this path would show up as a failing ceiling rather than as a
stutter someone has to reproduce.

## What the Windows metadata calls cost, measured 2026-08-20

`du` and `ls -l` were both reporting less than they claimed to: `du` counted
apparent size where the name means allocated, and `ls -l` printed three fields
where every other `ls` prints seven. Both wanted facts `os.FileInfo` does not
carry, so both reach the platform directly, and the price is worth having on
record before anyone reaches for it again.

**Nothing was added to the binary.** `golang.org/x/sys/windows` was already
linked — `internal/applets/id_windows.go` uses it for `id`, and `cmd/nemosh` for
the console work — so the dependency was paid for long ago:

| | measured | ceiling |
| --- | --- | --- |
| stripped binary | 4,854,272 bytes (4.63 MiB) | 5,767,168 (5.50 MiB) |
| package init allocations | 439 | 900 |

Startup is untouched by construction: nothing here runs at init, and both calls
sit behind an applet that has to be asked.

What it costs is per-file calls, over the 4,895 entries of `C:\Windows\System32`:

| | nemosh | busybox-w32 |
| --- | --- | --- |
| `ls` | 14 ms | 45 ms |
| `ls -l` | 276 ms | 45 ms |
| `du -s` | 132 ms | 43 ms |

So `ls -l` is roughly 57 µs a file and about six times busybox, and `du` about
three times. Two things are worth saying about that. The first is that it is a
directory with five thousand files in it; a listing of fifty costs about 3 ms,
which nobody can perceive. The second is that busybox is clearly doing something
cheaper for the owner column, and finding out what would be the next
optimisation — the obvious one, a single handle serving both the link count and
the security query, needs `READ_CONTROL` on the open and would silently degrade
every owner to `root` if that were refused, so it was not taken blind.

One caching decision already paid for itself: resolving an owner SID to a name
costs 170 µs per file, and 29 µs with a SID-to-name cache, because a directory
usually has one or two distinct owners. A domain account is the case to watch —
`LookupAccount` may go to a domain controller — and the cache turns that from
once per file into once per owner.

Two of my own inefficiencies were found the same way and fixed: `du` was calling
`filepath.Abs` per file, which is a `Getwd` syscall, to find the volume of a path
that already named one (150 ms → 132 ms).

Measured again 2026-09-29, when `du` became busybox's walk: the whole of System32, every
directory under it, `du -s .`:

| | time | blocks |
| --- | --- | --- |
| busybox-w32 | 2.0 s | 9543872 |
| nemosh | 0.83 s | 9543872 |
| nemosh before | 0.2 s | 10469192 |

It was faster because it never asked a file how many links it has, and so counted every
file linked twice inside System32 twice. Asking is a handle open per file, which busybox-w32's
stat makes too, and one open answers the links, the volume and the file's index together.

## What tview and tcell cost, measured 2026-08-21

`top` is built on tview, and the question asked before writing any of it was what
that costs a shell whose startup this document exists to protect. Go has no lazy
package init and `AGENTS.md` forbids a sidecar binary, so whatever the answer was,
it was going to be charged to `nemosh -c true` as much as to `top`.

| | before | after | ceiling |
| --- | --- | --- | --- |
| stripped binary | 4,885,504 B | **6,127,104 B (+1.18 MiB)** | 5,767,168 → raised to 7,340,032 |
| package init allocations | 440 | 1,710 (+1,270) | 900 → **raised to 2,100** |
| package init clock | 0.00 ms | 0.00 ms | — |
| `nemosh -c true` | 9.4 ms min | 9.1 ms min | — |

**The 85 KiB first reported here was wrong, and the mistake is worth keeping.**
The spike that measured it built `Table`, `Flex`, `TextView`, `InputField`,
`Modal`, `Pages`, `Application.Run` and `tcell.NewScreen` inside a function that
nothing called. The linker dropped all of it, and the 85 KiB was two
package-level variables holding a function value and a style. The real cost, once
the widgets are reachable from an applet the registry lists, is 1.18 MiB — which
is roughly the 1.5–2.5 MiB originally estimated and then argued away.

It was even "verified": a second, fuller spike measured 2 KiB *smaller* than the
trivial one, and that was read as agreement within noise. It should have been read
as the tell, because more code cannot produce less binary. **A spike has to be
reachable from main to measure anything**, and dead code measures the linker's
diligence rather than the dependency's weight.

The allocation count is the one that moved, and it is worth naming where it went:
**1,103 of the 1,270 are `gdamore/encoding`**, building 66 KB of legacy
character-set tables at init, resident for the life of every process. About thirty
more are terminfo descriptions registering themselves. On Windows tcell drives the
console API and consults terminfo for nothing, so most of that is paid and unused
here. tcell imports both unconditionally; there is no build tag that avoids them.

So the gate tripped and the property it guards did not move. That parting of proxy
and property is the thing to remember about this measurement: the ceiling was
introduced to catch a package doing *work* before `main` — it caught toml spending
22 ms in the Windows registry — and it cannot tell that from a package merely
allocating a table quickly. It is kept on allocations because a clock threshold
flaps on a shared runner, and the ceiling was raised with this note rather than the
number being changed quietly.

The `gdamore/encoding` tables were taken out of init on 2026-11-16 by forking the module;
see "Package init, 2,773 allocations to 1,101" below.

## Timing a start without a number to hold it to, 2026-11-15

Every gate in this file was on allocations, because a clock threshold on a shared runner
flaps. That left the start's actual time watched by nothing, and the proxy had already
parted from the property once (the tview section above). `tools/startbench` times it
anyway, by never comparing a time against a number:

- **Against a base, not a ceiling.** CI builds `HEAD^` the same way and times both
  binaries on the same runner in the same minute. Whatever the machine is doing lands on
  both.
- **Interleaved.** Base and head run in pairs, five pairs discarded first (the first run
  of a new file on Windows waits for Defender) and forty kept, and which goes first is
  chosen afresh for each pair. Forty of one and then forty of the other would charge a
  runner's slow minute to whichever went second.
- **Medians, past a ratio and a floor, three times.** A scenario is slower only when
  head's median is past both 10% and 1 ms (5 ms for the long one) over base's, and only
  if the two rounds run after that say so too -- the rule the Oils suite has for a case
  that differs.
- **Checked against itself.** The self-check times head against head, which can only
  differ by noise; a slowdown there is reported as a false alarm. The timing only reported
  until seven CI runs of the self-check had shown the threshold sits outside the noise, and
  fails the build since; a commit slower on purpose carries a `Startup-Cost-Accepted:`
  trailer saying why, and is reported instead.
- **And the commit charge, beside it**, from 2026-11-17: each binary is started on
  `echo ready; read x`, and once it has said ready its `PrivateUsage` is read, which is
  what Task Manager calls the commit size. It is a number, the same from run to run, and
  a cost that neither the allocations nor the clock can see -- the 32 MiB below is
  committed and never touched. 45.4 MiB for a session on 2026-11-17, of which the crypto
  packages' buffer was 32, and 13.3 once it was gone; CI holds it to 32 MiB
  (`-commit-ceiling`), which a session has room to grow into and the buffer does not.

The seven runs on windows-latest that calibrated it, the largest difference in any of the
three scenarios:

| commit | self-check | head against base | `--version`, base |
| --- | --- | --- | --- |
| c23bcbb, the tool itself | 1.7% | 0.2% | 9.37 ms |
| 698ef82, `$PPID` | 2.4% | `-c true` −16.6% | 10.71 ms |
| b0e5295, usage text | 0.8% | 2.5% | 11.73 ms |
| 9d16b20, registry | 1.4% | 1.0% | 12.36 ms |
| 594d626, encoding | 0.8% | 1.3% | 14.24 ms |
| 854f0ef, applet frames | 1.7% | 2000 commands −2.8% | 7.45 ms |
| 4f50767, descriptor table | 1.1% | 2000 commands −10.5% | 9.00 ms |

The last column is the argument for comparing rather than thresholding: the runner's own
start nearly doubled from one run to another, 7.45 to 14.24 ms, while two builds timed side
by side never differed by more than 2.5% where the commit had not set out to change the
time, and the self-check never by more than 2.4%.

The scenarios are `--version` (the start alone), `-c true` (that, plus a shell built and
one applet run in it), and two thousand commands in a loop, which is where a cost paid per
command rather than per start shows. A fourth, two thousand `(( ))` commands, was added on
2026-11-16 with the change that made a variable read in arithmetic allocate nothing: the
other loop a script writes, through the arithmetic and no applet.

Two copies of one build on this machine, which is the noise and nothing else:

| | base | head | |
| --- | --- | --- | --- |
| `--version` | 7.75 ms | 8.00 ms | +3.2% |
| `-c true` | 25.54 ms | 25.75 ms | +0.8% |
| 2000 commands | 53.23 ms | 53.69 ms | +0.9% |
| self-check, `--version` | 7.79 ms | 7.44 ms | −4.4% |
| self-check, 2000 commands | 53.02 ms | 54.06 ms | +1.9% |

The init count is close to deterministic and not quite: the same binary run twice once
moved one allocation each into `net/http` and `net/netip`, and totals have read three
apart. Hence a ceiling with room rather than an exact figure, and growth listed by
package rather than asserted.

### `$PPID` was more than half of every start

The first run answered a question nobody had asked: `-c true` took 25 ms where
`--version` took 8, and this file had recorded 9.1 ms for it in August. `-c :` cost the
same, so it was not the applet; a short PATH and a missing HOME changed nothing. A CPU
profile of building the shell in-process put 98% of it in one call, `os.Getppid`, for
`$PPID`. On Windows that takes a snapshot of every process on the machine
(`CreateToolhelp32Snapshot`) and walks it for this one's entry, so its price is the
machine's process count -- 13.7 ms here -- and every script, every `nemosh -c` and every
applet shim paid it, since all of them build a shell's state.

The snapshot reads the parent from the process's own basic information, and
`NtQueryInformationProcess` hands over the same field in one call
(`parent_process_windows.go`); a test holds the two answers equal.

| | before | after |
| --- | --- | --- |
| `--version` | 7.52 ms | 7.47 ms |
| `-c true` | 25.36 ms | **10.68 ms** |
| 2000 commands | 51.98 ms | 37.65 ms |

The allocation gate could never have seen this: the call allocates almost nothing, and it
runs after `main` begins.

### Package init, 2,773 allocations to 1,101

With the ceiling nine allocations from tripping, the three largest contributors were
looked at again, and each turned out to be work that could be taken out of init rather
than moved behind a lock -- which is what the ceiling's comment had rightly refused for the
registry and the capability rows, since nearly every run needs those.

| | allocations | what |
| --- | --- | --- |
| applet usage text | −417 | 153 entries with an option map each, read only by `--help` and `help NAME`; built on first use now, as the builtins' text already was |
| applet registry | −152 | one wrapper per applet, each an allocation as it went into the map's interface; one list now, and a lookup hands out a pointer into it, so it allocates nothing |
| `gdamore/encoding` | −1,103 | the tview section's 48%: four legacy character sets built in `init`. Forked into `third_party/`, the tables generated as data the linker lays down, and tested against upstream's algorithm for every byte and every rune |

Measured here with `tools/startbench`, each against the commit before it. The time barely
moved -- `--version` about 0.4 ms faster after the fork, which is about what the trace's
1.0 ms of clock for `gdamore/encoding` rounded from -- because these were tables built
quickly; the ceiling is back to catching a table getting longer, at 1200 on the runner.
The binary is 6 KB larger for the tables.

Three more on 2026-11-17 took it from 1,102 to 689 here, and the ceiling to 780:

| | allocations | what |
| --- | --- | --- |
| `-tags tcell_minimal` | −43 | twenty-two terminal descriptions for terminals Windows does not have; tcell draws as xterm-truecolor there, which terminfo/base keeps |
| applet table | −198 | every applet's constructor was called and wrapped before main; `defaultApplets` is now an array the linker lays down, and an applet is made the first time its name is looked up |
| map literals | −170 | sixty package-level maps -- long options, keywords, error texts, signal names -- now switches, arrays and strings of `name=L` words; `TestPackageInit_noPackageLevelMapLiterals` refuses a new one |

Wrapping each applet at lookup instead of at registration was the first idea, and it cuts
the same 152 from init. It would have charged one allocation to every command run instead,
which is the wrong trade for a shell, and why the list.

### Package init again, 672 allocations to 406, and 424 KB off the binary, 2026-12-27

`internal/capability` had gone from 8 allocations to 263 without a row being added for them. Its
index was a map of `Command` values, built before main, and a Go map keeps an element of more
than 128 bytes by itself: two fields added to the row took it to 160, and each of 255 rows became
an allocation. There is no index now. The rows are in the order of their names and are found by
halves, and a test holds the order.

The binary was 14,590,464 bytes, 1.8 MB over v1.9.0. Most of that is what was added; this was not:

| | bytes | what |
| --- | --- | --- |
| help text | −271 KB | every command's summary, options and notes were map literals, which are code: 130 KB of it, the runtime's tables about that code, and 140 KB of text. `usage.bin` is the same text deflated, 45 KB, read when help or a Tab asks; `tools/usagepack` writes it from `internal/capability/usagetext`, which no binary links |
| the text widget's handlers | | tview's `TextArea.InputHandler` returns a closure of 12 KB, and Go's compiler wrote it whole into each method promoted from it; the editor asks for it through a variable |
| one call's package | −153 KB with the row above | `fmt.Sscanf` for one number, `mime` for a file's type, `encoding/binary.Write` for two integers, `math/rand`'s 607-word source for awk's `rand()`, and the xz library's debug log |

`nemosh ls --help` takes what it took, 7.4 ms, and the help of all 255 commands is what it was to
the byte.

### What a command allocates, 2026-12-27

A loop's turn had gone from 13 allocations to 17 since v1.9.0, and its time up by a twentieth. One
line did it: what a background job would be listed as was made for every command, `&` or none. With
that in the profile, the rest of what a command allocates was gone through:

| | what |
| --- | --- |
| the job's list | made when there is a job |
| the arguments | expanded into a list of tokens, 80 bytes each, and copied out of it as text; expanded as text now |
| the field builder | 208 bytes on the heap for every word with an expansion in it, since what it answered pointed into it; it stays on the stack, and the answer is 32 |
| assignments and aliases | a command whose first word holds no `=` and no `[` is not asked three ways whether it is an assignment, nor one looked up where there are no aliases |

`BenchmarkLoop`, a thousand turns, the median of five:

| | v1.9.0 | before | after |
| --- | --- | --- | --- |
| function call | 7.04 ms, 1,414 KB | 7.16 ms, 1,703 KB | **5.96 ms, 518 KB** |
| inline | 5.46 ms, 1,121 KB | 5.51 ms, 1,314 KB | **4.56 ms, 273 KB** |
| arithmetic | 4.63 ms, 1,200 KB | 4.75 ms, 1,328 KB | **3.83 ms, 271 KB** |
| assignment | 7.68 ms, 1,560 KB | 8.03 ms, 1,817 KB | **6.67 ms, 440 KB** |

### `Runtime`, 288 bytes copied for every method, 2026-12-27

`Runtime` is passed by value, and deliberately: what a command sets on its copy -- its line's
aliases, that it is a condition, that its expansion is not split -- is gone when it returns. But 690
of its methods only read it, and each call of one copied all 288 bytes. They take a pointer now, and
those that set a field, or hold it in a closure or a goroutine, still take the value.
`TestRuntime_whatTakesAPointerSetsNoFieldOfIt` holds that: one that took a pointer and set a field
would set its caller's, and nothing would say so.

| `BenchmarkLoop`, median of seven | value | pointer |
| --- | --- | --- |
| function call | 5.97 ms | **5.02 ms** |
| inline | 4.54 ms | **3.97 ms** |
| arithmetic | 3.79 ms | **3.28 ms** |
| assignment | 6.67 ms | **5.81 ms** |

The binary is 203 KB smaller, the copying being code at every call.

### Arrays, and values built up a piece at a time, 2026-12-27

An indexed array was a map and a sorted list of its keys, and the list was made again for every index
added. It is its elements in order now (array_sparse.go), with their indices beside them only where
there is a gap; and what a subshell gets of it, or of an associative array, is copied when one of the
two changes it.

| | before | after | bash |
| --- | --- | --- | --- |
| `a+=($i)`, 20,000 times | 13,113 ms | **71** | 115 |
| `a[i]=$i`, 20,000 times | 13,077 | **67** | 111 |
| `unset "a[i]"` of each of 20,000 | 14,048 | **61** | 138 |
| `${#a[@]}` of 20,000, 2,000 times | 644 | **29** | 46 |
| `x=$(echo 1)` beside 20,000, 2,000 times | 2,977 | **65** | 18,212 |
| `a=("${a[@]:1}")` until 5,000 are gone | 4,163 | **1,217** | 26,112 |
| `s=$s$i`, 20,000 times | 1,907 | **307** | 1,755 |
| `s="$s line $i"`, 20,000 times | 3,152 | **513** | 10,299 |

The last two put a word together twice, as itself and as the pattern it might be, and grew each by
copying it for every piece. An assignment's value is no pattern, and its pieces are given room at once.

### The applet dispatch, seven allocations to one or none
Running an applet allocated seven times before the applet did anything: the two context
values that carry the shell to it as ProcessView and ProgramRunner, a copy of the whole
`Runtime` into each of their interfaces, the stdin and stdout wrappers, and a method value
inside the stdout one. `applet_frame.go` puts all of it in one object, the frame, which is
the context, and whose reader and writer are pointers into it. A frame is never changed once
made; the shell keeps its last four and hands one out again for a call that is the same --
the same context, and a `Runtime` equal to the byte.

| | allocations |
| --- | --- |
| dispatching `true`, before | 8, one of them the test's own argv |
| dispatching `true`, the same call again | **0** |
| a call unlike the last four | 1, the frame |
| a loop iteration, `while [ $i -lt N ]; do true; i=$((i+1)); done` | 142 → 130 → **108** |

At first the loop did not hit the remembered frames: every command cloned the descriptor
table (`withAppliedRedirectsFor`), redirections or none, so no two calls had the same
streams, and the loop's two applet calls went from seven allocations to one each -- the
130. A command with no redirections runs in the shell's own descriptors now, which is what
busybox does anyway: the copy was also why `exec 3>log` inside a function was gone when the
function returned. Without the clone and its closing, an iteration is 108, and its applet
calls are handed the frames they had the time before; a test holds that.

Reusing one mutable frame per call was the first design, and the audit for it is why the
frames are immutable instead. An applet's context and streams outlive it more often than one
would guess: the editor and `less` leave a goroutine waiting on `ctx.Done()`, `nc` returns
with its copy goroutines still reading, and `net/http`'s transport holds a request's context
a moment after the body is read. Each of those would have read a frame while the next call
was rewriting it -- and an interface read half-way through being rewritten is not stale
data, it is a type paired with the wrong pointer. A frame that is never changed can be held
for as long as anything likes.

## The filters against busybox and GNU, 2026-12-27

Forty commands over 20 MB of text, 330,000 lines, against busybox-w32's and Git for Windows' GNU ones.
Most were ahead of both. These were behind, each for one of two reasons:

| | before | after | busybox | GNU |
| --- | --- | --- | --- | --- |
| `split -l 50000` | 548 ms | **20** | 510 | 30 |
| `tac` | 658 | **31** | 490 | 44 |
| `fold -w 40` | 1,687 | **90** | 234 | 754 |
| `nl` | 892 | **32** | 166 | 755 |
| `expand` | 404 | **30** | 136 | 730 |
| `rev` | 484 | **72** | 91 | |
| `grep fox`, every line | 416 | **48** | 169 | |
| `grep -o 'user[0-9]*'` | 620 | **185** | 184 | 235 |
| `strings` | 442 | **30** | 517 | |
| `od -An -tx1` | 1,907 | **410** | 1,917 | 4,110 |
| `xxd` | 2,481 | **1,267** | 3,681 | 1,314 |

All but the last two wrote a line at a time, which is a system call a line. filter_output.go is what sed, cut, head and
tr had already: buffered, and flushed before a read that might wait, so that `tail -f log | rev` still
shows each line as it comes. `TestFiltersWriteInChunks` holds these to it now. tac also reads its input
as one block and walks back through it, where it held the text five times over, and strings reads as it
goes, where it held the whole of a file. The dumps made a string for each number, by fmt or by joining
three, and add it to the line now.

`sort` compared by cutting the key out of both lines each time, and reading a number from each. Each
line has a rank now, eight bytes that order as its first key does -- the number itself, or the text's
first eight bytes -- and only lines whose ranks tie are compared as before. 50,000 random lines, by
`BenchmarkSort`:

| | before | after |
| --- | --- | --- |
| `sort` | 21.4 ms | **7.5** |
| `sort -t, -k4,4n` | 139.8 | **16.3** |
| `sort -t, -k2,2` | 58.8 | **9.3** |
| `sort -f` | 138.6 | **11.1** |

It costs eight bytes a line.

### Regular expressions, awk and `ls -l`

What was still behind was behind for three reasons of its own:

| | before | after | busybox |
| --- | --- | --- | --- |
| `grep -c '[0-9][0-9]*x'` | 394 ms | **48** | 231 |
| `grep -cE '(foo\|bar)[a-z]+'` | 490 | **46** | 130 |
| `grep -cw 'jump[a-z]*'` | 608 | **47** | 121 |
| `sed 's/[0-9][0-9]*/N/'` | 560 | **123** | 213 |
| `sed -E 's/([a-z]+)([0-9]+)/\2\1/'` | 882 | **217** | 1,635 |
| `awk '{print $2}'` | 563 | **98** | 598 |
| `awk '{gsub(/[0-9]+/,"N"); print}'` | 1,229 | **364** | 829 |
| `tail -n +5` | 346 | **14** | 88 |
| `ls -l` of 700 files | 71 | **21** | 96 |
| `ls -lR` of Go's source, 14,000 files | 1,139 | **418** | 1,549 |

Go's regexp goes over a line once for each place a match could begin, by backtracking. rxTable
(posix_regex_table.go) is the other way: a state is every place in the pattern a match could have got
to, a character takes it to one other, and each state is made when text first leads to it. It says where
a match is; its groups are still Go's to say, of the match alone. It is made only for a pattern asked
more than eight times or of a long text, holds 128 states of a kilobyte at most, and leaves to Go what
it is no good at: plain text, `\b`, a `^` at every line, a pattern that wants ever more states, one whose
tries read far and come to nothing. `TestPosixRegexTable_answersAsGo` compares the two over patterns made
at random. It is 15 KB of the binary. sed also looked for every match in a line to replace the first.

awk flushed what it had printed after every record into a pipe. It flushes before it reads now, as the
other filters do, holds what it prints to a file, and keeps the variables it reads for every record at
hand rather than looking each up by name.

`ls -l` opened each file twice, to judge it a program by its first bytes and to ask its owner and its
links. One handle does both, and up to eight files are asked at once: what is waited for is the driver
and a virus scanner, which take several at a time.
`diff` read both files into lines before it found they were the same, 128 MB for two of 20: files on
disk of one length are compared as bytes first, which is most files under `-r`. 289 ms is 30, and
`diff -r` of two copies of Go's runtime 331 where it was 445 and GNU's is 630. `dos2unix` and
`unix2dos` as filters held all they were given, four times over, and convert it as it comes: 47 ms and
69 MB are 14 and 13.

## What a background job that is a process costs, measured 2026-09-24
Under `NEMOSH_JOBS=process` (background-processes.md) every `&` starts this binary again.
These are wall-clock times for the whole script, the best of three, on the machine the
rest of this file was measured on:

| script | goroutine jobs | process jobs |
| --- | --- | --- |
| `for i in 1 .. 10; do :& done; wait` | 0.108 s | 0.183 s |
| `for i in $(seq 100); do :& done; wait` | 0.107 s | 0.535 s |
| 20 jobs calling a function, with an array and an associative one set | 0.092 s | 0.217 s |

That is about 4-6 ms a job over the shell's own start, the process launch plus the
state written, read and parsed again. It is less than the 9 ms a cold start costs, since
the image is already in the file cache. busybox-w32 runs the ten-job line in 0.148 s. Its
hundred-job line did not finish within five minutes here, and it was stopped.

A running job process holds about 11 MB of working set (five `sleep 4 &` jobs, measured
with `tasklist`: 11.2-11.5 MB each), which is this shell's interactive footprint less
the line editor. Sizing the default-flip decision in those terms: a script that keeps
a hundred jobs running at once would hold about a gigabyte.
