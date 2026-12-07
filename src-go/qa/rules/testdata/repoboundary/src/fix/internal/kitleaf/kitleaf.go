// Package kitleaf is a kit leaf importing teamchat's clock: the defect (internal/stdinread and
// internal/leakcheck did, Plan 00270).
package kitleaf

import "fix/internal/teamchat/clock" // want `internal/kitleaf \(kit\) imports internal/teamchat/clock \(teamchat\), against the repository order kit <- teamchat <- ccy <- stays \(project_repo_boundary\)`

// Name is the leaf's.
func Name() int { return clock.Now() }
