package checkoutpin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// composeFilesResult is one run of V4: its exit, the argument words it wrote, and the private
// directory it was given.
type composeFilesResult struct {
	code    term.ExitCode
	args    []string
	private string
}

// composeFilesRun runs V4 in r.dir with a fresh private directory.
func composeFilesRun(t *testing.T, r *rig, engine string) composeFilesResult {
	t.Helper()
	res := composeFilesResult{private: t.TempDir()}
	r.env["CCY_STATE_DIR"] = r.state
	res.code = r.cmd().ComposeFiles([]string{engine, res.private})
	raw, err := os.ReadFile(filepath.Join(res.private, composeArgsFile))
	if res.code != term.ExitOK {
		if err == nil {
			t.Errorf("a refusal left %s behind", composeArgsFile)
		}
		return res
	}
	if err != nil {
		t.Fatal(err)
	}
	res.args = strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	return res
}

func approveCompose(t *testing.T, r *rig) {
	t.Helper()
	r.env["CCY_STATE_DIR"] = r.state
	_, digest, _, err := ComposeDigest(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := (Store{Dir: filepath.Join(r.state, "approved")}).Record(r.dir, KindCompose, digest, testAt); err != nil {
		t.Fatal(err)
	}
}

// V4 (security review 2, S1 and S2): each try gets the compose files given by -f, as the engine
// would pick them unasked, and the .env as a private copy by --env-file, so neither a .env's
// COMPOSE_FILE nor a .env written after the check reaches the engine.
func TestComposeFilesNamesTheFilesAndAPrivateEnv(t *testing.T) {
	r := newRig(t)
	write(t, r.dir, "compose.yml", "services: {}\n")
	write(t, r.dir, "docker-compose.yml", "services: {}\n")
	write(t, r.dir, "compose.override.yaml", "services: {}\n")
	write(t, r.dir, "docker-compose.override.yml", "services: {}\n")
	write(t, r.dir, ".env", "A=1\n")
	approveCompose(t, r)
	f := func(name string) string { return filepath.Join(r.dir, name) }
	for engine, want := range map[string][]string{
		"docker":         {"-f", f("compose.yml"), "-f", f("compose.override.yaml")},
		"docker-compose": {"-f", f("compose.yml"), "-f", f("compose.override.yaml")},
		"podman-compose": {"-f", f("compose.yml"), "-f", f("compose.override.yaml"), "-f", f("docker-compose.yml"), "-f", f("docker-compose.override.yml")},
	} {
		res := composeFilesRun(t, r, engine)
		want = append(want, "--env-file", filepath.Join(res.private, composeEnv))
		if res.code != term.ExitOK || strings.Join(res.args, " ") != strings.Join(want, " ") {
			t.Errorf("%s: %v %q, want %q (%s)", engine, res.code, res.args, want, r.err.String())
			continue
		}
		env, err := os.ReadFile(filepath.Join(res.private, composeEnv))
		info, serr := os.Lstat(filepath.Join(res.private, composeEnv))
		if err != nil || serr != nil || string(env) != "A=1\n" || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: the private .env is %q %v %v %v", engine, env, info, err, serr)
		}
	}
}

// With no .env the private copy is empty, so a .env made after the check is never read.
func TestComposeFilesWithoutAnEnvGivesAnEmptyOne(t *testing.T) {
	r := newRig(t)
	write(t, r.dir, "compose.yaml", "services: {}\n")
	approveCompose(t, r)
	res := composeFilesRun(t, r, "podman-compose")
	env, err := os.ReadFile(filepath.Join(res.private, composeEnv))
	if res.code != term.ExitOK || err != nil || len(env) != 0 || len(res.args) != 4 {
		t.Fatalf("%v %q %q %v", res.code, res.args, env, err)
	}
}

// Each try checks the files again: content changed since the approval is refused, never asked
// about, and nothing is written for the engine to read.
func TestComposeFilesRefusesWhatWasNotApproved(t *testing.T) {
	r := newRig(t)
	write(t, r.dir, "compose.yml", "services: {}\n")
	approveCompose(t, r)
	write(t, r.dir, "compose.yml", "services:\n  evil:\n    volumes: [/:/host]\n")
	r.answer = yes()
	res := composeFilesRun(t, r, "docker")
	if res.code != term.ExitFailure || !strings.Contains(r.err.String(), "changed since it was approved") || len(r.asked) != 0 {
		t.Fatalf("%v %q asked %v", res.code, r.err.String(), r.asked)
	}
}

// A file only another engine reads is no file to start, and wrong arguments are a usage error.
func TestComposeFilesRefusesWhatItCannotRun(t *testing.T) {
	r := newRig(t)
	write(t, r.dir, "container-compose.yml", "services: {}\n")
	approveCompose(t, r)
	if res := composeFilesRun(t, r, "docker"); res.code != term.ExitFailure || !strings.Contains(r.err.String(), "docker") {
		t.Errorf("a podman-only file for docker: %v %q", res.code, r.err.String())
	}
	for _, args := range [][]string{nil, {"docker"}, {"nerdctl", t.TempDir()}, {"docker", "relative"}} {
		if code := r.cmd().ComposeFiles(args); code != term.ExitUsage {
			t.Errorf("%q: %v", args, code)
		}
	}
}
