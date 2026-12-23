// Package installplay is inside teamchat's tree and stays (its own, longer row): it may import
// teamchat's published API and ccy's, and no more.
package installplay

import (
	"fix/internal/ccytool" // want `internal/teamchat/installplay \(stays\) imports internal/ccytool, which is not ccy's published API \(project_repo_boundary\)`
	"fix/internal/teamchat/clock"
)

// Name uses both.
func Name() int { return clock.Now() + ccytool.Name() }
