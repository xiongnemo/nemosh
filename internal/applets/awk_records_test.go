package applets

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// RS of more than one character is a regular expression, busybox's and gawk's: each answer is gawk's, and
// busybox's too but for the first, whose carriage returns busybox-w32 takes off before it looks. Only the
// first character of it was read, with nothing said.
func TestAwk_readsRecordsUpToARegularExpression(t *testing.T) {
	const show = `{printf "%d:<%s>", NR, $0}`
	for _, test := range []struct{ separator, input, want string }{
		{`\r\n`, "x\r\ny\r\n", "1:<x>2:<y>"},
		{`[0-9]+`, "a1b22c", "1:<a>2:<b>3:<c>"},
		{`[0-9]+`, "a1b22c\n", "1:<a>2:<b>3:<c\n>"},
		{`[0-9]+`, "a1b22c3", "1:<a>2:<b>3:<c>"},
		{`[0-9]+`, "1a1b", "1:<>2:<a>3:<b>"},
		{`\r?\n`, "x\ny\r\nz", "1:<x>2:<y>3:<z>"},
		{`\n\n+`, "a\n\n\nb\n\nc\n", "1:<a>2:<b>3:<c\n>"},
		{`END`, "oneENDtwoENDthree", "1:<one>2:<two>3:<three>"},
		{`&|=`, "k=v&k2=v2", "1:<k>2:<v>3:<k2>4:<v2>"},
		{`..`, "a..b.c", "1:<>2:<>3:<>"},
		{`|`, "a|b||c", "1:<a>2:<b>3:<>4:<c>"},
		{`.`, "a..b", "1:<a>2:<>3:<b>"},
		{`ab`, "", ""},
		{`ab`, "x", "1:<x>"},
		// What matches nothing separates nothing, where busybox reads empty records for ever.
		{`x*`, "aaxb", "1:<aa>2:<b>"},
		// A character of several bytes is one.
		{"\u3002", "a\u3002b\u3001c", "1:<a>2:<b\u3001c>"},
	} {
		for _, reader := range []io.Reader{strings.NewReader(test.input), iotest.OneByteReader(strings.NewReader(test.input))} {
			got, _, err := runAwkFrom(t, reader, "-v", "RS="+test.separator, show)
			if err != nil || got != test.want {
				t.Errorf("RS=%q over %q printed %q, %v; want %q", test.separator, test.input, got, err, test.want)
			}
		}
	}
}

func runAwkFrom(t *testing.T, input io.Reader, args ...string) (string, string, error) {
	t.Helper()
	applet, _ := DefaultRegistry.Lookup("awk")
	var stdout, stderr strings.Builder
	err := applet.Run(t.Context(), args, input, &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

// RS changed between records is for what is left of the input, whatever had been read of it, from a file and
// from getline alike; and one that is no regular expression is said.
func TestAwk_changesRSBetweenRecords(t *testing.T) {
	first, second := filepath.ToSlash(filepath.Join(t.TempDir(), "f")), filepath.ToSlash(filepath.Join(t.TempDir(), "g"))
	for name, text := range map[string]string{first: "a1b2", second: "c3d"} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		input string
		args  []string
		want  string
	}{
		{"l1\nl2\na1b2c\n", []string{`NR==2{RS="[0-9]"}{print NR":"$0}`}, "1:l1\n2:l2\n3:a\n4:b\n5:c\n\n"},
		{"l1x1l2x2l3\nend\n", []string{`BEGIN{RS="x[0-9]"} NR==1{RS="\n"}{print NR":"$0}`}, "1:l1\n2:l2x2l3\n3:end\n"},
		{"a12b\n\nc\nd\n\ne", []string{`BEGIN{RS="[0-9]+"} NR==1{RS=""}{print NR":"$1}`}, "1:a\n2:b\n3:c\n4:e\n"},
		{"", []string{`BEGIN{RS="[0-9]"; while((getline l < "` + first + `")>0) print "<" l ">"}`}, "<a>\n<b>\n"},
		{"", []string{"-v", "RS=[0-9]", `{print FNR":"$0}`, first, second}, "1:a\n2:b\n1:c\n2:d\n"},
	} {
		if got, _, err := runAwkFrom(t, strings.NewReader(test.input), test.args...); err != nil || got != test.want {
			t.Errorf("awk %q printed %q, %v; want %q", test.args, got, err, test.want)
		}
	}
	if _, stderr, err := runAwkFrom(t, strings.NewReader("abc"), "-v", "RS=[a", "{print}"); err == nil || !strings.Contains(stderr+err.Error(), "bad regular expression") {
		t.Errorf("RS=[a: %v, %q", err, stderr)
	}
}

// A long record is searched once over, not once for each block read of it.
func TestAwkRecords_aLongRecordIsNotSearchedOverAndOver(t *testing.T) {
	re, err := compileAwkRegex("##")
	if err != nil {
		t.Fatal(err)
	}
	records := newAwkRecords(strings.NewReader(strings.Repeat("x", 8<<20) + "##y"))
	began := time.Now()
	record, ok, err := records.readUntil(re)
	if err != nil || !ok || len(record) != 8<<20 {
		t.Fatalf("read %d, %v, %v", len(record), ok, err)
	}
	if took := time.Since(began); took > 20*time.Second {
		t.Errorf("8 MB took %v", took)
	}
	if record, ok, err = records.readUntil(re); record != "y" || !ok || err != nil {
		t.Errorf("then %q, %v, %v", record, ok, err)
	}
	broken := errors.New("the disk is gone")
	if _, _, err := newAwkRecords(iotest.ErrReader(broken)).readUntil(re); !errors.Is(err, broken) {
		t.Errorf("a read that failed was %v", err)
	}
}
