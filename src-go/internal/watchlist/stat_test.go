package watchlist

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCloneExistsAdvisesDeletingOnlyWhatIsNotAClone(t *testing.T) {
	dir := t.TempDir()
	_, err := cloneExists(dir)
	if err == nil || !strings.Contains(err.Error(), "not a git clone") {
		t.Fatalf("a directory without .git: %v", err)
	}

	loop := filepath.Join(t.TempDir(), "clone")
	if err = os.Mkdir(loop, 0o750); err != nil {
		t.Fatal(err)
	}
	dotGit := filepath.Join(loop, ".git")
	if err = os.Symlink(dotGit, dotGit); err != nil {
		t.Fatal(err)
	}
	present, err := cloneExists(loop)
	if present || err == nil {
		t.Fatalf("a .git that cannot be looked at: present %v, err %v", present, err)
	}
	if strings.Contains(err.Error(), "delete it") || !strings.Contains(err.Error(), "symbolic links") {
		t.Errorf("a failure to look must be said as one, with its reason, and not advise deleting: %v", err)
	}
}
