package applets_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// watchedOutput is what inotifyd has printed, read while it prints.
type watchedOutput struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (o *watchedOutput) Write(data []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.Write(data)
}

func (o *watchedOutput) waitFor(t *testing.T, want string) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		o.mu.Lock()
		found := strings.Contains(o.text.String(), want)
		o.mu.Unlock()
		if found {
			return
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	t.Fatalf("inotifyd did not print %q:\n%s", want, o.text.String())
}

// startInotifyd runs inotifyd in root and waits until it is watching: a file made in ready, which every
// caller watches, is seen.
func startInotifyd(t *testing.T, root string, args ...string) (*watchedOutput, chan error, context.CancelFunc) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "ready"), 0o755); err != nil {
		t.Fatal(err)
	}
	applet, ok := applets.DefaultRegistry.Lookup("inotifyd")
	if !ok {
		t.Fatal("inotifyd is not registered")
	}
	ctx, cancel := context.WithCancel(applets.WithProcessView(context.Background(), findTestProcessView{cwd: root}))
	t.Cleanup(cancel)
	output, ended := &watchedOutput{}, make(chan error, 1)
	go func() { ended <- applet.Run(ctx, append(args, "ready"), strings.NewReader(""), output, output) }()
	probe := filepath.Join(root, "ready", "probe")
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if err := os.WriteFile(probe, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		os.Remove(probe)
		output.mu.Lock()
		seen := strings.Contains(output.text.String(), "probe")
		output.mu.Unlock()
		if seen {
			return output, ended, cancel
		}
		select {
		case err := <-ended:
			t.Fatalf("inotifyd ended: %v (%s)", err, output.text.String())
		default:
		}
	}
	t.Fatal("inotifyd saw nothing")
	return nil, nil, nil
}

// inotifyd - DIR prints each change as busybox-w32's does, a MASK keeps some, a program is run with the
// three, and it ends when every directory is gone. There was no inotifyd.
func TestInotifyd_tellsTheChangesOfADirectory(t *testing.T) {
	root := writeSmallFixture(t, map[string]string{"dir/old": "a\n", "only/old": "a\n"})
	output, ended, _ := startInotifyd(t, root, "-", "dir", "only:n")
	at := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	steps := []struct {
		do   func() error
		want string
	}{
		{func() error { return os.WriteFile(at("dir/new"), []byte("1"), 0o600) }, "n\tdir\tnew\n"},
		{func() error { return os.WriteFile(at("dir/old"), []byte("22"), 0o600) }, "c\tdir\told\n"},
		{func() error { return os.Rename(at("dir/new"), at("dir/renamed")) }, "m\tdir\tnew\ny\tdir\trenamed\n"},
		{func() error { return os.Remove(at("dir/renamed")) }, "d\tdir\trenamed\n"},
		{func() error { return os.WriteFile(at("only/changed"), []byte("1"), 0o600) }, "n\tonly\tchanged\n"},
	}
	for _, step := range steps {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}
		output.waitFor(t, step.want)
	}
	for _, name := range []string{"dir", "only", "ready"} {
		if err := os.RemoveAll(at(name)); err != nil {
			t.Fatal(err)
		}
	}
	output.waitFor(t, "x\tdir\n")
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("inotifyd ended with %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("inotifyd did not end with every directory gone")
	}
	for _, unwanted := range []string{"c\tonly", "d\tonly", "x\tonly"} {
		if strings.Contains(output.text.String(), unwanted) {
			t.Errorf("a MASK of n let %q through", unwanted)
		}
	}
}

func TestInotifyd_runsAProgramAndEndsWhenTold(t *testing.T) {
	root := writeSmallFixture(t, map[string]string{"dir/old": "a\n"})
	output, ended, cancel := startInotifyd(t, root, "echo", "dir:n")
	if err := os.WriteFile(filepath.Join(root, "dir", "a b"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	output.waitFor(t, "n dir a b\n")
	cancel()
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Fatal("inotifyd did not end when cancelled")
	}
}

func TestInotifyd_refusesWhatItCannotWatch(t *testing.T) {
	root := writeSmallFixture(t, map[string]string{"dir/old": "a\n", "file": "x\n"})
	for args, want := range map[string]string{
		"- file": "file: not a directory", "- nodir": "nodir: not a directory", "- dir nodir": "nodir: not a directory", "- d:n": "d:n: not a directory",
		"- dir:nr": "'r' is no event Windows tells", "-": "a PROG and a DIR are needed", "": "a PROG and a DIR are needed", "-x - dir": "unknown option -- x",
	} {
		if _, stderr, err := runSmall(t, root, "", "inotifyd", strings.Fields(args)...); err == nil || !strings.Contains(err.Error()+stderr, want) {
			t.Errorf("inotifyd %s: %v (%s), want %s", args, err, stderr, want)
		}
	}
}
