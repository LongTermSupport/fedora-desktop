package metadeploy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/hostvars"
	"github.com/LongTermSupport/lts-agentic-go-kit/shellword"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"go.yaml.in/yaml/v3"
)

// Env is everything a run touches outside its own memory. PlanRoot is the directory holding
// meta-deploy.list (CLAUDE/Plan of the checkout); the checkout's root is the nearest parent
// with an ansible.cfg, the walk bounded at the first .git.
type Env struct {
	Runner   execx.Runner
	Stdout   io.Writer
	Stderr   io.Writer
	Now      func() time.Time
	PlanRoot string
	// Sudo is the run's one sudo password question (issue #707).
	Sudo SudoAsker
}

// NewEnv is the production environment for a run whose queue sits in planRoot.
func NewEnv(planRoot string) Env {
	r := execx.OS{}
	return Env{Runner: r, Stdout: os.Stdout, Stderr: os.Stderr, Now: time.Now, PlanRoot: planRoot, Sudo: NewTTYAsker(r)}
}

// App is one meta-deploy invocation.
type App struct {
	Env Env
}

type options struct {
	list bool
	only []string
}

const onlyNeedsName = "--only needs an entry name: its path, or its whole line as written in meta-deploy.list, quoted"

func parseArgs(args []string) (options, error) {
	var o options
	afterOnly := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		wasAfterOnly := afterOnly
		afterOnly = false
		switch {
		case a == "--list":
			o.list = true
		case a == "--only":
			if i+1 >= len(args) || args[i+1] == "" {
				return o, errors.New(onlyNeedsName)
			}
			i++
			o.only = append(o.only, args[i])
			afterOnly = true
		case strings.HasPrefix(a, "--only="):
			name := strings.TrimPrefix(a, "--only=")
			if name == "" {
				return o, errors.New(onlyNeedsName)
			}
			o.only = append(o.only, name)
			afterOnly = true
		case wasAfterOnly:
			// The shell split an unquoted entry line into words.
			return o, fmt.Errorf("unknown argument: %s. An entry's line with arguments goes in quotes after --only: --only %s", a, shellword.Quote(o.only[len(o.only)-1]+" "+a+" ..."))
		default:
			return o, fmt.Errorf("unknown argument: %s", a)
		}
	}
	return o, nil
}

const usage = `meta-deploy: run the queued entries of CLAUDE/Plan/meta-deploy.list, in order.

  meta-deploy.bash                  run every entry
  meta-deploy.bash --list           show what would run, change nothing
  meta-deploy.bash --only <entry>   run just the named entry (repeatable); the rest stay queued.
                                    The name is the entry's path, or its whole line as listed,
                                    quoted (--only 'playbooks/x.yml --tags y'). The path alone is
                                    refused when two entries share it, unless one entry's whole
                                    line is that bare path, which then runs. --list shows the
                                    line to pass.

The list is written by hand and validated whole before anything runs. HOST ONLY: every plan
script refuses to run in the CCY container.
`

// Help prints the usage on stdout. It needs no queue folder, so a caller answers --help with it
// before it reads its environment.
func Help(stdout io.Writer) term.ExitCode {
	var p term.Printer
	p.Print(stdout, usage)
	return finish(&p)
}

// Run is the whole command; it returns the exit code.
func (a App) Run(ctx context.Context, args []string) term.ExitCode {
	env := a.Env
	if term.AsksHelp(args) {
		return Help(env.Stdout)
	}
	var diag term.Printer
	opts, err := parseArgs(args)
	if err != nil {
		diag.Print(env.Stderr, fmt.Sprintf("[FATAL] %s\n", err))
		return term.ExitUsage
	}
	repoRoot, err := findRepoRoot(env.PlanRoot)
	if err != nil {
		diag.Print(env.Stderr, fmt.Sprintf("[FATAL] %s\n", err))
		return term.ExitFailure
	}
	listFile := filepath.Join(env.PlanRoot, "meta-deploy.list")
	entries, err := ReadList(listFile, env.PlanRoot, repoRoot)
	if err != nil {
		diag.Print(env.Stderr, fmt.Sprintf("[FATAL] %s\n", err))
		return term.ExitFailure
	}
	if len(opts.only) == 0 && len(entries) == 0 {
		var p term.Printer
		p.Print(env.Stdout, fmt.Sprintf("The queue is empty (%s). Nothing to run.\n", listFile))
		return finish(&p)
	}
	entries, err = Select(entries, opts.only)
	if err != nil {
		diag.Print(env.Stderr, fmt.Sprintf("[FATAL] %s\n", err))
		return term.ExitUsage
	}
	// A run never takes an unreadable host_vars for "not on this host". --list runs nothing, so it
	// still validates the list where there is no host_vars (the CCY container's checkout, CI's)
	// and says why a run would refuse.
	here, hostVarsErr := guardsHere(repoRoot, entries)
	if hostVarsErr != nil && !opts.list {
		diag.Print(env.Stderr, fmt.Sprintf("[FATAL] %s. Nothing ran\n", hostVarsErr))
		return term.ExitFailure
	}
	b := &batch{env: env, repoRoot: repoRoot, here: here}
	b.say(entryCount(len(entries)) + ":\n")
	for _, e := range entries {
		b.say(listLine(e, here, hostVarsErr == nil) + "\n")
	}
	b.say("\n")
	if opts.list {
		b.say("--list changed nothing.\n")
		if hostVarsErr != nil {
			diag.Print(env.Stderr, fmt.Sprintf("[NOTE] %s: --list cannot tell which guarded entries run here, and a run would refuse\n", hostVarsErr))
			if diag.Err() != nil {
				return term.ExitFailure
			}
		}
		return finish(&b.out)
	}
	if err := b.getSudo(ctx, entries); err != nil {
		diag.Print(env.Stderr, fmt.Sprintf("[FATAL] %s. Nothing ran\n", err))
		return term.ExitFailure
	}
	return b.run(ctx, entries)
}

// listLine is an entry as the run's listing shows it: its file and words, its guard with whether
// this host runs it (judged is false when the host_vars could not be read), and the --only line
// that names it alone.
func listLine(e Entry, here map[string]bool, judged bool) string {
	line := fmt.Sprintf("  %s %s", filepath.Base(e.Path), strings.Join(e.Words, " "))
	if e.Guard != "" {
		where := "runs here"
		switch {
		case !judged:
			where = "cannot tell here"
		case !here[e.Guard]:
			where = "not on this host"
		}
		line += fmt.Sprintf("  (%s%s: %s)", guardPrefix, e.Guard, where)
	}
	if e.Name != filepath.Base(e.Path) || len(e.Words) > 0 || e.Guard != "" {
		// The whole line as written in the list names this entry alone, even where another
		// entry shares its path; the file's own name does not.
		line += fmt.Sprintf("  (--only %s)", shellword.Quote(e.Line))
	}
	return line
}

// guardsHere is, for each guard key the selected entries name, whether the checkout's host_vars
// holds it as a top-level key (M10). The file is read only when an entry carries a guard; one that
// cannot be read or parsed is an error, never "not on this host".
func guardsHere(repoRoot string, entries []Entry) (map[string]bool, error) {
	var keys []string
	for _, e := range entries {
		if e.Guard != "" && !slices.Contains(keys, guardPrefix+e.Guard) {
			keys = append(keys, guardPrefix+e.Guard)
		}
	}
	here := map[string]bool{}
	if len(keys) == 0 {
		return here, nil
	}
	path := filepath.Join(repoRoot, hostVarsFile)
	top, err := readHostVars(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the host_vars %s, which %s needs: %w", path, strings.Join(keys, ", "), err)
	}
	for _, e := range entries {
		if e.Guard != "" {
			here[e.Guard] = hostvars.TopValue(top, e.Guard) != nil
		}
	}
	return here, nil
}

// readHostVars is the top-level mapping of the host_vars file at path, which must be a regular
// file (a named pipe would block the read for ever) holding YAML with no key given twice.
func readHostVars(path string) (*yaml.Node, error) {
	info, found, err := lookAt(path)
	switch {
	case err != nil:
		return nil, err
	case !found:
		return nil, errors.New("there is no such file")
	case !info.Mode().IsRegular():
		return nil, errors.New("it is not a regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return hostvars.TopMapping(data)
}

// entryCount names n queue entries. An entry is a plan folder, a playbook, one plan script
// or changed-plays, so the count is of entries, never of plans.
func entryCount(n int) string {
	if n == 1 {
		return "1 entry"
	}
	return fmt.Sprintf("%d entries", n)
}

// finish is success, unless what the run printed could not be written.
func finish(p *term.Printer) term.ExitCode {
	if p.Err() != nil {
		return term.ExitFailure
	}
	return term.ExitOK
}

// findRepoRoot is the script-relative, filesystem-only walk from the plan folder up to the
// nearest ansible.cfg, bounded at the repository's own .git so another repository's marker is
// never taken for this one.
func findRepoRoot(planRoot string) (string, error) {
	dir := planRoot
	for {
		cfg, err := present(filepath.Join(dir, "ansible.cfg"))
		if err != nil {
			return "", err
		}
		if cfg {
			return dir, nil
		}
		git, err := present(filepath.Join(dir, ".git"))
		if err != nil {
			return "", err
		}
		if git {
			return "", fmt.Errorf("no ansible.cfg between %s and the repo root %s", planRoot, dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no ansible.cfg above %s", planRoot)
		}
		dir = parent
	}
}
