package sessions

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamchatlaunch"
)

// The picker's opener gives a cc session host seats and a ccy session podman seats: the session's
// kind becomes its seat kind in the one place the picker opens a session's seats.
func TestTheDefaultOpenerGivesACCSessionHostSeats(t *testing.T) {
	h := newHarness(t)
	checkout := filepath.Join(h.root, "home", "src", "project-a")
	if err := os.MkdirAll(checkout, 0o750); err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(filepath.Join(h.env["HOME"], ".local/state"))
	if err != nil {
		t.Fatal(err)
	}
	d := teamchatDesired(t, 1)
	data, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	h.write(strings.TrimPrefix(store.DesiredFile(d.Session), h.root+"/"), string(data))
	open := teamchatSeats(func(k string) string { return h.env[k] }, io.Discard)
	for kind, want := range map[string]string{membership.KindCC: "host", membership.KindCcy: "podman"} {
		seats, found, err := open(checkout, longSession, kind)
		if err != nil || !found {
			t.Fatalf("%s: found %v, err %v", kind, found, err)
		}
		hot, ok := seats.(*teamchatlaunch.HotSeats)
		if !ok {
			t.Fatalf("a %s session's seats are %T, want *HotSeats", kind, seats)
		}
		if got := hot.Kind(); got != want {
			t.Fatalf("a %s session's seats are %q seats, want %q", kind, got, want)
		}
	}
}
