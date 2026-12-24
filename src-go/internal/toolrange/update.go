package toolrange

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/releasever"
)

var (
	// ErrBroken is a failed change whose old version did not go back on either.
	ErrBroken = errors.New("the version before did not go back on")
	// ErrNotAllowed is a version the range file, or a hold on this host, keeps off.
	ErrNotAllowed = errors.New("that version is not allowed here")
)

// Step is one tool's version to put on.
type Step struct {
	Tool  string
	Entry Entry
}

// Host runs the plays that own the tools of steps, once for all of them, and asks an installed
// tool for its version and self-check. The plays read the lock file: a tool's pending entry when
// it has one, else its confirmed one. WriteLock replaces that file, which is root's.
type Host interface {
	WriteLock(ctx context.Context, path string, l Lock) error
	Install(ctx context.Context, steps []Step) error
	Probe(ctx context.Context, tool string, e Entry) error
}

// Updater changes the versions of tools on this host. The caller holds the play lock, so nothing
// else writes the lock file meanwhile.
type Updater struct {
	Resolver Resolver
	Host     Host
	Path     string           // the lock file
	Pins     map[string]Entry // what a tool with no lock entry may be on; see read
}

// Outcome is what an update did to one tool.
type Outcome struct {
	Tool      string
	Now       Entry
	Changed   bool
	Signed    bool      // the entry made from the pin was replaced by the signed one, nothing installed
	Refused   []Refusal // newer releases that were not taken
	Followers []Outcome
}

// Update puts the newest allowed release of row on, and of each follower the version that release
// names, as one change; or it leaves the host as it is.
func (u Updater) Update(ctx context.Context, row Row, followers ...Row) (Outcome, error) {
	l, err := u.settled(ctx)
	if err != nil {
		return Outcome{Tool: row.Tool}, err
	}
	next, out, err := u.plan(ctx, l, row, followers)
	if err != nil {
		return out, err
	}
	return out, u.apply(ctx, next)
}

// plan is l with the change Update would make pending, and what that change is. It writes nothing.
func (u Updater) plan(ctx context.Context, l Lock, row Row, followers []Row) (Lock, Outcome, error) {
	if err := l.alone(row); err != nil {
		return nil, Outcome{Tool: row.Tool}, err
	}
	was := l[row.Tool].Locked()
	found, err := u.Resolver.Resolve(ctx, row, was)
	out := Outcome{Tool: row.Tool, Refused: found.Refused}
	if err != nil {
		return nil, out, err
	}
	lead := found.Chosen.Entry()
	down := lead.Version.Compare(was.Version) < 0
	picked := make([]Entry, len(followers))
	for i, f := range followers {
		c, err := u.follow(ctx, found.Chosen, down, f, l[f.Tool].Locked())
		if err != nil {
			return nil, out, fmt.Errorf("%s %s: %w", row.Tool, lead.Version, err)
		}
		picked[i] = c.Entry()
		if lead.With == nil {
			lead.With = map[string]releasever.Version{}
		}
		lead.With[f.Tool] = c.Version
	}
	next := maps.Clone(l)
	if out.Now, out.Changed, out.Signed, err = take(next, row.Tool, lead); err != nil {
		return nil, out, err
	}
	for i, f := range followers {
		o := Outcome{Tool: f.Tool}
		if o.Now, o.Changed, o.Signed, err = take(next, f.Tool, picked[i]); err != nil {
			return nil, out, err
		}
		out.Followers = append(out.Followers, o)
	}
	return next, out, nil
}

// here is whether this host has the tool, or was getting it when a run was cut short.
func (s State) here() bool { return s.Confirmed != nil || s.Pending != nil }

// alone refuses a change that starts from a follower whose leader is on this host.
func (l Lock) alone(row Row) error {
	if row.Follows != "" && l[row.Follows].here() {
		return fmt.Errorf("%w: %s changes only with %s", ErrNotAllowed, row.Tool, row.Follows)
	}
	return nil
}

// follow is the release of row that lead's manifest names; down is lead going back itself.
func (u Updater) follow(ctx context.Context, lead Candidate, down bool, row Row, lock *Locked) (Candidate, error) {
	v, err := lead.names(row.Tool)
	if err != nil {
		return Candidate{}, err
	}
	if v.Compare(lock.Version) < 0 && !down && !row.excepts(lock.Version) {
		return Candidate{}, fmt.Errorf("it goes with %s %s: %w: older than the locked %s (to step down, put that on the except list of %s)", row.Tool, v, ErrNotAllowed, lock.Version, row.Tool)
	}
	c, err := u.Resolver.Exact(ctx, row, v, lock)
	if err != nil {
		return Candidate{}, fmt.Errorf("it goes with %s %s: %w", row.Tool, v, err)
	}
	return c, nil
}

// take makes e tool's pending entry in l. When that version is on already, e only replaces its
// record: that was a pin's, or signed by a key since replaced.
func take(l Lock, tool string, e Entry) (now Entry, changed, signed bool, err error) {
	s := l[tool]
	if s.Confirmed != nil && s.Confirmed.Version == e.Version {
		signed = s.Confirmed.KeyID == LegacyPin
		s.Confirmed = &e
		l[tool] = s
		return e, false, signed, nil
	}
	s, err = s.Propose(e)
	l[tool] = s
	return e, true, false, err
}

// RollBack puts the version of row before the confirmed one back, and with it the version of each
// follower that it goes with. After a run cut short, it puts back what was confirmed.
func (u Updater) RollBack(ctx context.Context, row Row, followers ...Row) error {
	l, err := u.read(ctx)
	if err != nil {
		return err
	}
	if err := l.alone(row); err != nil {
		return err
	}
	if len(l.pending()) > 0 {
		_, err = u.settled(ctx)
		return err
	}
	next := maps.Clone(l)
	s, err := l[row.Tool].RollBack()
	if err != nil {
		return fmt.Errorf("%s: %w", row.Tool, err)
	}
	next[row.Tool] = s
	for _, f := range followers {
		if next[f.Tool], err = beside(l[f.Tool], f.Tool, *s.Pending); err != nil {
			return fmt.Errorf("%s %s: %w", row.Tool, s.Pending.Version, err)
		}
	}
	for _, r := range append([]Row{row}, followers...) {
		if next[r.Tool].Pending == nil {
			continue
		}
		wrong, err := faults(r, *next[r.Tool].Pending, u.Resolver.Verifier)
		if err != nil {
			return err
		}
		if len(wrong) > 0 {
			return fmt.Errorf("%w: %s %s: %s", ErrNotAllowed, r.Tool, next[r.Tool].Pending.Version, strings.Join(wrong, "; "))
		}
	}
	return u.apply(ctx, next)
}

// beside is the state of a follower when lead goes back on. The version it leaves is not held:
// the next release of the leader may name it again.
func beside(s State, tool string, lead Entry) (State, error) {
	want, ok := lead.With[tool]
	switch {
	case !ok:
		return s, fmt.Errorf("%w: the lock does not say which %s it goes with", ErrNothing, tool)
	case s.Confirmed != nil && s.Confirmed.Version == want:
		return s, nil
	case s.Previous == nil || s.Confirmed == nil || s.Previous.Version != want:
		return s, fmt.Errorf("%w: it goes with %s %s, which the lock no longer has", ErrNothing, tool, want)
	}
	next, err := s.RollBack()
	return next.Release(s.Confirmed.Version), err
}

// pending are the tools with a change that is not finished.
func (l Lock) pending() []string {
	var out []string
	for _, tool := range slices.Sorted(maps.Keys(l)) {
		if l[tool].Pending != nil {
			out = append(out, tool)
		}
	}
	return out
}

// settled is the lock with nothing pending: what a run cut short left is given up.
func (u Updater) settled(ctx context.Context) (Lock, error) {
	l, err := u.read(ctx)
	if err != nil || len(l.pending()) == 0 {
		return l, err
	}
	return l, u.goBack(ctx, l)
}

// apply writes l, installs its pending entries and confirms them all, or goes back.
func (u Updater) apply(ctx context.Context, l Lock) error {
	if err := u.Host.WriteLock(ctx, u.Path, l); err != nil {
		return err
	}
	tools := l.pending()
	if err := u.put(ctx, l, tools); err != nil {
		return errors.Join(err, u.goBack(ctx, l))
	}
	for _, tool := range tools {
		s, err := l[tool].Confirm()
		if err != nil {
			return err
		}
		l[tool] = s
	}
	if len(tools) == 0 {
		return nil
	}
	return u.Host.WriteLock(ctx, u.Path, l)
}

// goBack gives the pending entries up and installs the confirmed ones again, where there are any.
// Those are themselves pending until they are back on, so a run cut short here is seen too.
func (u Updater) goBack(ctx context.Context, l Lock) error {
	var again []string
	for _, tool := range l.pending() {
		s := l[tool].Drop()
		if s.Confirmed != nil {
			again = append(again, tool)
			s.Pending = s.Confirmed
		}
		l[tool] = s
	}
	if len(again) > 0 {
		if err := u.Host.WriteLock(ctx, u.Path, l); err != nil {
			return err
		}
		if err := u.put(ctx, l, again); err != nil {
			return fmt.Errorf("%w: %w", ErrBroken, err)
		}
	}
	for _, tool := range again {
		s := l[tool]
		s.Pending = nil
		l[tool] = s
	}
	return u.Host.WriteLock(ctx, u.Path, l)
}

// put installs the pending entries of tools and probes each.
func (u Updater) put(ctx context.Context, l Lock, tools []string) error {
	if len(tools) == 0 {
		return nil
	}
	steps := make([]Step, len(tools))
	names := make([]string, len(tools))
	for i, tool := range tools {
		steps[i] = Step{Tool: tool, Entry: *l[tool].Pending}
		names[i] = tool + " " + steps[i].Entry.Version.String()
	}
	if err := u.Host.Install(ctx, steps); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(names, ", "), err)
	}
	for i, s := range steps {
		if err := u.Host.Probe(ctx, s.Tool, s.Entry); err != nil {
			return fmt.Errorf("%s: %w", names[i], err)
		}
	}
	return nil
}
