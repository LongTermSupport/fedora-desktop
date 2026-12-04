package lightning

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning/watch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/matrixclients"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// The close and reopen verbs (L21-L25, issue #543): Plan 00276's deploy closes every running
// team instance before it installs a new Lightning build, and opens the same teams again after,
// so a run never leaves the owner on the old build.
const (
	verbClose  = "close"
	verbReopen = "reopen"

	// CloseBound is how long close waits for the instances to quit after their one SIGTERM
	// (Lightning's first SIGTERM is an orderly quit that writes its settings; a second one
	// exits at once, so none is sent). CloseStep is one look within it.
	CloseBound = 30 * time.Second
	CloseStep  = 250 * time.Millisecond

	recordMode fs.FileMode = 0o600
)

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

// recordArg is the --record file of a close or reopen run, "" when the arguments are wrong.
func recordArg(args []string) string {
	if len(args) != 3 || args[1] != "--record" || !filepath.IsAbs(args[2]) || filepath.Clean(args[2]) != args[2] {
		return ""
	}
	return args[2]
}

// restart is the close or reopen verb on the v2 path.
func (a App) restart(verb string) term.ExitCode {
	record := recordArg(a.Args)
	if record == "" || a.Restart == nil {
		return a.fail(term.ExitUsage, a.usage())
	}
	if a.Euid == 0 {
		return a.report(refuse("run as the human's desktop user, not root"))
	}
	home, err := a.Home(a.Euid)
	if err != nil {
		return a.fail(term.ExitFailure, "the desktop user's home: "+err.Error())
	}
	if verb == verbReopen {
		return a.reopen(record)
	}
	list, err := matrixclients.Load()
	if err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	client, err := lightningClient(list)
	if err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	return a.closeAll(home, filepath.Join(home, client.FlatpakDir(), teamsDir), record)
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

// instanceOf is pid when it is this user's Lightning; ok is false for any other process.
func (a App) instanceOf(home, teams, pid string) (running, bool, error) {
	proc := a.Restart.Proc
	comm, err := fs.ReadFile(proc, pid+"/comm")
	if err != nil || strings.TrimSpace(string(comm)) != watch.Comm {
		return running{}, false, err
	}
	uid, err := procUID(proc, pid)
	if err != nil || uid != a.Euid {
		return running{}, false, err
	}
	start, err := procStart(proc, pid)
	if err != nil {
		return running{}, false, err
	}
	environ, err := fs.ReadFile(proc, pid+"/environ")
	if err != nil {
		return running{}, false, err
	}
	config := ""
	for kv := range strings.SplitSeq(string(environ), "\x00") {
		if v, ok := strings.CutPrefix(kv, "XDG_CONFIG_HOME="); ok {
			config = v
		}
	}
	team := filepath.Base(filepath.Dir(config))
	if config == "" || filepath.Base(config) != "config" || filepath.Dir(filepath.Dir(config)) != teams || !teamName.MatchString(team) {
		return running{}, false, refuse("Lightning pid %s is not a team's instance under %s, so it could not be opened again: quit it and run again", pid, teams)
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
	data, err := fs.ReadFile(proc, pid+"/status")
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
	data, err := fs.ReadFile(proc, pid+"/stat")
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

// reopen is the reopen verb (L24).
func (a App) reopen(record string) term.ExitCode {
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
	var failed [][2]string
	var names []string
	for _, row := range rows {
		cmd := execx.Cmd{Name: "gio", Args: []string{"launch", row[1]}}
		if _, err := a.Restart.Run.Run(a.Restart.Ctx, cmd); err != nil {
			failed = append(failed, row)
			names = append(names, fmt.Sprintf("team %s (%v)", row[0], err))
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
