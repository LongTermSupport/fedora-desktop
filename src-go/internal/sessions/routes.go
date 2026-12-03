package sessions

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessprobe"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tmuxccy"
)

// kindCancelled is the signal that withdraws a warning.
const kindCancelled = "reboot-cancelled"

// projectInfo is one live project: its directory, its live sessions in listing order, and
// where its daemon is reached when it has a ccy session with a container.
type projectInfo struct {
	Dir       string
	Sessions  []string
	Engine    string
	Container string
	// SeatSignal, when set, makes this entry a host cc session that is a team seat, not a
	// project: the signal is written to this file for its teamchat link (Plan 00265 R87), and
	// Sessions holds its one name.
	SeatSignal string
}

// route is how a project's daemon CLI is run, and the project root it is told.
type route struct {
	cmd  []string
	root string
	via  string
}

func daemonCLI(dir string) string { return dir + "/.claude/hooks-daemon/bin/hooks-daemon" }

// route reaches a project's daemon where its venv is. For a project with a ccy session that is
// inside the container: most projects run only ccy, and their daemon has no venv on the host
// at all. A project with only cc sessions is reached on the host. A signal is a file in the
// project's own tree, which the container and the host share, so one delivery per project
// reaches every ccy session in it. Only the ccy supervisor reads that file and shows the
// warning; cc runs claude with no supervisor, so a cc session is never shown it, and a warning
// names every cc session as such (checkProjects).
func (p projectInfo) route() route {
	if p.Container != "" {
		return route{
			cmd:  []string{p.Engine, "exec", p.Container, daemonCLI(containerWorkspace)},
			root: containerWorkspace,
			via:  " (in container " + p.Container + ")",
		}
	}
	return route{cmd: []string{daemonCLI(p.Dir)}, root: p.Dir}
}

// run is the route's command with args after it.
func (r route) run(args ...string) execx.Cmd {
	return execx.Cmd{Name: r.cmd[0], Args: slices.Concat(r.cmd[1:], args)}
}

// sessionContainers is the engine and container found in each session's process tree, from
// the live pane and process tables, and the sessions whose tree runs the ccy launcher. A failed
// read is reported and returned: "could not look" must not read as "no container".
func (a *App) sessionContainers(ctx context.Context) ([]sessprobe.Owner, map[string]bool, error) {
	panes, err := a.Tmux.Panes(ctx)
	if err != nil {
		a.failErr(err)
		return nil, nil, errReported
	}
	table, err := sessprobe.ProcessTable(ctx, a.Runner)
	if err != nil {
		a.fail("the process table could not be read, so no session can be matched to its container: " + strings.TrimSpace(err.Error()))
		return nil, nil, errReported
	}
	procs, err := sessprobe.ParseProcs(table)
	if err != nil {
		a.failErr(err)
		return nil, nil, errReported
	}
	return sessprobe.SessionContainers(panes, procs), sessprobe.SessionLaunchers(panes, procs), nil
}

// sidecarDirs are where a project's hooks daemon keeps its sessions' context sidecars: its
// untracked directory, which is the project's own untracked/ when the project is the daemon's
// own checkout.
func sidecarDirs(dir string) []string {
	return []string{
		filepath.Join(dir, ".claude", "hooks-daemon", "untracked", "context-sidecar"),
		filepath.Join(dir, "untracked", "context-sidecar"),
	}
}

// hasSidecar reports whether a session of the project has written a context sidecar, a regular
// <session>.json that is not hidden: that is how its daemon's `signal --all-sessions` finds a
// session to warn (Plan 00265 R85). A directory that does not exist holds none; one that
// cannot be read is an error, never "none".
func hasSidecar(dir string) (bool, error) {
	for _, d := range sidecarDirs(dir) {
		entries, err := os.ReadDir(d)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		for _, e := range entries {
			if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".json") && !strings.HasPrefix(e.Name(), ".") {
				return true, nil
			}
		}
	}
	return false, nil
}

// sidecarProjects splits the projects with a hooks-daemon CLI by whether their daemon can find a
// session to signal. A project with no sidecar and a ccy session cannot be warned: it comes back
// as unseen, for the refusal. One with only cc sessions (no supervisor would show a warning) or
// one a withdrawal would reach (no warning reached it) is said and left out. A project with no
// CLI is kept for probeProjects' refusal. False, reported, when a project's sidecars cannot be
// read.
func (a *App) sidecarProjects(kind string, projects []projectInfo, told map[string]bool) ([]projectInfo, []projectInfo, bool) {
	var kept, unseen []projectInfo
	var leftOut []string
	for _, p := range projects {
		if !a.Executable(daemonCLI(p.Dir)) {
			kept = append(kept, p)
			continue
		}
		has, err := hasSidecar(p.Dir)
		if err != nil {
			a.fail("the context sidecars of " + p.Dir + " could not be read, so nothing is signalled and nothing may reboot: " + err.Error())
			return nil, nil, false
		}
		switch {
		case has:
			kept = append(kept, p)
		case p.Container != "" && kind != kindCancelled:
			unseen = append(unseen, p)
		default:
			leftOut = append(leftOut, "Not signalled: no session in "+p.Dir+" has written a context sidecar, which is how its hooks daemon finds a session to signal; it has no ccy session to show a warning, or no warning reached it.")
		}
	}
	for _, line := range untold(told, leftOut) {
		a.sayf("%s\n", line)
	}
	return kept, unseen, true
}

// signalFailure is why a project's signal command failed: its exit, its output having been
// streamed above, or the error that kept it from running.
func signalFailure(err error) string {
	if exitErr, ok := errors.AsType[*execx.ExitError](err); ok {
		return "exit " + strconv.Itoa(exitErr.Code)
	}
	return err.Error()
}

// groupProjects splits the live sessions into projects (each directory once, in order of first
// appearance) and the ccy sessions that have no container, so no agent in them to warn: those
// whose launcher still runs are at ccy's startup prompts (starting), the rest have stopped
// (Plan 00265 R86).
func groupProjects(sessions []tmuxccy.Session, owners []sessprobe.Owner, launchers map[string]bool) ([]projectInfo, []string, []string) {
	containers := map[string]sessprobe.Owner{}
	for _, o := range owners {
		if o.HasContainer() {
			containers[o.Session] = o
		}
	}
	var projects []projectInfo
	var starting, stopped []string
	for _, s := range sessions {
		if s.Name == "" || s.Path == "" {
			continue
		}
		owner, hasContainer := containers[s.Name]
		if strings.HasPrefix(s.Name, "ccy-") && !hasContainer {
			if launchers[s.Name] {
				starting = append(starting, "  "+s.Name+"  in "+s.Path)
			} else {
				stopped = append(stopped, "  "+s.Name+"  in "+s.Path)
			}
			continue
		}
		i := slices.IndexFunc(projects, func(p projectInfo) bool { return p.Dir == s.Path })
		if i < 0 {
			projects = append(projects, projectInfo{Dir: s.Path})
			i = len(projects) - 1
		}
		projects[i].Sessions = append(projects[i].Sessions, s.Name)
		// A project with a ccy session is reached in the first such session's container.
		if hasContainer && projects[i].Container == "" {
			projects[i].Engine, projects[i].Container = owner.Engine, owner.Container
		}
	}
	return projects, starting, stopped
}

// brokenProject is a project whose CLI exists but cannot run, with what it said.
type brokenProject struct {
	project projectInfo
	said    string
}

// checkProjects finds every reason a live session could not be given the signal BEFORE any is:
// a session list that cannot be read, a project with no hooks-daemon CLI, and (for a warning)
// a CLI that cannot run where its session is reached. Every session that cannot be warned is
// listed with what to do about it, not just the first. The reports go to stderr; the projects
// to signal come back.
func (a *App) checkProjects(ctx context.Context, kind string) ([]projectInfo, error) {
	return a.checkProjectsTelling(ctx, kind, nil)
}

// checkProjectsTelling is checkProjects for a countdown that checks more than once (Plan 00265
// R88): a left-out or not-shown session already in told is not named again, and each one named
// is added to it. A nil told names every one. A refusal comes back with the host seat entries
// alone (R87), which a withdrawal still tells.
func (a *App) checkProjectsTelling(ctx context.Context, kind string, told map[string]bool) ([]projectInfo, error) {
	// Read whole first: a listing that failed would otherwise read as "no sessions", after
	// which a reboot would proceed with every session unwarned.
	sessions, err := a.Tmux.List(ctx)
	if err != nil {
		a.failErr(err)
		a.fail("the live session list could not be read, so nothing is signalled and nothing may reboot.")
		return nil, errReported
	}
	if len(sessions) == 0 {
		return nil, nil
	}
	owners, launchers, err := a.sessionContainers(ctx)
	if err != nil {
		a.fail("the live sessions could not be matched to their containers, so nothing is signalled and nothing may reboot.")
		return nil, errReported
	}
	projects, starting, stopped := groupProjects(sessions, owners, launchers)
	if starting = untold(told, starting); len(starting) > 0 {
		a.sayf("Left out, at ccy's startup prompts: these ccy sessions have no container yet, so there is no agent in them to warn:\n%s\n",
			strings.Join(starting, "\n"))
	}
	if stopped = untold(told, stopped); len(stopped) > 0 {
		a.sayf("Left out, stopped: these ccy sessions have no container and no ccy launcher running, so nothing in them can be warned. End each (run ccy-sessions and press Ctrl-X on it):\n%s\n",
			strings.Join(stopped, "\n"))
	}
	seatEntries, seats, unshown := a.ccSessions(sessions)
	if seats = untold(told, seats); kind != kindCancelled && len(seats) > 0 {
		a.sayf("Told by teamchat: these cc sessions are team seats with no ccy supervisor, so the warning reaches each through its teamchat link, as teamchat's own delivery:\n%s\n",
			strings.Join(seats, "\n"))
	}
	if unshown = untold(told, unshown); kind != kindCancelled && len(unshown) > 0 {
		a.sayf("Not shown the warning: these cc sessions run claude on the host with no ccy supervisor, and the supervisor is what puts the warning in front of an agent. Their project is still signalled (any ccy session in it is told); finish or hand off in these yourself:\n%s\n",
			strings.Join(unshown, "\n"))
	}
	projects, unseen, ok := a.sidecarProjects(kind, projects, told)
	if !ok {
		return seatEntries, errReported
	}
	missing, broken := a.probeProjects(ctx, kind, projects)
	if len(missing) == 0 && len(broken) == 0 && len(unseen) == 0 {
		return append(projects, seatEntries...), nil
	}
	a.reportRefusals(missing, broken, unseen)
	// The host seats need no project's daemon, so a withdrawal can still reach them.
	return seatEntries, errReported
}

// untold is the lines not yet in told, each then added to it; a nil told keeps them all.
func untold(told map[string]bool, lines []string) []string {
	if told == nil {
		return lines
	}
	var fresh []string
	for _, l := range lines {
		if !told[l] {
			told[l] = true
			fresh = append(fresh, l)
		}
	}
	return fresh
}

// probeProjects sorts the projects whose daemon cannot be used into those with no CLI and those
// whose CLI cannot run. An executable CLI can still be unable to run, as the host's is for a
// project whose daemon has no venv there, so a warning first asks each route for `signal
// --help`, which changes nothing but must start the daemon's python. A withdrawal skips this: it
// reaches every project it can.
func (a *App) probeProjects(ctx context.Context, kind string, projects []projectInfo) ([]projectInfo, []brokenProject) {
	var missing []projectInfo
	var broken []brokenProject
	for _, p := range projects {
		if !a.Executable(daemonCLI(p.Dir)) {
			missing = append(missing, p)
			continue
		}
		if kind == kindCancelled {
			continue
		}
		out, err := execx.Combined(ctx, a.Runner, p.route().run("signal", "--help"))
		if err != nil {
			if strings.TrimSpace(out) == "" {
				out = err.Error()
			}
			broken = append(broken, brokenProject{project: p, said: out})
		}
	}
	return missing, broken
}

// reportRefusals names every session that cannot be warned, and what to do about each.
func (a *App) reportRefusals(missing []projectInfo, broken []brokenProject, unseen []projectInfo) {
	a.reportUnseen(unseen)
	if len(missing) > 0 {
		a.fail("these live sessions cannot be warned: their project has no hooks-daemon CLI.")
		for _, p := range missing {
			for _, name := range p.Sessions {
				a.sayf("  %s  in %s  (expected %s)\n", name, p.Dir, daemonCLI(p.Dir))
			}
		}
	}
	if len(broken) > 0 {
		a.fail("these live sessions cannot be warned: their project's hooks-daemon CLI cannot run.")
		for _, b := range broken {
			via := b.project.route().via
			for _, name := range b.project.Sessions {
				a.sayf("  %s  in %s%s: its hooks-daemon CLI cannot run:\n", name, b.project.Dir, via)
			}
			for line := range strings.SplitSeq(strings.TrimRight(b.said, "\n"), "\n") {
				a.sayf("      %s\n", line)
			}
		}
	}
	a.sayf("For each session above, either end it (run ccy-sessions and press Ctrl-X on it), or install or repair the daemon in its project (the hooks-daemon skill, 'install'). Nothing was signalled.\n")
}

// reportUnseen names every session of a ccy project whose daemon would find no session to warn
// (Plan 00265 R85), and what turns the finding on.
func (a *App) reportUnseen(unseen []projectInfo) {
	if len(unseen) == 0 {
		return
	}
	a.fail("these live sessions cannot be warned: no session in their project has written a context sidecar, which is how its hooks daemon finds a session to warn. Turn on the context_sidecar status-line handler in that project's .claude/hooks-daemon.yaml and restart its daemon.")
	for _, p := range unseen {
		for _, name := range p.Sessions {
			a.sayf("  %s  in %s%s\n", name, p.Dir, p.route().via)
		}
	}
}

// minutesFlag is " --minutes N" for a warning, empty for a withdrawal.
func minutesFlag(minutes int) string {
	if minutes <= 0 {
		return ""
	}
	return " --minutes " + strconv.Itoa(minutes)
}

// deliverSignal invokes the daemon CLI of each project once and returns how many it reached.
// A warning stops at the first project that refuses, so the caller can withdraw it. A
// withdrawal carries on past a refusal: every project it reaches is one fewer left waiting for
// a reboot that is not coming. A dry run says what it would do and signals nothing. The CLI's
// own stdout goes to stderr: this tool's stdout is its payload.
func (a *App) deliverSignal(ctx context.Context, projects []projectInfo, kind string, minutes int, dryRun bool) (int, error) {
	seats := slices.DeleteFunc(slices.Clone(projects), func(p projectInfo) bool { return p.SeatSignal == "" })
	projects = slices.DeleteFunc(slices.Clone(projects), func(p projectInfo) bool { return p.SeatSignal != "" })
	seatErr := a.tellHostSeats(seats, kind, minutes, dryRun)
	if seatErr != nil && kind != kindCancelled {
		return 0, seatErr
	}
	failed := seatErr != nil
	if len(projects) == 0 && failed {
		return 0, errReported
	}
	if len(projects) == 0 && len(seats) > 0 {
		return len(seats), nil
	}
	if len(projects) == 0 {
		a.sayf("No CCY or cc sessions need warning; nothing to signal.\n")
		return 0, nil
	}
	args := []string{"signal", kind}
	if minutes > 0 {
		args = append(args, "--minutes", strconv.Itoa(minutes))
	}
	args = append(args, "--all-sessions")
	for _, p := range projects {
		r := p.route()
		if dryRun {
			a.sayf("would signal %s%s to %s%s\n", kind, minutesFlag(minutes), p.Dir, r.via)
			continue
		}
		cmd := r.run(slices.Concat(args, []string{"--project-root", r.root})...)
		cmd.Stdout, cmd.Stderr = a.Stderr, a.Stderr
		if _, err := a.Runner.Run(ctx, cmd); err != nil {
			a.fail("signalling " + kind + " to " + p.Dir + r.via + " failed (" + signalFailure(err) + ").")
			if kind != kindCancelled {
				return 0, errReported
			}
			failed = true
			continue
		}
		sent := ""
		if minutes > 0 {
			sent = " (" + strconv.Itoa(minutes) + " min)"
		}
		a.sayf("signalled %s%s to %s%s\n", kind, sent, p.Dir, r.via)
	}
	if failed {
		return 0, errReported
	}
	return len(projects) + len(seats), nil
}

// signalProjects checks every live project, then signals each once. Every project is checked
// BEFORE any is signalled, so a refusal leaves no project half-warned about a reboot that is
// then not going to happen.
func (a *App) signalProjects(ctx context.Context, kind string, minutes int, dryRun bool) (int, error) {
	projects, err := a.checkProjects(ctx, kind)
	if err != nil && kind == kindCancelled && len(projects) > 0 {
		// A refused check still names the host seats, which need no project's daemon: a
		// withdrawal reaches them, as it reaches every project it can (Plan 00265 R87).
		if _, seatErr := a.deliverSignal(ctx, projects, kind, minutes, dryRun); seatErr != nil {
			return 0, errors.Join(err, seatErr)
		}
	}
	if err != nil {
		return 0, err
	}
	return a.deliverSignal(ctx, projects, kind, minutes, dryRun)
}
