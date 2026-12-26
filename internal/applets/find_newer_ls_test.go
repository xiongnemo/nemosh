package applets_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// GNU's -newerXY, -anewer and -cnewer, which busybox's find has not: each answer is GNU findutils'
// find's, Git for Windows', on the same files. -newermt reads a date as date -d does; c and B are
// the creation time, as Windows keeps no change time. All were `unrecognized`.
func TestFind_newerThanATimeOrAFile(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"old": "", "new": ""})
	old := time.Date(2024, 3, 5, 10, 20, 30, 0, time.Local)
	if err := os.Chtimes(filepath.Join(dir, "old"), old, old); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{".", "-type", "f", "-newermt", "2025-01-01"}, "./new"},
		{[]string{".", "-type", "f", "-newermt", "2024-03-05 10:20:29"}, "./new|./old"},
		{[]string{".", "-type", "f", "-newermt", "2024-03-05 10:20:30"}, "./new"},
		{[]string{".", "-type", "f", "-newermm", "old"}, "./new"},
		{[]string{".", "-type", "f", "-newer", "old"}, "./new"},
		{[]string{".", "-type", "f", "-newerBt", "2000-01-01"}, "./new|./old"},
		{[]string{".", "-type", "f", "-newerct", "yesterday"}, "./new|./old"},
		{[]string{".", "-type", "f", "-anewer", "old"}, "./new"},
		{[]string{".", "-type", "f", "-cnewer", "old"}, "./new|./old"},
		{[]string{".", "-type", "f", "-newermc", "new"}, ""},
	} {
		if got := findLines(t, dir, test.args...); strings.Join(got, "|") != test.want {
			t.Errorf("find %q = %v; want %q", test.args, got, test.want)
		}
	}
	for _, test := range []struct{ args []string }{{[]string{".", "-newertm", "old"}}, {[]string{".", "-newerXm", "old"}}} {
		if _, _, err := runFind(t, dir, test.args...); err == nil || !strings.Contains(err.Error(), "unrecognized: "+test.args[1]) {
			t.Errorf("find %q: %v", test.args, err)
		}
	}
	if _, _, err := runFind(t, dir, ".", "-newermt", "garbage"); err == nil ||
		err.Error() != "I cannot figure out how to interpret 'garbage' as a date or time" {
		t.Errorf("find -newermt garbage: %v", err)
	}
}

// -ls is GNU's `ls -dils` of each entry, columns GNU's widths at least: the same fields -printf
// gives, laid out as GNU's listfile lays them, a modification more than six months back showing
// its year. It was `unrecognized`.
func TestFind_listsAsLsDoes(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"old": "hello"})
	old := time.Date(2024, 3, 5, 10, 20, 30, 0, time.Local)
	if err := os.Chtimes(filepath.Join(dir, "old"), old, old); err != nil {
		t.Fatal(err)
	}
	fields, _, err := runFind(t, dir, "old", "-printf", `%i|%k|%M|%n|%u|%g|%s`)
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Split(fields, "|")
	want := fmt.Sprintf("%9s %6s %s %3s %-8s %-8s %8s Mar  5  2024 old\n", f[0], f[1], f[2], f[3], f[4], f[5], f[6])
	if got, stderr, err := runFind(t, dir, "old", "-ls"); err != nil || got != want {
		t.Errorf("find -ls = %q, %q, %v; want %q", got, stderr, err, want)
	}
	if got, _, _ := runFind(t, dir, ".", "-type", "d", "-ls"); !regexp.MustCompile(` [A-Z][a-z]{2} [ 1-3]\d \d\d:\d\d \.\n$`).MatchString(got) {
		t.Errorf("a directory made now lists as %q, without its time of day", got)
	}
}
