// Package cli is the member binary's command line (Plan 00209 SPEC-n3 CL1-CL6, B 2.2): B
// 2.2.1's verb table as data, its one parser (flags only after the verb, `--flag value` only,
// no global flags), run's launch-line parser, the one-team rule, and `version` and `help`. A
// verb a later slice builds exits 1 `internal` naming that slice (CL2).
//
// This package is teamchat's published API (Plan 00270 Task 1.3): another repository's code
// imports it, so a change to its exported names is a change to teamchat's API, made with its
// callers.
package cli

import (
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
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

// ParseTime is a history window's time in Unix milliseconds: RFC 3339 with its offset, or a
// whole number of milliseconds above 0; false for anything else.
func ParseTime(s string) (int64, bool) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil && t.UnixMilli() > 0 {
		return t.UnixMilli(), true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n > 0
}

func validTime(s string) bool {
	_, ok := ParseTime(s)
	return ok
}

func oneOf(words ...string) func(string) bool {
	return func(s string) bool { return slices.Contains(words, s) }
}

// HookEvents are the hook events of B 2.8, as the kit's hooks.json names them.
var HookEvents = []string{"session-start", "user-prompt-submit", "stop", "session-end", "pre-tool-use"}

// The history rooms.
var historyRooms = []string{"main", roomQuestions}

var (
	checkTeam      = &checker{validTeam, "--{} takes a team id"}
	checkUser      = &checker{validUser, "--{} takes a user name"}
	checkKey       = &checker{validKey, "--{} takes a seat key: 16 lowercase hex"}
	checkCount     = &checker{validCount, "--{} takes a whole number"}
	checkTime      = &checker{validTime, "--{} takes a time: RFC 3339 with its offset (2026-11-25T14:00:00Z), or Unix milliseconds"}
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
	checkRole      = &checker{oneOf(proto.RoleCoordinator, proto.RoleWorker), "--{} is coordinator or worker"}
	checkEvent     = &checker{proto.ValidEventID, "<{}> is an event id: $ and 43 characters"}
	checkEventFlag = &checker{proto.ValidEventID, "--{} takes an event id: $ and 43 characters"}
	checkQ         = &checker{proto.ValidQuestion, "<{}> is a question as Q<n>, such as Q4"}
	checkHook      = &checker{oneOf(HookEvents...), "<{}> is one of session-start, user-prompt-submit, stop, session-end, pre-tool-use"}
)

// The verbs' names that the code names.
const (
	verbRun       = "run"
	verbVersion   = "version"
	verbHelp      = "help"
	verbAsk       = "ask-human"
	verbReport    = "report"
	verbQuestions = "questions"
	verbDropped   = "dropped"
	// verbPermalink is not `link`, which names the link process the keeper starts.
	verbPermalink = "permalink"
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
	verbSeatHandle  = "seat handle"
	verbKitAssemble = "kit assemble"
	verbSkillsCheck = "skills check"
)

// The flags the code names.
const (
	flagTeam = "team"
	flagKey  = "key"
	// flagCheckout, flagRole, flagNewest and flagOldest name an LXC seat placed for a checkout
	// without its key (Plan 00269 Task 4.1).
	flagCheckout = "checkout"
	flagRole     = "role"
	flagNewest   = "newest"
	flagOldest   = "oldest"
	flagTo       = "to"
	flagToC      = "to-coordinator"
	flagVerb     = "verb"
	// flagAllOpen is status's --all-open (Plan 00267 C5).
	flagAllOpen = "all-open"
	argVerb     = "verb"
)

const roomQuestions = "questions"

const (
	valueDir = "DIR"
	groupTo  = "to"
	// groupSeat is how guest remove names its seat: by key, or by checkout.
	groupSeat  = "seat"
	topicCodes = "exit-codes"
)

var teamFlag = Flag{Name: flagTeam, Value: "T", check: checkTeam}

// quietFlag is --quiet (Plan 00015): the post carries no mention of a human.
var quietFlag = Flag{Name: "quiet"}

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

	// pickFlags choose one LXC seat among several placed for a checkout, in words (Plan 00269
	// Task 4.1): a role, and the one placed last or first; at a terminal, with no order, a menu.
	pickFlags = []Flag{{Name: flagRole, Value: "R", check: checkRole}, {Name: flagNewest}, {Name: flagOldest}}
	// checkoutFlag is the checkout an LXC seat was placed for.
	checkoutFlag = Flag{Name: flagCheckout, Value: valueDir, Required: true, check: checkDir}

	portFlag   = Flag{Name: "port", Value: "N", Required: true, check: checkPort}
	listenFlag = Flag{Name: "listen", Value: "A", Required: true, Repeat: true, check: checkListen}
	// perSourceFlag is the team's connections_per_source; without it the terminator's default.
	perSourceFlag = Flag{Name: "per-source", Value: "N", check: checkPerSource}
)

// table is B 2.2.1's verbs in its order: the agent verbs, then the lifecycle ones. An agent verb
// with a team use gains --team when the table is read.
var table = []Verb{
	{Name: "recv", Team: TeamMulti, Agent: true, Does: "prints pending items up to a delivery's caps, then a more record if more pend", Notes: recvNotes},
	{Name: "wait", Team: TeamMulti, Agent: true, Flags: []Flag{{Name: "timeout", Value: "S", check: checkCount}}, Does: "blocks until something is pending, then acts as recv; for sessions with no inbox socket", Notes: recvNotes},
	{Name: "inbox", Team: TeamMulti, Agent: true, Does: "lists what is pending without delivering it (no bodies)"},
	{
		Name: "reply", Team: TeamOne, Agent: true, Args: []Arg{eventArg},
		Flags: []Flag{{Name: flagVerb, Value: "V", check: checkAnswer}, {Name: "ref", Value: "R"}, {Name: flagToC}, quietFlag},
		Does:  "answers one item; text on stdin. --verb answers a ping with a closed verb. A reply to a human notifies them unless --quiet (not with --verb). " + unnumberedHumanPost,
		Notes: answerNotes,
	},
	{
		Name: verbBatch, Team: TeamOne, Agent: true,
		Does: `sends several of reply, say, ping, thread, close, report in one command; JSON Lines on stdin, one {"args":[...],"body":"text"} a line; every line is checked before the first is sent`,
	},
	{
		Name: "say", Team: TeamOne, Agent: true, Flags: append(slices.Clone(toFlags), Flag{Name: "wait-contact"}, quietFlag),
		Does: "starts a conversation with named members; text on stdin; a say to a human notifies them unless --quiet. --wait-contact holds it up to 10 s for the team's first contact in a session just started (a script's one-shot)",
	},
	{
		Name: "ping", Team: TeamOne, Agent: true,
		Args:  []Arg{{Name: argVerb, missing: barePing}, {Name: "ref", Optional: true}},
		Flags: append(slices.Clone(toFlags), Flag{Name: "branch", Value: "B", check: checkBranch}),
		Does:  "sends a closed-verb ping; the verb is required",
		Notes: pingNotes,
	},
	{
		Name: "restart", Team: TeamOne, Agent: true, Args: []Arg{{Name: "seat-handle"}},
		Does: "the coordinator asks the host to start a stopped seat of its team again, by posting a restart request in the team's meta room; prints the request's event id, and a later receipt or unanswered note shows in status; a worker, a seat of another team and the coordinator's own seat are refused",
	},
	{Name: verbReport, Team: TeamOne, Agent: true, Does: "a quiet report to the reports room; headline then body on stdin"},
	{
		Name: verbAsk, Team: TeamOne, Agent: true,
		Flags: []Flag{
			{Name: "for", Value: "N,...", check: checkList},
			{Name: "re", Value: "ID,...", check: checkList},
			{Name: "remind-after", Value: "S", check: checkCount},
			{Name: "check"},
			{Name: "handoff"},
			{Name: "direct"},
			{Name: "skeleton"},
		},
		Does: "the coordinator asks the team's humans a numbered question, always notifying them (no --quiet), and opens its thread with a quiet first post; text on stdin. --check sends nothing; --handoff hands the question to the team's active liaison, who carries it to the humans (a team with a liaison does this by default; --direct asks the humans without it, once a question has waited 1800 s unanswered); --skeleton prints the form; the questions room renders markdown",
	},
	{
		Name: "thread", Team: TeamOne, Agent: true, Args: []Arg{qArg}, Flags: []Flag{{Name: "note"}, {Name: "notify"}, quietFlag},
		Does: "the coordinator posts in a question's thread, always notifying the humans, who it waits on; --note posts quietly, and --note --notify notifies them without waiting; --quiet is refused on a post that waits (use --note); text on stdin. " + unnumberedHumanPost,
	},
	{
		Name: "close", Team: TeamOne, Agent: true, Args: []Arg{qsArg},
		Does: "the coordinator closes questions with a quiet thread post (a note on stdin, if given; a stdin silent for 0.9 s is none) and retitles its own",
	},
	{
		Name: "reopen", Team: TeamOne, Agent: true, Args: []Arg{qArg},
		Does: "the coordinator reopens a closed question with a quiet thread post (a note on stdin, if given; a stdin silent for 0.9 s is none) and retitles its own back",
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
		Flags: []Flag{
			{Name: "room", Value: "main|questions", check: checkRoom},
			{Name: "limit", Value: "N", check: checkCount},
			{Name: "since", Value: "TIME", check: checkTime},
			{Name: "until", Value: "TIME", check: checkTime},
			{Name: "shape"},
		},
		Does: "the room's recent messages, oldest first, each with its addressees and whether it was for this member; " +
			"--since (and --until, else now) is the coordinator's read of every message in that window, the oldest --limit (100, at most 1000) closed by a window record naming the next page's --since; " +
			"--shape gives each event of any type without its body: type, time, sender and role, relation, size",
	},
	{Name: "verify", Team: TeamOne, Agent: true, Args: []Arg{eventArg}, Flags: []Flag{{Name: "room", Value: "main|questions", check: checkRoom}}, Does: "re-fetches one event from the homeserver: its verified kind, sender, team, room, full text and SHA-256"},
	{
		Name: verbPermalink, Team: TeamOne, Agent: true, Args: []Arg{eventArg},
		Does: "the matrix.to link, for a human to open, of a message this member holds a record of: delivered to it, pending or dropped, a say or ping it sent to an agent, or a question it coordinates; its room from that record, the team's server as via",
	},
	{
		Name: "media", Team: TeamOne, Agent: true, Args: []Arg{eventArg},
		Flags: []Flag{{Name: "room", Value: "main|questions", check: checkRoom}, {Name: "out", Value: "PATH"}},
		Does: "downloads the file of a human's image, file, audio or video event through this member's own credentials, to --out (a path that does not exist yet) or the member's own media directory, and prints its path, sha256 and size; " +
			"it refuses a file over 20 MiB, an encrypted one, and an event that is not a human's media",
	},
	{
		Name: "status", Team: TeamMulti, Agent: true,
		Args:  []Arg{{Name: "event-id", Optional: true, check: checkEvent}},
		Flags: []Flag{{Name: flagAllOpen}},
		Does:  "this session's teams, roles, members, side rooms, delivery state, open pings and runtime; with an <event-id> of a send, each addressee's receipt of it; --all-open, every send not yet delivered, bounced or recorded",
		Notes: statusNotes,
	},
	{
		Name: verbDropped, Team: TeamMulti, Agent: true,
		Flags: []Flag{{Name: "since", Value: "S", check: checkCount}, {Name: "redeliver", Value: "ID", check: checkEventFlag}},
		Does:  "the items addressed to this member that it dropped (kept a week), each with its sender, reason and whether its bounce was posted; --since S the last S seconds; --redeliver ID fetches one again and, if it passes the trust checks (sender, schema, provenance; never stale, rate or budget), delivers it",
	},
	workVerb,
	{Name: verbVersion, Agent: true, Does: "the binary's source digest (image-source-digest: the ccy image's source, so the host's and the image's builds of one teamchat source print one digest) and the record version it prints"},
	{
		Name: verbHelp, Agent: true,
		Args: []Arg{{Name: argVerb, Form: "<verb>|" + topicCodes, Optional: true}, {Name: "word", Form: "-", Optional: true}},
		Does: "the verbs and their flags, one verb's usage, or the exit-code table",
	},
	{Name: verbRun, Flags: launchFlags, Does: "the keeper: launches CMD as its child and stays its parent for the session's life", Notes: runNotes},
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
		Name:  verbSeatHandle,
		Flags: append([]Flag{userFlag, required(teamFlag), checkoutFlag}, pickFlags...),
		Does: "prints the handle of the LXC seat of the team that seat place-lxc placed for the checkout, for the reissue pipe's --handle, so no person types it; " +
			"with several, --role coordinator or worker narrows them, --newest or --oldest takes the one placed last or first (a pipe), and at a terminal a menu offers each by its role, when it last ran and its first prompt",
	},
	{
		Name:  verbKitAssemble,
		Flags: []Flag{{Name: "into", Value: valueDir, Required: true, check: checkDir}},
		Does:  "assembles this build's host kit (program, plugin, hooks, skill, settings) into its own empty digest directory; run by the install play",
	},
	{
		Name: verbSkillsCheck,
		Flags: []Flag{
			{Name: flagRepo, Value: "URL|PATH", Required: true},
			{Name: flagStore, Value: valueDir, Required: true, check: checkDir},
			{Name: flagSigners, Value: "FILE", Required: true, check: checkFile},
			{Name: flagInterval, Value: "D"},
		},
		Does: "fetches the newest signed stable tag of the skill repository when the interval (1h to 12h, default 6h) has elapsed, verifies it against the pinned signer and keeps it in the store, the last good version kept on any failure; run by the host's timer",
	},
	{Name: verbGuestCheck, Flags: []Flag{userFlag, required(teamFlag)}, Does: "checks an LXC guest's user can run a member session; stdin the team's reach facts"},
	{Name: verbFindClaude, Flags: []Flag{userFlag}, Does: "answers where the user's interactive login shell finds claude and node, for the session's PATH"},
	{Name: verbPlaceBundle, Flags: []Flag{userFlag, keyFlag}, Does: "places the seat bundle on stdin as the keyed seat in the user's home"},
	{Name: verbMembership, Flags: []Flag{userFlag, keyFlag}, Does: "writes the desired membership on stdin as the keyed seat's desired.json"},
	{
		Name: verbGuestRemove,
		Flags: append([]Flag{
			userFlag,
			{Name: flagKey, Value: "K", Group: groupSeat, check: checkKey},
			{Name: flagCheckout, Value: valueDir, Group: groupSeat, check: checkDir},
			required(teamFlag),
		}, pickFlags...),
		Does: "removes a team's seat files but seat.lock under the seat lock, then the seat's desired.json; the seat is the host play's --key, " +
			"or a person's --checkout, chosen among several as seat handle chooses",
	},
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

// HelpVerbs is every verb's words, from the table: the command lines the help detector
// (internal/helpcheck) runs with --help.
func HelpVerbs() [][]string {
	out := make([][]string, len(table))
	for i, v := range table {
		out[i] = strings.Fields(v.Name)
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

// pingNotes are help ping's closed verbs an agent sends, each with the reference it takes, from
// the protocol's verb table.
func pingNotes() string {
	return verbRefNotes("the verbs, and the reference each takes after the verb:", false)
}

// unnumberedHumanPost is help thread's and help reply's route for a human's post with no
// question number, which thread cannot name (Plan 00265 R7).
const unnumberedHumanPost = "a human's post with no Q<n>: teamchat reply '<id>' answers it in its own thread"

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
