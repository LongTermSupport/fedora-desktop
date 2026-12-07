package ftpcamera

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// selfLink makes a symbolic link to itself: a path no stat can look at, whoever runs it.
func selfLink(t *testing.T, path string) {
	t.Helper()
	if err := os.Symlink(path, path); err != nil {
		t.Fatal(err)
	}
}

func TestSizeTextSaysWhyAFileCouldNotBeLookedAt(t *testing.T) {
	dir := t.TempDir()
	if got := sizeText(filepath.Join(dir, "absent")); got != "?" {
		t.Errorf("an absent file: %q, want ?", got)
	}
	loop := filepath.Join(dir, "loop")
	selfLink(t, loop)
	if got := sizeText(loop); !strings.HasPrefix(got, "? (") || !strings.Contains(got, "symbolic links") {
		t.Errorf("a file that cannot be looked at: %q, want the reason after ?", got)
	}
}

func TestPassSaysWhenTheVaultHelperCannotBeLookedAt(t *testing.T) {
	k := newKit(t)
	repo := filepath.Join(t.TempDir(), "repo")
	selfLink(t, repo)
	k.writeConfig("REPO_PATH=" + repo + "\n")
	k.wantCode(k.run("--pass"), term.ExitFailure)
	k.wantErr("ERROR: " + repo + "/vault.bash cannot be looked at: ")
	if strings.Contains(k.err.String(), "not found or not executable") {
		t.Errorf("a failure to look was reported as absence:\n%s", k.err.String())
	}
}
