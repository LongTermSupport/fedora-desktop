// Package lxcunit is an LXC seat's session unit as another repository's code judges it: the
// values a unit is rendered from, the render, and the path of the seat document the unit is held
// to. They are the unit package's own (internal/host/lxc/unit) and the one place v1's name for the
// document is kept (internal/v1names), read through here so a consumer holds one definition and
// no copy.
//
// This package is teamchat's published API (fedora-desktop Plan 00270 Task 3.1): a change to its
// exported names is a change to teamchat's API, made with its callers.
package lxcunit

import (
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host/lxc/unit"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/v1names"
)

// Session is a seat's session unit values: the user, group and home the host read, and the
// seat's declared team, checkout and seat number.
type Session = unit.Session

// Render is the unit text with the values filled in. A value outside its grammar is refused by
// name.
func Render(s Session) ([]byte, error) { return unit.Render(s) }

// SeatDoc is the LXC seat document, from the root of the consumer's repository.
const SeatDoc = v1names.LXCSeatDoc
