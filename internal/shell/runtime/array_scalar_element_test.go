package runtime_test

import "testing"

// An element written into a scalar makes it an array whose element 0 is the scalar, as bash
// does: `a=6; a[1]=2` is (6 2). The scalar was dropped, so a[0] was gone, in either mode.
// The answers are bash 5.3's; busybox has no arrays.
func TestElementAssignment_keepsTheScalarAsElementZero(t *testing.T) {
	for _, test := range []struct{ script, want string }{
		{"a=6; a[1]=2; declare -p a\n", "declare -a a=([0]=\"6\" [1]=\"2\")\n"},
		{"b=; b[1]=2; declare -p b\n", "declare -a b=([0]=\"\" [1]=\"2\")\n"},
		{"c=6; c[-1]=x; declare -p c\n", "declare -a c=([0]=\"x\")\n"},
		{"d=6; d[0]=7; declare -p d\n", "declare -a d=([0]=\"7\")\n"},
		{"e=6; : ${e[2]:=z}; declare -p e\n", "declare -a e=([0]=\"6\" [2]=\"z\")\n"},
		{"f=6; f[3]=$(echo q); declare -p f\n", "declare -a f=([0]=\"6\" [3]=\"q\")\n"},
		{"export g=6; g[1]=2; declare -p g\n", "declare -ax g=([0]=\"6\" [1]=\"2\")\n"},
		{"h=6; h[1]=2; echo \"${h[@]} $h ${#h[@]}\"\n", "6 2 6 2\n"},
	} {
		t.Run(test.script, func(t *testing.T) {
			if stdout, status := runScriptCapturing(test.script); stdout != test.want || status != 0 {
				t.Errorf("got %q/%d, want %q/0, as bash answers", stdout, status, test.want)
			}
		})
	}
}
