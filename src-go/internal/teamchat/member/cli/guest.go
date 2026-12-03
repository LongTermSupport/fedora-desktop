package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/guest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/lock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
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
	return guest.Finish(e.Stderr, guest.OpCheck, guest.NewChecker().Check(context.Background(), u, *inv.Team, input(e)))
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

func runGuestRemove(e Env, inv Invocation) term.ExitCode {
	return asSeat(e, inv, guest.OpRemove, func(id *guest.Identity, k paths.SeatKey, out *guest.Output) error {
		if inv.Team == nil {
			return usage(msgGuestTeam)
		}
		return guest.Remove(context.Background(), id, k, clock(), *inv.Team, out)
	})
}

// runPlaceLXC is `seat place-lxc --user U --checkout DIR` (issue 425 A1): guest.PlaceOffHost as
// the identified caller; stdout the seat key alone, the payload a launcher's --key takes.
func runPlaceLXC(e Env, inv Invocation) term.ExitCode {
	checkout, given := inv.Flag("checkout")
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

// runSeatHandle is `seat handle --user U --team T --checkout DIR [--role R]` (Plan 00269
// decision 4.1-a): guest.HandleOffHost as the identified caller; stdout the handle alone, the
// reissue pipe's --handle.
func runSeatHandle(e Env, inv Invocation) term.ExitCode {
	checkout, given := inv.Flag("checkout")
	if !given || inv.Team == nil {
		return exits.Write(e.Stderr, usage(msgSeatHandle))
	}
	id, err := identifyOffHost(inv)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	role, chosen := inv.Flag("role")
	if !chosen {
		role = ""
	}
	h, err := guest.HandleOffHost(id, *inv.Team, checkout, role)
	if err = errors.Join(err, id.Close()); err != nil {
		return exits.Write(e.Stderr, err)
	}
	if _, err := fmt.Fprintln(e.Stdout, h.String()); err != nil {
		return exits.Write(e.Stderr, err)
	}
	return term.ExitOK
}

const msgSeatHandle exits.Template = "teamchat seat handle takes --user U, --team T and --checkout DIR"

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
