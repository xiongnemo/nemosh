package runtime

import "testing"

// A `{name}` redirection leaves its descriptor open after the command, which is what a script asks
// for one for, and closes the one name holds for good: bash's, as `exec {name}>file` always did
// here. `shopt -s varredir_close` has it last only as long as the command, but for exec's.
func TestNamedRedirection_outlivesItsCommand(t *testing.T) {
	for _, test := range []struct{ script, want string }{
		{`: {fd}>f; echo one >&$fd; echo two >&$fd; exec {fd}>&-; cat f`, "one\ntwo\n"},
		{`echo hi {fd}>f; echo there >&$fd; exec {fd}>&-; cat f`, "hi\nthere\n"},
		{`echo a > f; : {in}<f; read -r x <&$in; echo "$x"; : {in}<&-; read -r x <&$in || echo closed`, "a\nclosed\n"},
		{`{ echo g; } {fd}>f; echo out >&$fd; exec {fd}>&-; cat f`, "g\nout\n"},
		{`(: {fd}>f; echo in >&$fd); cat f; echo x >&${fd:-99} || echo closed`, "in\nclosed\n"},
		{`shopt -s varredir_close; : {fd}>f; echo x >&$fd || echo closed; exec {e}>g; echo y >&$e; exec {e}>&-; cat g`, "closed\ny\n"},
	} {
		t.Chdir(t.TempDir())
		if stdout, _, _ := runBashMode(t, "exec 2>/dev/null; "+test.script); stdout != test.want {
			t.Errorf("%s\n%q, want %q", test.script, stdout, test.want)
		}
	}
}
