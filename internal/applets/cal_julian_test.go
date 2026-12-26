package applets_test

import (
	"strings"
	"testing"
)

// cal -j numbers the days from 1 January, laid out as busybox-w32 lays them, whose answers these are,
// but for September 1752: the eleven days left out of it are not counted, as busybox's source says of
// its own that they should not be.
func TestCal_julian(t *testing.T) {
	blank := strings.Repeat(" ", 28) + "\n"
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-j", "2", "2026"}, "       February 2026\n Su  Mo  Tu  We  Th  Fr  Sa\n 32  33  34  35  36  37  38\n" +
			" 39  40  41  42  43  44  45\n 46  47  48  49  50  51  52\n 53  54  55  56  57  58  59\n" + blank + blank},
		{[]string{"-jm", "12", "2024"}, "       December 2024\n Mo  Tu  We  Th  Fr  Sa  Su\n                        336\n" +
			"337 338 339 340 341 342 343\n344 345 346 347 348 349 350\n351 352 353 354 355 356 357\n358 359 360 361 362 363 364\n365 366\n"},
		{[]string{"-j", "9", "1752"}, "      September 1752\n Su  Mo  Tu  We  Th  Fr  Sa\n        245 246 247 248 249\n" +
			"250 251 252 253 254 255 256\n257 258 259 260 261 262 263\n" + blank + blank + blank},
	} {
		stdout, _, err := runAppletWithInput(t, "", "cal", test.args...)
		if err != nil || stdout != test.want {
			t.Errorf("cal %q: %v\n%s\nwant\n%s", test.args, err, stdout, test.want)
		}
	}
	stdout, _, err := runAppletWithInput(t, "", "cal", "-j", "1752")
	if lines := strings.Split(strings.TrimRight(stdout, " \n"), "\n"); err != nil || !strings.HasSuffix(lines[len(lines)-1], "355") {
		t.Errorf("1752 ends %q, and it had 355 days", lines[len(lines)-1])
	}
	if !strings.Contains(stdout, "         November                     December") {
		t.Errorf("two months are not laid side by side:\n%s", stdout)
	}
}
