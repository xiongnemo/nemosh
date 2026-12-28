# What a Debian or Ubuntu user types, and what nemosh does with it

`ps aux` printed nemosh's own columns until 2026-11-20, and `ps -o pid` was `unknown option`.
Nothing in the test suite could see that: every test asked what the applet was written to do.
This page asks the other question. It is an audit of everyday invocations a Debian or Ubuntu
administrator types, taken on 2026-11-20 from the option parsers themselves, and each row says
what happens here.

The reference for these rows is Debian's tools -- coreutils, procps-ng, util-linux, iproute2,
iputils, findutils, grep, gawk and the like -- where busybox-w32 is the reference elsewhere.
Where Windows cannot answer, the row says so, and the applet refuses with the reason rather
than guess (AGENTS.md).

**Status:** `works` as on Debian; `partial` runs but differs, said how; `refused` says
`unknown option` or the like; `missing` is no such command, or a Windows program of that name
with other syntax. A commit that changes a row changes it here.

## Counts

Rows, not invocations: a row holds the invocations that share a status.

| status  | rows |
| ---     | ---  |
| works   | 168  |
| partial | 13   |
| refused | 9    |
| missing | 9    |

## Existing commands

| invocation | status | note |
| --- | --- | --- |
| `ps aux`, `ps -ef`, `ps -eo pid,etime,args --sort=-rss`, `ps axf`, `ps -p $$ -o comm=` | works | procps-ng's; `?` for an owner Windows will not show (5d8ebc49) |
| `ps -l`, `ps -elf` | refused | with the reason: F, PRI, NI, ADDR, WCHAN have nothing behind them |
| `grep -rn`, `-C/-A/-B`, `-e a -e b`, `-f FILE`, `-L`, `-c`, `--exclude-dir` | works | |
| `grep --ignore-case`, `--line-number`, `--count`, `--max-count=1`, `--regexp=x`, `--binary-files=text` | works | GNU's names for the letters, which busybox's lacks; until 2026-12-27 unknown options |
| `grep '\(.\)\1'`, `grep -E '(\w+) \1'`, `grep -E '\<word\>'`, `sed -E 's/(.)\1/\1/g'`, `sed '$!N; /^\(.*\)\n\1$/!P; D'` | works | POSIX's expressions whole, the longest match too; until 2026-12-27 a back-reference was refused and `-E` read as Go's syntax |
| `grep --line-buffered` | works | each line is written as it is found |
| `grep -P`, `grep -oP '(?<=id=)\d+'`, `grep -oP 'id=\K\d+'`, `grep -P '^(?!#)'`, `grep -oP '(\w)\1'` | works | PCRE's; until 2026-12-27 what looks round, `\K` and a back-reference were refused; recursion and `(*VERB)` still are |
| `grep -z`, `grep -b` | works | GNU's --null-data and --byte-offset |
| `zgrep`, `zegrep`, `zfgrep` | works | gzip, bzip2 and xz by their magic, plain files as they are |
| `find -name -mtime +7 -delete`, `-type f -size +100M`, `-maxdepth -iname`, `-newer`, `-perm`, `-print0`, `-empty`, `-mmin`, `-regex` | works | |
| `find -newermt '2024-01-01'`, `-newerXY FILE`, `-anewer`, `-cnewer`, `find -ls` | works | GNU's, which busybox's lacks; c and B the creation time; until 2026-12-27 `unrecognized` |
| `find -user NAME`, `-group`, `-uid`, `-gid` | works | NAME as `ls -l` prints the owner |
| `find -printf '%T@ %p\n'`, `'%s %P\n'` and GNU's other directives | works | `%S %Z` refused; `%F` since 2026-12-27 |
| `find / -xdev -fstype ntfs` | works | GNU's, which busybox's lacks |
| `pgrep -f`, `pkill -f` | works | a command line Windows will not show is matched by the name |
| `pgrep -a`, `-u`, `-n`, `-o`, `-c`, `-d`; `pkill -u -n -o` | works | |
| `pkill -9 NAME`, `killall -9 NAME`, `killall -q` | works | `killall -q -9`: the signal must come first |
| `kill -9 PID`, `kill -l`, `kill -s TERM` | works | |
| `kill PID` of a script with a trap; `trap cleanup TERM INT EXIT`, `trap reload USR1` | works | the trap runs, from any nemosh's `kill`; `taskkill` ends it |
| `kill -USR1 PID`, `kill -HUP PID` of a server | partial | HUP ends it, as no program on Windows can catch it; USR1, USR2, ALRM and WINCH are refused rather than end it |
| `du -sh *`, `du -h -d 1`, `du -sch` | works | |
| `du --max-depth=N`, `--exclude`, `--apparent-size`, `-X FILE` | works | GNU's long options |
| `df -h`, `df -hT`, `df -T` | works | |
| `df -x TYPE`, `df --output=...` | works | GNU's columns |
| `df -i` | partial | GNU's columns, `-` for each count: Windows keeps none to read |
| `ls -lah`, `-ltr`, `-lS`, `--color=auto`, `-d */`, `-i`, `-n` | works | |
| `ls --time-style=long-iso` | works | GNU's styles and +FORMAT |
| `ls --sort=size`, `ls --time=ctime -lt`, `ls -U`, `ls --all --reverse`, `ls -l --block-size=M`, `ls -m`, `ls -I '*.o'`, `ls -B`, `ls -lG` | works | GNU's; until 2026-12-27 unknown options |
| `tail -f`, `-F`, `-n +2`, `-f a b`; `head -n -5`, `head -c 100` | works | |
| `tail -f --pid=N`; `--lines=N`, `--follow=name` and GNU's other long options | works | stops once N has ended, as GNU's does |
| `free -h`, `free -m` | works | |
| `free -t`, `free -s N`, `free -w` | works | procps-ng's; buffers are zero, Windows keeping none apart |
| `uptime`, `uptime -s` | works | |
| `uptime -p` | works | procps-ng's pretty form |
| `top -b -n 1`, `top -d 1` | works | |
| `top -bn1` | works | letters bundle as getopt has them |
| `top -o %MEM` | works | an upper-case procps field is the sort; lower-case columns the layout |
| `top -p PID`, `top -u USER` | works | |
| `date +%F`, `-u`, `-R`, `-I`, `+%s`, `-d @N` | works | |
| `TZ=UTC date`, `TZ=Asia/Tokyo date -d "09:00"`, `TZ=America/New_York ls -l`, `export TZ=...` | works | every command that writes a time or reads one, `printf %(...)T` and the prompt too; until 2026-12-27 TZ was not looked at |
| `date -Is`, `date -Iseconds` | works | `-Is` since 2026-12-27 |
| `date -d yesterday`, `date -d '2 days ago'`, `touch -d '2 days ago'` | works | GNU's relative items, after busybox's formats |
| `date -d 2020-01-01T00:00:00Z +%s`, `date -d 20200101`, `date -d 'Jan 1 2020'`, `date -d "$(git log -1 --format=%cD)"`, `date -d '2020-01-01 10:00 UTC'`, `touch -d 2020-01-01T10:00:00+08:00` | works | invalid dates until 2026-12-27; 140 dates are pinned to Debian's answers |
| `watch -n 1`, `watch -t` | works | |
| `watch -d` | works | what changed since the run before in reverse video; busybox's takes it and highlights nothing |
| `cp -a`, `-r`, `-u`, `-l`; `rm -rf`; `ln -sfn` | works | |
| `mv -u` | works | |
| `rm -I` | works | |
| `cp -b`, `cp --backup=numbered f d/`, `mv -b`, `ln -sfr target link`, `ln -s -t dir a b`, `install -C` | works | GNU's; until 2026-12-27 unknown options |
| `cp --preserve=all`, `--no-preserve=mode`, `-a` keeping hard links, as `-r` does here | works | ownership as Windows keeps it; `context`, `xattr` by name refused |
| `tar xzvf`, `czf`, `tf`, `xf -C`, `--exclude`, `cJf`, `xf a.tar.gz` with no z | works | the data says how it is compressed, as busybox reads it; until 2026-12-27 a gzip without z was `unexpected EOF` |
| `gzip -k`, `gzip --best f`, `gzip -r logs`, `gzip -l a.gz`, `gzip -n9`, `xz -T0 big.log`, `xz -9e`, `xz -l a.xz`, `lzma f`, `uncompress a.Z`, `bzip2 --keep f` | works | the file's time kept; until 2026-12-27 xz and lzma only read, and the rest but -k were unknown options |
| `tar xpzf`, `tar rf a.tar f`, `tar uf a.tar .`, `--strip=1`, `--wildcards '*.txt'`, `--exclude-vcs`, `--transform 's,^,rel/,'`, `--sort=name --owner=0 --group=0 --mtime=@0`, `git ls-files -z \| tar cf a.tar --null -T -` | works | unknown options until 2026-12-27, `-p` with them |
| `tar -I zstd` | refused | no zstd |
| `ar rcs libx.a x.o y.o`, `ar r x.a new.o`, `ar d x.a old.o`, `ar t x.a` | works | the first by the compiler's ar on PATH; until 2026-12-27 refused, as was an archive that was there |
| `find . \| cpio -pdm ../copy`, `find . \| cpio -o -H newc -R root:root > initrd`, `cpio -idmv < a.cpio`, `ls \| cpio -o > a.cpio`'s from Debian | works | GNU's -p, and its binary format, which busybox-w32's lacks; `-o` here needs `-H` |
| `sed -i`, `-i.bak`, `-n '10,20p'`, `-E`, `'/^#/d'` | works | |
| `sed -z` | works | GNU's --null-data |
| `sed 's/\b./\u&/g'`, `sed 's/.*/\U&/'`, `sed -n '1~2p'`, `sed '/x/I d'`, `sed 's/\x1b\[[0-9;]*m//g'`, `sed -s -n '$p' *.txt`, `sed 5q3`, `(sed -u 1q; sort)` | works | GNU's, which busybox's lacks; until 2026-12-27 the letters themselves, or an error |
| `sed -f script.sed` with `#` comments, `sed '/foo/s//bar/'`, `sed '\\|/usr\\|d'`, `sed -e '/x/{' -e d -e '}'`, `sed -i '$a\' f` | works | until 2026-12-27 each an error |
| `tail -f log \| sed 's/a/b/'` | works | until 2026-12-27 a line behind |
| `awk -F: '{print $1}'`, `-v`, `printf`, `tolower`, `length(arr)` | works | |
| `awk -v RS='\r\n'`, `RS=""`, `RS='[0-9]+'` | works | until 2026-12-27 only the first character of RS was read, with nothing said |
| `awk gensub()` | works | busybox's awk has it (c23c5eb7) |
| `awk BEGINFILE {...}`, `ENDFILE {...}` | refused | by name, as the program is read (d3c84b48) |
| `awk strftime()`, `systime()`, `mktime()`, `and()`, `lshift()` | works | busybox's awk has them; gawk's UTC flag too |
| `awk '{ system("mv " $1 " " $2) }'`, `"cmd | sort" | getline`, `print | "sort -u > out"` | works | through `sh -c`, as busybox's and gawk's; until 2026-12-27 shell syntax was refused |
| `awk asort()` | refused | `call to undefined function`; gawk's alone |
| `awk PROCINFO["sorted_in"]` | partial | an ordinary array; orders nothing |
| `awk -i inplace`; `gawk` | refused | `gawk` missing |
| `ls --version`, `grep --version \| head -1`, `awk --version`, `stat --version >/dev/null 2>&1 && ...` | works | `ls (nemosh) v1.10.0`, status 0; an unknown option until 2026-12-27 |
| `env git --help`, `xargs git --help`, `nohup cmd --help`, `grep -e --help f` | works | the program's own, and the pattern; until 2026-12-27 env's usage, xargs's, grep's |
| `sort -h`, `-k2,2n`, `-t: -k3 -n`, `-u`, `-V`, `-o` | works | |
| `sort -R` | works | equal keys kept together |
| `uniq -c`; `cut -d: -f1,3`, `-c1-10`; `tr -d`, `-s`; `wc -l`; `nl`; `xargs -I{} -P4 -n1 -0` | works | |
| `cut --complement` | works | |
| `diff -u`, `-r`, `-q`; `patch -p1` | works | |
| `diff -y`, `diff --color`, `diff --brief` and GNU's other long names | works | GNU's layout and colours, byte for byte |
| `less -N`, `less -S`, `less` of a line wider than the screen, `-S` typed in it | works | until 2026-12-27 a long line was always cut |
| `less -R` | works | colour drawn, as GNU's; busybox's strips it |
| `less -X`, `less -FRX`, `less -K`, `less -i` | works | GNU's; the last screen left on the terminal; until 2026-12-27 unknown options |
| `less +F`, `+G`, `+/pattern`, `+120`; `F` | works | a FILE followed as it grows |
| `less a b` | works | one at a time, `:n` `:p` `:x` |
| `chmod +x`, `-R 755`; `stat -c '%a %n'` | works | on Windows only write has an effect |
| `stat --printf='%s\n'`, `stat --format=%Y` | works | GNU's; until 2026-12-27 unknown options |
| `touch -d` | works | `date -d`'s formats and relative items |
| `dd ... status=progress`, `conv=fdatasync`, `conv=noerror,sync`, `oflag=append conv=notrunc`, `iflag=fullblock`, `oflag=dsync`, `bs=4MiB` | works | GNU's and busybox's; until 2026-12-27 no progress shown, and the rest an invalid number or conversion |
| `dd oflag=direct` | refused | with the reason, and `oflag=dsync` in its place |
| `echo 'obase=2; 0.1' \| bc`, `BC_LINE_LENGTH=0 bc`, `bc <<< 'print 1, "\n"'`, `echo 'obase=100; 2^40' \| bc` | works | until 2026-12-27 a wrong fraction, a broken line, the two characters and an error |
| `history`, `fc -l`, `env`, `printenv`, `export -p`, `type`, `command -v` | works | |
| `xargs -d '\n'`, `xargs -L1`, `xargs --null`, `xargs --max-args=1` | works | GNU's, which busybox's lacks; until 2026-12-27 unknown options |
| `read -e -p "Path: " -i "$HOME" dir` | works | bash's, which busybox's lacks: the prompt's own keys, and Tab for file names; until 2026-12-27 an illegal option |
| `export -f fn; xargs bash -c fn` | works | in bash mode, as bash passes a function on; as nemosh or sh busybox's illegal option |
| `which -a NAME` | works | every match, the one that runs first (bd3ce6a7) |
| `time`, `timeout 5`, `timeout -s KILL`, `sleep 1m`, `seq -w`, `yes`, `tee -a` | works | |
| `seq -f '%03g' 10`, `seq -f 'file%g.txt' 3`, `seq --separator=, 5` | works | GNU's, which busybox's lacks; until 2026-12-27 an unknown option |
| `timeout --preserve-status 5 cmd`, `timeout -v 5 cmd`, `timeout --signal=INT 5 cmd` | works | GNU's, which busybox's lacks; until 2026-12-27 unknown options |
| `sleep infinity`, `cal -3` | works | until 2026-12-27 an invalid number and an unknown option |
| `md5sum -c`, `sha256sum`, `base64 -d`, `xxd -r`, `od -c`, `strings -n 8` | works | |
| `sha256sum -c --quiet`, `--status`, `--ignore-missing`, `sha256sum --check` | works | GNU's, which busybox's lacks; until 2026-12-27 unknown options |
| `wget -qO- URL` | works | |
| `wget --post-data=a=1 URL`, `--post-file`, `-t 3`, `-nc`, `--output-document=f`, `wget URL -O f` | works | busybox's; until 2026-12-27 unknown options |
| `https_proxy=socks5://127.0.0.1:1080 wget URL`, `http_proxy=...`, `no_proxy=...` | works | SOCKS and https proxies refused until 2026-12-27 |
| `wget --no-check-certificate` | refused | with the reason, and how to trust the server's CA |
| `wget -c`, `wget -o log` | works | the rest asked for with a `Range`, as busybox's; until 2026-12-27 accepted and ignored |
| `nc -zv HOST PORT` | works | netcat-openbsd's |
| `nc -l -p 8080` | partial | 127.0.0.1 only, one connection |
| `id root`, `id nemo`, `groups nemo`, `cd ~nemo` | partial | root and this session's account, the two busybox-w32 knows; another account is an unknown user |
| `whois example.com` | works | busybox's, a referral followed; until 2026-12-27 one of ten registries, or IANA's answer alone |
| `id -un`, `groups`, `whoami`, `uname -a`, `uname -r`, `nproc`, `arch` | works | |
| `rev`, `tac`, `shuf -n`, `split -l`, `comm -12`, `join`, `paste -sd+`, `fold -w`, `expand`, `iconv`, `truncate -s 0`, `mktemp -d`, `install -D`, `readlink -f`, `basename -s`, `dirname` | works | |
| `split -n 4 big`, `split -n l/4`, `split -n r/4`, `split -d -l 1000`, `split --additional-suffix=.csv` | works | GNU's, as coreutils 9.7 splits; until 2026-12-27 unknown options |
| `mktemp --suffix=.json`, `mktemp tmp.XXXXXX.txt`, `mktemp --tmpdir`; `cat -s` | works | GNU's, which busybox's lacks; until 2026-12-27 an unknown option, a template refused, and `-s` unknown |
| `realpath --relative-to=DIR` | works | GNU's options |
| `chown -R "$USER" dir`, `chown nemo:nemo f`, `chgrp users f` | works | who owns a file is Windows' owner; giving one away takes an administrator's session, as root on Linux; until 2026-12-27 missing |
| `getconf _NPROCESSORS_ONLN`, `getconf PAGESIZE`, `getconf LONG_BIT`, `locale`, `locale charmap` | works | until 2026-12-27 missing |
| `stty -icanon -echo min 1 time 0; dd bs=1 count=1; stty sane`, `stty raw`, `stty -ixon` | works | a key at a time; until 2026-12-27 refused |
| `getopt --options=ab: --long=file: -- "$@"` | works | util-linux's; until 2026-12-27 a value after `=` was an unknown option |
| `diff -r -x node_modules a b`, `find . -type f,l`, `unzip a.zip` over what is there | works | the last asks; until 2026-12-27 the first two were refused and the file left alone |
| `rm --recursive --force d`, `base64 --decode`, `tee --append f`, `wc --lines`, `sort --reverse --unique`, `fold --width=60`, `uniq --count` | works | GNU's long names, which busybox's lack; until 2026-12-27 unknown options |
| `tr -cs A-Za-z '[\n*]'` | works | POSIX's `[c*]`; until 2026-12-27 its characters, as busybox's reads them |
| `find . -print0 \| sort -z \| head -z -n 5`, `cut -z`, `paste -z`, `basename -z`, `wc -l --files0-from=-` | works | GNU's; until 2026-12-27 unknown options, `sort -z` and `uniq -z` apart |
| `env -S`, `env -C dir cmd`, `find . -name go.mod \| xargs dirname`, `shuf -r -n 5`, `readlink -e f`, `uniq --group`, `sort -C f`, `rm -d d`, `truncate -s %4096 f` | works | GNU's; until 2026-12-27 unknown options, and `dirname` one name alone |
| `ls --group-directories-first`, `ls -v`, `stat -c '%U:%G %y'`, `stat -f`; `grep -owivlqEhHR`, `-m1`, `--include`, `--exclude` | works | |
| `find -exec {} +`, `-exec sh -c '...' _ {} \;`, `-prune -o -print`, `-not`, `-mindepth`, `-samefile` | works | |
| `sed -n '/a/,/b/p'`, `'1d;$d'`, `-i '1i top'`, `s/x/y/2`, `-i 's/\r$//'`, `-e ... -e ...` | works | |
| `awk 'NR==FNR{x[$1]=$2;next}...' a b`, `'{s+=$1}END{print s}'`, `-v OFS=,`, `'NR>1'` | works | |
| `cut -f2`, `--output-delimiter`; `tr '[:lower:]' '[:upper:]'`, `tr -cd`; `wc -L`, `-m`; `uniq -d`, `-u`, `-i`; `sort -rh`, `-f`, `-s` | works | |
| `split -b`, `shuf -i`, `-e`, `od -An -tx1`, `xxd -p`, `hexdump -C`, `base64 -w0`, `cksum`, `sha256sum -c` | works | |
| `touch -t`, `-r`; `cat -n`, `-A`; `cp -t -n -v --parents`, `mv -n -v`, `mkdir -pv`, `rmdir -p` | works | |
| `date -d 'next monday'`, `+%s%N`, `+%j`; `seq -s,`, `seq 0 0.5 1`; `timeout -k 1 5 cmd`; `uptime --since` | works | |
| `printf %q`, `printf -v`, `mktemp -t`, `-p`, `basename -a`, `env -u`, `-i`, `realpath -m`, `-s`, `xargs -r -t` | works | |
| `comm -23 <(sort a) <(sort b)`, `du -ah \| sort -rh \| head`, `ps aux \| grep '[n]ginx'` | works | `du -h` and `ls -lh` write `300.0K`, busybox's, where GNU's write `300K` |
| `gunzip -c`, `unzip -o -d`, `bc -l`, `cal 1 2026`, `nl -ba`, `head -qc 4`, `dos2unix`, `column -s, -t`, `file --mime-type`, `iconv -c` | works | |
| `ps -C`, `ps -u`, `ps --forest`, `ps -eo pid,%cpu --sort=-%cpu`, `pgrep -l`, `kill -0`, `kill $(pgrep ...)`, `pidof` | works | |
| `sort -c f` | works | busybox's `Check line 9` where GNU's says what is out of order; the status is the same |
| `stdbuf -oL cmd` | missing | it changes another program's C library from inside, which Windows gives no way to |

## Names that are another program here, or nothing

A name in this table that Windows has runs Windows' program today, with Windows' syntax.

| invocation | status | note |
| --- | --- | --- |
| `make`, `make -C dir`, `make -n`, `make -k`, `make X=1 target` | partial | a make on PATH, GNU's, is what runs; with none, busybox's, POSIX's with `:=`, `ifeq` and `include`, and GNU's functions, pattern rules and `-B` refused; one command at a time |
| `ping -c 4 HOST`, `-i`, `-W`, `-q`, `-6` | works | iputils'; Windows' still runs as `ping.exe` |
| `tree -L 2`, `-a`, `-d`, `-I`, `-h`, `-C` | works | tree(1)'s; Windows' still runs as `tree.com` |
| `hostname -I`, `hostname -f`, `-s`, `-d`, `-i`, `-A` | works | Debian's; Windows' still runs as `hostname.exe` |
| `netstat -tulpn` | missing | Windows' netstat prints its usage; Debian's answer is `ss` |
| `ss -tulpn`, `ss -tlnp`, `ss -ant` | works | Recv-Q and Send-Q `-`; `ss -s` refused |
| `ip a`, `ip r`, `ip -br a`, `ip link`, `ip -4 -o a`, `ip neigh`, `ip -s link`, `ip route get 1.1.1.1` | works | to read with; a change refused with the PowerShell for it |
| `traceroute`, `dig`, `host` | missing | Windows has `tracert` and `nslookup` |
| `tar czf a.tgz .`, `cp -a node_modules x`, `find . -type l`, over a tree with junctions in it, pnpm's | works | a junction is a link; until 2026-12-27 tar and zip ended the archive at the first, and `cp -a` left it out |
| `out=$(sh -c 'server >log 2>&1 &')`, `ssh host 'server >log 2>&1 &'` | works | returns at once; until 2026-12-27 when the server ended |
| `crontab -e`, `crontab -l`, `(crontab -l; echo '@daily cmd') \| crontab -`, `nohup crond &` | works | missing until 2026-12-27; Windows starts no crond, and crontab says when none is running |
| `lsof -i :80`, `kill $(lsof -t -i:3000)`, `lsof -nP -iTCP -sTCP:LISTEN`, `lsof FILE` | works | who has a FILE by the Restart Manager, no administrator needed; until 2026-12-27 missing. `lsof -p PID` and `lsof` alone refused: every file of a process is told to an administrator only |
| `column -t`, `-s,`, `-x`, `-N` | works | util-linux's |
| `pstree`, `pstree -p`, `pstree PID`, `pstree USER` | works | psmisc's; threads folded |
| `file NAME`, `file -i`, `file -b` | works | libmagic's words; past the first header fields left out |
| `tput cols`, `tput setaf 1`, `tput sgr0` | works | xterm-256color's |
| `tty`, `tty -s` | works | a terminal's name is `/dev/tty`, which opens it |
| `man ls`, `man -k`, `apropos`, `whatis`, `info` | works | this shell's help, in man-db's words |
| `zip -r a.zip dir`, `-x`, `-j`, `-q`, `zip -r - dir \| ssh h 'cat >a.zip'`, `find . \| zip a.zip -@` | works | Info-ZIP's; percents this deflate's; until 2026-12-28 `-` was a file named `-.zip` |
| `nohup CMD &` | works | out of the session's Job Object and off its console, to `nohup.out` |
| `nice CMD`, `nice -n 19 CMD`, `renice -n 10 -p PID`, `ps -eo pid,ni,comm` | works | six priority classes, not forty steps: 10 is below normal, and reads back as 8 |
| `w`, `who`, `last` | missing | |
| `lscpu`, `lsblk`, `mount`, `vmstat`, `iostat` | missing | `nproc`, `df`, `free`, `top` |
| `envsubst`, `numfmt`, `fmt`, `pr`, `csplit`, `whereis` | missing | |
| `vi`, `vim` | works | `vi` and `view` are busybox-w32's with vim's ways where they differ, measured against both: moving with counts, `dd dw cw yy p x J` and the rest of the operators, registers and marks, `u ^R .`, `/ ? n N * #`, `:%s/a/b/g`, `:d`, `:set nu`, `:e`, `:r`, `:n`, `:!`, `~/.exrc`, inserting with `^W ^U`, `:set ai`, `v`, `V` and `^V`, macros with `q` and `@`, `ciw di( ya" dap`, `:g/pat/d`, `:map` and `:ab`, `:w`, `:q`, `ZZ`; `vim` is PATH's, Git's |
| `sudo cmd`, `sudo -i`, `sudo -E` | partial | in an SSH session that sshd started elevated, whose nemosh lends it back; elsewhere Windows' own `sudo.exe`, if it is there. See the support matrix's Elevation |
| `systemctl`, `journalctl`, `apt`, `jq`, `rsync`, `tmux`, `screen` | missing | not planned |

## The shell itself

| habit | status | note |
| --- | --- | --- |
| `bash script.sh`, `bash -c`, `#!/bin/bash`, `#!/usr/bin/env bash` | works | this shell, as busybox-w32's; WSL's System32\bash.exe ran them in Linux before |
| `sh -c`, `#!/bin/sh` | works | |
| `!!`, `!$`, `^old^new`, Ctrl-R | works | |
| `ll`, `la`, `l`; `ls` and `grep` in colour | works | Ubuntu's aliases in a session; `NEMOSH_DEFAULTS=off` for none |
| `LS_COLORS`, `dircolors` | partial | ls reads LS_COLORS, and a session has dircolors' database; no `dircolors` command |
| `$BASH_VERSION`, `$BASH_VERSINFO` | works | bash 5.2's when run as bash; unset as sh or nemosh |
| `$COLUMNS`, `$LINES` at the prompt | works | before each prompt, as `checkwinsize` has them |
| `fg`, `bg`, Ctrl-Z | refused | will not be: nothing here can suspend a job |
| `exec prog >>log 2>&1` as a script's last line | works | until 2026-12-27 the redirections were passed over |
| `set -v`, `bash -v script`, `set -x` | works | `set -v` refused until 2026-12-27 |
| `sleep 100 &`, `jobs`, `kill %1`, `kill %sleep` | works | with the command, as bash writes it; until 2026-12-27 `Running` and nothing after |
| `while read l; do ...; done < <(tail -f log)`, `mapfile -t a < <(cmd)`, `diff <(a) <(b)`, `tee >(gzip >f.gz)` | works | until 2026-12-27 the loop waited for the command to end |
| `~/.bashrc`, `~/.bash_aliases` | partial | a session run as bash reads `~/.bashrc`, as bash's does; one run as nemosh `~/.nemoshrc`, by design, and Ubuntu's `~/.bashrc` runs there, below |
| `set -euo pipefail`, `{01..03}`, `${v,,}`, `declare -A`, `[[ =~ ]]`, `mapfile -t`, `globstar`, `\|&`, `&>`, `cd -`, `pushd`, `read -rp` | works | |
| `set -o vi` at the prompt: `3w`, `d2w`, `cw`, `u`, `.`, `fx`, `/text` | works | readline's keys; until 2026-12-27 no counts, `u` or `.` |
| `help cd`, `help if`, `hash -t cmd`, `declare -p x` | works | |
| `ulimit -n` | refused | with the reason: Windows has no getrlimit, and busybox's says nothing |
| `/proc/cpuinfo`, `/etc/os-release` | missing | `/dev/null`, `/dev/tty`, `/dev/clipboard`, `/tmp` are here |

## Ubuntu's .bashrc, line by line

What an administrator gets by copying Ubuntu's `/etc/skel/.bashrc` into `~/.nemoshrc`, taken on
2026-11-21 from the bash package's own copy (`cmd/nemosh/testdata/README.md` says where), and
measured with the built binary in a scratch HOME, a console robot reading the prompt back.
`TestSession_runsUbuntusStockStartupFiles` runs it, Ubuntu's `/etc/bash.bashrc` and its
`~/.profile`. It runs to the end and says nothing.

| line | status | note |
| --- | --- | --- |
| `case $- in *i*) ;; *) return;; esac` | works | a script reads no rc file; a `return` at an rc file's top level leaves only the file, as in bash, where it ended the shell until 2026-11-21 |
| `HISTCONTROL=ignoreboth` | works | the history, the arrows and the file |
| `shopt -s histappend` | works | the file is appended to a command at a time either way, and a prompt says so |
| `HISTSIZE=1000`, `HISTFILESIZE=2000` | partial | the file keeps 2000; a session keeps at most 999, busybox's `MAX_HISTORY` |
| `shopt -s checkwinsize` | works | on already |
| `[ -x /usr/bin/lesspipe ] && eval "$(SHELL=/bin/sh lesspipe)"` | missing | the test is false, as in busybox-w32: `/usr/bin/X` is an applet only as a command name or after `#!`; there is no lesspipe, and less reads no `LESSOPEN` |
| `debian_chroot`, `/etc/debian_chroot` | works | no such file, so no chroot in the prompt, as on a machine that is not one |
| `case "$TERM" in xterm-color\|*-256color)`, the title in `PS1` | partial | a Windows console sets no `TERM`, and by design neither does this shell, as neither does busybox-w32: only the terminal knows what it is, and a session sets aside one it inherits, saying so. So no colour and no title; `export TERM=xterm-256color` in `~/.nemoshrc` draws both, `docs/examples/nemoshrc` saying what else it changes |
| `force_color_prompt=yes`, uncommented | partial | turns colour off: `[ -x /usr/bin/tput ]` is false, as above, by design, though `tput setaf 1` works; `docs/examples/nemoshrc` asks `command -v tput` instead |
| `PS1='${debian_chroot:+($debian_chroot)}\u@\h:\w\$ '` | works | in place of nemosh's two-line prompt |
| `[ -x /usr/bin/dircolors ]`, `eval "$(dircolors -b)"`, the ls and grep aliases | works | the test is false and the block is skipped, but a session has those aliases and dircolors' `LS_COLORS` already |
| `alias ll='ls -alF'`, `la`, `l` | works | |
| `alias alert='notify-send ...'` | partial | defined; running `alert` is `notify-send: not found`, 127 |
| `[ -f ~/.bash_aliases ] && . ~/.bash_aliases` | works | when there is one |
| `if ! shopt -oq posix; then . /usr/share/bash-completion/bash_completion` | works | posix is off; neither file is there, so nothing is read, and completion is nemosh's own |
| Ubuntu's `/etc/bash.bashrc`: `[ -z "${PS1-}" ] && return` | works | an interactive shell has `PS1` before its startup files; until 2026-11-21 it had none and the session closed at this line |
| Ubuntu's `~/.profile` under `bash -l` | works | `$BASH_VERSION` is set, so it reads `~/.bashrc` |
