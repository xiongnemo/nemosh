package runtime_test

import (
	"os"
	"testing"
)

// mapfile -C runs its callback every -c lines, 5000 unless it says, before the line it is given is
// assigned, with the index that line will have and the line. Each want is Debian's bash's.
func TestMapfile_runsACallback(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("f", []byte("1\n2\n3\n4\n5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("odd", []byte("a b\n'q\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const callback = `cb() { echo "cb $* n=${#m[@]}"; }; m=(x y z); `
	for _, test := range []struct{ script, want string }{
		{`mapfile -t -C cb -c 2 m < f; echo "${m[*]}"`, "cb 1 2 n=1\ncb 3 4 n=3\n1 2 3 4 5\n"},
		{`mapfile -C cb -c 2 -n 2 m < f; echo ${#m[@]}`, "cb 1 2\n n=1\n2\n"},
		{`mapfile -t -O 3 -C 'cb pre' -c 1 -n 2 m < f; echo "${m[*]}"`, "cb pre 3 1 n=3\ncb pre 4 2 n=4\nx y z 1 2\n"},
		{`mapfile -t -C cb m < f; echo ${#m[@]}`, "5\n"},
		{`mapfile -t -c 1 m < f; echo ${#m[@]}`, "5\n"},
		{`mapfile -t -C 'printf "<%s>\n"' -c 1 m < odd`, "<0>\n<a b>\n<1>\n<'q>\n"},
		{`mapfile -t -C false -c 1 m < f; echo "$? ${#m[@]}"`, "0 5\n"},
		{`mapfile -t -C 'exit 3 #' -c 2 m < f; echo no`, ""},
	} {
		if _, stdout, stderr := runSetScript(t, callback+test.script+"\n"); stdout != test.want || stderr != "" {
			t.Errorf("%s\n%q, want %q; it said %q", test.script, stdout, test.want, stderr)
		}
	}
}
