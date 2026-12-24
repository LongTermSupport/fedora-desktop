// Command reportdriver is the go vet tool that runs the project rules that report and do not block
// (rules.Reporting). scripts/qa-go-qa.bash runs it over both modules after the blocking run and
// prints what it finds.
package main

import (
	"golang.org/x/tools/go/analysis/unitchecker"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/rules"
)

func main() {
	unitchecker.Main(rules.Reporting()...)
}
