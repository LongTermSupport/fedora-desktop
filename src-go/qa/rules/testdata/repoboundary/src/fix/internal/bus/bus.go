// Package bus is the v1 bus (stays-v1): it stays, so it may import kit and teamchat.
package bus

import (
	"fix/internal/ccyleaf" // want `internal/bus \(stays-v1\) imports internal/ccyleaf, which is not ccy's published API \(project_repo_boundary\)`
	"fix/internal/kitleaf"
	"fix/internal/teamchat/clock"
)

// Name uses them.
func Name() int { return kitleaf.Name() + clock.Now() + ccyleaf.Name() }
