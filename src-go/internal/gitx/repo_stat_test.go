package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A gitdir back link that cannot be looked at (a symbolic-link loop below it) is refused for that,
// not for naming another worktree.
func TestLinkedGitDirSaysWhenABackLinkCannotBeLookedAt(t *testing.T) {
	root := t.TempDir()
	top := filepath.Join(root, "wt")
	common := filepath.Join(root, "main", ".git")
	gitDir := filepath.Join(common, "worktrees", "wt")
	for _, d := range []string{top, gitDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("loop", filepath.Join(top, "loop")); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(top, ".git"):         "gitdir: " + gitDir + "\n",
		filepath.Join(gitDir, "gitdir"):    filepath.Join(top, "loop", ".git") + "\n",
		filepath.Join(gitDir, "commondir"): "../..\n",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, _, err := linkedGitDir(top)
	if err == nil || !strings.Contains(err.Error(), "symbolic links") || strings.Contains(err.Error(), "not this worktree") {
		t.Fatalf("linkedGitDir: %v; want the failure to look, not a borrowed worktree", err)
	}
}
