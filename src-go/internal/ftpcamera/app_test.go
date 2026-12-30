package ftpcamera

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// E1: help on stdout, exit 0, without the camera account (B5).
func TestHelp(t *testing.T) {
	for _, arg := range []string{"-h", "--help"} {
		k := newKit(t)
		k.fake.On([]string{"getent"}, execx.Result{ExitCode: 2})
		k.wantCode(k.run("--sort", arg), term.ExitOK)
		k.wantOut("Usage: ftp-camera [PRIMARY-MODE] [MODIFIER]", "--copy-preflight", "photos/YYYY/MM/DD/RAW/<name>.arw")
		if k.err.Len() != 0 {
			t.Errorf("stderr %q", k.err.String())
		}
	}
}

// E1, E2: arguments are read in order; an earlier unknown argument wins over --help.
func TestUnknownArgument(t *testing.T) {
	k := newKit(t)
	k.wantCode(k.run("--bogus", "--help"), exitUsage)
	k.wantErr("ERROR: unknown argument: --bogus\nRun 'ftp-camera --help' for usage\n")
	if k.out.Len() != 0 {
		t.Errorf("stdout %q", k.out.String())
	}
}

// E3, E4, E5.
func TestUsageRefusals(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--view", "--view-jpg"}, "ERROR: --view and --view-jpg are mutually exclusive\n"},
		{[]string{"--view-jpg", "--view"}, "ERROR: --view and --view-jpg are mutually exclusive\n"},
		{[]string{"--sort", "--push"}, "ERROR: only one primary mode at a time\n  Pick one of: --sort --pass --push --copy --copy-preflight --prune --async --async-copy --new-hotspot-password\n"},
		{[]string{"--async", "--copy"}, "ERROR: only one primary mode at a time\n"},
		{[]string{"--prune", "--view"}, "ERROR: --view / --view-jpg requires an FTP-server mode\n  (default, --async, or --async-copy). The mode you picked\n  exits before any uploads arrive, so there's nothing to view.\n"},
		{[]string{"--copy-preflight", "--hotspot"}, "ERROR: --hotspot requires an FTP-server mode\n  (default, --async, or --async-copy). The mode you picked\n  exits without running the FTP server.\n"},
		{[]string{"--pass", "--debug-ftp"}, "ERROR: --debug-ftp requires an FTP-server mode\n  (default, --async, or --async-copy). The mode you picked\n  never starts vsftpd, so there is no protocol to trace.\n"},
		{[]string{"--sort", "--view", "--hotspot"}, "requires an FTP-server mode"},
	}
	for _, tc := range cases {
		k := newKit(t)
		k.wantCode(k.run(tc.args...), exitUsage)
		k.wantErr(tc.want)
	}
}

// --async with --async-copy is one mode, the copying one, as the bash's flag variables made it.
func TestAsyncAndAsyncCopyTogetherAreOneMode(t *testing.T) {
	o, help, problems := parse([]string{"--async", "--async-copy", "--no-tui"})
	if help || len(problems) != 0 || !o.async || !o.asyncCopy || !o.server() {
		t.Fatalf("%+v %v %v", o, help, problems)
	}
}

// E6.
func TestBadTunableIsAUsageError(t *testing.T) {
	k := newKit(t)
	k.env["LINK_REPEAT_THRESHOLD"] = "three"
	k.wantCode(k.run("--sort"), exitUsage)
	k.wantErr("ERROR: LINK_REPEAT_THRESHOLD must be a non-negative whole number, got 'three'\n")
}

// E7.
func TestCameraAccountMissing(t *testing.T) {
	k := newKit(t)
	k.fake.On([]string{"getent", "passwd", "camera"}, execx.Result{ExitCode: 2})
	k.wantCode(k.run("--sort"), term.ExitFailure)
	k.wantErr("ERROR: 'camera' user not found — run play-ftp-camera.yml first\n")
}

// E7: an account whose record names no home directory is there, so it is not called missing.
func TestCameraAccountWithNoHome(t *testing.T) {
	for name, record := range map[string]string{
		"short": "camera:x:1:1:", "empty home": "camera:x:1:1:::/sbin/nologin\n", "nothing": "",
	} {
		t.Run(name, func(t *testing.T) {
			k := newKit(t)
			k.fake.On([]string{"getent", "passwd", "camera"}, execx.Result{Stdout: []byte(record)})
			k.wantCode(k.run("--sort"), term.ExitFailure)
			k.wantErr("ERROR: getent's record of the 'camera' user names no home directory: " + strconv.Quote(strings.TrimSpace(record)) + "\n")
			if strings.Contains(k.err.String(), "not found") {
				t.Errorf("an account that is there was called missing: %q", k.err.String())
			}
		})
	}
}

// E7, E64: a lookup that fails for another reason says why, not that the account is missing.
func TestCameraAccountLookupFails(t *testing.T) {
	k := newKit(t)
	k.fake.On([]string{"getent", "passwd", "camera"}, execx.Result{Stderr: []byte("getent: cannot open database\n"), ExitCode: 1})
	k.wantCode(k.run("--sort"), term.ExitFailure)
	k.wantErr("ERROR: could not look up the 'camera' user: getent exited 1: getent: cannot open database\n")
	if strings.Contains(k.err.String(), "not found") {
		t.Errorf("a failed lookup guessed a missing account: %q", k.err.String())
	}
}

// E64: a failure no step printed is printed once by the dispatch; one already printed is not
// printed again.
func TestReportPrintsOnlyWhatWasNotPrinted(t *testing.T) {
	k := newKit(t)
	c := newCLI(k.app().Env)
	c.report(errors.New("rm -f x: sudo exited 1"))
	c.report(errFailed)
	c.report(&printed{cause: errors.New("sudo: not ready")})
	if got := k.err.String(); got != "ERROR: rm -f x: sudo exited 1\n" {
		t.Errorf("stderr %q", got)
	}
	if !errors.Is(&printed{cause: errors.New("x")}, errFailed) {
		t.Error("printed is not errFailed")
	}
	if got := unprinted(errors.New("exiftool exited 2")); got != ": exiftool exited 2" {
		t.Errorf("unprinted %q", got)
	}
	if got := unprinted(errFailed); got != "" {
		t.Errorf("unprinted of a printed failure %q", got)
	}
}

const inhibitPrefix = "systemd-inhibit --what=idle:sleep --who=ftp-camera --why=Camera FTP transfer in progress --mode=block -- /home/u/.local/bin/ftp-camera"

// gumAsk is one gum choose call: its header and its rows.
type gumAsk struct {
	header string
	rows   []string
}

func gumAsks(k *kit) []gumAsk {
	var asks []gumAsk
	for _, c := range k.fake.Calls() {
		if c.Name == "gum" {
			asks = append(asks, gumAsk{header: c.Args[2], rows: c.Args[5:]})
		}
	}
	return asks
}

// Issue 720: the default launch is the async copy, no hotspot, no viewer, after one confirm.
func TestDefaultLaunchIsAsyncCopyAfterOneConfirm(t *testing.T) {
	k := newKit(t)
	k.path("gum", "systemd-inhibit")
	k.fake.On([]string{"gum", "choose"}, execx.Result{Stdout: []byte(launchStartRow("async-copy", "no hotspot", "no viewer") + "\n")})
	k.wantCode(k.run(), term.ExitOK)
	asks := gumAsks(k)
	if len(asks) != 1 {
		t.Fatalf("the launcher asked %d times", len(asks))
	}
	if want := []string{launchStartRow("async-copy", "no hotspot", "no viewer"), launchCancelRow}; !slices.Equal(asks[0].rows, want) {
		t.Errorf("rows %q, want %q", asks[0].rows, want)
	}
	execs := k.fake.Execs()
	if len(execs) != 1 || execs[0].Line() != inhibitPrefix+" --async-copy" {
		t.Fatalf("execs %v", execs)
	}
}

// Issue 720: any other launch is chosen by editing the config, and still asks once.
func TestConfiguredLaunchSelectsModeViewerAndHotspot(t *testing.T) {
	k := newKit(t)
	k.path("gum", "systemd-inhibit")
	k.writeConfig("REPO_PATH=/x\nLAUNCH_MODE=async\nLAUNCH_VIEWER=JPG\nLAUNCH_HOTSPOT=yes\n")
	k.fake.On([]string{"gum", "choose"}, execx.Result{Stdout: []byte(launchStartRow("async", "use hotspot", "view JPG") + "\n")})
	k.wantCode(k.run(), term.ExitOK)
	if n := len(gumAsks(k)); n != 1 {
		t.Fatalf("the launcher asked %d times", n)
	}
	execs := k.fake.Execs()
	if len(execs) != 1 || execs[0].Line() != inhibitPrefix+" --async --view-jpg --hotspot" {
		t.Fatalf("execs %v", execs)
	}
}

// Issue 720: the plain default mode is a launch setting too, with no flag at all.
func TestConfiguredDefaultModeAddsNoFlag(t *testing.T) {
	k := newKit(t)
	k.path("gum", "systemd-inhibit")
	k.writeConfig("LAUNCH_MODE=default\n")
	k.fake.On([]string{"gum", "choose"}, execx.Result{Stdout: []byte(launchStartRow("default", "no hotspot", "no viewer") + "\n")})
	k.wantCode(k.run(), term.ExitOK)
	if e := k.fake.Execs(); len(e) != 1 || e[0].Line() != inhibitPrefix+" --no-tui" {
		t.Fatalf("execs %v", e)
	}
}

// Issue 720: a launch setting that is not one of its words is a failure that names the key and the
// value, never a quiet fall back to the default.
func TestBadLaunchSettingFailsNamingTheKey(t *testing.T) {
	for key, bad := range map[string]string{"LAUNCH_MODE": "sort", "LAUNCH_VIEWER": "PNG", "LAUNCH_HOTSPOT": "maybe"} {
		k := newKit(t)
		k.path("gum", "systemd-inhibit")
		k.writeConfig(key + "=" + bad + "\n")
		k.wantCode(k.run(), term.ExitFailure)
		k.wantErr("ERROR: " + key + "=" + bad)
		if len(k.fake.Execs()) != 0 {
			t.Errorf("%s: a run started", key)
		}
	}
}

// Issue 720: a config that exists and cannot be read is a failure, not the default launch.
func TestUnreadableConfigIsNotTheDefaultLaunch(t *testing.T) {
	k := newKit(t)
	k.path("gum", "systemd-inhibit")
	k.writeConfig("this is not a key value line\n")
	k.wantCode(k.run(), term.ExitFailure)
	k.wantErr("not a KEY=VALUE line")
	if len(k.fake.Execs()) != 0 {
		t.Error("a run started")
	}
}

// Issue 720: the launch keys are in the help text.
func TestLaunchKeysAreInTheHelp(t *testing.T) {
	k := newKit(t)
	k.wantCode(k.run("--help"), term.ExitOK)
	k.wantOut("LAUNCH_MODE", "LAUNCH_VIEWER", "LAUNCH_HOTSPOT")
}

// E8: leaving the question is "Cancelled.", 130.
func TestLauncherCancelled(t *testing.T) {
	k := newKit(t)
	k.path("gum")
	k.fake.On([]string{"gum", "choose"}, execx.Result{ExitCode: 130})
	k.wantCode(k.run(), term.ExitCancelled)
	k.wantErr("Cancelled.\n")
	k2 := newKit(t)
	k2.path("fzf")
	k2.fake.On([]string{"fzf"}, execx.Result{ExitCode: 130})
	k2.wantCode(k2.run(), term.ExitCancelled)
	k3 := newKit(t)
	k3.path("fzf")
	k3.fake.On([]string{"fzf"}, execx.Result{})
	k3.wantCode(k3.run(), term.ExitCancelled)
}

func TestLauncherBrokenChooserIsAFailure(t *testing.T) {
	k := newKit(t)
	k.path("gum")
	k.fake.OnError([]string{"gum"}, errors.New("exec format error"))
	k.wantCode(k.run(), term.ExitFailure)
	k.wantErr("ERROR: the launcher could not ask: ")
}

// E8, E9, B9, issue 720: no chooser, the note, and the plain default mode (no copy): the configured
// launch is only ever started after a confirm, so a run that cannot show one never uploads unasked.
func TestNoChooserNoteAndPlainDefaultMode(t *testing.T) {
	k := newKit(t)
	k.path("systemd-inhibit")
	k.wantCode(k.run(), term.ExitOK)
	k.wantErr("Note: neither 'gum' nor 'fzf' is installed — TUI unavailable.\n  Starting default FTP-server mode (no copy): the configured launch (async-copy, no hotspot, no viewer)\n  starts only after a confirm. Run 'ftp-camera --help' for the full flag list, or install gum/fzf.\n")
	if e := k.fake.Execs(); len(e) != 1 || e[0].Line() != inhibitPrefix+" --no-tui" {
		t.Fatalf("execs %v", e)
	}
}

// E9: not wrapped when already inhibited; a failed exec is an error.
func TestInhibitGuardAndFailure(t *testing.T) {
	k := newKit(t)
	k.path("systemd-inhibit")
	k.fake.ExecError(errors.New("permission denied"))
	k.wantCode(k.run("--push"), term.ExitFailure)
	k.wantErr("ERROR: could not run systemd-inhibit: permission denied\n")
}

// E12.
func TestPass(t *testing.T) {
	k := newKit(t)
	k.wantCode(k.run("--pass"), term.ExitFailure)
	k.wantErr("ERROR: " + k.config + " not found — run play-ftp-camera.yml first\n")

	k.writeConfig("RCLONE_REMOTE=x:\n")
	k.wantCode(k.run("--pass"), term.ExitFailure)
	k.wantErr("ERROR: REPO_PATH not set in " + k.config + "\n")

	repo := t.TempDir()
	k.writeConfig("REPO_PATH=" + repo + "\n")
	k.wantCode(k.run("--pass"), term.ExitFailure)
	k.wantErr("ERROR: " + repo + "/vault.bash not found or not executable\n  Repo may have moved — re-run play-ftp-camera.yml from current location\n")

	vault := filepath.Join(repo, "vault.bash")
	writeFile(t, vault, "#!/bin/bash\n")
	if err := os.Chmod(vault, 0o755); err != nil {
		t.Fatal(err)
	}
	k.wantCode(k.run("--pass"), term.ExitOK)
	execs := k.fake.Execs()
	if len(execs) != 1 || execs[0].Line() != vault+" get ftp_camera_password" {
		t.Fatalf("execs %v", execs)
	}
	if k.out.Len() != 0 {
		t.Errorf("stdout %q", k.out.String())
	}
	k.fake.ExecError(errors.New("no such file"))
	k.wantCode(k.run("--pass"), term.ExitFailure)
	k.wantErr("ERROR: could not run " + vault + ": no such file\n")
}

// E11: a bad config line is an error naming the line.
func TestBadConfigLine(t *testing.T) {
	k := newKit(t)
	k.writeConfig("REPO_PATH=/x\nnonsense\n")
	k.wantCode(k.run("--pass"), term.ExitFailure)
	k.wantErr("ERROR: " + k.config + ":2: not a KEY=VALUE line\n")
}

// E10: colour on a terminal, never with NO_COLOR.
func TestColourOnlyOnATerminal(t *testing.T) {
	k := newKit(t)
	k.path("exiftool")
	k.colour = true
	k.realRoot()
	k.wantCode(k.run("--sort"), term.ExitOK)
	k.wantOut("\x1b[1mSorting uploads by EXIF date...\x1b[0m")
	k.env["NO_COLOR"] = "1"
	k.wantCode(k.run("--sort"), term.ExitOK)
	if strings.Contains(k.out.String(), "\x1b[") {
		t.Errorf("NO_COLOR still coloured: %q", k.out.String())
	}
}

func TestOutputThatCannotBeWrittenFailsTheRun(t *testing.T) {
	k := newKit(t)
	app := k.app()
	app.Env.Stdout = failingWriter{}
	if code := app.Run(t.Context(), []string{"--help"}); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
}

func TestNewEnvIsTheRealMachine(t *testing.T) {
	env := NewEnv()
	if env.ConfigPath != DefaultConfigPath || env.PID != os.Getpid() || env.Runner == nil || env.Self == "" || env.Random != rand.Reader {
		t.Fatalf("%+v", env)
	}
	if err := env.Sleep(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
}
