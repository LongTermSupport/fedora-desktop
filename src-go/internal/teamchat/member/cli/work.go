package cli

import (
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
)

// verbWork is the work ledger's verb, built outside cli.
const verbWork = "work"

// The work verb's actions (issue 74).
const (
	WorkAdd    = "add"
	WorkUpdate = "update"
	WorkDone   = "done"
	WorkList   = "list"
)

// WorkActions are the work verb's actions, in help's order.
var WorkActions = []string{WorkAdd, WorkUpdate, WorkDone, WorkList}

// The work verb's flags, each a row's field.
const (
	FlagWhat      = "what"
	FlagOwner     = "owner"
	FlagWaitsOn   = "waits-on"
	FlagNextCheck = "next-check"
	FlagLink      = "link"
	FlagStatus    = "status"
)

// maxNextCheckAhead bounds a relative next check: a year, so the sum cannot overflow.
const maxNextCheckAhead = 366 * 24 * time.Hour

// ParseNextCheck is a next check in Unix milliseconds: + and a Go duration from nowMS (+30m,
// +2h), at most a year ahead and above 0, or a time as ParseTime reads it; false for anything
// else.
func ParseNextCheck(s string, nowMS int64) (int64, bool) {
	ahead, relative := strings.CutPrefix(s, "+")
	if !relative {
		return ParseTime(s)
	}
	d, err := time.ParseDuration(ahead)
	if err != nil || d <= 0 || d > maxNextCheckAhead || strings.HasPrefix(ahead, "-") {
		return 0, false
	}
	return nowMS + d.Milliseconds(), true
}

// validNextCheck is a next check's value on the command line: one ParseNextCheck reads, or ""
// (update's clear).
func validNextCheck(s string) bool {
	_, ok := ParseNextCheck(s, 0)
	return s == "" || ok
}

func validWorkID(s string) bool {
	_, ok := state.ParseWorkID(s)
	return ok
}

var (
	checkAction    = &checker{oneOf(WorkActions...), "<{}> is one of add, update, done, list"}
	checkWorkID    = &checker{validWorkID, "<{}> is a row id as W<n>, such as W3"}
	checkNextCheck = &checker{validNextCheck, "--{} takes a time: RFC 3339 with its offset, Unix milliseconds, or + and a duration such as +30m"}
	checkStatus    = &checker{oneOf(state.WorkStatuses...), "--{} is open, waiting or blocked"}
)

// workVerb is the work ledger's verb: one verb with its action as the first argument, so the
// skill names it as `teamchat work <action>`.
var workVerb = Verb{
	Name: verbWork, Team: TeamOne, Agent: true,
	Args: []Arg{
		{Name: "action", Form: strings.Join(WorkActions, "|"), check: checkAction},
		{Name: "id", Form: "W<n>", Optional: true, Repeat: true, check: checkWorkID},
	},
	Flags: []Flag{
		{Name: FlagWhat, Value: "TEXT"},
		{Name: FlagOwner, Value: "SEAT"},
		{Name: FlagWaitsOn, Value: "TEXT"},
		{Name: FlagNextCheck, Value: "TIME", check: checkNextCheck},
		{Name: FlagLink, Value: "URL", Repeat: true},
		{Name: FlagStatus, Value: "S", check: checkStatus},
	},
	Does:  "this seat's work ledger: one row per open item, kept in the seat's own state, never in the conversation, and given back at every SessionStart and after every compaction",
	Notes: workNotes,
}

// workNotes are help work's actions and fields.
func workNotes() string {
	return strings.Join([]string{
		"    add: opens a row, --what required; prints its work record with its id, W<n>",
		"    update W<n>: sets the fields given; an empty value clears --owner, --waits-on or --next-check, and --link replaces the links",
		"    done W<n>...: closes rows; prints each as a work record with status done",
		"    list: a work record per open row, oldest first; overdue is a next check passed",
		"    --what: the item, one line; --owner: the seat that owns it; --waits-on: what it waits on, a seat, CI, a human or a date",
		"    --next-check: when to look again, RFC 3339, Unix milliseconds, or +30m from now; --link: a plan, PR or thread, up to 4",
		"    --status: open, waiting or blocked (add: open)",
		"    The open rows are put into the session's context at SessionStart, so after a compaction the ledger, not the summary, is the list.",
	}, "\n") + "\n"
}
