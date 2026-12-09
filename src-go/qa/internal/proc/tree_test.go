package proc

import "testing"

// parentOf reads the parent pid from a /proc/PID/stat line, whose command name is in
// parentheses and may hold spaces and parentheses of its own.
func TestParentOfReadsThePidAfterTheLastParenthesis(t *testing.T) {
	for _, tc := range []struct {
		stat string
		want int
		ok   bool
	}{
		{"1234 (sleep) S 99 1234 1234 0 -1 4194304", 99, true},
		{"1234 (my (odd) name) R 7 1 1 0", 7, true},
		{"1234 (a b) Z 1 1 1 0", 1, true},
		{"1234 (sleep)", 0, false},
		{"1234 sleep S 99", 0, false},
		{"", 0, false},
		{"1234 (x) S notanumber 1", 0, false},
	} {
		got, ok := parentOf(tc.stat)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parentOf(%q) = %d, %v; want %d, %v", tc.stat, got, ok, tc.want, tc.ok)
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
