// Package ccytool is ccy: it imports kit and teamchat (clean) and the v1 bus (flagged).
package ccytool

import (
	"fix/internal/bus" // want `internal/ccytool \(ccy\) imports internal/bus, a v1 bus package \(stays-v1\), which never leaves fedora-desktop \(project_repo_boundary\)`
	"fix/internal/kitleaf"
	"fix/internal/teamchat/clock"
)

// Name uses them.
func Name() int { return kitleaf.Name() + clock.Now() + bus.Name() }
