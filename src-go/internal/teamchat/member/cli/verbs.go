// Package cli is the member binary's command line (Plan 00209 SPEC-n3 CL1-CL6, B 2.2): B
// 2.2.1's verb table as data, its one parser (flags only after the verb, `--flag value` only,
// no global flags), run's launch-line parser, the one-team rule, and `version` and `help`. A
// verb a later slice builds exits 1 `internal` naming that slice (CL2).
package cli

import (
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// TeamUse is how a verb finds its team (B5, CL6).
type TeamUse int

// The team uses: none (lifecycle, version, help), one team (--team, the ledger or the only
// active team), or every active team (B 2.2.3).
const (
	TeamNone TeamUse = iota
	TeamOne
	TeamMulti
)

// Flag is one flag of a verb. Value is its placeholder, "" for a flag that takes none. Group
// names a set of flags of which exactly one is given.
type Flag struct {
	Name     string
	Value    string
	Required bool
	Repeat   bool
	Group    string
	check    *checker
}

// Arg is one positional argument of a verb, written <Name> in its usage unless Form says
// otherwise. Repeat, on the last argument alone, takes it one or more times (none when it is
// also Optional), each checked.
type Arg struct {
	Name     string
	Form     string
	Optional bool
	Repeat   bool
	check    *checker
	missing  func() error
}

// Verb is one row of B 2.2.1's table.
type Verb struct {
	Name  string
	Args  []Arg
	Flags []Flag
	Team  TeamUse
	Agent bool
	Does  string
	// Notes is more of help's text for the verb, built from data another package owns; nil
	// for none.
	Notes func() string
}

// checker is a value's grammar and the message of a value that fails it, whose one slot is
// the flag's or argument's name; the value itself is never quoted.
type checker struct {
	ok  func(string) bool
	msg exits.Template
}

func validTeam(s string) bool {
	_, err := paths.ParseTeamID(s)
	return err == nil
}

func validUser(s string) bool {
	_, err := paths.ParseGuestUser(s)
	return err == nil
}

func validKey(s string) bool {
	_, err := paths.ParseSeatKey(s)
	return err == nil
}

func validCount(s string) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n >= 0 && strconv.FormatInt(n, 10) == s
}

func validList(s string) bool {
	return !slices.Contains(strings.Split(s, ","), "")
}

func validPort(s string) bool {
	n, err := strconv.ParseUint(s, 10, 16)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == s
}

// validPerSource is a terminator's per-source cap: a whole number, 1 to every slot it has.
func validPerSource(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1 && n <= paths.MaxConnectionsPerSource && strconv.Itoa(n) == s
}

// homeserverAddr is the address every team's homeserver binds, which the terminator may not.
var homeserverAddr = netip.MustParseAddr("127.0.0.1")

// validListen is an address the terminator can bind beside the homeserver: one IP address in
// canonical form, with no zone, that is neither the wildcard (which holds the homeserver's
// loopback too) nor the homeserver's own.
func validListen(s string) bool {
	a, err := netip.ParseAddr(s)
	return err == nil && a.String() == s && a.Zone() == "" && !a.IsUnspecified() && a != homeserverAddr
}

func oneOf(words ...string) func(string) bool {
	return func(s string) bool { return slices.Contains(words, s) }
}

// HookEvents are the hook events of B 2.8, as the kit's hooks.json names them.
var HookEvents = []string{"session-start", "user-prompt-submit", "stop", "session-end"}

// The history rooms.
var historyRooms = []string{"main", roomQuestions}

var (
	checkTeam      = &checker{validTeam, "--{} takes a team id"}
	checkUser      = &checker{validUser, "--{} takes a user name"}
	checkKey       = &checker{validKey, "--{} takes a seat key: 16 lowercase hex"}
	checkCount     = &checker{validCount, "--{} takes a whole number"}
	checkPort      = &checker{validPort, "--{} takes a port, 1 to 65535"}
	checkPerSource = &checker{validPerSource, "--{} takes a whole number, 1 to 256"}
	checkListen    = &checker{validListen, "--{} takes one IP address in canonical form, not a wildcard and not the homeserver's own 127.0.0.1"}
	checkDir       = &checker{absDir, msgDir}
	checkFile      = &checker{absDir, msgFile}
	checkList      = &checker{validList, "--{} takes a comma-separated list with no empty item"}
	checkKind      = &checker{func(s string) bool { return slices.Contains(Kinds, Kind(s)) }, "--{} is one of ccy, lxc, host, other"}
	checkRoom      = &checker{oneOf(historyRooms...), "--{} is main or questions"}
	checkAnswer    = &checker{proto.IsAnswerVerb, "--{} is one of ack, nack, done, blocked"}
	checkBranch    = &checker{proto.ValidBranch, "--{} takes a branch name"}
	checkEvent     = &checker{proto.ValidEventID, "<{}> is an event id: $ and 43 characters"}
	checkEventFlag = &checker{proto.ValidEventID, "--{} takes an event id: $ and 43 characters"}
	checkQ         = &checker{proto.ValidQuestion, "<{}> is a question as Q<n>, such as Q4"}
	checkHook      = &checker{oneOf(HookEvents...), "<{}> is one of session-start, user-prompt-submit, stop, session-end"}
)

// The verbs' names that the code names.
const (
	verbRun       = "run"
	verbVersion   = "version"
	verbHelp      = "help"
	verbAsk       = "ask-human"
	verbReport    = "report"
	verbQuestions = "questions"
)

// The hook and the status line, verbs built outside this package.
const (
	verbHook       = "hook"
	verbStatusLine = "status-line"
	verbWhoami     = "whoami"
)

// The guest operations' verbs and seat set-aside, which runs names too.
const (
	verbGuestCheck  = "guest check"
	verbFindClaude  = "guest find-claude"
	verbPlaceBundle = "guest place-bundle"
	verbMembership  = "guest membership"
	verbGuestRemove = "guest remove"
	verbSetAside    = "seat set-aside"
	verbPlaceIssued = "seat place-issued"
	verbPlaceLXC    = "seat place-lxc"
	verbKitAssemble = "kit assemble"
)

// The flags the code names.
const (
	flagTeam = "team"
	flagKey  = "key"
	flagTo   = "to"
	flagToC  = "to-coordinator"
	flagVerb = "verb"
	argVerb  = "verb"
)

const roomQuestions = "questions"

const (
	valueDir   = "DIR"
	groupTo    = "to"
	topicCodes = "exit-codes"
)

var teamFlag = Flag{Name: flagTeam, Value: "T", check: checkTeam}

func required(f Flag) Flag {
	f.Required = true
	return f
}

var (
	toFlags = []Flag{
		{Name: flagTo, Value: "N[,N...]", Group: groupTo, check: checkList},
		{Name: flagToC, Group: groupTo},
	}
	eventArg = Arg{Name: "event-id", check: checkEvent}
	qArg     = Arg{Name: "question", Form: "Q<n>", check: checkQ}
	qsArg    = Arg{Name: "question", Form: "Q<n>", Repeat: true, check: checkQ}
	userFlag = Flag{Name: "user", Value: "U", Required: true, check: checkUser}
	keyFlag  = Flag{Name: flagKey, Value: "K", Required: true, check: checkKey}

	portFlag   = Flag{Name: "port", Value: "N", Required: true, check: checkPort}
	listenFlag = Flag{Name: "listen", Value: "A", Required: true, Repeat: true, check: checkListen}
	// perSourceFlag is the team's connections_per_source; without it the terminator's default.
	perSourceFlag = Flag{Name: "per-source", Value: "N", check: checkPerSource}
)

// table is B 2.2.1's verbs in its order: the agent verbs, then the lifecycle ones. An agent verb
// with a team use gains --team when the table is read.
var table = []Verb{
	{Name: "recv", Team: TeamMulti, Agent: true, Does: "prints pending items up to a delivery's caps, then a more record if more pend"},
	{Name: "wait", Team: TeamMulti, Agent: true, Flags: []Flag{{Name: "timeout", Value: "S", check: checkCount}}, Does: "blocks until something is pending, then acts as recv; for sessions with no inbox socket"},
	{Name: "inbox", Team: TeamMulti, Agent: true, Does: "lists what is pending without delivering it (no bodies)"},
	{
		Name: "reply", Team: TeamOne, Agent: true, Args: []Arg{eventArg},
		Flags: []Flag{{Name: flagVerb, Value: "V", check: checkAnswer}, {Name: "ref", Value: "R"}, {Name: flagToC}},
		Does:  "answers one item; text on stdin. --verb answers a ping with a closed verb",
		Notes: answerNotes,
	},
	{
		Name: "say", Team: TeamOne, Agent: true, Flags: append(slices.Clone(toFlags), Flag{Name: "wait-contact"}),
		Does: "starts a conversation with named members; text on stdin. --wait-contact holds it up to 10 s for the team's first contact in a session just started (a script's one-shot)",
	},
	{
		Name: "ping", Team: TeamOne, Agent: true,
		Args:  []Arg{{Name: argVerb, missing: barePing}, {Name: "ref", Optional: true}},
		Flags: append(slices.Clone(toFlags), Flag{Name: "branch", Value: "B", check: checkBranch}),
		Does:  "sends a closed-verb ping; the verb is required",
		Notes: pingNotes,
	},
	{Name: verbReport, Team: TeamOne, Agent: true, Does: "a quiet report to the reports room; headline then body on stdin"},
	{
		Name: verbAsk, Team: TeamOne, Agent: true,
		Flags: []Flag{
			{Name: "for", Value: "N,...", check: checkList},
			{Name: "re", Value: "ID,...", check: checkList},
			{Name: "remind-after", Value: "S", check: checkCount},
			{Name: "check"},
			{Name: "skeleton"},
		},
		Does: "the coordinator asks the team's humans a numbered question, notifying them; text on stdin. --check sends nothing; --skeleton prints the form",
	},
	{
		Name: "thread", Team: TeamOne, Agent: true, Args: []Arg{qArg}, Flags: []Flag{{Name: "note"}},
		Does: "the coordinator posts in a question's thread, notifying the humans (--note: quietly); text on stdin",
	},
	{
		Name: "close", Team: TeamOne, Agent: true, Args: []Arg{qsArg},
		Does: "the coordinator closes questions with a quiet thread post (a note on stdin, if given) and retitles its own",
	},
	{Name: "retitle", Team: TeamOne, Agent: true, Args: []Arg{qArg}, Does: "the coordinator edits its own question's headline; the new headline on stdin"},
	{
		Name: "bump", Team: TeamOne, Agent: true, Args: []Arg{{Name: "question", Form: "Q<n>", Optional: true, Repeat: true, check: checkQ}},
		Flags: []Flag{{Name: "waiting"}, {Name: "note", Value: "TEXT"}, {Name: "min-age", Value: "S", check: checkCount}},
		Does:  "the coordinator reminds the humans of questions waiting on them, those named or --waiting; one waiting less than --min-age (3600 s) is skipped",
	},
	{
		Name: verbQuestions, Team: TeamMulti, Agent: true,
		Flags: []Flag{{Name: "all"}, {Name: "waiting"}, {Name: "for", Value: "SEAT"}, {Name: "digest"}},
		Does:  "the coordinator's open questions and the human replies not yet answered; --digest posts the waiting ones, each linked to its thread, to the reports room",
		Notes: questionsNotes,
	},
	{
		Name: "history", Team: TeamMulti, Agent: true,
		Flags: []Flag{{Name: "room", Value: "main|questions", check: checkRoom}, {Name: "limit", Value: "N", check: checkCount}},
		Does:  "the room's recent messages, oldest first, each with its addressees and whether it was for this member",
	},
	{Name: "verify", Team: TeamOne, Agent: true, Args: []Arg{eventArg}, Flags: []Flag{{Name: "room", Value: "main|questions", check: checkRoom}}, Does: "re-fetches one event from the homeserver: its verified kind, sender, team, room, full text and SHA-256"},
	{
		Name: "status", Team: TeamMulti, Agent: true,
		Args:  []Arg{{Name: "event-id", Optional: true, check: checkEvent}},
		Flags: []Flag{{Name: "all-open"}},
		Does:  "this session's teams, roles, members, side rooms, delivery state, open pings and runtime; with an event id, the state of that own send at each addressee; --all-open, each own recent send not yet delivered, bounced or recorded everywhere",
		Notes: statusNotes,
	},
	{
		Name: "dropped", Team: TeamMulti, Agent: true,
		Flags: []Flag{{Name: "since", Value: "MS", check: checkCount}, {Name: "redeliver", Value: "ID", check: checkEventFlag}},
		Does:  "the addressed events this member dropped or lost, each with its sender, reason and whether its bounce went; --since keeps those at or after a wall time in ms; --redeliver puts one back pending when it still passes the trust rules",
	},
	{Name: verbVersion, Agent: true, Does: "the binary's source digest (image-source-digest: the ccy image's source, so the host's and the image's builds of one teamchat source print one digest) and the record version it prints"},
	{
		Name: verbHelp, Agent: true,
		Args: []Arg{{Name: argVerb, Form: "<verb>|" + topicCodes, Optional: true}, {Name: "word", Form: "-", Optional: true}},
		Does: "the verbs and their flags, one verb's usage, or the exit-code table",
	},
	{Name: verbRun, Flags: launchFlags, Does: "the keeper: launches CMD as its child and stays its parent for the session's life"},
	{
		Name: "link", Flags: []Flag{{Name: "run", Value: valueDir, Required: true, check: checkDir}, {Name: flagState, Value: valueDir, check: checkDir}},
		Does: "the link; started by the keeper only, given run's --state",
	},
	{Name: verbHook, Args: []Arg{{Name: "event", Form: strings.Join(HookEvents, "|"), check: checkHook}}, Does: "one Claude Code hook, run from the plugin's hooks.json"},
	{Name: verbStatusLine, Does: "the status line, run by Claude Code from the session's settings"},
	{
		Name: verbWhoami, Flags: []Flag{{Name: "json", Required: true}},
		Does: "this session's held seats as JSON, each team's handle, role and duty, read from status.json alone",
	},
	{Name: "reach", Flags: []Flag{required(teamFlag)}, Does: "an unauthenticated GET of the team homeserver's versions, so a route is proven from the member side"},
	{
		Name:  "tls",
		Flags: []Flag{required(teamFlag), portFlag, perSourceFlag, listenFlag},
		Does:  "the team's TLS terminator: accepts TLS on each --listen address at --port and relays the Matrix API to the homeserver on loopback, at most --per-source connections from one address; the unit teamchat-tls@T runs it",
	},
	{
		Name:  "seat disconnected",
		Flags: []Flag{{Name: "bundle", Value: valueDir, Required: true, check: checkDir}, {Name: "since", Value: "MS", Required: true, check: checkCount}, {Name: "seed", Value: "ID", Required: true}},
		Does:  "posts a seat's disconnected notice once, from a host-held bundle",
	},
	{Name: verbSetAside, Flags: []Flag{required(teamFlag), {Name: "state", Value: valueDir, check: checkDir}}, Does: "renames a seat's store.json aside under the seat lock"},
	{
		Name:  verbPlaceIssued,
		Flags: []Flag{{Name: "checkout", Value: valueDir, Required: true, check: checkDir}},
		Does:  "places the issued seat on stdin in this user's seat pool for the checkout",
	},
	{
		Name:  verbPlaceLXC,
		Flags: []Flag{userFlag, {Name: "checkout", Value: valueDir, Required: true, check: checkDir}},
		Does:  "places the issued LXC token seat on stdin as this user's keyed seat for the checkout, in a container on another host than the homeserver's; prints the key for run --kind lxc --key",
	},
	{
		Name:  verbKitAssemble,
		Flags: []Flag{{Name: "into", Value: valueDir, Required: true, check: checkDir}},
		Does:  "assembles this build's host kit (program, plugin, hooks, skill, settings) into its own empty digest directory; run by the install play",
	},
	{Name: verbGuestCheck, Flags: []Flag{userFlag, required(teamFlag)}, Does: "checks an LXC guest's user can run a member session; stdin the team's reach facts"},
	{Name: verbFindClaude, Flags: []Flag{userFlag}, Does: "answers where the user's interactive login shell finds claude and node, for the session's PATH"},
	{Name: verbPlaceBundle, Flags: []Flag{userFlag, keyFlag}, Does: "places the seat bundle on stdin as the keyed seat in the user's home"},
	{Name: verbMembership, Flags: []Flag{userFlag, keyFlag}, Does: "writes the desired membership on stdin as the keyed seat's desired.json"},
	{Name: verbGuestRemove, Flags: []Flag{userFlag, keyFlag, required(teamFlag)}, Does: "removes a team's seat files but seat.lock under the seat lock, then the keyed seat's desired.json"},
}

// Verbs is the table, each agent verb with its --team; a copy the caller may change.
func Verbs() []Verb {
	out := make([]Verb, len(table))
	for i, v := range table {
		v.Args = slices.Clone(v.Args)
		v.Flags = slices.Clone(v.Flags)
		if v.Agent && v.Team != TeamNone {
			v.Flags = append(v.Flags, teamFlag)
		}
		out[i] = v
	}
	return out
}

func lookup(name string) (Verb, bool) {
	for _, v := range Verbs() {
		if v.Name == name {
			return v, true
		}
	}
	return Verb{}, false
}

// Usage is a verb's one-line form, as B 2.2.1 spells it.
func Usage(v Verb) string {
	parts := []string{"teamchat", v.Name}
	for _, a := range v.Args {
		parts = append(parts, a.usage()...)
	}
	done := map[string]bool{}
	for _, f := range v.Flags {
		if f.Group != "" {
			if !done[f.Group] {
				done[f.Group] = true
				parts = append(parts, groupUsage(v.Flags, f.Group))
			}
			continue
		}
		parts = append(parts, f.usage())
	}
	if v.Name == verbRun {
		parts = append(parts, separator, "CMD")
	}
	return strings.Join(parts, " ")
}

func (a Arg) usage() []string {
	form := a.Form
	switch form {
	case "-":
		return nil
	case "":
		form = "<" + a.Name + ">"
	}
	if a.Repeat {
		form += "..."
	}
	if a.Optional {
		form = "[" + form + "]"
	}
	return []string{form}
}

func (f Flag) spelled() string {
	if f.Value == "" {
		return "--" + f.Name
	}
	return "--" + f.Name + " " + f.Value
}

func (f Flag) usage() string {
	s := f.spelled()
	if f.Repeat {
		s += "..."
	}
	if !f.Required {
		s = "[" + s + "]"
	}
	return s
}

func groupUsage(flags []Flag, group string) string {
	var forms []string
	for _, f := range flags {
		if f.Group == group {
			forms = append(forms, f.spelled())
		}
	}
	return strings.Join(forms, "|")
}

// sendVerbs are the verbs a ping can start a conversation with: A 8.1's verbs that are not
// answers, which reply sends.
func sendVerbs() []string {
	var verbs []string
	for verb := range proto.Verbs {
		if !proto.IsAnswerVerb(verb) {
			verbs = append(verbs, verb)
		}
	}
	slices.Sort(verbs)
	return verbs
}

// questionsNotes is help questions' account of --digest (Plan 00271): what it posts, its parts
// and its refusals.
func questionsNotes() string {
	lines := []string{
		"    --digest posts the questions waiting on the humans to the reports room, nothing beyond the headline of each: one line per question with its name, age, the seats it is for, its headline and the link to its thread behind the words \"open thread\", https://matrix.to/#/<questions room id>/<question id>?via=<server>",
		"      one report when it fits, else numbered parts (1/N after the headline), split between lines and never cut; a sent record per part; nothing waiting posts nothing",
		"      every part's limits are checked before the first posts, and a refusal of any part posts nothing:",
		"      10 body: one question's line is longer than a report holds, or the parts are more than the team's reports an hour or its send_burst; 14 report-rate: the hour's reports left cannot take every part; 14 rate: the send rate cannot take every part now; 15 duplicate: a part was posted in the last minute",
		"      a part refused after others were posted ends the verb with its refusal, after the sent records of those posted",
	}
	return strings.Join(lines, "\n") + "\n"
}

// statusNotes is help status's account of the team record's counts (register R71) and of the
// states of an own send (Plan 00267 C5, C7), each defined by its key.
func statusNotes() string {
	lines := []string{
		"    the team record's counts, since the link started:",
		"      ignored: events this member read and did not deliver because they were not for it (not addressed, a type or schema it does not take, its own); a repeat of one already seen is not counted",
		"      dropped: events addressed to this member that its judgement dropped (a trust rule, stale, gone, a full pending share); a loss after the judge (a hold past its hour, a forge recheck, a redaction) is not counted here; teamchat dropped lists the drop ledger, its newest 256, with each bounce",
		"      dropped_by: dropped split by reason, one key per reason",
		"      unheard: human posts that addressed no agent of the team, counted once each; the coordinator bounces them to the human",
		"      gaps: syncs whose timeline the homeserver cut short, so events were read back from the room rather than taken live",
		"      redacted: events the team's admin redacted",
		"      seen_twice: items recv already showed when a delivery declared missing was found in the transcript later",
		"      unsent: queued sends the current roster refused when they were posted",
		"      human_over_limit: a team human's posts delivered past recv_per_sender_minute, never held back",
		"    status <event-id> gives a send-state record per addressee of that own send; --all-open, one per addressee of each own send in main's last 100 events not yet delivered, bounced or recorded at every addressee:",
		"      delivered: the addressee's session showed it (the transcript proof, or recv and its acknowledgement)",
		"      held: the addressee holds it to deliver later; reason says why (absent, missing, rate, budget, full, forge-rate, unresolved)",
		"      bounced: the addressee will not deliver it; reason says why, and teamchat dropped at the addressee lists it",
		"      recorded: an answer the addressee took and recorded without showing it",
		"      awaiting: no receipt yet from an addressee whose kit sends them",
		"      unconfirmable: no receipt from an addressee never seen with a kit that sends receipts: accepted, cannot confirm (an old kit cannot bounce)",
		"    kit, on a send-state and a member record: that agent's kit level as last seen on its events (a send-state's in the reports room's last 100 events, a member record's since the link started; this member's own for itself), null when never seen with one",
	}
	return strings.Join(lines, "\n") + "\n"
}

// pingNotes are help ping's closed verbs an agent sends, each with the reference it takes, from
// the protocol's verb table.
func pingNotes() string {
	return verbRefNotes("the verbs, and the reference each takes after the verb:", false)
}

// answerNotes are help reply's answer verbs, each with the --ref it takes.
func answerNotes() string {
	return verbRefNotes("--verb, and the --ref each takes (an answer's is normally the reference of the ping it answers):", true)
}

// verbRefNotes is heading, then a line per verb an agent sends that is (or is not) an answer:
// whether it needs, may take or takes no reference, its forms, and who sends it.
func verbRefNotes(heading string, answers bool) string {
	var verbs []string
	for verb, rule := range proto.Verbs {
		if proto.IsAnswerVerb(verb) == answers && (rule.SentBy(proto.SenderCoordinator) || rule.SentBy(proto.SenderWorker)) {
			verbs = append(verbs, verb)
		}
	}
	slices.Sort(verbs)
	lines := []string{"    " + heading}
	for _, verb := range verbs {
		lines = append(lines, "      "+verb+": "+refNeed(proto.Verbs[verb]))
	}
	return strings.Join(lines, "\n") + "\n"
}

// refNeed is what a verb takes as its reference, in words.
func refNeed(rule proto.VerbRule) string {
	forms := make([]string, 0, len(proto.RefForms))
	for _, form := range rule.RefForms() {
		forms = append(forms, proto.RefSpellings[form])
	}
	var s string
	switch rule.Ref {
	case proto.Required:
		s = "needs a reference: one of " + strings.Join(forms, " or ")
	case proto.Optional:
		s = "may take a reference: one of " + strings.Join(forms, " or ")
	case proto.Forbidden:
		s = "takes no reference"
	}
	if !rule.SentBy(proto.SenderWorker) {
		s += " (the coordinator only)"
	}
	return s
}

const msgBarePing exits.Template = "ping needs its verb first: one of {}; teamchat status shows who is live"

func barePing() error {
	verbs := sendVerbs()
	fills := make([]exits.Fill, 0, len(verbs))
	for _, v := range verbs {
		fills = append(fills, exits.Name(v))
	}
	return usage(msgBarePing, exits.Join(", ", fills...))
}
