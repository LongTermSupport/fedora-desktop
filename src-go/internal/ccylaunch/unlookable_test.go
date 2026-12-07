package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// loopAt makes path a symlink to itself, so a stat of anything under it fails with ELOOP: a path
// that cannot be looked at, which is not a path that is not there.
func loopAt(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(path), path); err != nil {
		t.Fatal(err)
	}
}

// A token pool that cannot be looked at is said so, never "no token directory".
func TestTokenUsageSaysAPoolItCannotLookAt(t *testing.T) {
	r := usageRun(t, nil, "200", usageHeaders)
	loopAt(t, filepath.Join(r.home, ".claude-tokens"))
	r.answered(t, term.ExitFailure)
	if got := r.stderr.String(); !strings.Contains(got, "cannot look at "+r.pool()) || strings.Contains(got, "no token directory") {
		t.Fatalf("stderr %q", got)
	}
}

// A checkout whose .git cannot be looked at hands over saying so, not "not at the root of a
// repository".
func TestInRepoShapeSaysAGitDirItCannotLookAt(t *testing.T) {
	r := repoRun(t, []string{"work.2030-06-01.token"}, "--prevent")
	loopAt(t, filepath.Join(r.front.Dir, "loop"))
	r.front.Dir = filepath.Join(r.front.Dir, "loop")
	if got := r.front.inRepoShape(); !strings.Contains(got, "cannot look at") {
		t.Fatalf("inRepoShape = %q", got)
	}
}
