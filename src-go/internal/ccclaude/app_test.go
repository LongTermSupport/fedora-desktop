package ccclaude

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/compactwindow"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

type world struct {
	fake   *execx.Fake
	stderr bytes.Buffer
	env    map[string]string
	dir    string   // the project's directory
	tty    bool     // stdin and stdout are terminals
	trust  []string // Claude Code's config files, where folder trust is recorded
}

// newWorld is a run with an empty environment and no terminal, in a project with no Claude
// settings and no supervisor.
func newWorld(t *testing.T) *world {
	t.Helper()
	return &world{fake: &execx.Fake{}, env: map[string]string{}, dir: t.TempDir()}
}

func (w *world) run(args ...string) term.ExitCode {
	app := App{
		Execer:      w.fake,
		Stderr:      &w.stderr,
		Getenv:      func(k string) string { return w.env[k] },
		Dir:         w.dir,
		Interactive: func() bool { return w.tty },
		Runner:      w.fake,
		TrustFiles:  w.trust,
	}
	return app.Run(args)
}

// settings writes the project's Claude settings file rel.
func (w *world) settings(t *testing.T, rel, text string) {
	t.Helper()
	path := filepath.Join(w.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (w *world) only(t *testing.T) execx.Cmd {
	t.Helper()
	execs := w.fake.Execs()
	if len(execs) != 1 {
		t.Fatalf("want one exec, got %d: %v", len(execs), execs)
	}
	return execs[0]
}

// defaultWindow is the window line of a project with no setting.
const defaultWindow = "Auto-compact window: 600000 tokens, the ccy default (set autoCompactWindow in .claude/settings.json to change it)\n"

// C1.
func TestExecsClaudeWithEveryArgument(t *testing.T) {
	w := newWorld(t)
	if code := w.run("--resume", "abc", "--", "-x"); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.stderr.String())
	}
	c := w.only(t)
	if c.Name != "claude" || !slices.Equal(c.Args, []string{"--resume", "abc", "--", "-x"}) {
		t.Errorf("exec'd %q", c.Line())
	}
	if w.stderr.String() != defaultWindow {
		t.Errorf("stderr %q", w.stderr.String())
	}
}

// C2: each default is set when its variable is unset or empty, all of them in one exec, after
// C8's window.
func TestUnsetVariablesGetTheirDefaults(t *testing.T) {
	for _, set := range []bool{false, true} {
		w := newWorld(t)
		if set {
			for _, d := range Defaults {
				w.env[d.Name] = ""
			}
			w.env[compactwindow.Var] = ""
		}
		w.run()
		c := w.only(t)
		want := []string{compactwindow.Entry(compactwindow.Default)}
		for _, d := range Defaults {
			want = append(want, d.Name+"="+d.Value)
		}
		if !slices.Equal(c.Env, want) {
			t.Errorf("empty set=%v: env %v, want %v", set, c.Env, want)
		}
	}
}

// C2: the default ccy and cc share beside the window.
func TestTheDefaultIsMouseClicks(t *testing.T) {
	want := []Default{{MouseClicksVar, "1"}}
	if !slices.Equal(Defaults, want) {
		t.Errorf("Defaults %v, want %v", Defaults, want)
	}
}

// C3.
func TestAValueAlreadySetIsKept(t *testing.T) {
	for _, name := range []string{MouseClicksVar, compactwindow.Var} {
		w := newWorld(t)
		w.env[name] = "owner-value"
		w.run()
		for _, e := range w.only(t).Env {
			if strings.HasPrefix(e, name+"=") && e != name+"=owner-value" {
				t.Errorf("%s set by the owner, but cc-claude passed %s", name, e)
			}
		}
	}
}

// C8 (lts-agentic-ccy issue 119): the project's autoCompactWindow is not overridden; without it
// the ccy default is exported; the owner's export wins over both. The line says which.
func TestTheWindowFollowsTheProject(t *testing.T) {
	const shared, local = ".claude/settings.json", ".claude/settings.local.json"
	cases := []struct {
		name     string
		env      string
		settings map[string]string
		entry    string
		line     string
	}{
		{"no setting", "", nil, compactwindow.Entry("600000"), defaultWindow},
		{
			"project", "",
			map[string]string{shared: `{"autoCompactWindow": 480000}`},
			"",
			"Auto-compact window: 480000 tokens, the project's autoCompactWindow in .claude/settings.json\n",
		},
		{
			"local project", "",
			map[string]string{shared: `{"autoCompactWindow": 480000}`, local: `{"autoCompactWindow": 300000}`},
			"",
			"Auto-compact window: 300000 tokens, the project's autoCompactWindow in .claude/settings.local.json\n",
		},
		{
			"export", "500000",
			map[string]string{shared: `{"autoCompactWindow": 480000}`},
			compactwindow.Entry("500000"),
			"Auto-compact window: 500000 tokens, from CLAUDE_CODE_AUTO_COMPACT_WINDOW exported where this was launched\n",
		},
	}
	for _, c := range cases {
		w := newWorld(t)
		if c.env != "" {
			w.env[compactwindow.Var] = c.env
		}
		for rel, text := range c.settings {
			w.settings(t, rel, text)
		}
		if code := w.run(); code != term.ExitOK {
			t.Fatalf("%s: exit %d, stderr %q", c.name, code, w.stderr.String())
		}
		got := ""
		for _, e := range w.only(t).Env {
			if strings.HasPrefix(e, compactwindow.Var+"=") {
				got = e
			}
		}
		if got != c.entry || w.stderr.String() != c.line {
			t.Errorf("%s: passed %q, stderr %q; want %q, %q", c.name, got, w.stderr.String(), c.entry, c.line)
		}
	}
}

// C8: settings that cannot be read stop the session, naming the file; claude is not started.
func TestBrokenSettingsStopTheSession(t *testing.T) {
	w := newWorld(t)
	w.settings(t, ".claude/settings.json", `{"autoCompactWindow": `)
	if code := w.run(); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if len(w.fake.Execs()) != 0 || !strings.Contains(w.stderr.String(), "cc-claude: ") || !strings.Contains(w.stderr.String(), ".claude/settings.json") {
		t.Errorf("execs %v, stderr %q", w.fake.Execs(), w.stderr.String())
	}
}

// C8: a print run's stderr is its caller's (_wsi-claude-process keeps it as a failure's reason),
// so it gets the window but no line.
func TestAPrintRunHasNoWindowLine(t *testing.T) {
	for _, flag := range []string{"-p", "--print"} {
		w := newWorld(t)
		w.run(flag, "--model", "x")
		if w.stderr.Len() != 0 || !slices.Contains(w.only(t).Env, compactwindow.Entry("600000")) {
			t.Errorf("%s: stderr %q env %v", flag, w.stderr.String(), w.only(t).Env)
		}
	}
}

// C4.
func TestClaudeMissingFails(t *testing.T) {
	w := newWorld(t)
	w.fake.ExecError(&execx.NotInstalledError{Name: "claude"})
	if code := w.run(); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(w.stderr.String(), "cc-claude: claude is not installed") {
		t.Errorf("stderr %q", w.stderr.String())
	}
}

// C4.
func TestExecFailingOtherwiseFails(t *testing.T) {
	w := newWorld(t)
	w.fake.ExecError(errors.New("exec claude: permission denied"))
	if code := w.run(); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(w.stderr.String(), "cc-claude: cannot start claude: exec claude: permission denied") {
		t.Errorf("stderr %q", w.stderr.String())
	}
}

func launcherText(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := fs.ReadFile(os.DirFS(root), "files/var/local/claude-yolo/claude-yolo")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// C5: ccy passes the same defaults into its container, so cc and ccy sessions behave alike.
// The bash launcher holds its copies in the podman argv; this pins the two together. The window
// is decided for both by compactwindow: the launcher asks the front (--compact-window) and
// passes only what it gives.
func TestDefaultsAreTheCcyLaunchersDefaults(t *testing.T) {
	raw := launcherText(t)
	for _, d := range Defaults {
		line := regexp.MustCompile(`-e "` + d.Name + `=\$\{` + d.Name + `:-([^}]+)\}"`)
		found := line.FindAllStringSubmatch(raw, -1)
		if len(found) != 1 {
			t.Errorf("the ccy launcher has %d %s defaults, want 1", len(found), d.Name)
			continue
		}
		if found[0][1] != d.Value {
			t.Errorf("ccy defaults %s to %s, cc-claude to %s", d.Name, found[0][1], d.Value)
		}
	}
	if !strings.Contains(raw, `--compact-window "$PWD"`) || !strings.Contains(raw, `${ccy_window:+-e "$ccy_window"}`) {
		t.Error("the ccy launcher does not ask the front for the window and pass only what it gives")
	}
}

// C6: the ccy launcher always sets the even-more-dangerous bypass variable, because the
// container is the isolation boundary; host cc has no such boundary and never sets it.
func TestYoloVariableIsCcyOnly(t *testing.T) {
	const yoloVar = "CLAUDE_CODE_EVEN_MORE_DANGEROUSLY_SKIP_PERMISSIONS"
	if !strings.Contains(launcherText(t), `-e "`+yoloVar+`=1"`) {
		t.Errorf("the ccy launcher does not pass -e %s=1 to the container", yoloVar)
	}
	w := newWorld(t)
	w.run("--print")
	for _, e := range w.only(t).Env {
		if strings.HasPrefix(e, yoloVar) {
			t.Errorf("cc-claude sets %s: %s", yoloVar, e)
		}
	}
}

// C7 (Task 5.1 H5): a first argument -- is the wrapper form teamchat run needs, which finds
// claude by an argument named claude: -- must be followed by claude, and the arguments after
// that claude go to claude, with C2's defaults as in C1.
func TestTheWrapperFormExecsClaudeWithTheRest(t *testing.T) {
	w := newWorld(t)
	if code := w.run("--", "claude", "--resume", "abc", "--", "-x"); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.stderr.String())
	}
	c := w.only(t)
	if c.Name != "claude" || !slices.Equal(c.Args, []string{"--resume", "abc", "--", "-x"}) {
		t.Errorf("exec'd %q", c.Line())
	}
	if len(c.Env) != len(Defaults)+1 || w.stderr.String() != defaultWindow {
		t.Errorf("env %q, stderr %q", c.Env, w.stderr.String())
	}
}

// C7: a first -- followed by anything but claude is not the wrapper form: every argument goes to
// claude unchanged, as in C1, so `cc -- <prompt>` still reaches claude as `claude -- <prompt>`.
func TestAFirstSeparatorWithoutClaudeGoesToClaudeUnchanged(t *testing.T) {
	for _, args := range [][]string{{"--"}, {"--", "fix the build"}, {"--", "--model"}, {"--", "/usr/bin/claude"}, {"--", "claudex"}, {"--", "--", "claude"}} {
		w := newWorld(t)
		if code := w.run(args...); code != term.ExitOK {
			t.Errorf("%q: exit %d, stderr %q", args, code, w.stderr.String())
			continue
		}
		c := w.only(t)
		if c.Name != "claude" || !slices.Equal(c.Args, args) || w.stderr.String() != defaultWindow {
			t.Errorf("%q: exec'd %q, stderr %q", args, c.Line(), w.stderr.String())
		}
	}
}

// C14: trust is read from the config file beside the home directory, and also from the one in
// CLAUDE_CONFIG_DIR when that is set.
func TestTrustFilesAreHomeAndTheConfigDir(t *testing.T) {
	env := map[string]string{"HOME": "/home/u"}
	getenv := func(k string) string { return env[k] }
	if got, want := trustFiles(getenv), []string{"/home/u/" + claudeJSON}; !slices.Equal(got, want) {
		t.Errorf("no config dir: got %q, want %q", got, want)
	}
	env["CLAUDE_CONFIG_DIR"] = "/cfg"
	if got, want := trustFiles(getenv), []string{"/home/u/" + claudeJSON, "/cfg/" + claudeJSON}; !slices.Equal(got, want) {
		t.Errorf("config dir set: got %q, want %q", got, want)
	}
}

// NewApp is a run in the working directory, with the trust files of the real environment and no
// terminal when the test's stdin is not one.
func TestNewAppRunsInTheWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	app := NewApp()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if app.Dir != wd {
		t.Errorf("Dir %q, want %q", app.Dir, wd)
	}
	if want := []string{filepath.Join(dir, claudeJSON)}; !slices.Equal(app.TrustFiles, want) {
		t.Errorf("TrustFiles %q, want %q", app.TrustFiles, want)
	}
	if app.Execer == nil || app.Runner == nil || app.Stderr != os.Stderr || app.Getenv == nil {
		t.Errorf("a real seam is missing: %+v", app)
	}
	if app.Interactive() != (term.FileIsTerminal(os.Stdin) && term.FileIsTerminal(os.Stdout)) {
		t.Error("Interactive does not ask stdin and stdout")
	}
}
