package registry

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"
)

// SetRestore looks at the record once more before it rewrites it. That look can only differ from
// the read just made by a race, so the test hands the store a stat that fails: a record that is
// gone is an ended session (ErrNoRecord), a record that cannot be looked at is a failure naming
// the cause, and neither writes anything.
func TestSetRestoreSaysWhyTheRecordCouldNotBeLookedAtBeforeTheRewrite(t *testing.T) {
	cases := []struct {
		name     string
		statErr  error
		wantIs   error
		wantText string
		notText  string
	}{
		{"gone", &os.PathError{Op: "stat", Err: syscall.ENOENT}, ErrNoRecord, "ended while its record was being changed", "could not look at"},
		{"a loop", &os.PathError{Op: "stat", Err: syscall.ELOOP}, syscall.ELOOP, "could not look at session", "ended while"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStore(t)
			rec := sample()
			if err := s.Write(rec); err != nil {
				t.Fatal(err)
			}
			s.stat = func(string) (fs.FileInfo, error) { return nil, tc.statErr }
			err := s.SetRestore(rec.Name, !rec.Restore)
			if err == nil || !errors.Is(err, tc.wantIs) || !strings.Contains(err.Error(), tc.wantText) || strings.Contains(err.Error(), tc.notText) {
				t.Fatalf("got %v", err)
			}
			s.stat = os.Stat
			got, gerr := s.Get(rec.Name)
			if gerr != nil || got.Restore != rec.Restore {
				t.Fatalf("a refused change was written: %+v, %v", got, gerr)
			}
		})
	}
}
