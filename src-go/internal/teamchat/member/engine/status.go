package engine

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/colour"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/reissue"
)

// The trust a team record shows: main verified (the roster is held), main refused, or not yet
// verified. B 2.2.2 names the key, not its set.
const (
	trustTrusted    = "trusted"
	trustUntrusted  = "untrusted"
	trustUnverified = "unverified"
)

// The states a room record shows beside the team's own (team.Questions*, the reports room's):
// joined, the roster names no such room, or (questions) this member does not coordinate it.
const (
	roomJoined         = "joined"
	roomAbsent         = "absent"
	roomNotCoordinator = "not-coordinator"
)

// failures maps the exits code that stopped a team to status.json's closed set; a stop the set
// has no word for (a refused store) shows only in status and the keeper's report.
var failures = map[string]string{
	exits.CodeToken:     state.FailedUnauthorized,
	exits.CodeForbidden: state.FailedForbidden,
	exits.CodeUntrusted: state.FailedTrust,
	exits.CodeBundle:    state.FailedBundle,
}

func compareTeams(a, b paths.TeamID) int { return strings.Compare(a.String(), b.String()) }

// order is the held teams by id, so every listing is stable.
func (e *Engine) order() []paths.TeamID {
	return slices.SortedFunc(maps.Keys(e.teams), compareTeams)
}

// handle is h's handle, "" while seat.json was never read.
func (h *held) handle() string {
	hd, ok := proto.AgentHandle(h.userID, paths.ServerName(h.id))
	if !ok {
		return ""
	}
	return hd.String()
}

// member is h's short member name for the status line (B27), nil while seat.json was never
// read.
func (h *held) member() *string {
	hd, ok := proto.AgentHandle(h.userID, paths.ServerName(h.id))
	if !ok {
		return nil
	}
	short := hd.Short()
	return &short
}

// teamColour is the colour the status line draws team t in: the admin's override held in
// health, else the automatic colour of its name (B27, n3e-D2).
func teamColour(t paths.TeamID, override *string) string {
	if override != nil && colour.Stored(*override) {
		return *override
	}
	return colour.Auto(t.String())
}

// pending is how many items the store owes, those awaiting a delivery's proof not counted.
func (h *held) pending() int64 {
	if h.store == nil {
		return 0
	}
	awaiting := awaitingIDs(h.store)
	n := int64(0)
	for _, p := range h.store.Pending {
		if !awaiting[p.ID] {
			n++
		}
	}
	return n
}

// publish tells the keeper each held team's report that changed and offers status.json the
// newest status; on the state goroutine, after every change.
func (e *Engine) publish() {
	e.offerStatus(e.buildStatus())
	e.tellTeams()
	e.proofChanged()
}

// buildStatus is status.json's content as it is now, its written_ms left for the write, and
// tells the keeper each held team's report that changed.
func (e *Engine) buildStatus() state.Status {
	rows := []state.StatusTeam{}
	for _, id := range e.order() {
		h := e.teams[id]
		if h.removed {
			continue
		}
		rows = append(rows, e.statusRow(h))
		handle := h.handle()
		if handle == "" {
			continue
		}
		report := wire.State{Team: id, Handle: handle, Pending: h.pending(), Delivery: e.cfg.Delivery, Store: state.StoreOK}
		if h.health.LastSyncOKMS > 0 {
			ms := h.health.LastSyncOKMS
			report.LastSyncOKMS = &ms
		}
		report.Down = downCause(h.shown())
		if h.refused {
			report.Store = state.StoreRefused
		}
		if last, ok := e.sent[id]; !ok || !sameState(last, report) {
			e.sent[id] = report
			e.cfg.OnState(report)
		}
	}
	for _, id := range slices.SortedFunc(maps.Keys(e.refused), compareTeams) {
		rows = append(rows, state.StatusTeam{Team: id, Down: true, Delivery: state.DeliveryNone, Colour: teamColour(id, nil)})
	}
	return state.Status{
		Run: e.cfg.Run, Desired: e.desired, UnusableHookStdin: e.unusable.HookStdin, UnusableHookLast: e.unusable.HookLast, Teams: rows,
	}
}

// downCause is the keeper's report's down for a team of health hl (R60): a stop's code, else the
// cause its goroutine named for it down, clipped to what report.json takes; nil while it is up.
func downCause(hl team.Health) *string {
	var cause string
	switch {
	case hl.Stopped != "":
		cause = "stopped: " + hl.Stopped
	case hl.Down:
		cause = state.ClipDown(hl.DownCause)
	default:
		return nil
	}
	return &cause
}

func sameState(a, b wire.State) bool {
	sync := (a.LastSyncOKMS == nil) == (b.LastSyncOKMS == nil) && (a.LastSyncOKMS == nil || *a.LastSyncOKMS == *b.LastSyncOKMS)
	down := (a.Down == nil) == (b.Down == nil) && (a.Down == nil || *a.Down == *b.Down)
	a.LastSyncOKMS, b.LastSyncOKMS, a.Down, b.Down = nil, nil, nil, nil
	return sync && down && a == b
}

func (e *Engine) statusRow(h *held) state.StatusTeam {
	row := state.StatusTeam{Team: h.id, Down: h.health.Down, Delivery: e.cfg.Delivery, Live: e.liveLocked(), Pending: h.pending()}
	row.Stalled = e.stall.stalled && row.Pending > 0
	row.Member, row.Colour = h.member(), teamColour(h.id, h.health.Colour)
	if handle := h.handle(); handle != "" {
		row.Handle = &handle
	}
	if h.health.Role != "" {
		role := h.health.Role
		row.Role = &role
	}
	if h.duty != "" {
		d := h.duty
		row.Duty = &d
	}
	if f, ok := failures[h.shown().Stopped]; ok {
		row.Failed = &f
	}
	row.Missing = h.missing()
	return row
}

// Refuse shows an add the keeper refused, its seat held by another run (RC1, n3c-D21), in
// status and status.json; the NOTICE is n3e's (n3c-D23).
func (e *Engine) Refuse(ctx context.Context, t paths.TeamID, holder paths.RunID) error {
	return e.do(ctx, func() {
		if _, ok := e.teams[t]; ok {
			return
		}
		e.refused[t] = holder
		e.logf("team %s: the add was refused, the seat is held by run %s", t, holder)
		e.publish()
	})
}

// SetDesired is the keeper's last read of the desired membership (RC1's link half).
func (e *Engine) SetDesired(ctx context.Context, d state.ReportDesired) error {
	return e.do(ctx, func() {
		e.desired = d.State
		e.hooks.desired = d
		e.publish()
	})
}

// teamView is one held team as status reads it, copied off the state goroutine.
type teamView struct {
	id      paths.TeamID
	tm      team.Team
	userID  string
	handle  string
	health  team.Health
	counts  team.Counts
	pending int64
	// mainRoom is the seat's main room id, "" while seat.json could not be read.
	mainRoom string

	seenTwice int64
	pings     []state.Ping
	answers   map[string][]answerNote
	sending   []state.Sending
	unsent    int64
	// presence is each roster agent's presence as the homeserver answered status (A 6.6).
	presence map[string]string
	// kits is each member's highest kit seen since the link started (Plan 00267 C7).
	kits map[string]int64
}

// The presence a member record shows beside the three Matrix names: none recorded, or the read
// failed.
const (
	presenceOnline  = matrix.PresenceOnline
	presenceUnknown = "unknown"
)

// presenceWait bounds one team's presence reads, so a homeserver that does not answer delays
// status by at most this.
const presenceWait = 5 * time.Second

// presences is each agent of v's verified roster's presence, read from the homeserver off the
// state goroutine (A 6.6: a direct read touches no presence; this member's own included, so
// its record shows its own link's sync as the others see it). A failed read is logged and left
// out, which the record shows as unknown.
func (e *Engine) presences(ctx context.Context, v teamView) map[string]string {
	if v.tm == nil {
		return nil
	}
	n := v.tm.Notices()
	roster, verified := n.Roster()
	if !verified {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, presenceWait)
	defer cancel()
	out := map[string]string{}
	server := paths.ServerName(v.id)
	for _, id := range slices.Sorted(maps.Keys(roster.Members)) {
		if _, agent := proto.AgentHandle(id, server); !agent {
			continue
		}
		p, found, err := n.Presence(ctx, id)
		if err != nil {
			e.logf("status: team %s: the presence of %s was not read: %v", v.id, id, err)
			continue
		}
		if found {
			out[id] = p
		}
	}
	return out
}

// status is LN5: per held team its team, member and room records, then the refused adds, then
// the runtime record. The roster is read off the state goroutine, from the team's memory.
func (e *Engine) status(ctx context.Context, only *paths.TeamID, out RecordWriter) wire.Done {
	var (
		views    []teamView
		refused  []paths.TeamID
		unusable state.Unusable
		live     bool
	)
	if err := e.do(ctx, func() {
		views, refused = e.snapshot(only)
		unusable = e.unusable
		live = e.liveLocked()
	}); err != nil {
		return internal(err)
	}
	if only != nil && len(views) == 0 && len(refused) == 0 {
		return notHeld(*only)
	}
	var recs []records.Record
	for _, v := range views {
		v.presence = e.presences(ctx, v)
		if v.tm != nil {
			v.kits = v.tm.Kits()
		}
		recs = append(recs, teamRecords(v, e.cfg.Delivery, live)...)
	}
	for _, id := range refused {
		recs = append(recs, records.Team{Team: id, Name: id.String(), Trust: trustUnverified, Delivery: state.DeliveryNone, Down: true})
	}
	if rt, err := e.cfg.Runtime(); err != nil {
		e.logf("status: the runtime cost was not read: %v", err)
	} else {
		rt.Unusable = records.Unusable{HookStdin: unusable.HookStdin, Render: unusable.Render}
		recs = append(recs, rt)
	}
	if err := writeAll(out, recs); err != nil {
		return internal(err)
	}
	if err := out.Flush(); err != nil {
		return internal(err)
	}
	return wire.Done{}
}

// snapshot is the held teams and refused adds status shows, on the state goroutine.
func (e *Engine) snapshot(only *paths.TeamID) ([]teamView, []paths.TeamID) {
	var (
		views   []teamView
		refused []paths.TeamID
	)
	now := e.cfg.Clock.WallMS()
	for _, id := range e.order() {
		h := e.teams[id]
		if h.removed || only != nil && *only != id {
			continue
		}
		pings, answers := shownPings(h, now)
		v := teamView{
			id: id, tm: h.team, userID: h.userID, handle: h.handle(), mainRoom: h.anchors.MainRoom, health: h.shown(),
			counts: h.counts, pending: h.pending(), pings: pings, answers: answers, unsent: h.unsent,
			seenTwice: h.seenTwice,
		}
		if h.store != nil {
			v.sending = slices.Clone(h.store.Outbox.Sending)
		}
		views = append(views, v)
	}
	for _, id := range slices.SortedFunc(maps.Keys(e.refused), compareTeams) {
		if only == nil || *only == id {
			refused = append(refused, id)
		}
	}
	return views, refused
}

func writeAll(out RecordWriter, rs []records.Record) error {
	for _, r := range rs {
		if err := out.Record(r); err != nil {
			return err
		}
	}
	return nil
}

func teamRecords(v teamView, delivery string, live bool) []records.Record {
	var (
		roster   proto.Roster
		verified bool
	)
	if v.tm != nil {
		roster, verified = v.tm.Notices().Roster()
	}
	tr := records.Team{
		Team: v.id, Name: v.id.String(), Handle: v.handle, Role: v.health.Role, Trust: trustUnverified,
		Delivery: delivery, Live: live, Pending: v.pending, Down: v.health.Down || v.health.Stopped != "",
		Counts: records.TeamCounts{
			Ignored: v.counts.Ignored, Dropped: v.counts.Dropped, DroppedBy: droppedBy(v.counts), Unheard: v.counts.Unheard,
			Gaps: v.counts.Gaps, Redacted: v.counts.Redacted, Unsent: v.unsent,
			SeenTwice: v.seenTwice, HumanOverLimit: v.counts.HumanOverLimit,
		},
	}
	tr.Problems = teamProblems(v)
	switch {
	case v.health.Stopped == exits.CodeUntrusted:
		tr.Trust = trustUntrusted
	case verified:
		tr.Trust = trustTrusted
		if roster.Name != "" {
			tr.Name = roster.Name
		}
		if m, ok := roster.Members[v.userID]; ok && tr.Role == "" {
			tr.Role = m.Role
		}
	}
	server := paths.ServerName(v.id)
	out := []records.Record{tr}
	if verified {
		out = append(out, memberRecords(v, roster, server)...)
	}
	n := namer{server: server, roster: roster, verified: verified}
	out = append(out, outboxRecords(v.id, v.pings, v.answers, n)...)
	return append(out, queuedRecords(v.id, v.sending, n)...)
}

// teamProblems are the faults the retired v1 config check named, as status shows them: a bad bundle
// (seat.json or its token missing, unreadable or malformed, which stops the team) and no gh login
// for the forge checks. Each carries the next step.
func teamProblems(v teamView) []records.TeamProblem {
	var out []records.TeamProblem
	if v.health.Stopped == exits.CodeBundle {
		fix := "ccy-teams apply " + v.id.String()
		if v.handle != "" {
			fix = reissue.Fix(v.id, v.handle)
		}
		out = append(out, records.TeamProblem{
			What: "the seat bundle (seat.json and its token) of team " + v.id.String() + " is missing, unreadable or malformed: the team is stopped",
			Fix:  fix + ", then restart the member",
		})
	}
	if v.health.ForgeLogin {
		out = append(out, records.TeamProblem{
			What: "gh has no login for the forge checks: referenced pings are held unresolved",
			Fix:  "log gh in as this seat's user (gh auth login --hostname github.com); this clears when the next forge check succeeds",
		})
	}
	return out
}

// droppedBy is the team's drops by reason as status shows them: a copy, empty for none.
func droppedBy(c team.Counts) map[string]int64 {
	out := maps.Clone(c.DroppedBy)
	if out == nil {
		out = map[string]int64{}
	}
	return out
}

// memberRecords are a verified team's member and room records.
func memberRecords(v teamView, roster proto.Roster, server string) []records.Record {
	var out []records.Record
	for _, id := range slices.Sorted(maps.Keys(roster.Members)) {
		hd, ok := proto.AgentHandle(id, server)
		if !ok {
			continue
		}
		p, found := v.presence[id]
		if !found {
			p = presenceUnknown
		}
		m := records.Member{Team: v.id, Handle: hd.String(), Role: roster.Members[id].Role, Present: p == presenceOnline, Presence: p}
		if kit, seen := v.kits[id]; seen {
			m.Kit = &kit
		}
		out = append(out, m)
	}
	rooms := []records.Room{
		{Team: v.id, Purpose: proto.PurposeMain, State: roomJoined},
		questionsRoomRecord(v, roster), sideRoomRecord(v, roster, proto.PurposeReports, v.tm.ReportsRoom),
		sideRoomRecord(v, roster, proto.PurposeMeta, v.tm.MetaRoom),
	}
	for _, rec := range rooms {
		rec.Server = server
		if id := shownRoomID(v, roster, rec.Purpose); id != "" {
			rec.RoomID = &id
		}
		out = append(out, rec)
	}
	return out
}

// shownRoomID is the id of v's room for purpose (issue #450): main's from the seat, a side room's
// from the verified roster; "" where none is named.
func shownRoomID(v teamView, roster proto.Roster, purpose string) string {
	switch purpose {
	case proto.PurposeMain:
		return v.mainRoom
	default:
		return roster.Rooms.ID(purpose)
	}
}

// questionsRoomRecord is the questions room's record (section 6; QS2, QS8, QX1): the team's own
// reading of the room (Health.Questions), `ready` shown as `joined`; `not-coordinator` while
// this member does not coordinate it, and `absent` while the roster names none.
func questionsRoomRecord(v teamView, roster proto.Roster) records.Room {
	rec := records.Room{Team: v.id, Purpose: proto.PurposeQuestions, State: roomAbsent}
	if roster.Rooms.Questions == "" {
		return rec
	}
	q := v.health.Questions
	switch q.State {
	case "":
		rec.State = roomNotCoordinator
	case team.QuestionsReady:
		rec.State = roomJoined
	default:
		rec.State = q.State
	}
	if q.Check != "" {
		rec.Check = &q.Check
	}
	return rec
}

// sideRoomRecord is a side room's record (RP1, RP4): the reports room, or the agents' meta room,
// as the team last read it, from memory; check is the errcode of a refused join or the check an
// untrusted room failed. A roster that names no such room has none: a team made before meta,
// until its apply is run again.
func sideRoomRecord(v teamView, roster proto.Roster, purpose string, found func() team.ReportsRoom) records.Room {
	rec := records.Room{Team: v.id, Purpose: purpose, State: roomAbsent}
	if roster.Rooms.ID(purpose) == "" {
		return rec
	}
	rr := found()
	rec.State = rr.State
	if rr.Check != "" {
		rec.Check = &rr.Check
	}
	return rec
}
