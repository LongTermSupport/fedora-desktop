package link

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/engine"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/hooktext"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

// repeatEvery is how often a failure line, a failed team's Stop block and the no-waker block
// come back (B 2.8).
const repeatEvery = 10 * time.Minute

// The events Claude Code names the two hooks that take context.
const (
	eventSessionStart = state.HookSessionStart
	eventPrompt       = state.HookPrompt
)

// hookMemory is what the hooks keep in memory for the link's life: one op at a time, and the
// refusals already told (n3e-D13).
type hookMemory struct {
	mu          sync.Mutex
	desiredTold bool
	addsTold    map[paths.TeamID]bool
}

// hookReply is a hook op's answer line and done; not answered, the connection closes with
// neither, and the hook gives its own recovery line.
type hookReply struct {
	line     []byte
	done     wire.Done
	answered bool
}

func isHookOp(op string) bool {
	return op == wire.OpHookSessionStart || op == wire.OpHookPrompt || op == wire.OpHookStop || op == wire.OpHookSessionEnd
}

// serveHook is a hook op (HK1-HK3, n3e-D18): the args decoded strictly, the keeper's pid
// awaited within the op's deadline, an unusable payload counted, then the event's answer, from
// fixed templates and the engine's memory alone; no hook op makes a network call.
func (l *link) serveHook(ctx context.Context, req wire.Request, peer int) hookReply {
	a, err := wire.DecodeHookArgs(req.Op, req.Args)
	if xe, ok := errors.AsType[*exits.Error](err); ok {
		return hookReply{done: wire.Done{Exit: int(xe.Exit), Error: xe}, answered: true}
	}
	if err != nil || !l.session.AwaitPID(ctx) {
		return hookReply{}
	}
	l.hooks.mu.Lock()
	defer l.hooks.mu.Unlock()
	usable := a.Payload == wire.PayloadOK
	if !usable {
		l.countUnusable(req.Op, *a.Unusable, *a.UnusableBytes)
	}
	return hookReply{line: l.answerHook(ctx, req.Op, a, usable, peer).Line, answered: true}
}

// countUnusable is B 2.8's count of a payload that was not usable, named by its hook's event,
// reason and size (issue 394): session.json, one line, and the engine for status and
// status.json.
func (l *link) countUnusable(op, why string, n int64) {
	last := state.UnusableHook{Event: hookEvent(op), Reason: why, Bytes: n}
	u, err := l.session.CountUnusable(last)
	l.logf("link: a hook's input was unusable at %s (%s, %d bytes); %d so far", last.Event, why, n, u.HookStdin)
	l.logErr("count an unusable hook input", err)
	l.oweUnusable(u)
}

// hookEvent is Claude Code's name for a hook op's event; "" for any other op, which
// session.json's check refuses, so an op this does not know is never recorded as another.
func hookEvent(op string) string {
	switch op {
	case wire.OpHookSessionStart:
		return state.HookSessionStart
	case wire.OpHookPrompt:
		return state.HookPrompt
	case wire.OpHookStop:
		return state.HookStop
	case wire.OpHookSessionEnd:
		return state.HookSessionEnd
	}
	return ""
}

func factsOf(op string, a wire.HookArgs, peer int) Facts {
	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	return Facts{Op: op, Peer: peer, SessionID: deref(a.SessionID), Source: deref(a.Source), Transcript: deref(a.TranscriptPath), Socket: deref(a.Socket)}
}

// answerHook is the event's answer: the facts accepted first when the payload is usable (a
// refused op is {} and records nothing), then the engine's view with the session's facts taken
// in the same turn. The facts are owed to applyOwed first, so a view that misses the hook's
// deadline loses none of them (issue 73); SessionStart then still gives the frame, without
// counts.
func (l *link) answerHook(ctx context.Context, op string, a wire.HookArgs, usable bool, peer int) hooktext.Answer {
	if op == wire.OpHookSessionEnd {
		return l.sessionEnd(a, usable, peer)
	}
	if usable {
		if err := l.session.AcceptFacts(factsOf(op, a, peer)); err != nil {
			l.logf("link: %s refused: %v", op, err)
			return hooktext.Empty()
		}
	}
	v, err := l.eng.HookViewWith(ctx, l.tellSession(a, usable, op != wire.OpHookPrompt))
	if err != nil {
		l.logf("link: %s: the engine's view: %v; the session's facts are owed to the engine until it takes them", op, err)
		if op == wire.OpHookSessionStart {
			return l.bareFrame()
		}
		return hooktext.Empty()
	}
	switch op {
	case wire.OpHookSessionStart:
		return l.sessionStart(ctx, v)
	case wire.OpHookPrompt:
		return l.prompt(ctx, v)
	}
	return l.stop(v, a.StopHookFalse)
}

// tellSession owes the engine the accepted socket and transcript, the token (told the keeper
// when it is new) and whether the session is now idle (a Stop, or a SessionStart with no
// prompt since), and is the facts owed, numbered.
func (l *link) tellSession(a wire.HookArgs, usable, idle bool) engine.SessionFacts {
	f := engine.SessionFacts{Idle: idle}
	if usable {
		f = l.session.Inbox()
		f.Idle = idle
		if a.Token != nil && *a.Token != "" {
			f.Token = *a.Token
			l.takeToken(*a.Token)
		}
	}
	return l.oweSession(f)
}

// takeToken keeps a hook's inbox token and gives it to the keeper when it is new, so a
// restarted link has it before any hook (B 2.4.2).
func (l *link) takeToken(token string) {
	l.mu.Lock()
	known := l.token == token
	l.token = token
	l.mu.Unlock()
	if !known {
		l.send(wire.Msg{Kind: wire.KindToken, Token: &wire.Token{Token: token}})
	}
}

// sessionStart is the frame, every team's block and the mode, then any pending, failure and
// refusal line; told is set to the teams now, and frame_told, before the answer.
func (l *link) sessionStart(ctx context.Context, v engine.HookView) hooktext.Answer {
	lines := []string{hooktext.Frame(frameTeams(v), v.Delivery)}
	if p := pendingLine(v); p != "" {
		lines = append(lines, p)
	}
	lines = append(lines, failureLines(v, true)...)
	lines = append(lines, l.refusals(v, true)...)
	lines = append(lines, l.uncounted(ctx, v)...)
	lines = append(lines, l.handover(ctx, v)...)
	lines = append(lines, l.workLines(v)...)
	l.logErr("record the frame told", l.tellFrame(v))
	return hooktext.Context(eventSessionStart, strings.Join(lines, "\n"))
}

// maxWorkShown is how many rows of a team's work ledger SessionStart shows; the rest are a
// count and `teamchat work list`.
const maxWorkShown = 15

// workLines are each held team's open work ledger (issue 74), read from its seat's work.json at
// every SessionStart, so after a compaction (source compact) the ledger, not the summary, is the
// list of open items. No ledger adds nothing; one that does not read is a line saying so.
func (l *link) workLines(v engine.HookView) []string {
	var lines []string
	for _, t := range v.Teams {
		w, err := state.Read(l.cfg.StateRoot, l.cfg.Layout.Seat(t.Team).Work(), state.MaxWork, state.DecodeWork)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			l.logf("link: team %s: the work ledger: %v", t.Team, err)
			code := ""
			if inv, ok := errors.AsType[*state.InvalidError](err); ok {
				code = inv.Code
			}
			lines = append(lines, hooktext.WorkUnread(t.Team, code))
			continue
		}
		rows := make([]hooktext.WorkRow, 0, len(w.Rows))
		for _, r := range w.Rows {
			rows = append(rows, hooktext.WorkRow{
				ID: r.ID, Status: r.Status, What: r.What, Owner: deref(r.Owner), WaitsOn: deref(r.WaitsOn), NextCheckMS: r.NextCheckMS,
			})
		}
		lines = append(lines, hooktext.Work(t.Team, rows, l.cfg.Clock.WallMS(), maxWorkShown)...)
	}
	return lines
}

// deref is s's text, "" for none.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// frameTeams are the frame's team blocks of v.
func frameTeams(v engine.HookView) []hooktext.FrameTeam {
	teams := make([]hooktext.FrameTeam, 0, len(v.Teams))
	for _, t := range v.Teams {
		teams = append(teams, hooktext.FrameTeam{
			Team: t.Team, Handle: t.Handle, Role: t.Role, Coordinator: t.Coordinator, Description: t.Description, Current: framedCurrent(t),
		})
	}
	return teams
}

// bareFrame is SessionStart's frame when the engine's view missed the hook's deadline: the
// teams the engine last told the link and the delivery mode, without the pending, failure and
// refusal lines only the view has (the next prompt gives them); frame_told is recorded as for
// the full frame.
func (l *link) bareFrame() hooktext.Answer {
	v := engine.HookView{Delivery: l.delivery}
	l.mem.mu.Lock()
	for _, r := range l.mem.teams {
		v.Teams = append(v.Teams, engine.HookTeam{
			Team: r.Team, Handle: r.Handle, Role: r.Role, Coordinator: r.Coordinator, Description: r.Description,
			Current: r.Current, Down: r.Down,
		})
	}
	l.mem.mu.Unlock()
	l.logErr("record the frame told", l.tellFrame(v))
	return hooktext.Context(eventSessionStart, hooktext.Frame(frameTeams(v), v.Delivery))
}

// prompt is UserPromptSubmit's lines: the operator signal and the membership notice the socket
// could not take, the
// pending counts when the socket will not push them, a failure line once per 10 minutes and the
// refusals not yet told.
func (l *link) prompt(ctx context.Context, v engine.HookView) hooktext.Answer {
	lines := append(l.owedSignalLines(), l.owedMembership()...)
	if p := pendingLine(v); p != "" {
		lines = append(lines, p)
	}
	if f := failureLines(v, true); len(f) > 0 {
		now := l.cfg.Clock.WallMS()
		if due(l.session.File().StopGuard.FailureMS, now) {
			err := l.session.Update(func(n *state.Session) bool {
				n.StopGuard.FailureMS = &now
				return true
			})
			l.logErr("record the failure line", err)
			lines = append(lines, f...)
		}
	}
	lines = append(lines, l.refusals(v, false)...)
	lines = append(lines, l.uncounted(ctx, v)...)
	lines = append(lines, l.handover(ctx, v)...)
	return hooktext.Context(eventPrompt, strings.Join(lines, "\n"))
}

// uncounted are SPEC-n3f QX3's owed lines, one per own questions post not counted (those whose
// numbers a restart lost, one line together), each team's told recorded in its store before
// the answer, so a line is said once; a team whose record fails says nothing now and is owed.
func (l *link) uncounted(ctx context.Context, v engine.HookView) []string {
	var lines []string
	for _, t := range v.Teams {
		var team []string
		if t.UncountedUnknown > 0 {
			team = append(team, hooktext.UncountedUnknown(t.Team, t.UncountedUnknown))
		}
		for _, d := range t.Uncounted {
			team = append(team, hooktext.Uncounted(t.Team, d.N, d.Thread))
		}
		if len(team) == 0 {
			continue
		}
		if err := l.eng.UncountedSaid(ctx, t.Team, t.UncountedUnknown+int64(len(t.Uncounted))); err != nil {
			l.logf("link: team %s: the uncounted lines are not said now, their record failed: %v", t.Team, err)
			continue
		}
		lines = append(lines, team...)
	}
	return lines
}

// handover is SPEC-n3f QX1's ready line for each team whose promotion's questions index is now
// ready, its told recorded in the team's store before the answer, so it is said once; a team
// whose record fails says nothing now and is owed.
func (l *link) handover(ctx context.Context, v engine.HookView) []string {
	var lines []string
	for _, t := range v.Teams {
		if !t.Handover {
			continue
		}
		if err := l.eng.HandoverSaid(ctx, t.Team); err != nil {
			l.logf("link: team %s: the questions ready line is not said now, its record failed: %v", t.Team, err)
			continue
		}
		lines = append(lines, hooktext.QuestionsHandover(t.Team))
	}
	return lines
}

// stop is HK2: nothing unless stop_hook_active was the literal false; a block only when its
// guard is written to session.json.
func (l *link) stop(v engine.HookView, stopFalse bool) hooktext.Answer {
	if !stopFalse {
		return hooktext.Empty()
	}
	reasons, next := stopDecision(v, l.session.File().StopGuard, l.cfg.Clock.WallMS())
	if len(reasons) == 0 {
		return hooktext.Empty()
	}
	if err := l.session.Update(func(n *state.Session) bool {
		n.StopGuard = next
		return true
	}); err != nil {
		l.logf("link: Stop does not block, its guard could not be written: %v", err)
		return hooktext.Empty()
	}
	return hooktext.Block(strings.Join(reasons, " "))
}

// stopDecision is Stop's blocks (B 2.8, n3e-D12) and the guard that records them: once per
// distinct set of pending items the socket will not push, once per 10 minutes for a failed
// team (never a down one), once per 10 minutes for a wait session with no wait running.
func stopDecision(v engine.HookView, g state.StopGuard, nowMS int64) ([]string, state.StopGuard) {
	var reasons []string
	next := g
	if d := digestOf(v); d != "" && (g.PendingDigest == nil || *g.PendingDigest != d) {
		reasons = append(reasons, hooktext.StopPending(totals(v).counts))
		next.PendingDigest = &d
	}
	if f := failureLines(v, false); len(f) > 0 && due(g.FailureMS, nowMS) {
		reasons = append(reasons, f...)
		next.FailureMS = &nowMS
	}
	if v.Delivery == state.DeliveryWait && !v.Waiting && due(g.NoWakerMS, nowMS) {
		reasons = append(reasons, hooktext.StopNoWaker())
		next.NoWakerMS = &nowMS
	}
	return reasons, next
}

// due is whether a repeat last made at last (nil for never) is due again at now; a wall clock
// stepped back makes it due.
func due(last *int64, nowMS int64) bool {
	return last == nil || nowMS-*last >= repeatEvery.Milliseconds() || nowMS < *last
}

// notPushed is the not-pushed counts over every team, and how many are held as missing.
type notPushed struct {
	counts  hooktext.Counts
	missing int64
}

func totals(v engine.HookView) notPushed {
	var n notPushed
	for _, t := range v.Teams {
		c := &n.counts
		c.Total += t.Counts.Total
		c.Humans += t.Counts.Humans
		c.Agents += t.Counts.Agents
		c.Pings += t.Counts.Pings
		c.Notices += t.Counts.Notices
		c.Timeouts += t.Counts.Timeouts
		n.missing += t.Missing
	}
	return n
}

// pendingLine is the line for the items the socket will not push, "" for none: the stall's,
// the counts when delivery is not live, else B 2.7.4's for the items held as missing.
func pendingLine(v engine.HookView) string {
	n := totals(v)
	switch {
	case n.counts.Total == 0:
		return ""
	case v.Stalled:
		return hooktext.Stalled(n.counts)
	case !v.Live:
		return hooktext.Pending(n.counts)
	}
	return hooktext.Missing(n.missing)
}

// failureLines are the failed teams' lines and, withDown, the down teams' (OF1: shown, never a
// Stop block).
func failureLines(v engine.HookView, withDown bool) []string {
	var lines []string
	for _, t := range v.Teams {
		switch {
		case t.Failed != nil:
			lines = append(lines, hooktext.TeamFailed(t.Team, *t.Failed))
		case t.Down && withDown:
			lines = append(lines, hooktext.TeamDown(t.Team))
		}
	}
	return lines
}

// digestOf is the digest of the not-pushed pending set, "" when it is empty.
func digestOf(v engine.HookView) string {
	var ids []string
	for _, t := range v.Teams {
		for _, id := range t.NotPushed {
			ids = append(ids, t.Team.String()+" "+id)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	slices.Sort(ids)
	sum := sha256.Sum256([]byte(strings.Join(ids, "\n")))
	return hex.EncodeToString(sum[:])
}

// refusals are the refused desired file's and refused adds' lines (n3e-D13): every one with
// all (SessionStart), else only those not yet told this link's life.
func (l *link) refusals(v engine.HookView, all bool) []string {
	var lines []string
	h := &l.hooks
	refused := v.Desired.State == state.DesiredRefused
	if refused && (all || !h.desiredTold) {
		code := ""
		if v.Desired.Code != nil {
			code = *v.Desired.Code
		}
		lines = append(lines, hooktext.DesiredRefused(code))
	}
	h.desiredTold = refused
	told := map[paths.TeamID]bool{}
	for _, t := range v.Refused {
		if all || !h.addsTold[t] {
			lines = append(lines, hooktext.AddRefused(t))
		}
		told[t] = true
	}
	h.addsTold = told
	return lines
}

// sessionEnd is HK3: a clear or resume is {} and nothing else; any other reason is recorded,
// with the facts, in one session.json write; no network.
func (l *link) sessionEnd(a wire.HookArgs, usable bool, peer int) hooktext.Answer {
	if !usable || a.Reason == nil || *a.Reason == state.SourceClear || *a.Reason == state.SourceResume {
		return hooktext.Empty()
	}
	reason := endReason(*a.Reason)
	err := l.session.acceptWith(factsOf(wire.OpHookSessionEnd, a, peer), func(n *state.Session) { n.EndReason = &reason })
	if err != nil {
		l.logf("link: SessionEnd refused: %v", err)
	}
	return hooktext.Empty()
}

// endReason is session.json's end_reason for Claude Code's SessionEnd reason.
func endReason(r string) string {
	switch r {
	case "logout":
		return "logout"
	case "exit", "prompt_input_exit":
		return "exit"
	}
	return "other"
}
