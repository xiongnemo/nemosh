package runtime

import "testing"

// bash 5.2's patsub_replacement, on there and in bash mode: a & in ${x/a/b}'s b that is neither
// quoted nor after a backslash is what matched. As nemosh and sh a & is itself, as in busybox, unless
// shopt asks. Each want is Debian's bash's.
func TestPatsubReplacement(t *testing.T) {
	const s = `s='hello world'; `
	for _, test := range []struct{ script, want string }{
		{`echo "${s/world/[&]}" "${s//o/<&>}" "${s/world/\&}" "${s/world/"&"}" "${s/world/\\&}"`, `hello [world] hell<o> w<o>rld hello & hello & hello \world`},
		{`r='&!'; echo "${s/world/$r}" "${s/world/"$r"}" ${s/world/$r} ${s/world/"$r"}`, "hello world! hello &! hello world! hello &!"},
		{`r='\&'; echo "${s/world/$r}" "${s/world/"$r"}"`, `hello & hello \&`},
		{`r='\\&'; echo "${s/world/$r}"`, `hello \world`},
		{`echo ${s/world/[&]} ${s/world/\&} ${s/world/'&'} "${s/world/'&'}"`, "hello [world] hello & hello & hello &"},
		{`echo "${s/#hello/&&}" "${s/%world/<&>}" "${s/h*o/(&)}"`, "hellohello world hello <world> (hello wo)rld"},
		{`echo "${s/x/&}" "${s/world/&amp;}" "${s//&/and}"`, "hello world hello worldamp; hello world"},
		{`x='a&b'; echo "${x//&/\&amp;}" "${x//&/&amp;}"`, "a&amp;b a&amp;b"},
		{`a=(one two); echo "${a[@]/o/<&>}"`, "<o>ne tw<o>"},
		{`echo "${s/world/a\b}" "${s/world/a\\b}" "${s/world/\x}"`, `hello ab hello a\b hello x`},
		{`shopt -u patsub_replacement; echo "${s/world/[&]}" "${s/world/\&}"`, "hello [&] hello &"},
	} {
		if stdout, stderr, _ := runBashMode(t, s+test.script); stdout != test.want+"\n" || stderr != "" {
			t.Errorf("%s\n%q, want %q; it said %q", test.script, stdout, test.want, stderr)
		}
	}
}

// read assigns an element in bash mode, `read 'a[1]'`, as bash's does; busybox's calls it a bad name.
func TestRead_assignsAnElementInBashMode(t *testing.T) {
	for _, test := range []struct{ script, want string }{
		{`a=(x y z); read 'a[1]' <<< 'new val'; echo "${a[@]}"`, "x new val z\n"},
		{`read 'n[2]' <<< q; echo "${#n[@]} ${n[2]}"`, "1 q\n"},
		{`declare -A h; read 'h[k y]' other <<< 'v w'; echo "${h[k y]} $other"`, "v w\n"},
		{`i=1; read "a[i+1]" <<< e; echo "${!a[@]}"`, "2\n"},
	} {
		if stdout, stderr, _ := runBashMode(t, test.script); stdout != test.want || stderr != "" {
			t.Errorf("%s\n%q, want %q; it said %q", test.script, stdout, test.want, stderr)
		}
	}
	if _, stderr, _ := runBashMode(t, `read 'bad[' <<< q; echo $?`); stderr == "" {
		t.Error("`bad[' was taken for an element")
	}
}
