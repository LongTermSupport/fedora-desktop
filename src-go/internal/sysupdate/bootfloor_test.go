package sysupdate

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/bootfloor"
)

// lowBoot is the laptop that started this: a 196 MiB kernel set and 143 MiB free, under the
// 294 MiB floor.
func (w *world) lowBoot() {
	w.boot = []bootfloor.File{
		{Name: "vmlinuz-" + newestKernel, Size: 33 * mib},
		{Name: "initramfs-" + newestKernel + ".img", Size: 163 * mib},
	}
	w.bootFree = 143 * mib
}

// dnfLines is every dnf call a run made, in order.
func (w *world) dnfLines() []string {
	var out []string
	for _, l := range w.lines() {
		if strings.HasPrefix(l, "dnf ") {
			out = append(out, l)
		}
	}
	return out
}

// Below the floor the kernel is held back and everything else updates: security fixes outside
// /boot still install.
func TestBelowTheFloorTheUpgradeHoldsBackTheKernelOnly(t *testing.T) {
	w := newWorld()
	w.lowBoot()
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if got := w.dnfLines(); strings.Join(got, "|") != "dnf -y upgrade --exclude=kernel*" {
		t.Fatalf("want the one upgrade with the kernel excluded, got %v", got)
	}
	if res.DNFFailed || res.Stopped || strings.Join(res.Failed, ",") != heldKernelStep {
		t.Fatalf("the held kernel is listed as a held-back step, dnf itself did not fail: %+v", res)
	}
	if indexOf(w.lines(), "flatpak update --system") < 0 {
		t.Fatalf("the other steps still run: %v", w.lines())
	}
	out := w.errOut.String()
	for _, want := range []string{"*** WARNING: /boot has 143 MiB free", "294 MiB", "No kernel is removed automatically"} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %q in stderr %q", want, out)
		}
	}
	if !w.fake.Called("logger -t " + JournalTag + " -p user.err -- /boot has 143 MiB free") {
		t.Fatalf("the warning reaches the next boot's report every run; calls %v", w.lines())
	}
}

func TestAStrictRunGoesOnPastAHeldKernel(t *testing.T) {
	w := newWorld()
	w.lowBoot()
	res := Run(context.Background(), w.env(), Options{User: "alice", Strict: true})
	if res.Stopped || indexOf(w.lines(), "flatpak update --system") < 0 {
		t.Fatalf("a held kernel is no failed dnf: %+v; calls %v", res, w.lines())
	}
}

func TestUpdateOnlyExitsNonZeroWhenTheKernelWasHeldBack(t *testing.T) {
	w := newWorld()
	w.lowBoot()
	w.onKernel(newestKernel)
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), nil)
	if code == 0 {
		t.Fatal("a held-back kernel is a partial update: exit 1, like a failed step")
	}
	if !strings.Contains(w.out.String(), "REBOOT-NEEDED:") || !strings.Contains(w.errOut.String(), heldKernelStep) {
		t.Fatalf("stdout %q stderr %q", w.out.String(), w.errOut.String())
	}
}

// A /boot that cannot be judged is never taken for one with room: the kernel is held back.
func TestABootThatCannotBeListedHoldsBackTheKernel(t *testing.T) {
	w := newWorld()
	w.bootErr = errors.New("permission denied")
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if got := w.dnfLines(); strings.Join(got, "|") != "dnf -y upgrade --exclude=kernel*" {
		t.Fatalf("want the kernel excluded, got %v", got)
	}
	if strings.Join(res.Failed, ",") != heldKernelStep || !strings.Contains(w.errOut.String(), "permission denied") {
		t.Fatalf("%+v; stderr %q", res, w.errOut.String())
	}
}

// No kernel set in /boot (a UKI, ostree, a container): no floor applies, the upgrade is whole.
func TestABootWithNoKernelSetUpgradesWholeWithANote(t *testing.T) {
	w := newWorld()
	w.boot = []bootfloor.File{{Name: "grub2", Size: 0}}
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if got := w.dnfLines(); strings.Join(got, "|") != "dnf -y upgrade" || len(res.Failed) != 0 {
		t.Fatalf("want the whole upgrade, got %v; %+v", got, res)
	}
	if !strings.Contains(w.errOut.String(), "no kernel set in /boot") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
}

func TestBootFloorAboveTheFloorSaysSoOnStderrAndExitsZero(t *testing.T) {
	w := newWorld()
	code := App{Env: w.env(), IsRoot: false}.Run(context.Background(), []string{"--boot-floor"})
	if code != 0 {
		t.Fatalf("exit %d; stderr %q", code, w.errOut.String())
	}
	if w.out.String() != "" {
		t.Fatalf("stdout is the dnf actions channel and stays empty when there is room: %q", w.out.String())
	}
	if !strings.Contains(w.errOut.String(), "/boot: 500 MiB free, floor 150 MiB") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
	if len(w.fake.Calls()) != 0 {
		t.Fatalf("the check runs nothing and never asks sudo: %v", w.lines())
	}
}

func TestBootFloorBelowTheFloorStopsTheDnfTransaction(t *testing.T) {
	w := newWorld()
	w.lowBoot()
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), []string{"--boot-floor"})
	if code == 0 {
		t.Fatal("below the floor must not exit 0")
	}
	out := w.out.String()
	if !strings.HasPrefix(out, "stop=/boot has 143 MiB free") || strings.Count(out, "\n") != 1 {
		t.Fatalf("want one dnf actions stop line on stdout, got %q", out)
	}
	if !strings.Contains(w.errOut.String(), "Error: /boot has 143 MiB free") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
}

func TestBootFloorThatCannotJudgeStopsTheTransactionToo(t *testing.T) {
	w := newWorld()
	w.bootErr = errors.New("permission denied")
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), []string{"--boot-floor"})
	if code == 0 || !strings.HasPrefix(w.out.String(), "stop=") || !strings.Contains(w.out.String(), "permission denied") {
		t.Fatalf("exit %d stdout %q", code, w.out.String())
	}
}

func TestBootFloorWithNoKernelSetPassesWithANote(t *testing.T) {
	w := newWorld()
	w.boot = nil
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), []string{"--boot-floor"})
	if code != 0 || w.out.String() != "" {
		t.Fatalf("no kernel set is a pass: exit %d stdout %q", code, w.out.String())
	}
	if !strings.Contains(w.errOut.String(), "no kernel set in /boot") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
}

func TestBootFloorRefusalNamesTheWayOut(t *testing.T) {
	w := newWorld()
	w.lowBoot()
	App{Env: w.env(), IsRoot: true}.Run(context.Background(), []string{"--boot-floor"})
	if !strings.Contains(w.out.String(), "dnf upgrade --exclude='kernel*'") {
		t.Fatalf("stdout %q", w.out.String())
	}
}

func TestBootFloorTakesNothingElse(t *testing.T) {
	w := newWorld()
	if code := (App{Env: w.env(), IsRoot: true}).Run(context.Background(), []string{"--boot-floor", "now"}); code == 0 {
		t.Fatal("--boot-floor takes no operand")
	}
}

// --newest-kernel prints the newest installed kernel set's version, by the same rule the floor
// sizes by (bootfloor.Newest), so play-nvidia-boot-image rebuilds the image of that kernel.
func TestNewestKernelPrintsOnlyTheNewestSetsVersion(t *testing.T) {
	w := newWorld()
	w.boot = append(w.boot,
		bootfloor.File{Name: "vmlinuz-6.9.1-100.fc44.x86_64", Size: 20 * mib},
		bootfloor.File{Name: "initramfs-6.9.1-100.fc44.x86_64.img", Size: 90 * mib},
		bootfloor.File{Name: "vmlinuz-0-rescue-abc", Size: 20 * mib},
		bootfloor.File{Name: "initramfs-0-rescue-abc.img", Size: 200 * mib},
	)
	code := App{Env: w.env(), IsRoot: false}.Run(context.Background(), []string{"--newest-kernel"})
	if code != 0 {
		t.Fatalf("exit %d; stderr %q", code, w.errOut.String())
	}
	if got := w.out.String(); got != newestKernel+"\n" {
		t.Fatalf("stdout is the version alone, one line: got %q", got)
	}
	if len(w.fake.Calls()) != 0 {
		t.Fatalf("the read runs nothing and never asks sudo: %v", w.lines())
	}
}

func TestNewestKernelWithNoKernelSetIsAnError(t *testing.T) {
	w := newWorld()
	w.boot = []bootfloor.File{{Name: "grub2", Size: 0}}
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), []string{"--newest-kernel"})
	if code == 0 || w.out.String() != "" {
		t.Fatalf("no kernel set has no newest kernel: exit %d stdout %q", code, w.out.String())
	}
	if !strings.Contains(w.errOut.String(), "Error: ") || !strings.Contains(w.errOut.String(), "no kernel set") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
}

func TestNewestKernelOfABootThatCannotBeListedIsAnError(t *testing.T) {
	w := newWorld()
	w.bootErr = errors.New("permission denied")
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), []string{"--newest-kernel"})
	if code == 0 || w.out.String() != "" || !strings.Contains(w.errOut.String(), "permission denied") {
		t.Fatalf("exit %d stdout %q stderr %q", code, w.out.String(), w.errOut.String())
	}
}

func TestNewestKernelTakesNothingElse(t *testing.T) {
	w := newWorld()
	if code := (App{Env: w.env(), IsRoot: true}).Run(context.Background(), []string{"--newest-kernel", "now"}); code == 0 {
		t.Fatal("--newest-kernel takes no operand")
	}
}

func TestTheUsageNamesNewestKernel(t *testing.T) {
	w := newWorld()
	App{Env: w.env()}.Run(context.Background(), []string{"--help"})
	if !strings.Contains(w.out.String(), "update-only --newest-kernel") {
		t.Fatalf("usage %q", w.out.String())
	}
}

func TestTidyWarnsLoudlyOfABootUnderItsFloor(t *testing.T) {
	w := newTidyWorld()
	w.lowBoot()
	w.spaces["/boot"] = Space{Total: 974 * mib, Free: 143 * mib}
	failed := Tidy(context.Background(), w.env())
	if len(failed) != 0 {
		t.Fatalf("a low /boot is a warning, not a failed part: %v", failed)
	}
	if !strings.Contains(w.errOut.String(), "*** WARNING: /boot has 143 MiB free") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
	if !w.fake.Called("logger -t " + JournalTag + " -p user.err -- /boot has 143 MiB free") {
		t.Fatalf("the warning must reach the next boot's report; calls %v", w.lines())
	}
}

func TestTidyReportsABootWithRoomWithoutAWarning(t *testing.T) {
	w := newTidyWorld()
	Tidy(context.Background(), w.env())
	out := w.errOut.String()
	if !strings.Contains(out, "/boot: 500 MiB free, floor 150 MiB") || strings.Contains(out, "WARNING") {
		t.Fatalf("stderr %q", out)
	}
}

func TestTidyNotesABootWithNoKernelSetAndPasses(t *testing.T) {
	w := newTidyWorld()
	w.boot = nil
	if failed := Tidy(context.Background(), w.env()); len(failed) != 0 {
		t.Fatalf("failed %v", failed)
	}
	if out := w.errOut.String(); !strings.Contains(out, "no kernel set in /boot") || strings.Contains(out, "WARNING") {
		t.Fatalf("stderr %q", out)
	}
}

func TestTidyListsABootItCannotJudgeAsAFailedPart(t *testing.T) {
	w := newTidyWorld()
	w.bootErr = errors.New("permission denied")
	if failed := Tidy(context.Background(), w.env()); strings.Join(failed, ",") != "boot floor report" {
		t.Fatalf("failed %v", failed)
	}
}
