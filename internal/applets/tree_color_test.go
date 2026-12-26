package applets_test

import "testing"

// tree -C colours a name as LS_COLORS has it, or by tree's own list with none set, and what is not a
// terminal gets none without it.
func TestTree_colours(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"d/a.txt": "x", "d/sub/run.exe": "x"})
	for _, test := range []struct {
		colors string
		args   []string
		want   string
	}{
		{"", []string{"-C"}, "\x1b[01;34md\x1b[0m\n├── a.txt\n└── \x1b[01;34msub\x1b[0m\n    └── \x1b[01;32mrun.exe\x1b[0m\n"},
		{"di=35:*.txt=33", []string{"-C"}, "\x1b[35md\x1b[0m\n├── \x1b[33ma.txt\x1b[0m\n└── \x1b[35msub\x1b[0m\n    └── run.exe\n"},
		{"di=35", []string{"-Cf"}, "\x1b[35md\x1b[0m\n├── d/a.txt\n└── \x1b[35md/sub\x1b[0m\n    └── d/sub/run.exe\n"},
		{"di=35", nil, "d\n├── a.txt\n└── sub\n    └── run.exe\n"},
		{"di=35", []string{"-C", "-n"}, "d\n├── a.txt\n└── sub\n    └── run.exe\n"},
	} {
		view := permuteTestView{cwd: dir, env: map[string]string{"LS_COLORS": test.colors}}
		stdout, _, err := runPermuted(t, view, "", append(append([]string{"tree"}, test.args...), "--noreport", "d")...)
		if err != nil || stdout != test.want {
			t.Errorf("tree %q with LS_COLORS=%q: %q, %v; want %q", test.args, test.colors, stdout, err, test.want)
		}
	}
}
