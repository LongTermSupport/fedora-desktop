// Package desktop stays: it may import every group, the v1 bus included, but of a group that
// leaves only the published API (Plan 00270: the rest of ccy and of teamchat is internal to its
// repository once split).
package desktop

import (
	"fix/internal/bus"
	"fix/internal/ccypub"
	"fix/internal/ccytool" // want `internal/desktop \(stays\) imports internal/ccytool, which is not ccy's published API \(project_repo_boundary\)`
	"fix/internal/teamchat/clock"
)

// Name uses them.
func Name() int { return bus.Name() + ccytool.Name() + ccypub.Name() + clock.Now() }
