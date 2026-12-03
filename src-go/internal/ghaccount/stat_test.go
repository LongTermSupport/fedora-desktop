package ghaccount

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

// loopAt replaces path with a symbolic link to itself.
func loopAt(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	selfLink(t, path)
}

func TestACheckoutThatCannotBeLookedAtIsRefusedWithTheReason(t *testing.T) {
	w := newWorld(t)
	loop := filepath.Join(t.TempDir(), "loop")
	selfLink(t, loop)
	w.env["GH_ACCOUNT_SETUP_ROOT"] = loop
	if code := w.run("--check"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	w.mustContain("stderr", "symbolic links")
}

func TestAVaultPasswordFileThatCannotBeLookedAtIsNotReportedMissing(t *testing.T) {
	w := newWorld(t)
	w.config("work:alice")
	w.ready("work", "alice")
	given := filepath.Join(t.TempDir(), "vault-password")
	selfLink(t, given)
	w.env["VAULT_PASS_FILE"] = given
	if code := w.run("--setup-all"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	w.mustContain("stderr", "Vault password file cannot be looked at: "+given)
	if w.ran("ansible") {
		t.Error("ran ansible past a password file it could not look at")
	}
}

func TestABrowserHelperThatCannotBeLookedAtStopsTheRun(t *testing.T) {
	w := newWorld(t)
	w.config("oss:bob")
	w.helper = filepath.Join(t.TempDir(), "helper")
	selfLink(t, w.helper)
	if code := w.run("--setup-all"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	w.mustContain("stderr", "cannot be looked at")
	w.mustContain("stderr", "symbolic links")
	if w.ran("gh auth login") {
		t.Error("went on to the login with another helper")
	}
}

func TestAPublicKeyThatCannotBeLookedAtIsNotReportedMissing(t *testing.T) {
	w := newWorld(t)
	w.config("oss:bob")
	w.ready("oss", "bob")
	loopAt(t, filepath.Join(w.home, ".ssh", "github_oss.pub"))
	if code := w.run("--setup-all"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	w.mustContain("stderr", "symbolic links")
	if strings.Contains(w.stderr.String(), "has no public key") {
		t.Errorf("a failure to look was reported as a missing public key:\n%s", w.stderr.String())
	}
}

func TestCheckSaysWhenTheKeyCannotBeLookedAt(t *testing.T) {
	w := newWorld(t)
	w.config("oss:bob")
	w.ready("oss", "bob")
	loopAt(t, filepath.Join(w.home, ".ssh", "github_oss"))
	if code := w.run("--check"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	w.mustContain("stdout", "SSH key: cannot be looked at")
	if strings.Contains(w.stdout.String(), "SSH key: missing") {
		t.Errorf("a failure to look was reported as missing:\n%s", w.stdout.String())
	}
}

func TestCheckSaysWhenThePublicKeyCannotBeLookedAt(t *testing.T) {
	w := newWorld(t)
	w.config("oss:bob")
	w.ready("oss", "bob")
	loopAt(t, filepath.Join(w.home, ".ssh", "github_oss.pub"))
	if code := w.run("--check"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	w.mustContain("stdout", "SSH public key: cannot be looked at")
}
