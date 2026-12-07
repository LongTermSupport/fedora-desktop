package vmtest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// The host-only gate (E30; SPEC-vmtest.md section 6): the acceptance case first, so every
// refusal is a change from a known-good baseline, then one spoiled input per case, with B6 (a
// literal line match) and B7 (a regular file).

const (
	hostOnlyID      = "server-github-token"
	plantedToken    = "planted-UNIQUE-value-0123456789"
	passphraseValue = "correct-horse-battery-staple-UNIQUE"
)

type gateCase struct {
	k    *kit
	l    *lab
	cr   credentials
	from string
}

func newGateCase(t *testing.T) *gateCase {
	t.Helper()
	k := newKit(t)
	k.write(allowlistFile, "server-fast-provision\n")
	k.write(hostOnlyFile, hostOnlyID+"\n")
	dir := t.TempDir()
	g := &gateCase{k: k, l: &lab{paths: newPaths(k.environment())}, cr: credentials{
		account:   "throwaway-lab-user",
		tokenFile: filepath.Join(dir, "gh-token"),
		ppFile:    filepath.Join(dir, "ssh-pass"),
	}}
	for path, body := range map[string]string{g.cr.tokenFile: plantedToken + "\n", g.cr.ppFile: passphraseValue + "\n"} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

func (g *gateCase) check() error {
	g.k.env["VMTEST_FROM_BRIDGE"] = g.from
	return newCLI(g.k.environment()).hostOnlyPreflight(g.l, hostOnlyID, g.cr)
}

func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// E30: the acceptance case, first.
func TestE30APreparedHostOnlyRunIsPermitted(t *testing.T) {
	g := newGateCase(t)
	if err := g.check(); err != nil {
		t.Fatalf("refused: %v", err)
	}
	chmod(t, g.cr.tokenFile, 0o400)
	if err := g.check(); err != nil {
		t.Fatalf("a 0400 token was refused: %v", err)
	}
}

// E30: every spoiled input refuses, with a message that names it and never a secret.
func TestE30HostOnlyRefusals(t *testing.T) {
	cases := []struct {
		name  string
		spoil func(t *testing.T, g *gateCase)
		want  string
	}{
		{"launched by the bridge", func(_ *testing.T, g *gateCase) { g.from = "1" }, "launched by the bridge"},
		{"absent from the host-only list", func(_ *testing.T, g *gateCase) { g.k.write(hostOnlyFile, "something-else\n") }, "is not in the deployed host-only list"},
		{"a missing host-only list", func(t *testing.T, g *gateCase) {
			t.Helper()
			if err := os.Remove(g.k.path(hostOnlyFile)); err != nil {
				t.Fatal(err)
			}
		}, "is not in the deployed host-only list"},
		{"a pattern, not the id (B6)", func(_ *testing.T, g *gateCase) { g.k.write(hostOnlyFile, "server-github-.*\n") }, "is not in the deployed host-only list"},
		{"on both lists", func(_ *testing.T, g *gateCase) {
			g.k.write(allowlistFile, "server-fast-provision\n"+hostOnlyID+"\n")
		}, "on both the bridge allowlist and the host-only list"},
		{"no account", func(_ *testing.T, g *gateCase) { g.cr.account = "" }, "needs --github-account"},
		{"no token file", func(_ *testing.T, g *gateCase) { g.cr.tokenFile = "" }, "needs --github-token-file"},
		{"no passphrase file", func(_ *testing.T, g *gateCase) { g.cr.ppFile = "" }, "needs --github-ssh-passphrase-file"},
		{"an unreadable token file", func(_ *testing.T, g *gateCase) { g.cr.tokenFile += "-absent" }, "is not readable"},
		{"a token path that cannot be looked at", func(t *testing.T, g *gateCase) {
			t.Helper()
			loop := g.cr.tokenFile + "-loop"
			if err := os.Symlink(loop, loop); err != nil {
				t.Fatal(err)
			}
			g.cr.tokenFile = loop
		}, "cannot be looked at"},
		{"an empty token file", func(t *testing.T, g *gateCase) {
			t.Helper()
			if err := os.WriteFile(g.cr.tokenFile, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, "is empty"},
		{"an empty passphrase file", func(t *testing.T, g *gateCase) {
			t.Helper()
			if err := os.WriteFile(g.cr.ppFile, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, "is empty"},
		{"a world-readable token", func(t *testing.T, g *gateCase) {
			t.Helper()
			chmod(t, g.cr.tokenFile, 0o644)
		}, "is mode 644"},
		{"a group-readable passphrase", func(t *testing.T, g *gateCase) {
			t.Helper()
			chmod(t, g.cr.ppFile, 0o640)
		}, "is mode 640"},
		{"a directory for a secret (B7)", func(t *testing.T, g *gateCase) {
			t.Helper()
			g.cr.tokenFile = t.TempDir()
			chmod(t, g.cr.tokenFile, 0o600)
		}, "is not a regular file"},
		{"an account outside the grammar", func(_ *testing.T, g *gateCase) { g.cr.account = "user; rm -rf ~" }, "is not a GitHub username"},
		{"a trailing hyphen", func(_ *testing.T, g *gateCase) { g.cr.account = "user-" }, "is not a GitHub username"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGateCase(t)
			tc.spoil(t, g)
			err := g.check()
			if err == nil {
				t.Fatal("permitted")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %q, want it to say %q", err, tc.want)
			}
			if strings.Contains(err.Error(), plantedToken) || strings.Contains(err.Error(), passphraseValue) {
				t.Fatalf("the refusal echoes a secret: %q", err)
			}
		})
	}
}

// E45: a transcript or console that cannot be looked at is told from one that is not there.
func TestE45ScrubNamesAnArtefactItCannotLookAt(t *testing.T) {
	k := newKit(t)
	k.write(scrubLibrary, "lib\n")
	k.write(scrubFront, "front\n")
	dir := t.TempDir()
	loop := filepath.Join(dir, "transcript.log")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	k.fake.On([]string{"bash"}, execx.Result{})
	c := newCLI(k.environment())
	l := &lab{paths: newPaths(k.environment())}
	err := c.scrub(context.Background(), l, credentials{}, dir, loop, filepath.Join(dir, "console.log"))
	if err == nil || !strings.Contains(err.Error(), "cannot be looked at") || strings.Contains(err.Error(), "is missing") {
		t.Fatalf("transcript: %v", err)
	}
	transcript := filepath.Join(dir, "t2.log")
	console := filepath.Join(dir, "console2.log")
	if err := os.WriteFile(transcript, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(console, console); err != nil {
		t.Fatal(err)
	}
	err = c.scrub(context.Background(), l, credentials{}, dir, transcript, console)
	if err == nil || !strings.Contains(err.Error(), "cannot be looked at") {
		t.Fatalf("console: %v", err)
	}
}
