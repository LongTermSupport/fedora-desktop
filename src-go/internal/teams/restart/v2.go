package restart

import (
	"context"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessclose"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/shutdown"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// V2Finder finds a v2 team's sessions on this machine: shutdown's resolvers, which a v2 team's
// restart shares with its shutdown and wind-down.
type V2Finder interface {
	ResolveV2(ctx context.Context, snap *board.Snapshot, team string) shutdown.V2Found
}

// A v2 (teamchat) session has no supervisor request to restart it in place: its keeper is the
// session's own process, and whether one survives an in-place restart is not verified on a real
// machine. So a v2 session is restarted as a person would: closed (/compact, then /exit, through
// sessclose, as ccy-teams shutdown closes it), then started again from its own record, which the
// close's end removes and this puts back first, resuming its conversation by id with its seats
// (conversation.StartPlan: the seats' record carries the conversation a clean /exit removed from
// the session's own).

// forV2 is the restart of a v2 team: its host sessions closed and started again, its other
// members left out and named.
func (r *Restart) forV2(ctx context.Context, snap *board.Snapshot, team string, yes bool) term.ExitCode {
	p := r.planV2(ctx, snap, team)
	if len(p.jobs) == 0 && len(p.leftOut) == 0 {
		r.tell("Team " + team + " has no member on this desktop to restart.")
		return term.ExitOK
	}
	r.preview(team, p)
	acting := p.acting()
	if acting == 0 {
		return r.report(team, p)
	}
	if code, proceed := r.confirm(ctx, team, acting, yes); !proceed {
		return code
	}
	r.cycleAll(ctx, p.jobs)
	r.waitAll(ctx, p.jobs)
	return r.report(team, p)
}

// planV2 is a job for each host session shutdown's finding gives for the team, and its other
// members left out: an LXC seat's session (restart it inside its container), a member on another
// machine, a stopped container and a seat with no session.
func (r *Restart) planV2(ctx context.Context, snap *board.Snapshot, team string) plan {
	found := r.V2.ResolveV2(ctx, snap, team)
	var p plan
	for _, s := range found.Sessions {
		if s.Guest != nil {
			p.leftOut = append(p.leftOut, leftOut{s.Handle, whyLxc})
			continue
		}
		j := &job{name: s.Name, handle: s.Handle, seat: s.Handle, team: team, v2: true}
		r.prepareV2(j)
		p.jobs = append(p.jobs, j)
	}
	for _, n := range found.Unreached {
		p.leftOut = append(p.leftOut, leftOut{n.Member, n.Why})
	}
	for _, n := range append(found.Offline, found.Idle...) {
		p.leftOut = append(p.leftOut, leftOut{n.Member, n.Why})
	}
	return p
}

// prepareV2 reads the session's record before anything is closed: a session with no record to
// start again from would be ended for good.
func (r *Restart) prepareV2(j *job) {
	store, err := r.Registry()
	if err == nil {
		j.rec, j.file, err = store.Find(j.name)
	}
	if err != nil {
		j.done(resultFailed, "its session record could not be read: "+err.Error())
		return
	}
	if info, err := os.Stat(j.rec.Dir); err != nil || !info.IsDir() {
		j.done(resultFailed, "its folder no longer exists: "+j.rec.Dir)
		return
	}
	j.dir, j.action = j.rec.Dir, actCycle
}

// cycleAll closes every session together (as shutdown does), then starts each one that ended.
func (r *Restart) cycleAll(ctx context.Context, jobs []*job) {
	var cycling []*job
	var targets []sessclose.Target
	for _, j := range jobs {
		if j.result == resultPending && j.action == actCycle {
			cycling = append(cycling, j)
			targets = append(targets, sessclose.Target{Name: j.name})
		}
	}
	results := r.Closer.Close(ctx, targets)
	for i, j := range cycling {
		switch {
		case i >= len(results) || results[i].Name != j.name:
			j.done(resultFailed, "the close returned no result for it")
		case results[i].Outcome == sessclose.Exited || results[i].Outcome == sessclose.Stopped:
			r.startAgain(ctx, j)
		default:
			j.done(resultFailed, "not closed, so not started again: "+results[i].Note)
		}
		j.started = r.Now()
	}
}

// startAgain puts the ended session's record back, works out how it resumes, and starts it.
func (r *Restart) startAgain(ctx context.Context, j *job) {
	const left = "closed, but not started again: "
	store, err := r.Registry()
	if err == nil {
		err = store.Write(j.rec)
	}
	if err == nil {
		_, j.file, err = store.Find(j.name)
	}
	if err != nil {
		j.done(resultFailed, left+"its record could not be put back: "+err.Error())
		return
	}
	start, err := conversation.StartPlan(j.rec, conversation.Here(r.Getenv))
	if err != nil {
		j.done(resultFailed, left+err.Error())
		return
	}
	j.id, j.fresh, j.args, j.action = start.ID, start.Fresh, start.Args, actStart
	if r.start(ctx, j); j.result == resultFailed {
		j.note = left + j.note
	}
}

// v2Unheld is the first seat of the session's team whose seat lock is not held by a live run, "" when
// it is.
func (r *Restart) v2Unheld(j *job) (string, error) {
	store, err := r.SeatStore()
	if err != nil {
		return "", err
	}
	team, err := paths.ParseTeamID(j.team)
	if err != nil {
		return "", err
	}
	session, err := paths.ParseSessionName(j.name)
	if err != nil {
		return "", err
	}
	k, err := r.Keeper(store, session, team)
	if err != nil {
		return "", err
	}
	if k == seat.KeeperRunning {
		return "", nil
	}
	return j.handle + "@" + j.team, nil
}
