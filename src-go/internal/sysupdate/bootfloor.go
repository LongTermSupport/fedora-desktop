package sysupdate

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/bootfloor"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// heldKernelStep is the step a run lists when /boot's floor held the kernel back.
const heldKernelStep = "kernel update (held back: /boot under its floor)"

// BootFloor judges /boot's free space against its floor. An error is a /boot that cannot be
// judged, which is never taken for one with room.
func BootFloor(env Env) (bootfloor.Verdict, error) {
	files, err := env.BootFiles(bootfloor.Dir)
	if err != nil {
		return bootfloor.Verdict{}, fmt.Errorf("cannot judge the /boot floor: %w", err)
	}
	space, err := env.Statfs(bootfloor.Dir)
	if err != nil {
		return bootfloor.Verdict{}, fmt.Errorf("cannot judge the /boot floor: %w", err)
	}
	v, err := bootfloor.Judge(files, space.Free)
	if err != nil {
		return bootfloor.Verdict{}, fmt.Errorf("cannot judge the /boot floor: %w", err)
	}
	return v, nil
}

// excludeKernel holds back every package named kernel*: kernel, kernel-core, kernel-modules*,
// kernel-devel* and the rest of the kernel's packages.
const excludeKernel = "--exclude=kernel*"

// upgradeArgs is the dnf upgrade's argv: whole when /boot has its floor free or holds no kernel
// set; otherwise, or when /boot cannot be judged, with the kernel held back, warned loudly on
// stderr and in the journal on every run, and listed, so everything outside /boot still updates.
func (r *run) upgradeArgs(ctx context.Context) []string {
	args := []string{"-y", "upgrade"}
	v, err := BootFloor(r.env)
	if err == nil && v.OK() {
		if v.NoKernel {
			r.say.Print(r.env.Stderr, v.Summary()+"\n")
		}
		return args
	}
	reason := v.Refusal()
	if err != nil {
		reason = err.Error()
	}
	r.say.Print(r.env.Stderr, "\n*** WARNING: "+reason+" ***\n\n")
	r.Journal(ctx, reason)
	r.res.Failed = append(r.res.Failed, heldKernelStep)
	return append(args, excludeKernel)
}

// bootFloor is update-only --boot-floor, the command the dnf actions hook runs before every
// kernel transaction. Above the floor it says so on stderr and exits 0. Below it, or when
// /boot cannot be judged, it writes one "stop=<reason>" line to stdout, which the actions
// plugin turns into an aborted transaction, says the reason on stderr and exits 1, which an
// action with raise_error=1 also aborts on.
func (a App) bootFloor() term.ExitCode {
	var p term.Printer
	v, err := BootFloor(a.Env)
	if err == nil && v.OK() {
		p.Print(a.Env.Stderr, v.Summary()+"\n")
		return term.ExitOK
	}
	reason := v.Refusal()
	if err != nil {
		reason = err.Error()
	}
	p.Print(a.Env.Stdout, "stop="+reason+"\n")
	p.Print(a.Env.Stderr, "Error: "+reason+"\n")
	return term.ExitFailure
}

// newestKernel is update-only --newest-kernel: the newest installed kernel set's version, by
// the rule the floor sizes by (bootfloor.Newest), alone on stdout. A /boot with no kernel set,
// or one that cannot be listed, has no answer: the reason on stderr and exit 1.
func (a App) newestKernel() term.ExitCode {
	var p term.Printer
	files, err := a.Env.BootFiles(bootfloor.Dir)
	if err == nil {
		var set bootfloor.Set
		set, err = bootfloor.Newest(files)
		if err == nil {
			p.Print(a.Env.Stdout, set.Version+"\n")
			return term.ExitOK
		}
	}
	p.Print(a.Env.Stderr, "Error: cannot name the newest installed kernel: "+err.Error()+"\n")
	return term.ExitFailure
}

// bootReport is the tidy's line for /boot: its floor, and a loud journalled warning below it.
func (r *run) bootReport(ctx context.Context) {
	v, err := BootFloor(r.env)
	if err != nil {
		r.failed("boot floor report", err)
		return
	}
	r.say.Print(r.env.Stderr, v.Summary()+"\n")
	if !v.OK() {
		r.say.Print(r.env.Stderr, "\n*** WARNING: "+v.Refusal()+" ***\n\n")
		r.Journal(ctx, v.Refusal())
	}
}
