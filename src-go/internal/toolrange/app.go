package toolrange

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/releasever"
)

const usage = `usage: tool-versions status
       tool-versions check    [TOOL...]
       tool-versions update   [TOOL...]
       tool-versions rollback TOOL
       tool-versions hold     TOOL VERSION
       tool-versions release  TOOL VERSION

status    what this host has, from its lock alone; exit 1 when a tool needs somebody (RED)
check     what update would install; changes nothing
update    install the newest release in each tool's range that verifies; with no TOOL, every tool
          this host has; naming a tool it does not have installs it
rollback  put the version before this one back, and hold back the one left
hold      never install VERSION on this host until it is released
release   end a hold
`

// errUsage is a command line that cannot be run as written.
var errUsage = errors.New("wrong command line")

// errOff is a verb that would change a host while the plays still install by the pins.
var errOff = errors.New("tool ranges are not switched on (tool_ranges_enabled in " + RangeFile + "): the plays install the pinned releases")

// App is the tool-versions command. What it did is on stdout; refused releases and errors are on
// stderr. A failure is exit 1, and so is a RED status; a usage error is exit 64.
type App struct {
	Out, Err io.Writer
	Rows     []Row
	Off      bool // the ranges are not switched on: only a verb that changes nothing runs
	Updater  Updater
	// PlayLock takes the play lock for a verb that changes the host, and returns its release.
	PlayLock func(context.Context) (func() error, error)
}

// HelpVerbs is each verb, as the words that name it, so the help detector (internal/helpcheck)
// asks each one for --help.
func HelpVerbs() [][]string {
	return [][]string{{"status"}, {"check"}, {"update"}, {"rollback"}, {"hold"}, {"release"}}
}

// Run runs one command.
func (a App) Run(ctx context.Context, args []string) term.ExitCode {
	var p term.Printer
	code := term.ExitOK
	if term.AsksHelp(args) {
		p.Print(a.Out, usage)
	} else if err := a.dispatch(ctx, &p, args); err != nil {
		code = term.ExitFailure
		if !errors.Is(err, errRed) {
			p.Print(a.Err, "tool-versions: "+err.Error()+"\n")
		}
		if errors.Is(err, errUsage) {
			p.Print(a.Err, usage)
			code = term.ExitUsage
		}
	}
	if p.Err() != nil {
		return term.ExitFailure
	}
	return code
}

// errRed is a status that is red; its lines have said why.
var errRed = errors.New("a tool needs somebody")

func (a App) dispatch(ctx context.Context, p *term.Printer, args []string) (err error) {
	if err := a.judge(args); err != nil {
		return err
	}
	verb, rest := args[0], args[1:]
	if verb != "status" && verb != "check" {
		if a.Off {
			return errOff
		}
		release, lockErr := a.PlayLock(ctx)
		if lockErr != nil {
			return lockErr
		}
		defer func() { err = errors.Join(err, release()) }()
	}
	l, err := a.Updater.read(ctx)
	if err != nil {
		return err
	}
	switch verb {
	case "status":
		return a.status(p, l)
	case "check":
		return a.each(l, rest, func(group []Row) error { return a.check(ctx, p, l, group) })
	case "update":
		return a.each(l, rest, func(group []Row) error { return a.update(ctx, p, group) })
	case "rollback":
		return a.each(l, rest, func(group []Row) error { return a.rollBack(ctx, p, group) })
	default:
		return a.hold(ctx, p, l, verb, rest[0], rest[1])
	}
}

// judge refuses a command line no lock file could make right, before the play lock is waited for.
func (a App) judge(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: name a command", errUsage)
	}
	tools, whole := args[1:], false
	switch args[0] {
	case "status":
		whole = len(tools) == 0
	case "check", "update":
		whole = true
	case "rollback":
		whole = len(tools) == 1
	case "hold", "release":
		if whole = len(tools) == 2; whole {
			if _, err := asked(tools[1]); err != nil {
				return err
			}
			tools = tools[:1]
		}
	}
	if !whole {
		return fmt.Errorf("%w: %q", errUsage, args)
	}
	for _, tool := range tools {
		if _, err := a.row(tool); err != nil {
			return err
		}
	}
	return nil
}

func (a App) row(tool string) (Row, error) {
	at := slices.IndexFunc(a.Rows, func(r Row) bool { return r.Tool == tool })
	if at < 0 {
		return Row{}, fmt.Errorf("%w: %q is no tool of the range file", errUsage, tool)
	}
	return a.Rows[at], nil
}

func asked(version string) (releasever.Version, error) {
	v, err := releasever.ParseVersion(version)
	if err != nil {
		return v, fmt.Errorf("%w: %q is not a version", errUsage, version)
	}
	return v, nil
}

// each calls do for every group of tools that change together: the named ones and those on this
// host when none is named. A follower is in its leader's group when the leader is there too.
func (a App) each(l Lock, names []string, do func([]Row) error) error {
	for _, name := range names {
		if err := a.leads(l, names, name); err != nil {
			return err
		}
	}
	var failed []error // a group that fails does not keep the next from its turn
	here := func(tool string) bool { return l[tool].here() || slices.Contains(names, tool) }
	for _, row := range a.Rows {
		wanted := here(row.Tool) && (len(names) == 0 || slices.Contains(names, row.Tool))
		if !wanted || (row.Follows != "" && here(row.Follows)) {
			continue
		}
		group := []Row{row}
		for _, f := range a.Rows {
			if f.Follows == row.Tool && here(f.Tool) {
				group = append(group, f)
			}
		}
		failed = append(failed, do(group))
	}
	return errors.Join(failed...)
}

// leads refuses a name that no change can start from: an unknown tool, or a follower whose leader
// is on this host and was not named with it.
func (a App) leads(l Lock, names []string, name string) error {
	row, err := a.row(name)
	if err != nil {
		return err
	}
	leader := row.Follows
	if l[leader].here() && !slices.Contains(names, leader) {
		return fmt.Errorf("%w: %s takes the version %s names; name %s", errUsage, name, leader, leader)
	}
	return nil
}

func (a App) status(p *term.Printer, l Lock) error {
	reports, err := Status(a.Rows, l, a.Updater.Resolver.Verifier)
	if err != nil {
		return err
	}
	red := false
	for _, r := range reports {
		mark := "ok   "
		if r.Red {
			red, mark = true, "RED  "
		}
		p.Print(a.Out, mark+r.Tool+": "+r.Text+"\n")
	}
	if red {
		return errRed
	}
	return nil
}

func (a App) check(ctx context.Context, p *term.Printer, l Lock, group []Row) error {
	l = maps.Clone(l)
	for _, tool := range l.pending() {
		l[tool] = l[tool].Drop() // as update does first
	}
	_, out, err := a.Updater.plan(ctx, l, group[0], group[1:])
	a.refused(p, out)
	if err != nil {
		return err
	}
	for _, o := range append([]Outcome{out}, out.Followers...) {
		now := "not installed"
		if c := l[o.Tool].Confirmed; c != nil {
			now = c.Version.String()
		}
		text := "up to date"
		if o.Changed {
			text = o.Now.Version.String() + " can be installed"
		}
		p.Print(a.Out, o.Tool+" "+now+": "+text+"\n")
	}
	return nil
}

func (a App) update(ctx context.Context, p *term.Printer, group []Row) error {
	out, err := a.Updater.Update(ctx, group[0], group[1:]...)
	a.refused(p, out)
	if err != nil {
		return err
	}
	for _, o := range append([]Outcome{out}, out.Followers...) {
		text := "up to date"
		switch {
		case o.Changed:
			text = "installed"
		case o.Signed:
			text = "up to date; its record came from the pin and is the signed one now"
		}
		p.Print(a.Out, o.Tool+" "+o.Now.Version.String()+": "+text+"\n")
	}
	return nil
}

func (a App) refused(p *term.Printer, out Outcome) {
	for _, r := range out.Refused {
		p.Print(a.Err, fmt.Sprintf("tool-versions: %s %s was refused: %s\n", out.Tool, r.Version, r.Err))
	}
}

func (a App) rollBack(ctx context.Context, p *term.Printer, group []Row) error {
	if err := a.Updater.RollBack(ctx, group[0], group[1:]...); err != nil {
		return err
	}
	return a.now(p, group...)
}

func (a App) hold(ctx context.Context, p *term.Printer, l Lock, verb, tool, version string) error {
	row, err := a.row(tool)
	if err != nil {
		return err
	}
	v, err := asked(version)
	if err != nil {
		return err
	}
	c := l[tool].Confirmed
	switch {
	case verb == "hold" && c != nil && c.Version == v:
		return fmt.Errorf("%w: %s %s is installed; use rollback, which holds it back too", errUsage, tool, v)
	case verb == "hold":
		l[tool] = l[tool].Hold(v)
	case !slices.Contains(l[tool].Held, v):
		return fmt.Errorf("%w: %s %s is not held back", errUsage, tool, v)
	default:
		l[tool] = l[tool].Release(v)
	}
	if err := a.Updater.Host.WriteLock(ctx, a.Updater.Path, l); err != nil {
		return err
	}
	return a.now(p, row)
}

// now prints the status of rows after a change.
func (a App) now(p *term.Printer, rows ...Row) error {
	l, err := ReadLock(a.Updater.Path)
	if err != nil {
		return err
	}
	for _, row := range rows {
		r, err := report(row, l[row.Tool], a.Updater.Resolver.Verifier)
		if err != nil {
			return err
		}
		p.Print(a.Out, r.Tool+": "+r.Text+"\n")
	}
	return nil
}
