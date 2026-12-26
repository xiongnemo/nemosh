package runtime

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// runExportFunctionScript runs script in bash mode, or as nemosh, in a shell whose environment
// is env.
func runExportFunctionScript(t *testing.T, bash bool, env []string, script string) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	rt := NewWithState(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stderr}, State{
		Cwd: WorkingDirectory(t.TempDir()), Env: NewEnvironment(env),
	})
	if bash {
		rt.EnterBashMode()
	}
	rt.RunScript(context.Background(), script)
	return stdout.String(), stderr.String()
}

// `export -f` is bash's exported function in bash mode: the function goes into the environment
// as BASH_FUNC_name%%, `() {` and its body, as bash passes one on, written from the definition
// as it is when a program starts, so one defined again is passed on as it is now. With no
// names it lists them, a name that is no function is said with status 1, and -n takes one back.
// busybox calls -f an illegal option and ends the script, which nemosh and sh keep. `xargs bash
// -c fn` and GNU parallel are what need it. Measured in bash 5.3, 2026-12-27.
func TestExport_bashModeExportsFunctions(t *testing.T) {
	script := "f() { echo old; }\nexport -f f\nf() { echo inf; }\nenv | grep -A2 '^BASH_FUNC'\nexport -f\n" +
		"export -f nosuch; echo \"st=$?\"\nexport -fn f; env | grep -c '^BASH_FUNC'\n" +
		"g() ( echo sub )\ndeclare -fx g; declare -F; env | grep -A2 '^BASH_FUNC'\ndeclare -f +x g; declare -F\n"
	stdout, stderr := runExportFunctionScript(t, true, nil, script)
	want := "BASH_FUNC_f%%=() { \n    echo inf\n}\n" +
		"f () \n{ \n    echo inf\n}\ndeclare -fx f\n" +
		"st=1\n0\n" +
		"declare -f f\ndeclare -fx g\nBASH_FUNC_g%%=() { \n( echo sub )\n}\n" +
		"declare -f f\ndeclare -f g\n"
	if stdout != want || !strings.Contains(stderr, "export: nosuch: not a function") {
		t.Errorf("bash mode:\n%s\nwant:\n%s\nstderr %q", stdout, want, stderr)
	}
	stdout, stderr = runExportFunctionScript(t, false, nil, "f() { :; }\nexport -f f\necho after\n")
	if stdout != "" || !strings.Contains(stderr, "export: illegal option -f") {
		t.Errorf("nemosh: stdout %q, stderr %q, want busybox's illegal option and the script ended", stdout, stderr)
	}
}

// A background job that is a process has the shell's exported functions still exported, so a
// bash it starts has them. They arrived unexported, and `(bash -c f) &` found no f.
func TestJobState_carriesTheExportAttribute(t *testing.T) {
	ctx := context.Background()
	original := New(applets.DefaultRegistry, Streams{Stdout: new(bytes.Buffer), Stderr: new(bytes.Buffer)})
	original.EnterBashMode()
	if status := original.RunScript(ctx, "f() { :; }\ng() { :; }\nexport -f f\n"); status != 0 {
		t.Fatalf("setup exited %d", status)
	}
	job, err := ParseScript("true\n")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeJobState(encodeJobState(original.captureJobState(job.program[0])))
	if err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	restored := New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: new(bytes.Buffer)})
	if _, err := restored.restoreJobState(ctx, decoded); err != nil {
		t.Fatalf("restore: %v", err)
	}
	restored.RunScript(ctx, "declare -F\n")
	if want := "declare -fx f\ndeclare -f g\n"; stdout.String() != want {
		t.Fatalf("the job has %q, want %q", stdout.String(), want)
	}
}

// A shell in bash mode takes the functions passed on to it, as bash does at its start: each
// BASH_FUNC_name%% that starts `() {` and reads as that one function and nothing more. One with
// a command after it, shellshock's shape, is said and left out, and runs nothing. A function
// taken is passed on as written from it, and what was not taken is passed on as it came, as
// bash passes both. As nemosh the environment is passed on as it came, and no function is made
// of it.
func TestExport_bashModeImportsFunctions(t *testing.T) {
	env := []string{"BASH_FUNC_g%%=() {  echo imported\n}", "BASH_FUNC_h%%=() { echo h; }; echo pwned", "BASH_FUNC_k%%=k() { echo k; }"}
	script := "g; declare -F; h; env | grep -c '^BASH_FUNC'; env | grep -A2 '^BASH_FUNC_g' | head -3\n"
	stdout, stderr := runExportFunctionScript(t, true, env, script)
	if want := "imported\ndeclare -fx g\n3\nBASH_FUNC_g%%=() { \n    echo imported\n}\n"; stdout != want || !strings.Contains(stderr, "error importing function definition for `h'") {
		t.Errorf("bash mode: stdout %q, stderr %q, want %q and h refused", stdout, stderr, want)
	}
	stdout, _ = runExportFunctionScript(t, false, env, "declare -F; g; env | grep -c '^BASH_FUNC'\n")
	if stdout != "3\n" {
		t.Errorf("nemosh: stdout %q, want no function and the three variables passed on", stdout)
	}
}
