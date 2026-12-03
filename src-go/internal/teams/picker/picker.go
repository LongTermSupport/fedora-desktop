// Package picker is ccy-teams with no argument: the list of teams, seats and people, a key for
// each thing that can be done to one, and the offers made on the way in (create a team, lift a
// path limit, update what is out of date, join the team that covers this checkout). It decides
// what a key means and hands the work to the flows: seats, Element and passwords, create, apply
// and remove.
package picker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/gitx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostcheckout"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/systemd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/create"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/login"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/lxcadd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/lxcsession"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/ops"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/restart"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seats"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/settings"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/shutdown"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/winddown"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// readWhy is what sudo is asked for when the members of a team can only be read as root.
const readWhy = "Reading who is in each team, and whether its people are signed in, is done as root: " +
	"the team's admin token is root's. play-agent-bus.yml installs a sudoers rule that lets ccy-teams " +
	"read this without a password, unless host_vars sets agent_bus_read_only_sudoers: false; without " +
	"the rule, sudo asks."

// maxNoOps is how many refused attempts in a row end the picker: a terminal that answers
// every key with nothing would otherwise loop for ever.
const maxNoOps = 3

// V2Wizards are the wizards over a v2 team the picker's team row offers, each ending in an exit
// code (package v2wizard).
type V2Wizards interface {
	Settings(ctx context.Context, team string) term.ExitCode
	LXCAdd(ctx context.Context, team string) term.ExitCode
	Remove(ctx context.Context, team string) term.ExitCode
}

// Picker is the interactive list. Every dependency is a field so a test stands in for each.
type Picker struct {
	Kit    *flow.Kit
	Board  *board.Collector
	Ops    *ops.Ops
	Create *create.Wizard
	Login  *login.Login
	Seats  *seats.Seats
	Lxc    *lxcadd.Adder
	// Shutdown is the team row's "Close every session of <team> (compact, then exit)"; teams.Wire
	// sets it.
	Shutdown *shutdown.Shutdown
	// Restart is the team row's "Restart the team's desktop sessions"; teams.Wire sets it.
	Restart *restart.Restart
	// WindDown is the team row's "Compact every session of <team> (stays open)"; teams.Wire sets
	// it.
	WindDown *winddown.WindDown
	// LxcSession is an LXC member row's "Start its session in its LXC container"; teams.Wire sets it.
	LxcSession *lxcsession.Starter
	// Settings is the team row's "Edit settings"; teams.Wire sets it.
	Settings *settings.Settings
	// V2Wizards are a v2 team row's Edit settings, Add an LXC container's agent and Take down;
	// teams.Wire sets it.
	V2Wizards V2Wizards
	// Humans is a v2 team's person's new password and sessions; teams.Wire sets it.
	Humans HumanAdmin
	// Session is the Running sessions view's hot control (Tab); teams.Wire sets it.
	Session SessionControl

	Declare *declare.Client
	Git     *gitx.Git
	// Checkouts says whether the folder the picker runs in is a checkout a session may start in.
	Checkouts *hostcheckout.Finder

	Stdin  io.Reader
	Stdout io.Writer
	// Here is the folder the command was run in; Columns is how wide its terminal is (0 unknown).
	Here     func() string
	Columns  func() int
	Home     string
	StateDir string
}

// New is the Picker over a host and the flows it hands work to.
func New(h *host.Host, kit *flow.Kit, b *board.Collector, o *ops.Ops, c *create.Wizard, l *login.Login, s *seats.Seats, x *lxcadd.Adder) *Picker {
	return &Picker{
		Kit: kit, Board: b, Ops: o, Create: c, Login: l, Seats: s, Lxc: x, Declare: h.Declare, Git: h.Git,
		Checkouts: h.Checkouts,
		Stdin:     h.Stdin, Stdout: h.Stdout, Here: h.Here, Home: h.Home, StateDir: h.StateDir,
		Columns: func() int { return h.Columns(h.Stdout) },
	}
}

// run is one run of the picker: the header lines built once, the pass being shown, its rows
// laid out, and which list shows it.
type run struct {
	p     *Picker
	frame frame
	snap  *board.Snapshot
	table board.Table
	noOps int
	view  view
	// startRow is where the list's cursor starts on the next pass (from 1; 0 the top): after
	// Esc then an arrow in a row's menu, the row the arrow moves to from the menu's row.
	startRow int
	// lxcStarts is the LXC member rows of the pass whose menu offers starting its session, by
	// team and handle (lxcStartKey); read once a pass, as the menus and footers have no context.
	lxcStarts map[string]bool
}

// lxcStartKey is a row's key in run.lxcStarts.
func lxcStartKey(row board.Row) string { return row.Team + "\x00" + row.Handle }

// setSnap makes s the pass shown, with which of its LXC member rows offer starting a session
// (lxcsession.Starter.OffersAll, asked once for the pass); none where no Starter is wired.
func (r *run) setSnap(ctx context.Context, s *board.Snapshot) {
	r.snap = s
	r.lxcStarts = map[string]bool{}
	if r.p.LxcSession == nil {
		return
	}
	var rows []board.Row
	for _, row := range s.Rows {
		if row.Kind == board.KindLxc && row.Handle != "" && row.Handle != "-" {
			rows = append(rows, row)
		}
	}
	for i, offers := range r.p.LxcSession.OffersAll(ctx, rows) {
		r.lxcStarts[lxcStartKey(rows[i])] = offers
	}
}

// Run is ccy-teams with no argument: the list of teams, seats and people, and a key for
// each thing that can be done to one.
func (p *Picker) Run(ctx context.Context) term.ExitCode {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	return p.run(ctx)
}

func (p *Picker) run(ctx context.Context) term.ExitCode {
	if !p.Kit.Term.IsTerminal(p.Stdin) || !p.Kit.Term.IsTerminal(p.Stdout) {
		p.Kit.Out.Print(p.Kit.Stderr, "ccy-teams needs a terminal: it attaches sessions to the one you are in. "+
			"ccy-teams --list prints the table instead.\n")
		return term.ExitFailure
	}
	// The session only ends by leaving; an error that is not a leave has already said why.
	if code, ok := flow.ExitCodeOf(p.pickerSession(ctx)); ok {
		return code
	}
	return term.ExitFailure
}

// pickerSession is the start-up offers, then the loop. It always ends in a leaveError. The
// start-up (this first read, the offers' and the loop's first pass) shares one read of the
// teams unless an offer changes them (SPEC-view.md V41).
func (p *Picker) pickerSession(ctx context.Context) error {
	if err := p.Kit.Interrupted(ctx); err != nil {
		return err
	}
	p.Board.HoldTeams()
	first, err := p.Board.Refresh(ctx)
	if err != nil {
		return flow.Leave(term.ExitFailure)
	}
	if len(first.Teams) == 0 && len(first.V2Teams) == 0 {
		return p.offerCreate(ctx)
	}
	if err = p.offerPathLimits(ctx); err != nil {
		return err
	}
	if err = p.offerDescriptions(ctx); err != nil {
		return err
	}
	if err = p.offerUpdate(ctx); err != nil {
		return err
	}
	above, err := p.pickerFrame(ctx)
	if err != nil {
		p.Kit.Term.PrintError(err.Error())
		return flow.Leave(term.ExitFailure)
	}
	return (&run{p: p, frame: above}).loop(ctx)
}

// frame is what stays above the rows whichever row the cursor is on: where a new session would
// start and what RESTORE means. It is built once; the column headings are each pass's.
// newRefusal is why no session can start in this folder, "" when one can: the header line and
// every menu's start line are both drawn from it, so they never disagree.
type frame struct {
	newLine, restoreLine string
	newRefusal           string
}

// header is the picker's header with footer, the line naming the row's actions, and rest, the
// row's columns a narrow table moved off it, among the rest; both are empty for the Exit row.
func (r *run) header(footer, rest string) string {
	heading := r.table.Heading()
	if r.p.Kit.Term.ColourOn(r.p.Stdout) {
		heading = term.Bold + heading + term.Reset
	}
	if rest != "" {
		rest = "This row: " + rest
	}
	return ui.Header(
		"Enter lists what can be done to the row, help among it   Running sessions is the last row   Esc or q quit",
		footer, rest, r.frame.newLine, r.frame.restoreLine, heading,
	)
}

func (p *Picker) pickerFrame(ctx context.Context) (frame, error) {
	restore := "off"
	wants := filepath.Join(p.Home, ".config/systemd/user/default.target.wants/ccy-sessions-restore.service")
	if _, err := os.Stat(wants); err == nil {
		restore = "on"
	} else if !errors.Is(err, fs.ErrNotExist) {
		return frame{}, fmt.Errorf("look for the restore service: %w", err)
	}
	var refusal, newLine string
	switch here, err := p.Checkouts.Find(ctx, ""); {
	case err != nil:
		refusal = err.Error()
	case here.Top == "":
		refusal = p.Kit.Abbrev(p.Here()) + " is not a project folder (no git repository)"
	case !here.Host():
		refusal = here.Refusal(p.Kit.Abbrev(here.Top))
	default:
		newLine = "A new ccy session (Enter on a row) starts in the row's team, in " + p.Kit.Abbrev(here.Top)
	}
	if refusal != "" {
		newLine = "A new ccy session is unavailable: " + refusal
	}
	return frame{
		newLine: newLine, newRefusal: refusal,
		restoreLine: "RESTORE: whether the seat's session is started again after a reboot; session restore on this machine is " +
			restore + " (ccy_restore_sessions)",
	}, nil
}

// rowHeaders is the header of each row, with that row's actions in words, and last the
// Running sessions row's.
func (r *run) rowHeaders() []string {
	headers := make([]string, 0, len(r.snap.Rows)+1)
	for _, row := range r.snap.Rows {
		headers = append(headers, r.header(r.footerFor(row), r.table.Rest(row)))
	}
	return append(headers, r.header("This row: Enter shows the running sessions, and what can be done to each", ""))
}

// listHeading is the teams list's heading: how many teams there are, and which are not up.
func (r *run) listHeading() ui.Heading {
	teams := slices.Concat(r.snap.Teams, r.snap.V2Teams)
	context := plural(len(teams), "team")
	var down []string
	for _, team := range teams {
		if r.snap.StateOf(team) != systemd.HomeserverUp {
			down = append(down, team)
		}
	}
	if len(down) > 0 {
		context += " · not up: " + strings.Join(down, ", ")
	}
	return flow.Here().About(context)
}

// loop shows the list, does what a key asks, and shows the list again, until a flow leaves.
func (r *run) loop(ctx context.Context) error {
	for first := true; ; first = false {
		if err := r.once(ctx, first); err != nil {
			return err
		}
	}
}

// once is one pass of the loop: collect, show, and do what the key chosen asks. nil goes round
// again; leaving, with any exit code, is a leaveError.
func (r *run) once(ctx context.Context, first bool) error {
	p := r.p
	if err := p.Kit.Interrupted(ctx); err != nil {
		return err
	}
	s, err := p.collectWithSudo(ctx)
	if err != nil {
		return err
	}
	r.setSnap(ctx, s)
	if len(s.Rows) == 0 {
		return p.offerCreate(ctx)
	}
	if r.view == viewSessions {
		return r.sessionsPass(ctx)
	}
	if first {
		if err = r.offerJoinHere(ctx); err != nil {
			return err
		}
	}
	return r.listPass(ctx)
}

// listPass shows the teams list once and does what was chosen: a row's action, from its menu
// or by the shortcut shown beside it there, or the list's own Running sessions row.
func (r *run) listPass(ctx context.Context) error {
	p := r.p
	r.table = board.Layout(r.snap.Rows, p.rowWidth())
	menus := make([]ui.Menu, len(r.snap.Rows))
	for i, row := range r.snap.Rows {
		menus[i] = r.menuFor(row)
	}
	picked, err := p.Kit.Choose(ctx, r.listHeading(), ui.PickSpec{
		Title: "Agent teams", Header: r.header("", ""), RowHeaders: r.rowHeaders(),
		Rows: r.shownRows(), Tags: r.tags(), Actions: listActions, Menus: menus,
		StartRow: r.startRow,
	})
	r.startRow = 0
	switch {
	case errors.Is(err, ui.ErrLeave):
		if err = p.Kit.Interrupted(ctx); err != nil {
			return err
		}
		return flow.Leave(term.ExitOK)
	case errors.Is(err, ui.ErrBack):
		r.startRow = r.rowAfter(picked.Tag, ui.MovedBy(err))
		if err = p.Kit.Interrupted(ctx); err != nil {
			return err
		}
		return r.count(flow.Done)
	case err != nil:
		return err
	case picked.Action == actSessions:
		r.view = viewSessions
		return nil
	}
	row, ok := r.snap.RowAt(picked.Tag)
	if !ok {
		p.Kit.Tell("That row has changed; the list has been refreshed.")
		p.Kit.BackToList(ctx)
		return nil
	}
	res, err := r.do(ctx, picked.Action, row)
	if err != nil {
		return err
	}
	return r.count(res)
}

// rowAfter is the list line, from 1, the cursor moves to from the row tagged tag by move, kept
// on the list's lines (the rows, the Running sessions row, Exit); 0 when the tag names no row.
func (r *run) rowAfter(tag string, move int) int {
	at, err := strconv.Atoi(tag)
	if err != nil || at < 0 || at >= len(r.snap.Rows) {
		return 0
	}
	lines := len(r.snap.Rows) + len(listActions) + 1
	return min(max(at+move+1, 1), lines)
}

// count tallies refusals in a row; any other outcome starts the tally again.
func (r *run) count(res flow.Result) error {
	if res != flow.Refused {
		r.noOps = 0
		return nil
	}
	r.noOps++
	if r.noOps < maxNoOps {
		return nil
	}
	r.p.Kit.Tell("Nothing attached or started after " + strconv.Itoa(maxNoOps) + " tries.")
	return flow.Leave(term.ExitFailure)
}

// shownRows is the rows as fzf shows them, in colour where colour is on.
func (r *run) shownRows() []string {
	colour := r.p.Kit.Term.ColourOn(r.p.Stdout)
	rows := make([]string, 0, len(r.snap.Rows))
	for _, row := range r.snap.Rows {
		if colour {
			rows = append(rows, r.table.Painted(row))
		} else {
			rows = append(rows, r.table.Text(row))
		}
	}
	return rows
}

// rowWidth is how wide a row of the list can be: the terminal less the frame around it; 0 when
// the terminal does not say, which lays the rows out with no limit.
func (p *Picker) rowWidth() int {
	if columns := p.Columns(); columns > ui.RowChrome {
		return columns - ui.RowChrome
	}
	return 0
}

// tags number the rows, so two rows that read the same are still two rows to choose from.
func (r *run) tags() []string {
	tags := make([]string, 0, len(r.snap.Rows))
	for i := range r.snap.Rows {
		tags = append(tags, strconv.Itoa(i))
	}
	return tags
}

// collectWithSudo is a pass over the machine; when the members can only be read as root it asks
// for sudo once, and reads again.
func (p *Picker) collectWithSudo(ctx context.Context) (*board.Snapshot, error) {
	s, err := p.Board.Collect(ctx)
	if err != nil {
		return nil, flow.Leave(term.ExitFailure)
	}
	if s.NeedSudo == "" {
		return s, nil
	}
	if !p.Kit.SudoReady(ctx, readWhy) {
		p.Kit.Term.PrintError("so the teams' members cannot be shown, and nothing was changed. " +
			"ccy-teams --list shows the teams without them.")
		return nil, flow.Leave(term.ExitFailure)
	}
	s, err = p.Board.Collect(ctx)
	if err != nil {
		return nil, flow.Leave(term.ExitFailure)
	}
	if s.NeedSudo != "" {
		p.Kit.Term.PrintError("sudo took your password but still refuses agent-bus list, so the members cannot be shown.")
		return nil, flow.Leave(term.ExitFailure)
	}
	return s, nil
}
