package toolrange

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrBroken is a failed change whose old version did not go back on either.
	ErrBroken = errors.New("the version before did not go back on")
	// ErrNotAllowed is a rollback to a version the range file no longer allows.
	ErrNotAllowed = errors.New("the version before this one is no longer allowed")
)

// Host runs a tool's plays and asks the installed tool for its version and self-check. The plays
// read the lock file: the pending entry when there is one, else the confirmed one.
type Host interface {
	Install(ctx context.Context, tool string, e Entry) error
	Probe(ctx context.Context, tool string, e Entry) error
}

// Updater changes the version of a tool on this host. The caller holds the play lock, so nothing
// else writes the lock file meanwhile.
type Updater struct {
	Resolver Resolver
	Host     Host
	Path     string // the lock file
}

// Outcome is what an update did.
type Outcome struct {
	Now     Entry
	Changed bool
	Signed  bool      // the entry made from the pin was replaced by the signed one, nothing installed
	Refused []Refusal // newer releases that were not taken
}

// Update puts the newest allowed release on, or leaves the host as it is.
func (u Updater) Update(ctx context.Context, row Row) (Outcome, error) {
	l, err := u.settled(ctx, row.Tool)
	if err != nil {
		return Outcome{}, err
	}
	s := l[row.Tool]
	found, err := u.Resolver.Resolve(ctx, row, s.Locked())
	out := Outcome{Refused: found.Refused}
	if err != nil {
		return out, err
	}
	out.Now = found.Chosen.Entry()
	if s.Confirmed != nil && s.Confirmed.Version == out.Now.Version {
		if s.Confirmed.KeyID != out.Now.KeyID { // it was a pin's, or signed by a key since replaced
			out.Signed = s.Confirmed.KeyID == LegacyPin
			s.Confirmed = &out.Now
			l[row.Tool] = s
			return out, l.Write(u.Path)
		}
		return out, nil
	}
	if s, err = s.Propose(out.Now); err != nil {
		return out, err
	}
	out.Changed = true
	return out, u.apply(ctx, l, row.Tool, s)
}

// RollBack puts the version before the confirmed one back. After a run cut short, that is the
// confirmed one itself.
func (u Updater) RollBack(ctx context.Context, row Row) error {
	tool := row.Tool
	l, err := ReadLock(u.Path)
	if err != nil {
		return err
	}
	if l[tool].Pending != nil {
		_, err = u.settled(ctx, tool)
		return err
	}
	s, err := l[tool].RollBack()
	if err != nil {
		return fmt.Errorf("%s: %w", tool, err)
	}
	wrong, err := faults(row, *s.Pending, u.Resolver.Verifier)
	if err != nil {
		return err
	}
	if len(wrong) > 0 {
		return fmt.Errorf("%w: %s %s: %s", ErrNotAllowed, tool, s.Pending.Version, strings.Join(wrong, "; "))
	}
	return u.apply(ctx, l, tool, s)
}

// settled is the lock with no entry of tool pending: one left by a run cut short is given up.
func (u Updater) settled(ctx context.Context, tool string) (Lock, error) {
	l, err := ReadLock(u.Path)
	if err != nil || l[tool].Pending == nil {
		return l, err
	}
	return l, u.goBack(ctx, l, tool)
}

// apply installs the pending entry of s and confirms it, or goes back.
func (u Updater) apply(ctx context.Context, l Lock, tool string, s State) error {
	l[tool] = s
	if err := l.Write(u.Path); err != nil {
		return err
	}
	if err := u.put(ctx, tool, *s.Pending); err != nil {
		err = fmt.Errorf("%s %s: %w", tool, s.Pending.Version, err)
		return errors.Join(err, u.goBack(ctx, l, tool))
	}
	s, err := s.Confirm()
	if err != nil {
		return err
	}
	l[tool] = s
	return l.Write(u.Path)
}

// goBack gives the pending entry up and installs the confirmed one again, if there is one. That
// one is itself pending until it is back on, so a run cut short here is seen too.
func (u Updater) goBack(ctx context.Context, l Lock, tool string) error {
	s := l[tool].Drop()
	if s.Confirmed != nil {
		again := s
		again.Pending = s.Confirmed
		l[tool] = again
		if err := l.Write(u.Path); err != nil {
			return err
		}
		if err := u.put(ctx, tool, *s.Confirmed); err != nil {
			return fmt.Errorf("%w: %s %s: %w", ErrBroken, tool, s.Confirmed.Version, err)
		}
	}
	l[tool] = s
	return l.Write(u.Path)
}

func (u Updater) put(ctx context.Context, tool string, e Entry) error {
	if err := u.Host.Install(ctx, tool, e); err != nil {
		return err
	}
	return u.Host.Probe(ctx, tool, e)
}
