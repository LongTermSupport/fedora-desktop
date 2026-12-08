package statusline

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// S9: the inner command runs in the project directory when there is one. A project that cannot
// be looked at is not one that is not there: the inner still runs in the working directory (the
// Python's isdir answer), and stderr says why it did not run in the project. (Through Run the
// project's settings files are read first and refuse such a project, so innerDir is judged alone.)
func TestInnerDirSaysWhenTheProjectCannotBeLookedAt(t *testing.T) {
	cwd, project := t.TempDir(), t.TempDir()
	loop := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(loop, "project")
	var stderr bytes.Buffer
	for name, c := range map[string]struct {
		project, want string
		note          bool
	}{
		"a directory":       {project, project, false},
		"a path not there":  {filepath.Join(cwd, "gone"), cwd, false},
		"a path that loops": {bad, cwd, true},
	} {
		stderr.Reset()
		got, err := innerDir(c.project, true, cwd, &stderr)
		if err != nil || got != c.want {
			t.Errorf("%s: dir %q, err %v, want %q", name, got, err, c.want)
		}
		if said := strings.Contains(stderr.String(), c.project+" cannot be looked at"); said != c.note || (!c.note && stderr.Len() != 0) {
			t.Errorf("%s: stderr %q", name, stderr.String())
		}
	}
	if got, err := innerDir("", false, cwd, &stderr); err != nil || got != cwd {
		t.Errorf("no project: %q, %v", got, err)
	}
}
