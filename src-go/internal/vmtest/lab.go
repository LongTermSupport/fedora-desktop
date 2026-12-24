package vmtest

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

// The lab tree's files, relative to VMTEST_HOME. Every one is deployed by play-vm-test-lab.yml.
const (
	labEnvFile      = "lab.env"
	manifestFile    = "scenarios.json"
	sshKeyFile      = "ssh/lab-key"
	guestCleanup    = "guest-cleanup.bash"
	allowlistFile   = "scenarios.allowlist"
	hostOnlyFile    = "scenarios.host-only"
	runsDir         = "runs"
	imagesDir       = "images"
	basesDir        = "bases"
	membersDir      = "members"
	linksDir        = "links"
	ksServer        = "ks-vm-server.cfg"
	ksDesktop       = "ks-vm-desktop.cfg"
	sessionRunner   = "vmtest-session-provision.bash"
	statusFile      = "freshness-status.txt"
	retentionLog    = "retention.log"
	retentionModule = "retention"
	scrubLibrary    = "lib/run-log-scrub.bash"
	scrubFront      = "lib/run-log-scrub-cli.bash"
	defaultHelpers  = "/usr/local/lib/ccy-helpers"
	playName        = "play-vm-test-lab.yml"
	fedoraVersionRE = `^[0-9]+$`
)

// The programs and the arguments more than one step spells.
const (
	virshBin          = "virsh"
	virtInstallBin    = "virt-install"
	sshBin            = "ssh"
	qemuImgBin        = "qemu-img"
	formatQcow2       = "qcow2"
	virtioModel       = "virtio"
	displayNone       = "none"
	flagConnect       = "--connect"
	flagCPU           = "--cpu"
	flagGraphics      = "--graphics"
	flagImport        = "--import"
	flagDisk          = "--disk"
	flagName          = "--name"
	flagLog           = "--log"
	flagFedoraVersion = "--fedora-version"
	flagBaseJSON      = "--base-json"
	fieldProfile      = "profile"
	envAccounts       = "RUN_BASH_" + "GITHUB_ACCOUNTS"
)

// paths is where the lab and the helpers are (E6). It needs no lab.env, so the member verbs
// that read nothing else can use it alone.
type paths struct {
	home       string
	helpersLib string
	userHome   string
}

func newPaths(env Env) paths {
	home := env.Getenv("VMTEST_HOME")
	if home == "" {
		home = filepath.Join(env.Home, ".local", "share", "vmtest")
	}
	lib := env.Getenv("VMTEST_HELPERS_LIB")
	if lib == "" {
		lib = defaultHelpers
	}
	return paths{home: home, helpersLib: lib, userHome: env.Home}
}

// at is a path under the lab tree.
func (p paths) at(rel ...string) string {
	return filepath.Join(append([]string{p.home}, rel...)...)
}

// lab is a loaded lab: the paths and what lab.env says (E7).
type lab struct {
	paths

	fedora   string
	repoURL  string
	branch   string
	checkout string
	// vars is every line of lab.env, for the keys only some verbs read (E74).
	vars map[string]string
}

var (
	labLineRE = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	digitsRE  = regexp.MustCompile(fedoraVersionRE)
	// shellish is a value bash would have expanded or split; lab.env holds plain values only.
	shellish = regexp.MustCompile("[\\s$`\"'\\\\;&|<>()]")
)

// parseLabEnv reads lab.env as KEY=VALUE data, never as a script (B1).
func parseLabEnv(path string, body []byte) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(body))
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		m := labLineRE.FindStringSubmatch(line)
		if m == nil || shellish.MatchString(m[2]) {
			return nil, failf("%s:%d: not a KEY=VALUE line of plain text: %s", path, n, line)
		}
		if _, dup := out[m[1]]; dup {
			return nil, failf("%s:%d: %s is set twice", path, n, m[1])
		}
		out[m[1]] = m[2]
	}
	if err := sc.Err(); err != nil {
		return nil, failf("cannot read %s: %v", path, err)
	}
	return out, nil
}

// haveFile is whether path is a regular file that can be opened. A path that is not there (or is
// below a file) is false with no error; one that could not be looked at, is not a regular file or
// cannot be opened is an error naming it, so no caller takes it for an absent one.
func haveFile(path string) (bool, error) {
	err := readableErr(path)
	switch {
	case err == nil:
		return true, nil
	case fsx.Absent(err):
		return false, nil
	default:
		return false, err
	}
}

// requireFile is nil when path is a readable regular file. absent says what is wrong when it is not
// there; a failure to look at it is its own refusal naming the path, never absent's words.
func requireFile(path, absent string) error {
	ok, err := haveFile(path)
	if err != nil {
		return failf("%v", err)
	}
	if !ok {
		return failf("%s", absent)
	}
	return nil
}

// needDeployed refuses a lab whose deployed files are not all there.
func needDeployed(p paths) error {
	for _, f := range []struct{ path, absent string }{
		{p.at(manifestFile), "no " + p.at(manifestFile) + "; deploy the lab with " + playName + " first"},
		{p.at(sshKeyFile), "no lab SSH key at " + p.at(sshKeyFile) + "; deploy the lab first"},
		{p.at(sshKeyFile + ".pub"), "no lab SSH key at " + p.at(sshKeyFile) + "; deploy the lab first"},
		{p.at(guestCleanup), "no " + p.at(guestCleanup) + "; deploy the lab first"},
	} {
		if err := requireFile(f.path, f.absent); err != nil {
			return err
		}
	}
	return nil
}

// haveFiles is haveFile for every path: true only when all are there.
func haveFiles(paths ...string) (bool, error) {
	for _, p := range paths {
		if ok, err := haveFile(p); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// readableErr is why path is not a regular file that can be opened, nil when it is. An absent path
// wraps fs.ErrNotExist; a path that could not be looked at is its own error, so the two differ.
func readableErr(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("cannot look at %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("cannot open %s: %w", path, err)
	}
	return f.Close()
}

// lookAt asks stat about path: found is false with no error when the path is not there (or is
// below a file), and an error names a path that could not be looked at, which is not the same
// answer.
func lookAt(stat func(string) (os.FileInfo, error), path string) (info os.FileInfo, found bool, err error) {
	info, err = stat(path)
	switch {
	case err == nil:
		return info, true, nil
	case fsx.Absent(err):
		return nil, false, nil
	default:
		return nil, false, fmt.Errorf("cannot look at %s: %w", path, err)
	}
}

// isDir is whether path is a directory, following symlinks; a path that is not there is false,
// one that could not be looked at is an error.
func isDir(path string) (bool, error) {
	info, found, err := lookAt(os.Stat, path)
	if err != nil || !found {
		return false, err
	}
	return info.IsDir(), nil
}

// present is whether anything is at path, without following a final symlink.
func present(path string) (bool, error) {
	_, found, err := lookAt(os.Lstat, path)
	return found, err
}

// loadLab checks the deployed lab and reads lab.env (E7, E8).
func (c *cli) loadLab() (*lab, error) {
	p := c.paths
	wait, err := c.secondsSetting(sshWaitSetting, sshWaitDefault)
	if err != nil {
		return nil, err
	}
	c.sshWait = wait
	envPath := p.at(labEnvFile)
	body, err := os.ReadFile(envPath)
	if fsx.Absent(err) {
		return nil, failf("no %s; deploy the lab with %s first", envPath, playName)
	}
	if err != nil {
		return nil, failf("cannot read %s: %v", envPath, err)
	}
	vars, err := parseLabEnv(envPath, body)
	if err != nil {
		return nil, err
	}
	l := &lab{
		paths: p, fedora: vars["VMTEST_FEDORA_VERSION"], repoURL: vars["VMTEST_REPO_URL"],
		branch: vars["VMTEST_REPO_BRANCH"], checkout: vars["VMTEST_CHECKOUT"], vars: vars,
	}
	switch {
	case !digitsRE.MatchString(l.fedora):
		return nil, failf("%s does not set VMTEST_FEDORA_VERSION", envPath)
	case !strings.HasPrefix(l.repoURL, "https://"):
		return nil, failf("%s does not set an https VMTEST_REPO_URL", envPath)
	case l.branch == "":
		return nil, failf("%s does not set VMTEST_REPO_BRANCH", envPath)
	}
	if err := needDeployed(p); err != nil {
		return nil, err
	}
	gpgDir, err := isDir(c.env.GPGKeyDir)
	if err != nil {
		return nil, failf("%v", err)
	}
	if !gpgDir {
		return nil, failf("%s is missing; distribution-gpg-keys is installed by %s", c.env.GPGKeyDir, playName)
	}
	for _, dir := range []string{imagesDir, basesDir} {
		if err := os.MkdirAll(p.at(dir), 0o755); err != nil {
			return nil, failf("cannot create %s: %v", p.at(dir), err)
		}
	}
	return l, nil
}

// needCheckout is VMTEST_CHECKOUT, which verify and sweep need as an existing directory (E7).
func (l *lab) needCheckout() (string, error) {
	named := l.checkout != ""
	if named {
		dir, err := isDir(l.checkout)
		if err != nil {
			return "", failf("%v", err)
		}
		named = dir
	}
	if !named {
		return "", failf("%s does not name an existing VMTEST_CHECKOUT; re-run %s", l.at(labEnvFile), playName)
	}
	return l.checkout, nil
}

// helperCall is one run of a deployed Python helper module.
type helperCall struct {
	module string
	args   []string
	stdin  io.Reader
	// stdout, when set, receives the helper's stdout; otherwise it is captured into the Result.
	stdout io.Writer
	// stderr, when set, receives the helper's stderr; otherwise it is the CLI's.
	stderr io.Writer
}

// helper runs `python3 -P -m helpers.vmtest.<module>` against the deployed library: the one
// seam to the Python (D1). -P keeps the working directory off sys.path, so a checkout the user
// happens to stand in cannot shadow the deployed copies (B2). The helper's stderr is the CLI's.
// A helper that exits non-zero returns its Result with an *execx.ExitError.
func (c *cli) helper(ctx context.Context, h helperCall) (execx.Result, error) {
	stderr := h.stderr
	if stderr == nil {
		stderr = c.env.Stderr
	}
	res, err := c.env.Runner.Run(ctx, execx.Cmd{
		Name:   "python3",
		Args:   append([]string{"-P", "-m", "helpers.vmtest." + h.module}, h.args...),
		Env:    []string{"PYTHONPATH=" + c.paths.helpersLib},
		Stdin:  h.stdin,
		Stdout: h.stdout,
		Stderr: stderr,
	})
	if err != nil {
		if exit, ok := errors.AsType[*execx.ExitError](err); ok {
			return res, exit
		}
		return res, fmt.Errorf("run helpers.vmtest.%s: %w", h.module, err)
	}
	return res, nil
}

// helperExited is the helper's exit status, and whether it ran to an exit of its own: one that
// could not start, was cancelled or was killed by a signal gave no status, and its error says
// why.
func helperExited(err error) (int, bool) {
	if err == nil {
		return 0, true
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Signal == 0 {
		return exit.Code, true
	}
	return 0, false
}

// manifest is the deployed manifest, read for a helper's stdin.
func (l *lab) manifest() ([]byte, error) {
	body, err := os.ReadFile(l.at(manifestFile))
	if err != nil {
		return nil, failf("cannot read %s: %v", l.at(manifestFile), err)
	}
	return body, nil
}

// ctxErr reports a cancelled context as itself, so a signal is never worded as a step failure.
func ctxErr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("%w", context.Cause(ctx))
	}
	return err
}
