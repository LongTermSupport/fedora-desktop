package work

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/clock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/cli"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/homefs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/lock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const (
	runID  = "00112233445566ff"
	wallMS = int64(1_760_000_000_000)
)

type world struct {
	t           *testing.T
	layout      paths.Layout
	run         paths.Run
	env         map[string]string
	clk         *clock.Fake
	out, stderr bytes.Buffer
}

// newWorld is a home member's session holding the seats of teams, each seat directory made.
func newWorld(t *testing.T, teams ...string) *world {
	t.Helper()
	base := t.TempDir()
	home, xdg := filepath.Join(base, "h"), filepath.Join(base, "x")
	layout, err := paths.HomeLayout(home, xdg)
	check(t, err)
	id, err := paths.ParseRunID(runID)
	check(t, err)
	run := layout.Run(id)
	check(t, os.MkdirAll(run.Dir(), 0o700))
	w := &world{
		t: t, layout: layout, run: run, clk: clock.NewFake(time.Hour, wallMS),
		env: map[string]string{"HOME": home, "XDG_RUNTIME_DIR": xdg, paths.EnvRuntime: run.Dir()},
	}
	var held []state.StatusTeam
	for _, name := range teams {
		team := w.team(name)
		check(t, os.MkdirAll(layout.Seat(team).Dir(), 0o700))
		held = append(held, state.StatusTeam{Team: team, Delivery: state.DeliverySocket, Colour: "#336699"})
	}
	check(t, os.Chmod(layout.State(), 0o700))
	w.status(held)
	return w
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (w *world) team(s string) paths.TeamID {
	w.t.Helper()
	id, err := paths.ParseTeamID(s)
	check(w.t, err)
	return id
}

func (w *world) status(teams []state.StatusTeam) {
	w.t.Helper()
	if teams == nil {
		teams = []state.StatusTeam{}
	}
	root, err := homefs.Open(w.run.Dir(), homefs.Private)
	check(w.t, err)
	defer func() { check(w.t, root.Close()) }()
	id, err := paths.ParseRunID(runID)
	check(w.t, err)
	check(w.t, state.Write(root, w.run.Status(), state.Status{Run: id, WrittenMS: wallMS, Desired: state.DesiredApplied, Teams: teams}))
}

// do runs `teamchat <args>` through the CLI's own parser into the verb.
func (w *world) do(args ...string) term.ExitCode {
	w.t.Helper()
	w.out.Reset()
	w.stderr.Reset()
	env := cli.Env{Args: args, Stdout: &w.out, Stderr: &w.stderr, Getenv: func(k string) string { return w.env[k] }}
	inv, err := cli.Parse(args)
	if err != nil {
		return exits.Write(&w.stderr, err)
	}
	return run(env, inv, deps{clock: w.clk})
}

// rows are the work records printed.
func (w *world) rows() []map[string]any {
	w.t.Helper()
	var out []map[string]any
	sc := bufio.NewScanner(bytes.NewReader(w.out.Bytes()))
	for sc.Scan() {
		var m map[string]any
		check(w.t, json.Unmarshal(sc.Bytes(), &m))
		if m["kind"] != "work" {
			w.t.Fatalf("record %s", sc.Text())
		}
		out = append(out, m)
	}
	return out
}

// links is a work record's links.
func links(t *testing.T, r map[string]any) []any {
	t.Helper()
	l, ok := r["links"].([]any)
	if !ok {
		t.Fatalf("links of %v", r)
	}
	return l
}

// failed is the error object of a failing run, which must exit with want.
func (w *world) failed(got, want term.ExitCode) exits.Error {
	w.t.Helper()
	if got != want {
		w.t.Fatalf("exit %d, want %d; stderr %s", got, want, w.stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(w.stderr.String()), "\n")
	e, err := exits.Decode([]byte(lines[len(lines)-1]))
	check(w.t, err)
	if w.out.Len() != 0 {
		w.t.Fatalf("a failed run printed %s", w.out.String())
	}
	return e
}

func (w *world) ledger(team string) state.Work {
	w.t.Helper()
	root, err := homefs.Open(w.layout.State(), homefs.Private)
	check(w.t, err)
	defer func() { check(w.t, root.Close()) }()
	l, err := state.Read(root, w.layout.Seat(w.team(team)).Work(), state.MaxWork, state.DecodeWork)
	check(w.t, err)
	return l
}

// Issue 74: add opens a row with the next id and every field given, list prints the open rows
// oldest first, and the ledger is the seat's work.json, which a later run reads again.
func TestAddThenList(t *testing.T) {
	w := newWorld(t, "alpha")
	if c := w.do("work", "add", "--what", "land the ledger", "--owner", "repo.2+desk.podman", "--waits-on", "CI",
		"--next-check", "+30m", "--link", "https://example.com/pr/1", "--status", "waiting"); c != term.ExitOK {
		t.Fatal(w.stderr.String())
	}
	got := w.rows()
	if len(got) != 1 || got[0]["id"] != "W1" || got[0]["team"] != "alpha" || got[0]["waits_on"] != "CI" || got[0]["status"] != "waiting" ||
		got[0]["next_check_ms"] != float64(wallMS+1_800_000) || got[0]["overdue"] != false || got[0]["opened_ms"] != float64(wallMS) {
		t.Fatalf("add printed %v", got)
	}
	if c := w.do("work", "add", "--what", "ask about the licence"); c != term.ExitOK {
		t.Fatal(w.stderr.String())
	}
	if r := w.rows(); r[0]["id"] != "W2" || r[0]["status"] != "open" || r[0]["owner"] != nil || len(links(t, r[0])) != 0 {
		t.Fatalf("the second add printed %v", r)
	}
	w.clk.StepWall(3_600_000)
	if c := w.do("work", "list"); c != term.ExitOK {
		t.Fatal(w.stderr.String())
	}
	got = w.rows()
	if len(got) != 2 || got[0]["id"] != "W1" || got[1]["id"] != "W2" || got[0]["overdue"] != true || got[1]["overdue"] != false {
		t.Fatalf("list printed %v", got)
	}
	if l := w.ledger("alpha"); l.Next != 3 || len(l.Rows) != 2 {
		t.Fatalf("work.json %+v", l)
	}
}

// Issue 74: update sets only the fields given, an empty value clears one, --link replaces the
// links, and the row's updated time moves; done closes rows, prints them as done, and an id is
// never reused.
func TestUpdateAndDone(t *testing.T) {
	w := newWorld(t, "alpha")
	for _, what := range []string{"one", "two", "three"} {
		if c := w.do("work", "add", "--what", what, "--owner", "o", "--link", "a"); c != term.ExitOK {
			t.Fatal(w.stderr.String())
		}
	}
	w.clk.StepWall(5)
	if c := w.do("work", "update", "W2", "--owner", "", "--waits-on", "a human", "--link", "b", "--link", "c", "--status", "blocked"); c != term.ExitOK {
		t.Fatal(w.stderr.String())
	}
	r := w.rows()[0]
	if r["what"] != "two" || r["owner"] != nil || r["waits_on"] != "a human" || r["status"] != "blocked" || r["updated_ms"] != float64(wallMS+5) ||
		len(links(t, r)) != 2 || links(t, r)[1] != "c" {
		t.Fatalf("update printed %v", r)
	}
	if c := w.do("work", "update", "W2", "--link", ""); c != term.ExitOK || len(links(t, w.rows()[0])) != 0 {
		t.Fatalf("an empty --link did not clear the links: %d %s", c, w.out.String())
	}
	if c := w.do("work", "done", "W1", "W3"); c != term.ExitOK {
		t.Fatal(w.stderr.String())
	}
	if d := w.rows(); len(d) != 2 || d[0]["id"] != "W1" || d[0]["status"] != "done" || d[1]["id"] != "W3" {
		t.Fatalf("done printed %v", d)
	}
	if c := w.do("work", "add", "--what", "four"); c != term.ExitOK || w.rows()[0]["id"] != "W4" {
		t.Fatalf("the next add after done: %s", w.out.String())
	}
	if c := w.do("work", "list"); c != term.ExitOK {
		t.Fatal(w.stderr.String())
	}
	if l := w.rows(); len(l) != 2 || l[0]["id"] != "W2" || l[1]["id"] != "W4" {
		t.Fatalf("list after done printed %v", l)
	}
}

// Issue 74: a missing ledger lists nothing and exits 0; it is written only by a change.
func TestAnEmptyLedgerListsNothing(t *testing.T) {
	w := newWorld(t, "alpha")
	if c := w.do("work", "list"); c != term.ExitOK || w.out.Len() != 0 {
		t.Fatalf("exit %d, %s", c, w.out.String())
	}
	if _, err := os.Stat(w.layout.Seat(w.team("alpha")).Work()); !os.IsNotExist(err) {
		t.Fatalf("list wrote the ledger: %v", err)
	}
}

// Issue 74: each action takes only its own ids and flags (64), a text must be one line within
// its cap (10), an unknown id is 23 and changes nothing, and a full ledger refuses an add (10).
func TestRefusals(t *testing.T) {
	w := newWorld(t, "alpha")
	if c := w.do("work", "add", "--what", "one"); c != term.ExitOK {
		t.Fatal(w.stderr.String())
	}
	before := w.ledger("alpha")
	for _, c := range []struct {
		args []string
		exit term.ExitCode
		code string
	}{
		{[]string{"work", "add"}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "add", "W1", "--what", "x"}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "update", "W1"}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "update", "--what", "x"}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "update", "W1", "W2", "--what", "x"}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "update", "W1", "--what", ""}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "done"}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "done", "W1", "--what", "x"}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "list", "W1"}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "list", "--status", "open"}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "add", "--what", "a\nb"}, exits.ExitRefused, exits.CodeSize},
		{[]string{"work", "add", "--what", strings.Repeat("x", state.MaxWorkWhat+1)}, exits.ExitRefused, exits.CodeSize},
		{[]string{"work", "add", "--what", "x", "--link", "a", "--link", "b", "--link", "c", "--link", "d", "--link", "e"}, exits.ExitRefused, exits.CodeSize},
		{[]string{"work", "add", "--what", "x", "--next-check", ""}, exits.ExitUsage, exits.CodeUsage},
		{[]string{"work", "update", "W9", "--what", "x"}, exits.ExitNotFound, exits.CodeNotFound},
		{[]string{"work", "done", "W1", "W9"}, exits.ExitNotFound, exits.CodeNotFound},
	} {
		e := w.failed(w.do(c.args...), c.exit)
		if e.Code != c.code {
			t.Errorf("%q: code %s, want %s (%s)", c.args, e.Code, c.code, e.Message)
		}
	}
	if after := w.ledger("alpha"); len(after.Rows) != len(before.Rows) || after.Next != before.Next {
		t.Fatalf("a refused run changed the ledger: %+v", after)
	}
	for range state.MaxWorkRows - 1 {
		if c := w.do("work", "add", "--what", "x"); c != term.ExitOK {
			t.Fatal(w.stderr.String())
		}
	}
	if e := w.failed(w.do("work", "add", "--what", "one more"), exits.ExitRefused); e.Code != exits.CodeOpenLimit {
		t.Fatalf("a full ledger: %+v", e)
	}
}

// Issue 74, CL6: two held teams need --team, and each team's ledger is its own seat's.
func TestTwoTeams(t *testing.T) {
	w := newWorld(t, "alpha", "beta")
	if e := w.failed(w.do("work", "list"), exits.ExitUsage); e.Code != exits.CodeAmbiguousTeam {
		t.Fatalf("no --team: %+v", e)
	}
	if c := w.do("work", "add", "--what", "b's", "--team", "beta"); c != term.ExitOK {
		t.Fatal(w.stderr.String())
	}
	if c := w.do("work", "list", "--team", "alpha"); c != term.ExitOK || w.out.Len() != 0 {
		t.Fatalf("alpha's list: %s", w.out.String())
	}
	if c := w.do("work", "list", "--team", "beta"); c != term.ExitOK || w.rows()[0]["team"] != "beta" {
		t.Fatalf("beta's list: %s", w.out.String())
	}
}

// Issue 74: no session is 69; a team whose seat this member does not hold is 78; an unreadable
// ledger is 78 store and is never replaced.
func TestNoSessionNoSeatAndABadLedger(t *testing.T) {
	w := newWorld(t, "alpha")
	if e := w.failed(w.do("work", "list", "--team", "gamma"), exits.ExitConfig); e.Code != exits.CodeBundle {
		t.Fatalf("no seat: %+v", e)
	}
	file := w.layout.Seat(w.team("alpha")).Work()
	check(t, os.WriteFile(file, []byte(`{"v":1,"SECRET":1}`), 0o600))
	for _, args := range [][]string{{"work", "list"}, {"work", "add", "--what", "x"}} {
		if e := w.failed(w.do(args...), exits.ExitConfig); e.Code != exits.CodeStore || strings.Contains(e.Message, "SECRET") {
			t.Fatalf("%q over a bad ledger: %+v", args, e)
		}
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != `{"v":1,"SECRET":1}` {
		t.Fatalf("the bad ledger was replaced: %s %v", data, err)
	}
	delete(w.env, paths.EnvRuntime)
	if e := w.failed(w.do("work", "list"), exits.ExitNoRuntime); e.Code != exits.CodeNoSession {
		t.Fatalf("no session: %+v", e)
	}
}

// Issue 74: a work lock another run holds past every try is 20 not-ready, and nothing changes.
func TestAHeldLedgerIsNotReady(t *testing.T) {
	w := newWorld(t, "alpha")
	root, err := homefs.Open(w.layout.State(), homefs.Private)
	check(t, err)
	defer func() { check(t, root.Close()) }()
	held, err := lock.TakeWork(t.Context(), w.clk, root, w.layout.Seat(w.team("alpha")))
	check(t, err)
	defer func() { check(t, held.Release()) }()
	done := make(chan term.ExitCode, 1)
	go func() { done <- w.do("work", "add", "--what", "x") }()
	for range 2 {
		check(t, w.clk.AwaitDue(t.Context(), 50*time.Millisecond))
		w.clk.Advance(50 * time.Millisecond)
	}
	if e := w.failed(<-done, exits.ExitUnreachable); e.Code != exits.CodeNotReady {
		t.Fatalf("a held ledger: %+v", e)
	}
}
