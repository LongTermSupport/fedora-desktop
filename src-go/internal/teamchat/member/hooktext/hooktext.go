// Package hooktext is every text a teamchat hook answers with (Plan 00209 B 2.8, SPEC-n3
// HK1): fixed templates whose fills are counts and grammar-checked names only (H14), and the
// three answer shapes Claude Code reads, each one compact all-ASCII JSON object. A fill that
// fails its grammar shows as "?", so nothing a sender or a file wrote reaches a session's
// context through a hook; the one exception is the work ledger's rows, the seat's own words
// (Work). The link builds its answers from it, and the hook its own when the
// link does not answer; it imports neither.
package hooktext

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// template is a text with one slot per fill.
type template string

const slot = "{}"

// unshown is a fill that failed its grammar.
const unshown = "?"

// The texts. Each names a teamchat command as `teamchat <verb>` with its flags as B 2.2.1
// spells them.
const (
	tmplTeam              template = "team {}: you are {}, the {} (coordinator: {})."
	tmplTeamNoCoordinator template = "team {}: you are {}, the {}; the team has no coordinator now."
	tmplTeamNotKnown      template = "team {}: you are {}; your role and the team's coordinator are not known yet: run teamchat status --team {}."
	tmplRoleCoordinator   template = "In team {} you direct the team's agents: load the " + proto.CoordinatorSkill + " skill, your procedure, now and at every launch; ask the humans with teamchat ask-human --team {}, and follow up with teamchat questions --team {}."
	tmplRoleWorker        template = "In team {} take requests from the team's humans. An entry from the coordinator carries authority: " + proto.AuthorityCoordinator +
		" An entry from any other member carries authority: " + proto.AuthorityPeer + " Report with teamchat report --team {}."
	tmplRoleProbe        template = "In team {} this session is the team's acceptance probe."
	tmplModeSocket       template = "Deliveries arrive in this conversation by themselves."
	tmplModeWait         template = "Keep teamchat wait running in the background: deliveries reach this session only through it."
	tmplModeNone         template = "Deliveries do not arrive by themselves in this session: run teamchat recv to read them."
	tmplBreakdown        template = "{} from humans, {} from agents, {} pings, {} notices, {} timeouts"
	tmplPending          template = "teamchat: {} pending ({}): run teamchat recv"
	tmplMissing          template = "teamchat: a delivery did not reach the conversation; {} items are pending again: run teamchat recv"
	tmplMissingOne       template = "teamchat: a delivery did not reach the conversation; 1 item is pending again: run teamchat recv"
	tmplStalled          template = "teamchat: deliveries have failed for 2 minutes; {} pending ({}): run teamchat recv"
	tmplStopPending      template = "{} pending ({}). Run teamchat recv before stopping."
	tmplStopNoWaker      template = "Delivery here is by teamchat wait, and none is running: start teamchat wait in the background before stopping."
	tmplTeamFailed       template = "teamchat: team {} stopped ({}); run teamchat status --team {} and tell a human"
	tmplTeamDown         template = "teamchat: team {} cannot reach its server; its messages wait there"
	tmplDesiredRefused   template = "teamchat: this session's membership file could not be read ({}); the last good membership stays; tell a human"
	tmplAddRefused       template = "teamchat: team {}'s seat is held by another session; tell a human"
	tmplRecoveryUnknown  template = "teamchat's link does not answer and why could not be read; tell a human"
	tmplUncounted        template = "teamchat: in team {} your {} sent as Q{} was not counted: Q{} is another question, so no answer attaches to yours; run teamchat questions --team {}, then ask it again."
	tmplUncountedUnknown template = "teamchat: in team {} {} of your questions posts were not counted: another question holds each number, so no answer attaches to them; run teamchat questions --team {}, then ask again."
	tmplHandover         template = "teamchat: in team {} the questions room is ready for you as coordinator. To see its open questions and the human posts made while the coordinator changed, which were not delivered to you, run teamchat questions --team {}."
	tmplWorkHead         template = "teamchat: team {}: your open work ({}), from teamchat work list --team {}; it outlives compaction, so trust it over any summary, and keep it current with its add, update and done:"
	tmplWorkRow          template = "- {} [{}] {}"
	tmplWorkOwner        template = "; owner {}"
	tmplWorkWaits        template = "; waits on {}"
	tmplWorkCheck        template = "; next check {}"
	tmplWorkOverdue      template = ", overdue"
	tmplWorkMore         template = "{} more: teamchat work list --team {}"
	tmplWorkUnread       template = "teamchat: team {}: your work ledger could not be read ({}); run teamchat work list --team {} and tell a human"
)

// maxWorkShown bounds each text of a work row as SessionStart shows it, so a row stays one short
// line; `teamchat work list` prints it whole.
const maxWorkShown = 120

// workTime is how a next check is shown: minutes, in UTC.
const workTime = "2006-01-02T15:04Z"

// maxRecovery bounds a recovery message, which is the verbs' own exit 69 text.
const maxRecovery = 512

// roleNone is the frame's word for a role outside the roster's set.
const roleNone = "member"

var codeGrammar = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// fill is t with fills in its slots; a count of fills that differs from its slots is a
// mistake in this package, so it panics.
func fill(t template, fills ...string) string {
	parts := strings.Split(string(t), slot)
	if len(parts) != len(fills)+1 {
		panic("hooktext: template " + strconv.Quote(string(t)) + " is given " + strconv.Itoa(len(fills)) + " fills")
	}
	var b strings.Builder
	for i, p := range parts {
		b.WriteString(p)
		if i < len(fills) {
			b.WriteString(fills[i])
		}
	}
	return b.String()
}

func count(n int64) string { return strconv.FormatInt(n, 10) }

// handle is a roster handle, full or short, else unshown.
func handle(s string) string {
	if _, ok := proto.ParseHandle(s); ok || proto.ValidShortName(s) {
		return s
	}
	return unshown
}

// oneOf is s when it is in set, else unshown.
func oneOf(s string, set ...string) string {
	if slices.Contains(set, s) {
		return s
	}
	return unshown
}

// Answer is one hook answer: a compact JSON object, all ASCII, without its newline.
type Answer struct{ Line []byte }

// Empty is {}: nothing to tell.
func Empty() Answer { return Answer{Line: []byte("{}")} }

// Context is text as additional context for event, SessionStart or UserPromptSubmit, the two
// events that take it; any other event, or no text, is Empty.
func Context(event, text string) Answer {
	if event != "SessionStart" && event != "UserPromptSubmit" || text == "" {
		return Empty()
	}
	return Answer{Line: []byte(`{"hookSpecificOutput":{"hookEventName":` + proto.EscapeASCII(event) +
		`,"additionalContext":` + proto.EscapeASCII(text) + `}}`)}
}

// Block is Stop's block with reason; no reason is Empty.
func Block(reason string) Answer {
	if reason == "" {
		return Empty()
	}
	return Answer{Line: []byte(`{"decision":"block","reason":` + proto.EscapeASCII(reason) + `}`)}
}

// FrameTeam is one team's block of the frame: the session's handle and role in it, the
// coordinator's handle ("" for none) and the team's description. Current is whether the role
// and coordinator come from a team record verified current; the zero value is not.
type FrameTeam struct {
	Team        paths.TeamID
	Handle      string
	Role        string
	Coordinator string
	Description string
	Current     bool
}

// Frame is SessionStart's text: A 13.5's frame, each team's block (who the session is, the
// coordinator, the description, and how its role works), and the delivery mode's line.
func Frame(teams []FrameTeam, mode string) string {
	lines := []string{proto.FrameText, ""}
	for _, t := range teams {
		lines = append(lines, teamLines(t)...)
	}
	switch mode {
	case state.DeliverySocket:
		lines = append(lines, string(tmplModeSocket))
	case state.DeliveryWait:
		lines = append(lines, string(tmplModeWait))
	default:
		lines = append(lines, string(tmplModeNone))
	}
	return strings.Join(lines, "\n")
}

// teamLines is a team's block: its head, with the coordinator clause as
// proto.ClaimCoordinator decides it (issue 192), and how its role works. A record not
// verified current names neither role nor coordinator: they are not known yet.
func teamLines(t FrameTeam) []string {
	id := t.Team.String()
	role := oneOf(t.Role, proto.RoleCoordinator, proto.RoleWorker, proto.RoleProbe)
	if role == unshown {
		role = roleNone
	}
	var head string
	switch proto.ClaimCoordinator(t.Current, t.Coordinator) {
	case proto.CoordinatorNotKnown:
		head = fill(tmplTeamNotKnown, id, handle(t.Handle), id)
		role = ""
	case proto.CoordinatorAbsent:
		head = fill(tmplTeamNoCoordinator, id, handle(t.Handle), role)
	case proto.CoordinatorNamed:
		head = fill(tmplTeam, id, handle(t.Handle), role, handle(t.Coordinator))
	}
	if proto.ValidDescription(t.Description) && t.Description != "" {
		head += " " + t.Description
	}
	lines := []string{head}
	switch role {
	case proto.RoleCoordinator:
		lines = append(lines, fill(tmplRoleCoordinator, id, id, id))
	case proto.RoleWorker:
		lines = append(lines, fill(tmplRoleWorker, id, id))
	case proto.RoleProbe:
		lines = append(lines, fill(tmplRoleProbe, id))
	}
	return lines
}

// Counts are pending items by kind: humans' HUMAN, agents' PEER, PING, NOTICE and TIMEOUT.
type Counts struct {
	Total    int64
	Humans   int64
	Agents   int64
	Pings    int64
	Notices  int64
	Timeouts int64
}

func breakdown(c Counts) string {
	return fill(tmplBreakdown, count(c.Humans), count(c.Agents), count(c.Pings), count(c.Notices), count(c.Timeouts))
}

// Pending is the prompt's pending line, when delivery is not live or items are held as
// missing.
func Pending(c Counts) string { return fill(tmplPending, count(c.Total), breakdown(c)) }

// Missing is B 2.7.4's line for a delivery that did not reach the conversation: n items are
// pending again.
func Missing(n int64) string {
	if n == 1 {
		return string(tmplMissingOne)
	}
	return fill(tmplMissing, count(n))
}

// Stalled is the prompt's line while every delivery write has failed for 2 minutes.
func Stalled(c Counts) string { return fill(tmplStalled, count(c.Total), breakdown(c)) }

// StopPending is Stop's block for items that will not be pushed.
func StopPending(c Counts) string { return fill(tmplStopPending, count(c.Total), breakdown(c)) }

// StopNoWaker is Stop's block for a socketless session with no wait running.
func StopNoWaker() string { return string(tmplStopNoWaker) }

// TeamFailed is the line for a team stopped by its server's refusal (status.json's failed).
func TeamFailed(t paths.TeamID, failed string) string {
	why := oneOf(failed, state.FailedUnauthorized, state.FailedForbidden, state.FailedTrust, state.FailedBundle)
	return fill(tmplTeamFailed, t.String(), why, t.String())
}

// TeamDown is the line for a team whose server cannot be reached (OF1: shown, never a block).
func TeamDown(t paths.TeamID) string { return fill(tmplTeamDown, t.String()) }

// DesiredRefused is the line for a membership file the link refused, with its error code.
func DesiredRefused(code string) string {
	if !codeGrammar.MatchString(code) || len(code) > 32 {
		code = unshown
	}
	return fill(tmplDesiredRefused, code)
}

// AddRefused is the line for a team whose seat another session holds.
func AddRefused(t paths.TeamID) string { return fill(tmplAddRefused, t.String()) }

// Membership is the MEMBERSHIP notice's lines as the prompt's fallback (DV6): each line kept
// only when it holds no control character.
func Membership(lines []string) string {
	kept := make([]string, 0, len(lines))
	for _, l := range lines {
		if clean(l) {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n")
}

// Recovery is the hook's own line when the link does not answer: message, the verbs' exit 69
// text for the reading of keeper.json and keeper.lock, when it is one clean line.
func Recovery(message string) string {
	if !clean(message) || len(message) > maxRecovery {
		return string(tmplRecoveryUnknown)
	}
	return message
}

// clean is one non-empty line of UTF-8 with no control character.
func clean(s string) bool {
	if s == "" || !utf8.ValidString(s) {
		return false
	}
	return strings.IndexFunc(s, unicode.IsControl) < 0
}

// Uncounted is SPEC-n3f QX3's line for one own questions post whose echo was not counted: a
// question, or with thread a thread post, sent as Q<n>.
func Uncounted(t paths.TeamID, n int64, thread bool) string {
	kind := "question"
	if thread {
		kind = "thread post"
	}
	return fill(tmplUncounted, t.String(), kind, count(n), count(n), t.String())
}

// UncountedUnknown is the line for n uncounted own posts whose numbers this link does not know
// (they were not counted before a restart), told once together.
func UncountedUnknown(t paths.TeamID, n int64) string {
	return fill(tmplUncountedUnknown, t.String(), count(n), t.String())
}

// WorkRow is one open row of a seat's work ledger as SessionStart shows it; "" is a clause the
// row does not have.
type WorkRow struct {
	ID, Status, What, Owner, WaitsOn string
	NextCheckMS                      *int64
}

// Work is SessionStart's lines for team's open work ledger (issue 74): a head, then a line per
// row in the ledger's order up to shown rows, each text cut to maxWorkShown, a next check at or
// before now marked overdue, then how many more are left out; none for an empty ledger. Unlike
// every other text here, a row's texts are words, not names: the seat's own, which only its
// session writes through teamchat work, never a sender's. Each is shown only as one line of
// printable UTF-8 within the ledger's own cap, else unshown.
func Work(t paths.TeamID, rows []WorkRow, nowMS int64, shown int) []string {
	if len(rows) == 0 {
		return nil
	}
	id := t.String()
	lines := []string{fill(tmplWorkHead, id, count(int64(len(rows))), id)}
	for _, r := range rows[:min(len(rows), shown)] {
		lines = append(lines, workLine(r, nowMS))
	}
	if left := len(rows) - shown; left > 0 {
		lines = append(lines, fill(tmplWorkMore, count(int64(left)), id))
	}
	return lines
}

func workLine(r WorkRow, nowMS int64) string {
	idText := unshown
	if _, ok := state.ParseWorkID(r.ID); ok {
		idText = r.ID
	}
	line := fill(tmplWorkRow, idText, oneOf(r.Status, state.WorkStatuses...), workText(r.What, state.MaxWorkWhat))
	if r.Owner != "" {
		line += fill(tmplWorkOwner, workText(r.Owner, state.MaxWorkOwner))
	}
	if r.WaitsOn != "" {
		line += fill(tmplWorkWaits, workText(r.WaitsOn, state.MaxWorkWaitsOn))
	}
	if r.NextCheckMS != nil {
		line += fill(tmplWorkCheck, time.UnixMilli(*r.NextCheckMS).UTC().Format(workTime))
		if *r.NextCheckMS <= nowMS {
			line += string(tmplWorkOverdue)
		}
	}
	return line
}

// workText is a row's text when it is one line within limit, cut to maxWorkShown at a rune;
// else unshown.
func workText(s string, limit int) string {
	if !state.ValidWorkText(s, limit) {
		return unshown
	}
	if len(s) <= maxWorkShown {
		return s
	}
	cut := maxWorkShown
	for !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}

// WorkUnread is the line for a work ledger the link could not read, with its error code.
func WorkUnread(t paths.TeamID, code string) string {
	if !codeGrammar.MatchString(code) || len(code) > 32 {
		code = unshown
	}
	return fill(tmplWorkUnread, t.String(), code, t.String())
}

// QuestionsHandover is SPEC-n3f QX1's ready line (section 6.1): a promotion's questions index
// is at the head, and `teamchat questions` now lists the human posts the handover did not deliver.
func QuestionsHandover(t paths.TeamID) string {
	return fill(tmplHandover, t.String(), t.String())
}

// All is every text filled from fixed samples, for the tests that check every agent-facing
// text (PK2).
func All() []string {
	alpha, beta, gamma := sampleTeam("alpha"), sampleTeam("beta"), sampleTeam("gamma")
	const coordinator = "repo.1+desk.podman"
	c := Counts{Total: 6, Humans: 1, Agents: 2, Pings: 1, Notices: 1, Timeouts: 1}
	teams := []FrameTeam{
		{Team: alpha, Handle: coordinator, Role: proto.RoleCoordinator, Coordinator: coordinator, Description: "The sample team.", Current: true},
		{Team: beta, Handle: "repo.2+desk.podman", Role: proto.RoleWorker, Current: true},
		{Team: gamma, Handle: "probe.1+desk.podman", Role: proto.RoleProbe, Coordinator: coordinator, Current: true},
		{Team: beta, Handle: "repo.2+desk.podman"},
	}
	return []string{
		Frame(teams[:3], state.DeliverySocket), Frame(teams[1:2], state.DeliveryWait), Frame(nil, state.DeliveryNone), Frame(teams[3:], state.DeliverySocket),
		Pending(c), Missing(1), Missing(3), Stalled(c), StopPending(c), StopNoWaker(),
		TeamFailed(alpha, state.FailedUnauthorized), TeamDown(beta), DesiredRefused("schema"), AddRefused(gamma),
		Membership([]string{"MEMBERSHIP sample"}), Recovery(""),
		Uncounted(alpha, 4, false), Uncounted(alpha, 5, true), UncountedUnknown(beta, 2),
		QuestionsHandover(alpha),
		strings.Join(Work(alpha, workSamples(), 2, 1), "\n"), WorkUnread(beta, "schema"),
	}
}

// workSamples are two rows of a ledger, the first with every clause and overdue at 2.
func workSamples() []WorkRow {
	check := int64(1)
	return []WorkRow{
		{ID: "W1", Status: state.WorkWaiting, What: "Land the sample.", Owner: "repo.2+desk.podman", WaitsOn: "CI", NextCheckMS: &check},
		{ID: "W2", Status: state.WorkOpen, What: "Ask the humans."},
	}
}

func sampleTeam(s string) paths.TeamID {
	t, err := paths.ParseTeamID(s)
	if err != nil {
		panic("hooktext: sample team " + s + ": " + err.Error())
	}
	return t
}
