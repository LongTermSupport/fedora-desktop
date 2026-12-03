package boottime

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stat(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stat")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// B1: the boot's start is the btime line of the kernel's stat file, in Unix seconds.
func TestReadIsTheBtimeLine(t *testing.T) {
	got, err := Read(stat(t, "cpu  1 2 3 4\nbtime 1760000000\nprocesses 9\n"))
	if err != nil || got != 1_760_000_000 {
		t.Fatalf("Read = %d, %v", got, err)
	}
}

// B3: ReadMS is the same start in Unix milliseconds, for the hold times (since_ms) it is compared
// with; an error is Read's.
func TestReadMSIsTheBtimeInMilliseconds(t *testing.T) {
	got, err := ReadMS(stat(t, "btime 1760000000\n"))
	if err != nil || got != 1_760_000_000_000 {
		t.Fatalf("ReadMS = %d, %v", got, err)
	}
	if _, err := ReadMS(stat(t, "btime 0\n")); err == nil {
		t.Error("ReadMS of no boot time answered")
	}
}

// B2: a file that cannot be read, has no btime line, or a btime that is not a positive whole
// number is an error naming the file; no boot time is ever guessed.
func TestReadRefusesWhatIsNotABootTime(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")
	if _, err := Read(missing); !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), missing) {
		t.Errorf("missing file: %v", err)
	}
	for name, content := range map[string]string{
		"no line":  "cpu 1 2 3\nprocesses 9\n",
		"not time": "btime soon\n",
		"zero":     "btime 0\n",
		"negative": "btime -5\n",
	} {
		path := stat(t, content)
		if got, err := Read(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: Read = %d, %v", name, got, err)
		}
	}
}
