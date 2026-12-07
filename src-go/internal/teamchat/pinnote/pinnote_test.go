package pinnote

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix/fakehs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/rooms"
)

const (
	server = "alpha.teamchat.internal"
	team   = "alpha"
	coord  = "myrepo.1+desk.podman"
	worker = "myrepo.2+desk.podman"
)

func user(local string) string { return proto.UserID(local, server) }

type noWait struct{}

func (noWait) Sleep(ctx context.Context, _ time.Duration) error { return ctx.Err() }

type clock struct {
	mu sync.Mutex
	ms int64
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.UnixMilli(c.ms).UTC()
}

type recorder struct{ ids proto.RoomIDs }

func (*recorder) Intent(string) error { return nil }

func (r *recorder) Record(purpose, id string) error {
	switch purpose {
	case proto.PurposeMain:
		r.ids.Main = id
	case proto.PurposeReports:
		r.ids.Reports = id
	case proto.PurposeQuestions:
		r.ids.Questions = id
	}
	return nil
}

// world is team alpha on fakehs: human alice, coordinator coord and worker, both joined to main
// with their own tokens; parked makes the coordinator parked.
type world struct {
	srv    *fakehs.Server
	ids    proto.RoomIDs
	tokens map[string]string
}

func newWorld(t *testing.T, coordinator bool) *world {
	t.Helper()
	c := &clock{ms: 1_760_000_000_000}
	srv := fakehs.New(fakehs.Options{ServerName: server, Now: c.now, Quirks: fakehs.TuwunelQuirks()})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := srv.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	srv.AddUser(proto.AdminLocalpart, "pw", true)
	w := &world{srv: srv, tokens: map[string]string{}}
	for _, local := range []string{"alice", coord, worker} {
		srv.AddUser(local, "pw", false)
	}
	token, err := srv.MintToken(proto.AdminID(server))
	if err != nil {
		t.Fatal(err)
	}
	admin, err := matrix.NewAdmin(matrix.Config{BaseURL: srv.URL(), Token: token, Clock: noWait{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	role := proto.RoleCoordinator
	if !coordinator {
		role = proto.RoleWorker
	}
	rec := &recorder{}
	roster := proto.Roster{
		Team: team, Name: "Alpha", Humans: []string{user("alice")},
		Members: map[string]proto.RosterMember{
			user(coord):  {Role: role, HumanText: true},
			user(worker): {Role: proto.RoleWorker, HumanText: true},
		},
		Forge: proto.Forge{Kind: proto.ForgeGitHub, Org: "example-org"}, Limits: proto.DefaultLimits(),
	}
	if _, err := rooms.Converge(t.Context(), admin, rec, rooms.Team{Server: server, Team: team, Roster: roster}, proto.RoomIDs{}); err != nil {
		t.Fatalf("Converge: %v", err)
	}
	w.ids = rec.ids
	for _, local := range []string{coord, worker} {
		tok, err := srv.MintToken(user(local))
		if err != nil {
			t.Fatal(err)
		}
		w.tokens[local] = tok
		if _, err := w.client(t, local).Join(t.Context(), w.ids.Main); err != nil {
			t.Fatalf("%s joins main: %v", local, err)
		}
	}
	return w
}

func (w *world) client(t *testing.T, local string) *matrix.Client {
	t.Helper()
	c, err := matrix.NewMember(matrix.Config{BaseURL: w.srv.URL(), Token: w.tokens[local], Clock: noWait{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func (w *world) seat(local string) Seat {
	return Seat{Server: server, Team: team, MainRoom: w.ids.Main, Handle: local, Token: w.tokens[local]}
}

// texts is every text in main addressed to the coordinator.
func (w *world) texts(t *testing.T) []string {
	t.Helper()
	page, err := w.client(t, coord).Messages(t.Context(), w.ids.Main, matrix.MessagesRequest{Dir: matrix.Backward, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, raw := range page.Chunk {
		v, err := proto.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		content, ok := v.Get("content")
		if !ok {
			continue
		}
		if dc, reason := proto.DecodeContent(content, proto.MainKeys); reason == "" && dc.Key == proto.KeyText {
			if !strings.Contains(string(raw), user(coord)) {
				t.Fatalf("the note is not addressed to the coordinator: %s", raw)
			}
			out = append(out, dc.Text.Text)
		}
	}
	return out
}

const note = "ccy applied .claude/ccy/mounts at pin level relaxed, though it has changed since it was approved. If the change is not wanted, fix the file; if it is, approve it: ccy-teams approve mounts /home/u/app"

// N1: the note goes to the coordinator as the seat's text, once per text.
func TestTellPostsTheNoteToTheCoordinatorOnce(t *testing.T) {
	w := newWorld(t, true)
	for range 2 {
		why, err := Tell(t.Context(), w.client(t, worker), w.seat(worker), note)
		if err != nil || why != "" {
			t.Fatalf("Tell = %q, %v", why, err)
		}
	}
	texts := w.texts(t)
	if len(texts) != 1 || !strings.Contains(texts[0], "ccy-teams approve mounts /home/u/app") {
		t.Fatalf("texts in main = %q; want the note once", texts)
	}
}

// N2: a note too long for one text is cut to fit, the approve line kept.
func TestTellBoundsTheNote(t *testing.T) {
	w := newWorld(t, true)
	long := strings.Repeat("x", 2*proto.MaxText) + " approve it: ccy-teams approve mounts /home/u/app"
	if why, err := Tell(t.Context(), w.client(t, worker), w.seat(worker), long); err != nil || why != "" {
		t.Fatalf("Tell = %q, %v", why, err)
	}
	texts := w.texts(t)
	if len(texts) != 1 || len(texts[0]) > proto.MaxText || !strings.HasSuffix(texts[0], "ccy-teams approve mounts /home/u/app") {
		t.Fatalf("texts in main = %q", texts)
	}
}

// N3: no coordinator, or the seat is the coordinator itself: why, and nothing sent.
func TestTellWithNobodyToTell(t *testing.T) {
	w := newWorld(t, false)
	why, err := Tell(t.Context(), w.client(t, worker), w.seat(worker), note)
	if err != nil || !strings.Contains(why, "no coordinator") {
		t.Fatalf("no coordinator: Tell = %q, %v", why, err)
	}
	w = newWorld(t, true)
	why, err = Tell(t.Context(), w.client(t, coord), w.seat(coord), note)
	if err != nil || !strings.Contains(why, "is its team's coordinator") || len(w.texts(t)) != 0 {
		t.Fatalf("the coordinator's own seat: Tell = %q, %v", why, err)
	}
}

// H1: a checkout no team holds a seat in tells nobody, and says so.
func TestCoordinatorsOfACheckoutWithNoSeats(t *testing.T) {
	home := t.TempDir()
	getenv := func(name string) string {
		if name == "HOME" {
			return home
		}
		return ""
	}
	lines := Coordinators(t.Context(), getenv, filepath.Join(home, "app"), note)
	if len(lines) != 1 || !strings.Contains(lines[0], "no team holds a seat") {
		t.Fatalf("Coordinators = %q", lines)
	}
}
