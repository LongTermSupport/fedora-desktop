// Package desktop stays: it may import every group, the v1 bus included.
package desktop

import (
	"fix/internal/bus"
	"fix/internal/ccytool"
	"fix/internal/teamchat/clock"
)

// Name uses them.
func Name() int { return bus.Name() + ccytool.Name() + clock.Now() }
