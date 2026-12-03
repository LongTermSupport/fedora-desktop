package seatadd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// lostOne is member list's answer with one enrolled seat of this checkout's prefix, seat 3,
// enrolled 2 December 2026 10:00 UTC, with no record yet of its last activity (decision 3.1-a).
const lostOne = `{"v":1,"team":"alpha","prefix":"fedora-desktop+local.podman","members":[` +
	`{"handle":"fedora-desktop.3+local.podman","state":"enrolled","enrolled_ms":1796205600000,"last_active_ms":null}]}`

// lostTwo adds seat 5, enrolled the day before and last active that evening.
const lostTwo = `{"v":1,"team":"alpha","prefix":"fedora-desktop+local.podman","members":[` +
	`{"handle":"fedora-desktop.3+local.podman","state":"enrolled","enrolled_ms":1796205600000,"last_active_ms":null},` +
	`{"handle":"fedora-desktop.5+local.podman","state":"enrolled","enrolled_ms":1796119200000,"last_active_ms":1796151600000}]}`

// asking is a world at a terminal whose person answers pick with the row (and tag) returned by
// answer; each question's heading and spec is kept.
type asking struct {
	*world
	headings []ui.Heading
	specs    []ui.PickSpec
	answer   func(ui.PickSpec) (ui.Picked, error)
}

func newAsking(t *testing.T, listDoc string) *asking {
	t.Helper()
	w := &asking{world: newWorld(t)}
	w.sudo.listDoc = listDoc
	w.interactive = true
	w.pick = func(_ context.Context, h ui.Heading, s ui.PickSpec) (ui.Picked, error) {
		w.headings, w.specs = append(w.headings, h), append(w.specs, s)
		return w.answer(s)
	}
	return w
}

func mustHandle(t *testing.T, s string) proto.Handle {
	t.Helper()
	h, ok := proto.ParseHandle(s)
	if !ok {
		t.Fatalf("handle %q", s)
	}
	return h
}

// row answers the row named, with its tag.
func row(name string) func(ui.PickSpec) (ui.Picked, error) {
	return func(s ui.PickSpec) (ui.Picked, error) {
		i := slices.Index(s.Rows, name)
		if i < 0 {
			return ui.Picked{}, errors.New("no row " + name)
		}
		return ui.Picked{Row: name, Tag: s.Tags[i]}, nil
	}
}

// SPEC-seat-add S29, S31: an add lists the seats under this checkout's prefix first (member list
// through the same sudo); a lost seat is offered at a terminal in words, its enrolment told and
// a last activity with no record yet said as such (never "never"), with the two named rows. "Add a new
// seat" goes on to issue the next seat; the lost one is not touched.
func TestAddAsksAboutALostSeatAndAddsANewOne(t *testing.T) {
	w := newAsking(t, lostOne)
	w.answer = row("Add a new seat")
	w.sudo.chosen = "4"
	if code := w.run("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	wantList := []string{paths.AdminBinaryPath, "member", "list", "--team", "alpha", "--prefix", "fedora-desktop+local.podman"}
	if len(w.sudo.lists) != 1 || !slices.Equal(w.sudo.lists[0], wantList) {
		t.Errorf("lists %q, want %q", w.sudo.lists, wantList)
	}
	if len(w.specs) != 1 {
		t.Fatalf("%d questions, want one", len(w.specs))
	}
	s := w.specs[0]
	if !slices.Equal(s.Rows, []string{"Recover that seat", "Add a new seat"}) {
		t.Errorf("rows %q", s.Rows)
	}
	for _, words := range []string{
		"A seat of team alpha for this repository on this machine was enrolled on 2 December 2026 at 10:00 UTC",
		"and has no record yet of when it was last active",
		"but its credential is not on this machine. Give it a new credential? It keeps its history; anything still signed in with the old credential is signed out.",
	} {
		if !strings.Contains(s.Header, words) {
			t.Errorf("the question does not say %q:\n%s", words, s.Header)
		}
	}
	if strings.Contains(s.Header, "never") || strings.Contains(s.Header, "fedora-desktop.3") || strings.Contains(s.Header, "seat 3") {
		t.Errorf("the question says never, or names the seat's number or handle:\n%s", s.Header)
	}
	if crumbs := w.headings[0].Crumbs; !slices.Equal(crumbs, []string{"Teams", "alpha", "Add a seat"}) {
		t.Errorf("heading %q", crumbs)
	}
	if len(w.sudo.reissues) != 0 || len(w.sudo.calls) != 1 || w.out.String() != "4@alpha\n" {
		t.Errorf("reissues %q, adds %q, out %q", w.sudo.reissues, w.sudo.calls, w.out.String())
	}
	w.noSecretShown()
}

// SPEC-seat-add S32 (Task 3.3): "Recover that seat" reissues that handle (member reissue with a
// password, no add) and places the answer in this checkout's pool; the seat to launch is the
// recovered one's.
func TestAddRecoversALostSeat(t *testing.T) {
	w := newAsking(t, lostOne)
	w.answer = row("Recover that seat")
	w.placeAs = "fedora-desktop.3+local.podman"
	if code := w.run("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	want := []string{paths.AdminBinaryPath, "member", "reissue", "--team", "alpha", "--handle", "fedora-desktop.3+local.podman", "--credential", "password"}
	if len(w.sudo.reissues) != 1 || !slices.Equal(w.sudo.reissues[0], want) {
		t.Errorf("reissues %q, want %q", w.sudo.reissues, want)
	}
	if len(w.sudo.calls) != 0 {
		t.Errorf("a new seat was issued too: %q", w.sudo.calls)
	}
	if string(w.placed) != issuedAnswer("fedora-desktop.3+local.podman")+"\n" || w.out.String() != "3@alpha\n" {
		t.Errorf("placed %q, out %q", w.placed, w.out.String())
	}
	if !strings.Contains(w.err.String(), "Giving a seat of team alpha a new credential on this machine...") {
		t.Errorf("no note of the recovery:\n%s", w.err.String())
	}
	w.noSecretShown()
}

// A reissue that answers another handle, fails, or cannot be placed is 1; a placement that
// fails says the seat was given a new credential, and that a run again offers it again (S28).
func TestAddRecoverFailures(t *testing.T) {
	for name, spoil := range map[string]func(*asking){
		"another handle": func(w *asking) {
			w.sudo.reissueRes = execx.Result{Stdout: []byte(issuedAnswer("fedora-desktop.9+local.podman") + "\n")}
		},
		"refused": func(w *asking) {
			w.sudo.reissueErr = errors.New("exit status 70")
			w.sudo.reissueRes = execx.Result{Stdout: []byte("{}\n"), Stderr: []byte("teamchat-admin: the member is parked\n")}
		},
		"not placed": func(w *asking) { w.placeErr = errors.New("the seat store is busy") },
	} {
		w := newAsking(t, lostOne)
		w.answer = row("Recover that seat")
		w.placeAs = "fedora-desktop.3+local.podman"
		spoil(w)
		if code := w.run("alpha"); code != term.ExitFailure {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		if w.out.Len() != 0 {
			t.Errorf("%s: stdout %q", name, w.out.String())
		}
		if name == "refused" && !strings.Contains(w.err.String(), "the member is parked") {
			t.Errorf("%s: stderr lacks teamchat-admin's reason:\n%s", name, w.err.String())
		}
		if name == "not placed" && !strings.Contains(w.err.String(), "Run ccy-teams seats add alpha again at a terminal; it offers to recover that seat") {
			t.Errorf("%s: stderr:\n%s", name, w.err.String())
		}
		w.noSecretShown()
	}
}

// S31: several lost seats are one row each, told apart by enrolment and last activity, never by
// number; the row picked is the one recovered.
func TestAddOffersEachLostSeat(t *testing.T) {
	w := newAsking(t, lostTwo)
	w.answer = row("Recover the seat enrolled on 1 December 2026 at 10:00 UTC, last active on 1 December 2026 at 19:00 UTC")
	w.placeAs = "fedora-desktop.5+local.podman"
	if code := w.run("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s; asked %+v", code, w.err.String(), w.specs)
	}
	wantRows := []string{
		"Recover the seat enrolled on 2 December 2026 at 10:00 UTC, last active: no record yet",
		"Recover the seat enrolled on 1 December 2026 at 10:00 UTC, last active on 1 December 2026 at 19:00 UTC",
		"Add a new seat",
	}
	if !slices.Equal(w.specs[0].Rows, wantRows) {
		t.Errorf("rows %q", w.specs[0].Rows)
	}
	if !strings.Contains(w.specs[0].Header, "2 seats of team alpha for this repository on this machine are enrolled, but their credentials are not on this machine. Give one a new credential?") {
		t.Errorf("header:\n%s", w.specs[0].Header)
	}
	if len(w.sudo.reissues) != 1 || argAfter(w.sudo.reissues[0], "--handle") != "fedora-desktop.5+local.podman" || w.out.String() != "5@alpha\n" {
		t.Errorf("reissues %q, out %q", w.sudo.reissues, w.out.String())
	}
}

// S30: a seat this checkout's pool holds, or another checkout's on this machine, is never
// offered: with no lost seat nothing is asked and a new seat is added.
func TestAddNeverOffersAHeldSeat(t *testing.T) {
	w := newAsking(t, lostTwo)
	w.answer = func(ui.PickSpec) (ui.Picked, error) { return ui.Picked{}, errors.New("asked") }
	w.pool("fedora-desktop.3+local.podman")
	w.otherPool("fedora-desktop.5+local.podman")
	w.sudo.chosen = "6"
	if code := w.run("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if len(w.specs) != 0 || len(w.sudo.reissues) != 0 || w.out.String() != "6@alpha\n" {
		t.Errorf("asked %d, reissues %q, out %q", len(w.specs), w.sudo.reissues, w.out.String())
	}
}

// S33, S36: headless with a lost seat nothing is chosen: 78 in S33's words, nothing issued. A
// leave at the question is 130 and a failed question 1, both with nothing issued.
func TestAddLostSeatWithNoChoice(t *testing.T) {
	headless := newAsking(t, lostOne)
	headless.interactive = false
	if code := headless.run("alpha"); code != term.ExitConfig {
		t.Errorf("headless: exit %d, want 78", code)
	}
	if !strings.Contains(headless.err.String(), "ccy-teams seats add: a seat of team alpha this checkout used before is enrolled but not on this machine. "+
		"Run ccy-teams seats add alpha at a terminal to choose: recover it, or add a new one\n") {
		t.Errorf("headless: stderr:\n%s", headless.err.String())
	}
	for name, answer := range map[string]struct {
		err  error
		want term.ExitCode
	}{"leave": {ui.ErrLeave, term.ExitCancelled}, "broken": {errors.New("no fzf"), term.ExitFailure}} {
		w := newAsking(t, lostOne)
		w.answer = func(ui.PickSpec) (ui.Picked, error) { return ui.Picked{}, answer.err }
		if code := w.run("alpha"); code != answer.want {
			t.Errorf("%s: exit %d, want %d", name, code, answer.want)
		}
		if len(w.sudo.calls)+len(w.sudo.reissues) != 0 || w.placed != nil {
			t.Errorf("%s: issued %q %q", name, w.sudo.calls, w.sudo.reissues)
		}
	}
	if len(headless.sudo.calls)+len(headless.sudo.reissues) != 0 || headless.placed != nil {
		t.Errorf("headless: issued %q %q", headless.sudo.calls, headless.sudo.reissues)
	}
}

// A list that fails or is not this checkout's stops the add before anything is issued (1): a
// seat is never classified from a list that was not read.
func TestAddStopsOnAFailedList(t *testing.T) {
	for name, spoil := range map[string]func(*fakeSudo){
		"failed": func(s *fakeSudo) { s.listErr = errors.New("exit status 1") },
		"another team": func(s *fakeSudo) {
			s.listDoc = `{"v":1,"team":"beta","prefix":"fedora-desktop+local.podman","members":[]}`
		},
	} {
		w := newWorld(t)
		spoil(w.sudo)
		if code := w.run("alpha"); code != term.ExitFailure {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		if len(w.sudo.calls) != 0 || w.placed != nil {
			t.Errorf("%s: issued %q", name, w.sudo.calls)
		}
		if !strings.Contains(w.err.String(), "the seats of team alpha this checkout used before could not be listed") {
			t.Errorf("%s: stderr:\n%s", name, w.err.String())
		}
	}
}

// S37: a launch takes the same path; its question has the launch's heading, and headless it is
// refused 78 in S33's words.
func TestNewSeatAsksAboutALostSeat(t *testing.T) {
	w := newAsking(t, lostOne)
	w.answer = row("Recover that seat")
	w.placeAs = "fedora-desktop.3+local.podman"
	var said []string
	newSeat := w.adder().NewSeat(func() (string, error) { return w.checkout, nil }, func(s string) { said = append(said, s) })
	got, code := newSeat(context.Background(), "alpha", "podman")
	if code != term.ExitOK || got != "3@alpha" {
		t.Fatalf("%q %d; said %q", got, code, said)
	}
	if crumbs := w.headings[0].Crumbs; !slices.Equal(crumbs, []string{"New session", "Team alpha"}) {
		t.Errorf("heading %q", crumbs)
	}
	w.interactive = false
	said = nil
	if _, code = newSeat(context.Background(), "alpha", "podman"); code != term.ExitConfig ||
		!strings.Contains(strings.Join(said, "\n"), "this checkout used before is enrolled but not on this machine") {
		t.Errorf("headless launch: %d, said %q", code, said)
	}
	w.interactive = true
	w.answer = func(ui.PickSpec) (ui.Picked, error) { return ui.Picked{}, ui.ErrLeave }
	if _, code = newSeat(context.Background(), "alpha", "podman"); code != term.ExitCancelled {
		t.Errorf("a launch leaving the question: %d, want 130", code)
	}
}

// S29, S32 over a route: the list and the reissue are member serve's list and reissue requests,
// after one route check and one rule probe for the whole run.
func TestSSHIssuerListsAndReissues(t *testing.T) {
	w := newSSHWorld(t)
	w.list = `{"v":1,"team":"alpha","prefix":"fedora-desktop+local.podman","members":[]}`
	s := &SSHIssuer{Runner: w.fake, Route: route}
	doc, err := s.List(context.Background(), alpha(t), mustPrefix(t, "fedora-desktop+local.podman"))
	if err != nil || string(doc) != w.list+"\n" {
		t.Fatalf("list %q %v", doc, err)
	}
	h := "fedora-desktop.3+local.podman"
	if doc, err = s.Reissue(context.Background(), alpha(t), mustHandle(t, h)); err != nil || string(doc) != issuedAnswer(h)+"\n" {
		t.Fatalf("reissue %q %v", doc, err)
	}
	want := [][]string{routeCheckArgv, ruleProbeArgv, serveArgv, serveArgv}
	if got := w.argvs(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("ssh ran\n%q\nwant\n%q", got, want)
	}
	wantReqs := []string{
		`{"v":1,"op":"list","team":"alpha","prefix":"fedora-desktop+local.podman"}`,
		`{"v":1,"op":"reissue","team":"alpha","handle":"fedora-desktop.3+local.podman"}`,
	}
	for i, req := range w.requests {
		if string(req) != wantReqs[i] {
			t.Errorf("request %d\n%s\nwant\n%s", i, req, wantReqs[i])
		}
	}
}

// Over a route, a reissue that fails clears its stdout and says ssh's exit and last line.
func TestSSHIssuerReissueFailure(t *testing.T) {
	w := newSSHWorld(t)
	partial := []byte(`{"bundle":{"secret":"` + answerMark + `"}}`)
	w.fake.OnFunc(serveArgv, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{ExitCode: 70, Stdout: partial, Stderr: []byte("teamchat-admin: parked\n")}, nil
	})
	_, err := (&SSHIssuer{Runner: w.fake, Route: route}).Reissue(context.Background(), alpha(t), mustHandle(t, "fedora-desktop.3+local.podman"))
	if err == nil || strings.Contains(err.Error(), answerMark) || !strings.Contains(err.Error(), "parked") {
		t.Errorf("err %v", err)
	}
	if strings.Contains(string(partial), answerMark) {
		t.Error("stdout was not cleared")
	}
}

// S27 on the recovery: the reissued document reaches no argv and no stream, and is cleared once
// placed; S34: no refusal of the recovery names a handle.
func TestRecoverKeepsTheCredentialOff(t *testing.T) {
	w := newAsking(t, lostOne)
	w.answer = row("Recover that seat")
	w.placeAs = "fedora-desktop.3+local.podman"
	answer := []byte(issuedAnswer("fedora-desktop.3+local.podman") + "\n")
	w.sudo.reissueRes = execx.Result{Stdout: answer}
	if code := w.run("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if strings.Contains(string(answer), answerMark) {
		t.Error("the reissued document was not cleared")
	}
	for _, argv := range slices.Concat(w.sudo.lists, w.sudo.reissues, w.sudo.calls) {
		if strings.Contains(strings.Join(argv, " "), answerMark) {
			t.Errorf("argv holds the credential: %q", argv)
		}
	}
	w.noSecretShown()

	for name, spoil := range map[string]func(*asking){
		"another handle": func(w *asking) {
			w.sudo.reissueRes = execx.Result{Stdout: []byte(issuedAnswer("fedora-desktop.9+local.podman") + "\n")}
		},
		"not a document":  func(w *asking) { w.sudo.reissueRes = execx.Result{Stdout: []byte("not json\n")} },
		"placed as other": func(w *asking) { w.placeAs = "fedora-desktop.9+local.podman" },
	} {
		w := newAsking(t, lostOne)
		w.answer = row("Recover that seat")
		w.placeAs = "fedora-desktop.3+local.podman"
		spoil(w)
		if code := w.run("alpha"); code != term.ExitFailure {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		if strings.Contains(w.err.String(), "fedora-desktop.") {
			t.Errorf("%s: the refusal names a handle:\n%s", name, w.err.String())
		}
		if name == "not a document" && !strings.Contains(w.err.String(), "its answer is not a document") {
			t.Errorf("%s: stderr:\n%s", name, w.err.String())
		}
		w.noSecretShown()
	}
}

// A list or reissue that fails says what was not done, never "nothing was issued".
func TestFailedListAndReissueSayWhatWasNotDone(t *testing.T) {
	w := newWorld(t)
	w.sudo.listErr = errors.New("exit status 1")
	if code := w.run("alpha"); code != term.ExitFailure || !strings.Contains(w.err.String(), "nothing was listed") ||
		strings.Contains(w.err.String(), "nothing was issued") {
		t.Errorf("list: exit %d, stderr:\n%s", code, w.err.String())
	}
	r := newAsking(t, lostOne)
	r.answer = row("Recover that seat")
	r.sudo.reissueErr = errors.New("exit status 70")
	r.sudo.reissueRes = execx.Result{Stdout: []byte("{}\n"), Stderr: []byte("teamchat-admin: refused\n")}
	if code := r.run("alpha"); code != term.ExitFailure || !strings.Contains(r.err.String(), "no new credential was given") ||
		strings.Contains(r.err.String(), "nothing was issued") {
		t.Errorf("reissue: exit %d, stderr:\n%s", code, r.err.String())
	}
}
