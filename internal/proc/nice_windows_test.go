package proc

import (
	"errors"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// A process given a nice value has the class it stands for, and says what it had and what it has.
func TestSetNice_movesAProcess(t *testing.T) {
	program := exec.Command("ping", "-n", "30", "127.0.0.1")
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = program.Process.Kill(); _ = program.Wait() }()
	pid, before := program.Process.Pid, 0
	for _, test := range []struct {
		nice     int
		relative bool
		want     int
	}{{5, false, 8}, {19, false, 16}, {-8, true, 8}, {0, false, 0}, {-5, false, -8}, {100, false, 16}} {
		had, has, err := SetNice(pid, test.nice, test.relative)
		if err != nil || had != before && before != 0 || has != test.want {
			t.Fatalf("SetNice(%d, %v): %d, %d, %v; want %d", test.nice, test.relative, had, has, err, test.want)
		}
		before = has
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)
	if class, err := windows.GetPriorityClass(handle); err != nil || class != windows.IDLE_PRIORITY_CLASS {
		t.Errorf("its class is %#x, %v", class, err)
	}
	for _, pid := range []int{0, -1, 0x7ffffff0} {
		if _, _, err := SetNice(pid, 5, false); !errors.Is(err, ErrNoSuchProcess) {
			t.Errorf("SetNice of %d: %v", pid, err)
		}
	}
}

// Each value's class, and the class of each base priority, are the same nice value.
func TestNice_roundTrips(t *testing.T) {
	for nice, want := range map[int]int{-20: -20, -19: -16, -13: -16, -12: -8, -5: -8, -4: 0, 0: 0, 3: 0, 4: 8, 10: 8, 11: 8, 12: 16, 19: 16, 40: 16} {
		if got := niceOf(PriorityClass(nice)); got != want {
			t.Errorf("nice %d reads back as %d, want %d", nice, got, want)
		}
	}
	for base, want := range map[int]int{4: 16, 6: 8, 8: 0, 10: -8, 13: -16, 24: -20} {
		if got := NiceOfBase(base); got != want {
			t.Errorf("base %d is nice %d, want %d", base, got, want)
		}
	}
}
