package pinnote

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
)

// fakeClient answers RoomState from state (or its error) and Send with sendErr; a nil state
// with no error delegates RoomState to real.
type fakeClient struct {
	real     Client
	stateErr error
	state    []json.RawMessage
	sendErr  error
	sent     int
}

func (f *fakeClient) RoomState(ctx context.Context, roomID string) ([]json.RawMessage, error) {
	switch {
	case f.stateErr != nil:
		return nil, f.stateErr
	case f.state != nil:
		return f.state, nil
	}
	return f.real.RoomState(ctx, roomID)
}

func (f *fakeClient) Send(_ context.Context, _, _, _ string, _ json.RawMessage) (string, error) {
	f.sent++
	return "", f.sendErr
}

// forbidden is a homeserver's refusal that is no transient failure.
var forbidden = &matrix.Error{Method: "GET", Path: "/state", Status: 403, Errcode: "M_FORBIDDEN", Detail: "not in room"}

var errNetwork = errors.New("connection reset")

func testSeat() Seat {
	return Seat{Server: server, Team: team, MainRoom: "!main:" + server, Handle: worker, Token: "t"}
}

// A refused read of the main room is a why naming it; a failure that is not the homeserver's
// refusal (the network, a cancelled context) is an error, so the caller says it was not told.
func TestTellWhenTheMainRoomCannotBeRead(t *testing.T) {
	why, err := Tell(t.Context(), &fakeClient{stateErr: forbidden}, testSeat(), note)
	if err != nil || !strings.Contains(why, "refused seat "+worker+"'s read") || !strings.Contains(why, "M_FORBIDDEN") {
		t.Fatalf("refused: Tell = %q, %v", why, err)
	}
	if why, err = Tell(t.Context(), &fakeClient{stateErr: errNetwork}, testSeat(), note); !errors.Is(err, errNetwork) || why != "" {
		t.Fatalf("a network failure: Tell = %q, %v", why, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if why, err = Tell(ctx, &fakeClient{stateErr: forbidden}, testSeat(), note); err == nil || why != "" {
		t.Fatalf("a cancelled context: Tell = %q, %v", why, err)
	}
}

// A main room that does not verify is a why, and nothing is sent: its coordinator is not
// known, so the why never claims the team has none.
func TestTellWhenTheMainRoomDoesNotVerify(t *testing.T) {
	c := &fakeClient{state: []json.RawMessage{json.RawMessage(`{"type":"m.room.create","state_key":"","content":{}}`)}}
	why, err := Tell(t.Context(), c, testSeat(), note)
	if err != nil || !strings.Contains(why, "does not verify") || strings.Contains(why, "coordinator") || c.sent != 0 {
		t.Fatalf("Tell = %q, %v, %d sent", why, err, c.sent)
	}
}

// A refused send is a why; a send that fails in transit is an error.
func TestTellWhenTheSendFails(t *testing.T) {
	w := newWorld(t, true)
	why, err := Tell(t.Context(), &fakeClient{real: w.client(t, worker), sendErr: forbidden}, w.seat(worker), note)
	if err != nil || !strings.Contains(why, "refused the note") {
		t.Fatalf("refused: Tell = %q, %v", why, err)
	}
	if why, err = Tell(t.Context(), &fakeClient{real: w.client(t, worker), sendErr: errNetwork}, w.seat(worker), note); !errors.Is(err, errNetwork) || why != "" {
		t.Fatalf("in transit: Tell = %q, %v", why, err)
	}
}

// H1: seats that cannot be read are one line saying so, never a panic or silence.
func TestCoordinatorsWhenTheSeatsCannotBeRead(t *testing.T) {
	for name, c := range map[string]struct {
		home, checkout string
	}{
		"no HOME":             {"", "/srv/app"},
		"a relative checkout": {t.TempDir(), "app"},
	} {
		getenv := func(key string) string {
			if key == "HOME" {
				return c.home
			}
			return ""
		}
		lines := Coordinators(t.Context(), getenv, c.checkout, note)
		if len(lines) != 1 || !strings.Contains(lines[0], "could not be read") {
			t.Errorf("%s: Coordinators = %q", name, lines)
		}
	}
}

// A team whose held bundle is missing, or a directory with no pair in it, is not told, and its
// line says why.
func TestTellTeamWithNoHeldBundle(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(parent, "seat")
	if err := os.Mkdir(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{empty, filepath.Join(parent, "gone"), filepath.Join(t.TempDir(), "x", "seat")} {
		if line := tellTeam(t.Context(), dir, note); !strings.HasPrefix(line, "not told: its seat's bundle could not be read") {
			t.Errorf("%s: %q", dir, line)
		}
	}
}
