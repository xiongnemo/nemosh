package runtime

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// A job whose output goes elsewhere does not hold the shell's own: `x=$(sh -c 'server >log 2>&1 &')`,
// a CI step or `ssh host 'server >log 2>&1 &'` reads the shell's stdout to its end, which came only
// when the job ended. Both references' jobs are the forked shell with its descriptors replaced.
func TestProcessJobs_leaveAPipeTheyDoNotWriteTo(t *testing.T) {
	for name, job := range map[string]string{
		"a simple command": `waits >/dev/null 2>&1 &`,
		"a subshell":       `(waits) >/dev/null 2>&1 &`,
		"a brace group":    `{ waits; } >"$d/log" 2>&1 &`,
		"a loop":           `while waits; do break; done &>/dev/null &`,
		"closed":           `waits >&- 2>&- &`,
	} {
		t.Run(name, func(t *testing.T) {
			directory := filepath.ToSlash(t.TempDir())
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			rt := New(applets.DefaultRegistry, Streams{Stdout: writer, Stderr: writer})
			rt.env.Set("NEMOSH_JOBS", "process")
			script := "d='" + directory + "'\nwaits() { until [ -e \"$d/go\" ]; do sleep 0.02; done; : >\"$d/done\"; }\n" + job + "\necho hi\n"
			if status := rt.RunScript(context.Background(), script); status != 0 {
				t.Errorf("the script's status is %d", status)
			}
			writer.Close()
			read := make(chan string, 1)
			go func() {
				data, _ := io.ReadAll(reader)
				read <- string(data)
			}()
			select {
			case text := <-read:
				if text != "hi\n" {
					t.Errorf("the pipe held %q", text)
				}
			case <-time.After(15 * time.Second):
				t.Error("the job holds the shell's stdout")
			}
			// And it runs on, to its end.
			if _, err := os.Stat(directory + "/done"); err == nil {
				t.Error("the job had ended")
			}
			if err := os.WriteFile(directory+"/go", nil, 0o600); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				if _, err := os.Stat(directory + "/done"); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the job did not run to its end")
				}
			}
			rt.RunScript(context.Background(), "wait\n")
		})
	}
}

// What a job writes to the shell's streams still arrives, and what is not redirected stays: only a
// command that is the whole of the job gives them up.
func TestProcessJobs_keepWhatTheyWriteTo(t *testing.T) {
	directory := filepath.ToSlash(t.TempDir())
	for script, want := range map[string]string{
		"{ echo a >/dev/null; echo b; } &\nwait\n":                             "b\n",
		"echo c >/dev/null && echo d &\nwait\n":                                "d\n",
		"{ echo e >&2; echo f; } 2>/dev/null &\nwait\n":                        "f\n",
		"{ echo g; echo h >&2; } >'" + directory + "/g' &\nwait\n":             "h\n",
		"echo $(echo i 2>/dev/null; echo j) 2>/dev/null &\nwait\n":             "i j\n",
		"x=k; f() { echo $x >/dev/null; echo l; }; f 2>/dev/null &\nwait\n":    "l\n",
		"echo m >/no/such/directory/f & wait $!; echo $?\n":                    "nemosh: line 2: cannot create /no/such/directory/f: nonexistent directory\n1\n",
		"{ trap 'echo bye' EXIT; echo n; } 2>/dev/null &\nwait\n":              "n\nbye\n",
		"alias two='echo o >/dev/null; echo p'\ntwo 2>/dev/null &\nwait\n":     "p\n",
		"{ echo q | { read x; echo $x >/dev/null; echo r; }; } 2>&1 &\nwait\n": "r\n",
	} {
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		rt := New(applets.DefaultRegistry, Streams{Stdout: writer, Stderr: writer})
		rt.env.Set("NEMOSH_JOBS", "process")
		rt.RunScript(context.Background(), "shopt -s expand_aliases 2>/dev/null\n"+script)
		writer.Close()
		data, _ := io.ReadAll(reader)
		reader.Close()
		if got := string(data); got != want {
			t.Errorf("%q wrote %q, want %q", script, got, want)
		}
	}
}
