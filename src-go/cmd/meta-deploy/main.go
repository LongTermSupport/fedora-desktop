// Command meta-deploy runs the queued entries of CLAUDE/Plan/meta-deploy.list. The bash
// wrapper CLAUDE/Plan/meta-deploy.bash builds it and hands it the queue's folder in
// META_DEPLOY_PLAN_ROOT.
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/metadeploy"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func main() {
	os.Exit(int(run(os.Getenv, os.Args[1:], os.Stdout, os.Stderr)))
}

// run answers --help before it reads the environment, so the usage needs no queue folder.
func run(getenv func(string) string, args []string, stdout, stderr io.Writer) term.ExitCode {
	if term.AsksHelp(args) {
		return metadeploy.Help(stdout)
	}
	root := getenv("META_DEPLOY_PLAN_ROOT")
	if root == "" {
		if _, err := fmt.Fprintln(stderr, "[FATAL] META_DEPLOY_PLAN_ROOT is not set: run CLAUDE/Plan/meta-deploy.bash, which names the folder the queue sits in"); err != nil {
			return term.ExitFailure
		}
		return term.ExitUsage
	}
	env := metadeploy.NewEnv(root)
	env.Stdout, env.Stderr = stdout, stderr
	return metadeploy.App{Env: env}.Run(context.Background(), args)
}
