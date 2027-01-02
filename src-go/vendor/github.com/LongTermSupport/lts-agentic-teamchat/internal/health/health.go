// Package health is the root health tick, `teamchat-admin health --all` (Plan 00209
// SPEC-n2e.md HT1-HT6, DESIGN-v2-C-host.md 3.11.1-3.11.2): for every stamped team, at most four
// at once, the unit state and the loopback probe with the bounded restart, the team's view from
// the child, the backups and the free space, then under the team lock taken without waiting the
// LXC disconnected notices and the status record, written only if no other writer wrote since.
// systemd, the child, the backups and the guest probe are seams; this package holds the rules.
package health

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/teamlock"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// MaxParallel bounds the teams ticked at once (n2e-D5).
const MaxParallel = 4

// The results of one team's tick.
const (
	ResultWritten = "written"
	ResultDropped = "dropped"
	ResultFailed  = "failed"
)

// Clock is the tick's time: now, and the waits between probes.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

// Team is a stamped team as the tick needs it: its display name, its origin for a first record,
// and when it was applied.
type Team struct {
	ID        paths.TeamID
	Name      string
	Origin    string
	AppliedMS int64
}

// Teams is the stamps: every stamped team, and whether one is still stamped.
type Teams interface {
	Stamped(ctx context.Context) ([]Team, error)
	Stamp(ctx context.Context, team paths.TeamID) (bool, error)
}

// View is the child's read of a team (section 4 of the spec): its members (online unset), its
// humans, the problems it found, and, for a team that declares a standby, the presence state of the
// declared coordinator and of the standby by handle (a seat the homeserver has none for is left out).
type View struct {
	Members  []status.Member
	Humans   []status.Human
	Problems []status.Problem
	Presence map[string]string
	// Announced is, for a team that declares a standby, the declared seats with a kit announce in
	// the meta room no older than proto.KitAnnounceFresh, sorted; a seat not in it runs a kit the
	// host cannot tell stands in, or one restarted onto a kit that posts none.
	Announced []string
	// Verdicts is the model verdict word each enrolled seat's newest verdict event in the meta room
	// says, by handle, only for a seat whose newest event is no older than proto.ModelVerdictFresh
	// (Plan 00003 Task 3.3). A seat with none, or only an older one, is left out and decides nothing.
	Verdicts map[string]string
	// Roles is the roster's own role of each enrolled member, by handle: the record's role of a member
	// (Members) is a projection of its duty and says worker for a suspended seat.
	Roles map[string]string
	// Standby is the declared pair and who acts, nil for a team that declares no standby.
	Standby *StandbyFacts
}

// StandbyFacts are what the declaration and the roster say of a declared standby: the declared
// coordinator and standby, the seat that acts as coordinator now ("" for none), and whether either
// is gone, which is not an enrolled member of the team.
type StandbyFacts struct {
	Primary, Standby, Acting string
	PrimaryGone, StandbyGone bool
	// Resting is that the team is resting (Plan 00002 Task 0.3): its main room's newest real post
	// is a coordinator's wind-down or shut-down. A resting team gets no coordinator switch.
	Resting bool
	// Returning is the roster's returning marker (Plan 00002 Task 1.12a): the primary is back, and
	// the stand-in acting hands back after the wait.
	Returning bool
	// Pending is the coordinator switch the roster records and has not finished; its Promote is
	// empty when none is.
	Pending failover.Switch
}

// Viewer starts the child's read-only view of a team. A failure wraps ErrViewFiles when the
// team's own files cannot be read, ErrViewChild when the child failed or gave no answer, and is
// otherwise the homeserver's (a *matrix.Error or the context's).
type Viewer interface {
	View(ctx context.Context, team paths.TeamID) (View, error)
}

// The Viewer's own failure classes, whose texts a record carries.
var (
	ErrViewFiles = errors.New("the team's files could not be read")
	ErrViewChild = errors.New("the view's child did not answer")
)

// viewProblem is HT3's problem for a view that failed, its class and the fix for that class.
func viewProblem(team paths.TeamID, err error) status.Problem {
	what, health := "the team's rooms could not be read: ", "teamchat-admin health "+team.String()
	switch {
	case errors.Is(err, ErrViewFiles):
		return status.Problem{What: what + ErrViewFiles.Error(), Fix: health + ", then apply the team again (" + paths.PlayFile + ")"}
	case errors.Is(err, ErrViewChild):
		return status.Problem{What: what + ErrViewChild.Error(), Fix: health}
	}
	fix := health + ", then systemctl status " + paths.ServerUnit(team)
	if cause := what + matrix.Cause(err); status.OneLine(cause) {
		return status.Problem{What: cause, Fix: fix}
	}
	return status.Problem{What: what + matrix.Class(err), Fix: fix}
}

// BackupState is the newest usable backup (nil for none) and the last run's result.
type BackupState struct {
	Newest  *status.Newest
	LastRun string
}

// Backups answers a team's backups (C 3.12.1).
type Backups interface {
	State(ctx context.Context, team paths.TeamID) (BackupState, error)
}

// Space is the free and the total bytes of /var/lib's filesystem.
type Space interface {
	Space() (free, total int64, err error)
}

// Releaser frees a held team lock.
type Releaser interface{ Release() error }

// Locks takes a team's lock without waiting; a busy lock is teamlock.ErrBusy.
type Locks interface {
	TryLock(ctx context.Context, team paths.TeamID) (Releaser, error)
}

// Config is what a tick is made from; every part is required.
type Config struct {
	Clock     Clock
	Teams     Teams
	Units     Units
	Prober    Prober
	Viewer    Viewer
	Backups   Backups
	Restores  Restores
	Space     Space
	Guests    Guests
	Announcer Announcer
	Locks     Locks
	Leaves    Leaves
	// Reach is a team's reach through its terminator (host.AppliedReach on the host), and Timers
	// arm each probe's bound (X32).
	Reach  func(paths.TeamID) (host.Reach, error)
	Timers matrix.Timers
	// StatusPath and LXCOnlinePath name a team's two files (paths.StatusFile and
	// paths.LXCOnlineFile on the host).
	StatusPath    func(paths.TeamID) string
	LXCOnlinePath func(paths.TeamID) string
	// GID is the owner group the status record is given.
	GID int
	// Failover, Boot, Period and FailoverPath switch the coordinator failover decision on
	// (Plan 00002): the seam that carries a decision out, the host's boot clock, the period the
	// tick runs at and the path of the tick's runs file (paths.FailoverFile). They are given
	// together; with none the tick decides no switch.
	Failover     Failover
	Boot         BootClock
	Period       time.Duration
	FailoverPath func(paths.TeamID) string
	// FailoverGuard is asked under the team lock before the failover step acts, and refuses while
	// a restore, a carry or a drill import is recorded; it is given with the rest. A guard that
	// cannot tell is a refusal.
	FailoverGuard func(paths.TeamID) error
	// Diag receives the cause of a failover step that could not go on, by the problem's own words:
	// a problem names its cause as a fixed class and never carries an error's text, so the cause
	// goes here, to the tick's diagnostic output, and the write's own error comes back: a sink that
	// cannot be written to is a problem of its own. It is given with the rest.
	Diag func(team paths.TeamID, what string, err error) error
	// RecordSwitch records the host's failover switch where every roster derivation reads it
	// (Plan 00002 Task 4.9). RunAll, the timer's run, calls it once before it ticks any team and
	// is the only caller, so an operator's verb in another environment never flips the record;
	// nil records nothing.
	RecordSwitch func() error
	// Mirror is the roster mirror's heartbeat (Plan 00024): called each tick under the team lock,
	// after the failover step. nil beats nothing, as for a host with no mail channel.
	Mirror Mirror
}

// Tick is the health tick.
type Tick struct {
	cfg        Config
	failoverOn bool
}

// New is a tick; a config that lacks a part is refused.
func New(cfg Config) (*Tick, error) {
	parts := []any{cfg.Clock, cfg.Teams, cfg.Units, cfg.Prober, cfg.Viewer, cfg.Backups, cfg.Restores, cfg.Space, cfg.Guests, cfg.Announcer, cfg.Locks, cfg.Leaves, cfg.Timers}
	if slices.Contains(parts, nil) || cfg.StatusPath == nil || cfg.LXCOnlinePath == nil || cfg.Reach == nil {
		return nil, errors.New("health: every part of the config is required")
	}
	on, err := cfg.failoverConfigured()
	if err != nil {
		return nil, err
	}
	return &Tick{cfg: cfg, failoverOn: on}, nil
}

// Outcome is one team's tick: written, dropped (and why) or failed (and the error).
type Outcome struct {
	Team   paths.TeamID
	Result string
	Why    string
	Err    error
}

// RunAll ticks every stamped team, at most MaxParallel at once; a team's failure is its own
// outcome and never stops another's (HT1, DC7). The outcomes are in the stamps' order.
func (t *Tick) RunAll(ctx context.Context) ([]Outcome, error) {
	if t.cfg.RecordSwitch != nil {
		if err := t.cfg.RecordSwitch(); err != nil {
			return nil, fmt.Errorf("health: recording the host's failover switch: %w", err)
		}
	}
	teams, err := t.cfg.Teams.Stamped(ctx)
	if err != nil {
		return nil, fmt.Errorf("health: the stamped teams: %w", err)
	}
	out := make([]Outcome, len(teams))
	slots := make(chan struct{}, MaxParallel)
	var wg sync.WaitGroup
	for i, team := range teams {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			out[i] = t.Team(ctx, team)
		})
	}
	wg.Wait()
	return out, nil
}

// facts is what steps 1 to 4 found, before the lock.
type facts struct {
	prev     *status.Record
	seq      int64
	unit     UnitState
	probe    string
	events   []status.Event
	view     View
	guests   map[string]guestSeen
	problems []status.Problem
	backup   status.Backup
	// restore is the recorded restore, nil for none; while one is recorded the unit is never
	// restarted (HB3).
	restore *status.Restore
	disk    status.Disk
	// reach is the probes through the terminator under way, nil for none (X32); tlsRestarted is a
	// terminator the renewal restarted this tick, which is not probed.
	reach        *reaching
	tlsRestarted bool
	// viewFailed leaves step 6 alone: with no view there is no member to move on, and
	// lxc-online.json is kept as it was for the next tick.
	viewFailed bool
	restarted  bool
	// held is a caller holding the team lock (Refresh): no re-probe and no restart.
	held bool
}

// Team ticks one team (C 3.11.2).
func (t *Tick) Team(ctx context.Context, team Team) Outcome {
	f, err := t.gather(ctx, team, false)
	if errors.Is(err, errRemoved) {
		return Outcome{Team: team.ID, Result: ResultDropped, Why: errRemoved.Error()}
	}
	if err != nil {
		return Outcome{Team: team.ID, Result: ResultFailed, Err: err}
	}
	return t.write(ctx, team, f)
}

// gather is steps 1 to 4, changing nothing but a restart: without the team lock, or with
// held its caller's, which allows no restart.
func (t *Tick) gather(ctx context.Context, team Team, held bool) (*facts, error) {
	f := &facts{held: held}
	prev, found, err := status.Read(t.cfg.StatusPath(team.ID), team.ID)
	if err == nil && found {
		f.prev, f.seq = &prev, prev.Seq
	}
	if rsErr := t.restore(ctx, team.ID, f); rsErr != nil {
		return nil, rsErr
	}
	if hsErr := t.homeserver(ctx, team, f); hsErr != nil {
		return nil, hsErr
	}
	tlsErr := t.terminator(ctx, team, f)
	defer f.reach.abandon()
	if tlsErr != nil {
		return nil, tlsErr
	}
	view, err := t.cfg.Viewer.View(ctx, team.ID)
	if err != nil {
		f.viewFailed = true
		f.problems = append(f.problems, viewProblem(team.ID, err))
	} else {
		f.view = view
		f.problems = append(f.problems, view.Problems...)
	}
	f.guests = t.probeGuests(ctx, team.ID, f)
	if err := t.backups(ctx, team, f); err != nil {
		return nil, err
	}
	if err := t.disk(f); err != nil {
		return nil, err
	}
	f.problems = append(f.problems, f.reach.collect()...)
	return f, nil
}

// backups is step 4's backups: older than BackupAge, a failed last run, or none BackupAge after
// the team was applied, is a problem.
func (t *Tick) backups(ctx context.Context, team Team, f *facts) error {
	state, err := t.cfg.Backups.State(ctx, team.ID)
	if err != nil {
		return fmt.Errorf("health: the backups of %s: %w", team.ID, err)
	}
	f.backup = status.Backup{Newest: state.Newest, LastRun: state.LastRun}
	floor := t.cfg.Clock.Now().Add(-BackupAge).UnixMilli()
	fix := "systemctl status teamchat-backup.service"
	switch {
	case state.LastRun == status.RunFailed:
		f.problems = append(f.problems, status.Problem{What: "the backup's last run failed", Fix: fix})
	case state.Newest == nil && team.AppliedMS < floor:
		f.problems = append(f.problems, status.Problem{What: "the backup has not run since the team was applied", Fix: fix})
	case state.Newest != nil && state.Newest.TimeMS < floor:
		f.problems = append(f.problems, status.Problem{What: "the backup is older than 36 hours", Fix: fix})
	}
	return nil
}

// BackupAge is how old the newest backup may be (C 3.11.2 step 4: 1.5 days).
const BackupAge = 36 * time.Hour

// MinFree is the free space below which /var/lib is a problem, unless a tenth is larger.
const MinFree = 2 << 30

// disk is step 4's free space: below the larger of a tenth and MinFree is a problem.
func (t *Tick) disk(f *facts) error {
	free, total, err := t.cfg.Space.Space()
	if err != nil {
		return fmt.Errorf("health: the free space of /var/lib: %w", err)
	}
	if total <= 0 || free < 0 || free > total || total > math.MaxInt64/100 {
		return errors.New("health: the free space of /var/lib is not a fraction of its size")
	}
	f.disk = status.Disk{FreeBytes: free, FreePct: free * 100 / total}
	if free < max(total/10, MinFree) {
		f.problems = append(f.problems, status.Problem{What: "free space on /var/lib is low", Fix: "free space on the filesystem of /var/lib"})
	}
	return nil
}

// write is steps 5 and 6, under the team lock taken without waiting.
func (t *Tick) write(ctx context.Context, team Team, f *facts) Outcome {
	lock, err := t.cfg.Locks.TryLock(ctx, team.ID)
	if err != nil {
		return dropOrFail(team.ID, err)
	}
	out := t.locked(ctx, team, f)
	if err := lock.Release(); err != nil && out.Err == nil {
		out = Outcome{Team: team.ID, Result: ResultFailed, Err: err}
	}
	return out
}

func dropOrFail(team paths.TeamID, err error) Outcome {
	if isBusy(err) {
		return Outcome{Team: team, Result: ResultDropped, Why: "busy: " + err.Error()}
	}
	return Outcome{Team: team, Result: ResultFailed, Err: err}
}

func isBusy(err error) bool { return errors.Is(err, teamlock.ErrBusy) }

func (t *Tick) locked(ctx context.Context, team Team, f *facts) Outcome {
	stamped, err := t.cfg.Teams.Stamp(ctx, team.ID)
	if err != nil {
		return Outcome{Team: team.ID, Result: ResultFailed, Err: err}
	}
	if !stamped {
		return Outcome{Team: team.ID, Result: ResultDropped, Why: "the team was removed"}
	}
	path := t.cfg.StatusPath(team.ID)
	now, found, err := status.Read(path, team.ID)
	current := int64(0)
	if err == nil && found {
		current = now.Seq
	}
	if current != f.seq {
		return Outcome{Team: team.ID, Result: ResultDropped, Why: "another writer wrote the record"}
	}
	var members []status.Member
	var problems []status.Problem
	if !f.viewFailed {
		if members, problems, err = t.online(ctx, team.ID, f); err != nil {
			return Outcome{Team: team.ID, Result: ResultFailed, Err: err}
		}
	}
	problems = append(problems, verdictProblems(f.view)...)
	problems = append(problems, t.failoverStep(ctx, team, f)...)
	problems = append(problems, t.mirrorStep(ctx, team, f)...)
	rec := t.record(team, f, members, problems)
	if err := status.Write(path, rec, t.cfg.GID); err != nil {
		return Outcome{Team: team.ID, Result: ResultFailed, Err: err}
	}
	return Outcome{Team: team.ID, Result: ResultWritten}
}

// record is the status record this tick writes after f.prev.
func (t *Tick) record(team Team, f *facts, members []status.Member, problems []status.Problem) status.Record {
	rec := t.base(team, f.prev)
	rec.Homeserver = status.Homeserver{Unit: f.unit.Active, NRestarts: f.unit.NRestarts, Probe: f.probe}
	if !f.unit.ActiveSince.IsZero() {
		rec.Homeserver.SinceMS = f.unit.ActiveSince.UnixMilli()
	}
	rec.Members, rec.Humans = members, f.view.Humans
	rec.Backup, rec.Disk, rec.Restore = f.backup, f.disk, f.restore
	rec.Problems = slices.Concat(f.problems, problems)
	rec.Events = status.KeepEvents(slices.Concat(rec.Events, f.events), t.cfg.Clock.Now())
	return rec
}

// base is the next record after prev with the name and the origin set: a field another writer
// owns (the migration's) is kept as it was.
func (t *Tick) base(team Team, prev *status.Record) status.Record {
	rec := status.Next(prev, team.ID, t.cfg.Clock.Now())
	rec.Name = team.Name
	if prev == nil {
		rec.Origin = team.Origin
	}
	return rec
}
