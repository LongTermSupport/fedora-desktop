package containerimages

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A removal log that cannot be written is said as a failed record with its cause, never as a
// removal that is "not recorded" with the cause tucked beside it.
func TestAppendRemovalSaysAFailedWriteAsAFailure(t *testing.T) {
	log, err := os.Create(filepath.Join(t.TempDir(), "removals.log"))
	if err != nil {
		t.Fatal(err)
	}
	if err = log.Close(); err != nil {
		t.Fatal(err)
	}
	err = appendRemoval(log, time.Unix(0, 0), action{kind: kindTag, name: "img:1"})
	if err == nil || !errors.Is(err, os.ErrClosed) || !strings.Contains(err.Error(), "could not record the removal of tag img:1") {
		t.Fatalf("got %v", err)
	}
}
