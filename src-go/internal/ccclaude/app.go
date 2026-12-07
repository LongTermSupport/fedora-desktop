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
//   - C2. Each of Defaults unset or empty is set to its value: CLAUDE_CODE_AUTO_COMPACT_WINDOW
//     to DefaultWindow, so Claude Code compacts at that many tokens and not near the whole
//     window of a 1M-context model, and CLAUDE_CODE_DISABLE_MOUSE_CLICKS to 1, so a click in
//     the terminal never answers a prompt or picks a menu item.
//   - C3. A value already set is kept, as ccy keeps it: the owner's override wins.
//   - C4. claude not on PATH: `claude is not installed`, exit 1. Any other failure to exec:
//     exit 1, naming the error. Never a silent no-op.
//   - C5. Each of Defaults is the default the ccy launcher passes into its container.
//   - C7. The wrapper form `cc-claude -- claude <args>` (Plan 00209 Task 5.1 H5), which
//     `teamchat run --claude` needs to find claude by name: a first `--` followed by `claude`
//     is dropped with that `claude`, and the arguments after them go to claude as in C1. A
//     first `--` followed by anything else is not the wrapper form and goes to claude
//     unchanged (C1), so `cc -- <prompt>` reaches claude as `claude -- <prompt>`; only a
//     prompt that is the one word `claude` cannot be given that way.
//   - C8. An interactive session (stdin and stdout both terminals) runs under the checkout's
//     supervisor, armed, as a ccy session does (issue lts-agentic-ccy#120): the working
//     directory's SupervisorLauncher (the hooks daemon's, which picks a Python 3.11+) as
//     `<launcher> --arm -- claude <args>` when it is an executable file, else its
//     SupervisorScript as `python3 <script> --arm -- claude <args>`. Armed, it types /compact
//     when the daemon's context sidecar goes red, and it guards ctrl+z. stderr says it is on
//     and names the opt-out. A working directory that cannot be read is exit 1.
//   - C9. NoSupervisorVar=1 (ccy's own opt-out) runs claude unwrapped, and stderr says so.
//   - C10. A checkout that ships no supervisor runs claude unwrapped, and stderr names the
//     missing launcher: no automatic compaction, ctrl+z unguarded.
//   - C11. A claude whose stdin or stdout is not a terminal (run.bash captures one) is never
//     wrapped, and nothing is written: the supervisor's pseudo-terminal would sit between
//     claude and the capture.
//   - C12. C8's command, run for real with the supervisor this repository ships, types
//     /compact into claude when the daemon's context sidecar for its session goes red.
//
// stdout is claude's; cc-claude writes only the supervisor line and errors, to stderr.
package ccclaude

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const (
	tool = "cc-claude"
	play = "playbooks/imports/play-claude-yolo.yml"
	// WindowVar is Claude Code's auto-compact window: the context size it compacts at.
	WindowVar = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"
	// DefaultWindow is that size in tokens, ccy's (claude-yolo, Plan 00133).
	DefaultWindow = "600000"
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
)

// Default is one variable cc-claude sets when the environment leaves it unset or empty.
type Default struct {
	Name  string
	Value string
}

// Defaults are the variables ccy passes its container, in the order cc-claude sets them.
var Defaults = []Default{{WindowVar, DefaultWindow}, {MouseClicksVar, "1"}}

// App is one run. Every field is a seam a test replaces.
type App struct {
	Execer      execx.Execer
	Stderr      io.Writer
	Getenv      func(string) string
	Interactive func() bool // stdin and stdout are both terminals
	Getwd       func() (string, error)

	out term.Printer
}

// NewApp is a run of the real process.
func NewApp() *App {
	return &App{
		Execer: execx.OS{}, Stderr: os.Stderr, Getenv: os.Getenv, Getwd: os.Getwd,
		Interactive: func() bool { return term.FileIsTerminal(os.Stdin) && term.FileIsTerminal(os.Stdout) },
	}
}

// Run execs claude, or the supervisor around it; it returns only when that failed, or under a
// fake.
func (a *App) Run(args []string) term.ExitCode {
	if len(args) > 1 && args[0] == wrapperSeparator && args[1] == "claude" {
		args = args[2:]
	}
	cmd := execx.Cmd{Name: "claude", Args: args}
	for _, d := range Defaults {
		if a.Getenv(d.Name) == "" {
			cmd.Env = append(cmd.Env, d.Name+"="+d.Value)
		}
	}
	if a.Interactive() {
		wrapper, err := a.supervisor()
		if err != nil {
			a.out.Print(a.Stderr, fmt.Sprintf("%s: cannot find this session's supervisor: %v\n", tool, err))
			return term.ExitFailure
		}
		if len(wrapper) > 0 {
			cmd.Name, cmd.Args = wrapper[0], slices.Concat(wrapper[1:], []string{"claude"}, args)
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

// supervisor is the wrapper the session runs under, ending in its "--" (C8), or none (C9, C10);
// each case says itself on stderr.
func (a *App) supervisor() ([]string, error) {
	if a.Getenv(NoSupervisorVar) == "1" {
		a.out.Print(a.Stderr, "Supervisor: off ("+NoSupervisorVar+"=1): nothing compacts this session on the hooks daemon's signal, and ctrl+z is unguarded.\n")
		return nil, nil
	}
	dir, err := a.Getwd()
	if err != nil {
		return nil, fmt.Errorf("read the working directory: %w", err)
	}
	launcher := filepath.Join(dir, SupervisorLauncher)
	script := filepath.Join(dir, SupervisorScript)
	var wrapper []string
	switch {
	case isExecutable(launcher):
		wrapper = []string{launcher, "--arm", "--"}
	case isRegular(script):
		wrapper = []string{"python3", script, "--arm", "--"}
	default:
		a.out.Print(a.Stderr, "Supervisor: not present at "+launcher+": nothing compacts this session on the hooks daemon's signal, and ctrl+z is unguarded.\n"+
			"  Install the hooks daemon in this checkout to get it.\n")
		return nil, nil
	}
	a.out.Print(a.Stderr, "Supervisor: on, armed (compacts on the hooks daemon's signal; ctrl+z guarded). "+NoSupervisorVar+"=1 runs without it.\n")
	return wrapper, nil
}

func isRegular(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
