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

func TestADnfUpgradeIsRefusedWhenBootIsUnderItsFloor(t *testing.T) {
	w := newWorld()
	w.lowBoot()
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if w.fake.Called("dnf -y upgrade") {
		t.Fatalf("dnf must not run below the /boot floor: %v", w.lines())
	}
	if !res.DNFFailed || strings.Join(res.Failed, ",") != "dnf upgrade" || res.Stopped {
		t.Fatalf("a loose run lists the refused dnf and goes on: %+v", res)
	}
	if indexOf(w.lines(), "flatpak update --system") < 0 {
		t.Fatalf("the other steps still run: %v", w.lines())
	}
	out := w.errOut.String()
	for _, want := range []string{"/boot has 143 MiB free", "294 MiB", "No kernel is removed automatically"} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %q in stderr %q", want, out)
		}
	}
}

func TestAStrictRunStopsAtABootUnderItsFloor(t *testing.T) {
	w := newWorld()
	w.lowBoot()
	res := Run(context.Background(), w.env(), Options{User: "alice", Strict: true})
	if !res.Stopped || w.fake.Called("dnf -y upgrade") {
		t.Fatalf("a strict run stops before dnf: %+v; calls %v", res, w.lines())
	}
}

// A /boot that cannot be judged is never taken for one with room.
func TestABootThatCannotBeListedRefusesTheDnfUpgrade(t *testing.T) {
	w := newWorld()
	w.bootErr = errors.New("permission denied")
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if !res.DNFFailed || w.fake.Called("dnf -y upgrade") {
		t.Fatalf("want dnf refused: %+v; calls %v", res, w.lines())
	}
	if !strings.Contains(w.errOut.String(), "permission denied") {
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
	w.boot = nil
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), []string{"--boot-floor"})
	if code == 0 || !strings.HasPrefix(w.out.String(), "stop=") || !strings.Contains(w.out.String(), "no kernel set") {
		t.Fatalf("exit %d stdout %q", code, w.out.String())
	}
}

func TestBootFloorTakesNothingElse(t *testing.T) {
	w := newWorld()
	if code := (App{Env: w.env(), IsRoot: true}).Run(context.Background(), []string{"--boot-floor", "now"}); code == 0 {
		t.Fatal("--boot-floor takes no operand")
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

func TestTidyListsABootItCannotJudgeAsAFailedPart(t *testing.T) {
	w := newTidyWorld()
	w.bootErr = errors.New("permission denied")
	if failed := Tidy(context.Background(), w.env()); strings.Join(failed, ",") != "boot floor report" {
		t.Fatalf("failed %v", failed)
	}
}
