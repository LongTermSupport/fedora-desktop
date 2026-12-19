package sysupdate

import (
	"context"
	"errors"
	"fmt"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/bootfloor"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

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

// requireBootFloor is nil only when /boot has its floor free: the refusal otherwise, so a
// kernel is never installed onto a /boot it could fill.
func requireBootFloor(env Env) error {
	v, err := BootFloor(env)
	if err != nil {
		return err
	}
	if !v.OK() {
		return errors.New(v.Refusal())
	}
	return nil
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
