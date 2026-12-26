package runtime_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TZ is the zone every command writes a time in and reads one in, as in Debian's tools, set for one
// command, exported, or given by env, and no zone when it is only a variable. Each answer is Debian's
// for the same line; the zone was Windows' whatever TZ said.
func TestRuntime_TZIsEveryCommandsZone(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	when := time.Unix(1700000000, 0)
	if err := os.WriteFile(file, []byte("x"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(file, when, when); err != nil {
		t.Fatal(err)
	}
	local := when.Format("15:04:05")
	for _, test := range []struct{ script, want string }{
		{`TZ=Asia/Tokyo date -d @1700000000 '+%F %T %Z %z'`, "2023-11-15 07:13:20 JST +0900"},
		{`TZ=EST5EDT date -d @1720000000 '+%F %T %Z'`, "2024-07-03 05:46:40 EDT"},
		{`TZ=Asia/Tokyo date -d '2023-11-15 00:00' +%s`, "1699974000"},
		{`TZ=JST-9 date -Is -d @1700000000`, "2023-11-15T07:13:20+09:00"},
		{`TZ=UTC0 date -R -d @1700000000`, "Tue, 14 Nov 2023 22:13:20 +0000"},
		{`TZ=JST-9 date -u -d @1700000000 +%T`, "22:13:20"},
		{`TZ=JST-9 date -r f '+%T %Z'`, "07:13:20 JST"},
		{`env TZ=JST-9 date -d @1700000000 +%T`, "07:13:20"},
		{`export TZ=JST-9; date -d @1700000000 +%T; printf '%(%T %Z)T\n' 1700000000`, "07:13:20\n07:13:20 JST"},
		{`unset TZ; TZ=JST-9; printf '%(%T)T\n' 1700000000`, local},
		{`TZ=UTC0 printf '%(%T %Z)T\n' 1700000000`, "22:13:20 UTC"},
		{`TZ=UTC0 stat -c %y f`, "2023-11-14 22:13:20.000000000 +0000"},
		{`TZ=EST5EDT ls -l --time-style=full-iso f | grep -o '2023.*'`, "2023-11-14 17:13:20.000000000 -0500 f"},
		{`TZ=UTC0 find f -printf '%TT %TZ\n'`, "22:13:20.0000000000 UTC"},
		{`TZ=UTC0 awk 'BEGIN{print strftime("%F %T %Z", 1700000000)}'`, "2023-11-14 22:13:20 UTC"},
		{`TZ=EST5EDT awk 'BEGIN{print mktime("2023 07 01 00 00 00")}'`, "1688184000"},
		{`TZ=UTC0 touch -d '2020-01-01 00:00' g; stat -c %Y g`, "1577836800"},
		{`TZ=UTC0 touch -t 202001010000 g; stat -c %Y g`, "1577836800"},
		{`echo x | TZ=JST-9 ts %Z`, "JST x"},
		{`tar cf a.tar f; TZ=UTC0 tar tvf a.tar | grep -o '2023.*'`, "2023-11-14 22:13:20 f"},
		{`echo f | cpio -o -H newc > a.cpio; TZ=UTC0 cpio -tv < a.cpio 2>/dev/null | grep -o '2023.*'`, "2023-11-14 22:13:20 f"},
		{`TZ=UTC0 ps -o lstart= -p $$ | wc -l`, "1"},
		{`export TZ=JST-9; PS4='\D{%Z} '; x='\D{%Z}'; echo "${x@P}"`, "JST"},
	} {
		t.Run(test.script, func(t *testing.T) {
			stdout, _ := runScriptCapturing("cd '" + filepath.ToSlash(dir) + "'\n" + test.script + "\n")
			if got := strings.TrimSpace(stdout); got != test.want {
				t.Errorf("it printed %q, want %q", got, test.want)
			}
		})
	}
}
