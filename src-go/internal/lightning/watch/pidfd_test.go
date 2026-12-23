package watch

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// TestW18ThePidfdSignalReachesOnlyThatProcess holds the real signaller: a signal reaches the
// process whose pid and start time it is given, never one whose start time differs (a reused
// pid), and a pid with no process is gone. Signal 0 checks without signalling.
func TestW18ThePidfdSignalReachesOnlyThatProcess(t *testing.T) {
	self := strconv.Itoa(os.Getpid())
	data, err := os.ReadFile("/proc/" + self + "/stat")
	if err != nil {
		t.Fatal(err)
	}
	line := string(data)
	fields := strings.Fields(line[strings.LastIndex(line, ")")+1:])
	started := fields[19]
	var s Pidfd
	if err := s.Signal(self, started, 0); err != nil {
		t.Fatalf("this process: %v", err)
	}
	if err := s.Signal(self, started+"1", 0); err == nil || !strings.Contains(err.Error(), "not the process") {
		t.Fatalf("another start time: %v", err)
	}
	if err := s.Signal("2147483646", started, syscall.SIGKILL); !gone(err) {
		t.Fatalf("no such process: %v", err)
	}
	if err := s.Signal("x", started, 0); err == nil {
		t.Fatal("a pid that is no number passed")
	}
}
