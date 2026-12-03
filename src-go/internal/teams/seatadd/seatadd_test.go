package seatadd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/placeissued"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// answerMark stands for the seat's password in member add's answer, so no stream may show it.
const answerMark = "ISSUED-ANSWER-MARK"

// issuedAnswer is member add's answer for handle: the document naming the handle the serving
// side chose, with the bundle that carries the password.
func issuedAnswer(handle string) string {
	return `{"v":1,"changed":[],"handle":"` + handle + `","bundle":{"secret":"` + answerMark + `"}}`
}

// fakeSudo answers each Capture from first while it lasts (one answer per call), then res and
// captureErr; with no res set, it answers the issue of seat chosen (default 1) under the
// prefix asked. argv is the last add's, calls every add's. member list and member reissue are
// answered apart: list by listDoc (an empty list for the prefix asked when unset) and listErr,
// reissue by reissueRes and reissueErr (the handle's issued answer when unset).
type fakeSudo struct {
	readyErr   error
	res        execx.Result
	captureErr error
	first      []sudoAnswer
	chosen     string
	readied    bool
	argv       []string
	calls      [][]string
	listDoc    string
	listErr    error
	lists      [][]string
	reissueRes execx.Result
	reissueErr error
	reissues   [][]string
}

// argAfter is the value after flag in argv.
func argAfter(argv []string, flag string) string {
	return argv[slices.Index(argv, flag)+1]
}

// chosenHandle is the handle the fake serving side chose for argv's prefix.
func (s *fakeSudo) chosenHandle(argv []string) string {
	seat := s.chosen
	if seat == "" {
		seat = "1"
	}
	return strings.Replace(argv[slices.Index(argv, "--prefix")+1], "+", "."+seat+"+", 1)
}

type sudoAnswer struct {
	res execx.Result
	err error
}

func (s *fakeSudo) Ready(context.Context, string) error {
	s.readied = true
	return s.readyErr
}

func (s *fakeSudo) Capture(_ context.Context, argv ...string) (execx.Result, error) {
	switch argv[2] {
	case "list":
		s.lists = append(s.lists, argv)
		doc := s.listDoc
		if doc == "" {
			doc = `{"v":1,"team":"` + argAfter(argv, "--team") + `","prefix":"` + argAfter(argv, "--prefix") + `","members":[]}`
		}
		return execx.Result{Stdout: []byte(doc + "\n")}, s.listErr
	case "reissue":
		s.reissues = append(s.reissues, argv)
		if s.reissueRes.Stdout == nil && s.reissueErr == nil {
			return execx.Result{Stdout: []byte(issuedAnswer(argAfter(argv, "--handle")) + "\n")}, nil
		}
		return s.reissueRes, s.reissueErr
	}
	s.argv = argv
	s.calls = append(s.calls, argv)
	if len(s.first) > 0 {
		a := s.first[0]
		s.first = s.first[1:]
		return a.res, a.err
	}
	if s.res.Stdout == nil && s.res.Stderr == nil && s.captureErr == nil {
		return execx.Result{Stdout: []byte(issuedAnswer(s.chosenHandle(argv)) + "\n")}, nil
	}
	return s.res, s.captureErr
}

// stateRefusal is what `teamchat-admin member add` answers, exit 70, when the handle it was asked
// for is already in the roster in state: its document's error object names the handle and the
// state (SPEC-seat-add S24), and stderr has its words.
func stateRefusal(handle, state string) sudoAnswer {
	return sudoAnswer{
		res: execx.Result{
			Stdout: []byte(`{"v":1,"changed":[],"error":{"class":"state","handle":"` + handle + `","state":"` + state + `"}}` + "\n"),
			Stderr: []byte("teamchat-admin: member " + handle + " is " + state + "\n"),
		},
		err: errors.New("exit status 70"),
	}
}

type world struct {
	t        *testing.T
	checkout string
	env      map[string]string
	record   status.Record
	found    bool
	origin   string
	site     string
	sudo     *fakeSudo
	placed   []byte
	deps     placeissued.Deps
	placeErr error
	placeAs  string
	life     error
	noLife   bool
	route    string
	// interactive and pick are the launch's terminal and its question (NewSeat).
	interactive bool
	pick        func(context.Context, ui.Heading, ui.PickSpec) (ui.Picked, error)
	remote      *sshWorld
	out, err    bytes.Buffer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	root := t.TempDir()
	checkout := filepath.Join(root, "My Checkout")
	if err := os.MkdirAll(checkout, 0o700); err != nil {
		t.Fatal(err)
	}
	return &world{
		t: t, checkout: checkout,
		env:    map[string]string{"HOME": root, "XDG_STATE_HOME": filepath.Join(root, "state"), "XDG_RUNTIME_DIR": filepath.Join(root, "run")},
		record: status.Record{Team: alpha(t)}, found: true,
		origin: "git@github.com:owner/Fedora-Desktop.git",
		sudo:   &fakeSudo{},
		remote: newSSHWorld(t),
	}
}

func alpha(t *testing.T) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// pool gives the checkout a pool seat directory of team alpha.
func (w *world) pool(name string) {
	w.t.Helper()
	store, key, _, err := system.Here(w.getenv, func() (string, error) { return w.checkout, nil })
	if err != nil {
		w.t.Fatal(err)
	}
	seatName, err := paths.ParseSeatName(name)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := os.MkdirAll(store.PoolSeat(key, alpha(w.t), seatName).Dir(), 0o700); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) member(handle, state string) {
	w.record.Members = append(w.record.Members, status.Member{Handle: handle, State: state})
}

func (w *world) getenv(k string) string { return w.env[k] }

func (w *world) run(args ...string) term.ExitCode {
	return w.cmd().Run(context.Background(), args)
}

func (w *world) cmd() *Cmd {
	return &Cmd{
		Stdout: &w.out, Stderr: &w.err,
		Getwd: func() (string, error) { return w.checkout, nil },
		Adder: w.adder(),
	}
}

func (w *world) adder() *Adder {
	var where func(paths.TeamID) (system.Where, error)
	if !w.noLife {
		where = func(paths.TeamID) (system.Where, error) {
			switch {
			case w.found:
				return system.Where{Here: true}, nil
			case w.life != nil:
				return system.Where{}, w.life
			}
			return system.Where{Route: w.route}, nil
		}
	}
	return &Adder{
		Getenv:      w.getenv,
		Where:       where,
		HostVars:    "inventory/host_vars/this-machine.yml",
		SSH:         w.remote.fake,
		Interactive: func() bool { return w.interactive },
		Pick: func(ctx context.Context, h ui.Heading, s ui.PickSpec) (ui.Picked, error) {
			if w.pick == nil {
				return ui.Picked{}, errors.New("a question was asked where none is expected")
			}
			return w.pick(ctx, h, s)
		},
		Origin: func(_ context.Context, dir string) (string, error) {
			if dir != w.checkout {
				w.t.Errorf("origin asked of %s, not the checkout", dir)
			}
			return w.origin, nil
		},
		Site:   func() (string, error) { return w.site, nil },
		Issuer: SudoIssuer{Sudo: w.sudo},
		Place: func(_ context.Context, d placeissued.Deps, doc io.Reader) (placeissued.Placed, error) {
			data, err := io.ReadAll(doc)
			if err != nil {
				return placeissued.Placed{}, err
			}
			w.placed, w.deps = data, d
			if w.placeErr != nil {
				return placeissued.Placed{}, w.placeErr
			}
			name := w.placeAs
			if name == "" {
				name = w.sudo.chosenHandle(w.sudo.argv)
			}
			seatName, err := paths.ParseSeatName(name)
			if err != nil {
				return placeissued.Placed{}, err
			}
			return placeissued.Placed{Team: alpha(w.t), Seat: seatName}, nil
		},
	}
}

func (w *world) noSecretShown() {
	w.t.Helper()
	if strings.Contains(w.out.String()+w.err.String(), answerMark) {
		w.t.Errorf("the issued document reached a stream:\n%s\n%s", w.out.String(), w.err.String())
	}
}

// The seat's prefix is derived, never typed: repo from origin, site from teamchat_site (local when
// undeclared), type podman; the number is the serving side's choice (`--seat next`, SPEC-seat-add
// S20). It is issued by one password sudo and the answer goes straight into this checkout's
// pool, never to a screen; no note names the seat's number or handle (S34).
func TestAddDerivesIssuesAndPlaces(t *testing.T) {
	w := newWorld(t)
	if code := w.run("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	want := []string{
		paths.AdminBinaryPath, "member", "add", "--team", "alpha", "--prefix", "fedora-desktop+local.podman",
		"--seat", "next", "--kind", "podman", "--human-text", "false", "--credential", "password",
	}
	if !slices.Equal(w.sudo.argv, want) {
		t.Errorf("argv %q\nwant %q", w.sudo.argv, want)
	}
	if string(w.placed) != issuedAnswer("fedora-desktop.1+local.podman")+"\n" {
		t.Errorf("placed %q, want member add's answer", w.placed)
	}
	if strings.Contains(w.err.String(), "fedora-desktop.1+local.podman") {
		t.Errorf("a note names the handle:\n%s", w.err.String())
	}
	_, key, state, err := system.Here(w.getenv, func() (string, error) { return w.checkout, nil })
	if err != nil {
		t.Fatal(err)
	}
	if w.deps.Checkout != key || w.deps.StateHome != state || w.deps.RuntimeDir != w.env["XDG_RUNTIME_DIR"] {
		t.Errorf("placed into %+v, want this checkout's pool", w.deps)
	}
	if w.out.String() != "1@alpha\n" {
		t.Errorf("stdout %q, want the seat to launch", w.out.String())
	}
	for _, s := range []string{"Issuing a new seat of team alpha on this machine", "Launch it here: ccy --teams alpha"} {
		if !strings.Contains(w.err.String(), s) {
			t.Errorf("stderr does not say %q:\n%s", s, w.err.String())
		}
	}
	w.noSecretShown()
}

// SPEC-seat-add S20 (Plan 00269 Task 2.1): the serving side chooses the number under its team
// lock; the add names only the seat parts this checkout's pool holds (a launch chooses by seat
// part alone) as --avoid, sorted, and reads no roster to choose.
func TestAddLetsTheServingSideChoose(t *testing.T) {
	w := newWorld(t)
	w.pool("fedora-desktop.4+elsewhere.podman")
	w.pool("fedora-desktop.2+local.host")
	w.member("fedora-desktop.1+local.podman", "enrolled")
	w.sudo.chosen = "3"
	if code := w.run("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	argv := strings.Join(w.sudo.argv, " ")
	if !strings.Contains(argv, "--seat next --avoid 2,4 ") {
		t.Errorf("argv %q, want --seat next --avoid 2,4", argv)
	}
	if w.out.String() != "3@alpha\n" {
		t.Errorf("stdout %q, want the seat the serving side chose", w.out.String())
	}
}

// SPEC-seat-add S22: the document must name a handle under this checkout's prefix whose seat part
// it did not avoid; any other answer (another prefix, an avoided seat, no handle, not JSON) is
// refused (1) and nothing is placed.
func TestAddRefusesAnAnswerThatIsNotThisCheckouts(t *testing.T) {
	for name, stdout := range map[string]string{
		"another prefix":  issuedAnswer("other.1+local.podman"),
		"an avoided seat": issuedAnswer("fedora-desktop.2+local.podman"),
		"no handle":       `{"v":1,"changed":[],"bundle":{"secret":"` + answerMark + `"}}`,
		"not JSON":        answerMark,
	} {
		w := newWorld(t)
		w.pool("fedora-desktop.2+local.podman")
		w.sudo.res = execx.Result{Stdout: []byte(stdout + "\n")}
		if code := w.run("alpha"); code != term.ExitFailure {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		if w.placed != nil {
			t.Errorf("%s: placed %q", name, w.placed)
		}
		if !strings.Contains(w.err.String(), "answered a seat that is not this checkout's") {
			t.Errorf("%s: stderr does not say why:\n%s", name, w.err.String())
		}
		w.noSecretShown()
	}
}

func TestAddSiteAndRepoSources(t *testing.T) {
	w := newWorld(t)
	w.site, w.origin = "desk", ""
	if code := w.run("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if got := w.sudo.argv[slices.Index(w.sudo.argv, "--prefix")+1]; got != "my-checkout+desk.podman" {
		t.Errorf("prefix %s, want the declared site and the checkout's base name", got)
	}
}

// --host is a host cc seat: type and kind host, launched with cc. --human-text issues a seat
// that takes the humans' text (a worker seat does not by default, the owner's word).
func TestAddHostSeat(t *testing.T) {
	w := newWorld(t)
	if code := w.run("--host", "alpha", "--human-text"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	argv := strings.Join(w.sudo.argv, " ")
	for _, s := range []string{"--prefix fedora-desktop+local.host", "--kind host", "--human-text true"} {
		if !strings.Contains(argv, s) {
			t.Errorf("argv %q lacks %q", argv, s)
		}
	}
	if !strings.Contains(w.err.String(), "Launch it here: cc --teams alpha") {
		t.Errorf("stderr does not name the cc launch:\n%s", w.err.String())
	}
}

// SPEC-seat-add S11: a team with no status record here and no entry in the host_vars is refused
// 78, naming the served_by entry to add and the host_vars file, never a hand pipe. Nothing runs.
func TestAddRefusesAnUndeclaredTeam(t *testing.T) {
	w := newWorld(t)
	w.found = false
	if code := w.run("alpha"); code != term.ExitConfig {
		t.Fatalf("exit %d, want 78", code)
	}
	if w.sudo.readied || w.sudo.argv != nil || len(w.remote.fake.Calls()) != 0 {
		t.Error("an issue was tried for an undeclared team")
	}
	got := w.err.String()
	want := "team alpha has no status record on this machine and host_vars does not say which machine serves it. " +
		"Add served_by: <ssh host> to its teamchat_teams entry in inventory/host_vars/this-machine.yml, then run this again"
	if !strings.Contains(got, want) || strings.Contains(got, "place-issued") || strings.Contains(got, "|") {
		t.Errorf("the refusal:\n%s", got)
	}
}

// S8, S13: a team declared served_by is issued over that route (SSHIssuer), never through local
// sudo, and the answer is placed in this checkout's pool; the note names the serving host.
func TestAddIssuesOverTheDeclaredRoute(t *testing.T) {
	w := newWorld(t)
	w.found, w.route, w.placeAs = false, route, "fedora-desktop.1+local.podman"
	if code := w.run("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d; stderr:\n%s", code, w.err.String())
	}
	if w.sudo.readied || w.sudo.argv != nil {
		t.Error("local sudo was used for a team served elsewhere")
	}
	if n := len(w.remote.fake.Calls()); n != 4 {
		t.Errorf("%d ssh commands, want the check, the probe, the list and the issue (one check for both)", n)
	}
	if !bytes.Contains(w.placed, []byte(answerMark)) {
		t.Errorf("the answer was not placed: %q", w.placed)
	}
	if !strings.Contains(w.err.String(), "Issuing a new seat of team alpha on the serving host (serve-host)...") || w.out.String() != "1@alpha\n" {
		t.Errorf("out %q err %q", w.out.String(), w.err.String())
	}
	w.noSecretShown()
}

// S14, S36: a serving host with no sudoers rule is 78; a route down is 1. Nothing is placed.
func TestAddOverARouteRefusals(t *testing.T) {
	for _, tc := range []struct {
		argv []string
		code int
		want term.ExitCode
	}{{ruleProbeArgv, 1, term.ExitConfig}, {routeCheckArgv, 255, term.ExitFailure}} {
		w := newWorld(t)
		w.found, w.route = false, route
		w.remote.fake.On(tc.argv, execx.Result{ExitCode: tc.code, Stderr: []byte("refused\n")})
		if code := w.run("alpha"); code != tc.want {
			t.Errorf("%q exit %d: exit %d, want %d; stderr:\n%s", tc.argv, tc.code, code, tc.want, w.err.String())
		}
		if w.placed != nil {
			t.Error("a seat was placed")
		}
	}
}

// Register R59: a team with no status record that the host_vars declare absent was removed from
// this machine, not served on another: the refusal (78) names the removal, never the
// cross-machine pipe. No sudo. With no lifecycle wired the add fails rather than guess.
func TestAddRefusesARemovedTeamNamingTheRemoval(t *testing.T) {
	w := newWorld(t)
	w.found = false
	w.life = fmt.Errorf("%w: team alpha was removed from this machine", system.ErrTeamGone)
	if code := w.run("alpha"); code != term.ExitConfig {
		t.Fatalf("exit %d, want 78", code)
	}
	if w.sudo.readied || w.sudo.argv != nil {
		t.Error("sudo was used for a removed team")
	}
	if got := w.err.String(); !strings.Contains(got, "was removed from this machine") || strings.Contains(got, "place-issued") {
		t.Errorf("the refusal does not name the removal:\n%s", got)
	}
	newSeat := w.adder().NewSeat(func() (string, error) { return w.checkout, nil }, func(string) {})
	if _, code := newSeat(context.Background(), "alpha", "podman"); code != term.ExitConfig {
		t.Errorf("the chooser's new seat of a removed team: exit %d, want 78", code)
	}
	w.life, w.noLife = nil, true
	if code := w.run("alpha"); code != term.ExitFailure {
		t.Errorf("an add with no lifecycle wired: exit %d, want 1", code)
	}
}

func TestAddStopsWhenSudoIsNotGiven(t *testing.T) {
	w := newWorld(t)
	w.sudo.readyErr = errors.New("no password")
	if code := w.run("alpha"); code != term.ExitFailure {
		t.Fatalf("exit %d, want 1", code)
	}
	if w.sudo.argv != nil || w.placed != nil {
		t.Error("issued or placed without sudo")
	}
}

// A refused issue says teamchat-admin's own words and never what it wrote on stdout.
func TestAddReportsAFailedIssue(t *testing.T) {
	w := newWorld(t)
	w.sudo.captureErr = errors.New("exit status 70")
	w.sudo.res.Stderr = []byte("teamchat-admin: the seat number is taken\n")
	if code := w.run("alpha"); code != term.ExitFailure {
		t.Fatalf("exit %d, want 1", code)
	}
	if w.placed != nil {
		t.Error("placed after a failed issue")
	}
	if !strings.Contains(w.err.String(), "the seat number is taken") {
		t.Errorf("stderr lacks teamchat-admin's reason:\n%s", w.err.String())
	}
	w.noSecretShown()
}

// A refusal is reported as it is (1) and nothing is asked again: with the number chosen under the
// serving side's lock no add races another (SPEC-seat-add S20, which retired S25's retry), so a
// state refusal, a refusal with no error object or of another class is no cue to choose again,
// and a document holding a bundle beside its failure is never parsed.
func TestAddDoesNotAskAgainOnARefusal(t *testing.T) {
	for name, first := range map[string]sudoAnswer{
		"a state refusal": stateRefusal("fedora-desktop.1+local.podman", "enrolled"),
		"no error object": {res: execx.Result{Stdout: []byte(`{"v":1,"changed":[]}` + "\n"), Stderr: []byte("teamchat-admin: refused\n")}, err: errors.New("exit status 70")},
		"another class":   {res: execx.Result{Stdout: []byte(`{"v":1,"changed":[],"error":{"class":"refused"}}` + "\n"), Stderr: []byte("teamchat-admin: refused\n")}, err: errors.New("exit status 70")},
		// An issue whose status refresh failed prints its bundle beside the failure: never parsed.
		"a bundle beside it": {res: execx.Result{
			Stdout: []byte(`{"v":1,"changed":[],"bundle":{"secret":"` + answerMark + `"},"error":{"class":"state","handle":"fedora-desktop.1+local.podman","state":"enrolled"}}` + "\n"),
			Stderr: []byte("teamchat-admin: the status record\n"),
		}, err: errors.New("exit status 1")},
	} {
		w := newWorld(t)
		w.sudo.first = []sudoAnswer{first}
		if code := w.run("alpha"); code != term.ExitFailure {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		if len(w.sudo.calls) != 1 || w.placed != nil {
			t.Errorf("%s: %d issues, placed %q; want one and nothing placed", name, len(w.sudo.calls), w.placed)
		}
		// S28: a failure whose document holds a bundle was issued; it is never "nothing was issued".
		issued := strings.Contains(w.err.String(), "a seat of team alpha was issued for this checkout but could not be placed here") &&
			strings.Contains(w.err.String(), "Run ccy-teams seats add alpha again at a terminal; it offers to recover that seat")
		if bundled := name == "a bundle beside it"; issued != bundled || bundled == strings.Contains(w.err.String(), "nothing was issued") {
			t.Errorf("%s: stderr does not say whether the seat was issued:\n%s", name, w.err.String())
		}
		w.noSecretShown()
	}
}

// S28, Plan 00269 review item 3: a new seat issued but not placed is said in words, with the
// command that recovers it (the next add offers it as lost); no reissue pipe, no handle to type.
func TestAddReportsAFailedPlacement(t *testing.T) {
	w := newWorld(t)
	w.placeErr = errors.New("the seat store is busy")
	if code := w.run("alpha"); code != term.ExitFailure {
		t.Fatalf("exit %d, want 1", code)
	}
	for _, s := range []string{
		"the seat store is busy", "a seat of team alpha was issued for this checkout but could not be placed here",
		"Run ccy-teams seats add alpha again at a terminal; it offers to recover that seat",
	} {
		if !strings.Contains(w.err.String(), s) {
			t.Errorf("stderr lacks %q:\n%s", s, w.err.String())
		}
	}
	for _, s := range []string{"--handle", "member reissue", "place-issued", "fedora-desktop.1+local.podman"} {
		if strings.Contains(w.err.String(), s) {
			t.Errorf("stderr names %q, a thing to type:\n%s", s, w.err.String())
		}
	}
	if w.out.Len() != 0 {
		t.Errorf("stdout %q after a failure", w.out.String())
	}
	w.noSecretShown()
	// A host seat's add is run again as a host seat's, or it would look among the podman seats
	// and issue a new one, leaving the host seat enrolled and lost.
	host := newWorld(t)
	host.placeErr = errors.New("the seat store is busy")
	if code := host.run("--host", "alpha"); code != term.ExitFailure ||
		!strings.Contains(host.err.String(), "Run ccy-teams seats add alpha --host again at a terminal") {
		t.Errorf("a host seat not placed: exit %d, stderr:\n%s", code, host.err.String())
	}
}

func TestAddRefusesAPlacementOfAnotherSeat(t *testing.T) {
	w := newWorld(t)
	w.placeAs = "fedora-desktop.9+local.podman"
	if code := w.run("alpha"); code != term.ExitFailure {
		t.Fatalf("exit %d, want 1", code)
	}
}

// Each seam that fails stops the run before anything is issued, with exit 1.
func TestAddStopsOnASeamFailure(t *testing.T) {
	boom := errors.New("boom")
	for name, spoil := range map[string]func(*Cmd){
		"working directory": func(c *Cmd) { c.Getwd = func() (string, error) { return "", boom } },
		"where the team is served": func(c *Cmd) {
			c.Adder.Where = func(paths.TeamID) (system.Where, error) { return system.Where{}, boom }
		},
		"origin": func(c *Cmd) { c.Adder.Origin = func(context.Context, string) (string, error) { return "", boom } },
		"site":   func(c *Cmd) { c.Adder.Site = func() (string, error) { return "", boom } },
		"repo": func(c *Cmd) {
			c.Adder.Origin = func(context.Context, string) (string, error) { return "https://example.com/---.git", nil }
		},
	} {
		w := newWorld(t)
		c := w.cmd()
		spoil(c)
		if code := c.Run(context.Background(), []string{"alpha"}); code != term.ExitFailure {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		if w.sudo.readied {
			t.Errorf("%s: sudo was asked", name)
		}
	}
}

// The launcher's chooser runs the same add in process: Add takes the request, says its progress
// through Note only, writes nothing else, and answers the seat to launch.
func TestAdderInProcess(t *testing.T) {
	w := newWorld(t)
	a := w.adder()
	var notes []string
	a.Note = func(s string) { notes = append(notes, s) }
	got, err := a.Add(context.Background(), Request{Team: alpha(t), Checkout: w.checkout, Host: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.Handle.String() != "fedora-desktop.1+local.host" || got.List != "1@alpha" || got.Launcher != "cc" {
		t.Errorf("added %+v", got)
	}
	if len(notes) != 3 || w.out.Len() != 0 || w.err.Len() != 0 {
		t.Errorf("notes %q, out %q, err %q", notes, w.out.String(), w.err.String())
	}
	if !strings.Contains(strings.Join(w.sudo.argv, " "), "--human-text false") {
		t.Errorf("argv %q: a request with no HumanText issues false", w.sudo.argv)
	}
	a.Note = nil
	w.sudo.argv = nil
	w.member("fedora-desktop.1+local.host", "enrolled")
	if _, err = a.Add(context.Background(), Request{Team: alpha(t), Checkout: w.checkout, Host: true}); err != nil {
		t.Fatalf("a nil Note: %v", err)
	}
}

// Register R5: a bare `cc --teams <team>` or `ccy --teams <team>` with no free seat adds one
// through the chooser's NewSeat: the seat of the launcher's kind, its progress said, its
// <seat>@<team> the launch's; a team served elsewhere is refused (78) naming the route, any other
// failure is 1, and nothing is printed but through say.
func TestNewSeatAddsTheLaunchersSeat(t *testing.T) {
	w := newWorld(t)
	var said []string
	say := func(s string) { said = append(said, s) }
	getwd := func() (string, error) { return w.checkout, nil }
	newSeat := w.adder().NewSeat(getwd, say)
	got, code := newSeat(context.Background(), "alpha", "host")
	if code != term.ExitOK || got != "1@alpha" {
		t.Fatalf("host: %q %d; said %q", got, code, said)
	}
	// The launch goes on with the seat, so it is said as taken, not as a command to run.
	text := strings.Join(said, "\n")
	if !strings.Contains(strings.Join(w.sudo.argv, " "), "--kind host") || !strings.Contains(text, "This cc launch takes seat 1@alpha.") ||
		strings.Contains(text, "Launch it here") {
		t.Errorf("argv %q, said %q", w.sudo.argv, said)
	}
	w.pool("fedora-desktop.1+local.host")
	w.sudo.chosen = "2"
	if got, code = newSeat(context.Background(), "alpha", "podman"); code != term.ExitOK || got != "2@alpha" {
		t.Fatalf("podman: %q %d; said %q", got, code, said)
	}
	if !strings.Contains(strings.Join(w.sudo.argv, " "), "--kind podman") {
		t.Errorf("argv %q", w.sudo.argv)
	}
	if w.out.Len() != 0 || w.err.Len() != 0 {
		t.Errorf("out %q, err %q", w.out.String(), w.err.String())
	}

	said = nil
	w.found = false
	if _, code = newSeat(context.Background(), "alpha", "podman"); code != term.ExitConfig ||
		!strings.Contains(strings.Join(said, "\n"), "no new seat of alpha could be added here") || !strings.Contains(strings.Join(said, "\n"), "served_by") {
		t.Errorf("an undeclared team: %d, said %q", code, said)
	}
	w.found = true
	w.sudo.readyErr = errors.New("no password")
	if _, code = newSeat(context.Background(), "alpha", "podman"); code != term.ExitFailure {
		t.Errorf("sudo refused: %d", code)
	}
	if _, code = newSeat(context.Background(), "not a team!", "podman"); code != term.ExitUsage {
		t.Errorf("a bad team: %d", code)
	}
	broken := w.adder().NewSeat(func() (string, error) { return "", errors.New("gone") }, say)
	if _, code = broken(context.Background(), "alpha", "podman"); code != term.ExitFailure {
		t.Errorf("no working directory: %d", code)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

// A placed seat whose line cannot be printed is still a failure: the caller did not get it.
func TestAddFailsWhenItCannotPrint(t *testing.T) {
	for name, set := range map[string]func(*Cmd){
		"stdout": func(c *Cmd) { c.Stdout = failWriter{} },
		"stderr": func(c *Cmd) { c.Stderr = failWriter{} },
	} {
		w := newWorld(t)
		c := w.cmd()
		set(c)
		if code := c.Run(context.Background(), []string{"alpha"}); code != term.ExitFailure {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
	}
}

func TestAddUsage(t *testing.T) {
	for name, args := range map[string][]string{
		"no team":      {},
		"two teams":    {"alpha", "beta"},
		"bad team":     {"Alpha!"},
		"unknown flag": {"alpha", "--seat"},
		"old spelling": {"alpha", "--no-human-text"},
	} {
		w := newWorld(t)
		if code := w.run(args...); code != term.ExitUsage {
			t.Errorf("%s: exit %d, want 64", name, code)
		}
		if w.sudo.readied {
			t.Errorf("%s: sudo was asked", name)
		}
	}
}
