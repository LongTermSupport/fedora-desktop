package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
)

// Plan 00266 Task B.2: a record is restored only in a real checkout: a git work tree (its
// directory or one above it holds .git), not a symbolic link, and not the home directory or one
// above it. restore --check says each refusal, and restore starts none of them.
func TestRestoreRefusesARecordWhoseDirectoryIsNotACheckout(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	restoreOn(h, true)
	good := realDir(t, h, "good")
	sub := filepath.Join(good, "sub")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(h.root, "plain")
	if err := os.MkdirAll(plain, 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(h.root, "link")
	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}
	home := h.env["HOME"]
	h.write("home/.git/HEAD", "ref: refs/heads/main\n")
	h.write("home/notes/README", "a directory of a HOME that is a git repository\n")
	up := filepath.Join(h.root, "up")
	if err := os.Symlink(h.root, up); err != nil {
		t.Fatal(err)
	}
	for _, rec := range []registry.Record{
		{Name: "ccy-good", Dir: good},
		{Name: "ccy-sub", Dir: sub},
		{Name: "ccy-plain", Dir: plain},
		{Name: "ccy-link", Dir: link},
		{Name: "ccy-home", Dir: home},
		{Name: "ccy-root", Dir: "/"},
		{Name: "ccy-up", Dir: filepath.Join(up, "home")},
		{Name: "ccy-notes", Dir: filepath.Join(home, "notes")},
	} {
		rec.Launcher, rec.Prefix, rec.Restore, rec.Compose = "/launch/ccy", "ccy", true, "declined"
		record(t, h, rec)
	}
	exitCodeIs(t, h.run("restore", "--check"), 1, h)
	want := "ccy-good RESTORABLE\nccy-home UNRESTORABLE checkout-refused\nccy-link UNRESTORABLE checkout-refused\n" +
		"ccy-notes UNRESTORABLE checkout-refused\nccy-plain UNRESTORABLE checkout-refused\n" +
		"ccy-root UNRESTORABLE checkout-refused\nccy-sub RESTORABLE\nccy-up UNRESTORABLE checkout-refused\n"
	if h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
	contains(t, "why", h.stderr(),
		"ccy-plain cannot be restored: its directory "+plain+" is not in a git work tree",
		"ccy-link cannot be restored: its directory "+link+" is a symbolic link",
		"ccy-home cannot be restored: its directory "+home+" is the home directory or above it",
		"ccy-root cannot be restored: its directory / is the home directory or above it",
		"ccy-up cannot be restored: its directory "+filepath.Join(up, "home")+" is the home directory or above it",
		"ccy-notes cannot be restored: its directory "+filepath.Join(home, "notes")+" is not in a git work tree")
	h.errOut.Reset()
	h.out.Reset()
	exitCodeIs(t, h.run("restore"), 1, h)
	if calls := startedSessions(h); len(calls) != 2 {
		t.Fatalf("started %d sessions; want ccy-good and ccy-sub alone", len(calls))
	}
}

// Plan 00266 Task B.2: with no HOME a record's place cannot be judged against it, so it is
// refused, never passed.
func TestRestoreRefusesARecordWhenHomeIsNotSet(t *testing.T) {
	checkout := t.TempDir()
	if err := os.Mkdir(filepath.Join(checkout, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	a := &App{Getenv: func(string) string { return "" }}
	plan := a.recordRefusal(registry.Record{Name: "ccy-a", Dir: checkout}, "the record")
	if plan.why != whyCheckoutRefused || !strings.Contains(plan.sentence, "its directory "+checkout+" could not be judged: HOME is not set") {
		t.Fatalf("plan %+v", plan)
	}
}

// Plan 00266 Task B.2: a record's --token is a token's name in the pool, never a path: a record
// naming a path is refused, and no file at that path is looked at.
func TestRestoreRefusesARecordWhoseTokenIsAPath(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	restoreOn(h, true)
	a := realDir(t, h, "a")
	h.write("elsewhere/x.token", "secret\n")
	path := filepath.Join(h.root, "elsewhere", "x.token")
	for name, token := range map[string]string{"ccy-path": path, "ccy-dots": ".."} {
		record(t, h, registry.Record{
			Name: name, Dir: a, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true, Compose: "declined",
			Args: []string{"--token", token},
		})
	}
	exitCodeIs(t, h.run("restore", "--check"), 1, h)
	if want := "ccy-dots UNRESTORABLE token-not-a-name\nccy-path UNRESTORABLE token-not-a-name\n"; h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
	contains(t, "why", h.stderr(), "ccy-path cannot be restored: its --token "+path+
		" is not a token's name (a token name is letters, digits, _ and - only)")
}
