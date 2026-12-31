package state

import (
	"slices"

	teamroles "github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// MaxSession bounds session.json as it is written: the longest paths, written with `<`, `>` or
// `&` escaped at six bytes each, and every team's role and longest told coordinator fit in it
// (TestTheLargestSessionIsWritten).
const MaxSession = 20 << 10

const sessionFile = "session.json"

var roles = []string{proto.RoleCoordinator, proto.RoleWorker, proto.RoleLiaison, proto.RoleProbe}

// Session is B 2.3.3's session.json, the link's one home of the session's facts. Until the
// first SessionStart the session's id, source, transcript, socket and Claude Code process are
// all null; afterwards all are set.
type Session struct {
	V          int         `json:"v"`
	Run        paths.RunID `json:"run"`
	SessionID  *string     `json:"session_id"`
	Source     *string     `json:"source"`
	Transcript *string     `json:"transcript"`
	Socket     *string     `json:"socket"`
	Claude     *Process    `json:"claude"`
	EndReason  *string     `json:"end_reason"`
	StopGuard  StopGuard   `json:"stop_guard"`
	Told       Told        `json:"told"`
	FrameTold  bool        `json:"frame_told"`
	Unusable   Unusable    `json:"unusable"`
	// Refused is the last process the link refused as a second Claude Code in this run (issue
	// 183), null until one was; the key is omitted then, so a file written before it reads as it
	// was. A binary from before it refuses a file that has it as an unknown key, which is held to
	// no harm while one run's processes are one binary.
	Refused *RefusedClaude `json:"refused_claude,omitempty"`
}

// maxRefusedCount is the largest count the file holds: the largest integer a strict reader of
// JSON keeps exactly.
const maxRefusedCount = 1<<53 - 1

// RefusedClaude is a process the link refused as a second Claude Code, by its pid and start time
// (so a reused pid is never taken for it), when this record was last written, and how many of its facts were
// refused. The count is kept in memory between writes and written at the first refusal and each
// power of ten, so it is a floor of the refusals, never a ceiling.
type RefusedClaude struct {
	PID        int   `json:"pid"`
	StartTicks int64 `json:"start_ticks"`
	AtMS       int64 `json:"at_ms"`
	Count      int64 `json:"count"`
}

// Process is the refused process as a Process, to be told from the run's own.
func (r RefusedClaude) Process() Process { return Process{PID: r.PID, StartTicks: r.StartTicks} }

func (r RefusedClaude) valid() bool {
	return r.Process().valid() && validMS(r.AtMS) && r.Count >= 1 && r.Count <= maxRefusedCount
}

// StopGuard is the Stop hook's state: the digest of what it last held the session for, and
// when the delivery failed or found no waker.
type StopGuard struct {
	PendingDigest *string `json:"pending_digest"`
	FailureMS     *int64  `json:"failure_ms"`
	NoWakerMS     *int64  `json:"no_waker_ms"`
}

// Told is what the session has been told: the desired generation whose membership NOTICE
// reached it, each team's role last announced (B 2.10), and for each team where it is a
// worker the coordinator last announced, "" for none (issue 192). A worker's team with no
// coordinator entry has had no coordinator told, so the next verified one is. NotKnown is the
// teams the frame named as not known yet: the session has them, so a record verified later is
// told as a role and a coordinator, never as a join. A team is in Roles or in NotKnown, not both.
type Told struct {
	Generation   int64                   `json:"generation"`
	Roles        map[paths.TeamID]string `json:"roles"`
	Coordinators map[paths.TeamID]string `json:"coordinators"`
	NotKnown     []paths.TeamID          `json:"not_known"`
	// Standing is, for a team where the session was told it leads as a declared standby, whom it
	// was told it stands in for and whether it was told the primary is returning (Plan 00002 Task
	// 1.8a). It is omitted when empty, so a file written before it is read as it was.
	Standing map[paths.TeamID]ToldStanding `json:"standing,omitempty"`
	// Fenced is the teams where the session was told its sync has failed and a standby is
	// declared, so it is to treat itself as not the coordinator (Plan 00002 Task 1.8c). Only true
	// entries are kept; the key is omitted when empty.
	Fenced map[paths.TeamID]bool `json:"fenced,omitempty"`
}

// ToldStanding is what a session was told of its standing in for a team's declared primary.
type ToldStanding struct {
	For       string `json:"for"`
	Returning bool   `json:"returning"`
}

// MaxHookStdin bounds a hook's payload (B 2.8); the hook reads one byte past it to know a
// payload is over.
const MaxHookStdin = 1 << 20

// The reasons a hook's payload was unusable (B 2.8).
const (
	UnusableSize = "size"
	UnusableUTF8 = "utf8"
	UnusableJSON = "json"
)

// Claude Code's names for the plugin's four hook events (B 2.8).
const (
	HookSessionStart = "SessionStart"
	HookPrompt       = "UserPromptSubmit"
	HookStop         = "Stop"
	HookSessionEnd   = "SessionEnd"
)

// Unusable counts the inputs the link could not use (B 2.7.2, 2.8), and the last hook input
// that was not usable (null until the first).
type Unusable struct {
	HookStdin int64         `json:"hook_stdin"`
	Render    int64         `json:"render"`
	HookLast  *UnusableHook `json:"hook_last"`
}

// UnusableHook is one hook input that was not usable (issue 394): Claude Code's event, the
// reason, and how many bytes the hook read of it (a size, never its content).
type UnusableHook struct {
	Event  string `json:"event"`
	Reason string `json:"reason"`
	Bytes  int64  `json:"bytes"`
}

var (
	unusableReasons = []string{UnusableSize, UnusableUTF8, UnusableJSON}
	hookEvents      = []string{HookSessionStart, HookPrompt, HookStop, HookSessionEnd}
)

// validLast is whether last, the last unusable hook input beside count of them, is null exactly
// when count is 0, and otherwise one of the four events, the three reasons and a size the hook
// can read.
func validLast(count int64, last *UnusableHook) bool {
	if last == nil {
		return count == 0
	}
	return count > 0 && slices.Contains(hookEvents, last.Event) && slices.Contains(unusableReasons, last.Reason) &&
		last.Bytes >= 0 && last.Bytes <= MaxHookStdin+1
}

// Started is whether the session has had its first SessionStart.
func (s Session) Started() bool { return s.SessionID != nil }

// Encode is the file's bytes.
func (s Session) Encode() ([]byte, error) {
	s.V = Version
	return encode(sessionFile, s, DecodeSession)
}

// DecodeSession reads session.json strictly.
func DecodeSession(data []byte) (Session, error) {
	var s Session
	if err := decodeStrict(sessionFile, data, MaxSession, &s, func(c *rules) { s.check(c) }); err != nil {
		return Session{}, err
	}
	return s, nil
}

func (s Session) check(c *rules) {
	set := []bool{s.SessionID != nil, s.Source != nil, s.Transcript != nil, s.Socket != nil, s.Claude != nil}
	c.need(!slices.Contains(set, !s.Started()), "session_id, source, transcript, socket and claude are not all null or all set")
	if s.Started() && s.Source != nil && s.Transcript != nil && s.Socket != nil && s.Claude != nil {
		c.need(validSessionID(*s.SessionID), "session_id is not a session id")
		c.need(slices.Contains(sources, *s.Source), "source is not startup, resume, clear or compact")
		c.need(validTranscript(*s.Transcript), "transcript is not an absolute .jsonl path")
		c.need(s.Claude.valid(), "claude is not a process")
		c.need(validSocket(*s.Socket, s.Claude.PID), "socket is not claude's inbox socket")
	}
	c.need(optionalOf(s.EndReason, endReasons), "end_reason is not exit, logout, other or null")
	c.need(s.Started() || s.EndReason == nil && !s.FrameTold, "a session not started has an end_reason or was told its frame")
	g := s.StopGuard
	c.need(g.PendingDigest == nil || sha256Re.MatchString(*g.PendingDigest), "stop_guard.pending_digest is not a digest or null")
	c.need(optionalMS(g.FailureMS) && optionalMS(g.NoWakerMS), "a stop_guard time is not a time or null")
	c.need(s.Told.Generation >= 0, "told.generation is negative")
	c.need(s.Told.Roles != nil && len(s.Told.Roles) <= maxTeams, "told.roles is not a map of at most 64 teams")
	for _, role := range s.Told.Roles {
		c.need(slices.Contains(roles, role), "a told role is not coordinator, worker, liaison or probe")
	}
	c.need(s.Told.Coordinators != nil, "told.coordinators is not a map")
	for team, coordinator := range s.Told.Coordinators {
		_, isHandle := proto.ParseHandle(coordinator)
		c.need(teamroles.IsWorker(s.Told.Roles[team]), "a told coordinator is not for a team told as a worker")
		c.need(coordinator == "" || isHandle, "a told coordinator is not a handle or empty")
	}
	s.Told.checkNotKnown(c)
	for team, standing := range s.Told.Standing {
		_, isHandle := proto.ParseHandle(standing.For)
		c.need(teamroles.IsCoordinator(s.Told.Roles[team]), "a told standing is not for a team told as a coordinator")
		c.need(isHandle, "a told standing is not for a handle")
	}
	c.need(len(s.Told.Standing) <= maxTeams, "told.standing is over 64 teams")
	for team, fenced := range s.Told.Fenced {
		c.need(fenced && teamroles.IsCoordinator(s.Told.Roles[team]), "a told fence is not a true entry for a team told as a coordinator")
	}
	c.need(len(s.Told.Fenced) <= maxTeams, "told.fenced is over 64 teams")
	c.need(s.Unusable.HookStdin >= 0 && s.Unusable.Render >= 0, "an unusable count is negative")
	c.need(validLast(s.Unusable.HookStdin, s.Unusable.HookLast),
		"unusable.hook_last is not null exactly when hook_stdin is 0, or not a hook event, reason and size")
	if r := s.Refused; r != nil {
		c.need(s.Started(), "refused_claude is set on a session that has no Claude Code")
		c.need(r.valid(), "refused_claude is not a process, a time and a count of one or more")
		c.need(s.Claude == nil || r.Process() != *s.Claude, "refused_claude is the run's own Claude Code")
	}
}

// checkNotKnown holds not_known to a list of distinct teams that are not told a role, within
// the one cap of teams a session holds.
func (t Told) checkNotKnown(c *rules) {
	c.need(t.NotKnown != nil && len(t.Roles)+len(t.NotKnown) <= maxTeams, "told.not_known is not a list, or the teams told and not known are over 64")
	seen := map[paths.TeamID]bool{}
	for _, team := range t.NotKnown {
		_, told := t.Roles[team]
		c.need(!told && !seen[team], "a team not known yet is also told a role, or is listed twice")
		seen[team] = true
	}
}
