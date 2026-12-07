package seatadd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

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

// RenewVerb is `ccy-teams seats renew`: a placed seat of this checkout given a new credential
// (Plan 00269 decision 4.1-a part (c)). It is the fix after `team rotate-ca`, a lost or exposed
// credential, or a device that is not the seat's, and it needs no handle typed (Plan 00265 R90):
// the seats are this checkout's pool seats of the team and kind, picked by checkout, never by
// number.
//
//	RN1 The seats are the working directory's pool seats of <team> of the kind (podman; host with
//	    --host), as a launch is offered them (Seats). None is 78, naming seats add.
//	RN2 A seat a running session holds is never renewed: its new credential would cut that
//	    session off. Headless, any held seat refuses the run (78) before anything is reissued;
//	    at a terminal a held seat is not offered, and with no free seat the run is refused alike.
//	    The seats are read again just before each reissue, so one taken meanwhile is refused too.
//	RN3 Headless, every free seat is renewed. At a terminal the free seats are asked about in
//	    words (seatchoice's rows: role, last conversation), with a row for every free seat when
//	    there are several; leaving is 130.
//	RN4 Each seat is reissued through the Issuer an add uses (SudoIssuer here, SSHIssuer over the
//	    served_by route); an answer for another handle is refused, and the answer is placed by
//	    placeissued.Place, which replaces the old record (its credential quarantined).
//	RN5 A placement that fails after the reissue is S28's in words (the seat has a new
//	    credential not placed here; a renew again gives it another), and the run stops there.
//	RN6 Nothing is printed on stdout; notes name each seat in words, never its number or handle.
const RenewVerb = "renew"

const renewUsageLine = "ccy-teams seats renew <team> [--host]"

const renewPrefix = "ccy-teams seats renew: "

// RenewCommand is the command that renews this checkout's seats of kind of team.
func RenewCommand(team, kind string) string {
	if kind == kindHost {
		return "ccy-teams seats renew " + team + " --host"
	}
	return "ccy-teams seats renew " + team
}

// RenewHeld is RN2's refusal: a seat a running session holds (78).
type RenewHeld struct {
	Team, Kind string
	Seat       seatchoice.Seat
}

func (e *RenewHeld) Error() string {
	return "renewing the seats of team " + e.Team + " in this checkout would cut a running session off: " +
		seatchoice.InWords(e.Seat, e.Team) + " is running now in session " + e.Seat.HeldBy +
		". End that session (ccy-sessions), then run " + RenewCommand(e.Team, e.Kind) + " again"
}

// NoSeat is RN1's refusal: no seat of the kind to renew (78).
type NoSeat struct{ Team, Kind string }

func (e *NoSeat) Error() string {
	return "this checkout has no " + e.Kind + " seat of team " + e.Team + " to renew; add one with " + seatchoice.AddCommand(e.Team, e.Kind)
}

// tagEvery is the tag of the row for every free seat.
const tagEvery = "every"

// Renew gives the seats of r.Team of r's kind in r.Checkout's pool a new credential and places
// each (RN1-RN6); it answers the seats renewed.
func (a *Adder) Renew(ctx context.Context, r Request) ([]seatchoice.Seat, error) {
	_, key, state, err := system.Here(a.Getenv, func() (string, error) { return r.Checkout, nil })
	if err != nil {
		return nil, err
	}
	issuer, on, err := a.issuer(r.Team)
	if err != nil {
		return nil, err
	}
	kind := seatchoice.KindPodman
	if r.Host {
		kind = seatchoice.KindHost
	}
	if a.Seats == nil {
		return nil, errors.New("this checkout's seats cannot be read: no pool is wired")
	}
	seats, err := a.Seats(ctx, r.Checkout, r.Team, kind)
	if err != nil {
		return nil, err
	}
	chosen, err := a.chooseRenew(ctx, r.Team.String(), kind, seatchoice.Order(seats))
	if err != nil {
		return nil, err
	}
	deps := placeissued.OS(state, a.Getenv("XDG_RUNTIME_DIR"), key)
	for _, s := range chosen {
		handle, ok := proto.ParseHandle(s.Handle)
		if !ok {
			return nil, fmt.Errorf("%s has a pool seat that is no member handle", seatchoice.InWords(s, r.Team.String()))
		}
		if err := a.stillFree(ctx, r, kind, s); err != nil {
			return nil, err
		}
		a.note("Giving " + seatchoice.InWords(s, r.Team.String()) + " a new credential " + on + "...")
		if err := a.reissue(ctx, issuer, r.Team, handle, deps, unplacedRenew(r.Team.String(), kind, s)); err != nil {
			return nil, err
		}
		a.note(seatchoice.Describe(s, r.Team.String()) + " has a new credential.")
	}
	return chosen, nil
}

// stillFree reads the seats again just before s is reissued (RN2): a session may have taken it
// while the question waited, and its new credential would cut that session off.
func (a *Adder) stillFree(ctx context.Context, r Request, kind string, s seatchoice.Seat) error {
	seats, err := a.Seats(ctx, r.Checkout, r.Team, kind)
	if err != nil {
		return err
	}
	for _, now := range seats {
		if now.Handle == s.Handle && now.Held() {
			return &RenewHeld{Team: r.Team.String(), Kind: kind, Seat: now}
		}
	}
	return nil
}

// unplacedRenew is RN5's refusal of seat s, given a new credential and not placed.
func unplacedRenew(team, kind string, s seatchoice.Seat) func(error) error {
	return func(err error) error {
		return fmt.Errorf("%s was given a new credential but it could not be placed here: %w. Run %s again; it gives the seat another",
			seatchoice.InWords(s, team), err, RenewCommand(team, kind))
	}
}

// chooseRenew is the seats to renew (RN2, RN3).
func (a *Adder) chooseRenew(ctx context.Context, team, kind string, seats []seatchoice.Seat) ([]seatchoice.Seat, error) {
	if len(seats) == 0 {
		return nil, &NoSeat{Team: team, Kind: kind}
	}
	var free, held []seatchoice.Seat
	for _, s := range seats {
		if s.Held() {
			held = append(held, s)
		} else {
			free = append(free, s)
		}
	}
	terminal := a.Interactive != nil && a.Pick != nil && a.Interactive()
	if len(held) > 0 && (!terminal || len(free) == 0) {
		return nil, &RenewHeld{Team: team, Kind: kind, Seat: held[0]}
	}
	if !terminal {
		return free, nil
	}
	var now int64
	if a.NowMS != nil {
		now = a.NowMS()
	}
	spec := ui.PickSpec{Title: flow.TeamsCrumb}
	// Only free seats are rows, and a free seat's row never reads the boot time (S10, S11).
	for _, s := range free {
		spec.Rows, spec.Tags = append(spec.Rows, seatchoice.Row(s, team, now, 0)), append(spec.Tags, s.Handle)
	}
	if len(free) > 1 {
		spec.Rows = append(spec.Rows, "Every free seat of "+team+" ("+strconv.Itoa(len(free))+")")
		spec.Tags = append(spec.Tags, tagEvery)
	}
	question := "Give which seat of team " + team + " in this checkout a new credential? " + consequence
	switch len(held) {
	case 0:
	case 1:
		question += " 1 running now is not offered: end its session first."
	default:
		question += " " + strconv.Itoa(len(held)) + " running now are not offered: end their sessions first."
	}
	spec.Header = ui.Header("Enter choose   Esc or q exit", question)
	picked, err := a.Pick(ctx, flow.Here(team, "Renew a seat"), spec)
	switch {
	case errors.Is(err, ui.ErrLeave):
		return nil, ErrCancelled
	case err != nil:
		return nil, fmt.Errorf("the question about which seat to renew: %w", err)
	case picked.Tag == tagEvery:
		return free, nil
	}
	for _, s := range free {
		if s.Handle == picked.Tag {
			return []seatchoice.Seat{s}, nil
		}
	}
	return nil, fmt.Errorf("the question answered %q, which is no row it asked", picked.Row)
}

// RenewCmd is `ccy-teams seats renew` over an Adder: the working directory's checkout, notes on
// stderr, nothing on stdout (RN6).
type RenewCmd struct {
	Stderr io.Writer
	Getwd  func() (string, error)
	Adder  *Adder

	noteErr error
}

// Run is the verb over its arguments (after `seats renew`).
func (c *RenewCmd) Run(ctx context.Context, args []string) term.ExitCode {
	err := c.run(ctx, args)
	switch {
	case err == nil:
		return term.ExitOK
	case errors.Is(err, errUsage):
		return c.say(term.ExitUsage, renewPrefix+err.Error()+". Usage: "+renewUsageLine+". See ccy-teams --help.")
	case errors.Is(err, ErrCancelled):
		return term.ExitCancelled
	case isRenewConfig(err):
		return c.say(term.ExitConfig, renewPrefix+err.Error())
	}
	return c.say(term.ExitFailure, renewPrefix+err.Error())
}

// isRenewConfig is a refusal the owner answers by changing something (78).
func isRenewConfig(err error) bool {
	var held *RenewHeld
	var none *NoSeat
	return errors.As(err, &held) || errors.As(err, &none) || isConfig(err)
}

func (c *RenewCmd) run(ctx context.Context, args []string) error {
	r, err := parseRenew(args)
	if err != nil {
		return err
	}
	if r.Checkout, err = c.Getwd(); err != nil {
		return fmt.Errorf("the working directory: %w", err)
	}
	adder := *c.Adder
	adder.Note = c.note
	renewed, err := adder.Renew(ctx, r)
	if err != nil {
		return err
	}
	launcher := seatchoice.Launcher(seatchoice.KindPodman)
	if r.Host {
		launcher = seatchoice.Launcher(seatchoice.KindHost)
	}
	them := "it"
	if len(renewed) > 1 {
		them = "them"
	}
	c.note("Launch " + them + " here: " + membership.Launch(launcher, r.Team.String()))
	if c.noteErr != nil {
		return fmt.Errorf("the seats are renewed, but stderr could not be written: %w", c.noteErr)
	}
	return nil
}

func parseRenew(args []string) (Request, error) {
	var r Request
	var teams []string
	for _, a := range args {
		switch {
		case a == "--host":
			r.Host = true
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

func (c *RenewCmd) note(msg string) {
	if _, err := io.WriteString(c.Stderr, msg+"\n"); err != nil && c.noteErr == nil {
		c.noteErr = err
	}
}

func (c *RenewCmd) say(code term.ExitCode, msg string) term.ExitCode {
	if _, err := io.WriteString(c.Stderr, msg+"\n"); err != nil {
		return term.ExitFailure
	}
	return code
}
