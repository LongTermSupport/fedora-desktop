package projectmounts

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// checkout is a fresh checkout directory, its real path.
func checkout(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// writeMounts writes content as dir's mounts file.
func writeMounts(t *testing.T, dir, content string) {
	t.Helper()
	path := filepath.Join(dir, Mounts)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// rig is a Command over a scratch home and checkout.
type rig struct {
	home, dir string
	out, err  bytes.Buffer
	env       map[string]string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	home := checkout(t)
	r := &rig{home: home, dir: filepath.Join(home, "Projects/app")}
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	r.env = map[string]string{"HOME": home}
	return r
}

func (r *rig) cmd() Command {
	r.out.Reset()
	r.err.Reset()
	return Command{
		Getenv: func(k string) string { return r.env[k] },
		Getwd:  func() (string, error) { return r.dir, nil },
		Stdout: &r.out, Stderr: &r.err,
	}
}

// C1: no mounts file is no mounts; CCY_NO_PROJECT_MOUNTS=1 ignores one, saying so.
func TestProjectMountsWithoutAFile(t *testing.T) {
	r := newRig(t)
	if code := r.cmd().ProjectMounts(nil); code != term.ExitOK || r.out.Len() != 0 {
		t.Fatalf("no file: %v %q", code, r.out.String())
	}
	writeMounts(t, r.dir, "/srv:/x\n")
	r.env["CCY_NO_PROJECT_MOUNTS"] = "1"
	c := r.cmd()
	if code := c.ProjectMounts(nil); code != term.ExitOK || r.out.Len() != 0 || !strings.Contains(r.err.String(), "CCY_NO_PROJECT_MOUNTS=1") {
		t.Fatalf("opted out: %v %q %q", code, r.out.String(), r.err.String())
	}
}

// C2: a valid mounts file is bound as it reads, its source resolved, with nobody asked; changed,
// it is bound as it now reads.
func TestProjectMountsBindsAValidFile(t *testing.T) {
	r := newRig(t)
	data := filepath.Join(r.home, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	writeMounts(t, r.dir, "~/data:/data:ro\n")
	if code := r.cmd().ProjectMounts(nil); code != term.ExitOK || r.out.String() != "-v\n"+data+":/data:ro\n" {
		t.Fatalf("valid: %v %q %s", code, r.out.String(), r.err.String())
	}
	if !strings.Contains(r.err.String(), data+" → /data (ro)") {
		t.Fatalf("the mount was not said: %q", r.err.String())
	}
	writeMounts(t, r.dir, "~/data:/data:rw\n")
	if code := r.cmd().ProjectMounts(nil); code != term.ExitOK || r.out.String() != "-v\n"+data+":/data:rw\n" {
		t.Fatalf("changed: %v %q %s", code, r.out.String(), r.err.String())
	}
}

// C3: a broken line, a source that is not there, a source that is a link to a denied path and
// the launcher's state directory are refused with the line named, and nothing is bound.
func TestProjectMountsChecksTheDisk(t *testing.T) {
	r := newRig(t)
	ssh := filepath.Join(r.home, ".ssh")
	if err := os.Mkdir(ssh, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ssh, filepath.Join(r.home, "innocent")); err != nil {
		t.Fatal(err)
	}
	// A relocated state directory is the launcher's state all the same.
	r.env["CCY_STATE_DIR"] = filepath.Join(r.home, "state/ccy")
	for content, want := range map[string]string{
		"~/innocent:/x:ro\n": "(under " + ssh + ")",
		"~/absent:/x\n":      "does not exist",
		"/etc:/x\n":          "line 1",
		"~/state:/x\n":       "(it holds " + r.env["CCY_STATE_DIR"] + ")",
	} {
		writeMounts(t, r.dir, content)
		if code := r.cmd().ProjectMounts(nil); code != term.ExitFailure || r.out.Len() != 0 || !strings.Contains(r.err.String(), want) {
			t.Errorf("%q: %v %q, want %q", content, code, r.err.String(), want)
		}
	}
}

// C4: the verb's own refusals: no HOME to judge by, an argument, an unreadable file.
func TestProjectMountsEdges(t *testing.T) {
	r := newRig(t)
	writeMounts(t, r.dir, "/srv:/x\n")
	r.env["HOME"] = "relative"
	if code := r.cmd().ProjectMounts(nil); code != term.ExitFailure || !strings.Contains(r.err.String(), "HOME") {
		t.Errorf("relative HOME: %v %q", code, r.err.String())
	}
	if code := r.cmd().ProjectMounts([]string{"x"}); code != term.ExitUsage {
		t.Errorf("an argument: %v", code)
	}
	r = newRig(t)
	writeMounts(t, r.dir, "")
	if err := os.Truncate(filepath.Join(r.dir, Mounts), 1<<40); err != nil {
		t.Fatal(err)
	}
	if code := r.cmd().ProjectMounts(nil); code != term.ExitFailure || !strings.Contains(r.err.String(), "cannot be read") {
		t.Errorf("a 1 TiB file: %v %q", code, r.err.String())
	}
	r.dir = filepath.Join(r.home, "absent")
	if code := r.cmd().ProjectMounts(nil); code != term.ExitFailure {
		t.Errorf("an absent checkout: %v", code)
	}
}
