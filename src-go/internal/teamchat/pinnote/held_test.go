package pinnote

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
)

// heldSeat writes local's held pair, a pool seat.json of team alpha on the world's homeserver and
// its token, in a seat directory below a private parent, and returns the directory.
func (w *world) heldSeat(t *testing.T, local string) string {
	t.Helper()
	tm, err := paths.ParseTeamID(team)
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := paths.ParseDigest("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	data, err := seat.Bundle{
		V: seat.BundleVersion, Team: tm, ServerName: server, UserID: user(local), AdminID: "@admin:" + server,
		MainRoom: w.ids.Main, BaseURL: w.srv.URL(),
		DeviceID: paths.SeatDevice, IssuedMS: 1_700_000_000_000, Issuer: issuer,
	}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	if err := os.Chmod(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "seat")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{"seat.json": data, "token": []byte(w.tokens[local])} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// H1 through N1: a valid held bundle is read, and the note reaches the coordinator as that seat.
func TestTellTeamThroughAHeldBundle(t *testing.T) {
	w := newWorld(t, true)
	if line := tellTeam(t.Context(), w.heldSeat(t, worker), note); line != "its coordinator was told" {
		t.Fatalf("tellTeam = %q", line)
	}
	if got := w.texts(t); !slices.Equal(got, []string{note}) {
		t.Errorf("texts to the coordinator = %q", got)
	}
}

// N3 through H1: the held bundle of the coordinator's own seat tells nobody, and its line says why.
func TestTellTeamAsTheCoordinatorsOwnSeat(t *testing.T) {
	w := newWorld(t, true)
	line := tellTeam(t.Context(), w.heldSeat(t, coord), note)
	if line != "not told: seat "+coord+" is its team's coordinator, so there is nobody else to tell" {
		t.Fatalf("tellTeam = %q", line)
	}
	if got := w.texts(t); len(got) != 0 {
		t.Errorf("texts to the coordinator = %q", got)
	}
}
