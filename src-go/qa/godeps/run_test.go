package godeps

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

const (
	goodGoMod     = "module ex.com/me\n\ngo 1.26.0\n\ntoolchain go1.26.12\n\nrequire ex.com/a v1.0.0\n"
	goodAllowlist = "module\tex.com/a\tthe one dependency\n"
	vendoredFile  = "ex.com/a/a.go"
)

// vendorTree is what go mod vendor writes for goodGoMod, and what a repository in step holds.
var vendorTree = map[string]string{"modules.txt": "# ex.com/a v1.0.0\n## explicit\nex.com/a\n", vendoredFile: "package a\n"}

// pinnedEnv is every variable the go commands are given, whatever the caller's environment holds
// (G10): no flag, workspace or toolchain switch, and the public proxy and checksum database with
// no module exempt from either.
var pinnedEnv = []string{
	"GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local",
	"GOPROXY=https://proxy.golang.org,direct", "GOSUMDB=sum.golang.org",
	"GONOSUMDB=", "GONOPROXY=", "GOPRIVATE=", "GOINSECURE=",
}

// fakeGo answers the go commands: a status and output per subcommand, and go mod vendor -o
// writes the tree it is given.
type fakeGo struct {
	calls   []proc.Cmd
	codes   map[string]int
	outputs map[string]string
	vendor  map[string]string
	failRun string
	// cut names a step the runner cut short, and how: "timeout" or "leftover".
	cut map[string]string
	t   *testing.T
}

// subcommand names a go command by its words after "go", up to the first flag value that varies.
func subcommand(argv []string) string {
	switch {
	case slices.Equal(argv[:3], []string{"go", "mod", "verify"}):
		return "verify"
	case slices.Equal(argv[:3], []string{"go", "mod", "tidy"}):
		return "tidy"
	case slices.Equal(argv[:3], []string{"go", "mod", "vendor"}):
		return "vendor"
	case slices.Equal(argv[:3], []string{"go", "tool", "govulncheck"}):
		return "govulncheck"
	case slices.Equal(argv[:3], []string{"go", "list", "-deps"}):
		return "list " + argv[len(argv)-1]
	}
	return strings.Join(argv, " ")
}

func (f *fakeGo) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	f.calls = append(f.calls, c)
	name := subcommand(c.Argv)
	if name == f.failRun {
		return proc.Result{}, errors.New("cannot start go")
	}
	if name == "vendor" && f.codes[name] == 0 {
		writeTree(f.t, c.Argv[len(c.Argv)-1], f.vendor)
	}
	return proc.Result{
		Stdout: f.outputs[name], Code: f.codes[name],
		TimedOut: f.cut[name] == "timeout", Leftover: f.cut[name] == "leftover",
	}, nil
}

// repo is a repository root whose src-go holds the files.
type repo struct {
	root     string
	goFake   *fakeGo
	out, err strings.Builder
	scratch  string
}

func newRepo(t *testing.T, files map[string]string) *repo {
	t.Helper()
	r := &repo{root: t.TempDir(), goFake: &fakeGo{codes: map[string]int{}, outputs: map[string]string{}, vendor: vendorTree, t: t}}
	writeTree(t, filepath.Join(r.root, "src-go"), files)
	return r
}

// inStep is a repository whose dependencies the gate passes.
func inStep(t *testing.T) *repo {
	t.Helper()
	files := map[string]string{"go.mod": goodGoMod, "go-deps.allowlist": goodAllowlist}
	for rel, text := range vendorTree {
		files["vendor/"+rel] = text
	}
	return newRepo(t, files)
}

func (r *repo) env(t *testing.T) Env {
	t.Helper()
	return Env{
		Stdout:  &r.out,
		Stderr:  &r.err,
		Cwd:     r.root,
		Resolve: func(p string) (string, error) { return p, nil },
		Runner:  r.goFake,
		TempDir: func() (string, error) {
			r.scratch = t.TempDir()
			return r.scratch, nil
		},
	}
}

func (r *repo) deps(t *testing.T, args ...string) ExitCode {
	t.Helper()
	return Main(args, r.env(t))
}

func (r *repo) vuln(t *testing.T, args ...string) ExitCode {
	t.Helper()
	return MainVuln(args, r.env(t))
}

func TestARepositoryInStepPasses(t *testing.T) {
	r := inStep(t)
	if code := r.deps(t); code != ExitOK {
		t.Fatalf("code %d, stderr:\n%s", code, r.err.String())
	}
	want := "GO-DEPS-OK 1 module(s) allowlisted (0 at a pseudo-version, 0 replaced), 0 keepout(s) held; go.sum verified, tidy, vendor/ in sync (2 files)\n"
	if r.out.String() != want {
		t.Fatalf("stdout = %q", r.out.String())
	}
	if r.err.Len() != 0 {
		t.Fatalf("stderr = %q", r.err.String())
	}
}

// G10: the go commands run in src-go with an environment the caller's cannot change.
func TestTheGoCommandsRunInSrcGoUnderAFixedEnvironment(t *testing.T) {
	r := inStep(t)
	t.Setenv("GOFLAGS", "-mod=vendor")
	if code := r.deps(t); code != ExitOK {
		t.Fatalf("code %d: %s", code, r.err.String())
	}
	names := make([]string, 0, len(r.goFake.calls))
	for _, c := range r.goFake.calls {
		names = append(names, subcommand(c.Argv))
		if c.Dir != filepath.Join(r.root, "src-go") {
			t.Errorf("%v ran in %s", c.Argv, c.Dir)
		}
		for _, want := range pinnedEnv {
			if !slices.Contains(c.Env, want) {
				t.Errorf("%v has no %s in %v", c.Argv, want, c.Env)
			}
		}
	}
	if !slices.Equal(names, []string{"verify", "tidy", "vendor"}) {
		t.Fatalf("ran %v", names)
	}
	if got := r.goFake.calls[1].Argv; !slices.Equal(got, []string{"go", "mod", "tidy", "-diff"}) {
		t.Fatalf("tidy argv = %v", got)
	}
}

// G10: the scratch tree go mod vendor writes is removed.
func TestTheScratchTreeIsRemoved(t *testing.T) {
	r := inStep(t)
	r.deps(t)
	if _, err := os.Stat(r.scratch); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("scratch %s left behind: %v", r.scratch, err)
	}
}

// G7, G8, G9, G11: each failure is a finding, and all of them are reported.
func TestEveryFailureIsReported(t *testing.T) {
	r := inStep(t)
	r.goFake.codes["verify"] = 1
	r.goFake.outputs["verify"] = "ex.com/a v1.0.0: dir has been modified\n"
	r.goFake.codes["tidy"] = 1
	r.goFake.outputs["tidy"] = "--- current/go.mod\n+++ tidy/go.mod\n"
	r.goFake.vendor = map[string]string{"modules.txt": vendorTree["modules.txt"], vendoredFile: "package a // changed\n"}
	if code := r.deps(t); code != ExitFailed {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{"dir has been modified", "go mod verify", "+++ tidy/go.mod", "go mod tidy", "vendor/" + vendoredFile + " differs", "go mod vendor"} {
		if !strings.Contains(r.err.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.err.String())
		}
	}
	if r.out.Len() != 0 {
		t.Fatalf("stdout = %q", r.out.String())
	}
}

func TestAFailedVendorRunIsAFinding(t *testing.T) {
	r := inStep(t)
	r.goFake.codes["vendor"] = 1
	r.goFake.outputs["vendor"] = "go: no network\n"
	if code := r.deps(t); code != ExitFailed {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(r.err.String(), "go: no network") {
		t.Fatalf("stderr = %s", r.err.String())
	}
}

func TestAnAllowlistFindingFailsTheGate(t *testing.T) {
	r := inStep(t)
	writeTree(t, filepath.Join(r.root, "src-go"), map[string]string{"go-deps.allowlist": "module\tex.com/other\twhy\n"})
	if code := r.deps(t); code != ExitFailed {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{"ex.com/a", "ex.com/other"} {
		if !strings.Contains(r.err.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.err.String())
		}
	}
}

// G1, G2: what the gate reads must be there and well formed, or it cannot judge.
func TestWhatTheGateCannotReadIsExitTwo(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no allowlist":    {"go.mod": goodGoMod},
		"bad allowlist":   {"go.mod": goodGoMod, "go-deps.allowlist": "module\tex.com/a\n"},
		"no go.mod":       {"go-deps.allowlist": goodAllowlist},
		"unparsed go.mod": {"go.mod": "module\nrequire (\n", "go-deps.allowlist": goodAllowlist},
	} {
		r := newRepo(t, files)
		if code := r.deps(t); code != ExitCannotRun {
			t.Errorf("%s: code %d", name, code)
		}
		if len(r.goFake.calls) != 0 {
			t.Errorf("%s: ran %v", name, r.goFake.calls)
		}
	}
}

func TestAGoCommandThatCannotStartIsExitTwo(t *testing.T) {
	for _, step := range []string{"verify", "tidy", "vendor"} {
		r := inStep(t)
		r.goFake.failRun = step
		if code := r.deps(t); code != ExitCannotRun {
			t.Errorf("%s: code %d", step, code)
		}
	}
}

// Issue #718: a go command the runner cut short could not judge, whatever its exit status.
func TestAGoCommandTheRunnerCutShortIsExitTwo(t *testing.T) {
	for _, step := range []string{"verify", "tidy", "vendor", listKey, "govulncheck"} {
		for _, how := range []string{"timeout", "leftover"} {
			r := keptOut(t)
			r.goFake.cut = map[string]string{step: how}
			var code ExitCode
			if step == "govulncheck" {
				code = r.vuln(t)
			} else {
				code = r.deps(t)
			}
			want := map[string]string{"timeout": "did not finish within its bound", "leftover": "left a process holding its output open"}[how]
			if code != ExitCannotRun || r.out.Len() != 0 || !strings.Contains(r.err.String(), want) {
				t.Errorf("%s %s: code %d, stdout %q, stderr %q", step, how, code, r.out.String(), r.err.String())
			}
		}
	}
}

// The runner reports a process left behind by a failed command too: vulnerabilities found by such a
// run are not judged, and the gate does not pass.
func TestAGovulncheckThatFoundSomethingAndLeftAProcessIsExitTwo(t *testing.T) {
	r := keptOut(t)
	r.goFake.codes["govulncheck"] = govulncheckFound
	r.goFake.cut = map[string]string{"govulncheck": "leftover"}
	if code := r.vuln(t); code != ExitCannotRun || !strings.Contains(r.err.String(), "left a process holding its output open") {
		t.Fatalf("code %d, stderr %q", code, r.err.String())
	}
}

func TestAScratchDirectoryThatCannotBeMadeIsExitTwo(t *testing.T) {
	r := inStep(t)
	env := r.env(t)
	env.TempDir = func() (string, error) { return "", errors.New("disk full") }
	if code := Main(nil, env); code != ExitCannotRun {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(r.err.String(), "disk full") {
		t.Fatalf("stderr = %s", r.err.String())
	}
}

// B1: the shared grammar.
func TestHelpAndBadArguments(t *testing.T) {
	r := inStep(t)
	if code := r.deps(t, "--help"); code != ExitOK || !strings.Contains(r.out.String(), "usage: qa-go-deps") {
		t.Fatalf("code %d, stdout %q", code, r.out.String())
	}
	r = inStep(t)
	if code := r.deps(t, "--bogus"); code != ExitCannotRun || !strings.Contains(r.err.String(), "usage: qa-go-deps") {
		t.Fatalf("code %d, stderr %q", code, r.err.String())
	}
	r = inStep(t)
	if code := r.vuln(t, "--help"); code != ExitOK || !strings.Contains(r.out.String(), "usage: qa-go-vuln") {
		t.Fatalf("code %d, stdout %q", code, r.out.String())
	}
	r = inStep(t)
	if code := r.vuln(t, "--root"); code != ExitCannotRun {
		t.Fatalf("code %d", code)
	}
}

func TestARootThatCannotBeResolvedIsExitTwo(t *testing.T) {
	r := inStep(t)
	env := r.env(t)
	env.Resolve = func(string) (string, error) { return "", errors.New("no such root") }
	if code := Main(nil, env); code != ExitCannotRun {
		t.Fatalf("deps code %d", code)
	}
	if code := MainVuln(nil, env); code != ExitCannotRun {
		t.Fatalf("vuln code %d", code)
	}
}

func TestTheRootComesFromTheScriptsDirectory(t *testing.T) {
	r := inStep(t)
	env := r.env(t)
	env.Cwd = t.TempDir()
	if code := Main([]string{"--scripts", filepath.Join(r.root, "scripts")}, env); code != ExitOK {
		t.Fatalf("code %d: %s", code, r.err.String())
	}
}

// V1, V3: govulncheck is the qa module's pinned tool, run over src-go.
func TestVulnRunsThePinnedGovulncheckOverSrcGo(t *testing.T) {
	r := inStep(t)
	if code := r.vuln(t); code != ExitOK {
		t.Fatalf("code %d: %s", code, r.err.String())
	}
	if len(r.goFake.calls) != 1 {
		t.Fatalf("calls = %v", r.goFake.calls)
	}
	c := r.goFake.calls[0]
	srcGo := filepath.Join(r.root, "src-go")
	if !slices.Equal(c.Argv, []string{"go", "tool", "govulncheck", "-C", srcGo, "./..."}) {
		t.Fatalf("argv = %v", c.Argv)
	}
	if c.Dir != filepath.Join(srcGo, "qa") {
		t.Fatalf("dir = %s", c.Dir)
	}
	for _, want := range vulnEnv("go1.26.12") {
		if !slices.Contains(c.Env, want) {
			t.Errorf("no %s in %v", want, c.Env)
		}
	}
	if r.out.String() != "GO-VULN-OK src-go: govulncheck under go1.26.12 found no vulnerability the code reaches\n" {
		t.Fatalf("stdout = %q", r.out.String())
	}
}

// vulnEnv is G10's environment with the toolchain go.mod pins in place of the installed one (V3).
func vulnEnv(toolchain string) []string {
	env := slices.Clone(pinnedEnv)
	env[slices.Index(env, "GOTOOLCHAIN=local")] = "GOTOOLCHAIN=" + toolchain
	return env
}

// V3 (issue #626): govulncheck judges the standard library of the Go it runs on, so it runs on
// the toolchain src-go/go.mod pins, the one CI and go-qa build with, never the machine's own.
func TestVulnRunsOnTheToolchainGoModPins(t *testing.T) {
	r := inStep(t)
	writeTree(t, filepath.Join(r.root, "src-go"), map[string]string{"go.mod": strings.Replace(goodGoMod, "go1.26.12", "go1.30.7", 1)})
	if code := r.vuln(t); code != ExitOK {
		t.Fatalf("code %d: %s", code, r.err.String())
	}
	env := r.goFake.calls[0].Env
	if !slices.Contains(env, "GOTOOLCHAIN=go1.30.7") || slices.Contains(env, "GOTOOLCHAIN=local") {
		t.Fatalf("env = %v", env)
	}
	if !strings.Contains(r.out.String(), "under go1.30.7 ") {
		t.Fatalf("stdout = %q", r.out.String())
	}
	if !r.goFake.calls[0].Merge {
		t.Error("govulncheck's stderr is not merged into its output, so its report would lose its order")
	}
	// The pinned toolchain is this run's alone: G10's environment, which qa-go-deps and every
	// later go command read, still names the installed toolchain.
	if !slices.Contains(goEnv, "GOTOOLCHAIN=local") {
		t.Fatalf("goEnv changed by the vuln run: %v", goEnv)
	}
}

// V3: with no toolchain line there is no pinned Go to judge, and with no readable go.mod nothing
// says which: the gate could not judge, and govulncheck is not run on some other Go instead.
func TestVulnWithNoPinnedToolchainIsExitTwo(t *testing.T) {
	for name, goMod := range map[string]string{
		"no toolchain line": strings.Replace(goodGoMod, "toolchain go1.26.12\n", "", 1),
		"unparsable":        "module\n",
	} {
		r := inStep(t)
		writeTree(t, filepath.Join(r.root, "src-go"), map[string]string{"go.mod": goMod})
		if code := r.vuln(t); code != ExitCannotRun {
			t.Errorf("%s: code %d", name, code)
		}
		if len(r.goFake.calls) != 0 || r.out.Len() != 0 || !strings.Contains(r.err.String(), "go.mod") {
			t.Errorf("%s: calls %v, stdout %q, stderr %q", name, r.goFake.calls, r.out.String(), r.err.String())
		}
	}
	r := inStep(t)
	if err := os.Remove(filepath.Join(r.root, "src-go", "go.mod")); err != nil {
		t.Fatal(err)
	}
	if code := r.vuln(t); code != ExitCannotRun || len(r.goFake.calls) != 0 {
		t.Fatalf("no go.mod: code %d, calls %v", code, r.goFake.calls)
	}
}

// V2: a vulnerability found is a failure; anything else govulncheck says is "cannot judge". Each
// verdict names the Go it judged.
func TestVulnStatuses(t *testing.T) {
	for code, want := range map[int]ExitCode{3: ExitFailed, 1: ExitCannotRun, 2: ExitCannotRun} {
		r := inStep(t)
		r.goFake.codes["govulncheck"] = code
		r.goFake.outputs["govulncheck"] = "Vulnerability #1: GO-2026-0001\n"
		if got := r.vuln(t); got != want {
			t.Errorf("govulncheck status %d: exit %d, want %d", code, got, want)
		}
		if !strings.Contains(r.err.String(), "GO-2026-0001") || r.out.Len() != 0 {
			t.Errorf("status %d: stdout %q, stderr %q", code, r.out.String(), r.err.String())
		}
		if !strings.Contains(r.err.String(), "under go1.26.12") {
			t.Errorf("status %d: stderr names no toolchain: %q", code, r.err.String())
		}
	}
}

func TestVulnThatCannotStartIsExitTwo(t *testing.T) {
	r := inStep(t)
	r.goFake.failRun = "govulncheck"
	if code := r.vuln(t); code != ExitCannotRun {
		t.Fatalf("code %d", code)
	}
}

// G7, G8, G9: a go command that could not reach the module proxy (an offline cold cache) could
// not judge, so the gate is exit 2 and says so; it is not reported as "not tidy".
func TestAGoCommandThatCannotReachTheProxyIsExitTwo(t *testing.T) {
	for _, out := range []string{
		"go: charm.land/bubbles/v2@v2.2.1: module lookup disabled by GOPROXY=off\n",
		"go: example: Get \"https://proxy.golang.org/x/@v/list\": dial tcp: lookup proxy.golang.org: no such host\n",
		"go: example: Get \"https://proxy.golang.org/x\": proxyconnect tcp: dial tcp 127.0.0.1:9: connect: connection refused\n",
	} {
		for _, step := range []string{"verify", "tidy", "vendor"} {
			r := inStep(t)
			r.goFake.codes[step] = 1
			r.goFake.outputs[step] = out
			if code := r.deps(t); code != ExitCannotRun {
				t.Errorf("%s with %q: code %d, want %d", step, out, code, ExitCannotRun)
			}
			if !strings.Contains(r.err.String(), "could not judge") || strings.Contains(r.err.String(), "not tidy") {
				t.Errorf("%s with %q: stderr %s", step, out, r.err.String())
			}
		}
	}
}

// A checksum mismatch is a finding, whatever else the output says.
func TestAChecksumMismatchIsAFindingNotUnreachable(t *testing.T) {
	r := inStep(t)
	r.goFake.codes["tidy"] = 1
	r.goFake.outputs["tidy"] = "verifying ex.com/a@v1.0.0: checksum mismatch\nSECURITY ERROR\nThis download does NOT match the one reported by the checksum server.\n"
	if code := r.deps(t); code != ExitFailed {
		t.Fatalf("code %d", code)
	}
}

// A definite finding outranks a step that could not judge: the gate is exit 1 and names both.
func TestADefiniteFindingOutranksAStepThatCouldNotJudge(t *testing.T) {
	r := inStep(t)
	writeTree(t, filepath.Join(r.root, "src-go"), map[string]string{"go-deps.allowlist": "module\tex.com/other\twhy\n"})
	r.goFake.codes["verify"] = 1
	r.goFake.outputs["verify"] = "go: module lookup disabled by GOPROXY=off\n"
	if code := r.deps(t); code != ExitFailed {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{"ex.com/other", "could not judge"} {
		if !strings.Contains(r.err.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.err.String())
		}
	}
}

// N1: go mod verify checks the module cache against the hashes recorded when each module was
// downloaded; go.sum is checked by tidy and vendor. The wording says what it checks.
func TestAFailedVerifySaysWhatItChecks(t *testing.T) {
	r := inStep(t)
	r.goFake.codes["verify"] = 1
	r.goFake.outputs["verify"] = "ex.com/a v1.0.0: dir has been modified\n"
	r.deps(t)
	if !strings.Contains(r.err.String(), "changed since it was downloaded") || strings.Contains(r.err.String(), "does not match go.sum") {
		t.Fatalf("stderr = %s", r.err.String())
	}
}
