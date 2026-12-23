package lightning

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/desktopenv"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning/watch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/matrixclients"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// The close and reopen verbs (L21-L26, issue #543): Plan 00276's deploy closes every running
// team instance before it installs a new Lightning build, and opens the same teams again after,
// so a run never leaves the owner on the old build.
const (
	verbClose   = "close"
	verbReopen  = "reopen"
	verbRestart = "restart"
	verbSkew    = "skew"

	// CloseBound is how long close waits for the instances to quit after their one SIGTERM
	// (Lightning's first SIGTERM is an orderly quit that writes its settings; a second one
	// exits at once, so none is sent). CloseStep is one look within it.
	CloseBound = 30 * time.Second
	CloseStep  = 250 * time.Millisecond
	// ReopenBound is how long reopen waits, in CloseSteps, for every launched team to run
	// again (L26): a large store takes a while to open.
	ReopenBound = 90 * time.Second

	flagRecord = "--record"
	flagCommit = "--commit"
	// flatpakInfo is the file flatpak writes at the root of every sandbox; its [Instance]
	// app-commit is the repository commit the instance runs.
	flatpakInfo  = "root/.flatpak-info"
	appCommitKey = "app-commit="

	recordMode fs.FileMode = 0o600
)

// repoCommit is a Flatpak repository (ostree) commit.
var repoCommit = regexp.MustCompile(`^[0-9a-f]{64}$`)

// RestartEnv is the close and reopen verbs' world.
type RestartEnv struct {
	Ctx    context.Context
	Proc   fs.FS           // /proc
	Signal watch.Signaller // SIGTERM through a pidfd (watch.Pidfd)
	Run    execx.Runner    // gio launch
	Getenv func(string) string
	// Step is one CloseStep: RestartStepWait on the real clock.
	Step func() <-chan time.Time
}

// RestartStepWait is RestartEnv.Step on the real clock; the bound is the constant CloseStep.
func RestartStepWait() <-chan time.Time { return time.After(CloseStep) }

// running is one team instance found running: its process (pid and start time) and launcher.
type running struct {
	pid, start, team, launcher string
}

// skewArgs is skew's --commit (L29); ok is false when the arguments are wrong.
func skewArgs(args []string) (record, commit string, ok bool) {
	if len(args) == 3 && args[1] == flagCommit && repoCommit.MatchString(args[2]) {
		return "", args[2], true
	}
	return "", "", false
}

// restartArgs is the --record file of a close, reopen or restart run and the --commit of
// reopen and restart (L25, L26, L30), or skew's --commit alone (L29); ok is false when the
// arguments are wrong.
func restartArgs(args []string) (record, commit string, ok bool) {
	if len(args) > 0 && args[0] == verbSkew {
		return skewArgs(args)
	}
	if len(args) < 3 || args[1] != flagRecord || !filepath.IsAbs(args[2]) || filepath.Clean(args[2]) != args[2] {
		return "", "", false
	}
	switch {
	case len(args) == 3 && args[0] != verbRestart:
		return args[2], "", true
	case len(args) == 5 && (args[0] == verbReopen || args[0] == verbRestart) && args[3] == flagCommit && repoCommit.MatchString(args[4]):
		return args[2], args[4], true
	}
	return "", "", false
}

// restart is the close or reopen verb on the v2 path.
func (a App) restart(verb string) term.ExitCode {
	record, commit, ok := restartArgs(a.Args)
	if !ok || a.Restart == nil {
		return a.fail(term.ExitUsage, a.usage())
	}
	if a.Euid == 0 {
		return a.report(refuse("run as the human's desktop user, not root"))
	}
	home, err := a.Home(a.Euid)
	if err != nil {
		return a.fail(term.ExitFailure, "the desktop user's home: "+err.Error())
	}
	list, err := matrixclients.Load()
	if err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	client, err := lightningClient(list)
	if err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	teams := filepath.Join(home, client.FlatpakDir(), teamsDir)
	switch verb {
	case verbReopen:
		return a.reopen(teams, record, commit)
	case verbRestart:
		return a.restartSkewed(home, teams, record, commit)
	case verbSkew:
		return a.skew(teams, commit)
	}
	return a.closeAll(home, teams, record)
}

// desktop refuses a run with no desktop session to open a window in (L23).
func (a App) desktop() error {
	env := a.Restart.Getenv
	if (env("WAYLAND_DISPLAY") == "" && env("DISPLAY") == "") || env("DBUS_SESSION_BUS_ADDRESS") == "" {
		return refuse("no desktop session here (WAYLAND_DISPLAY or DISPLAY, and DBUS_SESSION_BUS_ADDRESS): " +
			"no Lightning could be opened again, so none is closed; run it from the desktop")
	}
	return nil
}

// closeAll is the close verb (L21-L23).
func (a App) closeAll(home, teams, record string) term.ExitCode {
	found, err := a.findRunning(home, teams)
	if err != nil {
		return a.report(err)
	}
	return a.closeThese(found, record)
}

// restartSkewed is the restart verb (L30): each running team instance not on commit is closed
// and opened again on it, and an instance already on it is left alone.
func (a App) restartSkewed(home, teams, record, commit string) term.ExitCode {
	found, err := a.findRunning(home, teams)
	if err != nil {
		return a.report(err)
	}
	var stale []running
	for _, r := range found {
		if a.notBackWhy([]string{r.pid}, commit) != "" {
			stale = append(stale, r)
			continue
		}
		if err := writeAll(a.Stdout, "CURRENT\t"+r.team+"\n"); err != nil {
			return a.fail(term.ExitFailure, "writing the current teams: "+err.Error())
		}
	}
	if len(stale) == 0 {
		return term.ExitOK
	}
	if code := a.closeThese(stale, record); code != term.ExitOK {
		return code
	}
	return a.reopen(teams, record, commit)
}

// skew is the skew verb (L29): one line per running team instance, CURRENT when it runs commit
// and SKEW with why not when it does not; it only reads, and fails when any instance is skewed.
func (a App) skew(teams, commit string) term.ExitCode {
	running, err := a.teamsRunning(teams)
	if err != nil {
		return a.report(err)
	}
	skewed := 0
	for _, team := range slices.Sorted(maps.Keys(running)) {
		line := "CURRENT\t" + team + "\n"
		if why := a.notBackWhy(running[team], commit); why != "" {
			line = "SKEW\t" + team + "\t" + why + "\n"
			skewed++
		}
		if err := writeAll(a.Stdout, line); err != nil {
			return a.fail(term.ExitFailure, "writing the skew report: "+err.Error())
		}
	}
	if skewed > 0 {
		return a.fail(term.ExitFailure, fmt.Sprintf("%d of %d team instance(s) do not run repository commit %s: "+
			"%s %s <file> %s %s closes and opens each again", skewed, len(running), commit, verbRestart, flagRecord, flagCommit, commit))
	}
	return term.ExitOK
}

// closeThese closes the instances found: the part of close after they are found.
func (a App) closeThese(found []running, record string) term.ExitCode {
	if len(found) == 0 {
		return term.ExitOK
	}
	if err := a.desktop(); err != nil {
		return a.report(err)
	}
	kept, err := readRecord(record)
	if err != nil {
		return a.report(err)
	}
	for _, r := range found {
		kept = addRecord(kept, r.team, r.launcher)
	}
	if err := writeRecord(record, kept); err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	if err := writeAll(a.Stderr, fmt.Sprintf("%sclosing %d Lightning instance(s) for an install; a message typed and not sent "+
		"survives in an unencrypted room (team rooms are) and is lost in an encrypted one\n", a.prefix(), len(found))); err != nil {
		return term.ExitFailure
	}
	for _, r := range found {
		if err := a.Restart.Signal.Signal(r.pid, r.start, syscall.SIGTERM); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return a.fail(term.ExitFailure, fmt.Sprintf("closing team %s (pid %s): %v", r.team, r.pid, err))
		}
	}
	left := a.waitQuit(found)
	if len(left) > 0 {
		var names []string
		for _, r := range left {
			names = append(names, fmt.Sprintf("team %s (pid %s)", r.team, r.pid))
		}
		return a.fail(term.ExitFailure, fmt.Sprintf("%s did not quit within %s of one SIGTERM; it is left running, never killed: "+
			"quit it by hand", strings.Join(names, ", "), CloseBound))
	}
	for _, r := range found {
		if err := writeAll(a.Stdout, "CLOSED\t"+r.team+"\n"); err != nil {
			return a.fail(term.ExitFailure, "writing the closed teams: "+err.Error())
		}
	}
	return term.ExitOK
}

// waitQuit waits up to CloseBound for every process to end, and returns those still running.
func (a App) waitQuit(found []running) []running {
	left := slices.Clone(found) // DeleteFunc zeroes the tail of the slice it is given
	for range int(CloseBound / CloseStep) {
		left = slices.DeleteFunc(left, func(r running) bool { return !a.alive(r) })
		if len(left) == 0 {
			return nil
		}
		select {
		case <-a.Restart.Ctx.Done():
			return left
		case <-a.Restart.Step():
		}
	}
	return slices.DeleteFunc(left, func(r running) bool { return !a.alive(r) })
}

// alive is whether the process that started at r.start still holds r.pid.
func (a App) alive(r running) bool {
	start, err := procStart(a.Restart.Proc, r.pid)
	return err == nil && start == r.start
}

// findRunning is every Lightning process of this user, each a team instance under teams with a
// launcher; any other is refused (L23), since it could not be opened again.
func (a App) findRunning(home, teams string) ([]running, error) {
	entries, err := fs.ReadDir(a.Restart.Proc, ".")
	if err != nil {
		return nil, fmt.Errorf("listing /proc: %w", err)
	}
	var found []running
	for _, e := range entries {
		pid := e.Name()
		if !e.IsDir() || strings.Trim(pid, "0123456789") != "" {
			continue
		}
		r, ok, err := a.instanceOf(home, teams, pid)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return nil, err
		case ok:
			found = append(found, r)
		}
	}
	return found, nil
}

// lightningTeam is pid's team when it is this user's Lightning (isLightning), "" when that
// Lightning is not a team's instance under teams; isLightning is false for any other process.
func (a App) lightningTeam(teams, pid string) (team string, isLightning bool, err error) {
	proc := a.Restart.Proc
	comm, err := procFile(proc, pid+"/comm")
	if err != nil || strings.TrimSpace(string(comm)) != watch.Comm {
		return "", false, err
	}
	uid, err := procUID(proc, pid)
	if err != nil || uid != a.Euid {
		return "", false, err
	}
	environ, err := procFile(proc, pid+"/environ")
	if err != nil {
		return "", false, err
	}
	config := ""
	for kv := range strings.SplitSeq(string(environ), "\x00") {
		if v, ok := strings.CutPrefix(kv, "XDG_CONFIG_HOME="); ok {
			config = v
		}
	}
	team = filepath.Base(filepath.Dir(config))
	if config == "" || filepath.Base(config) != "config" || filepath.Dir(filepath.Dir(config)) != teams || !teamName.MatchString(team) {
		return "", true, nil
	}
	return team, true, nil
}

// instanceOf is pid when it is this user's Lightning; ok is false for any other process.
func (a App) instanceOf(home, teams, pid string) (running, bool, error) {
	team, isLightning, err := a.lightningTeam(teams, pid)
	if err != nil || !isLightning {
		return running{}, false, err
	}
	if team == "" {
		return running{}, false, refuse("Lightning pid %s is not a team's instance under %s, so it could not be opened again: quit it and run again", pid, teams)
	}
	start, err := procStart(a.Restart.Proc, pid)
	if err != nil {
		return running{}, false, err
	}
	for _, launcher := range []string{LauncherV2(home, team), Launcher(home, team)} {
		info, err := os.Lstat(launcher)
		if err == nil && info.Mode().IsRegular() {
			return running{pid: pid, start: start, team: team, launcher: launcher}, true, nil
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return running{}, false, fmt.Errorf("the launcher %s: %w", launcher, err)
		}
	}
	return running{}, false, refuse("team %s's Lightning (pid %s) has no launcher to open it again: quit it and run again", team, pid)
}

// procUID is the process's real uid.
func procUID(proc fs.FS, pid string) (int, error) {
	data, err := procFile(proc, pid+"/status")
	if err != nil {
		return 0, err
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "Uid:"); ok {
			var uid int
			if _, err := fmt.Sscan(v, &uid); err != nil {
				return 0, fmt.Errorf("the Uid line of /proc/%s/status: %w", pid, err)
			}
			return uid, nil
		}
	}
	return 0, fmt.Errorf("/proc/%s/status has no Uid line", pid)
}

// procStart is the process's start time, field 22 of its stat line.
func procStart(proc fs.FS, pid string) (string, error) {
	data, err := procFile(proc, pid+"/stat")
	if err != nil {
		return "", err
	}
	line := string(data)
	fields := strings.Fields(line[strings.LastIndex(line, ")")+1:])
	const startField = 22 - 3
	if len(fields) <= startField {
		return "", fmt.Errorf("/proc/%s/stat is short", pid)
	}
	return fields[startField], nil
}

// reopen is the reopen verb (L24, L26).
func (a App) reopen(teams, record, commit string) term.ExitCode {
	rows, err := readRecord(record)
	if err != nil {
		return a.report(err)
	}
	if len(rows) == 0 {
		return term.ExitOK
	}
	if err := a.desktop(); err != nil {
		return a.report(err)
	}
	why, launched, err := a.launchAbsent(teams, rows, commit)
	if err != nil {
		return a.report(err)
	}
	notBack, err := a.waitBack(teams, launched, commit)
	if err != nil {
		return a.report(err)
	}
	maps.Copy(why, notBack)
	if err := a.callerEnvBack(teams, launched, why); err != nil {
		return a.report(err)
	}
	var failed [][2]string
	var names []string
	for _, row := range rows {
		if why[row[0]] != "" {
			failed = append(failed, row)
			names = append(names, fmt.Sprintf("team %s (%s)", row[0], why[row[0]]))
			continue
		}
		if err := writeAll(a.Stdout, "REOPENED\t"+row[0]+"\n"); err != nil {
			return a.fail(term.ExitFailure, "writing the reopened teams: "+err.Error())
		}
	}
	if len(failed) > 0 {
		if err := writeRecord(record, failed); err != nil {
			return a.fail(term.ExitFailure, err.Error())
		}
		return a.fail(term.ExitFailure, "could not open again: "+strings.Join(names, ", ")+"; open each from its launcher")
	}
	if err := fsx.RemoveIfPresent(record); err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	return term.ExitOK
}

// launchAbsent launches each recorded team with no running instance (L26) and returns the teams
// launched, and why each team already known not to be back is not: its launch failed, or it was
// already running and not on commit (it is never launched again; "" when it is on commit).
func (a App) launchAbsent(teams string, rows [][2]string, commit string) (map[string]string, [][2]string, error) {
	before, err := a.teamsRunning(teams)
	if err != nil {
		return nil, nil, err
	}
	// gio returns while the instance it starts runs on with gio's streams. systemd-cat connects
	// them to the journal before gio runs, as a start from the desktop has them, and gio runs in
	// a user scope of its own, so the terminal this runs in does not own the instance. This
	// process gives systemd-cat /dev/null: a captured stream would be a pipe the instance holds,
	// the run would wait it out and fail a launch that worked, and the instance would write into
	// a pipe nobody reads. Whether a team is back is waitBack's process check.
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open %s for the launches: %w", os.DevNull, err)
	}
	why := map[string]string{}
	var launched [][2]string
	var session []string
	for _, row := range rows {
		if pids := before[row[0]]; len(pids) > 0 {
			if w := a.notBackWhy(pids, commit); w != "" {
				why[row[0]] = "already running, not launched again: " + w
			}
			continue
		}
		// The scope is forked by systemd-run, so gio and the instance get this command's
		// environment: given the caller's, a deploy's agent shell's, the instance would carry
		// its token and lack the session's input method (L28).
		if session == nil {
			if session, err = desktopenv.Read(a.Restart.Ctx, a.Restart.Run); err != nil {
				return nil, nil, errors.Join(err, null.Close())
			}
		}
		id := strings.TrimSuffix(filepath.Base(row[1]), ".desktop")
		cmd := execx.Cmd{
			Name: "systemd-cat",
			Args: []string{
				"--identifier=" + id,
				"systemd-run", "--user", "--scope", "--quiet", "--collect", "--", "gio", "launch", row[1],
			},
			Env: session, CleanEnv: true,
			Stdout: null, Stderr: null,
		}
		if _, err := a.Restart.Run.Run(a.Restart.Ctx, cmd); err != nil {
			why[row[0]] = err.Error() + " (its messages are in the journal: journalctl --user -t " + id + " --no-pager)"
			continue
		}
		launched = append(launched, row)
	}
	if err := null.Close(); err != nil {
		return nil, nil, fmt.Errorf("close %s: %w", os.DevNull, err)
	}
	return why, launched, nil
}

// waitBack waits up to ReopenBound for each launched team to have a running instance, on the
// repository commit commit when one is given (L26), and returns why each team that is still not
// back is not; a cancelled wait is the context's error, which blames no team.
func (a App) waitBack(teams string, launched [][2]string, commit string) (map[string]string, error) {
	notBack := map[string]string{}
	for step := 0; ; step++ {
		clear(notBack)
		running, err := a.teamsRunning(teams)
		if err != nil {
			return nil, err
		}
		for _, row := range launched {
			if why := a.notBackWhy(running[row[0]], commit); why != "" {
				notBack[row[0]] = why
			}
		}
		if len(notBack) == 0 || step >= int(ReopenBound/CloseStep) {
			return notBack, nil
		}
		select {
		case <-a.Restart.Ctx.Done():
			return nil, fmt.Errorf("the wait for the launched teams to run again was cancelled: %w", a.Restart.Ctx.Err())
		case <-a.Restart.Step():
		}
	}
}

// callerEnvBack records in why each launched team, not already failed, that came back with an
// agent's variable in its environment (L28), naming the variable, never its value.
func (a App) callerEnvBack(teams string, launched [][2]string, why map[string]string) error {
	running, err := a.teamsRunning(teams)
	if err != nil {
		return err
	}
	for _, row := range launched {
		if why[row[0]] != "" {
			continue
		}
		for _, pid := range running[row[0]] {
			environ, err := procFile(a.Restart.Proc, pid+"/environ")
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if name := agentVariable(string(environ)); name != "" {
				why[row[0]] = fmt.Sprintf("runs with an agent's variable %s (pid %s): it was started with its caller's environment, "+
					"not the desktop session's", name, pid)
			}
		}
	}
	return nil
}

// agentVariable is the name of the first agent's variable (CLAUDE_CODE_*, BASH_FUNC_*) in a
// NUL-separated environment, or "".
func agentVariable(environ string) string {
	for kv := range strings.SplitSeq(environ, "\x00") {
		name := kv[:max(strings.IndexByte(kv, '='), 0)]
		if strings.HasPrefix(name, "CLAUDE_CODE_") || strings.HasPrefix(name, "BASH_FUNC_") {
			return name
		}
	}
	return ""
}

// notBackWhy is "" when one of a team's processes runs commit (any, when commit is ""), else why not.
func (a App) notBackWhy(pids []string, commit string) string {
	if len(pids) == 0 {
		return fmt.Sprintf("not running %s after its launch", ReopenBound)
	}
	if commit == "" {
		return ""
	}
	var seen []string
	for _, pid := range pids {
		got, err := sandboxCommit(a.Restart.Proc, pid)
		if err != nil {
			seen = append(seen, err.Error())
			continue
		}
		if got == commit {
			return ""
		}
		seen = append(seen, "running repository commit "+got+", not "+commit)
	}
	return strings.Join(seen, "; ")
}

// teamsRunning is the pids of each team's running instance under teams; a Lightning that is not
// a team's is no team's (close refuses it, reopen only waits for teams).
func (a App) teamsRunning(teams string) (map[string][]string, error) {
	entries, err := fs.ReadDir(a.Restart.Proc, ".")
	if err != nil {
		return nil, fmt.Errorf("listing /proc: %w", err)
	}
	found := map[string][]string{}
	for _, e := range entries {
		pid := e.Name()
		if !e.IsDir() || strings.Trim(pid, "0123456789") != "" {
			continue
		}
		team, _, err := a.lightningTeam(teams, pid)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return nil, err
		case team != "":
			found[team] = append(found[team], pid)
		}
	}
	return found, nil
}

// sandboxCommit is the repository commit pid's Flatpak sandbox runs: app-commit in the
// [Instance] group of its .flatpak-info.
func sandboxCommit(proc fs.FS, pid string) (string, error) {
	data, err := procFile(proc, pid+"/"+flatpakInfo)
	if err != nil {
		return "", err
	}
	group := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			group = line
			continue
		}
		if v, ok := strings.CutPrefix(line, appCommitKey); ok && group == "[Instance]" && repoCommit.MatchString(v) {
			return v, nil
		}
	}
	return "", fmt.Errorf("pid %s's %s has no [Instance] %s<commit>", pid, flatpakInfo, appCommitKey)
}

// procFile is the file name under /proc, read only when it is a regular file (L27): a named pipe
// a /proc listing led to would block the read for ever. Its absence stays fs.ErrNotExist.
func procFile(proc fs.FS, name string) ([]byte, error) {
	info, err := fs.Stat(proc, name)
	if err != nil {
		return nil, fmt.Errorf("/proc/%s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("/proc/%s: not a regular file", name)
	}
	data, err := fs.ReadFile(proc, name)
	if err != nil {
		return nil, fmt.Errorf("/proc/%s: %w", name, err)
	}
	return data, nil
}

// readRecord is the record's rows (team, launcher); none when there is no record.
func readRecord(record string) ([][2]string, error) {
	info, err := os.Lstat(record)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the record %s: %w", record, err)
	}
	if !info.Mode().IsRegular() {
		return nil, refuse("the record %s is not a regular file", record)
	}
	data, err := os.ReadFile(record)
	if err != nil {
		return nil, fmt.Errorf("the record %s: %w", record, err)
	}
	var rows [][2]string
	for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		if line == "" {
			continue
		}
		team, launcher, ok := strings.Cut(line, "\t")
		if !ok || !teamName.MatchString(team) || !filepath.IsAbs(launcher) {
			return nil, refuse("the record %s has a line that is not a team and its launcher", record)
		}
		rows = addRecord(rows, team, launcher)
	}
	return rows, nil
}

// addRecord is rows with team's row, once.
func addRecord(rows [][2]string, team, launcher string) [][2]string {
	if slices.ContainsFunc(rows, func(r [2]string) bool { return r[0] == team }) {
		return rows
	}
	return append(rows, [2]string{team, launcher})
}

func writeRecord(record string, rows [][2]string) error {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(r[0] + "\t" + r[1] + "\n")
	}
	return fsx.WriteAtomic(record, "record of closed Lightning teams", []byte(b.String()), recordMode)
}
