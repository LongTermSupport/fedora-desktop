package sysupdate

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// dnfUpgrades is the recorded dnf upgrade lines, in order.
func dnfUpgrades(lines []string) []string {
	var out []string
	for _, l := range lines {
		if strings.HasPrefix(l, "dnf -y upgrade") {
			out = append(out, l)
		}
	}
	return out
}

// failingUpgrades makes the dnf upgrade fail on its first n runs and succeed after.
func failingUpgrades(w *world, n int) {
	runs := 0
	w.fake.OnFunc([]string{"dnf", "-y", "upgrade"}, func(execx.Cmd) (execx.Result, error) {
		runs++
		if runs <= n {
			return execx.Result{ExitCode: 1}, nil
		}
		return execx.Result{}, nil
	})
}

func TestAFailedDnfUpgradeIsRetriedOnceWithSkipUnavailable(t *testing.T) {
	w := newWorld()
	failingUpgrades(w, 1)
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	got := dnfUpgrades(w.lines())
	if len(got) != 2 || got[0] != "dnf -y upgrade" || got[1] != "dnf -y upgrade --skip-unavailable" {
		t.Fatalf("a failed upgrade runs once more with --skip-unavailable: %v", got)
	}
	if res.DNFFailed {
		t.Fatalf("the retry succeeded, so dnf did not fail: %+v", res)
	}
	if len(res.Failed) != 1 || res.Failed[0] != "dnf upgrade" {
		t.Fatalf("the first failure stays listed, so the run still exits non-zero: %v", res.Failed)
	}
}

func TestASucceededRetryStillSaysWhatWasLeftOutAndJournalsIt(t *testing.T) {
	w := newWorld()
	failingUpgrades(w, 1)
	Run(context.Background(), w.env(), Options{User: "alice"})
	if !strings.Contains(w.errOut.String(), "left out of this upgrade") {
		t.Fatalf("the person is told packages were left out: %q", w.errOut.String())
	}
	if indexOf(w.lines(), "logger -t shutdown-with-update -p user.err -- dnf upgrade retried with --skip-unavailable: unavailable packages were left out") < 0 {
		t.Fatalf("the held-back state is journalled for the next boot: %v", w.lines())
	}
}

func TestAnUpgradeStoppedByACancelledRunIsNotRetried(t *testing.T) {
	w := newWorld()
	ctx, cancel := context.WithCancel(context.Background())
	w.fake.OnFunc([]string{"dnf", "-y", "upgrade"}, func(execx.Cmd) (execx.Result, error) {
		cancel() // shutdown arrives while the first upgrade runs
		return execx.Result{ExitCode: 1}, nil
	})
	res := Run(ctx, w.env(), Options{User: "alice"})
	if got := dnfUpgrades(w.lines()); len(got) != 1 {
		t.Fatalf("a cancelled run starts no second dnf: %v", got)
	}
	if !res.DNFFailed {
		t.Fatalf("the failed upgrade is still reported: %+v", res)
	}
}

func TestADnfUpgradeThatSucceedsIsNotRetried(t *testing.T) {
	w := newWorld()
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if got := dnfUpgrades(w.lines()); len(got) != 1 {
		t.Fatalf("a good upgrade runs once: %v", got)
	}
	if len(res.Failed) != 0 || res.DNFFailed {
		t.Fatalf("nothing failed: %+v", res)
	}
}

func TestTheRetryKeepsTheKernelHeldBackBelowTheBootFloor(t *testing.T) {
	w := newWorld()
	w.lowBoot()
	failingUpgrades(w, 1)
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	got := dnfUpgrades(w.lines())
	if len(got) != 2 || got[0] != "dnf -y upgrade --exclude=kernel*" || got[1] != "dnf -y upgrade --exclude=kernel* --skip-unavailable" {
		t.Fatalf("the retry keeps the kernel held back: %v", got)
	}
	held := 0
	for _, f := range res.Failed {
		if f == heldKernelStep {
			held++
		}
	}
	if held != 1 {
		t.Fatalf("the held kernel is listed once, not once per run: %v", res.Failed)
	}
}

func TestAStrictRunDoesNotRetryAFailedDnfUpgrade(t *testing.T) {
	w := newWorld()
	failingUpgrades(w, 1)
	res := Run(context.Background(), w.env(), Options{User: "alice", Strict: true})
	if got := dnfUpgrades(w.lines()); len(got) != 1 {
		t.Fatalf("a strict run stops at the first failure: %v", got)
	}
	if !res.DNFFailed || !res.Stopped {
		t.Fatalf("a strict run stops at a failed dnf: %+v", res)
	}
}

func TestARetryThatFailsTooIsReportedAndTheRunGoesOn(t *testing.T) {
	w := newWorld()
	failingUpgrades(w, 2)
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if got := dnfUpgrades(w.lines()); len(got) != 2 {
		t.Fatalf("one retry and no more: %v", got)
	}
	if !res.DNFFailed || res.Stopped {
		t.Fatalf("a loose run reports dnf failed and goes on: %+v", res)
	}
	want := []string{"dnf upgrade", "dnf upgrade --skip-unavailable"}
	if strings.Join(res.Failed, "|") != strings.Join(want, "|") {
		t.Fatalf("both failures are listed: %v", res.Failed)
	}
	if indexOf(w.lines(), "flatpak update --system") < 0 {
		t.Fatalf("the run stopped at a failed retry: %v", w.lines())
	}
}
