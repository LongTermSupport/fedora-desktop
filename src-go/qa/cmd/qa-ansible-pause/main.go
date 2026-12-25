// Command qa-ansible-pause is the rule pause-without-register: an ansible.builtin.pause task needs
// a register or a PAUSE-OK reason. It is a QA tool, not deployed anywhere;
// scripts/qa-ansible-pause.bash builds and runs it.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/ansiblepause"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/repofiles"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(ansiblepause.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(ansiblepause.ExitCannotRun)
	}
	env := ansiblepause.Env{
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Cwd:     cwd,
		Resolve: filepath.EvalSymlinks,
		Open:    os.DirFS,
		Yaml:    yaml,
	}
	return int(ansiblepause.Main(args, env))
}

// yaml is the shared discovery's YAML list (what git would publish, less the excluded trees) as
// paths relative to the root. The discovery bounds its own git processes.
func yaml(root string) ([]string, error) {
	rels, err := repofiles.List(proc.OS{}, root, "yaml")
	if err != nil {
		return nil, fmt.Errorf("discovery of YAML files failed: %w", err)
	}
	return rels, nil
}
