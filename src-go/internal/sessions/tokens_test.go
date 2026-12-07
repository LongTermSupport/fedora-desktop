package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccylaunch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
)

// The production reader finds a launch's token file as the launcher does (claude-yolo, "Token
// name provided"): a name is the first of <dir>/<name>.*.token in byte order, a regular file,
// matched literally, never as a pattern. A value with a slash is no pool name, so it names no
// file here, even one that exists (restore refuses it first as token-not-a-name).
func TestLaunchFileIsTheLaunchersChoice(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".claude-tokens", "ccy", "tokens")
	if err := os.MkdirAll(filepath.Join(dir, "gone.2030-01-01.token"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"work.2031-05-01.token", "work.2030-06-01.token", "workday.2029-01-01.token", "w*.2029-01-01.token"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l := launchTokens{front: ccylaunch.Front{Environ: []string{"HOME=" + home}}}
	for token, want := range map[string]string{
		"work":    filepath.Join(dir, "work.2030-06-01.token"),
		"workday": filepath.Join(dir, "workday.2029-01-01.token"),
		"w*":      filepath.Join(dir, "w*.2029-01-01.token"),
		"wor":     "",
		"gone":    "",
		"nobody":  "",
		filepath.Join(dir, "work.2031-05-01.token"):   "",
		filepath.Join(dir, "absent.2031-05-01.token"): "",
		"../tokens/work": "",
	} {
		got, found, err := l.LaunchFile(token)
		if err != nil || got != want || found != (want != "") {
			t.Errorf("%s: %q %v %v, want %q", token, got, found, err, want)
		}
	}
	if got, found, err := (launchTokens{front: ccylaunch.Front{Environ: []string{"HOME=" + t.TempDir()}}}).LaunchFile("work"); found || err != nil {
		t.Errorf("no token directory: %q %v", got, err)
	}
}

// A token file that cannot be looked at (a symlink loop) is a failure to look, not a token that
// is not in the pool: the launch's own stat of it would fail the same way.
func TestLaunchFileOfAnUnreadableTokenIsAnError(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".claude-tokens", "ccy", "tokens")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("work.2031-05-01.token", filepath.Join(dir, "work.2031-05-01.token")); err != nil {
		t.Fatal(err)
	}
	l := launchTokens{front: ccylaunch.Front{Environ: []string{"HOME=" + home}}}
	got, found, err := l.LaunchFile("work")
	if err == nil || found || !errors.Is(err, syscall.ELOOP) {
		t.Fatalf("got %q %v %v", got, found, err)
	}
}

func TestTokenRefusalOfAnUnreadableTokenIsACheckFailureNotMissing(t *testing.T) {
	h := newHarness(t)
	h.tokens.failed = map[string]error{"work": syscall.ELOOP}
	rec := registry.Record{Name: "s", Prefix: prefixCcy, Args: []string{"--token", "work"}}
	plan := h.app.tokenRefusal(t.Context(), rec, "/r/s")
	if plan.why != whyTokenCheckFailed || !strings.Contains(plan.sentence, "work") {
		t.Fatalf("got %+v", plan)
	}
}

// The production reader asks the launch's own reader (ccylaunch.Front.TokenUsability), wired
// from this process's environment; a pool it cannot read is usage unknown, never a fault.
func TestUsabilityIsTheLaunchsReader(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{Runner: &execx.Fake{}}
	app.wireTokens()
	u := app.Tokens.Usability(t.Context(), filepath.Join(os.Getenv("HOME"), "work.2099-01-01.token"))
	if u.State != ccylaunch.UsageUnknown || !strings.Contains(u.Reason, "no token directory") {
		t.Fatalf("got %+v", u)
	}
}
