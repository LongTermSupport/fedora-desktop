// Command tool is ccy importing down the order: clean.
package main

import (
	"fmt"

	"fix/internal/ccytool"
	"fix/internal/kitleaf"
	"fix/internal/teamchat/member"
)

func main() { fmt.Println(ccytool.Name() + kitleaf.Name() + member.Name()) }
