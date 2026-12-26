package runtime

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// runMake runs script in a directory of its own holding files, with no make on PATH unless the
// script puts one there, so `make` is the applet.
func runMake(t *testing.T, files map[string]string, script string) (string, string) {
	t.Helper()
	directory := t.TempDir()
	for name, text := range files {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(directory)
	t.Setenv("PATH", "")
	for _, name := range []string{"MAKEFLAGS", "MAKE", "CC", "CFLAGS", "CURDIR", "PDPMAKE_POSIXLY_CORRECT", "PDPMAKE_PRAGMAS"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	var stdout, stderr bytes.Buffer
	rt := New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stderr})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	rt.RunScript(ctx, script)
	return stdout.String(), stderr.String()
}

type makeCase struct {
	name, makefile, args string
	stdout, stderr       string
}

func checkMake(t *testing.T, files map[string]string, tests []makeCase) {
	t.Helper()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			all := map[string]string{"f": test.makefile}
			for name, text := range files {
				all[name] = text
			}
			stdout, stderr := runMake(t, all, "make -f f "+test.args+"; echo st=$?")
			if stdout != test.stdout || stderr != test.stderr {
				t.Errorf("make %s\n%s\nprinted\n%s\nwant\n%s\nand said\n%s\nwant\n%s", test.args, test.makefile, stdout, test.stdout, stderr, test.stderr)
			}
		})
	}
}

// make is busybox-w32's, which is pdpmake (miscutils/make.c). Every line here was measured with
// busybox-w32 FRP-6075.
func TestMake_buildsAsBusyboxDoes(t *testing.T) {
	rules := "x:\n\tfalse\n\techo after\ny:\n\t-exit 3\n\techo on\nz: x\n\techo z\nw: y\n\t@exit 4\n"
	checkMake(t, map[string]string{"s.c": "", "m1.c": "", "a.p": ""}, []makeCase{
		{"stops at a failure", rules, "x", "false\nst=2\n", "make: (f:2): failed to build 'x' exit 1\n"},
		{"-i goes on", rules, "-i x", "false\necho after\nafter\nst=0\n", ""},
		{"a dash goes on", rules, "y", "exit 3\necho on\non\nst=0\n", ""},
		{"-k makes the rest", rules, "-k z y", "false\nexit 3\necho on\non\nst=1\n", "make: (f:2): failed to build 'x' exit 1\nmake: 'z' not built due to errors\n"},
		{"the status of the command", rules, "w", "exit 3\necho on\non\nst=2\n", "make: (f:10): failed to build 'w' exit 4\n"},
		{"-s", rules, "-s y", "on\nst=0\n", ""},
		{"-j is taken", rules, "-j 4 y", "exit 3\necho on\non\nst=0\n", ""},
		{"an inference rule", "all: s.o\n\t@echo linked $^\n.c.o:\n\t@echo cc $< to $@ stem $*; touch $@\n", "", "cc s.c to s.o stem s\nlinked s.o\nst=0\n", ""},
		{"the built-in rule", "all: s.o\n", "-n CC=mycc", "mycc -O1 -c s.c\nst=0\n", ""},
		{"-r has none", "all: s.o\n", "-r", "st=2\n", "make: don't know how to make s.o\n"},
		{"inference rules chain", "all: a.r\n.SUFFIXES: .p .q .r\n.p.q:\n\t@echo pq $< $@; cp $< $@\n.q.r:\n\t@echo qr $< $@; cp $< $@\n", "", "pq a.p a.q\nqr a.q a.r\nst=0\n", ""},
		{"an archive member", "all: x.a(m1.o)\n\t@echo '$^'\n.c.a:\n\t@echo ar $< into $@ member $% stem $*\n", "", "ar m1.c into x.a member m1.o stem m1\nx.a(m1.o)\nst=0\n", ""},
		{"a wildcard", "all: *.c none*.z\n\t@echo $^\nnone*.z:\n\t@echo star $@\n", "", "star none*.z\nm1.c s.c none*.z\nst=0\n", ""},
		{"double colons", ".PHONY: a\na:\n\t@echo phony\nd1::\n\t@echo one\nd1::\n\t@echo two\n", "a d1", "phony\none\ntwo\nst=0\n", ""},
		{"both kinds of colon", "all: one\none:: ; @echo o1\none: ; @echo o3\n", "", "st=2\n", "make: (f:3): inconsistent rules for target one\n"},
		{"a rule twice", "all: ; @echo first\nall: ; @echo second\n", "", "make: (f:2): overriding rule for target all\nmake: (f:1): previous rule for target all\nsecond\nst=0\n", ""},
		{".DEFAULT", ".DEFAULT:\n\t@echo default $@ $<\nall: what\n", "", "default what what\nst=0\n", ""},
		{".SILENT and .IGNORE", ".SILENT:\n.IGNORE:\nall:\n\tfalse\n\techo on\n", "", "on\nst=0\n", ""},
		{"a circle", "a: b\nb: a\n", "", "st=2\n", "make: circular dependency for a\n"},
		{"no way to make it", rules, "nosuch", "st=2\n", "make: don't know how to make nosuch\n"},
		{"nothing to do", "all:\n", "", "make: nothing to be done for all\nst=0\n", ""},
		{"no targets", "X=1\n", "", "st=2\n", "make: no targets defined\n"},
		{"-t", "new: s.c\n\techo no\n", "-t new; test -f new", "touch new\nst=0\n", ""},
		{"-q", "all:\n\t@exit 7\n", "-q", "st=1\n", ""},
		{"no separator", "nocolon\n", "", "st=2\n", "make: (f:1): expected separator\n"},
		{"a command first", "\techo x\n", "", "st=2\n", "make: (f:1): command not allowed here\n"},
		{".POSIX", ".POSIX:\nall:\n\t@echo posix; false; echo no\n", "", "posix\nst=2\n", "make: (f:3): failed to build 'all' exit 1\n"},
		{".POSIX has no :=", ".POSIX:\nA:=1\nall:\n\t@echo\n", "", "st=2\n", "make: (f:2): invalid macro name 'A:'\n"},
	})
}

func TestMake_readsMacrosAsBusyboxDoes(t *testing.T) {
	macros := "A=1\nB:=$(A)2\nA=3\nC?=c\nC?=d\nD=x\nD+=y\nE!=echo hi; echo there\nF=a.c b.c d/e.c\nall:\n" +
		"\t@echo A=$(A) B=$B C=$(C) D=${D} E=$(E) F=$(F:.c=.o) G=$(F:%.c=o/%.o)\n\t@echo $(@D) $(@F) $(MAKE)\n"
	conditions := "ifdef A\nX=yes\nelse\nX=no\nendif\nifeq ($(A),2)\nY=two\nelse ifeq \"$(A)\" \"3\"\nY=three\nelse\nY=other\nendif\nall:\n\t@echo $(X) $(Y)\n"
	checkMake(t, map[string]string{"inc": "V=inc\n"}, []makeCase{
		{"every assignment", macros, "", "A=3 B=12 C=c D=x y E=hi there F=a.o b.o d/e.o G=o/a.o o/b.o o/d/e.o\n. all make\nst=0\n", ""},
		{"the command line's win", macros, "A=9 all C=q", "A=9 B=92 C=q D=x y E=hi there F=a.o b.o d/e.o G=o/a.o o/b.o o/d/e.o\n. all make\nst=0\n", ""},
		{"immediate and delayed", "A=a\nB=$A$(A)$$\nC::=$(B)\nD:::=$(B)$$x\nA=z\nall:\n\t@echo '$(C) $(D) $(B)'\n", "", "aa$ aa$ zz$\nst=0\n", ""},
		{"ifdef without", conditions, "", "no other\nst=0\n", ""},
		{"ifeq", conditions, "A=2", "yes two\nst=0\n", ""},
		{"else ifeq", conditions, "A=3", "yes three\nst=0\n", ""},
		// busybox's reads the lines after a false `else ifeq`.
		{"else ifeq that is false", "X=a\nifeq (1,2)\nX+=b\nelse ifeq (1,3)\nX+=c\nendif\nifdef NONE\nifdef X\nX+=d\nendif\nelse\nX+=e\nendif\nall:\n\t@echo $(X)\n", "", "a e\nst=0\n", ""},
		{"an unfinished ifdef", "ifdef X\nall:\n\t@echo\n", "", "st=2\n", "make: (f:3): invalid conditional\n"},
		{"else alone", "else\n", "", "st=2\n", "make: (f:1): unexpected else\n"},
		{"include", "include inc\n-include none\nall: ; @echo $(V)\n", "", "inc\nst=0\n", ""},
		{"include of nothing", "include none\nall:\n", "", "st=2\n", "make: (f:1): can't open include file 'none'\n"},
		{"a macro of itself", "A=$(A)b\nall:\n\t@echo $(A)\n", "", "st=2\n", "make: (f:3): recursive macro A\n"},
		{"an open bracket", "all:\n\t@echo $(A\n", "", "st=2\n", "make: (f:2): unterminated variable '$(A'\n"},
		{"MAKEFLAGS goes down", "all:\n\t@$(MAKE) -f f inner X=1\ninner:\n\t@echo inner $(X) [$(MAKEFLAGS)]\n", "-k Y=2", "inner 1 [-k X=1 Y=2]\nst=0\n", ""},
		{"escaped newlines and #", "all:\n\t@echo a\\\n\t  b\n\t@echo \"q # h\" $(X)\nX=v# comment\n", "", "a b\nq # h v\nst=0\n", ""},
	})

	// The environment is read, and -e puts it over the makefile; the command line's macros go
	// into the environment of what is run, and MAKEFLAGS is read back, its blanks escaped.
	stdout, stderr := runMake(t, map[string]string{
		"f": "A=file\nall:\n\t@echo $(A) $(B) $$C \"$(MAKEFLAGS)|$(Q)\"\n",
	}, "export A=env B=env\nmake -f f C=line\nmake -e -f f\nMAKEFLAGS='-k Q=a\\ b' make -f f\n")
	if want := "file env line C=line|\nenv env -e|\nfile env -k Q=a\\ b|a b\n"; stdout != want || stderr != "" {
		t.Errorf("the environment:\n%s\nwant\n%s\nand said %q", stdout, want, stderr)
	}
}

// Making only what is out of date, by the files' times, and the makefile found by its name.
func TestMake_makesOnlyWhatIsOutOfDate(t *testing.T) {
	stdout, stderr := runMake(t, map[string]string{
		"Makefile":     "all: a b\n\t@echo all $@ $< $^ $+ $? $*\na:\n\techo making $@ > $@\nb: a\n\tcp $< $@\n",
		"sub/makefile": "all:\n\t@pwd | sed 's:.*/::'; echo $(notset)in sub > made\n",
	}, "make\nmake\nmake b\nrm b; make -n b\nmake -q b; echo q=$?\nmake -C sub; cat sub/made\nprintf 'x:\\n\\t@echo from stdin\\n' | make -f -\n")
	want := "echo making a > a\ncp a b\nall all a a b a b a b\n" +
		"all all a a b a b a b\nmake: 'b' is up to date\ncp a b\ncp a b\nq=1\nsub\nin sub\nfrom stdin\n"
	if stdout != want || stderr != "" {
		t.Errorf("printed\n%s\nwant\n%s\nand said %q", stdout, want, stderr)
	}
	if _, stderr := runMake(t, nil, "make"); stderr != "make: no makefile found\n" {
		t.Errorf("with no makefile it said %q", stderr)
	}
}

// What is GNU make's alone is refused by name. busybox's expands $(wildcard *.c) as a macro of
// that name, which is nothing, and makes `%.o: %.c` a file called %.o.
func TestMake_refusesGNUsOwn(t *testing.T) {
	checkMake(t, map[string]string{"s.c": ""}, []makeCase{
		{"a function", "all:\n\t@echo $(wildcard *.c)done\n", "", "st=2\n", "make: (f:2): $(wildcard) is a function of GNU make's, which this make has not\n"},
		{"shell", "V := $(shell echo a:b)\nall:\n\t@echo $(V)\n", "", "st=2\n", "make: (f:1): $(shell) is a function of GNU make's, which this make has not: V != COMMAND runs one\n"},
		{"a pattern rule", "%.o: %.c\n\t@echo $@\nall: s.o\n", "", "st=2\n", "make: (f:1): the pattern rule for '%.o' is GNU make's, which this make has not: a suffix rule, .c.o, is POSIX's\n"},
		{"a space after ifeq's comma", "A=2\nifeq ($(A), 2)\nX=two\nendif\nall:\n\t@echo [$(X)]\n", "", "[two]\nst=0\n", ""},
	})
}

// A make on PATH is run rather than the applet: it is GNU's, almost always, and so are most
// makefiles. busybox's other name for its own, pdpmake, is always the applet, and calls itself
// that for $(MAKE).
func TestMake_leavesTheNameToAMakeOnPath(t *testing.T) {
	stdout, stderr := runMake(t, map[string]string{
		"bin/make.bat": "@echo PATH's make %*\r\n",
		"f":            "all:\n\t@echo applet $(MAKE)\n",
	}, "make -f f\nPATH=$PWD/bin\nmake -f f\nenv make -f f\npdpmake -f f\ncommand -v pdpmake\n")
	want := "applet make\nPATH's make -f f\r\nPATH's make -f f\r\napplet pdpmake\npdpmake\n"
	if stdout != want || stderr != "" {
		t.Errorf("printed\n%q\nwant\n%q\nand said %q", stdout, want, stderr)
	}
}

// A target whose command is stopped is half written, and newer than all it is made from, so it is
// taken away; one .PRECIOUS names, and one the command had not touched, is left.
func TestMake_removesWhatAStoppedCommandLeft(t *testing.T) {
	for _, test := range []struct {
		name, makefile string
		kept           bool
	}{
		{"half written", "out: src\n\techo half > out; echo > started; sleep 60\n", false},
		{"precious", ".PRECIOUS: out\nout: src\n\techo half > out; echo > started; sleep 60\n", true},
		{"not touched", "out: src\n\techo > started; sleep 60\n", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			old := time.Now().Add(-time.Hour)
			for name, text := range map[string]string{"f": test.makefile, "src": "", "out": "before\n"} {
				path := filepath.Join(directory, name)
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				if name == "out" {
					if err := os.Chtimes(path, old, old); err != nil {
						t.Fatal(err)
					}
				}
			}
			t.Chdir(directory)
			t.Setenv("PATH", "")
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			go func() {
				for ctx.Err() == nil {
					if _, err := os.Stat(filepath.Join(directory, "started")); err == nil {
						cancel()
					}
					time.Sleep(10 * time.Millisecond)
				}
			}()
			var stdout, stderr bytes.Buffer
			New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stderr}).RunScript(ctx, "make -f f")
			if _, err := os.Stat("started"); err != nil {
				t.Fatalf("the command never ran: %q, %q", stdout.String(), stderr.String())
			}
			if _, err := os.Stat("out"); (err == nil) != test.kept {
				t.Errorf("out is there: %v, want %v; it said %q", err == nil, test.kept, stderr.String())
			}
		})
	}
}
