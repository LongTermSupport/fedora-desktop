// Package ccclaude is cc-claude: the claude that host cc starts, on both of its launch paths
// (plain, and after `pingbus seat exec` or `teamchat run` for --teams and --bus). It gives the
// session the environment and the supervisor a ccy session gets, then becomes the supervisor,
// or claude, in the same process (no fork), as ccy-start-claude does in the container.
//
// What it does, numbered as its tests are:
//
//   - C1. Every argument goes to claude unchanged (but C7's first `--`); cc-claude has no
//     options of its own. claude
//     replaces cc-claude (no fork), found on PATH.
//   - C2. Each of Defaults unset or empty is set to its value: CLAUDE_CODE_DISABLE_MOUSE_CLICKS
//     to 1, so a click in the terminal never answers a prompt or picks a menu item.
//   - C3. A value already set is kept, as ccy keeps it: the owner's override wins.
//   - C4. claude not on PATH: `claude is not installed`, exit 1. Any other failure to exec:
//     exit 1, naming the error. Never a silent no-op.
//   - C5. Each of Defaults is the default the ccy launcher passes into its container, and the
//     launcher asks compactwindow (through its front) for the window, as C8 does.
//   - C7. The wrapper form `cc-claude -- claude <args>` (Plan 00209 Task 5.1 H5), which
//     `teamchat run --claude` needs to find claude by name: a first `--` followed by `claude`
//     is dropped with that `claude`, and the arguments after them go to claude as in C1. A
//     first `--` followed by anything else is not the wrapper form and goes to claude
//     unchanged (C1), so `cc -- <prompt>` reaches claude as `claude -- <prompt>`; only a
//     prompt that is the one word `claude` cannot be given that way.
//   - C8. The auto-compact window is compactwindow's decision for the project in Dir (the
//     directory cc starts the session in; lts-agentic-ccy issue 119): the owner's export, else
//     the project's own autoCompactWindow (nothing exported), else the ccy default, exported. Its
//     line goes to stderr, except for a print run (-p, --print), whose stderr is its caller's.
//     Settings that cannot be read are exit 1, naming the file, and claude is not started.
//   - C9. An interactive session (stdin and stdout both terminals) runs under the checkout's
//     supervisor, armed, as a ccy session does (issue lts-agentic-ccy#120): Dir's
//     SupervisorLauncher (the hooks daemon's, which picks a Python 3.11+) as
//     `<launcher> --arm -- claude <args>` when it is an executable file, else its
//     SupervisorScript as `python3 <script> --arm -- claude <args>`. Armed, it types /compact
//     when the daemon's context sidecar goes red, and it guards ctrl+z. stderr says it is on
//     and names the opt-out. ProjectDirVar is set to Dir for it, so a cc started from inside
//     another session watches this checkout's sidecars, not that session's. A supervisor file
//     that cannot be looked at (not merely absent) is exit 1, naming it, and nothing is
//     started. It is always armed: the host does not read the project's ccy.env (a project
//     file must not run code on the host), so cc cannot learn a project's --dry-run choice,
//     and the owner's directive for issue #120 is that compaction works on every session.
//     The --teams paths reach it with the terminal too: `pingbus seat exec` execs cc-claude in
//     its own process, and `teamchat run`'s keeper starts it with the terminal's streams.
//   - C10. NoSupervisorVar=1 (ccy's own opt-out) runs claude unwrapped, and stderr says so.
//   - C11. A checkout that ships no supervisor runs claude unwrapped, and stderr names the
//     missing launcher: no automatic compaction, ctrl+z unguarded.
//   - C12. A claude whose stdin or stdout is not a terminal (run.bash captures one) is never
//     wrapped, and no supervisor line is written: the supervisor's pseudo-terminal would sit
//     between claude and the capture.
//   - C13. C9's command, run for real with the supervisor this repository ships, types
//     /compact into claude when the daemon's context sidecar for its session goes red; the
//     session id is found, as for a real claude, only in a child of claude.
//   - C14. The supervisor is the checkout's own code, run on the host before claude's trust
//     prompt, so it runs only in a folder Claude Code has been told to trust: one TrustFiles
//     records (`projects.<dir>.hasTrustDialogAccepted`) for Dir or a folder above it. An
//     untrusted checkout runs claude unwrapped, and stderr says why and to start cc again once
//     the prompt is accepted. A TrustFiles file that is absent records nothing; one that
//     cannot be read or parsed is exit 1, naming it.
//   - C15. The supervisor script is parsed (`python3 -c ast.parse`) before it runs, as ccy does;
//     one that does not parse is exit 1, naming it and the opt-out, and nothing is started.
//
// stdout is claude's; cc-claude writes the window and supervisor lines and errors, to stderr.
package ccclaude

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutpin"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/compactwindow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const (
	tool = "cc-claude"
	play = "playbooks/imports/play-claude-yolo.yml"
	// MouseClicksVar turns off Claude Code's mouse-click answers to prompts and menus.
	MouseClicksVar = "CLAUDE_CODE_DISABLE_MOUSE_CLICKS"
	// wrapperSeparator opens C7's wrapper form.
	wrapperSeparator = "--"
	// SupervisorLauncher is where a checkout ships the hooks daemon's supervisor launcher.
	SupervisorLauncher = ".claude/ccy/claude-supervise"
	// SupervisorScript is the supervisor itself, beside the launcher.
	SupervisorScript = ".claude/ccy/claude-supervise.py"
	// NoSupervisorVar set to 1 runs claude without the supervisor, for cc as for ccy.
	NoSupervisorVar = "CCY_NO_SUPERVISOR"
	// ProjectDirVar is the project the supervisor watches the sidecars of.
	ProjectDirVar = "CLAUDE_PROJECT_DIR"
	// claudeJSON is Claude Code's own config file, which records the folders it trusts.
	claudeJSON = ".claude.json"
)

// Default is one variable cc-claude sets when the environment leaves it unset or empty.
type Default struct {
	Name  string
	Value string
}

// Defaults are the variables ccy passes its container, in the order cc-claude sets them.
var Defaults = []Default{{MouseClicksVar, "1"}}

// App is one run. Every field is a seam a test replaces.
type App struct {
	Execer      execx.Execer
	Stderr      io.Writer
	Getenv      func(string) string
	Dir         string       // the project's directory: its Claude settings (C8), its supervisor (C9)
	Interactive func() bool  // stdin and stdout are both terminals
	Runner      execx.Runner // the supervisor's parse probe (C15)
	TrustFiles  []string     // Claude Code's config files, where folder trust is recorded (C14)

	out term.Printer
}

// NewApp is a run of the real process, in its working directory.
func NewApp() *App {
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	return &App{
		Execer: execx.OS{}, Stderr: os.Stderr, Getenv: os.Getenv, Dir: dir,
		Interactive: func() bool { return term.FileIsTerminal(os.Stdin) && term.FileIsTerminal(os.Stdout) },
		Runner:      execx.OS{},
		TrustFiles:  trustFiles(os.Getenv),
	}
}

// trustFiles are the places Claude Code keeps its config file: beside the home directory, and
// in CLAUDE_CONFIG_DIR when that is set. Which one a given Claude Code reads with the variable
// set is not settled here, so trust recorded in either counts (each is Claude Code's own).
func trustFiles(getenv func(string) string) []string {
	files := []string{filepath.Join(getenv("HOME"), claudeJSON)}
	if dir := getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		files = append(files, filepath.Join(dir, claudeJSON))
	}
	return files
}

// Run execs claude, or the supervisor around it; it returns only when that failed, or under a
// fake.
func (a *App) Run(args []string) term.ExitCode {
	if len(args) > 1 && args[0] == wrapperSeparator && args[1] == "claude" {
		args = args[2:]
	}
	window, err := compactwindow.Decide(a.Getenv, func(rel string) ([]byte, bool, error) {
		return checkoutpin.ReadFile(a.Dir, rel)
	})
	if err != nil {
		a.out.Print(a.Stderr, fmt.Sprintf("%s: %v\n", tool, err))
		return term.ExitFailure
	}
	if !printRun(args) {
		a.out.Print(a.Stderr, window.Describe()+"\n")
	}
	cmd := execx.Cmd{Name: "claude", Args: args, Env: window.Env()}
	for _, d := range Defaults {
		if a.Getenv(d.Name) == "" {
			cmd.Env = append(cmd.Env, d.Name+"="+d.Value)
		}
	}
	if a.Interactive() {
		wrapper, err := a.supervisor()
		if err != nil {
			a.out.Print(a.Stderr, fmt.Sprintf("%s: %v\n  %s=1 runs without the supervisor.\n", tool, err, NoSupervisorVar))
			return term.ExitFailure
		}
		if len(wrapper) > 0 {
			cmd.Name, cmd.Args = wrapper[0], slices.Concat(wrapper[1:], []string{"claude"}, args)
			cmd.Env = append(cmd.Env, ProjectDirVar+"="+a.Dir)
		}
	}
	if err := a.Execer.Exec(cmd); err != nil {
		if execx.IsNotInstalled(err) {
			a.out.Print(a.Stderr, fmt.Sprintf("%s: claude is not installed on this host, so cc cannot start a session (install Claude Code, then run cc again; %s installs cc)\n", tool, play))
		} else {
			a.out.Print(a.Stderr, fmt.Sprintf("%s: cannot start claude: %v\n", tool, err))
		}
		return term.ExitFailure
	}
	return term.ExitOK
}

// printRun is a run of claude's print mode, which answers and exits with no session.
func printRun(args []string) bool {
	return slices.Contains(args, "-p") || slices.Contains(args, "--print")
}

// unguarded ends each line that starts a session without the supervisor.
const unguarded = ": nothing compacts this session on the hooks daemon's signal, and ctrl+z is unguarded.\n"

// supervisor is the wrapper the session runs under, ending in its "--" (C9), or none (C10,
// C11, C14); each case says itself on stderr. A file that cannot be looked at or read is an
// error, never taken for one that is not there.
func (a *App) supervisor() ([]string, error) {
	if a.Getenv(NoSupervisorVar) == "1" {
		a.out.Print(a.Stderr, "Supervisor: off ("+NoSupervisorVar+"=1)"+unguarded)
		return nil, nil
	}
	launcher := filepath.Join(a.Dir, SupervisorLauncher)
	script := filepath.Join(a.Dir, SupervisorScript)
	launcherMode, launcherThere, err := fileMode(launcher)
	if err != nil {
		return nil, err
	}
	scriptMode, scriptThere, err := fileMode(script)
	if err != nil {
		return nil, err
	}
	var wrapper []string
	switch {
	case launcherThere && launcherMode.IsRegular() && launcherMode.Perm()&0o111 != 0:
		wrapper = []string{launcher, "--arm", "--"}
	case scriptThere && scriptMode.IsRegular():
		wrapper = []string{"python3", script, "--arm", "--"}
	default:
		a.out.Print(a.Stderr, "Supervisor: not present at "+launcher+unguarded+"  Install the hooks daemon in this checkout to get it.\n")
		return nil, nil
	}
	trusted, err := a.trusted()
	if err != nil {
		return nil, err
	}
	if !trusted {
		a.out.Print(a.Stderr, "Supervisor: not run: Claude Code has not been told to trust "+a.Dir+
			", and the supervisor is that checkout's own code"+unguarded+
			"  Accept claude's trust prompt for this folder, then start cc again.\n")
		return nil, nil
	}
	if scriptThere {
		if err := a.parses(script); err != nil {
			return nil, err
		}
	}
	a.out.Print(a.Stderr, "Supervisor: on, armed (compacts on the hooks daemon's signal; ctrl+z guarded). "+NoSupervisorVar+"=1 runs without it.\n")
	return wrapper, nil
}

// parses is C15: the supervisor script parsed, as ccy-start-claude probes it.
func (a *App) parses(script string) error {
	out, err := execx.Combined(context.Background(), a.Runner, execx.Cmd{
		Name: "python3",
		Args: []string{"-c", "import ast,sys; ast.parse(open(sys.argv[1]).read(), sys.argv[1])", script},
	})
	if err != nil {
		return fmt.Errorf("the supervisor at %s does not parse: %w\n%s", script, err, strings.TrimRight(out, "\n"))
	}
	return nil
}

// trustRecord is what C14 reads of Claude Code's config file.
type trustRecord struct {
	Projects map[string]struct {
		Trusted bool `json:"hasTrustDialogAccepted"`
	} `json:"projects"`
}

// trusted is C14: whether a TrustFiles file records trust in Dir or a folder above it.
func (a *App) trusted() (bool, error) {
	dir := filepath.Clean(a.Dir)
	for _, file := range a.TrustFiles {
		raw, err := os.ReadFile(filepath.Clean(file))
		if fsx.Absent(err) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("read Claude Code's trust record %s: %w", file, err)
		}
		var record trustRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			return false, fmt.Errorf("read Claude Code's trust record %s: %w", file, err)
		}
		for p := dir; ; p = filepath.Dir(p) {
			if record.Projects[p].Trusted {
				return true, nil
			}
			if p == filepath.Dir(p) {
				break
			}
		}
	}
	return false, nil
}

// fileMode is path's mode and whether anything is there (a zero mode reads as a regular file,
// so the second result, not the mode, says a file is absent).
func fileMode(path string) (os.FileMode, bool, error) {
	info, err := os.Stat(path)
	switch {
	case err == nil:
		return info.Mode(), true, nil
	case fsx.Absent(err):
		return 0, false, nil
	default:
		return 0, false, fmt.Errorf("look at %s: %w", path, err)
	}
}
