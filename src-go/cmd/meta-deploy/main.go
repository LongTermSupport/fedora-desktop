// Command meta-deploy runs the queued entries of CLAUDE/Plan/meta-deploy.list. The bash
// wrapper CLAUDE/Plan/meta-deploy.bash builds it and hands it the queue's folder in
// META_DEPLOY_PLAN_ROOT.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/metadeploy"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func main() {
	os.Exit(int(run(os.Getenv, os.Args[1:])))
}

func run(getenv func(string) string, args []string) term.ExitCode {
	root := getenv("META_DEPLOY_PLAN_ROOT")
	if root == "" {
		if _, err := fmt.Fprintln(os.Stderr, "[FATAL] META_DEPLOY_PLAN_ROOT is not set: run CLAUDE/Plan/meta-deploy.bash, which names the folder the queue sits in"); err != nil {
			return term.ExitFailure
		}
		return term.ExitUsage
	}
	return metadeploy.App{Env: metadeploy.NewEnv(root)}.Run(context.Background(), args)
}
