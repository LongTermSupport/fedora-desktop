package guest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/transcript"
)

// pickNowMS is the time now the picks' rows are said against.
const pickNowMS int64 = 1_800_000_000_000

const (
	hourMS = 3_600_000
	dayMS  = 24 * hourMS
)

// placeWorkers places LXC seats of the checkout, each issued at its time, all workers by the
// roster every seat caches.
func (w *world) placeWorkers(issued map[string]int64) {
	w.t.Helper()
	roles := map[string]string{}
	for n, ms := range issued {
		b := w.lxcBundle(n)
		b.IssuedMS = ms
		_, err := w.placeOffHost(offHostCheckout, w.issued(b, seat.KindToken, "syt_tok~1"))
		check(w.t, err)
		roles[n] = proto.RoleWorker
	}
	for n := range issued {
		w.cacheRoster(n, roles)
	}
}

// ran records that LXC seat n's session last ran at ms in conversation id, and, with a
// prompt, writes that conversation's transcript where the user's Claude Code keeps it.
func (w *world) ran(n int, ms int64, id, prompt string) {
	w.t.Helper()
	l, err := paths.LXCLayout(w.home.Root.Path(), paths.GuestRuntimeDir(seatKey(w.t, n)), seatKey(w.t, n))
	check(w.t, err)
	check(w.t, w.home.Root.MkdirAll(filepath.Dir(l.ConversationFile())))
	run, err := paths.ParseRunID("0123456789abcdef")
	check(w.t, err)
	check(w.t, state.Write(w.home.Root, l.ConversationFile(), state.Conversation{Run: run, SessionID: id, Source: "startup", WrittenMS: ms}))
	if prompt == "" {
		return
	}
	dir, err := transcript.Dir("cc", offHostCheckout, w.home.Root.Path()+"/.claude")
	check(w.t, err)
	check(w.t, os.MkdirAll(dir, 0o700))
	line := `{"type":"user","message":{"role":"user","content":"` + prompt + `"}}` + "\n"
	check(w.t, os.WriteFile(dir+"/"+id+".jsonl", []byte(line), 0o600))
}

// Plan 00269 Task 4.1 (B): for a pipe, where no terminal exists, --newest or --oldest takes the
// seat placed last or first among those the role names (or all of them, with no role).
func TestPickTakesTheNewestOrOldest(t *testing.T) {
	w := newWorld(t)
	w.placeWorkers(map[string]int64{"2": pickNowMS - dayMS, "5": pickNowMS - 3*dayMS, "7": pickNowMS - 2*dayMS})
	for _, c := range []struct {
		pick Pick
		want string
	}{
		{Pick{Role: proto.RoleWorker, Order: OrderNewest}, "thing.2+site.lxc"},
		{Pick{Role: proto.RoleWorker, Order: OrderOldest}, "thing.5+site.lxc"},
		{Pick{Order: OrderNewest}, "thing.2+site.lxc"},
		{Pick{Order: OrderOldest}, "thing.5+site.lxc"},
	} {
		h, err := HandleOffHost(w.home, w.team, offHostCheckout, c.pick)
		if err != nil || h.String() != c.want {
			t.Errorf("%+v: %s %v, want %s", c.pick, h, err, c.want)
		}
		k, err := KeyOffHost(w.home, w.team, offHostCheckout, c.pick)
		n := c.want[len("thing.") : len("thing.")+1]
		if err != nil || k != seatKey(t, int(n[0]-'0')) {
			t.Errorf("%+v: key %s %v", c.pick, k, err)
		}
	}
	_, err := HandleOffHost(w.home, w.team, offHostCheckout, Pick{Role: proto.RoleCoordinator, Order: OrderNewest})
	if e, ok := errors.AsType[*exits.Error](err); !ok || e.Code != exits.CodeNotFound {
		t.Errorf("no coordinator: %v", err)
	}
	_, err = HandleOffHost(w.home, w.team, offHostCheckout, Pick{Order: "latest"})
	if e, ok := errors.AsType[*exits.Error](err); !ok || e.Code != exits.CodeUsage {
		t.Errorf("an order that is not one: %v", err)
	}
}

// Plan 00269 Task 4.1 (A): at a terminal the seats are offered in the launch chooser's words (its
// role, when it last ran and its conversation's first prompt, and when it was placed), never by
// seat number or handle (R90), and the row chosen is the seat named.
func TestPickAsksAtATerminal(t *testing.T) {
	w := newWorld(t)
	w.placeWorkers(map[string]int64{"2": pickNowMS - 3*dayMS, "5": pickNowMS - dayMS})
	w.ran(2, pickNowMS-2*hourMS, "0f6e2a1c-0000-4000-8000-000000000001", "fix the build")
	var offered []string
	choose := func(rows []string) (int, error) {
		offered = rows
		for i, r := range rows {
			if strings.Contains(r, "fix the build") {
				return i, nil
			}
		}
		return 0, errors.New("no row says the prompt")
	}
	h, err := HandleOffHost(w.home, w.team, offHostCheckout, Pick{Role: proto.RoleWorker, Choose: choose, NowMS: pickNowMS})
	check(t, err)
	if h.String() != "thing.2+site.lxc" {
		t.Fatalf("chose %s from %q", h, offered)
	}
	want := []string{
		`A worker of ops: last ran 2 hours ago, "fix the build" (placed 3 days ago, the oldest)`,
		"A free worker seat of ops (placed yesterday, the newest)",
	}
	if strings.Join(offered, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows %q, want %q", offered, want)
	}
	// A record whose transcript is gone still says when the seat last ran.
	check(t, os.RemoveAll(w.home.Root.Path()+"/.claude"))
	_, err = HandleOffHost(w.home, w.team, offHostCheckout, Pick{Choose: func(rows []string) (int, error) {
		offered = rows
		return 1, nil
	}, NowMS: pickNowMS})
	check(t, err)
	if offered[0] != "A worker of ops: last ran 2 hours ago (placed 3 days ago, the oldest)" {
		t.Errorf("no transcript: %q", offered)
	}
	// A chooser that ends with no answer chooses nothing.
	_, err = HandleOffHost(w.home, w.team, offHostCheckout, Pick{Choose: func([]string) (int, error) { return 0, errors.New("the input ended") }, NowMS: pickNowMS})
	if err == nil {
		t.Error("a cancelled chooser named a seat")
	}
	// An order given at a terminal is taken without asking.
	h, err = HandleOffHost(w.home, w.team, offHostCheckout, Pick{Order: OrderOldest, Choose: func([]string) (int, error) {
		t.Error("asked with an order given")
		return 0, nil
	}, NowMS: pickNowMS})
	if err != nil || h.String() != "thing.2+site.lxc" {
		t.Errorf("oldest at a terminal: %s %v", h, err)
	}
}

// A row is said on a person's terminal: a control character the transcript's prompt holds (an
// escape that would move the cursor or clear the screen) is shown as a space, never sent.
func TestPickRowsHoldNoControl(t *testing.T) {
	w := newWorld(t)
	w.placeWorkers(map[string]int64{"2": pickNowMS - 3*dayMS, "5": pickNowMS - dayMS})
	w.ran(2, pickNowMS-2*hourMS, "0f6e2a1c-0000-4000-8000-000000000001", `fix\u001b[2J the build`)
	var offered []string
	_, err := HandleOffHost(w.home, w.team, offHostCheckout, Pick{Choose: func(rows []string) (int, error) {
		offered = rows
		return 0, nil
	}, NowMS: pickNowMS})
	check(t, err)
	if strings.ContainsFunc(strings.Join(offered, ""), unicode.IsControl) || !strings.Contains(offered[0], `"fix [2J the build"`) {
		t.Fatalf("rows %q", offered)
	}
	_, err = HandleOffHost(w.home, w.team, offHostCheckout, Pick{NowMS: pickNowMS})
	if err == nil || !strings.Contains(err.Error(), `"fix [2J the build"`) {
		t.Fatalf("the refusal: %v", err)
	}
}

// With neither an order nor a terminal, several seats are refused, the refusal listing them in
// the chooser's words and naming both ways to choose in words.
func TestPickRefusesWithNoWayToChoose(t *testing.T) {
	w := newWorld(t)
	w.placeWorkers(map[string]int64{"2": pickNowMS - 3*dayMS, "5": pickNowMS - dayMS})
	w.ran(2, pickNowMS-2*hourMS, "0f6e2a1c-0000-4000-8000-000000000001", "fix the build")
	for _, pick := range []Pick{{NowMS: pickNowMS}, {Role: proto.RoleWorker, NowMS: pickNowMS}} {
		_, err := HandleOffHost(w.home, w.team, offHostCheckout, pick)
		e, ok := errors.AsType[*exits.Error](err)
		if !ok || e.Code != exits.CodeAmbiguousMember {
			t.Fatalf("%+v: %v", pick, err)
		}
		msg := err.Error()
		for _, part := range []string{"2 workers", `"fix the build"`, "placed yesterday, the newest", "at a terminal", "--newest", "--oldest"} {
			if !strings.Contains(msg, part) {
				t.Errorf("%+v: the refusal does not say %q: %s", pick, part, msg)
			}
		}
		if strings.Contains(msg, "thing.") || strings.Contains(msg, "seat number") {
			t.Errorf("%+v: the refusal names a seat by number: %s", pick, msg)
		}
	}
}
