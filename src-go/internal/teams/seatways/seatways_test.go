package seatways

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seatchoice"
)

const team = "lts-v2"

const nowMS = int64(1_800_000_000_000)

const twoHours = int64(2 * 60 * 60 * 1000)

// bootMS is a boot well before any hold these tests make.
const bootMS = nowMS - 12*twoHours

func seats() []seatchoice.Seat {
	return []seatchoice.Seat{
		{Name: "10", Handle: "proj.10+site.podman"},
		{Name: "lead", Handle: "proj.lead+site.podman"},
		{Name: "2", Handle: "proj.2+site.podman", HeldBy: "ccy-proj", Live: true},
		{Name: "3", Handle: "proj.3+site.podman"},
	}
}

// S4: the ways on are every seat in words, then the plain launch by team, which asks, a held
// seat's re-attach, and a new seat; never a seat to type. A held seat names its session in plain
// words, the tmux session it runs in with the attach command, and the checkout to run
// ccy-sessions from (Plan 00266 Task B.6).
func TestWaysOnNameEverySeatAndTheCommandForEach(t *testing.T) {
	text := strings.Join(WaysOn(seatchoice.KindPodman, team, "~/proj", seats(), nowMS, bootMS), "\n")
	for _, want := range []string{
		"Seats of " + team + " in this checkout (~/proj):",
		"Running now in session ccy-proj",
		"take a free seat: run ccy --teams " + team + " at a terminal",
		"re-attach session ccy-proj, which holds a seat: it runs in tmux session ccy-proj",
		"attach it with: tmux -L ccy attach-session -t =ccy-proj",
		"or from the checkout (cd ~/proj) run ccy-sessions and choose ccy-proj",
		"not running: cd ~/proj && ccy-sessions restore ccy-proj",
		"a new seat: ccy-teams seats add " + team + ", then ccy --teams " + team,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the ways on lack %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "@"+team) || strings.Contains(text, "<seat>") {
		t.Errorf("the ways on name a seat to type:\n%s", text)
	}
	host := strings.Join(WaysOn(seatchoice.KindHost, team, "~/proj", seats(), nowMS, bootMS), "\n")
	if !strings.Contains(host, "run cc --teams "+team) || !strings.Contains(host, "a new seat: ccy-teams seats add "+team+" --host, then cc --teams "+team) {
		t.Errorf("a host launch's ways on do not name cc and a host seat's add:\n%s", host)
	}
}

// S10 (Plan 00266 Task B.7): a seat starting up is said so in its way on, so nobody starts a
// second copy of it or attaches a session that is not there yet.
func TestASeatStartingUpIsSaidSo(t *testing.T) {
	starting := seatchoice.Seat{Name: "2", Handle: "proj.2+site.podman", HeldBy: "ccy-proj", HeldSinceMS: nowMS - 30_000}
	text := strings.Join(WaysOn(seatchoice.KindPodman, team, "~/proj", []seatchoice.Seat{starting}, nowMS, bootMS), "\n")
	if !strings.Contains(text, "session ccy-proj is starting up: do not start another copy of its seat; once it is up, re-attach session ccy-proj") {
		t.Errorf("starting ways on:\n%s", text)
	}
}

// S11: a held seat whose keeper is not running and that is not starting is not running: its way
// on says to restore its session, and names no tmux session to attach, which is not there.
func TestAHeldSeatNotRunningIsToRestore(t *testing.T) {
	for name, s := range map[string]seatchoice.Seat{
		"older hold":       {Name: "2", HeldBy: "ccy-proj", HeldSinceMS: nowMS - seatchoice.StartingWindowMS - 1},
		"before this boot": {Name: "2", HeldBy: "ccy-proj", HeldSinceMS: nowMS - 60_000},
		"after now":        {Name: "2", HeldBy: "ccy-proj", HeldSinceMS: nowMS + 60_000},
		"no hold time":     {Name: "2", HeldBy: "ccy-proj"},
		"a day old":        {Name: "2", HeldBy: "ccy-proj", HeldSinceMS: bootMS - 1},
	} {
		boot := bootMS
		if name == "before this boot" {
			boot = nowMS - 30_000
		}
		text := strings.Join(WaysOn(seatchoice.KindPodman, team, "~/proj", []seatchoice.Seat{s}, nowMS, boot), "\n")
		if !strings.Contains(text, "restore session ccy-proj, which holds a seat and is not running: cd ~/proj && ccy-sessions restore ccy-proj") ||
			strings.Contains(text, "attach-session") || strings.Contains(text, "re-attach") {
			t.Errorf("%s: ways on:\n%s", name, text)
		}
	}
}

// S5: with no seat at all, the ways on still name the way to have one, of the launch's kind.
func TestWaysOnWithNoSeatNameTheWayToHaveOne(t *testing.T) {
	text := strings.Join(WaysOn(seatchoice.KindPodman, team, "~/proj", nil, nowMS, bootMS), "\n")
	if !strings.Contains(text, "has no podman seat of "+team) || !strings.Contains(text, seatchoice.AddCommand(team, seatchoice.KindPodman)) {
		t.Errorf("no seat:\n%s", text)
	}
}
