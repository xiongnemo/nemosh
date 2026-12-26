package timezone

import (
	"testing"
	"time"
)

// What a TZ value makes of a winter's and a summer's moment: glibc's date, on Debian, for each.
func TestNamed_readsWhatGlibcReads(t *testing.T) {
	const layout = "2006-01-02 15:04:05 MST -0700"
	for _, test := range []struct{ value, winter, summer string }{
		{"UTC", "2023-11-14 22:13:20 UTC +0000", "2024-07-03 09:46:40 UTC +0000"},
		{"", "2023-11-14 22:13:20 UTC +0000", "2024-07-03 09:46:40 UTC +0000"},
		{"UTC0", "2023-11-14 22:13:20 UTC +0000", "2024-07-03 09:46:40 UTC +0000"},
		{"GMT", "2023-11-14 22:13:20 GMT +0000", "2024-07-03 09:46:40 GMT +0000"},
		{"EST5EDT", "2023-11-14 17:13:20 EST -0500", "2024-07-03 05:46:40 EDT -0400"},
		{"EST5", "2023-11-14 17:13:20 EST -0500", "2024-07-03 04:46:40 EST -0500"},
		{"CST-8", "2023-11-15 06:13:20 CST +0800", "2024-07-03 17:46:40 CST +0800"},
		{"<+0530>-5:30", "2023-11-15 03:43:20 +0530 +0530", "2024-07-03 15:16:40 +0530 +0530"},
		{"XYZ3:30", "2023-11-14 18:43:20 XYZ -0330", "2024-07-03 06:16:40 XYZ -0330"},
		{"EST5EDT,M3.2.0,M11.1.0", "2023-11-14 17:13:20 EST -0500", "2024-07-03 05:46:40 EDT -0400"},
		{"CET-1CEST,M3.5.0/2,M10.5.0/3", "2023-11-14 23:13:20 CET +0100", "2024-07-03 11:46:40 CEST +0200"},
		{"AEST-10AEDT,M10.1.0,M4.1.0/3", "2023-11-15 09:13:20 AEDT +1100", "2024-07-03 19:46:40 AEST +1000"},
		{"America/New_York", "2023-11-14 17:13:20 EST -0500", "2024-07-03 05:46:40 EDT -0400"},
		{"Asia/Tokyo", "2023-11-15 07:13:20 JST +0900", "2024-07-03 18:46:40 JST +0900"},
		{":Asia/Tokyo", "2023-11-15 07:13:20 JST +0900", "2024-07-03 18:46:40 JST +0900"},
		{"Europe/London", "2023-11-14 22:13:20 GMT +0000", "2024-07-03 10:46:40 BST +0100"},
		{"Asia/Kolkata", "2023-11-15 03:43:20 IST +0530", "2024-07-03 15:16:40 IST +0530"},
		{"Etc/GMT+5", "2023-11-14 17:13:20 -05 -0500", "2024-07-03 04:46:40 -05 -0500"},
		{"Nosuch/Place", "2023-11-14 22:13:20 Nosuch +0000", "2024-07-03 09:46:40 Nosuch +0000"},
		{"nonsense", "2023-11-14 22:13:20 nonsense +0000", "2024-07-03 09:46:40 nonsense +0000"},
	} {
		zone := Named(test.value)
		if got := time.Unix(1700000000, 0).In(zone).Format(layout); got != test.winter {
			t.Errorf("TZ=%q in winter: %s, want %s", test.value, got, test.winter)
		}
		if got := time.Unix(1720000000, 0).In(zone).Format(layout); got != test.summer {
			t.Errorf("TZ=%q in summer: %s, want %s", test.value, got, test.summer)
		}
	}
	// A zone's own history is there, not today's rule for every year: Moscow was at +4 in 2012.
	if got := time.Unix(1340000000, 0).In(Named("Europe/Moscow")).Format("MST -0700"); got != "MSK +0400" {
		t.Errorf("Moscow in 2012 is %s", got)
	}
}

func TestOf_isWindowsZoneWithoutTZ(t *testing.T) {
	if zone := Of(func(string) (string, bool) { return "", false }); zone != time.Local {
		t.Errorf("without TZ it is %v", zone)
	}
	if zone := Of(func(string) (string, bool) { return "Asia/Tokyo", true }); zone.String() != "Asia/Tokyo" {
		t.Errorf("with one it is %v", zone)
	}
}

// Every name in the table is a zone that loads.
func TestDatabase_isWhole(t *testing.T) {
	zones := database()
	if len(zones) < 590 {
		t.Fatalf("it has %d zones", len(zones))
	}
	for name, data := range zones {
		if _, err := time.LoadLocationFromTZData(name, data); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
