package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/kit"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

func mustTeam(t *testing.T, s string) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func mustSeat(t *testing.T, s string) paths.SeatName {
	t.Helper()
	n, err := paths.ParseSeatName(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// B 2.2.1's verbs, every one, and no other.
var bVerbs = []string{
	"recv", "wait", "inbox", "reply", "say", "ping", "report", "ask-human", "thread", "close", "retitle", "bump", "questions",
	"history", "verify", "permalink", "status", "dropped", "work", "version", "help",
	"run", "link", "hook", "status-line", "whoami", "reach", "tls", "seat disconnected", "seat set-aside", "seat place-issued",
	"seat place-lxc", "seat handle", "kit assemble", "guest check", "guest find-claude", "guest place-bundle", "guest membership", "guest remove",
}

func TestTheTableIsBsVerbs(t *testing.T) {
	names := make([]string, 0, len(bVerbs))
	for _, v := range Verbs() {
		names = append(names, v.Name)
	}
	if !slices.Equal(names, bVerbs) {
		t.Errorf("verbs %q", names)
	}
}

func TestEveryVerbIsBuiltOrNamesItsSlice(t *testing.T) {
	known := map[string]bool{"n3f": true}
	for _, v := range Verbs() {
		_, own := runs[v.Name]
		passed := slices.Contains(Outside(), v.Name)
		slice, later := unbuilt[v.Name]
		if n := btoi(own) + btoi(passed) + btoi(later); n != 1 {
			t.Errorf("%s: built here %v, passed in %v, unbuilt %v", v.Name, own, passed, later)
		}
		if later && !known[slice] {
			t.Errorf("%s lands in unknown slice %q", v.Name, slice)
		}
	}
	if len(runs)+len(Outside())+len(unbuilt) != len(Verbs()) {
		t.Errorf("%d built, %d passed in and %d unbuilt for %d verbs", len(runs), len(Outside()), len(unbuilt), len(Verbs()))
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// The verbs cmd/teamchat passes in Env.Verbs (n3c-D5): n3e's hook and status line, whoami
// (PROPOSAL-seat-kinds.md), n3c's, and n3d's sends.
func TestOutsideAreTheHooksN3csVerbsAndTheSends(t *testing.T) {
	want := []string{
		"hook", "status-line", "whoami",
		"run", "link", "recv", "wait", "inbox", "status", "verify", "history", "seat disconnected", "reach",
		"tls", "reply", "say", "ping", "report", "ask-human", "thread", "close", "retitle", "bump", "questions", "dropped",
		"permalink", "work",
	}
	if got := Outside(); !slices.Equal(got, want) {
		t.Fatalf("Outside() = %q", got)
	}
	Outside()[0] = "changed"
	if Outside()[0] != "hook" {
		t.Fatal("Outside is not a copy")
	}
}

// The unbuilt list as R0 step 5 leaves it: the questions verbs are built (wired outside cli),
// so no verb waits for a later slice.
func TestUnbuiltAreTheLaterSlices(t *testing.T) {
	want := map[string]string{}
	for name, slice := range want {
		if unbuilt[name] != slice {
			t.Errorf("%s: %q, want %q", name, unbuilt[name], slice)
		}
	}
	if len(unbuilt) != len(want) {
		t.Errorf("%d unbuilt, want %d", len(unbuilt), len(want))
	}
}

// --team on every agent-facing verb but version and help (B 2.2.1, B5).
func TestTeamOnEveryAgentVerbButVersionAndHelp(t *testing.T) {
	for _, v := range Verbs() {
		has := slices.ContainsFunc(v.Flags, func(f Flag) bool { return f.Name == "team" })
		want := v.Agent && v.Name != "version" && v.Name != "help"
		if v.Agent && has != want {
			t.Errorf("%s: --team %v", v.Name, has)
		}
		if v.Agent != (v.Team != TeamNone || v.Name == "version" || v.Name == "help") {
			t.Errorf("%s: agent %v, team use %v", v.Name, v.Agent, v.Team)
		}
	}
}

func TestTeamUses(t *testing.T) {
	var one, multi []string
	for _, v := range Verbs() {
		switch v.Team {
		case TeamOne:
			one = append(one, v.Name)
		case TeamMulti:
			multi = append(multi, v.Name)
		case TeamNone:
		}
	}
	if !slices.Equal(one, []string{"reply", "say", "ping", "report", "ask-human", "thread", "close", "retitle", "bump", "verify", "permalink", "work"}) {
		t.Errorf("single-team verbs %q", one)
	}
	if !slices.Equal(multi, []string{"recv", "wait", "inbox", "questions", "history", "status", "dropped"}) {
		t.Errorf("multi-team verbs %q", multi)
	}
}

func TestUsageSpellsBsForms(t *testing.T) {
	for name, want := range map[string]string{
		"reply":             "teamchat reply <event-id> [--verb V] [--ref R] [--to-coordinator] [--team T]",
		"say":               "teamchat say --to N[,N...]|--to-coordinator [--wait-contact] [--team T]",
		"ping":              "teamchat ping <verb> [<ref>] --to N[,N...]|--to-coordinator [--branch B] [--team T]",
		"ask-human":         "teamchat ask-human [--for N,...] [--re ID,...] [--remind-after S] [--check] [--skeleton] [--team T]",
		"thread":            "teamchat thread Q<n> [--note] [--team T]",
		"close":             "teamchat close Q<n>... [--team T]",
		"retitle":           "teamchat retitle Q<n> [--team T]",
		"bump":              "teamchat bump [Q<n>...] [--waiting] [--note TEXT] [--min-age S] [--team T]",
		"questions":         "teamchat questions [--all] [--waiting] [--for SEAT] [--digest] [--team T]",
		"history":           "teamchat history [--room main|questions] [--limit N] [--since TIME] [--until TIME] [--shape] [--team T]",
		"status":            "teamchat status [<event-id>] [--all-open] [--team T]",
		"permalink":         "teamchat permalink <event-id> [--team T]",
		"dropped":           "teamchat dropped [--since S] [--redeliver ID] [--team T]",
		"work":              "teamchat work add|update|done|list [W<n>...] [--what TEXT] [--owner SEAT] [--waits-on TEXT] [--next-check TIME] [--link URL...] [--status S] [--team T]",
		"version":           "teamchat version",
		"help":              "teamchat help [<verb>|exit-codes]",
		"run":               "teamchat run --claude|--plain --kind ccy|lxc|host|other [--key K] [--desired DIR] [--seat T/S...] [--state DIR] [--resume-recorded] [--kit DIR] [--extra-settings FILE] -- CMD",
		"seat set-aside":    "teamchat seat set-aside --team T [--state DIR]",
		"seat place-issued": "teamchat seat place-issued --checkout DIR",
		"seat disconnected": "teamchat seat disconnected --bundle DIR --since MS --seed ID",
		"guest check":       "teamchat guest check --user U --team T",
		"guest membership":  "teamchat guest membership --user U --key K",
		"guest find-claude": "teamchat guest find-claude --user U",
		"guest remove":      "teamchat guest remove --user U --key K|--checkout DIR --team T [--role R] [--newest] [--oldest]",
		"hook":              "teamchat hook session-start|user-prompt-submit|stop|session-end",
	} {
		v, ok := lookup(name)
		if !ok {
			t.Fatalf("no verb %s", name)
		}
		if got := Usage(v); got != want {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, want)
		}
	}
}

func TestEveryVerbSaysWhatItDoes(t *testing.T) {
	for _, v := range Verbs() {
		if v.Does == "" || strings.HasSuffix(v.Does, ".") {
			t.Errorf("%s: %q", v.Name, v.Does)
		}
	}
}

// help ask-human says the questions room renders markdown, so a question is not sent as one
// plain wall of text (Plan 00265 R33).
func TestHelpAskHumanSaysMarkdownRenders(t *testing.T) {
	v, ok := lookup(verbAsk)
	if !ok {
		t.Fatal("no ask-human")
	}
	if got := helpVerb(v); !strings.Contains(got, "renders markdown") {
		t.Errorf("help ask-human does not say the room renders markdown: %q", got)
	}
}

func TestVerbsIsACopy(t *testing.T) {
	v := Verbs()
	v[0].Flags[0].Name = "changed"
	if Verbs()[0].Flags[0].Name == "changed" {
		t.Error("the table changed through its copy")
	}
}

// The hook events the parser takes are those the kit's hooks.json names.
func TestHookEventsAreTheKits(t *testing.T) {
	args := make([]string, 0, len(kit.Hooks))
	for _, h := range kit.Hooks {
		args = append(args, h.Arg)
	}
	if !slices.Equal(args, HookEvents) {
		t.Errorf("kit %q, cli %q", args, HookEvents)
	}
}
