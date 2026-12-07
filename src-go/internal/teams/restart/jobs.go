package restart

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/restore"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessprobe"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/hot"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tmuxccy"
)

// result is where a session's restart stands.
type result int

const (
	resultPending result = iota
	resultDone
	resultFailed
	resultLeft
)

// action is what is done to a session.
type action int

const (
	actNone action = iota
	// actInPlace asks a running ccy session's supervisor to restart it (B4).
	actInPlace
	// actStart starts a stopped session again (B6).
	actStart
	// actCycle closes a running v2 session, then starts it again from its record (v2.go).
	actCycle
)

// stateRunning is podman's word for a running container.
const stateRunning = "running"

// seatRef is one seat a session names.
type seatRef struct{ dir, seat, team string }

func (s seatRef) String() string { return s.seat + "@" + s.team }

// leftOut is a member this restart does not touch, and why (B3).
type leftOut struct{ member, why string }

// job is one session: what it is, what is done to it, and how far it has gone.
type job struct {
	name, dir, seat, handle string
	seats                   []seatRef
	rec                     registry.Record
	// file is the registry file rec was read from, which the restarted session's trampoline
	// removes when it ends; it need not be named after the session (fedora-desktop#398).
	file   string
	action action

	// id is the conversation a start resumes (none when fresh), args the launcher's arguments,
	// launcher the fixed table's program for the record's prefix (registry.Launcher).
	id       string
	args     []string
	launcher string
	// memDir is a running ccy session's membership directory, generation its desired one's.
	memDir     string
	generation int
	// container is the running session's container before the request; wrote is whether this
	// restart wrote the request (a first join's already pending is not ours, joinPending).
	container string

	started time.Time
	result  result
	note    string

	wrote       bool
	joinPending bool
	// fresh is a start with no conversation to resume (see id).
	fresh bool
	// v2 is a teamchat session of team: closed and started again, its seat lock (not the v1 seat
	// list) saying whether it holds its seat.
	v2   bool
	team string
}

func (j *job) done(r result, note string) { j.result, j.note = r, note }

// startedWords is how a started session was started.
func (j *job) startedWords() string {
	words := "started"
	if j.v2 {
		words = "closed, then started"
	}
	if j.fresh {
		return words + " fresh"
	}
	return words + ", resuming conversation " + j.id
}

// heldWords names the seats a session holds again, in the words of its report.
func (j *job) heldWords() string {
	if j.v2 {
		seats := j.v2Seats()
		return "seat" + plural(len(seats)) + " " + strings.Join(seats, ", ")
	}
	return seatWords(j.seats)
}

// plan is what the preview says will be done to the session.
func (j *job) plan() string {
	switch {
	case j.result == resultFailed:
		return "cannot be restarted: " + j.note
	case j.result == resultLeft:
		return j.note
	case j.action == actCycle:
		return "running, so it is closed (compacted, then /exit) and started again, resuming its conversation"
	case j.action == actInPlace:
		return "running, so it restarts in place at its next idle moment, resuming its conversation in a fresh container"
	case j.action == actStart && j.fresh:
		return "stopped, so it is started fresh (its record is marked fresh-if-no-conversation, and it has no conversation to resume)"
	case j.action == actStart:
		return "stopped, so it is started, resuming conversation " + j.id
	}
	return j.note
}

// plan is the team's sessions, one job each, and its members left out.
type plan struct {
	jobs    []*job
	leftOut []leftOut
}

// acting is how many sessions will be restarted or started.
func (p *plan) acting() int {
	n := 0
	for _, j := range p.jobs {
		if j.result == resultPending && j.action != actNone {
			n++
		}
	}
	return n
}

// planFor is a job for each session a record names for a seat of team, and the members left out
// (B2, B3); each job is then worked out from its record and whether it runs.
func (r *Restart) planFor(snap *board.Snapshot, team string) plan {
	var p plan
	for _, row := range snap.Rows {
		if row.Team != team {
			continue
		}
		switch {
		case row.Kind == board.KindTeam, row.Kind == board.KindHuman, row.State == wordParked:
		case row.Kind.IsSession() && row.Dir != "-":
			p.addSeat(snap, team, row)
		case row.Kind == kindLxc:
			p.leftOut = append(p.leftOut, leftOut{row.Handle, whyLxc})
		default:
			p.leftOut = append(p.leftOut, leftOut{row.Handle, whyElsewhere})
		}
	}
	if why := snap.MembersUnknown[team]; why != "" {
		p.leftOut = append(p.leftOut, leftOut{
			"the members of " + team,
			"the team's members could not be read (" + why + "), so members outside this desktop's checkouts are not listed",
		})
	}
	for _, j := range p.jobs {
		_, live := snap.Live[j.name]
		r.prepare(j, team, live)
	}
	return p
}

// addSeat makes a job of the session a seat row's record names, once per session; a member's
// or held seat no record names has nothing to restart, and is named.
func (p *plan) addSeat(snap *board.Snapshot, team string, row board.Row) {
	if row.Record == "" {
		// A free seat that is no member's is only a seat in the checkout: nothing to name.
		if !row.Held && row.Role == "" {
			return
		}
		member := row.Member + "@" + team + " (" + row.Handle + ")"
		p.leftOut = append(p.leftOut, leftOut{member, "nothing recorded to restart; Start a ccy session in " + team})
		return
	}
	if slices.ContainsFunc(p.jobs, func(j *job) bool { return j.name == row.Record }) {
		return
	}
	p.jobs = append(p.jobs, &job{name: row.Record, dir: row.Dir, seat: row.Member, handle: row.Handle, seats: seatsOf(snap, row.Record, team)})
}

// seatsOf is every seat the session names: the team's first, then the others by team.
func seatsOf(snap *board.Snapshot, name, team string) []seatRef {
	keys := snap.Seats.SeatsOf(name)
	refs := make([]seatRef, 0, len(keys))
	for _, k := range keys {
		refs = append(refs, seatRef{dir: k.Dir, seat: k.Seat, team: k.Team})
	}
	slices.SortFunc(refs, func(a, b seatRef) int {
		if (a.team == team) != (b.team == team) {
			if a.team == team {
				return -1
			}
			return 1
		}
		return strings.Compare(a.team+"@"+a.seat, b.team+"@"+b.seat)
	})
	return refs
}

// prepare works out from the record what is done to the session, or why nothing can be.
func (r *Restart) prepare(j *job, team string, live bool) {
	store, err := r.Registry()
	if err == nil {
		j.rec, j.file, err = store.Find(j.name)
	}
	if err != nil {
		j.done(resultFailed, "its session record could not be read: "+err.Error())
		return
	}
	again := "/exit it, then run ccy-teams restart " + team + " again to start it"
	switch {
	case live && j.rec.Prefix == membership.KindCC:
		j.done(resultLeft, "left running: a cc session has no supervisor to restart it; "+again)
	case live:
		r.prepareInPlace(j, again)
	default:
		r.prepareStart(j)
	}
}

// prepareInPlace is D8: the session's supervisor restarts it, so it must have one and a
// membership directory to be asked through.
func (r *Restart) prepareInPlace(j *job, again string) {
	supervised, err := registry.Supervised(j.rec.Prefix, j.rec.Dir, j.rec.Args)
	if err != nil {
		j.done(resultFailed, "whether it runs under the ccy supervisor could not be told: "+err.Error()+"; "+again)
		return
	}
	if !supervised {
		j.done(resultFailed, "it runs without the ccy supervisor (--no-supervise, or its checkout ships none), which is what restarts it in place; "+again)
		return
	}
	runtime := r.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(runtime) {
		j.done(resultFailed, "XDG_RUNTIME_DIR is not an absolute path, so its membership directory cannot be found")
		return
	}
	run, err := r.Lookup.Running(runtime, membership.KindCcy, j.rec)
	switch {
	case err != nil:
		j.done(resultFailed, "its supervisor cannot be asked: "+err.Error())
	case run.Bus == hot.BusV2:
		j.done(resultFailed, "it runs on teamchat (v2), and ccy-teams restart restarts only agent-bus (v1) sessions in place; "+again)
	case run.Bus == hot.BusNone:
		j.done(resultFailed, "its supervisor cannot be asked: it has no agent-bus membership ("+run.Dir+")")
	default:
		j.memDir, j.generation, j.action = run.Dir, run.V1.Generation, actInPlace
	}
}

// folderRefusal is why a record's folder cannot be started in: "" when it is a directory, that it
// no longer exists when it is not there or not a directory, and the failure itself when it
// could not be looked at.
func folderRefusal(dir string) string {
	info, err := os.Stat(dir)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return "its folder could not be looked at: " + err.Error()
	case err != nil || !info.IsDir():
		return "its folder no longer exists: " + dir
	}
	return ""
}

// prepareStart is B6: started as a restore starts a record (conversation.StartPlan): by its
// recorded conversation, or fresh for a record marked fresh-if-no-conversation that has none to
// resume.
func (r *Restart) prepareStart(j *job) {
	if why := folderRefusal(j.rec.Dir); why != "" {
		j.done(resultFailed, why)
		return
	}
	launcher, err := registry.Launcher(r.Getenv, j.rec)
	if err == nil {
		err = registry.ReplayRefusal(j.rec)
	}
	if err != nil {
		j.done(resultFailed, err.Error()+"; it is not started")
		return
	}
	start, err := conversation.StartPlan(j.rec, conversation.Here(r.Getenv))
	if err != nil {
		j.done(resultFailed, strings.TrimPrefix(err.Error(), j.rec.Name+": "))
		return
	}
	j.id, j.fresh, j.args, j.launcher, j.action = start.ID, start.Fresh, start.Args, launcher, actStart
}

// actAll makes every request and start before anything is waited for (B7).
func (r *Restart) actAll(ctx context.Context, jobs []*job) {
	for _, j := range jobs {
		if j.result != resultPending {
			continue
		}
		switch j.action {
		case actInPlace:
			r.askToRestart(ctx, j)
		case actStart:
			r.start(ctx, j)
		case actNone, actCycle:
		}
		j.started = r.Now()
	}
}

// askToRestart notes the session's container and writes the request; a first join's relaunch
// already pending is the same restart, so it is left as it is.
func (r *Restart) askToRestart(ctx context.Context, j *job) {
	running, err := r.containers(ctx)
	if err != nil {
		j.done(resultFailed, err.Error())
		return
	}
	if j.container = running[j.name]; j.container == "" {
		j.done(resultLeft, "offline: its container is stopped (its tmux session is still open), "+
			"so there is nothing to restart in place; ccy-sessions ends the leftover tmux session")
		return
	}
	pending, err := membership.RelaunchPending(j.memDir)
	if err == nil && !pending {
		err = membership.WriteRestart(j.memDir, j.generation, r.Now())
		j.wrote = err == nil
	}
	if err != nil {
		j.done(resultFailed, "the restart could not be asked for: "+err.Error())
		return
	}
	j.joinPending = pending
}

// start starts the stopped session on ccy's tmux, as ccy-sessions restore does.
func (r *Restart) start(ctx context.Context, j *job) {
	command := append([]string{"env", "CCY_SESSION_RESTORE=1", j.launcher}, j.args...)
	spec := tmuxccy.StartSpec{Name: j.name, Dir: j.rec.Dir, Command: command, RecordPath: j.file, Prefix: j.rec.Prefix}
	if err := r.Tmux.StartDetached(ctx, spec); err != nil {
		j.done(resultFailed, "could not start it: "+err.Error())
	}
}

// waitAll reads the containers and the seats again until every session is done or its wait
// is over (B4, B6, B7).
func (r *Restart) waitAll(ctx context.Context, jobs []*job) {
	for {
		var waiting []*job
		for _, j := range jobs {
			if j.result == resultPending && j.action != actNone {
				waiting = append(waiting, j)
			}
		}
		if len(waiting) == 0 {
			return
		}
		running, podmanErr := r.containers(ctx)
		held, unreadable := r.heldSeats(ctx, waiting)
		for _, j := range waiting {
			r.judge(ctx, j, running, podmanErr, held, unreadable)
		}
		r.Sleep(r.Waits.Poll)
	}
}

// judge is one look at a waiting session.
func (r *Restart) judge(ctx context.Context, j *job, running map[string]string, podmanErr error, held map[string]bool, unreadable map[string]string) {
	unheld := ""
	if j.v2 {
		var err error
		if unheld, err = r.v2Unheld(j); err != nil {
			r.fail(j, "its seat lock could not be read: "+err.Error())
			return
		}
	}
	for _, s := range j.seats {
		if why, bad := unreadable[s.dir]; bad {
			r.fail(j, why)
			return
		}
		if !held[s.dir+"|"+s.String()] && unheld == "" {
			unheld = s.String()
		}
	}
	late := r.Now().Sub(j.started)
	switch j.action {
	case actInPlace:
		if podmanErr != nil {
			r.fail(j, podmanErr.Error())
			return
		}
		if id := running[j.name]; id != "" && id != j.container && unheld == "" {
			j.done(resultDone, "restarted in place, resuming its conversation; "+seatWords(j.seats)+" held")
			return
		}
		if late >= r.Waits.InPlace {
			r.fail(j, "not restarted within "+seconds(r.Waits.InPlace)+": it may be busy, or its supervisor does not take plugins")
		}
	case actStart:
		if unheld == "" {
			j.done(resultDone, j.startedWords()+"; "+j.heldWords()+" held")
			return
		}
		r.judgeScreen(ctx, j, unheld, late >= r.Waits.Start)
	case actNone, actCycle:
	}
}

// judgeScreen reads the pane of a started session that does not hold its seats yet, as
// verify-restore judges a restored one (restore.Judge, fedora-desktop#284): a launcher that
// stopped where nobody could answer is NOT-STARTED with the reason it wrote, and fails now; one
// that returned has exited, and fails now. Once the wait is over, the pane says whether it waits
// at a question ccy knows.
func (r *Restart) judgeScreen(ctx context.Context, j *job, unheld string, over bool) {
	pane, err := r.Tmux.CapturePane(ctx, j.name, false)
	if err != nil {
		j.done(resultFailed, "started, but "+err.Error())
		return
	}
	v := restore.Judge(j.rec.Prefix, true, pane, restore.ContainerUp, restore.GoingOutcome{Kind: restore.OutcomeNone})
	switch {
	case v.State == restore.StateNotStarted && v.Detail == restore.DetailUnattendedStop:
		j.done(resultFailed, "started, but it did not start: "+r.stopWords(j, v))
	case v.Ended():
		j.done(resultFailed, "started, but its launcher exited before taking seat "+unheld+" ("+v.String()+"); attach it to read why (ccy-sessions)")
	case !over:
	case v.State == restore.StateWaitingAtPrompt:
		j.done(resultFailed, "started, but seat "+unheld+" is not held "+seconds(r.Waits.Start)+
			" after: it is waiting at the question "+v.Detail+"; attach it (ccy-sessions)")
	default:
		j.done(resultFailed, "started, but seat "+unheld+" is not held "+seconds(r.Waits.Start)+
			" after, and its screen shows no question ccy knows; attach it (ccy-sessions)")
	}
}

// stopWords is a launcher's unattended stop as verify-restore says it: NOT-STARTED with the
// reason and the sentence from its stop file (registry.ReadStop), or the pane's verdict alone
// when it wrote none.
func (r *Restart) stopWords(j *job, v restore.Verdict) string {
	store, err := r.Registry()
	if err != nil {
		return v.String() + " (its stop file could not be found: " + err.Error() + "); its record is kept"
	}
	stop, found, err := registry.ReadStop(store.Dir(), j.name)
	switch {
	case err != nil:
		return v.String() + " (" + err.Error() + "); its record is kept"
	case !found:
		return v.String() + "; its record is kept"
	}
	return restore.Verdict{State: restore.StateNotStarted, Detail: stop.Reason}.String() + ": " + stop.Sentence + "; its record is kept"
}

// fail fails a session; a restart in place withdraws the request it wrote, so the session does
// not restart later, unasked (B7).
func (r *Restart) fail(j *job, why string) {
	if j.action != actInPlace {
		j.done(resultFailed, why)
		return
	}
	switch removed, err := membership.WithdrawRestart(j.memDir); {
	case err != nil:
		why += "; the request could not be withdrawn (" + err.Error() + "): remove " +
			filepath.Join(j.memDir, membership.RelaunchFile) + " or it restarts later"
	case removed:
		why += "; the request is withdrawn"
	case j.joinPending:
		why += "; its relaunch for a team join is still pending and stays"
	}
	j.done(resultFailed, why)
}

// containers is each running ccy session's container, by session name.
func (r *Restart) containers(ctx context.Context) (map[string]string, error) {
	out, err := sessprobe.LabelledSessions(ctx, r.Runner)
	if err != nil {
		return nil, errors.New("podman could not list the sessions' containers: " + strings.TrimSpace(err.Error()))
	}
	return runningContainers(out), nil
}

// runningContainers is sessprobe.LabelledSessions' running lines: session name -> container.
func runningContainers(out string) map[string]string {
	running := map[string]string{}
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) == 3 && fields[1] == stateRunning && membership.ValidSession(fields[2]) {
			running[fields[2]] = fields[0]
		}
	}
	return running
}

// heldSeats is which seats of the waiting jobs' checkouts are held, by "<dir>|<seat>@<team>",
// and why each checkout whose seats could not be read could not.
func (r *Restart) heldSeats(ctx context.Context, jobs []*job) (map[string]bool, map[string]string) {
	held, unreadable, read := map[string]bool{}, map[string]string{}, map[string]bool{}
	for _, j := range jobs {
		for _, s := range j.seats {
			if read[s.dir] {
				continue
			}
			read[s.dir] = true
			seats, _, err := r.Bus.SeatList(ctx, s.dir)
			if err != nil {
				unreadable[s.dir] = "the seats in " + s.dir + " could not be read: " + err.Error()
				continue
			}
			for _, seat := range seats {
				held[s.dir+"|"+seat.Seat+"@"+seat.Team] = seat.Held
			}
		}
	}
	return held, unreadable
}

func seatWords(refs []seatRef) string {
	names := make([]string, len(refs))
	for i, s := range refs {
		names[i] = s.String()
	}
	return "seat" + plural(len(refs)) + " " + strings.Join(names, ", ")
}
