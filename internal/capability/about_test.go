package capability_test

import (
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/capability"
)

// What is said beside an option in a completion is what the option does: a long one that is `the same as -a`
// is said as -a is, since `the same as -a` beside --all in a list of them says nothing.
func TestAboutOption_saysWhatAnOptionDoes(t *testing.T) {
	for _, test := range []struct{ name, option, same string }{
		{"ls", "--all", "-a"}, {"gzip", "--keep", "-k"}, {"tar", "--extract", "-x"}, {"grep", "--ignore-case", "-i"}, {"rm", "--force", "-f"},
	} {
		long, short := capability.AboutOption(test.name, test.option), capability.AboutOption(test.name, test.same)
		if long == "" || long != short {
			t.Errorf("%s %s is %q and %s %q", test.name, test.option, long, test.same, short)
		}
	}
	for _, name := range capability.Names() {
		if about := capability.About(name); strings.HasSuffix(about, ".") {
			t.Errorf("%s is %q, with a full stop", name, about)
		}
		for _, option := range capability.Options(name) {
			about := capability.AboutOption(name, option)
			other, same := strings.CutPrefix(strings.TrimPrefix(about, "the same "), "as ")
			if row, _ := capability.Lookup(name); about == "" && !row.Builtin {
				t.Errorf("nothing is said of %s %s", name, option)
			}
			if same && capability.AboutOption(name, other) != "" {
				t.Errorf("%s %s says only %q", name, option, about)
			}
		}
	}
	if about := capability.About("no-such-command") + capability.AboutOption("no-such-command", "-a") + capability.AboutOption("ls", "--no-such"); about != "" {
		t.Errorf("what is not there is %q", about)
	}
	if about := capability.About("cd"); about == "" {
		t.Error("nothing is said of the builtin cd")
	}
}
