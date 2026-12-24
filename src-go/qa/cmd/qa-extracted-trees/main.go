// Command qa-extracted-trees is the freeze gate for trees moved out of this repository (Plan
// 00270 Task 2.1): a change under a tree listed in src-go/extracted-trees.tsv fails, naming the
// repository the tree now lives in. It is a QA tool, not deployed anywhere;
// scripts/qa-extracted-trees.bash builds and runs it.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/extractedtrees"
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
		return int(extractedtrees.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(extractedtrees.ExitCannotRun)
	}
	return int(extractedtrees.Main(args, newEnv(os.Stdout, os.Stderr, cwd)))
}

// newEnv is the command's view of the machine: the real file system and git.
func newEnv(stdout, stderr io.Writer, cwd string) extractedtrees.Env {
	return extractedtrees.Env{
		Stdout:   stdout,
		Stderr:   stderr,
		Cwd:      cwd,
		Resolve:  filepath.EvalSymlinks,
		Getenv:   os.Getenv,
		ReadFile: os.ReadFile,
		Git: func(ctx context.Context, root string, args ...string) (string, error) {
			return gitWith(ctx, root, nil, args...)
		},
	}
}

// gitTimeout bounds each git question.
const gitTimeout = 60 * time.Second

// gitWith runs git in root and returns its stdout; any exit but 0 is an error naming stderr.
func gitWith(ctx context.Context, root string, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	tree, err := gittree.Open(ctx, proc.OS{}, filepath.EvalSymlinks, root)
	if err != nil {
		return "", err
	}
	c := tree.Cmd(args...)
	c.Env = env
	res, err := judgedrun.Run(ctx, proc.OS{}, c)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	if res.Code != 0 {
		return "", fmt.Errorf("git %s exited %d: %s", strings.Join(args, " "), res.Code, strings.TrimSpace(res.Stderr))
	}
	return res.Stdout, nil
}
