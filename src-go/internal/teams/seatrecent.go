package teams

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatways"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// verbSeatRecent is `ccy-teams seats recent`.
const verbSeatRecent = "recent"

// SeatRecent is `ccy-teams seats recent` (Plan 00266 Task B.8): this checkout's pool seats of
// both kinds that last ran here, newest first, in words (seatchoice.Row, with the launcher each
// is resumed by), one of which the person picks. A free seat is resumed by its own launcher
// (seatchoice.Launcher: ccy for a podman seat, cc for a host one) run in the checkout as
// `<launcher> --teams <seat>@<team>`, whose plain launch resumes the seat's recorded
// conversation (`internal seat-resume`). A held seat is never resumed: choosing it says its
// re-attach, or its restore when its session is not running (seatchoice S11), and starts
// nothing (75). Nothing printed names a seat to type (rule project_seat_number_text). With no
// terminal the list is printed on stdout and nothing starts.
type SeatRecent struct {
	Stdout, Stderr io.Writer
	// Checkout is the top of the working directory's checkout.
	Checkout func(context.Context) (string, error)
	// Home is the person's home, for the checkout as shown.
	Home string
	// Teams are the teams with a pool seat in this checkout (system.Cmd.PoolTeams).
	Teams func() ([]string, error)
	// Pool is this checkout's pool seats of team of kind with their holders (system.Cmd.PoolState).
	Pool func(team, kind string) ([]seatchoice.Seat, error)
	// LastRan is what seat of team ran in checkout (conversation.SeatRan): when, its first prompt,
	// and the launcher its record names.
	LastRan     func(checkout, team, seat string) (conversation.Ran, error)
	NowMS       func() int64
	BootMS      func() (int64, error)
	Interactive func() bool
	Choose      func(context.Context, ui.Heading, ui.PickSpec) (ui.Picked, error)
	// Launcher is the installed launcher of a prefix (ccy, cc), as the restore starts it
	// (registry.Launcher): ccy and cc are shell aliases, never programs on PATH.
	Launcher func(prefix string) (string, error)
	// Exec replaces the process with the launcher at path, argv[0] its name, started in dir.
	Exec func(path string, argv []string, dir string) error
}

// ranSeat is one seat that last ran here, with its team and kind.
type ranSeat struct {
	seatchoice.Seat
	team, kind string
}

const recentPrefix = "ccy-teams seats recent: "

// Run is the command over its arguments (after `seats recent`).
func (c *SeatRecent) Run(ctx context.Context, args []string) term.ExitCode {
	if len(args) != 0 {
		return c.say(term.ExitUsage, recentPrefix+"takes no arguments: ccy-teams seats recent. See ccy-teams --help.")
	}
	top, err := c.Checkout(ctx)
	if err != nil {
		return c.say(term.ExitFailure, recentPrefix+"the checkout: "+err.Error())
	}
	shown := term.AbbrevHome(top, c.Home)
	seats, err := c.ranHere(top)
	if err != nil {
		return c.say(term.ExitFailure, recentPrefix+err.Error())
	}
	if len(seats) == 0 {
		return c.say(term.ExitOK, "No seat has run in this checkout ("+shown+") yet: start one with ccy --teams <team> "+
			"(in a container) or cc --teams <team> (on this machine).")
	}
	bootMS, err := c.BootMS()
	if err != nil {
		return c.say(term.ExitFailure, recentPrefix+"when this boot began: "+err.Error())
	}
	nowMS := c.NowMS()
	rows, tags := make([]string, len(seats)), make([]string, len(seats))
	for i, s := range seats {
		rows[i], tags[i] = seatchoice.Row(s.Seat, s.team, nowMS, bootMS)+" · "+launcherWords(s.kind), strconv.Itoa(i)
	}
	if !c.Interactive() {
		for _, row := range rows {
			if _, err := io.WriteString(c.Stdout, row+"\n"); err != nil {
				return c.say(term.ExitFailure, recentPrefix+"could not print the list: "+err.Error())
			}
		}
		return c.say(term.ExitOK, recentPrefix+"run it at a terminal to resume one of these seats.")
	}
	head := flow.Here("Recent seats").About("this checkout · " + shown + " · newest first")
	picked, err := c.Choose(ctx, head, ui.PickSpec{
		Title: "Resume a seat", Header: "The seats that last ran in this checkout. A held seat is re-attached or restored, never started again.",
		Rows: rows, Tags: tags,
	})
	if code, left := flow.ExitCodeOf(err); left {
		return code
	}
	if errors.Is(err, ui.ErrLeave) || errors.Is(err, ui.ErrBack) {
		return c.say(term.ExitOK, "Nothing resumed.")
	}
	if err != nil {
		return c.say(term.ExitFailure, recentPrefix+err.Error())
	}
	i, err := strconv.Atoi(picked.Tag)
	if err != nil || i < 0 || i >= len(seats) {
		return c.say(term.ExitFailure, recentPrefix+"the picker returned a row that was not offered: "+picked.Row)
	}
	return c.resume(seats[i], top, shown, nowMS, bootMS)
}

// ranHere is every pool seat of a launcher's kind in checkout that last ran here, newest first.
func (c *SeatRecent) ranHere(checkout string) ([]ranSeat, error) {
	teams, err := c.Teams()
	if err != nil {
		return nil, fmt.Errorf("this checkout's teams: %w", err)
	}
	var out []ranSeat
	for _, team := range teams {
		for _, kind := range []string{seatchoice.KindPodman, seatchoice.KindHost} {
			ran, err := c.ranOfKind(checkout, team, kind)
			if err != nil {
				return nil, err
			}
			out = append(out, ran...)
		}
	}
	slices.SortStableFunc(out, func(a, b ranSeat) int { return cmp.Compare(b.LastRanMS, a.LastRanMS) })
	return out, nil
}

// ranOfKind is team's pool seats of kind in checkout that last ran here, in seat order.
func (c *SeatRecent) ranOfKind(checkout, team, kind string) ([]ranSeat, error) {
	pool, err := c.Pool(team, kind)
	if err != nil {
		return nil, fmt.Errorf("the %s seats of %s: %w", kind, team, err)
	}
	var out []ranSeat
	for _, s := range seatchoice.Order(pool) {
		ran, err := c.LastRan(checkout, team, s.Name)
		if err != nil {
			return nil, fmt.Errorf("when the seats of %s last ran here: %w", team, err)
		}
		// The seat record is keyed by team and seat alone: another launcher's conversation is
		// not this kind's seat's to resume.
		if ran.Launcher != seatchoice.Launcher(kind) {
			continue
		}
		s.LastRanMS, s.Prompt = ran.MS, ran.Prompt
		if s.Used() {
			out = append(out, ranSeat{Seat: s, team: team, kind: kind})
		}
	}
	return out, nil
}

// resume starts s with its own launcher in checkout, or, for a held seat, says its way on.
func (c *SeatRecent) resume(s ranSeat, checkout, shown string, nowMS, bootMS int64) term.ExitCode {
	if s.Held() {
		msg := "That seat is held by session " + s.HeldBy + ": nothing is started."
		for _, line := range seatways.WaysOn(s.kind, s.team, shown, []seatchoice.Seat{s.Seat}, nowMS, bootMS) {
			msg += "\n" + line
		}
		return c.say(term.ExitBusy, msg)
	}
	launcher := seatchoice.Launcher(s.kind)
	path, err := c.Launcher(launcher)
	if err != nil {
		return c.say(term.ExitFailure, recentPrefix+"the "+launcher+" launcher: "+err.Error())
	}
	if code := c.say(term.ExitOK, "Resuming "+seatchoice.InWords(s.Seat, s.team)+" with "+launcher+" in "+shown+
		": it goes on with its recorded conversation."); code != term.ExitOK {
		return code
	}
	// A successful exec does not return; only a test's Exec returns nil.
	err = c.Exec(path, []string{launcher, "--teams", s.Name + "@" + s.team}, checkout)
	if err == nil {
		return term.ExitOK
	}
	return c.say(term.ExitFailure, recentPrefix+launcher+" could not be started: "+err.Error())
}

// launcherWords is the launcher of a seat of kind and where it runs.
func launcherWords(kind string) string {
	if kind == seatchoice.KindHost {
		return "cc, on this machine"
	}
	return "ccy, in a container"
}

// say prints msg on stderr and gives code; a stderr that cannot be written is a plain failure.
func (c *SeatRecent) say(code term.ExitCode, msg string) term.ExitCode {
	if _, err := io.WriteString(c.Stderr, msg+"\n"); err != nil {
		return term.ExitFailure
	}
	return code
}
