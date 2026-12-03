package lxcfreeze

import (
	"errors"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sudo"
)

// A failed container list keeps the error behind it, so a caller can tell sudo wanting a
// password (which it must not prompt for) from lxc-ls failing.
func TestAFailedListKeepsSudoNeedingAPassword(t *testing.T) {
	cause := errors.Join(sudo.ErrNeedsPassword, errors.New("exit 1"))
	_, err := namesOf(execx.Result{Stderr: []byte("sudo: a password is required\n")}, cause)
	if !errors.Is(err, sudo.ErrNeedsPassword) {
		t.Fatalf("the cause is lost: %v", err)
	}
	if _, err = namesOf(execx.Result{}, errors.New("boom")); err == nil || errors.Is(err, sudo.ErrNeedsPassword) {
		t.Fatalf("another failure read as needing a password: %v", err)
	}
}
