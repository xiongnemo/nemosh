package capability_test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/capability"
)

// Every letter an applet takes is declared, the other half of TestDeclaredOptionsAreAccepted: a
// letter the table leaves out is one --help does not name, Tab does not offer and the prompt
// draws as a mistake. grep's -A, -B, -C, -L, -e, -f and -G were left out, and all of sed's.
func TestAcceptedOptionsAreDeclared(t *testing.T) {
	// Those that read no options, or read a word that begins with a dash as something else first,
	// as TestUndeclaredOptionsAreRefused has them.
	readsNoOptions := map[string]bool{"[": true, "chmod": true, "dd": true, "echo": true, "expr": true, "false": true,
		"find": true, "nohup": true, "pipe_progress": true, "posixpath": true, "printenv": true, "printf": true,
		"pwd": true, "reset": true, "sleep": true, "sync": true, "test": true, "true": true, "ttysize": true,
		"winpath": true, "yes": true}
	// Refused by name in words of their own, which say why.
	refusedWithAReason := map[string]bool{"ps -l": true, "zgrep -r": true, "zgrep -R": true, "zegrep -r": true,
		"zegrep -R": true, "zfgrep -r": true, "zfgrep -R": true, "renice -g": true, "renice -u": true}
	root := t.TempDir()
	for _, name := range appletNames(t) {
		if readsNoOptions[name] || launchesSomething[name] {
			continue
		}
		command, _ := capability.Lookup(name)
		applet, _ := applets.DefaultRegistry.Lookup(name)
		for letter := 'A'; letter <= 'z'; letter++ {
			if letter > 'Z' && letter < 'a' || command.AcceptsShort(letter) || refusedWithAReason[name+" -"+string(letter)] {
				continue
			}
			// Beside the operand, not in it, so what an option wrongly taken writes is thrown away.
			directory, err := os.MkdirTemp(root, "")
			if err != nil {
				t.Fatal(err)
			}
			operand := directory + "/operand"
			if err := os.Mkdir(operand, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Chdir(directory)
			var stdout, stderr bytes.Buffer
			err = applet.Run(context.Background(), []string{"-" + string(letter), operand}, strings.NewReader(""), &stdout, &stderr)
			reported := stderr.String()
			if err != nil {
				reported += err.Error()
			}
			if !refusedTheOption(reported) {
				t.Errorf("%s takes -%c, which the table does not declare: %.80q", name, letter, reported)
			}
		}
	}
}
