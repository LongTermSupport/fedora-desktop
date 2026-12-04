// Command tool is ccy importing down the order: clean, but for a teamchat package that is not
// teamchat's published API.
package main

import (
	"fmt"

	"fix/internal/ccytool"
	"fix/internal/kitleaf"
	"fix/internal/teamchat/member" // want `cmd/tool \(ccy\) imports internal/teamchat/member, which is not teamchat's published API \(project_repo_boundary\)`
)

func main() { fmt.Println(ccytool.Name() + kitleaf.Name() + member.Name()) }
