// Package rules holds this module's project rules (Defence Before Fix): go/analysis analyzers
// for the defect classes the ccy-teams and ccy-sessions ports actually hit. Each is proven on
// a fixture reproducing the defect (testdata) and run over src-go by go-qa (scripts/qa-go-qa.bash).
// CLAUDE/GoProjectRules.md is the catalogue.
//
// The tables below are the rules' data: which package owns which seam, and the narrow,
// reasoned exceptions. Nothing is suppressed in the code under check.
package rules

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// execOwners are the only packages that may start a process: every external command goes
// through the runner of one of them so a fake sees it. src-go has internal/execx; the nested
// qa module (a separate module, which cannot import src-go's internal packages) has its own
// seam, qa/internal/proc.
var execOwners = []string{execxPkg, "qa/internal/proc"}

// execOwnerNames is the owners as a message says them.
var execOwnerNames = strings.Join(execOwners, " or ")

// homeOwners may abbreviate the home directory: the term package, and the rules package, whose
// own source has to name the "~" it forbids everywhere else.
var homeOwners = []string{"internal/term", rulesPkg}

// rulesPkg is this package, whose own source names what several rules forbid.
const rulesPkg = "qa/rules"

const (
	sessprobePkg = "internal/sessprobe"
	podfreezePkg = "internal/podfreeze"
	lxcfreezePkg = "internal/lxcfreeze"
	keeperPkg    = "internal/teamchat/member/keeper"
	lxccmdPkg    = "internal/teamchat/host/lxc/lxccmd"
	sudoPkg      = "internal/sudo"
	agentbusPkg  = "internal/agentbus"
	hostPkg      = "internal/teams/host"
	opsPkg       = "internal/teams/ops"
	ftpcameraPkg = "internal/ftpcamera"
	execxPkg     = "internal/execx"
	wsitokenPkg  = "internal/wsitoken"
	sttPkg       = "internal/stt"
	lxcaddPkg    = "internal/teams/lxcadd"
	reclaimPkg   = "internal/reclaim"
	nordPkg      = "internal/nord"
	netpolicyPkg = "internal/netpolicy"
	systemdPkg   = "internal/systemd"
)

// The functions and the reason the realtime-bound tables repeat.
const (
	newFn             = "New"
	newEnvFn          = "NewEnv"
	runToolFn         = "gate.runTool"
	constantToolLimit = "the limit on a real tool; every caller passes a package constant and its tests fake the process"
)

// commandOwners maps a program to the packages that own every use of it, so its flags and
// target forms are decided once (the gum and fzf prompts, the sudo and tmux argument forms).
// A program with two owners is used for two different jobs: podman is read for a session's
// container by sessprobe, driven (pause, unpause, networks) by podfreeze, and pruned (with
// docker) by reclaim, the disk-space menu; netpolicy creates, holds the network policy of and
// starts a ccy session's container (and runs one under docker unprotected); nmcli is run inside
// a container by lxcfreeze, for the hotspot by ftpcamera and for its VPN profiles by nord.
// systemctl is the desktop's units through sudo in systemd (teamchat/units reaches systemd
// over D-Bus only), and an LXC member's session unit started inside its container by lxcfreeze
// (ccy-teams' Start its session; nothing else may start it). lxc-ls,
// lxc-info and lxc-attach are the freeze tool's through sudo in lxcfreeze, and teamchat-admin's
// as root in teamchat/host/lxc/lxccmd, which may not link lxcfreeze's TUI or sudo. A program absent
// from the table is unowned: any package may run it.
var commandOwners = map[string][]string{
	"sudo":         {sudoPkg},
	"tmux":         {"internal/tmuxccy"},
	"gum":          {"internal/ui"},
	"fzf":          {"internal/ui"},
	"systemctl":    {systemdPkg, lxcfreezePkg},
	"busctl":       {systemdPkg, "internal/wsimedia"},
	"git":          {"internal/gitx"},
	"ps":           {sessprobePkg},
	"podman":       {sessprobePkg, podfreezePkg, reclaimPkg, "internal/ccc", netpolicyPkg},
	"docker":       {sessprobePkg, reclaimPkg, netpolicyPkg},
	"lxc-ls":       {lxcfreezePkg, lxccmdPkg},
	"lxc-info":     {lxcfreezePkg, lxccmdPkg},
	"lxc-freeze":   {lxcfreezePkg},
	"lxc-unfreeze": {lxcfreezePkg},
	"lxc-attach":   {lxcfreezePkg, lxccmdPkg},
	"nmcli":        {lxcfreezePkg, ftpcameraPkg, nordPkg},
}

// programRunner is a function or method that runs the program named by its arguments from
// argIndex on (the program, then its arguments) without the caller building an execx.Cmd, so
// the call is judged as the Cmd would be. recv is the receiver type name, "" for a package
// function.
type programRunner struct {
	pkg      string
	recv     string
	method   string
	argIndex int
}

// sudoType is the receiver type of the sudo seam.
const sudoType = "Sudo"

// programRunners are the entry points that run a program from their arguments. sudo's three
// run any program as root; lxcfreeze's two helpers are the same shape one level up, so their
// callers are judged too.
var programRunners = []programRunner{
	{pkg: sudoPkg, recv: sudoType, method: "Capture", argIndex: 1},
	{pkg: sudoPkg, recv: sudoType, method: "AsRoot", argIndex: 1},
	{pkg: sudoPkg, recv: sudoType, method: "Run", argIndex: 1},
	{pkg: lxcfreezePkg, recv: "Engine", method: "runAct", argIndex: 1},
	{pkg: lxcfreezePkg, recv: "Engine", method: "probe", argIndex: 1},
	{pkg: ftpcameraPkg, recv: "cli", method: "asRoot", argIndex: 1},
	{pkg: ftpcameraPkg, recv: "cli", method: "rootCapture", argIndex: 1},
}

// shells are interpreters that run a string given with -c; handing one to the runner is the
// sh -c route round the argv the runner and its fake exist to show.
var shells = map[string]bool{"sh": true, "bash": true, "dash": true, "zsh": true}

// allowance excuses one function of one package from a rule. It is data, with the reason,
// never a comment in the code. pkg is a package path suffix, as for an owner.
type allowance struct {
	pkg    string
	fn     string // the enclosing function; "" is a package-level declaration
	reason string
}

// classRecord is a bounded record that carries a failed call's class (matrix.Class) and no
// more: its decoder refuses any text but a short single line, so the detail is reported beside it.
type classRecord struct {
	pkg, typ, reason string
}

// classRecords are the records project_class_without_detail lets hold matrix.Class.
var classRecords = []classRecord{
	{
		pkg: "internal/teamchat/status", typ: "Problem",
		reason: "a problem is one line of at most 512 bytes, or the team's whole record is lost (project_problem_error_text): the class is what a problem holds when the cause does not fit (health's viewProblem tries matrix.Cause first)",
	},
	{
		pkg: "internal/teamchat/seat", typ: "NoticeRecord",
		reason: "notice.json's why is refused unless one line; the failed call itself is returned beside the record",
	},
}

// dynamicNames are the functions that may build an execx.Cmd whose Name is not a constant,
// because the program is chosen at run time. Every other Name is a constant, so the owner
// table can judge it. A dynamic Name is not judged against the owner table, so each row says
// what it can be. fn is "func" or "Type.method".
var dynamicNames = []allowance{
	{
		pkg:    sessprobePkg,
		fn:     "enginePS",
		reason: "the container engine (podman or docker) the caller found; sessprobe owns both",
	},
	{
		pkg:    sessprobePkg,
		fn:     "Probe.inspectRunning",
		reason: "the container engine (podman or docker) found in a session's process tree; sessprobe owns both",
	},
	{
		pkg:    "internal/metadeploy",
		fn:     "batch.exec",
		reason: "a queued unit: the plan script, playbook or run.bash that meta-deploy.list names, as an executable file of this checkout (issue 488)",
	},
	{
		pkg:    "internal/sessions",
		fn:     "route.run",
		reason: "a project's daemon CLI path, or the container engine that execs it inside the project's container",
	},
	{
		pkg:    "internal/engine",
		fn:     "Engine.cmd",
		reason: "the ccy launcher's container engine, podman or docker: an Engine's kind is unexported and set only by engine.New, which refuses any other name",
	},
	{
		pkg:    "internal/ccylaunch",
		fn:     "Front.handOver",
		reason: "the bash launcher, claude-yolo.bash beside the Go front's own executable: the strangler's hand-over (Plan 00191 Task 4.5)",
	},
	{
		pkg:    "internal/ccystart",
		fn:     "Start",
		reason: "the ccy session's own command as the container was started with it, behind the bus claim or teamchat run and the supervisor wrapper: the entrypoint's final exec (Plan 00209 Task 4.2)",
	},
	{
		pkg:    "internal/ccclaude",
		fn:     "App.Run",
		reason: "host cc's session: claude, or the checkout's supervisor launcher (or python3 on its script) around claude, as ccy-start-claude wraps it in the container (lts-agentic-ccy issue 120)",
	},
	{
		pkg:    "internal/teams/teamchatlaunch",
		fn:     "Verbs.busDisconnected",
		reason: "the host pingbus the ccy launcher names (its CCY_PINGBUS_COMMAND, the agent-bus kit's or CCY_TEAMS_PINGBUS), exec'd with the launcher's own arguments for an agent-bus session's exit (Plan 00209 Task 4.2)",
	},
	{
		pkg:    "internal/teams/teamchatlaunch",
		fn:     "Verbs.ccRunV1",
		reason: "the agent-bus kit's pingbus, host cc's agent-bus session as cc-teams.bash started it; the kit's directory is CC.V1Kit, which a test points into a scratch tree (Plan 00209 Task 5.1)",
	},
	{
		pkg:    hostPkg,
		fn:     "launcherVia",
		reason: "the ccy launcher path the process is replaced with, given by the environment",
	},
	{
		pkg:    opsPkg,
		fn:     "Ops.runPlay",
		reason: "the agent-bus play, run by its own shebang; its path is configuration",
	},
	{
		pkg:    opsPkg,
		fn:     "Ops.elementPlay",
		reason: "the Element play, run by its own shebang; its path is configuration",
	},
	{
		pkg:    "internal/teamchat/admin",
		fn:     "ExecChild.Ask",
		reason: "teamchat-admin itself, run as the teamchat-ctl child: the running binary resolved from /proc/self/exe (SPEC-n2f CS2)",
	},
	{
		pkg:    "internal/teamchat/matrix/tuwunelhs",
		fn:     "StartWith",
		reason: "the Tuwunel homeserver binary the environment names (BinEnv), run for the real-homeserver tests; never an owned program",
	},
	{
		pkg:    "internal/teamchat/admin",
		fn:     "UnitChild.Ask",
		reason: "/usr/bin/systemd-run of the restore's secure unit (it refuses any other argv[0]), argv from restore.SecureArgv (SPEC-n2g RU2); the program inside is teamchat-admin itself, a run-time path",
	},
	{
		pkg:    "internal/teamchat/restore",
		fn:     "unitCommand",
		reason: "/usr/bin/systemd-run of the restore's staging or secure unit, argv from StagingArgv or SecureArgv (SPEC-n2g RU1, RU2); the program inside is the Tuwunel units.json names or teamchat-admin itself, both run-time paths",
	},
	{
		pkg:    "internal/teamchat/member/guest",
		fn:     "Shell.ask",
		reason: "the LXC seat user's own login shell, the shell field of its entry in the container's passwd database, held to an absolute path to an executable file and asked as `-l -i -c` where claude and node are (Plan 00265 R77)",
	},
	{
		pkg:    "internal/wsi",
		fn:     "run.sibling",
		reason: "_wsi-stop-grace, _wsi-setting or _wsi-resolve-model, run from the directory the wsi binary is in",
	},
	{
		pkg:    "internal/ccylaunch",
		fn:     "Front.editCheckoutFile",
		reason: "the person's $EDITOR (vi when unset), run on a private copy of a checkout file by ccy --custom; never an owned program",
	},
	{
		pkg:    "internal/open",
		fn:     "run.runHandler",
		reason: "the terminal handler the person chose for a file (a viewer, pager, editor or player from open's table, or $VISUAL/$EDITOR) and its pager; never an owned program",
	},
	{
		pkg:    "internal/wsipost",
		fn:     "App.postProcess",
		reason: "_wsi-claude-process, run from the directory the _wsi-postprocess binary is in",
	},
	{
		pkg:    wsitokenPkg,
		fn:     "App.setting",
		reason: "_wsi-setting, run from the directory the _wsi-claude-token binary is in",
	},
	{
		pkg:    wsitokenPkg,
		fn:     "App.readUsage",
		reason: "ccy's launcher, whose installed path is configuration (wsitoken.DefaultCCY in production)",
	},
	{
		pkg:    sttPkg,
		fn:     "App.language",
		reason: "_wsi-setting, run from the directory the stt binary is in",
	},
	{
		pkg:    sttPkg,
		fn:     "App.ensureServer",
		reason: "wsi-stream --ensure-server, run from the directory the stt binary is in",
	},
	{
		pkg:    lxcfreezePkg,
		fn:     "Engine.runAct",
		reason: "runs the lxc command its caller names; every caller is itself judged as a program runner",
	},
	{
		pkg:    lxcfreezePkg,
		fn:     "Engine.probe",
		reason: "runs the read-only command its caller names; every caller is itself judged as a program runner",
	},
	{
		pkg:    lxccmdPkg,
		fn:     "LXC.Guest",
		reason: "the host-written kit binary <kit>/bin/teamchat, its digest path resolved once by the host and never current (C 3.9.1)",
	},
	{
		pkg:    agentbusPkg,
		fn:     "Client.rootRun",
		reason: "runs the root tool its caller names; the callers pass the wrapperPath and installerPath paths",
	},
	{
		pkg:    agentbusPkg,
		fn:     "Client.rootShow",
		reason: "streams the root tool its caller names; the callers pass the wrapperPath and installerPath paths",
	},
	{
		pkg:    ftpcameraPkg,
		fn:     "cli.asRoot",
		reason: "runs the root command its caller names; every caller is itself judged as a program runner",
	},
	{
		pkg:    ftpcameraPkg,
		fn:     "cli.rootCapture",
		reason: "runs the root command its caller names; every caller is itself judged as a program runner",
	},
	{
		pkg:    "internal/teams/hot",
		fn:     "Hot.pingbus",
		reason: "the host's pingbus from the agent team bus kit, whose path is configuration (CCY_TEAMS_PINGBUS)",
	},
	{
		pkg:    ftpcameraPkg,
		fn:     "cli.execVault",
		reason: "the checkout's vault.bash, whose path is REPO_PATH in /etc/ftp-camera/config",
	},
	{
		pkg:    "internal/reexec",
		fn:     "command",
		reason: "the test binary itself, re-run as a second process (SPEC-n3 gap 8)",
	},
	{
		pkg:    "internal/teamchat/failpoint",
		fn:     "runSelf",
		reason: "the busfailpoints test binary itself, re-run so an armed point can SIGKILL it (SPEC-n3 gap 9)",
	},
	{
		pkg:    "internal/teamchat/member/guest",
		fn:     "Checker.ghLoggedIn",
		reason: "gh (unowned) at the path guest check found on the session unit's PATH, never the attach's own (SPEC-n3 GU2)",
	},
	{
		pkg:    keeperPkg,
		fn:     "linkCmd",
		reason: "the kit's own teamchat, <kit>/bin/teamchat link, for the kit the keeper resolved (SPEC-n3 RN1)",
	},
	{
		pkg:    keeperPkg,
		fn:     "keeper.kitVersion",
		reason: "the kit's own teamchat asked its --version, for the kit --kit or the current link names (SPEC-n3 RN1)",
	},
	{
		pkg:    keeperPkg,
		fn:     "keeper.resolveKit",
		reason: "the kit's own teamchat re-executed as run --kit when it is another version than this binary (SPEC-n3 RN1)",
	},
	{
		pkg:    keeperPkg,
		fn:     "keeper.startCmd",
		reason: "CMD, the session's command the launcher named after --, Claude Code or a plain command (B 2.4.1 step 7)",
	},
}

// shellStrings are the functions that may hand a shell a string with -c, because the program's
// own specification is a command line a user wrote for a shell to run. Every other shell -c is
// the route round the argv the runner shows. fn is "func" or "Type.method".
var shellStrings = []allowance{
	{
		pkg:    "internal/pingbus/statusline",
		fn:     "runInner",
		reason: "the statusLine command of the session's settings, which Claude Code itself runs as /bin/sh -c (Plan 00213 SPEC-status-line.md S9); the status line runs it the same way",
	},
	{
		pkg:    "internal/teamchat/member/statusline",
		fn:     "deps.runInner",
		reason: "the session's own statusLine command, which Claude Code runs as /bin/sh -c; teamchat status-line wraps it the same way (Plan 00209 B 2.9, SPEC-n3 SL1)",
	},
}

// bindingSubjects are not judged by project_hidden_bindings: the rules package and the
// shell gate of the same rule name the fzf flags as the text they look for and build no fzf
// argv (neither starts fzf).
var bindingSubjects = []string{rulesPkg, "qa/hiddenbindings"}

// expectBuilders are the only functions that may build fzf's --expect: the keys fzf hands
// back for the caller to act on. Each takes its keys from ui.Action values, whose Label ui
// shows as a row or a menu line, so no key is the only way to its action.
var expectBuilders = []allowance{
	{
		pkg:    uiPkg,
		fn:     "expectArg",
		reason: "the keys are the Key fields of the screen's Actions and row Menus, each listed by ui with its Label",
	},
}

// waiterCountAllowances are the test functions whose claim is that nothing at all is armed on
// their fake clock, so a count of every waiter is the claim itself (project_fakeclock_count).
// A row excuses an assertion of the count, never a wait on it.
var waiterCountAllowances = []allowance{
	{
		pkg:    "internal/teamchat/member/client",
		fn:     "world.noLink",
		reason: "LN3: with no link the client answers at once and never waits, so any armed timer is a wait it must not make",
	},
	{
		pkg:    "internal/teamchat/member/client",
		fn:     "TestASendNeverRetries",
		reason: "a send never reconnects or waits, so any armed timer is a wait it must not make",
	},
	{
		pkg:    "internal/teamchat/member/inbox",
		fn:     "TestOneDeliveryRecordsTheAuthFrameThenTheContent",
		reason: "the inbox client is the only code on its clock, and a finished delivery leaves no phase timer of any kind armed",
	},
	{
		pkg:    "internal/teamchat/member/faketranscript",
		fn:     "TestRecordNeverWritesNothing",
		reason: "a record whose delay is Never arms nothing at all on the transcript's clock",
	},
}

// agentBranches are the declarations outside package agent that may name or compare a launch
// value (project_agent_branch): its one list, the two checks of a value read from a file or a
// frame, and cli's names and spelling of it. fn "" is a package-level declaration.
var agentBranches = []allowance{
	{pkg: teamchatStatePkg, fn: "", reason: "the one list of launch values"},
	{pkg: teamchatStatePkg, fn: "SessionPID.check", reason: "session.pid's value check"},
	{pkg: teamchatWirePkg, fn: "Launch.check", reason: "the launch frame's value check"},
	{pkg: teamchatCLIPkg, fn: "", reason: "cli's names for the launch values"},
	{pkg: teamchatCLIPkg, fn: "ParseLaunch", reason: "--resume-recorded refused on plain"},
	{pkg: teamchatCLIPkg, fn: "Launch.fromFlags", reason: "the spelling"},
}

// clockAllowance excuses one test function from the fixed-clock rule.
type clockAllowance = allowance

// No test reads the wall clock: a real sleep is shown by a timer that fires first.
var clockAllowances = []clockAllowance{}

// teamchatClockPkg is the clock (kit, Plan 00270), the one home of teamchat's real timers: every
// other teamchat package's real Sleep, AfterFunc and Hold is its System's (the repository
// owner's decision on pull request 124).
const teamchatClockPkg = "internal/clock"

// connReadAllowances are the functions project_test_conn_read does not judge, each with its
// reason; the owner decided each row (fedora-desktop#307, Q26: this one row and no other).
var connReadAllowances = []allowance{
	{pkg: "internal/teamchat/member/fakeinbox", fn: "Inbox.accept", reason: "the fake inbox's accept loop (fakeinbox.go:227) runs in its own goroutine for the inbox's life and ends when Close closes the listener, which every test's cleanup does; it holds no test's wait, and binding it to a test's TB was tried and does not compile (88c43abef, reverted)"},
}

// realClocks are the real side of a clock seam: each is handed its duration by a caller whose
// tests replace the seam whole, so no test shortens the real one. fn is "func" or "Type.method".
var realClocks = []allowance{
	{pkg: "qa/internal/stdinread", fn: "systemClock.Hold", reason: "the real side of stdinread.Clock in the qa module (the twin of internal/stdinread, whose real side is teamchat's system.Hold): the stdin notice and the bound on silence; every test of a wait replaces the clock whole with stdinreadtest's"},
	{pkg: "qa/internal/qalock", fn: "RealClock.Sleep", reason: "the real side of qalock.Clock, the QA lock's one-second poll; its tests replace the clock whole, and the one that keeps RealClock asserts only that a cancelled context ends it"},
	{pkg: "internal/tmuxccy", fn: "Tmux.pause", reason: "the real side of Tmux.Sleep, the take-over's wait between client checks; the one test that keeps it runs in a synctest bubble"},
	{pkg: "internal/ccylaunch", fn: "Front.pause", reason: "the real side of Front.Pause, the build lock's poll; its tests replace Pause"},
	{pkg: sessprobePkg, fn: "Probe.sleep", reason: "the real side of Probe.Sleep, the CPU sample; the one test that keeps it samples fixed /proc readings, so nothing races the sleep"},
	{pkg: "internal/playlock", fn: "sleep", reason: "the real side of Waiter.Sleep, the wait between lock tries; its tests replace Sleep"},
	{pkg: "internal/conversation", fn: "realLockClock.Sleep", reason: "the real side of lockClock, the seat-record lock's 100 ms poll under its 30 s bound (both constants); its tests replace lockClock whole"},
	{pkg: sttPkg, fn: "sleep", reason: "the real side of Env.Sleep; its tests replace Sleep"},
	{pkg: "internal/sysupdate", fn: "sleep", reason: "the real side of Env.Sleep, the akmods wait's five-second poll; its tests replace Sleep"},
	{pkg: ftpcameraPkg, fn: "sleepContext", reason: "the real side of Env.Sleep; its tests replace Sleep, and NewEnv's test sleeps 0"},
	{pkg: "internal/vmtest", fn: "sleepContext", reason: "the real side of Env.Sleep; its tests replace Sleep"},
	{pkg: "internal/vmtest", fn: "newCLI", reason: "the real side of cli.bound, a remote command's deadline (timeout(1) in the bash); its tests replace bound whole (expiredBound)"},
	{pkg: "internal/wsi", fn: newEnvFn, reason: "the real side of Env.Sleep and Env.After; its tests replace both"},
	{pkg: "internal/wsimedia", fn: newEnvFn, reason: "the real side of Env.After, the hold's poll; its tests replace After, and NewEnv's test asks for 0"},
	{pkg: "internal/rclonetail", fn: newEnvFn, reason: "the real side of Env.After, the wait between ticks; its tests replace After, and NewEnv's test never waits"},
	{pkg: "internal/teams/restart", fn: newFn, reason: "the real side of Restart.Sleep; its tests replace Sleep, and the picker's never reach a wait"},
	{pkg: "internal/teams/shutdown", fn: newFn, reason: "the real side of Shutdown.Sleep; its tests replace Sleep, and the picker's never reach a wait"},
	{pkg: "internal/teams/winddown", fn: newFn, reason: "the real side of WindDown.Sleep; its tests replace Sleep, and the picker's never reach a wait"},
	{pkg: "internal/sessclose", fn: newFn, reason: "the real side of Closer.Sleep; its tests and every caller's replace Sleep (shutdown, ccy-sessions and the ccy front set their own clock), and the picker's never reach a wait"},
	{pkg: "internal/teams/hot", fn: newFn, reason: "the real side of Hot.Sleep; its tests replace Sleep"},
	{pkg: teamchatClockPkg, fn: "system.Sleep", reason: "the real side of clock.Clock's Sleep, teamchat's one real wait (lock, teamlock, admin/wire and matrix hand theirs to it); the tests that wait on a bound replace the clock whole with clock.Fake, and the ones that keep System assert only that a sleep ends and that a cancelled context ends it"},
	{pkg: teamchatClockPkg, fn: "system.AfterFunc", reason: "the real side of clock.Clock's AfterFunc, the timer of every teamchat time limit (matrix.SystemTimers is it); the tests that reach a limit replace the clock or matrix's Timers whole, and the ones that keep System assert only that a timer fires and that stop disarms one"},
	{pkg: teamchatClockPkg, fn: "system.Hold", reason: "the real side of clock.Clock's Hold, guestroot's call bound and fakehs's held-sync timeout; the tests that reach a hold's end replace it with clock.Fake's, and the ones that keep System assert only that a hold fires and that stop ends it, or hold a sync that an event ends first"},
}

// processBounds bound a real child process or real I/O. No test shortens one so that it races
// a step: their tests fake the process and report the timeout, leave the production constant,
// or shorten it only where its passing is the outcome asserted. fn is "func" or "Type.method".
var processBounds = []allowance{
	{pkg: execxPkg, fn: "OS.Run", reason: "Grace as exec.Cmd.WaitDelay, the wait for a finished run's pipes; the one test that shortens it has a child hold the pipe for 30 s, so the wait running out is the outcome asserted"},
	{pkg: execxPkg, fn: "OS.session", reason: "the grace for a killed run's pipes to drain; the tests that shorten Grace assert only what holds whichever of the drain and the grace ends first"},
	{pkg: "internal/restore", fn: "acquire", reason: "the wait for a flock another run holds; the tests that shorten it hold the lock throughout, so the wait running out is the outcome asserted"},
	{pkg: "internal/sessions", fn: "pauseFor", reason: "the pause between redraws, ended early by a real signal; its tests hand it a signal already waiting or none"},
	{pkg: wsitokenPkg, fn: "App.readUsage", reason: "the limit on the real ccy --token-usage run; the test that shortens it to 1 ns answers after 1 ms, so the limit has always passed"},
	{pkg: "internal/teams/roles", fn: "entries.isMember", reason: "the limit on a real read of a container's checkout, the constant New sets; no test changes it"},
	{pkg: lxcaddPkg, fn: "Adder.sessions", reason: "the limit on a real read of the container, the constant New sets; no test changes it"},
	{pkg: lxcaddPkg, fn: "Adder.findCheckouts", reason: "the limit on the real home search; the test that shortens it to 1 ns hangs its fake until the context ends, so the limit passing is the outcome asserted"},
	{pkg: lxcaddPkg, fn: "Adder.listDir", reason: "the limit on a real directory listing; the test that shortens it to 1 ns hangs its fake until the context ends, so the limit passing is the outcome asserted"},
	{pkg: "qa/all", fn: "session.exec", reason: "QA_ALL_TIMEOUT on a real gate; its tests fake the process and report the timeout"},
	{pkg: "qa/changed", fn: "session.timed", reason: "QA_CHANGED_TIMEOUT on a real check; the test that shortens it runs in a synctest bubble"},
	{pkg: "qa/ansiblesyntax", fn: runToolFn, reason: constantToolLimit},
	{pkg: "qa/bash", fn: runToolFn, reason: constantToolLimit},
	{pkg: "qa/ghscopes", fn: runToolFn, reason: constantToolLimit},
	{pkg: "qa/js", fn: runToolFn, reason: constantToolLimit},
	{pkg: "qa/patterns", fn: runToolFn, reason: constantToolLimit},
	{pkg: "qa/python", fn: runToolFn, reason: constantToolLimit},
	{pkg: "qa/readywait", fn: runToolFn, reason: constantToolLimit},
	{pkg: "qa/sttrules", fn: runToolFn, reason: constantToolLimit},
	{pkg: "qa/helpertests", fn: "suite", reason: "Env.Timeout on the real unittest runner; its tests fake the runner, which ignores the deadline"},
	{pkg: "qa/hookhandlers", fn: "gate.runTests", reason: "Env.Timeout on the real pytest run; its tests fake the runner, which ignores the deadline"},
	{pkg: "qa/plantests", fn: "execute", reason: "Env.Timeout on each directory's real test run; its tests fake the runner, which ignores the deadline"},
	{pkg: "qa/toolchain", fn: "assertion.read", reason: "Env.Timeout on a real tool's version run; its tests fake the runner, which ignores the deadline"},
	{pkg: "qa/vmtestmanifest", fn: "gate.validate", reason: "Env.Timeout on the real Python validator; its tests fake it, and the real one runs under the minute default"},
}

// identityFoldAllowances are the functions project_identity_fold does not judge: each reads a
// GitHub name back from a file the program wrote in the folded form.
var identityFoldAllowances = []allowance{
	{pkg: "internal/teamchat/member/state", fn: "validRef", reason: "validates the member's own state file, whose references the sender wrote after proto.LowercaseRefRepo folded them; a person never writes it"},
}

// realTimeAllowances are the functions project_realtime_bound does not judge.
func realTimeAllowances() []allowance {
	return slices.Concat(realClocks, processBounds)
}

// noResult is what every rule hands the analysis framework: the rules only report.
type noResult struct{}

var noResultType = reflect.TypeFor[noResult]()

// perPass adapts a reporting function to an analyzer's Run.
func perPass(run func(*analysis.Pass)) func(*analysis.Pass) (any, error) {
	return func(pass *analysis.Pass) (any, error) {
		run(pass)
		return noResult{}, nil
	}
}

// All is every rule, in the order the driver registers them.
func All() []*analysis.Analyzer {
	return []*analysis.Analyzer{SeamExec, SeamCommands, TestClock, HomeAbbrev, TmuxTargets, TmuxCommandWord, WaitDelay, HiddenBindings, PackageTests, RefusalKind, RealTimeBound, EscJoined, DurationOverflow, CommandFailureDropped, SelfErasingClipboard, LivenessWord, LifecycleTurn, KeeperLogBarrier, FakeClockCount, GoroutineEnd, RawConnProbe, LeakcheckOnce, AgentBranch, TransportHome, HostnameRead, ProblemErrorText, TestChown, ListingOrder, TestSpin, TestConnRead, PollPure, FakeRestart, WalkOpen, ZombieExit, ContainerPidsLimit, RowKind, ChildExit, SessionKind, SeatMemberType, RoomDefault, SharedDue, CoordinatorAbsence, IdentityFold, SemgrepTestRunner, SelfChildStderr, UnitNoInstall, SecretScrollback, InboxSocketDir, SubmitUnchecked, ClassWithoutDetail, StartDecision, StdinSeam, ScreenStateCompared, TmuxGoneText, ConversationRecord, FloorByTime, QuestionsItem, LedgerBuilt, DeferAssignLost, SeatHoldUnrecorded, RecordFileByName, WalkEntryType, ForeignStrictParse, SelectorParse, RefusalReasonText, QuestionUnresolved, TempNotExclusive, RootCreateFollowsLink, SeatNumberText, StoreRefusalLost, PendingLossUnsettled, TeamchatRootRead, MemoryAheadOfStore, CheckoutConfigPin, RecordLauncherExec, PinRecordUnconfirmed, GitHarden, CheckoutPathSeam, RootReadBlocks, TrustClassUnproven, MultipartSendUnchecked, TranscriptLauncher, EmptyPageEnd, MessagesLoop, RecordRemovedOffEnd, RepoBoundary, StatErrorDropped, WriterSeamInPlace, InterruptedWait, RequestSetterLogged, CompactWindowFixed, LauncherOutput, DesktopLaunchEnv}
}

// repoGroups is each src-go package's group for project_repo_boundary (Plan 00270, INVENTORY.md):
// a row covers its directory and every package under it with no longer row of its own. A new
// package needs a row before it is judged. The kit group has no rows: its packages are the
// kitModule's now (Task 2.6), outside this module, so the rule never judges an import of one.
var repoGroups = []repoUnit{
	{unit: "cmd/agent-bus-lightning", group: groupCcy},
	{unit: "cmd/cc-claude", group: groupCcy},
	{unit: "cmd/cc-project-dir", group: groupCcy},
	{unit: "cmd/cc-token", group: groupCcy},
	{unit: "cmd/ccc", group: groupCcy},
	{unit: "cmd/ccy-network-policy", group: groupCcy},
	{unit: "cmd/ccy-sessions", group: groupCcy},
	{unit: "cmd/ccy-start-claude", group: groupCcy},
	{unit: "cmd/ccy-teams", group: groupCcy},
	{unit: "cmd/ccy-token-usable", group: groupCcy},
	{unit: "cmd/chat-client-info", group: groupStays},
	{unit: "cmd/checkout-gate", group: groupStays},
	{unit: "cmd/claude-yolo", group: groupCcy},
	{unit: "cmd/consumer-install", group: groupStays},
	{unit: "cmd/container-images", group: groupCcy},
	{unit: "cmd/convert", group: groupStays},
	{unit: "cmd/ftp-camera", group: groupStays},
	{unit: "cmd/gh-account-setup", group: groupStays},
	{unit: "cmd/git-fetch-age", group: groupStays},
	{unit: "cmd/git-prompt-fetch", group: groupStays},
	{unit: "cmd/git-prompt-git", group: groupStays},
	{unit: "cmd/go-import-rewrite", group: groupStays},
	{unit: "cmd/histclean", group: groupStays},
	{unit: "cmd/lxcfreeze", group: groupCcy},
	{unit: "cmd/meta-deploy", group: groupStays},
	{unit: "cmd/nord", group: groupStays},
	{unit: "cmd/nvidia-status", group: groupStays},
	{unit: "cmd/open", group: groupStays},
	{unit: "cmd/pingbus-status-line", group: groupStaysV1},
	{unit: "cmd/podfreeze", group: groupCcy},
	{unit: "cmd/rclone-cache-status", group: groupStays},
	{unit: "cmd/rclone-tail", group: groupStays},
	{unit: "cmd/reclaim", group: groupStays},
	{unit: "cmd/release-plan", group: groupStays},
	{unit: "cmd/scp-with-key", group: groupStays},
	{unit: "cmd/setup-rclone", group: groupStays},
	{unit: "cmd/ssh-copy-id-with-key", group: groupStays},
	{unit: "cmd/ssh-with-key", group: groupStays},
	{unit: "cmd/stt", group: groupStays},
	{unit: "cmd/teamchat", group: groupTeamchat},
	{unit: "cmd/teamchat-admin", group: groupTeamchat},
	{unit: "cmd/teamchat-lightning", group: groupCcy},
	{unit: "cmd/teamchat-loadgen", group: groupTeamchat},
	{unit: "cmd/tls-trust-check", group: groupStays},
	{unit: "cmd/update-only", group: groupStays},
	{unit: "cmd/vault-list", group: groupStays},
	{unit: "cmd/vmtest", group: groupStays},
	{unit: "cmd/watchlist", group: groupStays},
	{unit: "cmd/watermark", group: groupStays},
	{unit: "cmd/wsi", group: groupStays},
	{unit: "cmd/wsi-claude-token", group: groupStays},
	{unit: "cmd/wsi-lower-media-volume", group: groupStays},
	{unit: "cmd/wsi-postprocess", group: groupStays},
	{unit: "internal/agentbus", group: groupStaysV1},
	{unit: "internal/allowedhosts", group: groupCcy},
	{unit: "internal/boottime", group: groupCcy},
	{unit: "internal/bus", group: groupStaysV1},
	{unit: "internal/ccc", group: groupCcy},
	{unit: "internal/ccclaude", group: groupCcy},
	{unit: "internal/ccproject", group: groupCcy},
	{unit: "internal/cctoken", group: groupCcy},
	{unit: "internal/ccycheckout", group: groupCcy},
	{unit: "internal/ccyenv", group: groupCcy},
	{unit: "internal/ccyguards", group: groupCcy},
	{unit: "internal/ccylaunch", group: groupCcy},
	{unit: "internal/ccylimits", group: groupCcy},
	{unit: "internal/ccystart", group: groupCcy},
	{unit: "internal/chatclientinfo", group: groupStays},
	{unit: "internal/checkoutgate", group: groupStays},
	{unit: "internal/checkoutpin", group: groupCcy},
	{unit: "internal/compactfloor", group: groupCcy},
	{unit: "internal/compactwindow", group: groupCcy},
	{unit: "internal/consumer", group: groupStays},
	{unit: "internal/containerimages", group: groupCcy},
	{unit: "internal/conversation", group: groupCcy},
	{unit: "internal/convert", group: groupStays},
	{unit: "internal/declare", group: groupStaysV1},
	{unit: "internal/desktopenv", group: groupCcy},
	{unit: "internal/engine", group: groupCcy},
	{unit: "internal/fetchage", group: groupStays},
	{unit: "internal/freeze", group: groupCcy},
	{unit: "internal/ftpcamera", group: groupStays},
	{unit: "internal/ghaccount", group: groupStays},
	{unit: "internal/helpcheck", group: groupStays},
	{unit: "internal/histclean", group: groupStays},
	{unit: "internal/hostcheckout", group: groupCcy},
	{unit: "internal/hostgit", group: groupCcy},
	{unit: "internal/importrewrite", group: groupStays},
	{unit: "internal/keyrelay", group: groupCcy},
	{unit: "internal/lightning", group: groupCcy},
	{unit: "internal/lxcfreeze", group: groupCcy},
	{unit: "internal/marker", group: groupStaysV1},
	{unit: "internal/matrixclientguards", group: groupStays},
	{unit: "internal/checkoutguards", group: groupStays},
	{unit: "internal/matrixclients", group: groupCcy},
	{unit: "internal/metadeploy", group: groupStays},
	{unit: "internal/netpolicy", group: groupCcy},
	{unit: "internal/nord", group: groupStays},
	{unit: "internal/nvidiastatus", group: groupStays},
	{unit: "internal/open", group: groupStays},
	{unit: "internal/pingbus", group: groupStaysV1},
	{unit: "internal/playlock", group: groupCcy},
	{unit: "internal/podfreeze", group: groupCcy},
	{unit: "internal/promptfetch", group: groupStays},
	{unit: "internal/promptgit", group: groupStays},
	{unit: "internal/rclonecache", group: groupStays},
	{unit: "internal/rclonerc", group: groupStays},
	{unit: "internal/rclonetail", group: groupStays},
	{unit: "internal/reclaim", group: groupStays},
	{unit: "internal/registry", group: groupCcy},
	{unit: "internal/release", group: groupStays},
	{unit: "internal/releasever", group: groupStays},
	{unit: "internal/restore", group: groupCcy},
	{unit: "internal/screen", group: groupCcy},
	{unit: "internal/sessclose", group: groupCcy},
	{unit: "internal/sessions", group: groupCcy},
	{unit: "internal/sessprobe", group: groupCcy},
	{unit: "internal/setuprclone", group: groupStays},
	{unit: "internal/sshkey", group: groupStays},
	{unit: "internal/stt", group: groupStays},
	{unit: "internal/sysupdate", group: groupStays},
	{unit: "internal/teamchat", group: groupTeamchat},
	{unit: "internal/teamchat/installplay", group: groupStays},
	{unit: "internal/teams", group: groupCcy},
	{unit: "internal/tlstrust", group: groupStays},
	{unit: "internal/tmuxccy", group: groupCcy},
	{unit: "internal/tokens", group: groupCcy},
	{unit: "internal/vaultlist", group: groupStays},
	{unit: "internal/vmtest", group: groupStays},
	{unit: "internal/watchlist", group: groupStays},
	{unit: "internal/watermark", group: groupStays},
	{unit: "internal/wsi", group: groupStays},
	{unit: "internal/wsimedia", group: groupStays},
	{unit: "internal/wsipost", group: groupStays},
	{unit: "internal/wsitoken", group: groupStays},
}

// teamchatAPI is teamchat's published API (Plan 00270 Task 1.3, INVENTORY.md): the teamchat
// packages a package of another group may import. Each says so in its package doc. The rest of
// teamchat is internal to its repository once split.
var teamchatAPI = []string{
	"internal/teamchat/declare",
	"internal/teamchat/declare/hostvars",
	"internal/teamchat/duty",
	"internal/teamchat/element",
	"internal/teamchat/host/lxc/guestfacts",
	"internal/teamchat/host/lxc/lxcset",
	"internal/teamchat/host/lxc/lxcstate",
	"internal/teamchat/matrix",
	"internal/teamchat/member/cli",
	"internal/teamchat/member/client",
	"internal/teamchat/member/placeissued",
	"internal/teamchat/member/state",
	"internal/teamchat/paths",
	"internal/teamchat/pinnote",
	"internal/teamchat/proto",
	"internal/teamchat/seat",
	"internal/teamchat/seatchoice",
	"internal/teamchat/state",
	"internal/teamchat/staterefusal",
	"internal/teamchat/status",
	"internal/teamchat/sweep",
	"internal/teamchat/transcript",
	"internal/teamchat/tripwire",
	"internal/teamchat/unitfiles",
}

// The tasks of Plan 00270 that cut the known edges below.
const (
	taskV1 = "Plan 00270 Task 1.5: ccy-teams' and lightning's v1 reads are cut"
	// taskHelpTables is the help detector split into one table per repository.
	taskHelpTables = "Plan 00270 Task 1.2: the help detector holds one table per repository"
	// taskGuards is a fedora-desktop guard that reads teamchat's internals.
	taskGuards = "Plan 00270 Task 1.2: the checkout guard reads teamchat through its API or moves to teamchat"
	// taskPlayTest is installplay testing the play against the pinned teamchat release.
	taskPlayTest = "Plan 00270 Task 3.3: installplay tests the play against the pinned release"
)

// repoBoundaryEdges is project_repo_boundary's ratchet: the imports against the repository order
// found when the rule was written, each until the task named cuts it. A row is removed with its
// edge (the rule's test fails a row whose edge is gone) and never added.
var repoBoundaryEdges = []repoEdge{
	{from: "internal/checkoutguards", to: "internal/teamchat/host/lxc/unit", task: taskGuards},
	{from: "internal/checkoutguards", to: "internal/teamchat/v1names", task: taskGuards},
	{from: "internal/helpcheck", to: "internal/teamchat/admin", task: taskHelpTables},
	{from: "internal/helpcheck", to: "internal/teamchat/loadgen", task: taskHelpTables},
	{from: "internal/teamchat/installplay", to: "internal/teamchat/host", task: taskPlayTest},
	{from: "internal/teamchat/installplay", to: "internal/teamchat/host/lxc", task: taskPlayTest},
	{from: "internal/teamchat/installplay", to: "internal/teamchat/member/kit", task: taskPlayTest},
	{from: "internal/lightning", to: "internal/bus/pycompat", task: taskV1},
	{from: "internal/lightning", to: "internal/bus/seat", task: taskV1},
	{from: "internal/teams", to: "internal/declare", task: taskV1},
	{from: "internal/teams/board", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/board", to: "internal/bus/seat", task: taskV1},
	{from: "internal/teams/board", to: "internal/declare", task: taskV1},
	{from: "internal/teams/choose", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/chooser", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/chooser", to: "internal/declare", task: taskV1},
	{from: "internal/teams/coordinator", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/create", to: "internal/declare", task: taskV1},
	{from: "internal/teams/find", to: "internal/declare", task: taskV1},
	{from: "internal/teams/flow", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/host", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/host", to: "internal/declare", task: taskV1},
	{from: "internal/teams/hot", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/hot", to: "internal/bus/seat", task: taskV1},
	{from: "internal/teams/login", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/login", to: "internal/declare", task: taskV1},
	{from: "internal/teams/lxcadd", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/lxcadd", to: "internal/declare", task: taskV1},
	{from: "internal/teams/lxcsession", to: "internal/declare", task: taskV1},
	{from: "internal/teams/membership", to: "internal/pingbus/pyjson", task: taskV1},
	{from: "internal/teams/ops", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/ops", to: "internal/declare", task: taskV1},
	{from: "internal/teams/picker", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/picker", to: "internal/declare", task: taskV1},
	{from: "internal/teams/restart", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/roles", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/roles", to: "internal/declare", task: taskV1},
	{from: "internal/teams/seats", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/settings", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/settings", to: "internal/declare", task: taskV1},
	{from: "internal/teams/shutdown", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/teamtest", to: "internal/agentbus", task: taskV1},
	{from: "internal/teams/teamtest", to: "internal/declare", task: taskV1},
	{from: "internal/teams/winddown", to: "internal/agentbus", task: taskV1},
}

// methodRead is io.Reader's one method, which several rules look for by name.
const methodRead = "Read"

// kitModule is the module the kit group moved to (Plan 00270 Phase 2).
const kitModule = "github.com/LongTermSupport/lts-agentic-go-kit"

// kitHomes is where each kit unit lives in kitModule, so a rule naming "internal/<pkg>" still
// finds the package once this module imports it from there.
var kitHomes = map[string]string{
	"internal/clock": "clock", "internal/duration": "duration", "internal/execx": "execx",
	"internal/fsx": "fsx", "internal/ghlogin": "ghlogin", "internal/gitx": "gitx",
	"internal/hostvars": "hostvars", "internal/reexec": "reexec", "internal/shellword": "shellword",
	"internal/stdinread": "stdinread", "internal/sudo": "sudo", "internal/systemd": "systemd",
	"internal/term": "term", "internal/ttyecho": "ttyecho", "internal/ui": "ui",
	"internal/fifotest": "testkit/fifotest", "internal/leakcheck": "testkit/leakcheck",
	"internal/procend": "testkit/procend", "internal/testchild": "testkit/testchild",
	"internal/testconn": "testkit/testconn", "internal/unitsandbox": "testkit/unitsandbox",
}

// kitHome is owner's package path in kitModule, when owner is a kit unit or a package below one.
func kitHome(owner string) (string, bool) {
	for unit, home := range kitHomes {
		if owner == unit || strings.HasPrefix(owner, unit+"/") {
			return kitModule + "/" + home + owner[len(unit):], true
		}
	}
	return "", false
}

// teamchatModule is the module the teamchat group moved to (Plan 00270 Phase 3).
const teamchatModule = "github.com/LongTermSupport/lts-agentic-teamchat"

// teamchatHome is owner's package path in teamchatModule, when owner is a package of teamchat's
// published API (teamchatAPI) or one below it: the API sits at that module's root, so a rule
// naming "internal/teamchat/<pkg>" still finds the package this module imports from there.
func teamchatHome(owner string) (string, bool) {
	for _, unit := range teamchatAPI {
		if owner == unit || strings.HasPrefix(owner, unit+"/") {
			return teamchatModule + "/" + strings.TrimPrefix(owner, "internal/teamchat/"), true
		}
	}
	return "", false
}

// movedHome is owner's package path in the module its group moved to, kit's or teamchat's.
func movedHome(owner string) (string, bool) {
	if home, ok := kitHome(owner); ok {
		return home, true
	}
	return teamchatHome(owner)
}

// basePkgPath is the package path without a test variant's bracket or _test suffix.
func basePkgPath(pkgPath string) string {
	path := pkgPath
	if i := strings.IndexByte(path, ' '); i >= 0 {
		path = path[:i]
	}
	return strings.TrimSuffix(path, "_test")
}

// ownedBy is whether the package path (the test variants of it included) is owner, matched
// as a path suffix on a whole element so the fixtures and the real module share the table, or
// is owner's home in the kit or teamchat module.
func ownedBy(pkgPath, owner string) bool {
	path := basePkgPath(pkgPath)
	if path == owner || strings.HasSuffix(path, "/"+owner) {
		return true
	}
	home, ok := movedHome(owner)
	return ok && path == home
}

// ownedByTree is whether the package path is owner or a package below it.
func ownedByTree(pkgPath, owner string) bool {
	path := basePkgPath(pkgPath)
	if ownedBy(path, owner) || strings.HasPrefix(path, owner+"/") || strings.Contains(path, "/"+owner+"/") {
		return true
	}
	home, ok := movedHome(owner)
	return ok && strings.HasPrefix(path, home+"/")
}

// ownedByAny is whether the package path is any of the owners.
func ownedByAny(pkgPath string, owners []string) bool {
	return slices.ContainsFunc(owners, func(o string) bool { return ownedBy(pkgPath, o) })
}

// funcName is the name an allowance row uses for a declaration: "func" or "Type.method",
// and "" for a package-level declaration that is not a function.
func funcName(decl ast.Decl) string {
	fd, ok := decl.(*ast.FuncDecl)
	if !ok {
		return ""
	}
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	recv := fd.Recv.List[0].Type
	if star, isStar := recv.(*ast.StarExpr); isStar {
		recv = star.X
	}
	if idx, isIdx := recv.(*ast.IndexExpr); isIdx {
		recv = idx.X
	}
	if id, isIdent := recv.(*ast.Ident); isIdent {
		return id.Name + "." + fd.Name.Name
	}
	return fd.Name.Name
}

// isTestFile is whether the file is a _test.go file.
func isTestFile(pass *analysis.Pass, f *ast.File) bool {
	return strings.HasSuffix(filepath.Base(pass.Fset.Position(f.Pos()).Filename), "_test.go")
}

// calledFunc is the function a call expression calls, or nil for a conversion, a builtin or
// a call through a value.
func calledFunc(pass *analysis.Pass, call *ast.CallExpr) *types.Func {
	var id *ast.Ident
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		id = fn.Sel
	case *ast.Ident:
		id = fn
	default:
		return nil
	}
	f, ok := pass.TypesInfo.Uses[id].(*types.Func)
	if !ok {
		return nil
	}
	return f
}

// isPkgFunc is whether f is the package-level function pkgPath.name (not a method).
func isPkgFunc(f *types.Func, pkgPath, name string) bool {
	if f == nil || f.Pkg() == nil || f.Pkg().Path() != pkgPath || f.Name() != name {
		return false
	}
	sig, ok := f.Type().(*types.Signature)
	return ok && sig.Recv() == nil
}
