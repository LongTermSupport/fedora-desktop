// Command reportdriver runs the project rules that report and do not block (rules.Reporting).
// scripts/qa-go-qa.bash runs it after the blocking run:
//
//	reportdriver --over <checkout>
//
// That runs go vet over both modules with this same program as its tool, prints a REPORT line per
// finding and exits 0, or 2 when the rules did not run. With go vet's own arguments it is that tool.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/tools/go/analysis/unitchecker"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/rules"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--over" {
		os.Exit(over(os.Args[2]))
	}
	unitchecker.Main(rules.Reporting()...)
}

func over(root string) int {
	if cmdmain.RefuseClosedStdout() {
		return exitCannotRun
	}
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: reportdriver cannot name itself: %v\n", err)
		return exitCannotRun
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return reportOver(ctx, proc.OS{}, self, root, os.Stdout, os.Stderr)
}
