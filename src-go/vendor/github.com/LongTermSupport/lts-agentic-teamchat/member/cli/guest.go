package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-go-kit/ui"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/guest"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/lock"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// identify is GU1's check of the caller against --user, with the user's home opened as the
// ops' root; a seam, so a test need not run as another user.
var identify = identifyCaller

// identifyOffHost is identify for `seat place-lxc`, whose caller may hold other groups
// (guest.EstablishOffHost); a seam like identify.
var identifyOffHost = identifyOffHostCaller

// findShell is the lookup `guest find-claude` runs; a seam, so a test need not run a real
// login shell.
var findShell = guest.NewShell

// memberLayout is the caller's own layout, whose state root `seat set-aside` acts on without
// --state.
var memberLayout = processLayout

const (
	msgGuestUser  exits.Template = "teamchat guest takes --user U"
	msgGuestKey   exits.Template = "teamchat guest takes --key K, the seat's key"
	msgGuestTeam  exits.Template = "teamchat guest remove takes --team T"
	msgGuestFlags exits.Template = "teamchat guest check takes --user U and --team T"
)

// guestUser is --user, which Parse has checked; an Invocation without it is refused rather
// than trusted.
func guestUser(inv Invocation) (paths.GuestUser, error) {
	name, given := inv.Flag(userFlag.Name)
	u, err := paths.ParseGuestUser(name)
	if err != nil || !given {
		return paths.GuestUser{}, usage(msgGuestUser)
	}
	return u, nil
}

// guestKey is --key, which Parse has checked; an Invocation without it is refused.
func guestKey(inv Invocation) (paths.SeatKey, error) {
	text, given := inv.Flag(flagKey)
	k, err := paths.ParseSeatKey(text)
	if err != nil || !given {
		return paths.SeatKey{}, usage(msgGuestKey)
	}
	return k, nil
}

// identifyCaller is guest.Establish on this process for --user.
func identifyCaller(inv Invocation) (*guest.Identity, error) {
	u, err := guestUser(inv)
	if err != nil {
		return nil, err
	}
	return guest.Establish(guest.OS{}, u)
}

// identifyOffHostCaller is guest.EstablishOffHost on this process for --user.
func identifyOffHostCaller(inv Invocation) (*guest.Identity, error) {
	u, err := guestUser(inv)
	if err != nil {
		return nil, err
	}
	return guest.EstablishOffHost(guest.OS{}, u)
}

// processLayout is the home layout of this process's HOME and XDG_RUNTIME_DIR.
func processLayout() (paths.Layout, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return paths.Layout{}, fmt.Errorf("cli: %w", err)
	}
	return paths.HomeLayout(home, os.Getenv("XDG_RUNTIME_DIR"))
}

// systemClock is the ops' time: the wall clock, and the seat lock's real waits.
type systemClock struct{ lock.Clock }

func (systemClock) Now() time.Time { return time.Now() }

func clock() guest.Clock { return systemClock{lock.SystemClock()} }

// input is the op's stdin, its notice on the run's stderr, timed by the run's clock.
func input(e Env) guest.Input { return guest.Input{Stdin: e.Stdin, Err: e.Stderr, Clock: e.Clock} }

// asSeat runs a seat op as the identified guest on --key's seat, with its output contract, the
// home closed after.
func asSeat(e Env, inv Invocation, op guest.Op, run func(*guest.Identity, paths.SeatKey, *guest.Output) error) term.ExitCode {
	k, err := guestKey(inv)
	if err != nil {
		return guest.Finish(e.Stderr, op, err)
	}
	id, err := identify(inv)
	if err == nil {
		err = errors.Join(run(id, k, guest.NewOutput(e.Stdout, op)), id.Close())
	}
	return guest.Finish(e.Stderr, op, err)
}

// runGuestCheck is `guest check --user U --team T` on the real guest (GU2); the checker
// establishes the identity itself.
func runGuestCheck(e Env, inv Invocation) term.ExitCode {
	u, err := guestUser(inv)
	if err != nil || inv.Team == nil {
		return guest.Finish(e.Stderr, guest.OpCheck, usage(msgGuestFlags))
	}
	return guest.Finish(e.Stderr, guest.OpCheck, guestChecker(e).Check(context.Background(), u, *inv.Team, input(e)))
}

// guestChecker is the real guest's checker with its notices on the run's stderr: stdout is the
// payload a caller captures, and guest check has none.
func guestChecker(e Env) guest.Checker {
	checker := guest.NewChecker()
	checker.Notice = e.Stderr
	return checker
}

// runFindClaude is `guest find-claude --user U` (R77): the identified user's login shell asked
// where claude and node are, each answer a FOUND line on stdout.
func runFindClaude(e Env, inv Invocation) term.ExitCode {
	id, err := identify(inv)
	if err == nil {
		err = errors.Join(findClaude(id, guest.NewOutput(e.Stdout, guest.OpFind)), id.Close())
	}
	return guest.Finish(e.Stderr, guest.OpFind, err)
}

func findClaude(id *guest.Identity, out *guest.Output) error {
	found, err := findShell().Find(context.Background(), id)
	if err != nil {
		return err
	}
	if err := out.Found(guest.ProgramClaude, found.Claude); err != nil {
		return err
	}
	if found.Node == "" {
		return nil
	}
	return out.Found(guest.ProgramNode, found.Node)
}

func runPlaceBundle(e Env, inv Invocation) term.ExitCode {
	return asSeat(e, inv, guest.OpPlaceBundle, func(id *guest.Identity, k paths.SeatKey, out *guest.Output) error {
		return guest.PlaceBundle(context.Background(), id, k, clock(), input(e), out)
	})
}

func runMembership(e Env, inv Invocation) term.ExitCode {
	return asSeat(e, inv, guest.OpMembership, func(id *guest.Identity, k paths.SeatKey, out *guest.Output) error {
		return guest.Membership(id, k, input(e), out)
	})
}

// runGuestRemove is `guest remove`: the seat named by the host play's --key (GU5), or, for a
// person in a container on another host, the LXC seat of the team placed for --checkout, chosen
// among several as `seat handle` chooses (Plan 00269 Task 4.1), the caller identified off-host.
func runGuestRemove(e Env, inv Invocation) term.ExitCode {
	if inv.Has(flagCheckout) {
		return removeByCheckout(e, inv)
	}
	if inv.Has(flagRole) || inv.Has(flagNewest) || inv.Has(flagOldest) {
		return guest.Finish(e.Stderr, guest.OpRemove, usage(msgRemovePick))
	}
	return asSeat(e, inv, guest.OpRemove, func(id *guest.Identity, k paths.SeatKey, out *guest.Output) error {
		if inv.Team == nil {
			return usage(msgGuestTeam)
		}
		return guest.Remove(context.Background(), id, k, clock(), *inv.Team, out)
	})
}

func removeByCheckout(e Env, inv Invocation) term.ExitCode {
	checkout, given := inv.Flag(flagCheckout)
	if !given || inv.Team == nil {
		return guest.Finish(e.Stderr, guest.OpRemove, usage(msgGuestTeam))
	}
	p, err := seatPick(e, inv, verbGuestRemove)
	if err != nil {
		return guest.Finish(e.Stderr, guest.OpRemove, err)
	}
	id, err := identifyOffHost(inv)
	if err != nil {
		return guest.Finish(e.Stderr, guest.OpRemove, err)
	}
	k, err := guest.KeyOffHost(id, *inv.Team, checkout, p)
	if err == nil {
		err = guest.Remove(context.Background(), id, k, clock(), *inv.Team, guest.NewOutput(e.Stdout, guest.OpRemove))
	}
	return guest.Finish(e.Stderr, guest.OpRemove, errors.Join(err, id.Close()))
}

// runPlaceLXC is `seat place-lxc --user U --checkout DIR` (issue 425 A1): guest.PlaceOffHost as
// the identified caller; stdout the seat key alone, the payload a launcher's --key takes.
func runPlaceLXC(e Env, inv Invocation) term.ExitCode {
	checkout, given := inv.Flag(flagCheckout)
	if !given {
		return exits.Write(e.Stderr, usage(msgPlaceCheckout))
	}
	id, err := identifyOffHost(inv)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	k, err := guest.PlaceOffHost(context.Background(), id, checkout, clock(), input(e))
	if err = errors.Join(err, id.Close()); err != nil {
		return exits.Write(e.Stderr, err)
	}
	if _, err := fmt.Fprintln(e.Stdout, k.String()); err != nil {
		return exits.Write(e.Stderr, err)
	}
	return term.ExitOK
}

// runSeatHandle is `seat handle --user U --team T --checkout DIR [--role R] [--newest|--oldest]`
// (Plan 00269 decision 4.1-a, Task 4.1): guest.HandleOffHost as the identified caller; stdout the
// handle alone, the reissue pipe's --handle.
func runSeatHandle(e Env, inv Invocation) term.ExitCode {
	checkout, given := inv.Flag(flagCheckout)
	if !given || inv.Team == nil {
		return exits.Write(e.Stderr, usage(msgSeatHandle))
	}
	p, err := seatPick(e, inv, verbSeatHandle)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	id, err := identifyOffHost(inv)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	h, err := guest.HandleOffHost(id, *inv.Team, checkout, p)
	if err = errors.Join(err, id.Close()); err != nil {
		return exits.Write(e.Stderr, err)
	}
	if _, err := fmt.Fprintln(e.Stdout, h.String()); err != nil {
		return exits.Write(e.Stderr, err)
	}
	return term.ExitOK
}

const (
	msgSeatHandle exits.Template = "teamchat seat handle takes --user U, --team T and --checkout DIR"
	msgPickOrder  exits.Template = "teamchat {} takes --newest or --oldest, not both"
	msgRemovePick exits.Template = "teamchat guest remove takes --role, --newest and --oldest with --checkout only: --key names one seat"
)

// envClaudeConfig is where Claude Code keeps its configuration and transcripts when it is set.
const envClaudeConfig = "CLAUDE_CONFIG_DIR"

// seatPick is the guest.Pick of verb's flags: --role, --newest or --oldest (one, not both), and,
// when stdin is a terminal, a menu of the seats on stderr, answered on stdin; stdout stays the
// payload.
func seatPick(e Env, inv Invocation, verb string) (guest.Pick, error) {
	newest, oldest := inv.Has(flagNewest), inv.Has(flagOldest)
	if newest && oldest {
		return guest.Pick{}, usage(msgPickOrder, exits.Words(verb))
	}
	p := guest.Pick{Verb: verb, NowMS: clock().Now().UnixMilli()}
	if role, given := inv.Flag(flagRole); given {
		p.Role = role
	}
	switch {
	case newest:
		p.Order = guest.OrderNewest
	case oldest:
		p.Order = guest.OrderOldest
	}
	if e.Getenv != nil {
		if dir := e.Getenv(envClaudeConfig); filepath.IsAbs(dir) && filepath.Clean(dir) == dir {
			p.ClaudeHome = dir
		}
	}
	if e.IsTerminal != nil && e.IsTerminal(e.Stdin) {
		p.Choose = func(rows []string) (int, error) { return chooseSeat(e, verb, rows) }
	}
	return p, nil
}

// chooseSeat asks which of rows at the terminal, a numbered menu on stderr: the number is the
// menu's key, never a seat number.
func chooseSeat(e Env, verb string, rows []string) (int, error) {
	lines := &ui.Lines{In: e.Stdin, Out: e.Stderr, Prog: "teamchat", Err: e.Stderr, Clock: e.Clock, IsTerminal: e.IsTerminal}
	choices := make([]ui.Choice, len(rows))
	for i, r := range rows {
		choices[i] = ui.Choice{Key: strconv.Itoa(i + 1), Label: r}
	}
	key, err := lines.Choose(context.Background(), ui.Here("teamchat", verb, "which LXC seat"), "Seat", choices)
	if err = errors.Join(err, lines.Close()); err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(key)
	return n - 1, err
}

func runSetAside(e Env, inv Invocation) term.ExitCode {
	dir, given := inv.Flag("state")
	if !given {
		l, err := memberLayout()
		if err != nil {
			return guest.Finish(e.Stderr, guest.OpSetAside, err)
		}
		dir = l.State()
	}
	return guest.Finish(e.Stderr, guest.OpSetAside, guest.SetAside(context.Background(), clock(), dir, *inv.Team, guest.NewOutput(e.Stdout, guest.OpSetAside)))
}
