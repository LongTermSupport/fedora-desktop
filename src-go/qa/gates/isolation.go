package gates

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/commandclass"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// SuiteLocale is the locale every row of the table runs in: byte order for sort and comm, UTF-8
// for the characters the suites print. A clean container runs in it already; a desktop's
// en_GB.UTF-8 sorts "-oc" before "--opencode".
const SuiteLocale = "C.UTF-8"

// SuiteUmask is the file mode creation mask every row of the table runs under: owner-only (077),
// the umask of the CCY container and of a host `cc` session, where every suite was written and
// its recordings made. A CI runner and a plain login run under 022, so a suite comparing the
// modes of what a program created would otherwise judge the machine.
const SuiteUmask = 0o077

// osBinDirs are the distribution's own program directories. This repository installs none of
// its commands there, so a same-named program in one (ImageMagick's convert) is not a copy of
// one of them and stays reachable.
var osBinDirs = []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}

// Isolation is the environment every row of the table runs in, under qa-all and qa-changed
// alike, so a verdict is the code's and not the machine's (suite-env-isolated in CLAUDE/QA.md):
//
//   - the locale is SuiteLocale, whatever LANG and LC_* the machine has;
//   - no exported bash function (Fedora exports `which`), BASH_ENV or ENV reaches a suite;
//   - neither GIT_DIR nor GIT_WORK_TREE reaches a suite, so its git asks about the directory it names;
//   - a PATH directory holding a command this repository ships (ShippedCommands) is replaced by
//     a stand-in holding everything else in it, so a suite finds the checkout's copy it put on
//     PATH itself, or nothing: never one a play installed on this machine;
//   - the umask is SuiteUmask. A umask belongs to the process, not to a command's environment,
//     so the runner sets it once for itself before its first command (its Env.Umask), and
//     every command inherits it.
//
// HOME is left alone: the suites give the program under test a scratch HOME themselves, and the
// tools they run (go, semgrep) keep their caches in the real one.
type Isolation struct {
	env      []string
	dropPath bool
}

// NewIsolation builds the isolation for a run of the tree at root with its scripts directory,
// whose PATH is path, writing any PATH stand-ins under scratch.
func NewIsolation(root, scripts, path, scratch string) (Isolation, error) {
	iso := Isolation{env: []string{"LC_ALL=" + SuiteLocale}}
	if path == "" {
		return iso, nil
	}
	names, err := ShippedCommands(root, scripts)
	if err != nil {
		return Isolation{}, err
	}
	masked, err := maskPath(path, names, scratch)
	if err != nil {
		return Isolation{}, err
	}
	iso.env = append(iso.env, "PATH="+masked)
	iso.dropPath = true
	return iso, nil
}

// Apply is the command run under the isolation: the inherited entries it replaces are dropped,
// its own added, then the command's own Env.
func (i Isolation) Apply(c proc.Cmd) proc.Cmd {
	c.Env = slices.Concat(i.env, c.Env)
	c.Drop = func(key string) bool {
		switch key {
		case "LANG", "LANGUAGE", "BASH_ENV", "ENV", "GIT_DIR", "GIT_WORK_TREE":
			return true
		case "PATH":
			return i.dropPath
		}
		return strings.HasPrefix(key, "LC_") || strings.HasPrefix(key, "BASH_FUNC_")
	}
	return c
}

// ShippedCommands are the names of the commands this repository installs on a machine: every
// command of go-binary-suites.tsv in the scripts directory (each deployed Go command has a row),
// every file of the root's files/home/.local/bin, and every host command of the class table
// (commandclass.TablePath), which names a command by the name it is installed under
// (_ccy-token-usable), and every command of the pinned ccy release (releaseNames). A table with
// no command, or any of the four missing, is an error: an empty list would hide nothing and pass.
func ShippedCommands(root, scripts string) ([]string, error) {
	tablePath := filepath.Join(scripts, "go-binary-suites.tsv")
	f, err := os.Open(tablePath)
	if err != nil {
		return nil, fmt.Errorf("cannot read the shipped commands: %w", err)
	}
	var names []string
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		names = append(names, strings.Fields(line)[0])
	}
	if readErr := errors.Join(scan.Err(), f.Close()); readErr != nil {
		return nil, fmt.Errorf("cannot read %s: %w", tablePath, readErr)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s names no command", tablePath)
	}
	entries, err := os.ReadDir(filepath.Join(root, "files", "home", ".local", "bin"))
	if err != nil {
		return nil, fmt.Errorf("cannot read the shipped commands: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	installed, err := installedNames(root)
	if err != nil {
		return nil, err
	}
	release, err := releaseNames(root)
	if err != nil {
		return nil, err
	}
	return slices.Concat(names, installed, release), nil
}

// ccyReleasePin is the pin of the lts-agentic-ccy release the plays install ccy's commands from.
const ccyReleasePin = "files/usr/local/share/ccy/ccy-release.pin"

// releasePin is the part of ccyReleasePin that names commands; the other keys are declared so a
// renamed or new key is refused rather than read past.
type releasePin struct {
	Version      string            `yaml:"ccy_version"`
	SourceCommit string            `yaml:"ccy_source_commit"`
	ImageGo      string            `yaml:"ccy_image_go"`
	Container    string            `yaml:"ccy_container_version"`
	Teamchat     string            `yaml:"ccy_teamchat_version"`
	SHA256       map[string]string `yaml:"ccy_sha256"`
	LibCommands  map[string]string `yaml:"ccy_lib_commands"`
	Libs         []string          `yaml:"ccy_libs"`
}

// releaseArchSuffix matches the architecture suffix of a release command's asset
// (<command>-linux-<goarch>); the one other asset is the tarball, ccy-<version>.tar.gz.
var releaseArchSuffix = regexp.MustCompile(`-linux-[a-z0-9]+$`)

// releaseNames are the commands the plays install from the pinned ccy release: each command
// asset's command, and each name the release's libs call a command by (_ccy-token-usable). Their
// source left this repository (Plan 00270), but a machine the plays ran on still has them on
// PATH, so a suite must not find them there. An asset that is neither a command nor the tarball,
// or a pin naming no command, is an error.
func releaseNames(root string) ([]string, error) {
	body, err := os.ReadFile(filepath.Join(root, ccyReleasePin))
	if err != nil {
		return nil, fmt.Errorf("cannot read the shipped commands: %w", err)
	}
	var pin releasePin
	dec := yaml.NewDecoder(bytes.NewReader(body))
	dec.KnownFields(true)
	if err := dec.Decode(&pin); err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", ccyReleasePin, err)
	}
	var names []string
	for _, asset := range slices.Sorted(maps.Keys(pin.SHA256)) {
		if strings.HasPrefix(asset, "ccy-") && strings.HasSuffix(asset, ".tar.gz") {
			continue
		}
		loc := releaseArchSuffix.FindStringIndex(asset)
		if loc == nil {
			return nil, fmt.Errorf("%s: asset %s is neither <command>-linux-<goarch> nor the tarball", ccyReleasePin, asset)
		}
		if name := asset[:loc[0]]; !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s names no release command", ccyReleasePin)
	}
	for _, name := range slices.Sorted(maps.Values(pin.LibCommands)) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, nil
}

// installedNames is the name of every host MACHINE command of the class table: the repository's
// own helpers, under the `_` names they are installed as. A HUMAN or BOTH row is either this
// repository's own command, which go-binary-suites.tsv and files/home/.local/bin already name,
// or an upstream program a play installs (fzf), which the suites drive for real. A row in the
// image, or one whose name is a template, names no file on this machine.
func installedNames(root string) ([]string, error) {
	body, err := os.ReadFile(filepath.Join(root, commandclass.TablePath))
	if err != nil {
		return nil, fmt.Errorf("cannot read the shipped commands: %w", err)
	}
	rows, err := commandclass.Parse(string(body))
	if err != nil {
		return nil, fmt.Errorf("cannot read the shipped commands: %w", err)
	}
	var names []string
	for _, r := range rows {
		if r.Class == commandclass.Machine && !strings.HasPrefix(r.Path, commandclass.ImagePrefix) && !strings.ContainsAny(r.Name(), "{<$") {
			names = append(names, r.Name())
		}
	}
	return names, nil
}

// maskPath is path with each directory that holds a shipped command replaced, in place, by a
// stand-in under scratch linking to everything else in it.
func maskPath(path string, names []string, scratch string) (string, error) {
	dirs := strings.Split(path, ":")
	for i, dir := range dirs {
		if dir == "" || !filepath.IsAbs(dir) || slices.Contains(osBinDirs, filepath.Clean(dir)) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue // a PATH entry that does not exist holds no command
		}
		if err != nil {
			return "", fmt.Errorf("cannot read PATH directory %s: %w", dir, err)
		}
		if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return slices.Contains(names, e.Name()) }) {
			continue
		}
		standIn := filepath.Join(scratch, fmt.Sprintf("path-%d", i))
		if err := os.Mkdir(standIn, 0o700); err != nil {
			return "", fmt.Errorf("cannot make the PATH stand-in for %s: %w", dir, err)
		}
		for _, e := range entries {
			if slices.Contains(names, e.Name()) {
				continue
			}
			if err := os.Symlink(filepath.Join(dir, e.Name()), filepath.Join(standIn, e.Name())); err != nil {
				return "", fmt.Errorf("cannot make the PATH stand-in for %s: %w", dir, err)
			}
		}
		dirs[i] = standIn
	}
	return strings.Join(dirs, ":"), nil
}
