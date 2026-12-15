package sysupdate

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const gib = uint64(1) << 30

// A root on one device with /home a subvolume of the same, a separate /data, a read-only
// squashfs and a tmpfs: only / and /data are judged, each once.
const sampleMountinfo = `22 1 0:33 /root / rw,relatime shared:1 - btrfs /dev/nvme0n1p3 rw,subvol=/root
23 22 0:33 /home /home rw,relatime shared:2 - btrfs /dev/nvme0n1p3 rw,subvol=/home
24 22 259:4 / /data\040disk rw,relatime shared:3 - ext4 /dev/sda1 rw
25 22 7:0 / /snap/thing ro,relatime shared:4 - squashfs /dev/loop0 ro
26 22 0:40 / /tmp rw,nosuid shared:5 - tmpfs tmpfs rw
`

const sampleDropIn = "# fedora-desktop: the journal's size cap\n[Journal]\nSystemMaxUse=500M\n"

// tidyWorld is the fake machine with the two seams Tidy adds: files read and filesystems asked.
type tidyWorld struct {
	*world
	files  map[string]string
	spaces map[string]Space
	asked  []string
}

func newTidyWorld() *tidyWorld {
	w := &tidyWorld{
		world: newWorld(),
		files: map[string]string{MountInfo: sampleMountinfo, JournaldDropIn: sampleDropIn},
		spaces: map[string]Space{
			"/":          {Total: 1000 * gib, Free: 400 * gib},
			"/data disk": {Total: 100 * gib, Free: 50 * gib},
		},
	}
	w.fake.On([]string{"journalctl"}, execx.Result{})
	return w
}

func (w *tidyWorld) env() Env {
	env := w.world.env()
	env.ReadFile = func(name string) ([]byte, error) {
		text, ok := w.files[name]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(text), nil
	}
	env.Statfs = func(path string) (Space, error) {
		w.asked = append(w.asked, path)
		s, ok := w.spaces[path]
		if !ok {
			return Space{}, errors.New("no such filesystem")
		}
		return s, nil
	}
	return env
}

func TestTidyVacuumsTheJournalToTheDropInsCapAndStartsNoUnit(t *testing.T) {
	w := newTidyWorld()
	failed := Tidy(context.Background(), w.env())
	if len(failed) != 0 {
		t.Fatalf("nothing should have failed: %v; stderr %q", failed, w.errOut.String())
	}
	if got := w.lines(); strings.Join(got, "|") != "journalctl --vacuum-size=500M" {
		t.Fatalf("want the vacuum alone; calls %v", got)
	}
}

func TestTidyJudgesEachLocalWritableFilesystemOnce(t *testing.T) {
	w := newTidyWorld()
	Tidy(context.Background(), w.env())
	if strings.Join(w.asked, "|") != "/|/data disk" {
		t.Fatalf("want / (its /home subvolume shares the device) and the escaped /data disk, asked %q", w.asked)
	}
	out := w.errOut.String()
	for _, want := range []string{"/: 400.0 GiB free of 1000.0 GiB (40%)", "/data disk: 50.0 GiB free of 100.0 GiB (50%)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %q in stderr %q", want, out)
		}
	}
	if strings.Contains(out, "WARNING") {
		t.Fatalf("nothing is under 10%%: %q", out)
	}
}

func TestAFilesystemUnderTenPercentFreeIsWarnedLoudlyAndJournalled(t *testing.T) {
	w := newTidyWorld()
	w.spaces["/"] = Space{Total: 1000 * gib, Free: 99 * gib}
	failed := Tidy(context.Background(), w.env())
	if len(failed) != 0 {
		t.Fatalf("low space is a warning, not a failed part: %v", failed)
	}
	if !strings.Contains(w.errOut.String(), "WARNING: / has only 9% free") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
	if !w.fake.Called("logger -t " + JournalTag + " -p user.err -- / has only 9% free") {
		t.Fatalf("the warning must reach the next boot's report; calls %v", w.lines())
	}
}

// No filesystem to judge must not read as every filesystem being fine.
func TestAMountTableWithNoLocalWritableFilesystemIsAFailedPart(t *testing.T) {
	w := newTidyWorld()
	w.files[MountInfo] = "26 22 0:40 / /tmp rw,nosuid shared:5 - tmpfs tmpfs rw\n"
	failed := Tidy(context.Background(), w.env())
	if strings.Join(failed, ",") != "free space report" {
		t.Fatalf("failed %v", failed)
	}
}

func TestAMountPointNamedLikeTheSeparatorIsNotTakenForIt(t *testing.T) {
	got := localMounts("24 22 259:4 / - rw,relatime shared:3 - ext4 /dev/sda1 rw\n")
	if strings.Join(got, "|") != "-" {
		t.Fatalf("got %q", got)
	}
}

func TestAFailedVacuumIsListedAndJournalledAndTheReportStillRuns(t *testing.T) {
	w := newTidyWorld()
	w.fake.On([]string{"journalctl"}, execx.Result{ExitCode: 1})
	failed := Tidy(context.Background(), w.env())
	if strings.Join(failed, ",") != "journal vacuum" {
		t.Fatalf("failed %v", failed)
	}
	if len(w.asked) == 0 {
		t.Fatalf("the free-space report still runs: %v", w.lines())
	}
	if !w.fake.Called("logger -t " + JournalTag + " -p user.err -- journal vacuum failed") {
		t.Fatalf("a failed part is journalled: %v", w.lines())
	}
}

func TestNoDropInMeansNoVacuumAndAFailedPart(t *testing.T) {
	w := newTidyWorld()
	delete(w.files, JournaldDropIn)
	failed := Tidy(context.Background(), w.env())
	if strings.Join(failed, ",") != "journal vacuum" {
		t.Fatalf("failed %v", failed)
	}
	if w.fake.Called("journalctl") {
		t.Fatalf("with no cap there is nothing to vacuum to: %v", w.lines())
	}
	if !strings.Contains(w.errOut.String(), "play-basic-configs.yml") {
		t.Fatalf("the error must name the play that writes the cap: %q", w.errOut.String())
	}
}

func TestADropInCapThatIsNotASizeIsRefused(t *testing.T) {
	w := newTidyWorld()
	w.files[JournaldDropIn] = "[Journal]\nSystemMaxUse=500M; rm -rf /\n"
	failed := Tidy(context.Background(), w.env())
	if strings.Join(failed, ",") != "journal vacuum" || w.fake.Called("journalctl") {
		t.Fatalf("failed %v, calls %v", failed, w.lines())
	}
}

func TestAnUnreadableMountTableIsAFailedPart(t *testing.T) {
	w := newTidyWorld()
	delete(w.files, MountInfo)
	if failed := Tidy(context.Background(), w.env()); strings.Join(failed, ",") != "free space report" {
		t.Fatalf("failed %v", failed)
	}
}

func TestAFilesystemThatCannotBeAskedIsAFailedPartAndTheOthersAreStillJudged(t *testing.T) {
	w := newTidyWorld()
	delete(w.spaces, "/")
	failed := Tidy(context.Background(), w.env())
	if strings.Join(failed, ",") != "free space report" {
		t.Fatalf("failed %v", failed)
	}
	if !strings.Contains(w.errOut.String(), "/data disk: 50.0 GiB free") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
}

func TestTheRealSeamsReadTheMachine(t *testing.T) {
	dir := t.TempDir()
	s, err := statfs(dir)
	if err != nil || s.Total == 0 || s.Free > s.Total {
		t.Fatalf("statfs(%s) = %+v, %v", dir, s, err)
	}
	if _, err := statfs(dir + "/absent"); err == nil {
		t.Fatal("statfs of a missing path must fail")
	}
	if _, err := readFile(dir + "/absent"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("readFile of a missing file: %v", err)
	}
	if env := OSEnv(); env.ReadFile == nil || env.Statfs == nil {
		t.Fatal("the real machine must have both seams")
	}
}

func TestAMountTableLineThatIsNotAMountIsSkipped(t *testing.T) {
	if got := localMounts("garbage\n22 1 0:33 / / rw - btrfs\n"); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
	if got := unescapeMount(`/a\040b\0`); got != `/a b\0` {
		t.Fatalf("got %q", got)
	}
}

func TestADropInWithNoCapIsRefused(t *testing.T) {
	w := newTidyWorld()
	w.files[JournaldDropIn] = "[Journal]\n"
	if failed := Tidy(context.Background(), w.env()); strings.Join(failed, ",") != "journal vacuum" {
		t.Fatalf("failed %v", failed)
	}
}

func TestUpdateOnlyTidyRunsOnlyTheTidyAsRoot(t *testing.T) {
	w := newTidyWorld()
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), []string{"--tidy"})
	if code != 0 {
		t.Fatalf("exit %d; stderr %q", code, w.errOut.String())
	}
	for _, l := range w.lines() {
		if strings.HasPrefix(l, "dnf") || strings.HasPrefix(l, "fwupdmgr") || strings.HasPrefix(l, "flatpak") {
			t.Fatalf("--tidy updates nothing: %q", l)
		}
	}
	if w.out.String() != "" {
		t.Fatalf("--tidy has no verdict line; stdout %q", w.out.String())
	}
}

func TestUpdateOnlyTidyExitsNonZeroWhenAPartFailed(t *testing.T) {
	w := newTidyWorld()
	w.fake.On([]string{"journalctl"}, execx.Result{ExitCode: 1})
	if code := (App{Env: w.env(), IsRoot: true}).Run(context.Background(), []string{"--tidy"}); code == 0 {
		t.Fatal("a failed vacuum must not exit 0")
	}
}

func TestUpdateOnlyTidyIsRefusedToAUserWhoIsNotRoot(t *testing.T) {
	w := newTidyWorld()
	if code := (App{Env: w.env(), IsRoot: false}).Run(context.Background(), []string{"--tidy"}); code == 0 {
		t.Fatal("the sudoers rule admits update-only with no arguments only; --tidy is never handed to sudo")
	}
	if len(w.fake.Calls()) != 0 {
		t.Fatalf("nothing may run: %v", w.lines())
	}
	if !strings.Contains(w.errOut.String(), "shutdown-with-update") {
		t.Fatalf("the refusal names who runs it: %q", w.errOut.String())
	}
}

func TestUpdateOnlyTidyNeedsTheInvokingUser(t *testing.T) {
	w := newTidyWorld()
	env := w.env()
	env.Getenv = func(string) string { return "" }
	if code := (App{Env: env, IsRoot: true}).Run(context.Background(), []string{"--tidy"}); code == 0 {
		t.Fatal("no SUDO_USER: update-only refuses a run that does not name its desktop user")
	}
	if len(w.fake.Calls()) != 0 {
		t.Fatalf("nothing may run: %v", w.lines())
	}
}

func TestUpdateOnlyTidyTakesNothingElse(t *testing.T) {
	w := newTidyWorld()
	if code := (App{Env: w.env(), IsRoot: true}).Run(context.Background(), []string{"--tidy", "now"}); code == 0 {
		t.Fatal("--tidy takes no operand")
	}
	if len(w.fake.Calls()) != 0 {
		t.Fatalf("nothing may run: %v", w.lines())
	}
}
