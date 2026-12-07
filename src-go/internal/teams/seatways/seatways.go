// Package seatways is what a refusal of a launch with a teamchat team prints for the seats of
// this checkout: every seat in words (seatchoice.Row), then the command for each way on. It is
// ccy's half of the seat choice: it names the tmux attach line (tmuxccy.AttachLine), which
// teamchat's own seatchoice package must not know.
package seatways

import (
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/shellword"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tmuxccy"
)

// WaysOn are the lines a refusal prints for team in checkout (as shown to a person): the seats
// of kind in words (Row, at nowMS), then the command for each way on, through the launcher of
// kind and by team: the launch finds the seat, and asks when there is a choice. A seat held by a
// session not running (Stopped, by bootMS) is restored, with no tmux session to attach.
func WaysOn(kind, team, checkout string, seats []seatchoice.Seat, nowMS, bootMS int64) []string {
	launcher := seatchoice.Launcher(kind)
	ordered := seatchoice.Order(seats)
	var lines []string
	if len(ordered) == 0 {
		lines = append(lines, "  This checkout ("+checkout+") has no "+kind+" seat of "+team+".")
	} else {
		lines = append(lines, "  Seats of "+team+" in this checkout ("+checkout+"):")
		for _, s := range ordered {
			lines = append(lines, "    "+seatchoice.Row(s, team, nowMS, bootMS))
		}
	}
	lines = append(lines, "  Ways on:")
	anyFree := false
	for _, s := range ordered {
		if !s.Held() {
			anyFree = true
			continue
		}
		if s.Stopped(nowMS, bootMS) {
			lines = append(lines, "    restore session "+s.HeldBy+", which holds a seat and is not running: cd "+term.HomeWord(checkout)+
				" && ccy-sessions restore "+shellword.Quote(s.HeldBy))
			continue
		}
		wait := ""
		if s.Starting(nowMS, bootMS) {
			wait = "session " + s.HeldBy + " is starting up: do not start another copy of its seat; once it is up, "
		}
		lines = append(lines, "    "+wait+"re-attach session "+s.HeldBy+", which holds a seat: it runs in tmux session "+s.HeldBy+
			"; attach it with: "+tmuxccy.AttachLine(s.HeldBy)+", or from the checkout (cd "+term.HomeWord(checkout)+") run ccy-sessions and choose "+
			s.HeldBy+" (attach it, or take it over from another terminal); not running: cd "+term.HomeWord(checkout)+" && ccy-sessions restore "+
			shellword.Quote(s.HeldBy))
	}
	if anyFree {
		lines = append(lines, "    take a free seat: run "+launcher+" --teams "+team+" at a terminal, which asks which when there is a choice")
	}
	return append(lines, "    a new seat: "+seatchoice.AddCommand(team, kind)+", then "+launcher+" --teams "+team)
}
