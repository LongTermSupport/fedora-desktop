//go:build lxchost

package seatsoak

import (
	"context"
	"os"
	"runtime"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sudo"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/clock"
)

// hostDeps is the run's real adapters: root through sudo, the system clock's sleep.
func hostDeps() Deps {
	return Deps{Root: &sudo.Sudo{Runner: execx.OS{}}, Sleep: clock.System().Sleep}
}

// TestSeatDaemonStaysUp is the host test of issue #531, against root's real LXC. Run it on the
// host as the desktop user, after `sudo -v`, from src-go:
//
//	go test -tags lxchost -run TestSeatDaemonStaysUp -timeout 40m -count=1 -v ./internal/teamchat/host/lxc/seatsoak/
func TestSeatDaemonStaysUp(t *testing.T) {
	osRelease, err := os.ReadFile("/etc/os-release")
	if err != nil {
		t.Fatal(err)
	}
	c, err := HostConfig(string(osRelease), runtime.GOARCH, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), hostDeps(), c); err != nil {
		t.Fatal(err)
	}
}
