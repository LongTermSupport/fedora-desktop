// Package ftpcamera is ftp-camera, the camera FTP session tool: it runs vsftpd for a Sony
// camera's uploads, sorts them by EXIF date into the photo library layout (in one pass at the
// end, or as each one arrives), ships the sorted tree to an rclone remote, and prunes RAW files
// whose JPG was deleted. The specification is CLAUDE/Plan/00192-.../SPEC-ftp-camera.md; the
// expectation numbers (E1...) and departures from the bash (B1...) the comments cite are its.
package ftpcamera

import (
	"context"
	"crypto/rand"
	_ "embed" // usage.txt is embedded verbatim
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/rclonerc"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
	"github.com/LongTermSupport/lts-agentic-go-kit/systemd"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-go-kit/ttyecho"
	"github.com/LongTermSupport/lts-agentic-go-kit/ui"
)

//go:embed usage.txt
var usageText string

// The programs and words more than one file names.
const (
	nmcliBin    = "nmcli"
	findmntBin  = "findmnt"
	exiftoolBin = "exiftool"
	firewallCmd = "firewall-cmd"
	exifShort   = "-s3"
	nmShow      = "show"
	nmConn      = "connection"
	extARW      = "arw"
	extJPG      = "jpg"
	extJPEG     = "jpeg"
)

// exitUsage is a command line that cannot be run (E2-E6): the bash's 2, kept.
const exitUsage term.ExitCode = 2

// Env is everything a run touches outside its own memory; every field is a seam a test fills.
type Env struct {
	Runner execx.Runner
	Execer execx.Execer
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	// LookPath finds a program on PATH (exec.LookPath).
	LookPath func(string) (string, error)
	Now      func() time.Time
	// Sleep waits d or until ctx ends, whichever is first; it returns ctx's error then.
	Sleep func(ctx context.Context, d time.Duration) error
	// Self is this program's path, re-run under systemd-inhibit (E9).
	Self string
	// PID is this process's id: the log followers end with it (tail --pid).
	PID int
	// Proc is /proc, where the rclone mount processes are found (E25).
	Proc fs.FS
	// IsTerminal reports whether a stream is a terminal (colour, E10; the prune prompt, E39).
	IsTerminal func(any) bool
	// OpenTTY opens the controlling terminal, where sudo asks for a password.
	OpenTTY    func() (io.ReadCloser, error)
	ConfigPath string
	// Echo holds the terminal's echo off for the run, so keys typed between two screens are not
	// echoed over the next (ttyecho); nil holds nothing. NewEnv runs Runner and Execer under it.
	Echo *ttyecho.Hold
	// Random is the cryptographically secure source a new hotspot password is drawn from (E67).
	Random io.Reader
	// Clock times the wait for a piped answer on Stdin (ui.Lines); nil is the real clock.
	Clock stdinread.Clock
}

// NewEnv is the production environment on the process's own streams.
func NewEnv() Env {
	self, err := os.Executable()
	if err != nil {
		self = os.Args[0]
	}
	echo := ttyecho.New(os.Stdin)
	return Env{
		Echo:       echo,
		Runner:     echo.Runner(execx.OS{}),
		Execer:     echo.Execer(execx.OS{}),
		Stdin:      os.Stdin,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Getenv:     os.Getenv,
		LookPath:   exec.LookPath,
		Now:        time.Now,
		Sleep:      sleepContext,
		Self:       self,
		PID:        os.Getpid(),
		Proc:       os.DirFS("/proc"),
		IsTerminal: term.FileIsTerminal,
		OpenTTY:    openTTY,
		ConfigPath: DefaultConfigPath,
		Random:     rand.Reader,
	}
}

func openTTY() (io.ReadCloser, error) {
	f, err := os.Open("/dev/tty")
	if err != nil {
		return nil, fmt.Errorf("open /dev/tty: %w", err)
	}
	return f, nil
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("sleep: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

// errFailed is a failure whose message has already been printed: exit 1.
var errFailed = errors.New("failed")

// printed is a failure whose message has already been printed, keeping its cause: it is
// errFailed to errors.Is, and its text is the cause's.
type printed struct{ cause error }

func (p *printed) Error() string        { return p.cause.Error() }
func (p *printed) Unwrap() error        { return p.cause }
func (p *printed) Is(target error) bool { return target == errFailed }

// report prints err as ERROR: <err> unless its message has already been printed (E64).
func (c *cli) report(err error) {
	if !errors.Is(err, errFailed) {
		c.err.f("ERROR: %v\n", err)
	}
}

// unprinted is ": <err>" for a message, or "" when err's message has already been printed.
func unprinted(err error) string {
	if errors.Is(err, errFailed) {
		return ""
	}
	return ": " + err.Error()
}

// advice is a failure explained for the person who has to fix it, over several lines, printed
// after "ERROR: " as written; cause, when set, is the command failure it explains.
type advice struct {
	text  string
	cause error
}

func (a *advice) Error() string { return a.text }

func (a *advice) Unwrap() error { return a.cause }

// App is one ftp-camera invocation.
type App struct {
	Env Env
}

// cli is the state of one run.
type cli struct {
	env    Env
	out    stream // stdout, through the session's lock
	err    stream // stderr, through the same lock
	failed error  // the first write to either stream that failed
	t      *term.Term
	root   *sudo.Sudo
	// rootMu covers Ready's write of the credential's `asked` flag and the struct copies
	// (rootCopy) that read it. Run and Capture read only fields nothing writes after setup, so
	// they take no lock; if the kit's Run ever reads mutable state, the root calls here need it.
	rootMu sync.Mutex
	sd     *systemd.Systemd
	rc     *rclonerc.Client
	opts   options
	tun    tunables
	upload string
	link   linkState
	// lines asks the run's questions on Stdin (answers), made on the first one.
	lines *ui.Lines
}

func newCLI(env Env) *cli {
	c := &cli{env: env}
	var mu sync.Mutex
	outW := &lockedWriter{mu: &mu, w: env.Stdout, failed: &c.failed}
	errW := &lockedWriter{mu: &mu, w: env.Stderr, failed: &c.failed}
	colourOn := func(w io.Writer) bool { return env.IsTerminal(w) && env.Getenv("NO_COLOR") == "" }
	c.out = stream{palette: colours(colourOn(env.Stdout)), w: outW}
	c.err = stream{palette: colours(colourOn(env.Stderr)), w: errW}
	c.t = &term.Term{Err: errW, IsTerminal: env.IsTerminal, Getenv: env.Getenv}
	c.root = &sudo.Sudo{Runner: env.Runner, Term: c.t, Stdin: env.Stdin, Stdout: outW, OpenTTY: env.OpenTTY}
	c.sd = &systemd.Systemd{Runner: env.Runner}
	c.rc = &rclonerc.Client{Runner: env.Runner, Getenv: env.Getenv, Proc: env.Proc}
	return c
}

// Run executes args (without the program name) and returns the exit status. The terminal's echo
// is held off from the first screen (Env.Echo) and its mode put back at the end, a panic included.
func (a *App) Run(ctx context.Context, args []string) term.ExitCode {
	c := newCLI(a.Env)
	var code term.ExitCode
	if err := a.Env.Echo.Held(func() { code = c.run(ctx, args) }); err != nil {
		// Said whatever the run's own end; a run that already failed or was cancelled keeps its code.
		c.err.f("ERROR: %s; run reset to see what you type.\n", err)
		if code == term.ExitOK {
			return term.ExitFailure
		}
		return code
	}
	if code == term.ExitOK && c.failed != nil {
		return term.ExitFailure
	}
	return code
}

func (c *cli) run(ctx context.Context, args []string) term.ExitCode {
	opts, help, problems := parse(args)
	if len(problems) > 0 {
		c.err.f("%s\n", strings.Join(problems, "\n"))
		return exitUsage
	}
	if help {
		c.out.f("%s", usageText)
		return term.ExitOK
	}
	if opts.newPassword {
		return c.newHotspotPasswordMode(ctx)
	}
	tun, problems := readTunables(c.env.Getenv)
	if len(problems) > 0 {
		c.err.f("%s\n", strings.Join(problems, "\n"))
		return exitUsage
	}
	c.tun = tun
	if err := c.findUploadDir(ctx); err != nil {
		c.report(err)
		return term.ExitFailure
	}
	if len(args) == 0 {
		chosen, code, ok := c.launch(ctx)
		if !ok {
			return code
		}
		args = chosen
		opts, help, problems = parse(args)
		if len(problems) > 0 || help {
			return c.fail("the launcher chose flags that do not parse: %s", strings.Join(args, " "))
		}
	}
	c.opts = opts
	if len(args) == 0 {
		args = []string{"--no-tui"}
	}
	if code, replaced := c.inhibit(args); replaced {
		return code
	}
	return c.dispatch(ctx)
}

// fail prints ERROR: <message> and is exit 1.
func (c *cli) fail(format string, args ...any) term.ExitCode {
	c.err.f("ERROR: %s\n", fmt.Sprintf(format, args...))
	return term.ExitFailure
}

// failed prints ERROR: <message> and returns errFailed, for a step whose caller decides the exit.
func (c *cli) failErr(format string, args ...any) error {
	c.err.f("ERROR: %s\n", fmt.Sprintf(format, args...))
	return errFailed
}

// rootWhy is the reason sudo is asked for, when its credential is not cached (D5).
const rootWhy = "ftp-camera runs vsftpd, the firewall and the filing of uploads as root."

// ready makes sudo's credential available; sudo has explained a refusal.
func (c *cli) ready(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.rootMu.Lock()
	err := c.root.Ready(ctx, rootWhy)
	c.rootMu.Unlock()
	if err != nil {
		return &printed{cause: err}
	}
	return nil
}

// asRoot runs argv as root, its output on the terminal (D5). The error names the command.
func (c *cli) asRoot(ctx context.Context, argv ...string) error {
	if err := c.ready(ctx); err != nil {
		return err
	}
	if err := c.root.Run(ctx, argv...); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(argv, " "), err)
	}
	return nil
}

// rootCapture runs argv as root and hands both streams back unprinted.
func (c *cli) rootCapture(ctx context.Context, argv ...string) (execx.Result, error) {
	if err := c.ready(ctx); err != nil {
		return execx.Result{}, err
	}
	return c.root.Capture(ctx, argv...)
}

// rootCopy is a copy of the root runner to change the streams of, taken while no Ready runs.
func (c *cli) rootCopy() sudo.Sudo {
	c.rootMu.Lock()
	defer c.rootMu.Unlock()
	return *c.root
}

// rootWrite writes text to path as root through tee, appending when asked; tee's echo of the
// text is discarded.
func (c *cli) rootWrite(ctx context.Context, path, text string, appendTo bool) error {
	if err := c.ready(ctx); err != nil {
		return err
	}
	s := c.rootCopy()
	s.Stdin = strings.NewReader(text)
	s.Stdout = io.Discard
	var err error
	if appendTo {
		err = s.Run(ctx, "tee", "-a", path)
	} else {
		err = s.Run(ctx, "tee", path)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// onPath says whether a program is installed. Only exec.ErrNotFound means it is not; a lookup
// that failed any other way (a PATH entry that cannot be looked at) is an error saying so, and
// no caller may take it for an absent program.
func (c *cli) onPath(name string) (bool, error) {
	_, err := c.env.LookPath(name)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, exec.ErrNotFound):
		return false, nil
	}
	return false, fmt.Errorf("could not look for %s: %w", name, err)
}

// needOnPath is nil when the program is installed; absent is the error for one that is not
// installed, and a failed lookup is its own error.
func (c *cli) needOnPath(name, absent string) error {
	found, err := c.onPath(name)
	if err != nil {
		return c.failErr("%v", err)
	}
	if !found {
		return c.failErr("%s", absent)
	}
	return nil
}

// getentNotFound is getent's exit status for a key the database does not hold.
const getentNotFound = 2

// findUploadDir is the camera account's home (E7).
func (c *cli) findUploadDir(ctx context.Context) error {
	res, err := c.env.Runner.Run(ctx, execx.Cmd{Name: "getent", Args: []string{"passwd", "camera"}})
	switch exit, exited := errors.AsType[*execx.ExitError](err); {
	case err == nil:
		record := strings.TrimSpace(string(res.Stdout))
		fields := strings.Split(record, ":")
		if len(fields) < 6 || fields[5] == "" {
			return c.failErr("getent's record of the 'camera' user names no home directory: %q", record)
		}
		c.upload = fields[5]
		return nil
	case exited && exit.Code == getentNotFound:
	default:
		return c.failErr("could not look up the 'camera' user: %v", err)
	}
	c.err.f("ERROR: 'camera' user not found — run play-ftp-camera.yml first\n")
	return errFailed
}

// inhibitFree are the modes that end in seconds and need no suspend lock (E9).
func (o options) inhibitFree() bool { return o.pass || o.sort || o.prune || o.preflight }

// inhibit replaces the process with itself under systemd-inhibit (E9). replaced is true when
// the run ends here: the exec failed (code 1), or a test's exec returned.
func (c *cli) inhibit(args []string) (term.ExitCode, bool) {
	if c.opts.inhibitFree() || c.env.Getenv("_FTP_CAMERA_INHIBITED") != "" {
		return term.ExitOK, false
	}
	found, lookErr := c.onPath("systemd-inhibit")
	if lookErr != nil {
		return c.fail("%v", lookErr), true
	}
	if !found {
		return term.ExitOK, false
	}
	err := c.env.Execer.Exec(execx.Cmd{
		Name: "systemd-inhibit",
		Args: append([]string{
			"--what=idle:sleep", "--who=ftp-camera", "--why=Camera FTP transfer in progress",
			"--mode=block", "--", c.env.Self,
		}, args...),
		Env: []string{"_FTP_CAMERA_INHIBITED=1"},
	})
	if err != nil {
		return c.fail("could not run systemd-inhibit: %v", err), true
	}
	return term.ExitOK, true
}

func (c *cli) dispatch(ctx context.Context) term.ExitCode {
	var err error
	switch o := c.opts; {
	case o.pass:
		return c.pass()
	case o.sort:
		err = c.sortPass(ctx)
	case o.push:
		err = c.push(ctx)
	case o.preflight:
		err = c.preflightMode(ctx)
	case o.copy:
		err = c.copyToMount(ctx)
	case o.prune:
		err = c.prune(ctx)
	default:
		return c.serve(ctx)
	}
	switch {
	case err == nil:
		return term.ExitOK
	case ctx.Err() != nil:
		return term.ExitCancelled
	default:
		c.report(err)
		return term.ExitFailure
	}
}

// loadConfig reads the config; a missing file is the named error (E11, E12).
func (c *cli) loadConfig() (map[string]string, error) {
	cfg, err := readConfig(c.env.ConfigPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, c.failErr("%s not found — run play-ftp-camera.yml first", c.env.ConfigPath)
	}
	if err != nil {
		return nil, c.failErr("%v", err)
	}
	return cfg, nil
}

// pass replaces the process with the vault helper, which prints the camera password (E12).
func (c *cli) pass() term.ExitCode {
	cfg, err := c.loadConfig()
	if err != nil {
		return term.ExitFailure
	}
	repo := cfg["REPO_PATH"]
	if repo == "" {
		return c.fail("REPO_PATH not set in %s", c.env.ConfigPath)
	}
	vault := repo + "/vault.bash"
	info, err := os.Stat(vault)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		c.err.f("ERROR: %s cannot be looked at: %v\n", vault, err)
		return term.ExitFailure
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		c.err.f("ERROR: %s not found or not executable\n", vault)
		c.err.f("  Repo may have moved — re-run play-ftp-camera.yml from current location\n")
		return term.ExitFailure
	}
	return c.execVault(vault)
}

// execVault runs the checkout's vault helper; its path comes from the config.
func (c *cli) execVault(vault string) term.ExitCode {
	if err := c.env.Execer.Exec(execx.Cmd{Name: vault, Args: []string{"get", "ftp_camera_password"}}); err != nil {
		return c.fail("could not run %s: %v", vault, err)
	}
	return term.ExitOK
}
