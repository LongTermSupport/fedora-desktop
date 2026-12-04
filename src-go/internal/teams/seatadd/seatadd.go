// Package seatadd adds one teamchat seat for a checkout: its handle derived, never typed, issued
// and placed in one run (Plan 00265 U5, issue #416). `ccy-teams seats add <team> [--host]
// [--human-text]` is Cmd; a caller in process (the launcher's chooser) runs Adder.Add.
//
// The handle is `<repo>.<seat>+<site>.<type>` (A 2.3): repo by guestfacts.RepoName (origin's last
// component, else the checkout's base name, the rule an LXC member's prefix uses), site the
// machine's declared teamchat_site or local (SPEC-cross-network X25; no hostname is read), type
// podman, or host for a host cc seat. The serving side chooses the seat number (`member add
// --seat next`, SPEC-seat-add S20) under its own team lock: the lowest the roster keeps for no
// handle, in any state, and not among the seat parts this checkout's pool already uses (a
// launch chooses by seat part alone), which the add names as --avoid. Two adders never choose
// one number, so nothing is chosen again here. The answer must name a handle under the prefix
// whose seat part was not avoided (S22), else nothing is placed. A new seat takes no human text
// unless asked (the owner's word for worker seats).
//
// The issue is an Issuer, chosen by where system.Life says the team is served (Plan 00269
// SPEC-seat-add's decision table): a team with a status record here through SudoIssuer, which
// runs `teamchat-admin member add ... --credential password` through password sudo (C10; sudo
// asks the owner's password on the terminal, never in argv); a team the host_vars declare
// served_by a route through SSHIssuer, over that route. The answer, which holds the seat's
// password, is kept in memory and handed to placeissued.Place for the checkout's pool, so it
// never reaches a screen, a file outside the pool, or argv (C13). A team removed or declared and
// not installed is refused (78, register R59), and so is one with neither a record nor an entry
// (S11), naming the served_by entry to add. Before issuing, the issuer lists the seats under the
// prefix (member list, S29); an enrolled seat no pool on this machine holds is lost (S30, lost.go)
// and is offered at a terminal, in words, to be given a new credential (member reissue) and
// placed, or passed over for a new seat (S31, S32); headless, a lost seat is refused 78 (S33). A
// new seat issued but not placed is S28's refusal in words: the next add finds it lost and offers
// to recover it, so no handle is shown to type. The allocation lock is taken by the placement,
// not across the issue as C 3.7.3 draws it. A refusal by the handle's state is read from the
// document's error object (Refused), never its words.
package seatadd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/guestfacts"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/placeissued"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// Verb is the word after `ccy-teams seats`.
const Verb = "add"

// ErrNotHere is a team this machine does not serve and whose server the host_vars do not name:
// no status record of it here and no teamchat_teams entry (SPEC-seat-add S11).
var ErrNotHere = errors.New("the team is not served here")

// Request is one seat to add.
type Request struct {
	Team paths.TeamID
	// Checkout is the checkout the seat is for, as the launch will see it (its working directory).
	Checkout string
	// Host is a host cc seat (type host); otherwise a ccy (podman) seat.
	Host bool
	// HumanText is whether the seat takes the humans' text.
	HumanText bool
}

// Added is a seat added: its handle, the `<seat>@<team>` a launch names, and the launcher
// (ccy or cc).
type Added struct {
	Handle   proto.Handle
	List     string
	Launcher string
}

// Issue is one seat to issue on the team's homeserver: the next free number under Prefix whose
// seat part is not in Avoid.
type Issue struct {
	Team      paths.TeamID
	Prefix    proto.Prefix
	Avoid     []string
	HumanText bool
}

// Issuer issues a seat, gives a seat a new credential, and lists the seats under a prefix. Issue
// and Reissue answer member add's and member reissue's documents, which hold the seat's password
// and must reach no stream; List answers member list's (S29), which holds nothing secret.
type Issuer interface {
	Issue(ctx context.Context, is Issue) ([]byte, error)
	Reissue(ctx context.Context, team paths.TeamID, handle proto.Handle) ([]byte, error)
	List(ctx context.Context, team paths.TeamID, pre proto.Prefix) ([]byte, error)
}

// Sudo is the part of internal/sudo SudoIssuer uses: the credential made ready on the terminal,
// then one root command whose streams come back unprinted.
type Sudo interface {
	Ready(ctx context.Context, why string) error
	Capture(ctx context.Context, argv ...string) (execx.Result, error)
}

// SudoIssuer issues on this machine: `teamchat-admin member add` through password sudo.
type SudoIssuer struct{ Sudo Sudo }

// Issue runs member add for is and answers its stdout; a failure carries its stderr only.
func (s SudoIssuer) Issue(ctx context.Context, is Issue) ([]byte, error) {
	argv := []string{paths.AdminBinaryPath, "member", "add", "--team", is.Team.String(), "--prefix", is.Prefix.String(), "--seat", "next"}
	if len(is.Avoid) > 0 {
		argv = append(argv, "--avoid", strings.Join(is.Avoid, ","))
	}
	argv = append(argv, "--kind", is.Prefix.Type, "--human-text", strconv.FormatBool(is.HumanText), "--credential", "password")
	return s.root(ctx, seatsOf{is.Team, is.Prefix.Type}, "Issuing the seat runs teamchat-admin member add as root.", opIssue, argv)
}

// Reissue runs member reissue of handle with a password and answers its stdout.
func (s SudoIssuer) Reissue(ctx context.Context, team paths.TeamID, handle proto.Handle) ([]byte, error) {
	return s.root(ctx, seatsOf{team, handle.Type}, "Giving the seat a new credential runs teamchat-admin member reissue as root.", opReissue,
		[]string{paths.AdminBinaryPath, "member", "reissue", "--team", team.String(), "--handle", handle.String(), "--credential", "password"})
}

// List runs member list of pre and answers its document.
func (s SudoIssuer) List(ctx context.Context, team paths.TeamID, pre proto.Prefix) ([]byte, error) {
	return s.root(ctx, seatsOf{team, pre.Type}, "Listing the team's seats runs teamchat-admin member list as root.", opList,
		[]string{paths.AdminBinaryPath, "member", "list", "--team", team.String(), "--prefix", pre.String()})
}

// seatsOf is the seats an issuer's run is about: the team's, of one kind (a handle's type).
type seatsOf struct {
	team paths.TeamID
	kind string
}

// op is one of the issuer's three runs, by what a failure of it says was not done.
type op string

const (
	opIssue   op = "nothing was issued"
	opReissue op = "no new credential was given"
	opList    op = "nothing was listed"
)

// root runs argv through password sudo, answering its stdout.
func (s SudoIssuer) root(ctx context.Context, of seatsOf, why string, o op, argv []string) ([]byte, error) {
	if err := s.Sudo.Ready(ctx, why); err != nil {
		return nil, fmt.Errorf("%s: sudo is not ready (%w)", o, err)
	}
	res, err := s.Sudo.Capture(ctx, argv...)
	if err != nil {
		return nil, failed(of, res.Stdout, o, fmt.Sprintf("sudo %s failed (%v): %s", strings.Join(argv, " "), err, strings.TrimSpace(string(res.Stderr))))
	}
	return res.Stdout, nil
}

// failed is the error of a teamchat-admin run o that failed for cause, its stdout cleared. A
// stdout holding a bundle was issued (an issue whose status refresh failed after it), so it is
// S28's issued-but-not-placed, never "nothing was issued"; else a state refusal is read from its
// error object (Refused).
func failed(of seatsOf, stdout []byte, o op, cause string) error {
	issued := bytes.Contains(stdout, []byte(`"bundle"`))
	refusal := RefusalOf(stdout)
	clear(stdout)
	if issued {
		return notPlaced(of.team, of.kind, errors.New(cause))
	}
	err := errors.New(string(o) + ": " + cause)
	if refusal != nil {
		refusal.err = err
		return refusal
	}
	return err
}

// notPlaced is S28's refusal of a seat of kind (its handle's type) issued, or given a new
// credential, for this checkout but not placed here; the next add of that kind, at a terminal,
// finds it lost and offers to recover it (headless it is refused, S33).
func notPlaced(team paths.TeamID, kind string, cause error) error {
	again := "ccy-teams seats add " + team.String()
	if kind == kindHost {
		again += " --host"
	}
	return fmt.Errorf("a seat of team %s was issued for this checkout but could not be placed here: %w. Run %s again at a terminal; it offers to recover that seat", team, cause, again)
}

// kindHost is a host cc seat's handle type.
const kindHost = "host"

// Refused is member add's refusal by the roster state of the handle it was asked for, read from
// the error object of teamchat-admin's document (class state, SPEC-seat-add S24), never from its
// words; State is "" for a handle that is no member. Its message is the failure's.
type Refused struct {
	Handle, State string
	err           error
}

func (r *Refused) Error() string { return r.err.Error() }
func (r *Refused) Unwrap() error { return r.err }

// RefusalOf is the state refusal teamchat-admin's failed document names, nil for any other
// document or none. The document holds no credential on a failure; it is read only for its error
// object.
func RefusalOf(stdout []byte) *Refused {
	e, found := errorObject(stdout)
	if !found {
		return nil
	}
	class, okClass := e.Get("class")
	handle, okHandle := e.Get("handle")
	state, okState := e.Get("state")
	if !okClass || !okHandle || !okState || class.Kind() != proto.KindString || class.Str() != stateClass ||
		handle.Kind() != proto.KindString || state.Kind() != proto.KindString {
		return nil
	}
	return &Refused{Handle: handle.Str(), State: state.Str()}
}

// errorObject is the error object of a document on stdout; false when stdout is no JSON object or
// the object has none (a document that does not parse is no refusal, so the failure is reported
// as it is). A document holding a bundle (an issue whose status refresh failed after it) is never
// parsed, so its credential is copied into no string that clear cannot reach.
func errorObject(stdout []byte) (proto.Value, bool) {
	if bytes.Contains(stdout, []byte(`"bundle"`)) {
		return proto.Value{}, false
	}
	doc, err := proto.Parse(bytes.TrimRight(stdout, "\n"))
	if err != nil || doc.Kind() != proto.KindObject {
		return proto.Value{}, false
	}
	e, found := doc.Get("error")
	return e, found && e.Kind() == proto.KindObject
}

// stateClass is teamchat-admin's error class of a refusal by the handle's state (admin.ClassState;
// the contract test in package admin reads a real refusal with RefusalOf).
const stateClass = "state"

// Adder adds a seat over its seams.
type Adder struct {
	Getenv func(string) string
	// Where is where the team is served (system.Life.Where): here, over a declared route, or
	// neither; system.ErrTeamGone for a team removed or declared and not installed (R59).
	Where func(paths.TeamID) (system.Where, error)
	// HostVars is the host_vars file the teamchat_teams entries are read from, named in S11's
	// refusal.
	HostVars string
	// SSH runs SSHIssuer's ssh for a team served over a route.
	SSH execx.Runner
	// Origin is the checkout's origin URL, "" when it has none (gitx.Git.RemoteURL).
	Origin func(ctx context.Context, dir string) (string, error)
	// Site is the machine's declared teamchat_site, "" when undeclared.
	Site   func() (string, error)
	Issuer Issuer
	Place  func(ctx context.Context, d placeissued.Deps, doc io.Reader) (placeissued.Placed, error)
	// Interactive is whether a person is at a terminal (stdin and stderr); nil is headless. Only
	// NewSeat reads it: a launch asks before fetching a seat over a route (SPEC-seat-add S38).
	Interactive func() bool
	// Pick asks one question at the terminal (flow.Kit.Choose); leaving it is ui.ErrLeave.
	Pick func(ctx context.Context, h ui.Heading, s ui.PickSpec) (ui.Picked, error)
	// Note says progress to a person; nil says nothing.
	Note func(string)
	// Seats is checkout's pool seats of kind (podman, host) of team as a launch is offered them,
	// each with its role, its last conversation and the session holding it (system's PoolState);
	// only Renew reads it.
	Seats func(ctx context.Context, checkout string, team paths.TeamID, kind string) ([]seatchoice.Seat, error)
	// NowMS is the time now in Unix milliseconds, for Renew's rows (when a seat last ran).
	NowMS func() int64

	// launch is an add for a launch (NewSeat): its question has the launch's heading.
	launch bool
}

// Add derives the seat's handle, issues it and places it in the checkout's pool. ErrNotHere is a
// team with no status record on this machine.
func (a *Adder) Add(ctx context.Context, r Request) (Added, error) {
	store, key, state, err := system.Here(a.Getenv, func() (string, error) { return r.Checkout, nil })
	if err != nil {
		return Added{}, err
	}
	issuer, on, err := a.issuer(r.Team)
	if err != nil {
		return Added{}, err
	}
	pre, err := a.prefix(ctx, r.Checkout, r.Host)
	if err != nil {
		return Added{}, err
	}
	pool, err := system.PoolSeats(store, key, r.Team)
	if err != nil {
		return Added{}, err
	}
	lost, err := a.lost(ctx, issuer, store, r.Team, pre)
	if err != nil {
		return Added{}, err
	}
	handle, recovering, err := a.chooseLost(ctx, r.Team, lost)
	if err != nil {
		return Added{}, err
	}
	deps := placeissued.OS(state, a.Getenv("XDG_RUNTIME_DIR"), key)
	if recovering {
		a.note("Giving a seat of team " + r.Team.String() + " a new credential " + on + "...")
		unplaced := func(err error) error { return notPlaced(r.Team, handle.Type, err) }
		if err := a.reissue(ctx, issuer, r.Team, handle, deps, unplaced); err != nil {
			return Added{}, err
		}
	} else {
		avoid := seatParts(pool)
		a.note("Issuing a new seat of team " + r.Team.String() + " " + on + "...")
		doc, err := issuer.Issue(ctx, Issue{Team: r.Team, Prefix: pre, Avoid: avoid, HumanText: r.HumanText})
		if err != nil {
			return Added{}, err
		}
		defer clear(doc)
		if handle, err = issuedHandle(doc, pre, avoid); err != nil {
			return Added{}, err
		}
		if err := a.place(ctx, deps, doc, handle); err != nil {
			return Added{}, notPlaced(r.Team, pre.Type, err)
		}
	}
	added := Added{Handle: handle, List: handle.Seat + "@" + r.Team.String(), Launcher: "ccy"}
	if r.Host {
		added.Launcher = "cc"
	}
	a.note("Seat " + added.List + " is in this checkout's pool.")
	return added, nil
}

// issuer is the Issuer for where team is served, and the words for where the issue runs.
func (a *Adder) issuer(team paths.TeamID) (Issuer, string, error) {
	if a.Where == nil {
		return nil, "", fmt.Errorf("where team %s is served cannot be judged: no lifecycle is wired", team)
	}
	where, err := a.Where(team)
	switch {
	case err != nil:
		return nil, "", fmt.Errorf("where team %s is served: %w", team, err)
	case where.Here:
		return a.Issuer, "on this machine", nil
	case where.Route != "":
		return &SSHIssuer{Runner: a.SSH, Route: where.Route}, "on the serving host (" + where.Route + ")", nil
	}
	return nil, "", fmt.Errorf("%w: team %s has no status record on this machine and host_vars does not say which machine serves it. "+
		"Add served_by: <ssh host> to its teamchat_teams entry in %s, then run this again", ErrNotHere, team, a.HostVars)
}

// NewSeat is the launcher's add of a seat (register R5), the chooser's Teamchat.NewSeat: when a
// team named alone has no free seat of the launcher's kind (memberType podman for ccy, host for
// cc), a seat of that kind is added to the working directory's checkout, as `ccy-teams seats
// add` would, and its <seat>@<team> is the launch's. A team served over a route is fetched only
// after the person says so at a terminal (S38: "Fetch a seat" or "Cancel", 130); headless it is
// refused 78 naming `ccy-teams seats add`. Progress and refusals go to say (stderr): the
// refusals S36 calls configuration are 78, anything else 1.
func (a *Adder) NewSeat(getwd func() (string, error), say func(string)) func(ctx context.Context, team, memberType string) (string, term.ExitCode) {
	return func(ctx context.Context, team, memberType string) (string, term.ExitCode) {
		id, err := paths.ParseTeamID(team)
		if err != nil {
			say("ccy-teams: no new seat of " + team + " could be added: " + err.Error() + ".")
			return "", term.ExitUsage
		}
		checkout, err := getwd()
		if err != nil {
			say("ccy-teams: no new seat of " + team + " could be added: the working directory: " + err.Error() + ".")
			return "", term.ExitFailure
		}
		if code, fetch := a.askFetch(ctx, id, say); !fetch {
			return "", code
		}
		adder := *a
		adder.Note, adder.launch = say, true
		added, err := adder.Add(ctx, Request{Team: id, Checkout: checkout, Host: memberType == "host"})
		switch {
		case errors.Is(err, ErrCancelled):
			return "", term.ExitCancelled
		case isConfig(err):
			say("ccy-teams: no new seat of " + team + " could be added here: " + err.Error() + ".")
			return "", term.ExitConfig
		case err != nil:
			say("ccy-teams: no new seat of " + team + " could be added: " + err.Error() + ".")
			return "", term.ExitFailure
		}
		say("This " + added.Launcher + " launch takes seat " + added.List + ".")
		return added.List, term.ExitOK
	}
}

// Fetch and Cancel are the two rows of S38's question.
const (
	rowFetch  = "Fetch a seat"
	rowCancel = "Cancel"
)

// askFetch is whether a launch goes on to add a seat of team: always for a team served here or
// one Add refuses (Add words those); for one served over a route, only once the person at a
// terminal picks rowFetch. When it does not go on, code is the launch's exit.
func (a *Adder) askFetch(ctx context.Context, team paths.TeamID, say func(string)) (code term.ExitCode, fetch bool) {
	if a.Where == nil {
		return term.ExitOK, true
	}
	where, err := a.Where(team)
	if err != nil || where.Route == "" {
		return term.ExitOK, true
	}
	if a.Interactive == nil || a.Pick == nil || !a.Interactive() {
		say("ccy-teams: no new seat of " + team.String() + " could be added here: this checkout has no seat of team " + team.String() +
			", which is served on another machine (" + where.Route + "), and a launch with no terminal does not fetch one unasked. " +
			"Run ccy-teams seats add " + team.String() + " in this checkout to fetch it.")
		return term.ExitConfig, false
	}
	question := "This checkout has no seat of team " + team.String() + ". Fetch one from the serving host (" + where.Route + ")?"
	picked, err := a.Pick(ctx, flow.LaunchTeam(1, 1, team.String()), ui.PickSpec{
		Title: flow.LaunchCrumb, Header: ui.Header("Enter choose   Esc or q exit", question), Rows: []string{rowFetch, rowCancel},
	})
	switch {
	case errors.Is(err, ui.ErrLeave):
		return term.ExitCancelled, false
	case err != nil:
		say("ccy-teams: no new seat of " + team.String() + " could be added: the question: " + err.Error() + ".")
		return term.ExitFailure, false
	case picked.Row != rowFetch:
		return term.ExitCancelled, false
	}
	return term.ExitOK, true
}

func (a *Adder) note(msg string) {
	if a.Note != nil {
		a.Note(msg)
	}
}

// prefix is the checkout's handle prefix for the seat type.
func (a *Adder) prefix(ctx context.Context, checkout string, host bool) (proto.Prefix, error) {
	origin, err := a.Origin(ctx, checkout)
	if err != nil {
		return proto.Prefix{}, fmt.Errorf("the checkout's origin: %w", err)
	}
	repo, err := guestfacts.RepoName(origin, origin != "", checkout)
	if err != nil {
		return proto.Prefix{}, err
	}
	site, err := a.Site()
	if err != nil {
		return proto.Prefix{}, fmt.Errorf("the machine's teamchat_site: %w", err)
	}
	if site == "" {
		site = guestfacts.DefaultSite
	}
	typ := "podman"
	if host {
		typ = "host"
	}
	p, ok := proto.ParsePrefix(repo + "+" + site + "." + typ)
	if !ok {
		return proto.Prefix{}, fmt.Errorf("repo %q and site %q do not make a handle prefix", repo, site)
	}
	return p, nil
}

// seatParts are the seat parts the pool's seats use, sorted and each once: what a new seat of
// this checkout must not take, whatever its prefix (a launch chooses by seat part alone).
func seatParts(pool []paths.SeatName) []string {
	var parts []string
	for _, n := range pool {
		if h, ok := proto.ParseHandle(n.String()); ok && !slices.Contains(parts, h.Seat) {
			parts = append(parts, h.Seat)
		}
	}
	slices.Sort(parts)
	return parts
}

// errNotThisCheckouts is an issued document whose handle the add did not ask for.
var errNotThisCheckouts = errors.New("the serving host answered a seat that is not this checkout's")

// issuedHandle is the handle member add's document names, which must be numbered under pre with
// a seat part not in avoid (SPEC-seat-add S22). Only the handle is decoded: the bundle beside it
// is skipped, never copied into a string clear cannot reach.
func issuedHandle(doc []byte, pre proto.Prefix, avoid []string) (proto.Handle, error) {
	var answer struct {
		Handle string `json:"handle"`
	}
	if err := json.Unmarshal(doc, &answer); err != nil {
		return proto.Handle{}, fmt.Errorf("%w: its answer is not a document", errNotThisCheckouts)
	}
	h, ok := proto.ParseHandle(answer.Handle)
	if _, numbered := h.SeatNumber(); !ok || !numbered || h.Prefix() != pre || slices.Contains(avoid, h.Seat) {
		return proto.Handle{}, fmt.Errorf("%w: it answered %q under %s", errNotThisCheckouts, answer.Handle, pre)
	}
	return h, nil
}

// Cmd is `ccy-teams seats add` over an Adder: the working directory's checkout, notes on
// stderr, the seat to launch on stdout.
type Cmd struct {
	Stdout, Stderr io.Writer
	Getwd          func() (string, error)
	Adder          *Adder

	noteErr error
}

const usageLine = "ccy-teams seats add <team> [--host] [--human-text]"

const prefix = "ccy-teams seats add: "

// errUsage is an argument the verb cannot use (64).
var errUsage = errors.New("usage")

// Run is the verb over its arguments (after `seats add`).
func (c *Cmd) Run(ctx context.Context, args []string) term.ExitCode {
	err := c.run(ctx, args)
	switch {
	case err == nil:
		return term.ExitOK
	case errors.Is(err, errUsage):
		return c.say(term.ExitUsage, prefix+err.Error()+". Usage: "+usageLine+". See ccy-teams --help.")
	case errors.Is(err, ErrCancelled):
		return term.ExitCancelled
	case isConfig(err):
		return c.say(term.ExitConfig, prefix+err.Error())
	}
	return c.say(term.ExitFailure, prefix+err.Error())
}

// isConfig is a refusal S36 calls a configuration the owner changes (78).
func isConfig(err error) bool {
	var lostHeadless *LostHeadless
	return errors.As(err, &lostHeadless) || errors.Is(err, ErrNotHere) || errors.Is(err, system.ErrTeamGone) || errors.Is(err, ErrNoSudoRule)
}

func (c *Cmd) run(ctx context.Context, args []string) error {
	r, err := parse(args)
	if err != nil {
		return err
	}
	if r.Checkout, err = c.Getwd(); err != nil {
		return fmt.Errorf("the working directory: %w", err)
	}
	adder := *c.Adder
	adder.Note = c.note
	added, err := adder.Add(ctx, r)
	if err != nil {
		return err
	}
	c.note("Launch it here: " + membership.Launch(added.Launcher, added.List))
	if _, err = io.WriteString(c.Stdout, added.List+"\n"); err != nil {
		return fmt.Errorf("could not print the seat: %w", err)
	}
	if c.noteErr != nil {
		return fmt.Errorf("the seat is placed, but stderr could not be written: %w", c.noteErr)
	}
	return nil
}

func parse(args []string) (Request, error) {
	var r Request
	var teams []string
	for _, a := range args {
		switch {
		case a == "--host":
			r.Host = true
		case a == "--human-text":
			r.HumanText = true
		case strings.HasPrefix(a, "-"):
			return r, fmt.Errorf("%w: unknown option %s", errUsage, a)
		default:
			teams = append(teams, a)
		}
	}
	if len(teams) != 1 {
		return r, fmt.Errorf("%w: it takes one team", errUsage)
	}
	team, err := paths.ParseTeamID(teams[0])
	if err != nil {
		return r, fmt.Errorf("%w: the team: %w", errUsage, err)
	}
	r.Team = team
	return r, nil
}

// note says msg on stderr; the first write that fails is kept, and fails the run at its end.
func (c *Cmd) note(msg string) {
	if _, err := io.WriteString(c.Stderr, msg+"\n"); err != nil && c.noteErr == nil {
		c.noteErr = err
	}
}

func (c *Cmd) say(code term.ExitCode, msg string) term.ExitCode {
	if _, err := io.WriteString(c.Stderr, msg+"\n"); err != nil {
		return term.ExitFailure
	}
	return code
}
