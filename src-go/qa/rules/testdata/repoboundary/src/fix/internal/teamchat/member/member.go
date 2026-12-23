// Package member is teamchat importing down the order (clean) and up it by every spelling.
package member

import (
	cc "fix/internal/ccytool" // want `internal/teamchat/member \(teamchat\) imports internal/ccytool \(ccy\), against the repository order`
	_ "fix/internal/desktop"  // want `internal/teamchat/member \(teamchat\) imports internal/desktop \(stays\), against the repository order`
	"fix/internal/kitleaf"
	"fix/internal/teamchat/clock"
	"fix/internal/teamchat/installplay" // want `internal/teamchat/member \(teamchat\) imports internal/teamchat/installplay \(stays\), against the repository order`
)

// Name uses them.
func Name() int { return cc.Name() + kitleaf.Name() + clock.Now() + installplay.Name() }
