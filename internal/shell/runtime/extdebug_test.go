package runtime

import "testing"

// shopt extdebug, bash's: the calls' arguments in BASH_ARGC and BASH_ARGV, declare -F with where a
// function is, and a DEBUG trap whose failure passes over the command, or with 2 returns from the
// function. set -E and set -T go with it. Each want is Debian's bash's.
func TestExtDebug(t *testing.T) {
	const args = `args() { echo "argc=${BASH_ARGC[*]} argv=${BASH_ARGV[*]}"; }; outer() { args x; }; `
	const skip = `skip() { case $BASH_COMMAND in *SKIP*) return 1;; *RET*) return 2;; esac; }; shopt -s extdebug; trap skip DEBUG; `
	for _, test := range []struct{ script, want string }{
		{args + `args 1; shopt -s extdebug; args 1 2 3; outer a b; args; set -- p q; args`,
			"argc= argv=\nargc=3 0 argv=3 2 1\nargc=1 2 0 argv=x b a\nargc=0 0 argv=\nargc=0 0 argv=\n"},
		{`shopt -s extdebug; echo 'echo "${BASH_ARGC[*]} ${BASH_ARGV[*]}"' > f; . ./f p q; . ./f`, "2 0 q p\n1 0 ./f\n"},
		{"f() { :; }\n\ng() {\n:; }\nshopt -s extdebug; declare -F f g; declare -F none; echo $?; shopt -u extdebug; declare -F f", "f 1 script.sh\ng 3 script.sh\n1\nf\n"},
		{skip + `echo SKIP; echo "after $?"`, "after 0\n"},
		{skip + `f() { echo in; echo RET; echo not; }; f; echo "after $?"`, "in\nafter 2\n"},
		{skip + `for i in a SKIP; do echo $i; done; for ((SKIP=1;SKIP<9;SKIP=9)); do echo no; done; echo end`, "end\n"},
		{skip + `case SKIP in *) echo no;; esac; echo "after $?"`, "after 0\n"},
		{`shopt -s extdebug; echo $-; shopt -u extdebug; echo $-`, "hBET\nhB\n"},
		{`trap 'false' DEBUG; echo on`, "on\n"},
	} {
		t.Chdir(t.TempDir())
		if stdout, stderr, _ := runBashMode(t, test.script); stdout != test.want || stderr != "" {
			t.Errorf("%s\n%q, want %q; it said %q", test.script, stdout, test.want, stderr)
		}
	}
}
