// Package bus is the v1 bus (stays-v1): it stays, so it may import kit and teamchat.
package bus

import (
	"fix/internal/kitleaf"
	"fix/internal/teamchat/clock"
)

// Name uses them.
func Name() int { return kitleaf.Name() + clock.Now() }
