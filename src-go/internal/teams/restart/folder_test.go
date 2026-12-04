package restart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFolderRefusalTellsAFailureToLookFromAbsence(t *testing.T) {
	root := t.TempDir()
	loop := filepath.Join(root, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ dir, want string }{
		{root, ""},
		{filepath.Join(root, "absent"), "its folder no longer exists: "},
		{file, "its folder no longer exists: "},
		{loop, "its folder could not be looked at: "},
	}
	for _, c := range cases {
		got := folderRefusal(c.dir)
		if c.want == "" && got != "" || !strings.HasPrefix(got, c.want) {
			t.Errorf("folderRefusal(%s) = %q, want prefix %q", c.dir, got, c.want)
		}
		if c.dir == loop && !strings.Contains(got, "too many levels of symbolic links") {
			t.Errorf("the failure is not in %q", got)
		}
	}
}
