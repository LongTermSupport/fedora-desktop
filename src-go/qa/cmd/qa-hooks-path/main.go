// Command qa-hooks-path is the detector for the git hooks running in a checkout (Plan 00265 R84):
// core.hooksPath names the checkout's scripts/git-hooks and each hook is executable. It is a QA
// tool, not deployed anywhere; scripts/qa-hooks-path.bash builds and runs it.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/hookspath"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/judgedrun"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(hookspath.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(hookspath.ExitCannotRun)
	}
	return int(hookspath.Main(args, newEnv(os.Stdout, os.Stderr, cwd)))
}

// newEnv is the command's view of the machine: the real file system and git's own answer.
func newEnv(stdout, stderr io.Writer, cwd string) hookspath.Env {
	return hookspath.Env{
		Stdout:    stdout,
		Stderr:    stderr,
		Cwd:       cwd,
		Resolve:   filepath.EvalSymlinks,
		Open:      os.DirFS,
		HooksPath: func(root string) (string, bool, error) { return hooksPathWith(root, nil) },
	}
}

// gitTimeout bounds the one git question.
const gitTimeout = 30 * time.Second

// hooksPathWith asks git for core.hooksPath at every level it reads, as a hook run would see it:
// exit 1 with no output is "not set", any other failure is an error.
func hooksPathWith(root string, env []string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	tree, err := gittree.Open(ctx, proc.OS{}, filepath.EvalSymlinks, root)
	if err != nil {
		return "", false, err
	}
	c := tree.Cmd("config", "--get", "core.hooksPath")
	c.Env = env
	res, err := judgedrun.Run(ctx, proc.OS{}, c)
	if err != nil {
		return "", false, fmt.Errorf("git config: %w", err)
	}
	switch {
	case res.Code == 0:
		return strings.TrimRight(res.Stdout, "\n"), true, nil
	case res.Code == 1 && strings.TrimSpace(res.Stdout+res.Stderr) == "":
		return "", false, nil
	default:
		return "", false, fmt.Errorf("git config exited %d: %s", res.Code, strings.TrimSpace(res.Stderr))
	}
}
