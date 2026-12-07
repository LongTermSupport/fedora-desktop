package checkoutguards

import (
	"context"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/playlock"
)

// lockRig is a playlock.Waiter over a scratch runtime directory. The lock is free whenever this
// test takes it, so its sleep is never reached and refuses if it is.
type lockRig struct {
	w   *playlock.Waiter
	dir string
}

func newLockRig(t *testing.T) *lockRig {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "run")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 16, 12, 0, 5, 0, time.UTC)
	return &lockRig{dir: dir, w: &playlock.Waiter{
		RuntimeDir: dir, UID: os.Getuid(), GID: os.Getgid(), PID: 4321,
		Now:   func() time.Time { return at },
		Sleep: func(context.Context, time.Duration) error { return errors.New("the free lock was waited for") },
	}}
}

// lockPy runs this repository's helpers/play_lock/lock.py as run.bash does, for this test's user
// and runtime directory.
func lockPy(t *testing.T, r *lockRig, sub string, files []*os.File, env []string) (execx.Result, error) {
	t.Helper()
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	return execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "python3", Args: []string{"-P", "-m", "helpers.play_lock.lock", sub, "--user", me.Username},
		Env: append([]string{"PYTHONPATH=" + root, "XDG_RUNTIME_DIR=" + r.dir}, env...), Unset: []string{playlock.FDEnv},
		Dir: root, ExtraFiles: files,
	})
}

// The lock is lock.py's: the same path, and a hold delegated from Go is one run.bash's
// `lock.py held` proves, so the play it runs goes on inside the hold instead of exiting 75.
// fedora-desktop's Python lock and ccy's Go lock are one protocol, held here.
func TestTheHelperRunBashAsksFindsTheSameLockAndAcceptsTheDelegatedHold(t *testing.T) {
	r := newLockRig(t)
	res, err := lockPy(t, r, "path", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(res.Stdout)); got != filepath.Join(r.dir, playlock.Name) {
		t.Errorf("lock.py path %q, Go uses %q", got, filepath.Join(r.dir, playlock.Name))
	}
	lock, err := r.w.Take(t.Context(), "ccy-teams apply alpha", time.Minute, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if relErr := lock.Release(); relErr != nil {
			t.Error(relErr)
		}
	}()
	files, env := lock.Delegate()
	if _, err = lockPy(t, r, "held", files, env); err != nil {
		t.Fatalf("lock.py held refused the delegated hold: %v", err)
	}
	_, err = lockPy(t, r, "held", nil, []string{playlock.FDEnv + "=3"})
	if ee, ok := errors.AsType[*execx.ExitError](err); !ok || ee.Code != 3 {
		t.Errorf("with no descriptor handed down, lock.py held gave %v, want exit 3", err)
	}
}
