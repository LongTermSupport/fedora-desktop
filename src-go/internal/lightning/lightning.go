// Package lightning is the agent-bus-lightning command (Plan 00254 Task 5.2,
// DESIGN-client-choice.md): one Lightning instance per team the desktop's human watches in
// Lightning, each with its own data, settings and cache, a settings file naming the team's
// homeserver, and a launcher. play-agent-bus-element.yml runs it as the human's desktop user,
// with the agent_bus_element_teams list on stdin, each entry's client resolved.
//
// Lightning has no profile option; each team's instance is its own XDG_DATA_HOME,
// XDG_CONFIG_HOME and XDG_CACHE_HOME under the app's data, set inside the sandbox through
// `flatpak run --command=env` (RESEARCH-integration.md section 1). The launcher also sets
// SSL_CERT_FILE to the runtime's public bundle and SSL_CERT_DIR to the folder of team CAs
// tasks/lightning-team-ca.yml fills, for every team, http ones too: the two can only add trust.
// It sets the team's notification group and settings preset as well (L8).
//
// Expectations (each has a test whose name starts with its number):
//
//	L1 The arguments are exactly check, apply, watch, or copy-look with --from <team> and --to
//	   <team> each once, in either order (and on the v2 path unit, close and reopen); anything
//	   else is a usage error (64).
//	L2 Run as root, it refuses (78) before reading anything.
//	L3 Stdin is a JSON array of objects, a repeated key refused, each entry checked as
//	   helpers/agent_bus/element.py checks it: the keys team, base_url, server_name, ca_file,
//	   client, lightning_diagnostics, lightning_look_from and lightning_tripwire only; team and base_url required; team in pingbus's team
//	   grammar; base_url https://<host>[:port], or http:// to an IP literal; server_name, by
//	   default <team>.agent-bus.internal, a lower-case DNS name ending in .internal; ca_file only
//	   for an https team, an absolute plain path; client element (the default) or lightning;
//	   lightning_diagnostics true or false (the default), true only for a lightning team;
//	   lightning_look_from, on a lightning team, another team listed for lightning;
//	   lightning_tripwire (L20), on a team whose lightning_diagnostics is true, an object of
//	   exactly trip and max, each a whole number of M or G, max at least 1G above trip; a team
//	   listed once. A refusal (78) names the entry or team and the key, never the value.
//	L4 The user may hold no pingbus bundles: ~/.config/pingbus there in any form, a dangling
//	   link included, is a refusal (78), with element.py check_user's one exception, a directory
//	   holding only the owner's consent record as pingbus counts it (matrixclients.List.Accepted).
//	   A path that cannot be looked at is a refusal, not a pass.
//	L5 check validates and refuses only; it writes nothing.
//	L6 apply gives each lightning team teams/<team>/{data,config,cache} under the app's data,
//	   with teams and teams/<team> themselves, mode 0700, narrowing a wider mode; anything there
//	   that is not a directory (a link included) is refused, never followed.
//	L7 The settings file config/MatrixClient/matrix-client.conf, "[homeserver]" and
//	   "url=<base_url>", "[composer]" and "enterInsertsNewline=true" (Enter inserts a newline),
//	   then "[shell]", "spacesRailVisible=false" (the spaces rail hidden) and "closeToTray=true"
//	   (closing the window keeps it running in the system tray), Plan 00265 R20; a look
//	   source's own values win for its look keys (L18), and closeToTray is not one. It is written only when absent, mode 0600: Lightning
//	   rewrites and owns it afterwards. Anything there that is not a regular file is refused.
//	L8 The launcher ~/.local/share/applications/agent-bus-<team>-lightning.desktop is rewritten
//	   when its content or mode (0644) differs; a non-regular file there is refused. Its Exec
//	   line also sets LIGHTNING_NOTIFICATION_DESKTOP_ENTRY to the launcher's own id and
//	   LIGHTNING_NOTIFICATION_APP_NAME to the team, so each team's notifications group apart, and
//	   LIGHTNING_SETTINGS_PRESET to lightning-team-preset.ini in the app's data, the defaults the
//	   play places there (lightning-lts docs/team-preset.md; a build without them ignores them).
//	L9 A launcher of that name for a valid team not declared for Lightning is removed only when
//	   it is a regular file holding the Exec line this command writes for that team (or wrote
//	   before L8's notification group and preset); anything
//	   else, a link or a pipe included, is left alone and never opened.
//	L10 No team's instance is ever removed (only this command's tripwire file in it, L20): a team declared for Element keeps its instance, and
//	   one the list does not declare keeps it and is named on a "KEPT<TAB><path>" line each run.
//	L11 stdout is a "CHANGED<TAB><path>" line for each change and a NOLOOK line (L18), in
//	   order, then the KEPT lines; a
//	   failure part way still prints the changes made before it, then one "agent-bus-lightning: "
//	   line on stderr.
//	L12 A home a desktop entry's Exec line would have to quote is refused when a team is to be
//	   written; a home that cannot be found is a failure (1).
//	L13 A line that cannot be written to stdout is a failure (1).
//	L14 The one Matrix client list (matrixclients) names the folder the teams' instances live in.
//	L15 HoldsAccount says whether a team's instance holds a person's account: the folder
//	   Lightning keeps it in, named from the user ID as Lightning names it, is a directory.
//	   ccy-teams asks it for a team that opens in Lightning (Plan 00254 Task 7.1's gap).
//	L16 A team with lightning_diagnostics true launches with LIGHTNING_SCROLL_MEMORY_TRACE=1,
//	   LIGHTNING_SYNC_TRACE=100 and LIGHTNING_GUI_STALL_TRACE=1000 (Task 2.6), never
//	   LIGHTNING_GUI_STALL_DUMP (it interrupts the app's JavaScript), and lightning-matrix --log-file
//	   <team>/cache/lightning-diagnostic.log (Plan 00268 Task 1.4); turning it on or off rewrites
//	   the launcher (L8), and either launcher is this command's (L9). Lightning writes the log;
//	   this command never does.
//	L17 watch is the diagnostics watchdog (internal/lightning/watch, Plan 00268 Task 1.7) over
//	   the instances under this user's teams folder: it reads no stdin and writes nothing to
//	   stdout, names the folder on stderr, looks fully once every watch.Interval until stopped
//	   (exit 0), guards the armed instances' memory at each watch.GuardInterval between two full
//	   looks (watch W23, issue 541), and ends with 1 on a look that fails, for systemd to restart
//	   it. It watches only this
//	   user's processes, and reads only /proc and the diagnostic logs' modification times, but
//	   for a team with a tripwire (L20), whose instance's scope it limits, captures and stops
//	   (watch W14-W21) through /sys/fs/cgroup, systemctl --user and a pidfd. It acts only on the
//	   teams whose launcher of its own path's family is in place, a regular file (watch W22):
//	   the v1 and v2 paths share the teams folder, and each instance has one watch. A team whose
//	   v2 launcher is in place is the v2 path's alone: the v1 watch steps aside from it.
//	L18 A team's look is the appearance keys of its settings file (lookKeys: theme, fonts, scale,
//	   layout, pane widths, timeline style), never an account's, session's, homeserver's,
//	   secret's, window place's, folder's or file path's. A team with lightning_look_from whose
//	   settings file is absent is seeded with its homeserver and the look of the named team's
//	   file, the spaces rail shown or hidden as there (Lightning's default, shown, when that file
//	   does not say), whatever a team with no look source is seeded with; copy-look (L19) the
//	   same. With no such file yet it is seeded as without, and a "NOLOOK<TAB><path>" line
//	   names the file looked for. An existing file is never touched (L7).
//	L19 copy-look puts the look of --from's settings file into --to's, every other line of it
//	   kept (its homeserver, its accounts, its window), each account's own copy of a look key
//	   given the look's value too, the file replaced whole at its own mode, a "CHANGED<TAB><path>"
//	   line when it changed. It reads no stdin and never prompts. When --to's instance runs
//	   (Lightning holds its single-instance lock, instance-matrix-client.lock in its data root)
//	   it prints "skipped: <team> is open" and exits 0, as it does with "skipped: <team> has no
//	   Lightning settings file yet" for a --from with none; the lock is held over the write, so
//	   no instance starts meanwhile. A --to with no settings file, a bad name or one team twice
//	   is refused (78).
//	L20 A team with lightning_tripwire {trip, max} (Plan 00268 Task 1.8) has its tripwire file,
//	   watch.TripwireName in its instance's folder, mode 0600, written from the key in bytes
//	   (tripwire.Tripwire.Text) and rewritten when it differs; every other team the path owns has it
//	   removed: one whose launcher of this path is in place (a dropped team whose launcher prune
//	   left), or one the list names whose other path's launcher is not. The v1 and v2 paths share
//	   the teams folder, so neither disarms a team only the other has; a team whose v2 launcher is
//	   in place is the v2 path's alone, and the v1 path neither writes nor removes its file. A
//	   link or anything else there is refused, never followed or removed. The watch reads it
//	   (watch W14).
//	L21 close --record <file> (v2 only, restart.go; issue #543) finds every Lightning process of
//	   this user, adds each one's team and launcher to the record (a record left by an earlier
//	   run is kept), says on stderr that a draft in an encrypted room is lost, sends each one
//	   SIGTERM once through a pidfd, and prints "CLOSED<TAB><team>" per team once all have quit.
//	   With none running it does nothing, and passes.
//	L22 An instance still running CloseBound after its SIGTERM fails the run (1) by team and pid;
//	   it is never signalled again or killed, and stays in the record.
//	L23 Before anything is signalled or recorded, the run is refused (78) for a Lightning whose
//	   XDG_CONFIG_HOME is not <teams>/<team>/config, a team with neither a v2 nor a v1 launcher
//	   (a regular file), or no desktop session (WAYLAND_DISPLAY or DISPLAY, and
//	   DBUS_SESSION_BUS_ADDRESS): what it closes it must be able to open again.
//	L24 reopen --record <file> runs `gio launch <launcher>` for each recorded team, in a user
//	   scope of its own (systemd-run --user --scope) with its output, and so the instance's, in
//	   the journal under the launcher's name (systemd-cat), as a start from the desktop has it;
//	   it is given /dev/null, never a pipe the instance would hold. It prints
//	   "REOPENED<TAB><team>" for each, and removes the record; with no record it does nothing. A
//	   launch that fails is a failure (1) naming the team, the record keeping only the teams that
//	   failed; with no desktop session it is refused (78) and the record kept.
//	L25 close and reopen are a usage error (64) on the v1 path and without an absolute, clean
//	   record path.
//	L26 After its launches reopen waits up to ReopenBound for each launched team to have a
//	   running instance and, given --commit <repository commit> (64 hex, reopen only), one whose
//	   sandbox's .flatpak-info [Instance] app-commit is that commit. "REOPENED<TAB><team>" is
//	   printed only for a team that is back; one that is not fails the run (1), naming the team
//	   and why (not running, or the commit it runs), and stays in the record. A launch that
//	   exits 0 is not a team opened again. A wait that is cancelled fails the run (1) with the
//	   context's error, blaming no team, and leaves the record as it was. reopen launches only
//	   a recorded team with no running instance: one already running (launched by an earlier
//	   reopen, or opened by hand) is never launched again, only checked once against the
//	   commit, and on another commit fails by name ("already running, not launched again").
//	L27 close and reopen read a /proc file only when it is a regular file (a named pipe would
//	   block the read for ever); anything else fails the run (1), naming the file.
//	L28 reopen launches with the desktop session's environment alone (desktopenv.Read, the user
//	   manager's, read once before the first launch), never its caller's: a deploy runs it from
//	   an agent's shell (issue #587). With no session environment to read it launches nothing
//	   and fails, keeping the record. A launched team that is back running with an agent's
//	   variable (CLAUDE_CODE_*, BASH_FUNC_*) fails the run (1), naming the team and the
//	   variable, never its value, and stays in the record.
//	L29 skew --commit <repository commit> (v2 only, issue #542) reads every running team instance
//	   (a Lightning that is not a team's is no team's) and prints "CURRENT<TAB><team>" for one whose
//	   sandbox's .flatpak-info [Instance] app-commit is that commit, and "SKEW<TAB><team><TAB><why>"
//	   for one that is not (the commit it runs, or why it could not be read), teams in name order.
//	   It signals, records and launches nothing, and needs no desktop session. With every instance
//	   current, or none running, it passes; with any skewed it fails (1) saying how many, and the
//	   restart command that fixes it. Any other arguments are a usage error (64).
//	L30 restart --record <file> --commit <repository commit> (v2 only, issue #542) is close and
//	   reopen over the instances L29 finds skewed: it prints "CURRENT<TAB><team>" for each one
//	   already on the commit and leaves it alone, then closes the others (L21-L23, the draft
//	   warning included), and opens each team again on the commit (L24, L26, L28). With none
//	   skewed it changes nothing, needs no desktop session and passes. --commit is required; the
//	   record is a close's record, kept for the teams that did not come back.
package lightning

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning/watch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/matrixclients"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
	"github.com/LongTermSupport/lts-agentic-go-kit/systemd"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// plainVerbs are the verbs that take no argument; verbs is every verb Run takes.
var (
	plainVerbs = []string{"check", "apply", "watch"}
	verbs      = slices.Concat(plainVerbs, []string{"copy-look"})
	usage      = "usage: agent-bus-lightning " + strings.Join(verbs, "|") + " --from <team> --to <team> " +
		"(check and apply read the team list as JSON on stdin)"
)

// HelpVerbs is each verb Run takes, as the words that name it, so the help detector
// (internal/helpcheck) asks each one for --help.
func HelpVerbs() [][]string {
	out := make([][]string, 0, len(verbs))
	for _, v := range verbs {
		out = append(out, []string{v})
	}
	return out
}

const (
	prefix = "agent-bus-lightning: "

	clientName = "Lightning" // the list's name for the client
	teamsDir   = "teams"
	caDir      = "teamchat-ca" // where tasks/lightning-team-ca.yml puts each https team's CA
	// The file in the app's data tasks/lightning-team-preset.yml puts the preset in.
	presetFile = "lightning-team-preset.ini"
	runtimeCA  = "/etc/ssl/certs/ca-certificates.crt"
	command    = "lightning-matrix"
	appsDir    = ".local/share/applications"
	settingsIn = "config/MatrixClient/matrix-client.conf"

	dirMode      fs.FileMode = 0o700
	settingsMode fs.FileMode = 0o600
	launcherMode fs.FileMode = 0o644
	tripwireMode fs.FileMode = 0o600
)

// instanceDirs are the folders of each team's instance, in the order the launcher names them.
var instanceDirs = []string{"data", "config", "cache"}

// diagnosticLogName is the file, in an instance's cache folder, Lightning mirrors its log to
// with diagnostics on (L16). Lightning caps it, rolling once to <name>.1 at 32 MiB (Plan 00268
// RESEARCH.md 7.1 names the releases that do).
const diagnosticLogName = "lightning-diagnostic.log"

// diagnosticEnv is what a team with diagnostics on launches with (L16; Plan 00268 RESEARCH.md
// 7.1 and Task 2.6): a memory line every 5 s; a line for each event that takes 100 ms or more
// from the homeserver to the screen (the lowest threshold Lightning takes; the Flathub build
// compiles the line for every event out); and a line for each GUI-thread stall of 1 s or more.
// LIGHTNING_GUI_STALL_DUMP is never set: its tracer calls QJSEngine::setInterrupted(true) on a
// long stall, every JavaScript evaluation aborts while that holds, and the window is left broken
// or dead (Plan 00268 PLAN.md, Task 2.6). None of them logs message content, keys or tokens. A
// build without a variable ignores it.
var diagnosticEnv = []string{
	"LIGHTNING_SCROLL_MEMORY_TRACE=1",
	"LIGHTNING_SYNC_TRACE=100",
	"LIGHTNING_GUI_STALL_TRACE=1000",
}

// v1Family is the name family of the v1 path's launchers, the one a tree with no family of its
// own has; the v2 path's is paths.Product (v2.go).
const v1Family = "agent-bus"

// launcherName is a launcher this command could have written, in family; the group is its team.
func launcherName(family string) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(family) + `-(.+)-lightning\.desktop$`)
}

// execSafe is a path that needs no quotes in an Exec line.
var execSafe = regexp.MustCompile(`^/[A-Za-z0-9._/+@-]*$`)

// App is one run of the command.
type App struct {
	Args   []string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Euid is the effective uid, root refused, and UID the real one, whose consent record
	// counts: element.py's os.geteuid and os.getuid.
	Euid, UID int
	// Home is a uid's passwd home.
	Home func(uid int) (string, error)
	// Clock times the wait for the team list on Stdin, given up on once nothing has arrived for
	// stdinread.PipedGiveUp (issue 260); the real clock when nil.
	Clock stdinread.Clock
	// Watch is what the watch verb runs on (L17); without it the verb fails.
	Watch *WatchEnv
	// V2 is the v2 path (v2.go): the command is teamchat-lightning, a team's url is its approved
	// record's and the user check is v2's recorded consent. Nil is the v1 path.
	V2 *V2Env
	// Restart is what the v2 close and reopen verbs run on (L21-L26); without it they are a
	// usage error.
	Restart *RestartEnv
}

// WatchEnv is the watch verb's world.
type WatchEnv struct {
	Ctx  context.Context // stopping it ends the watch, with 0
	Proc fs.FS           // /proc
	Run  execx.Runner    // the backtrace tools, systemctl and the tripwire's commands
	Now  func() time.Time
	Wait func() <-chan time.Time // one watch.GuardInterval: GuardWait on the real clock
	// The tripwire's world (watch W14-W21): /sys/fs/cgroup, the signaller (watch.Pidfd) and one
	// watch.PauseStep (watch.PauseWait on the real clock).
	Cgroup fs.FS
	Signal watch.Signaller
	Pause  func() <-chan time.Time
}

// GuardWait is WatchEnv.Wait on the real clock. The bound is the constant watch.GuardInterval, so
// no caller can shorten it into a race. The loop looks fully every watch.Interval of the clock's
// time, and guards the armed instances at each wait between (watch W23).
func GuardWait() <-chan time.Time { return time.After(watch.GuardInterval) }

// refusal is a refused run (78), element.py's ElementError.
type refusal struct{ msg string }

func (r refusal) Error() string { return r.msg }

func refuse(format string, args ...any) error { return refusal{fmt.Sprintf(format, args...)} }

func isRefusal(err error) bool { return errors.As(err, new(refusal)) }

// Run is the command; it returns the exit code.
// Asking for help is answered before anything is checked or read.
func (a App) Run() term.ExitCode {
	if term.AsksHelp(a.Args) {
		if err := writeAll(a.Stdout, a.usage()+"\n"); err != nil {
			return a.fail(term.ExitFailure, "writing the usage: "+err.Error())
		}
		return term.ExitOK
	}
	return a.run()
}

func (a App) run() term.ExitCode {
	verb := ""
	if len(a.Args) > 0 {
		verb = a.Args[0]
	}
	if code, ok := a.v2Verb(verb); ok {
		return code
	}
	from, to, lookArgs := copyLookArgs(a.Args[min(1, len(a.Args)):])
	plain := len(a.Args) == 1 && slices.Contains(plainVerbs, verb)
	if !plain && (verb != "copy-look" || !lookArgs) {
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
	switch verb {
	case "watch":
		return a.watch(list, home)
	case "copy-look":
		return a.copyLook(list, home, from, to)
	}
	data, err := stdinread.Read(a.Stdin, stdinread.Options{
		Prog: strings.TrimSuffix(a.prefix(), ": ") + " " + a.Args[0], Err: a.Stderr, GiveUpAfter: stdinread.PipedGiveUp, Clock: a.Clock,
	})
	if err != nil {
		return a.fail(term.ExitFailure, "reading the team list: "+err.Error())
	}
	entries, err := a.entries(string(data))
	if err != nil {
		return a.report(err)
	}
	if refused := a.checkUser(list, home); refused != nil {
		return a.report(refused)
	}
	if a.Args[0] == "check" {
		return term.ExitOK
	}
	client, err := lightningClient(list)
	if err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	t := tree{home: home, root: filepath.Join(home, client.FlatpakDir()), appID: client.AppID, family: a.family()}
	lines, applyErr := t.apply(entries)
	for _, line := range lines {
		if err := writeAll(a.Stdout, line+"\n"); err != nil {
			return a.fail(term.ExitFailure, "writing the changes: "+err.Error())
		}
	}
	if applyErr != nil {
		return a.report(applyErr)
	}
	return term.ExitOK
}

// watch looks at the instances under home's teams folder every watch.Interval until a.Watch.Ctx
// stops (L17).
func (a App) watch(list matrixclients.List, home string) term.ExitCode {
	env := a.Watch
	if env == nil {
		return a.fail(term.ExitFailure, "watch: no watch environment was given")
	}
	client, err := lightningClient(list)
	if err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	instances := filepath.Join(home, client.FlatpakDir(), teamsDir)
	if err := writeAll(a.Stderr, a.prefix()+"watching the instances in "+instances+"\n"); err != nil {
		return term.ExitFailure
	}
	t := tree{home: home, root: filepath.Join(home, client.FlatpakDir()), appID: client.AppID, family: a.family()}
	w := &watch.Watcher{
		Proc: env.Proc, Run: env.Run, Err: a.Stderr, UID: a.Euid,
		Instances: instances, LogName: diagnosticLogName, Owns: t.owns,
		Cgroup: env.Cgroup, AppID: client.AppID, Units: &systemd.Systemd{Runner: env.Run},
		Signal: env.Signal, Pause: env.Pause,
	}
	var lastLook time.Time
	for {
		now := env.Now()
		look := w.Guard
		if lastLook.IsZero() || now.Sub(lastLook) >= watch.Interval {
			look, lastLook = w.Tick, now
		}
		if err := look(env.Ctx, now); err != nil {
			if env.Ctx.Err() != nil {
				return term.ExitOK
			}
			return a.fail(term.ExitFailure, "watch: "+err.Error())
		}
		select {
		case <-env.Ctx.Done():
			return term.ExitOK
		case <-env.Wait():
		}
	}
}

// report is a refusal's 78, or any other error's 1.
func (a App) report(err error) term.ExitCode {
	if isRefusal(err) {
		return a.fail(term.ExitConfig, err.Error())
	}
	return a.fail(term.ExitFailure, err.Error())
}

func (a App) fail(code term.ExitCode, msg string) term.ExitCode {
	if err := writeAll(a.Stderr, a.prefix()+msg+"\n"); err != nil {
		return term.ExitFailure
	}
	return code
}

// writeAll is the whole of text written to w, or why not.
func writeAll(w io.Writer, text string) error {
	n, err := io.WriteString(w, text)
	if err == nil && n < len(text) {
		err = io.ErrShortWrite
	}
	return err
}

func lightningClient(list matrixclients.List) (matrixclients.Client, error) {
	at := slices.IndexFunc(list.Clients, func(c matrixclients.Client) bool { return c.Name == clientName })
	if at < 0 {
		return matrixclients.Client{}, errors.New("the Matrix client list names no " + clientName)
	}
	return list.Clients[at], nil
}

// checkUser is element.py check_user (L4): a user who holds pingbus bundles (~/.config/pingbus,
// the default PINGBUS_HOME, there in any form) is refused, except when it is a real directory
// holding only the owner's consent record, as pingbus counts it.
func checkUser(list matrixclients.List, home string, uid int) error {
	dir := filepath.Join(home, matrixclients.AcceptedDir)
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return refuse("%s cannot be checked for pingbus bundles (%s)", dir, cause(err))
	}
	var names []string
	if info.IsDir() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return refuse("%s cannot be checked for pingbus bundles (%s)", dir, cause(err))
		}
		for _, e := range entries {
			names = append(names, e.Name())
		}
	}
	if slices.Equal(names, []string{matrixclients.AcceptedFile}) {
		accepted, err := list.Accepted(home, uid)
		if err != nil {
			return refuse("%s cannot be checked for pingbus bundles (%s)", dir, cause(err))
		}
		if accepted != nil {
			return nil
		}
		return refuse("%s holds only the Matrix consent record, and the acceptance record is not valid "+
			"(it must be a regular file owned by this user, readable by no one else, in a directory this "+
			"user owns, holding a consent record pingbus can read); remove it and rerun cc --teams to "+
			"write it again", dir)
	}
	return refuse("%s exists: this user holds pingbus bundles, so no Lightning session may live beside "+
		"them; configure Lightning for a human user, never an agent user", dir)
}

// cause is an OS error's own words, without the path the message already names.
func cause(err error) string {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return pathErr.Err.Error()
	}
	return err.Error()
}

// tree is the Lightning folders and launchers under one home; family names its launchers, v1's
// when empty.
type tree struct{ home, root, appID, family string }

func (t tree) team(team string) string { return filepath.Join(t.root, teamsDir, team) }

func (t tree) launcher(team string) string {
	if t.family == "" {
		return Launcher(t.home, team)
	}
	return launcherIn(t.home, t.family, team)
}

// owns is whether the watch of this path acts on team (L17): apply writes the team's launcher of
// this path's family while the list names the team for Lightning, and removes it after (L9), so
// the launcher in place, a regular file, is the list's say; a team the v2 path also has is the
// v2 path's alone (stepsAside).
func (t tree) owns(team string) (bool, error) {
	aside, err := t.stepsAside(team)
	if err != nil || aside {
		return false, err
	}
	return launcherInPlace(launcherIn(t.home, t.ownFamily(), team))
}

// ownFamily is the launcher family of this path; otherFamily (v2.go) is the other path's.
func (t tree) ownFamily() string { return cmp.Or(t.family, v1Family) }

// stepsAside is whether the v1 path leaves team alone (L17, L20): its v2 launcher is in place,
// so the v2 path, which stays while the v1 path is removed, has it; the v2 path never steps aside.
func (t tree) stepsAside(team string) (bool, error) {
	if t.ownFamily() != v1Family {
		return false, nil
	}
	return launcherInPlace(launcherIn(t.home, t.otherFamily(), team))
}

// launcherInPlace is whether a regular file is at path.
func launcherInPlace(path string) (bool, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	}
	return info.Mode().IsRegular(), nil
}

// disarms is whether apply removes team's tripwire file when its list does not arm it (L20): a
// team whose launcher of this path is in place, or one the list names whose other path's
// launcher is not, and never one this path steps aside from.
func (t tree) disarms(team string, named bool) (bool, error) {
	aside, err := t.stepsAside(team)
	if err != nil || aside {
		return false, err
	}
	own, err := launcherInPlace(launcherIn(t.home, t.ownFamily(), team))
	if err != nil || own || !named {
		return own, err
	}
	other, err := launcherInPlace(launcherIn(t.home, t.otherFamily(), team))
	return !other, err
}

// Launcher is a team's Lightning launcher under a home (L8): ccy-teams opens the team by it.
func Launcher(home, team string) string { return launcherIn(home, v1Family, team) }

func launcherIn(home, family, team string) string {
	return filepath.Join(home, appsDir, family+"-"+team+"-lightning.desktop")
}

// accountsIn is the folder of an instance Lightning keeps each account in: its primaryRoot,
// <XDG_DATA_HOME>/MatrixClient/matrix-client (src/storage/AppDataPaths.cpp), one folder each.
const accountsIn = "data/MatrixClient/matrix-client"

// HoldsAccount is whether team's Lightning instance under home holds userID's account (L15):
// the folder Lightning names by safeUserSlug, the ID without its "@" and with every ":", "/"
// and "\" an underscore. Lightning makes it at sign-in and removes it at sign-out, so a missing
// one is an instance that person is not signed in to, whether or not the homeserver holds a
// session of theirs from another client. A user ID not of the form @<localpart>:<server>, or a
// folder that cannot be looked at or is not a directory, is an error.
func HoldsAccount(home, team, userID string) (bool, error) {
	local, server, ok := strings.Cut(strings.TrimPrefix(userID, "@"), ":")
	if !strings.HasPrefix(userID, "@") || !ok || local == "" || server == "" {
		return false, fmt.Errorf("%q is not a Matrix user ID (@<localpart>:<server>)", userID)
	}
	list, err := matrixclients.Load()
	if err != nil {
		return false, err
	}
	client, err := lightningClient(list)
	if err != nil {
		return false, err
	}
	slug := strings.NewReplacer(":", "_", "/", "_", "\\", "_").Replace(local + ":" + server)
	t := tree{home: home, root: filepath.Join(home, client.FlatpakDir()), appID: client.AppID}
	path := filepath.Join(t.team(team), accountsIn, slug)
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("whether %s's Lightning instance holds %s's account cannot be told: %w", team, userID, err)
	case !info.IsDir():
		return false, fmt.Errorf("%s is not a folder, so whether %s's Lightning instance holds %s's account cannot be told", path, team, userID)
	}
	return true, nil
}

// execLine is the launcher's Exec line for a team, every path absolute (flatpak expands none);
// with diagnostics, the traces and the log file of L16.
func (t tree) execLine(team string, diagnostics bool) string {
	return t.execLineOf(team, diagnostics, true)
}

// isOurs is whether a launcher's text holds an Exec line this command writes, or wrote before
// the notification group and the preset (L9), for team.
func (t tree) isOurs(text, team string) bool {
	for _, diagnostics := range []bool{false, true} {
		for _, preset := range []bool{false, true} {
			if strings.Contains(text, t.execLineOf(team, diagnostics, preset)) {
				return true
			}
		}
	}
	return false
}

// execLineOf is execLine, with the notification group and preset of L8 only when preset is set.
func (t tree) execLineOf(team string, diagnostics, preset bool) string {
	dir := t.team(team)
	words := make([]string, 0, 4+len(instanceDirs)+5+len(diagnosticEnv)+3)
	words = append(words, "Exec=flatpak", "run", "--command=env", t.appID)
	for _, name := range instanceDirs {
		words = append(words, "XDG_"+strings.ToUpper(name)+"_HOME="+filepath.Join(dir, name))
	}
	words = append(words, "SSL_CERT_FILE="+runtimeCA, "SSL_CERT_DIR="+filepath.Join(t.root, caDir))
	if preset {
		words = append(words,
			"LIGHTNING_NOTIFICATION_DESKTOP_ENTRY="+strings.TrimSuffix(filepath.Base(t.launcher(team)), ".desktop"),
			"LIGHTNING_NOTIFICATION_APP_NAME="+team,
			"LIGHTNING_SETTINGS_PRESET="+filepath.Join(t.root, presetFile))
	}
	if diagnostics {
		words = append(words, diagnosticEnv...)
	}
	words = append(words, command)
	if diagnostics {
		words = append(words, "--log-file", DiagnosticLog(dir))
	}
	return strings.Join(words, " ") + "\n"
}

// DiagnosticLog is the log file a team's instance writes with diagnostics on (L16), in the
// instance's own cache folder; the watchdog (internal/lightning/watch) watches it.
func DiagnosticLog(teamDir string) string {
	return filepath.Join(teamDir, "cache", diagnosticLogName)
}

func (t tree) launcherText(e entry) string {
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=" + e.team + " team (Lightning)\n" +
		"Comment=Watch and command the " + e.team + " agent team\n" +
		t.execLine(e.team, e.diagnostics) +
		"Icon=" + t.appID + "\n" +
		"Terminal=false\n" +
		"Categories=Network;InstantMessaging;\n"
}

// apply writes every Lightning team, removes the stale launchers of ours and names the kept
// instances; it returns the output lines, with those of the changes made before any error.
func (t tree) apply(entries []entry) ([]string, error) {
	var w writer
	var mine []string
	for _, e := range entries {
		if e.client == clientLightning {
			mine = append(mine, e.team)
		}
	}
	if len(mine) > 0 && !execSafe.MatchString(t.root) {
		return nil, refuse("the home %s holds a character a launcher's Exec line would have to quote; "+
			"give the desktop user a plain home path", t.home)
	}
	if t.family != "" {
		if err := t.checkRecordedURLs(entries); err != nil {
			return nil, err
		}
	}
	for _, e := range entries {
		if e.client != clientLightning {
			continue
		}
		if err := t.write(&w, e); err != nil {
			return w.lines, err
		}
	}
	if err := t.disarm(&w, entries); err != nil {
		return w.lines, err
	}
	if err := t.prune(&w, mine); err != nil {
		return w.lines, err
	}
	kept, err := t.kept(entries)
	return append(w.lines, kept...), err
}

// write is one team's instance folders, settings file and launcher (L6 to L8).
func (t tree) write(w *writer, e entry) error {
	dir := t.team(e.team)
	settings := filepath.Join(dir, settingsIn)
	launcher := t.launcher(e.team)
	steps := []func() error{
		func() error { return w.parent(t.root) },
		func() error { return w.dir(filepath.Dir(dir)) },
		func() error { return w.dir(dir) },
	}
	for _, name := range instanceDirs {
		steps = append(steps, func() error { return w.dir(filepath.Join(dir, name)) })
	}
	steps = append(steps,
		func() error { return w.dir(filepath.Dir(settings)) },
		func() error {
			return w.fileIfAbsent(settings, func() (string, error) { return t.seedSettings(w, e) }, settingsMode)
		},
		func() error { return w.parent(filepath.Dir(launcher)) },
		func() error { return w.file(launcher, t.launcherText(e), launcherMode) },
	)
	if e.tripwire != nil {
		steps = append(steps, func() error {
			aside, err := t.stepsAside(e.team)
			if err != nil || aside {
				return err
			}
			return w.file(filepath.Join(dir, watch.TripwireName), e.tripwire.Text(), tripwireMode)
		})
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// disarm removes the tripwire file of each team instance this path disarms (disarms) that the
// list does not arm (L20): the v1 and v2 paths share the teams folder, so a team only the other
// path has is left alone. Anything there that is not a regular file is refused.
func (t tree) disarm(w *writer, entries []entry) error {
	dir := filepath.Join(t.root, teamsDir)
	found, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("listing %s: %w", dir, err)
	}
	for _, d := range found {
		name := d.Name()
		if !d.IsDir() || !teamName.MatchString(name) {
			continue
		}
		at := slices.IndexFunc(entries, func(e entry) bool { return e.team == name })
		if at >= 0 && entries[at].client == clientLightning && entries[at].tripwire != nil {
			continue
		}
		mine, err := t.disarms(name, at >= 0)
		if err != nil {
			return err
		}
		if !mine {
			continue
		}
		if err := w.remove(filepath.Join(dir, name, watch.TripwireName)); err != nil {
			return err
		}
	}
	return nil
}

// prune removes each launcher of ours whose team is not one of mine (L9).
func (t tree) prune(w *writer, mine []string) error {
	apps := filepath.Join(t.home, appsDir)
	entries, err := os.ReadDir(apps)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("listing %s: %w", apps, err)
	}
	named := launcherName(cmp.Or(t.family, v1Family))
	for _, d := range entries {
		m := named.FindStringSubmatch(d.Name())
		if m == nil || !teamName.MatchString(m[1]) || slices.Contains(mine, m[1]) || !d.Type().IsRegular() {
			continue
		}
		path := filepath.Join(apps, d.Name())
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return fmt.Errorf("reading %s: %w", path, err)
		}
		if !t.isOurs(string(data), m[1]) {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("removing %s: %w", path, err)
		}
		w.changed(path)
	}
	return nil
}

// kept is a KEPT line for each team instance whose team the list does not declare (L10).
func (t tree) kept(entries []entry) ([]string, error) {
	dir := filepath.Join(t.root, teamsDir)
	found, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("listing %s: %w", dir, err)
	}
	var lines []string
	for _, d := range found {
		name := d.Name()
		declared := slices.ContainsFunc(entries, func(e entry) bool { return e.team == name })
		if d.IsDir() && teamName.MatchString(name) && !declared {
			lines = append(lines, "KEPT\t"+filepath.Join(dir, name))
		}
	}
	return lines, nil
}

// writer makes the changes and keeps a CHANGED line for each.
type writer struct{ lines []string }

func (w *writer) changed(path string) { w.lines = append(w.lines, "CHANGED\t"+path) }

// parent makes a folder this command writes in but does not own (the app's data, the human's
// applications) when it is absent, and never judges its mode. A link or file there is refused.
func (w *writer) parent(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if mkErr := os.MkdirAll(path, dirMode); mkErr != nil {
			return mkErr
		}
		w.changed(path)
		return nil
	case err != nil:
		return err
	case !info.IsDir():
		return refuse("%s is not a directory", path)
	}
	return nil
}

// dir makes a folder of this command's, mode 0700, or narrows its mode to that.
func (w *writer) dir(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if mkErr := os.Mkdir(path, dirMode); mkErr != nil {
			return mkErr
		}
	case err != nil:
		return err
	case !info.IsDir():
		return refuse("%s is not a directory", path)
	case info.Mode().Perm() == dirMode:
		return nil
	}
	if err := os.Chmod(path, dirMode); err != nil {
		return err
	}
	w.changed(path)
	return nil
}

// file writes path whole when its content or mode differs; a non-regular file there is refused.
func (w *writer) file(path, content string, mode fs.FileMode) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return refuse("%s is not a regular file", path)
	default:
		old, readErr := os.ReadFile(filepath.Clean(path))
		if readErr != nil {
			return readErr
		}
		if info.Mode().Perm() == mode && string(old) == content {
			return nil
		}
	}
	tmp, err := temporary(path, content, mode)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	w.changed(path)
	return nil
}

// remove removes the regular file at path, if any; anything else there is refused.
func (w *writer) remove(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return refuse("%s is not a regular file", path)
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	w.changed(path)
	return nil
}

// fileIfAbsent writes path, with what content gives, only when nothing is there; a non-regular
// file there is refused.
func (w *writer) fileIfAbsent(path string, content func() (string, error), mode fs.FileMode) error {
	info, err := os.Lstat(path)
	switch {
	case err == nil && !info.Mode().IsRegular():
		return refuse("%s is not a regular file", path)
	case err == nil:
		return nil
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	text, err := content()
	if err != nil {
		return err
	}
	tmp, err := temporary(path, text, mode)
	if err != nil {
		return err
	}
	// A link, not a rename, so a file Lightning made since the look above is never replaced.
	linkErr := os.Link(tmp, path)
	if err := os.Remove(tmp); err != nil {
		return errors.Join(err, linkErr)
	}
	switch {
	case linkErr == nil:
		w.changed(path)
	case !errors.Is(linkErr, fs.ErrExist):
		return linkErr
	}
	return nil
}

// temporary is content written, at mode, to a new file beside path, never through a link.
func temporary(path, content string, mode fs.FileMode) (string, error) {
	tmp := filepath.Join(filepath.Dir(path), fmt.Sprintf(".%s.tmp-%d", filepath.Base(path), os.Getpid()))
	f, err := os.OpenFile(filepath.Clean(tmp), os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode)
	if err != nil {
		return "", err
	}
	if err := errors.Join(f.Chmod(mode), writeAll(f, content), f.Close()); err != nil {
		return "", errors.Join(err, os.Remove(tmp))
	}
	return tmp, nil
}
