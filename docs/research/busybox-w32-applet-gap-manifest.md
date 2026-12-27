# Applets: nemosh's and busybox-w32's

What each of the two has by name, from their own `--list`s, on 2026-12-27: nemosh's 194 applets
and the 179 of busybox-w32 FRP-6075, the build Scoop installs. A name in both is a name, and what
it takes is `docs/support-matrix.md`'s to say, applet by applet.

This page was a list of 412 names to be written, derived on 2026-07-07 from every `//applet:` line in
busybox's source, most of which are Linux's and which no Windows build of busybox has. Against the build
itself nothing is left but what is under **Not here**.

| | |
| --- | ---: |
| nemosh's applets | 194 |
| busybox-w32's | 179 |
| in both | 160 |
| in both, but a builtin or the shell itself here | 12 |
| busybox-w32's alone | 7 |
| nemosh's alone | 34 |

## In both

`[`, `ar`, `arch`, `ascii`, `awk`, `base32`, `base64`, `basename`, `bc`, `bunzip2`, `bzcat`,
`bzip2`, `cal`, `cat`, `cdrop`, `chattr`, `chmod`, `cksum`, `clear`, `cmp`, `comm`, `cp`, `cpio`,
`crc32`, `crond`, `crontab`, `cut`, `date`, `dc`, `dd`, `df`, `diff`, `dirname`, `dos2unix`,
`drop`, `du`, `echo`, `ed`, `egrep`, `env`, `expand`, `expr`, `factor`, `false`, `fgrep`, `find`,
`fold`, `free`, `fsync`, `ftpget`, `ftpput`, `getopt`, `grep`, `groups`, `gunzip`, `gzip`, `hd`,
`head`, `hexdump`, `httpd`, `iconv`, `id`, `inotifyd`, `install`, `ipcalc`, `jn`, `join`,
`killall`, `less`, `link`, `ln`, `logname`, `ls`, `lsattr`, `lzcat`, `lzma`, `make`, `man`,
`md5sum`, `mkdir`, `mktemp`, `mv`, `nc`, `nl`, `nproc`, `od`, `paste`, `patch`, `pdpmake`, `pdrop`,
`pgrep`, `pidof`, `pipe_progress`, `pkill`, `printenv`, `printf`, `ps`, `pwd`, `readlink`,
`realpath`, `reset`, `rev`, `rm`, `rmdir`, `sed`, `seq`, `sha1sum`, `sha256sum`, `sha384sum`,
`sha3sum`, `sha512sum`, `shred`, `shuf`, `sleep`, `sort`, `split`, `ssl_client`, `stat`, `strings`,
`stty`, `su`, `sum`, `sync`, `tac`, `tail`, `tar`, `tee`, `test`, `touch`, `tr`, `true`,
`truncate`, `ts`, `tsort`, `ttysize`, `uname`, `uncompress`, `unexpand`, `uniq`, `unix2dos`,
`unlink`, `unlzma`, `unxz`, `unzip`, `uptime`, `usleep`, `uudecode`, `uuencode`, `uuidgen`, `vi`,
`wc`, `wget`, `whoami`, `whois`, `xargs`, `xxd`, `xz`, `xzcat`, `yes`, `zcat`

## In both, but not an applet here

| name | what it is here |
| --- | --- |
| `flock`, `kill`, `time`, `timeout`, `watch`, `which` | builtins, which need the shell's jobs, its launcher or its idea of what a name is: `nemosh -c 'timeout 5 cmd'`, and no `nemosh timeout` |
| `[[` | a word of the shell's grammar, as in bash. busybox's applet is `[` with another name |
| `sh`, `ash`, `bash`, `lash` | this shell: `sh` and `bash` run it by those names, bash as bash; `ash` and `lash` are left to whatever `PATH` has |
| `busybox` | `nemosh` itself: `nemosh NAME`, `nemosh --list` |

## Not here

| name | why |
| --- | --- |
| `lzop`, `lzopcat`, `unlzop` | no library for LZO that can be linked here, and `.lzo` files are rare |
| `dpkg`, `dpkg-deb`, `rpm`, `rpm2cpio` | Debian's and Red Hat's packages, which a Windows machine installs none of; `ar`, `tar` and `cpio` take one apart |

## nemosh's alone

| names | for |
| --- | --- |
| `apropos`, `whatis`, `info` | man-db's and GNU's ways of asking for a page |
| `chown`, `chgrp`, `getconf`, `locale`, `hostname`, `column`, `file`, `tput`, `tty`, `view` | what a Debian machine has |
| `nice`, `renice`, `nohup`, `top`, `pstree`, `lsof` | processes. busybox-w32 has `ps`, `pgrep` and `pkill` |
| `ip`, `ss`, `ping` | the network |
| `zgrep`, `zegrep`, `zfgrep`, `zip`, `tree` | compressed files, archives and directories |
| `micro`, `nano`, `mdcat` | editors that say their keys, and Markdown drawn in the terminal |
| `sudo` | an elevated command. busybox-w32 has `su`, `cdrop`, `drop` and `pdrop`, which are here too |
| `cygpath`, `winpath`, `posixpath` | one spelling of a path from another |
