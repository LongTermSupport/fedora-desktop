// Package installplay is inside teamchat's tree and stays (its own, longer row): it may import
// teamchat and ccy.
package installplay

import (
	"fix/internal/ccytool"
	"fix/internal/teamchat/clock"
)

// Name uses both.
func Name() int { return clock.Now() + ccytool.Name() }
