package diskalert

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/diskspace"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const gib = uint64(1) << 30

// Two local writable filesystems: / and /data disk (escaped in the table).
const mountinfo = `22 1 0:33 /root / rw,relatime shared:1 - btrfs /dev/nvme0n1p3 rw,subvol=/root
24 22 259:4 / /data\040disk rw,relatime shared:3 - ext4 /dev/sda1 rw
26 22 0:40 / /tmp rw,nosuid shared:5 - tmpfs tmpfs rw
`

// home is the fake desktop user's home, in the placeholder form the secret scan admits.
const home = "/home/<user>"

const statePath = home + "/.local/state/fedora-desktop/disk-alert.json"

var start = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// world is the fake machine: the mount table, each filesystem, the state file, the clock and
// the programs run (gdbus for the notification server, notify-send for the notice).
type world struct {
	fake    *execx.Fake
	files   map[string]string
	spaces  map[string]diskspace.Space
	now     time.Time
	written map[string]string
	errOut  bytes.Buffer
}

func newWorld() *world {
	w := &world{
		fake:    &execx.Fake{},
		files:   map[string]string{diskspace.MountInfo: mountinfo},
		spaces:  map[string]diskspace.Space{"/": used(50), "/data disk": used(10)},
		now:     start,
		written: map[string]string{},
	}
	w.notifier(true)
	w.fake.On([]string{"notify-send"}, execx.Result{})
	return w
}

// notifierQuestion is the whole argv of the one bus question: a wrong destination, path, method
// or name matches no rule, so the fake refuses it and the run fails.
var notifierQuestion = []string{
	"gdbus", "call", "--session", "--dest", "org.freedesktop.DBus", "--object-path", "/org/freedesktop/DBus",
	"--method", "org.freedesktop.DBus.NameHasOwner", "org.freedesktop.Notifications",
}

// notifier says whether the session bus has a notification server: GNOME Shell holds the name
// only while someone is logged in to a desktop.
func (w *world) notifier(present bool) {
	answer := "(false,)\n"
	if present {
		answer = "(true,)\n"
	}
	w.fake.On(notifierQuestion, execx.Result{Stdout: []byte(answer)})
}

// used is a 100 GiB filesystem with pct percent of it used.
func used(pct uint64) diskspace.Space {
	return diskspace.Space{Total: 100 * gib, Free: (100 - pct) * gib}
}

func (w *world) env() Env {
	return Env{
		Runner: w.fake,
		Stderr: &w.errOut,
		ReadFile: func(name string) ([]byte, error) {
			text, ok := w.files[name]
			if !ok {
				return nil, fs.ErrNotExist
			}
			return []byte(text), nil
		},
		WriteFile: func(name string, data []byte) error {
			w.written[name] = string(data)
			w.files[name] = string(data)
			return nil
		},
		Statfs: func(path string) (diskspace.Space, error) {
			s, ok := w.spaces[path]
			if !ok {
				return diskspace.Space{}, errors.New("statfs " + path + ": no such filesystem")
			}
			return s, nil
		},
		Getenv: func(name string) string {
			return map[string]string{"HOME": home}[name]
		},
		Now: func() time.Time { return w.now },
	}
}

// run judges the disks once at the default threshold.
func (w *world) run(t *testing.T) term.ExitCode {
	t.Helper()
	return App{Env: w.env()}.Run(context.Background(), []string{"--threshold", "85"})
}

func (w *world) notices() []string {
	var got []string
	for _, c := range w.fake.Calls() {
		if c.Name == "notify-send" {
			got = append(got, c.Line())
		}
	}
	return got
}

func TestEightyFivePercentNotifiesAndEightyFourDoesNotPerFilesystem(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(85)
	w.spaces["/data disk"] = used(84)
	if code := w.run(t); code != term.ExitOK {
		t.Fatalf("exit %d; stderr %q", code, w.errOut.String())
	}
	got := w.notices()
	if len(got) != 1 || !strings.Contains(got[0], "/ is 85% full") {
		t.Fatalf("want one notice, for /; got %q", got)
	}
	if strings.Contains(got[0], "data disk") {
		t.Fatalf("84%% must not notify: %q", got)
	}
	if !strings.Contains(w.errOut.String(), "/ is 85% full (15.0 GiB free of 100.0 GiB)") {
		t.Fatalf("the journal line names the filesystem, its use and its free space: %q", w.errOut.String())
	}
}

func TestAShareJustUnderTheLineDoesNotNotify(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = diskspace.Space{Total: 10000 * gib, Free: 1599 * gib}
	w.run(t)
	if got := w.notices(); len(got) != 0 {
		t.Fatalf("84.01%% used is under an 85%% line: %q", got)
	}
}

func TestEveryRunJournalsWhatItJudged(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(90)
	w.run(t)
	if !strings.Contains(w.errOut.String(), "2 of 2 filesystems judged, 1 at or over 85%\n") {
		t.Fatalf("a run says how many it judged: %q", w.errOut.String())
	}
	w = newWorld()
	w.run(t)
	if !strings.Contains(w.errOut.String(), "2 of 2 filesystems judged, 0 at or over 85%\n") {
		t.Fatalf("a quiet run still says it ran: %q", w.errOut.String())
	}
}

func TestAFilesystemThisUserCannotReachIsJournalledNotFailed(t *testing.T) {
	w := newWorld()
	w.spaces["/data disk"] = used(95)
	env := w.env()
	env.Statfs = func(path string) (diskspace.Space, error) {
		if path == "/" {
			return diskspace.Space{}, fmt.Errorf("statfs /: %w", syscall.EACCES)
		}
		return w.spaces[path], nil
	}
	if code := (App{Env: env}).Run(context.Background(), []string{"--threshold", "85"}); code != term.ExitOK {
		t.Fatalf("another account's mount is not this user's fault: exit %d, %q", code, w.errOut.String())
	}
	if !strings.Contains(w.errOut.String(), "1 of 2 filesystems judged, 1 at or over 85%; not readable by this user, so not judged: /\n") {
		t.Fatalf("the run's last line names the skip, not full coverage: %q", w.errOut.String())
	}
	if got := w.notices(); len(got) != 1 {
		t.Fatalf("the reachable one is judged: %q", got)
	}
}

func TestAnUnreachablePointFallsBackToAnotherPointOfTheSameDevice(t *testing.T) {
	w := newWorld()
	w.files[diskspace.MountInfo] = `40 1 0:50 / /srv/locked rw,relatime shared:1 - ext4 /dev/sdb1 rw
41 1 0:50 / /home/<user>/shared rw,relatime shared:2 - ext4 /dev/sdb1 rw
`
	w.spaces = map[string]diskspace.Space{"/home/<user>/shared": used(92)}
	env := w.env()
	env.Statfs = func(path string) (diskspace.Space, error) {
		if path == "/srv/locked" {
			return diskspace.Space{}, fmt.Errorf("statfs %s: %w", path, syscall.EACCES)
		}
		return w.spaces[path], nil
	}
	if code := (App{Env: env}).Run(context.Background(), []string{"--threshold", "85"}); code != term.ExitOK {
		t.Fatalf("exit %d, %q", code, w.errOut.String())
	}
	if got := w.notices(); len(got) != 1 || !strings.Contains(got[0], "/home/<user>/shared is 92% full") {
		t.Fatalf("the device is judged through its reachable point: %q", got)
	}
}

func TestAnUnexpectedBusAnswerIsAFailure(t *testing.T) {
	for _, answer := range []string{"", "(true)", "Error: no such name"} {
		w := newWorld()
		w.spaces["/"] = used(90)
		w.fake.On(notifierQuestion, execx.Result{Stdout: []byte(answer)})
		if code := w.run(t); code == term.ExitOK {
			t.Fatalf("answer %q must not pass", answer)
		}
		if got := w.notices(); len(got) != 0 {
			t.Fatalf("answer %q: nothing is sent on an answer not understood: %q", answer, got)
		}
	}
}

func TestADiskHoveringAtTheLineIsNotNotifiedOnEveryCrossing(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(85)
	w.run(t)
	w.now = start.Add(time.Hour)
	w.spaces["/"] = used(84)
	w.run(t)
	w.now = start.Add(2 * time.Hour)
	w.spaces["/"] = used(85)
	w.run(t)
	if got := w.notices(); len(got) != 1 {
		t.Fatalf("a dip of less than %d points keeps the repeat interval: %q", Rearm, got)
	}
	w.now = start.Add(3 * time.Hour)
	w.spaces["/"] = used(85 - Rearm)
	w.run(t)
	w.now = start.Add(4 * time.Hour)
	w.spaces["/"] = used(85)
	w.run(t)
	if got := w.notices(); len(got) != 2 {
		t.Fatalf("a fall of %d points re-arms it: %q", Rearm, got)
	}
}

func TestTheNoticeIsCriticalAndNamesReclaim(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(90)
	w.run(t)
	got := w.notices()
	if len(got) != 1 || !strings.Contains(got[0], "--urgency=critical") || !strings.Contains(got[0], "reclaim") {
		t.Fatalf("got %q", got)
	}
}

func TestAFilesystemStillOverTheLineIsNotifiedAgainOnlyAfterTheRepeatInterval(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(90)
	w.run(t)
	w.now = start.Add(Repeat - time.Minute)
	w.run(t)
	if got := w.notices(); len(got) != 1 {
		t.Fatalf("inside the repeat interval: one notice, got %q", got)
	}
	if !strings.Contains(w.errOut.String(), "notified") {
		t.Fatalf("a run that does not notify still journals the filesystem and why: %q", w.errOut.String())
	}
	w.now = start.Add(Repeat)
	w.run(t)
	if got := w.notices(); len(got) != 2 {
		t.Fatalf("at the repeat interval: a second notice, got %q", got)
	}
}

func TestAFilesystemBackUnderTheLineNotifiesAgainOnItsNextCrossing(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(90)
	w.run(t)
	w.now = start.Add(time.Hour)
	w.spaces["/"] = used(70)
	w.run(t)
	if strings.Contains(w.files[statePath], `"/"`) {
		t.Fatalf("a filesystem under the line leaves the state: %q", w.files[statePath])
	}
	w.now = start.Add(2 * time.Hour)
	w.spaces["/"] = used(88)
	w.run(t)
	if got := w.notices(); len(got) != 2 {
		t.Fatalf("a new crossing notifies at once: %q", got)
	}
}

func TestWithNoGraphicalSessionTheJournalAloneIsWrittenAndTheNoticeWaits(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(90)
	w.notifier(false)
	if code := w.run(t); code != term.ExitOK {
		t.Fatalf("no session is not a failure: exit %d, stderr %q", code, w.errOut.String())
	}
	if got := w.notices(); len(got) != 0 {
		t.Fatalf("nobody to notify: %q", got)
	}
	out := w.errOut.String()
	if !strings.Contains(out, "/ is 90% full") || !strings.Contains(out, "no graphical session") {
		t.Fatalf("the journal says what is full and why no notice went: %q", out)
	}
	w.notifier(true)
	w.now = start.Add(time.Hour)
	w.run(t)
	if got := w.notices(); len(got) != 1 {
		t.Fatalf("the first run with a session notifies: %q", got)
	}
}

func TestAFailedNoticeIsAFailureAndIsNotRecordedAsSent(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(90)
	w.fake.On([]string{"notify-send"}, execx.Result{ExitCode: 1, Stderr: []byte("no notification daemon")})
	if code := w.run(t); code == term.ExitOK {
		t.Fatal("a notice that did not go must not exit 0")
	}
	if strings.Contains(w.files[statePath], `"/"`) {
		t.Fatalf("an unsent notice is not recorded, so the next run tries again: %q", w.files[statePath])
	}
}

func TestAFilesystemThatCannotBeMeasuredFailsTheRunAfterTheOthersAreJudged(t *testing.T) {
	w := newWorld()
	delete(w.spaces, "/")
	w.spaces["/data disk"] = used(95)
	if code := w.run(t); code == term.ExitOK {
		t.Fatal("an unmeasured filesystem must not pass")
	}
	if got := w.notices(); len(got) != 1 || !strings.Contains(got[0], "/data disk is 95% full") {
		t.Fatalf("the measurable one is still judged: %q", got)
	}
	if !strings.Contains(w.errOut.String(), "statfs /") {
		t.Fatalf("the failure is named: %q", w.errOut.String())
	}
}

func TestAMountTableWithNoLocalWritableFilesystemIsAFailure(t *testing.T) {
	w := newWorld()
	w.files[diskspace.MountInfo] = "26 22 0:40 / /tmp rw,nosuid shared:5 - tmpfs tmpfs rw\n"
	if code := w.run(t); code == term.ExitOK {
		t.Fatal("nothing judged must not read as nothing full")
	}
}

func TestAnUnreadableStateFailsTheRunButTheNoticeStillGoes(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(90)
	w.files[statePath] = "not json"
	if code := w.run(t); code == term.ExitOK {
		t.Fatal("a state that cannot be read must not pass")
	}
	if got := w.notices(); len(got) != 1 {
		t.Fatalf("a full disk is still announced: %q", got)
	}
	if !strings.Contains(w.written[statePath], `"/"`) {
		t.Fatalf("the state is written fresh: %q", w.written[statePath])
	}
}

func TestTheStateFollowsXDGStateHome(t *testing.T) {
	env := newWorld().env()
	env.Getenv = func(name string) string {
		return map[string]string{"HOME": home, "XDG_STATE_HOME": "/srv/state"}[name]
	}
	if got, err := stateFile(env); err != nil || got != "/srv/state/fedora-desktop/disk-alert.json" {
		t.Fatalf("got %q, %v", got, err)
	}
	env.Getenv = func(string) string { return "" }
	if _, err := stateFile(env); err == nil {
		t.Fatal("no HOME and no XDG_STATE_HOME: there is nowhere to keep the state")
	}
}

func TestTheThresholdIsRequiredAndBetweenOneAndNinetyNine(t *testing.T) {
	for _, args := range [][]string{{}, {"--threshold"}, {"--threshold", "0"}, {"--threshold", "100"}, {"--threshold", "x"}, {"--threshold", "85", "extra"}, {"--bogus"}} {
		w := newWorld()
		if code := (App{Env: w.env()}).Run(context.Background(), args); code != term.ExitUsage {
			t.Fatalf("%q: exit %d, want usage", args, code)
		}
		if len(w.fake.Calls()) != 0 {
			t.Fatalf("%q: nothing may run", args)
		}
	}
}

func TestHelpIsAnsweredOnStdoutAndRunsNothing(t *testing.T) {
	w := newWorld()
	var out bytes.Buffer
	env := w.env()
	env.Stdout = &out
	if code := (App{Env: env}).Run(context.Background(), []string{"--help"}); code != term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out.String(), "--threshold") || len(w.fake.Calls()) != 0 {
		t.Fatalf("help %q, calls %v", out.String(), w.fake.Calls())
	}
}

func TestAStateThatCannotBeWrittenOrReadIsAFailure(t *testing.T) {
	w := newWorld()
	env := w.env()
	env.WriteFile = func(string, []byte) error { return errors.New("read-only file system") }
	if code := (App{Env: env}).Run(context.Background(), []string{"--threshold", "85"}); code == term.ExitOK {
		t.Fatal("a state that cannot be kept must not pass")
	}
	w = newWorld()
	env = w.env()
	env.ReadFile = func(name string) ([]byte, error) {
		if name == statePath {
			return nil, fs.ErrPermission
		}
		return []byte(mountinfo), nil
	}
	if code := (App{Env: env}).Run(context.Background(), []string{"--threshold", "85"}); code == term.ExitOK {
		t.Fatal("a state that cannot be read must not pass")
	}
}

func TestAnUnreadableMountTableOrNoHomeIsAFailure(t *testing.T) {
	w := newWorld()
	delete(w.files, diskspace.MountInfo)
	if code := w.run(t); code == term.ExitOK {
		t.Fatal("an unread mount table must not pass")
	}
	w = newWorld()
	env := w.env()
	env.Getenv = func(string) string { return "" }
	if code := (App{Env: env}).Run(context.Background(), []string{"--threshold", "85"}); code == term.ExitOK {
		t.Fatal("no state directory must not pass")
	}
}

func TestTheRealSeams(t *testing.T) {
	env := OSEnv()
	if env.Runner == nil || env.ReadFile == nil || env.WriteFile == nil || env.Statfs == nil || env.Getenv == nil || env.Now == nil {
		t.Fatal("the real machine must have every seam")
	}
	name := t.TempDir() + "/state/fedora-desktop/disk-alert.json"
	if err := writeState(name, []byte("{}\n")); err != nil {
		t.Fatalf("writeState: %v", err)
	}
	if err := writeState(name+"/below-a-file", []byte("{}\n")); err == nil {
		t.Fatal("a state under a regular file must fail")
	}
}

func TestASessionQuestionThatFailsToRunIsAFailure(t *testing.T) {
	w := newWorld()
	w.spaces["/"] = used(90)
	w.fake.OnError([]string{"gdbus"}, errors.New("gdbus is not installed"))
	if code := w.run(t); code == term.ExitOK {
		t.Fatal("not knowing whether anyone is there is a failure, not a quiet skip")
	}
}
