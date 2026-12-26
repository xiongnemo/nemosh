package markdown

import (
	"html"
	"strings"
	"testing"
)

// HTML gives two names characters longer than the reference that names them, and Go's html
// package left both out, as wider than their names; CommonMark takes HTML's list, both included.
func TestEntities_widerThanTheirNames(t *testing.T) {
	for source, want := range map[string][]rune{
		"&nLt;": {0x226A, 0x20D2},
		"&nGt;": {0x226B, 0x20D2},
	} {
		if got := gfmHTML(source); got != "<p>"+string(want)+"</p>\n" {
			t.Errorf("%s renders as %q, want %q", source, got, string(want))
		}
	}
}

// The table is HTML's 2125 names that end with a semicolon, in the order entityNamed searches,
// and each found by it. Go's html package, which decoded them before, has 2123 of them, lacking
// &nLt; and &nGt;: every other name here decoding through it to the same characters, with
// nothing of the reference left over, is every one of its 2123, so the table lacks none.
func TestEntityTable_isHTMLs(t *testing.T) {
	records := strings.Split(strings.TrimSuffix(entityTable, string([]byte{entityEnd})), string([]byte{entityEnd}))
	if len(records) != 2125 {
		t.Fatalf("%d names, and HTML has 2125 that end with a semicolon", len(records))
	}
	previous := ""
	for _, record := range records {
		name, value, found := strings.Cut(record, ";")
		if !found || name <= previous {
			t.Fatalf("%q follows %q", record, previous)
		}
		previous = name
		if got, found := entityNamed(name); !found || got != value {
			t.Errorf("entityNamed(%q) = %q, %v; the table says %q", name, got, found, value)
		}
		if name == "nLt" || name == "nGt" {
			continue
		}
		if decoded := html.UnescapeString("&" + name + ";"); decoded != value {
			t.Errorf("&%s; is %q in the table and %q to html", name, value, decoded)
		}
	}
}

// A name HTML gives only without its semicolon, or not at all, is none, wherever in the table it
// would fall; and so is a name a longer one begins with, which html.UnescapeString read as it.
func TestEntityNamed_findsOnlyWholeNames(t *testing.T) {
	for _, name := range []string{"", "A", "AEli", "AEligx", "zwnjj", "zz", "notit", "su", "sup0", "amp;"} {
		if value, found := entityNamed(name); found {
			t.Errorf("entityNamed(%q) = %q", name, value)
		}
	}
	for source, want := range map[string]string{
		"&notit;":           "<p>&amp;notit;</p>\n",
		"&notin;":           "<p>" + string(rune(0x2209)) + "</p>\n",
		"&sup;&sup1;&sup2;": "<p>" + string([]rune{0x2283, 0xB9, 0xB2}) + "</p>\n",
		"&semi;&NewLine;":   "<p>;\n</p>\n",
	} {
		if got := gfmHTML(source); got != want {
			t.Errorf("%s renders as %q, want %q", source, got, want)
		}
	}
}
