package ftpcamera

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// loopPath is a path below a symbolic link that points at itself: stat of it fails with ELOOP
// whoever runs the test, and nothing is "not there" about it.
func loopPath(t *testing.T, rest string) string {
	t.Helper()
	loop := filepath.Join(t.TempDir(), "loop")
	selfLink(t, loop)
	return filepath.Join(loop, rest)
}

func TestIsDirAndIsRegularTellAbsenceFromAFailureToLook(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	writeFile(t, file, "x")
	for _, c := range []struct {
		name         string
		path         string
		dir, regular bool
	}{
		{"a directory", dir, true, false},
		{"a file", file, false, true},
		{"an absent path", filepath.Join(dir, "none"), false, false},
		{"a path under a file", filepath.Join(file, "x"), false, false},
	} {
		if got, err := isDir(c.path); err != nil || got != c.dir {
			t.Errorf("isDir of %s = %v, %v", c.name, got, err)
		}
		if got, err := isRegular(c.path); err != nil || got != c.regular {
			t.Errorf("isRegular of %s = %v, %v", c.name, got, err)
		}
	}
	bad := loopPath(t, "x")
	if _, err := isDir(bad); err == nil || !strings.Contains(err.Error(), bad) {
		t.Errorf("isDir of a path that cannot be looked at: %v", err)
	}
	if _, err := isRegular(bad); err == nil || !strings.Contains(err.Error(), bad) {
		t.Errorf("isRegular of a path that cannot be looked at: %v", err)
	}
}

// A directory a mode needs that cannot be looked at is refused with the reason, not reported
// as not found.
func TestModesSayWhenADirectoryCannotBeLookedAt(t *testing.T) {
	for _, mode := range []string{"--sort", "--prune", "--push", "--copy-preflight"} {
		k := remoteKit(t)
		up := loopPath(t, "up")
		k.fake.On([]string{"getent", "passwd", "camera"}, execx.Result{Stdout: []byte("camera:x:1001:1001:Camera:" + up + ":/sbin/nologin\n")})
		k.wantCode(k.run(mode), term.ExitFailure)
		k.wantErr("ERROR: " + up + " cannot be looked at: ")
		if strings.Contains(k.err.String(), "not found") {
			t.Errorf("%s: a failure to look was reported as absence:\n%s", mode, k.err.String())
		}
	}
}

func TestHotspotSaysWhenTheConfigCannotBeLookedAt(t *testing.T) {
	k := newKit(t)
	k.config = loopPath(t, "config")
	k.wantCode(k.run("--hotspot"), term.ExitFailure)
	k.wantErr("ERROR: " + k.config + " cannot be looked at: ")
}

// The two reports with nothing to fail on say why they have nothing.
func TestSummaryAndAdvisorySayWhenTheUploadDirectoryCannotBeLookedAt(t *testing.T) {
	k := newKit(t)
	s := &session{c: newCLI(k.app().Env)}
	s.c.upload = loopPath(t, "up")
	s.landingAdvisory()
	s.uploadSummary()
	got := k.err.String()
	if strings.Count(got, s.c.upload+" cannot be looked at: ") != 2 {
		t.Errorf("each report names the failure:\n%s", got)
	}
}

// An arrival that cannot be looked at is neither sorted nor taken for one that vanished.
func TestAnArrivalThatCannotBeLookedAtIsAnError(t *testing.T) {
	k := newKit(t)
	k.path("exiftool")
	s := &session{c: newCLI(k.app().Env), start: testStart}
	s.c.upload = k.upload
	path := loopPath(t, "A.JPG")
	if err := s.handle(context.Background(), upload{path: path}); err != nil {
		t.Fatal(err)
	}
	if s.tally.errored != 1 {
		t.Errorf("errored = %d, want 1", s.tally.errored)
	}
	k.wantErr(path + " cannot be looked at: ")
	s.c.opts.async = true
	s.notSorted(path)
	if !s.tally.unsorted[path] {
		t.Error("an upload that cannot be looked at is not counted as left for --sort")
	}
}
