// Package known has a known edge, excused by its ratchet row, and one that is not.
package known

import (
	"fix/internal/ccytool" // want `internal/known \(kit\) imports internal/ccytool \(ccy\), against the repository order`
	"fix/internal/teamchat/clock"
)

// Name uses both.
func Name() int { return clock.Now() + ccytool.Name() }
