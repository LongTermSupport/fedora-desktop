package consumer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// A vault password file that cannot be looked at (a link loop above it) is not a missing one:
// --optional-only says it could not be checked, with the cause, and the file is not "missing".
func TestOptionalOnlyWithAVaultPasswordThatCannotBeLookedAtSaysSo(t *testing.T) {
	w := newWorld(t)
	writeFile(t, w.path(hostVarsPath), consumerYml)
	loop := w.path("loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	w.configSays(`[{"name":"` + vaultFileSetting + `","value":"` + filepath.Join(loop, vaultName) + `"}]`)
	w.wantCode(w.run("--optional-only"), term.ExitFailure)
	w.wantErr("Cannot check", "symbolic links")
	if strings.Contains(w.stderr.String(), "is missing") {
		t.Errorf("an unreadable vault password said missing:\n%s", w.stderr.String())
	}
}

// pipx's JSON that is not the document asked for is a malformed answer, said as one, not as
// a missing key.
func TestInjectedPackagesSaysMalformedJSONAsMalformed(t *testing.T) {
	_, err := injectedPackages([]byte("[]"))
	if err == nil || strings.Contains(err.Error(), "no venvs") {
		t.Fatalf("malformed JSON said as an absent key: %v", err)
	}
	if !strings.Contains(err.Error(), "venvs") {
		t.Fatalf("the level that failed is not named: %v", err)
	}
	var syn *json.UnmarshalTypeError
	if !errors.As(err, &syn) {
		t.Fatalf("the cause is lost: %v", err)
	}
}

func TestACheckoutThatCannotBeLookedAtIsRefusedWithTheReason(t *testing.T) {
	w := newWorld(t)
	w.root = filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink(w.root, w.root); err != nil {
		t.Fatal(err)
	}
	w.wantCode(w.run(), term.ExitFailure)
	w.wantErr("symbolic links")
}
