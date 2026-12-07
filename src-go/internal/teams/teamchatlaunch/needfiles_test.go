package teamchatlaunch

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A kit file that cannot be looked at is refused with the failure, not said to be missing.
func TestNeedFilesSaysAFileItCannotLookAt(t *testing.T) {
	loop := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	err := needFiles("the plays", loop)
	if !errors.Is(err, ErrHostKit) {
		t.Fatalf("err = %v, want ErrHostKit", err)
	}
	if !strings.Contains(err.Error(), "too many levels of symbolic links") || strings.Contains(err.Error(), "and it is missing") {
		t.Fatalf("the failure to look was not said as one: %v", err)
	}
}

func TestNeedFilesSaysAMissingFileIsMissing(t *testing.T) {
	err := needFiles("the plays", filepath.Join(t.TempDir(), "absent"))
	if !errors.Is(err, ErrHostKit) || !strings.Contains(err.Error(), "and it is missing") {
		t.Fatalf("err = %v", err)
	}
}
