// Package conversation is the defect: a seat record's transcript looked for under ccy's directory
// whatever launcher ran the seat, so a host cc seat's conversation was never found (issue #448).
package conversation

import "fix/internal/teamchat/transcript"

const kindCcy = "ccy"

// seatRan is SeatRan as it was.
func seatRan(checkout string) (string, error) {
	return transcript.Dir(kindCcy, checkout, "") // want `a transcript directory named for one launcher`
}

// transcriptOf is TranscriptOf as it was, the literal spelt out.
func transcriptOf(checkout string) (string, error) {
	return transcript.Dir("ccy", checkout, "") // want `a transcript directory named for one launcher`
}

// hostOnly names the other launcher, which is the same defect for a ccy seat.
func hostOnly(checkout, home string) (string, error) {
	return transcript.Dir(("cc"), checkout, home) // want `a transcript directory named for one launcher`
}
