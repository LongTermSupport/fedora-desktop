// Command qa-unsigned-commits fails a CI run of a ci/ branch that holds a commit with no
// signature (rule unsigned-commit-at-push), for pushes made from a clone with no pre-push hook.
// .github/workflows/qa.yml's base job runs it through scripts/qa-unsigned-commits.bash over the
// range from the diff base to the pushed commit. It is a QA tool, not deployed anywhere.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/unsigned"
)

// 0 every commit of the range is signed, 1 one is not, 2 the range could not be judged.
const (
	exitOK        = 0
	exitRefused   = 1
	exitCannotRun = 2
)

const usage = `usage: qa-unsigned-commits --head COMMIT --base COMMIT

Fails (rule ` + unsigned.RuleID + `) when a commit reachable from COMMIT and not from the base has no
signature: F44's repository rule refuses it at the push to F44, after a full CI run. The base is
the tip of the protected line the branch is built on. Exit codes: 0 all signed, 1 unsigned
commits (named, with how to sign them), 2 the range could not be judged.
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return exitCannotRun
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: qa-unsigned-commits: working directory: %v\n", err)
		return exitCannotRun
	}
	return runIn(args, os.Stdout, os.Stderr, cwd)
}

func runIn(args []string, stdout, stderr io.Writer, cwd string) int {
	out, errOut := emit.New(stdout), emit.New(stderr)
	return emit.Finish(out, errOut, judge(args, out, errOut, cwd), exitCannotRun)
}

func judge(args []string, out, errOut *emit.Emitter, cwd string) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		out.Block(usage)
		return exitOK
	}
	head, base, ok := parse(args)
	if !ok {
		errOut.Line("ERROR: qa-unsigned-commits: expected --head COMMIT --base COMMIT")
		errOut.Block(usage)
		return exitCannotRun
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	found, err := unsigned.Find(ctx, proc.OS{}, cwd, head, []string{base})
	if err != nil {
		errOut.Line("ERROR: qa-unsigned-commits: " + err.Error())
		return exitCannotRun
	}
	if len(found) == 0 {
		out.Line("✓ qa-unsigned-commits: every commit from " + base + " to " + head + " is signed")
		return exitOK
	}
	for _, l := range unsigned.Lines(found, base) {
		errOut.Line(l)
	}
	return exitRefused
}

// parse reads exactly --head VALUE and --base VALUE, in either order.
func parse(args []string) (head, base string, ok bool) {
	if len(args) != 4 {
		return "", "", false
	}
	for i := 0; i < 4; i += 2 {
		switch args[i] {
		case "--head":
			head = args[i+1]
		case "--base":
			base = args[i+1]
		default:
			return "", "", false
		}
	}
	return head, base, head != "" && base != "" && head[0] != '-' && base[0] != '-'
}
