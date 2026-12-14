// Package check is the host's periodic skill check (Plan 00014 Task 3.1, 3.3): when the
// configured interval has elapsed it fetches the newest verified stable tag, saves it to the
// store, and records what happened in a state file beside the store. A failure keeps the last
// good version, is recorded by name, and is returned: never a log line and a carry on.
package check

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/store"
)

// The interval's bounds: configuration outside them is refused.
const (
	Floor   = time.Hour
	Ceiling = 12 * time.Hour
)

// The refusals of the configuration.
var (
	ErrInterval = errors.New("the check interval is not from one hour to twelve hours")
	ErrNoSigner = errors.New("no pinned signer is configured, so nothing could be verified")
)

// Outcome is what a check did.
type Outcome string

// The outcomes.
const (
	// NotDue is a check that found the interval not yet elapsed and fetched nothing.
	NotDue    Outcome = "not-due"
	Unchanged Outcome = "unchanged"
	Updated   Outcome = "updated"
	Failed    Outcome = "failed"
)

// Source is where the newest verified tag comes from; fetch.Fetcher is one.
type Source interface {
	Latest(ctx context.Context, accepted map[string]string) (fetch.Result, error)
}

// Store is where a verified version is kept; store.Store is one.
type Store interface {
	Current() (skills.Skills, error)
	Save(skills.Skills) error
}

// Config is one check's settings.
type Config struct {
	Source Source
	Store  Store
	// Dir is the directory the state file is kept in, the store's own.
	Dir      string
	Interval time.Duration
	// Signer identifies the pinned signer (a fingerprint or the signers file's digest). A change
	// of it makes the check due at once and drops the tags accepted under the old one.
	Signer string
	Now    func() time.Time
}

// Result is a check's outcome. Old and New are the versions in use before and after; Err is the
// failure of a Failed check and ErrName its name.
type Result struct {
	Outcome Outcome
	Old     string
	New     string
	Err     error
	ErrName string
}

// ParseInterval reads a duration such as 6h and refuses one outside the bounds.
func ParseInterval(s string) (time.Duration, error) {
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("%w: %q: %w", ErrInterval, s, err)
	}
	return d, validInterval(d)
}

func validInterval(d time.Duration) error {
	if d < Floor || d > Ceiling {
		return fmt.Errorf("%w: %s", ErrInterval, d)
	}
	return nil
}

// Run does one check. The error is non-nil when the check is refused or Failed; a state that
// cannot be written is ErrState, joined to the failure that was being recorded.
func Run(ctx context.Context, c Config) (Result, error) {
	if err := validInterval(c.Interval); err != nil {
		return Result{}, err
	}
	if c.Signer == "" {
		return Result{}, ErrNoSigner
	}
	prev, err := ReadState(c.Dir)
	if err != nil && !errors.Is(err, ErrNoState) {
		return Result{}, err
	}
	known := err == nil
	now := c.Now()
	if known && prev.Signer == c.Signer && now.Sub(prev.Time) < c.Interval {
		return Result{Outcome: NotDue, Old: prev.Version, New: prev.Version}, nil
	}
	accepted := map[string]string{}
	if known && prev.Signer == c.Signer {
		accepted = prev.Accepted
	}
	cur, err := c.Store.Current()
	if err != nil && !errors.Is(err, store.ErrNone) {
		return c.fail(now, accepted, "", err)
	}
	res, err := c.Source.Latest(ctx, copyOf(accepted))
	if err != nil {
		return c.fail(now, accepted, cur.Version, err)
	}
	if err := c.Store.Save(res.Skills); err != nil {
		return c.fail(now, accepted, cur.Version, err)
	}
	accepted[res.Tag] = res.Object
	out := Result{Outcome: Updated, Old: cur.Version, New: res.Skills.Version}
	if cur.Version == res.Skills.Version {
		out.Outcome = Unchanged
	}
	return out, c.record(State{Time: now, Outcome: out.Outcome, Version: out.New, Signer: c.Signer, Accepted: accepted})
}

func copyOf(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (c Config) record(s State) error { return writeState(c.Dir, s) }

// fail records and returns a failed check; the version in use stays version.
func (c Config) fail(now time.Time, accepted map[string]string, version string, cause error) (Result, error) {
	name := Name(cause)
	st := State{
		Time: now, Outcome: Failed, Version: version, Signer: c.Signer, Accepted: accepted,
		Error: name, Message: cause.Error(),
	}
	res := Result{Outcome: Failed, Old: version, New: version, Err: cause, ErrName: name}
	return res, errors.Join(cause, c.record(st))
}
