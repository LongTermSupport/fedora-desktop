package transcript

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func second(_ string, err error) error { return err }

// Only a transcript that is definitely not there is ErrAbsent; one that could not be looked at
// (a stat error that is not "does not exist") is not, so a caller cannot take it for an absence.
func TestOnlyAnAbsenceIsErrAbsent(t *testing.T) {
	td := t.TempDir()
	loop := filepath.Join(td, "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"For, id missing":      second(For(td, "gone")),
		"Newest, no directory": second(Newest(filepath.Join(td, "nope"))),
		"Newest, empty":        second(Newest(td)),
	} {
		if !errors.Is(err, ErrAbsent) {
			t.Errorf("%s: %v is not ErrAbsent", name, err)
		}
	}
	for name, err := range map[string]error{
		"For, unlookable":          second(For(loop, "abc")),
		"Newest, unlookable":       second(Newest(loop)),
		"For, bad conversation id": second(For(td, "a/b")),
	} {
		if err == nil || errors.Is(err, ErrAbsent) {
			t.Errorf("%s: %v is an absence, or no error", name, err)
		}
	}
}
