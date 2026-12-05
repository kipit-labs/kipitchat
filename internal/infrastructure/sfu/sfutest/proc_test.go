package sfutest

import (
	"os"
	"testing"
)

func TestProc(t *testing.T) {
	if _, err := os.Stat("/proc/self/status"); err != nil {
		t.Skip("no /proc")
	}
	if rss, err := RSS(os.Getpid()); err != nil || rss < 1<<20 {
		t.Errorf("RSS = %v, %v", rss, err)
	}
	if _, err := CPUTime(os.Getpid()); err != nil {
		t.Error(err)
	}
	if _, err := RSS(-1); err == nil {
		t.Error("RSS of no process")
	}
	if _, err := CPUTime(-1); err == nil {
		t.Error("CPU time of no process")
	}
}
