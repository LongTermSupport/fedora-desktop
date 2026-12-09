package proc

import "testing"

// readStatus reads what the reaper needs from a /proc/PID/status text: the parent, the state and
// the thread count.
func TestReadStatusReadsTheParentStateAndThreads(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		want         procStatus
		ok           bool
	}{
		{"sleeping", "Name:\tsleep\nState:\tS (sleeping)\nPid:\t1234\nPPid:\t99\nThreads:\t1\n", procStatus{ppid: 99, state: "S", threads: 1}, true},
		{"zombie leader with threads left", "Name:\ta b (c)\nState:\tZ (zombie)\nPPid:\t7\nThreads:\t3\n", procStatus{ppid: 7, state: "Z", threads: 3}, true},
		{"stopped", "State:\tT (stopped)\nPPid:\t1\nThreads:\t1\n", procStatus{ppid: 1, state: "T", threads: 1}, true},
		{"no state", "PPid:\t1\nThreads:\t1\n", procStatus{}, false},
		{"no parent", "State:\tS (sleeping)\nThreads:\t1\n", procStatus{}, false},
		{"parent not a number", "State:\tS (sleeping)\nPPid:\tx\nThreads:\t1\n", procStatus{}, false},
		{"empty", "", procStatus{}, false},
	} {
		got, ok := readStatus(tc.status)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: readStatus = %+v, %v; want %+v, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

// A zombie is the thread-group leader's state, and its other threads outlive it while they
// still hold its files: only a zombie with no thread left has ended.
func TestOnlyAZombieWithNoThreadLeftHasEnded(t *testing.T) {
	for _, tc := range []struct {
		st    procStatus
		ended bool
	}{
		{procStatus{state: "Z", threads: 1}, true},
		{procStatus{state: "Z", threads: 2}, false},
		{procStatus{state: "S", threads: 1}, false},
		{procStatus{state: "T", threads: 1}, false},
	} {
		if got := tc.st.ended(); got != tc.ended {
			t.Errorf("%+v ended = %v, want %v", tc.st, got, tc.ended)
		}
	}
}

func TestDescendantsFindsEveryLevelAndNotTheRootOrAStranger(t *testing.T) {
	parents := map[int]int{10: 1, 11: 10, 12: 10, 13: 11, 14: 13, 20: 1, 21: 20}
	got := descendantsIn(parents, 10)
	want := map[int]bool{11: true, 12: true, 13: true, 14: true}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for _, p := range got {
		if !want[p] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}
