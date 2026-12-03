// Package admin is `teamchat-admin`, the host program of the agent-team bus v2 (Plan 00209,
// DESIGN-v2-C-host.md 3.3; the slice spec is SPEC-n2a.md, CA1-CA7 and CC1-CC6): its verb table,
// the caller class each verb belongs to, C 3.3's one exit-code table, and the boundary of the
// `teamchat-ctl` child (the typed start, the request and answer on the pipe, and the child's
// check of how it was started). The verbs themselves are built slice by slice; one the table
// names that this build lacks says so and fails.
package admin

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/stdinread"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// C 3.3's exit codes beyond term's.
const (
	ExitUnreachable term.ExitCode = 69
	ExitRefused     term.ExitCode = 70
	ExitBusy        term.ExitCode = 75
	ExitClass       term.ExitCode = 77
	ExitConfig      term.ExitCode = 78
)

// Env is one run: the arguments after the program name, the streams, the process, the
// source digest baked into the binary, and the seams the verbs reach: Sys, or when it is nil
// what Wire builds at the first verb that needs it (WR1; both nil while unwired). IsTerminal
// says whether a stream is a terminal (nil: term.FileIsTerminal); a member verb's issued
// credential is shown on one through term.SecretScreen, and the Enter that clears it is read
// from Stdin. Clock times the wait for stdin (the real clock when nil): a verb's input is given
// up on once nothing has arrived for stdinread.PipedGiveUp, and so is a piped Enter (issue 260).
type Env struct {
	Args           []string
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Proc           Process
	Digest         string
	Sys            *System
	Wire           func() (*System, error)
	IsTerminal     func(any) bool
	Clock          stdinread.Clock
}

// isTerminal is IsTerminal, or term.FileIsTerminal when it is nil.
func (e Env) isTerminal(v any) bool {
	if e.IsTerminal == nil {
		return term.FileIsTerminal(v)
	}
	return e.IsTerminal(v)
}

// readStdin is the verb prog's input on stdin, at most limit bytes and one more (so an input
// over the cap is seen as one), refused when nothing has arrived within stdinread.PipedGiveUp.
func (e Env) readStdin(prog string, limit int64) ([]byte, error) {
	return stdinread.Read(e.Stdin, stdinread.Options{
		Prog: "teamchat-admin " + prog, Err: e.Stderr, Limit: limit + 1, GiveUpAfter: stdinread.PipedGiveUp,
		Clock: e.Clock, IsTerminal: e.IsTerminal,
	})
}

// Run is `teamchat-admin`: it finds the verb, decides the caller class, refuses the wrong one
// (CA3), and runs the verb. Asking for help (term.AsksHelp) answers first, before the class is
// decided or anything is read.
func Run(ctx context.Context, e Env) term.ExitCode {
	v, rest, ok := lookup(e.Args)
	if term.AsksHelp(e.Args) {
		if !ok {
			return answer(e, usageText())
		}
		return answer(e, v.usage())
	}
	if !ok {
		return usage(e.Stderr)
	}
	class, err := classOf(e.Proc)
	if err != nil {
		return fail(e.Stderr, ExitConfig, err.Error())
	}
	if v.class != ClassAny && v.class != class {
		return fail(e.Stderr, ExitClass, v.name+" must be run by "+v.class.String())
	}
	// SG1 and SG2 judge root's verbs only: no other class can read root's records, and none of
	// its verbs changes a team's state.
	if v.class == ClassRoot {
		if err := carryGate(e, v.name, rest); err != nil {
			return failWith(e, err)
		}
	}
	if v.run == nil {
		return fail(e.Stderr, term.ExitFailure, v.name+" is not built yet")
	}
	return v.run(ctx, e, rest)
}

// fail says what went wrong on stderr and returns code. A stderr that cannot be written to
// leaves nothing else to report on, so the code stands.
func fail(stderr io.Writer, code term.ExitCode, message string) term.ExitCode {
	if _, err := fmt.Fprintf(stderr, "%s: %s\n", paths.AdminBinary, message); err != nil {
		return code
	}
	return code
}

// answer writes the payload to stdout; one that cannot be written is a failure (CA7).
func answer(e Env, payload string) term.ExitCode {
	if _, err := io.WriteString(e.Stdout, payload); err != nil {
		return fail(e.Stderr, term.ExitFailure, "cannot write the answer: "+err.Error())
	}
	return term.ExitOK
}

func usage(stderr io.Writer) term.ExitCode {
	return fail(stderr, term.ExitUsage, strings.TrimSuffix(usageText(), "\n"))
}

// usageText is every verb, by the class that runs it: --help's answer, and a refusal's text.
func usageText() string {
	var b strings.Builder
	b.WriteString("usage: " + paths.AdminBinary + " <verb> [flags]\n")
	for _, class := range []Class{ClassRoot, ClassCtl, ClassOther, ClassAny} {
		b.WriteString("verbs run by " + class.String() + ":\n")
		for _, v := range verbTable {
			if v.class == class {
				b.WriteString("  " + v.name + "\n")
			}
		}
	}
	b.WriteString(paths.AdminBinary + " <verb> --help shows one verb's usage.\n")
	return b.String()
}

// version prints the source digest the build carries (CA6).
func version(_ context.Context, e Env, args []string) term.ExitCode {
	if len(args) > 0 {
		return fail(e.Stderr, term.ExitUsage, "version takes no arguments")
	}
	d, err := paths.ParseDigest(e.Digest)
	if err != nil {
		return fail(e.Stderr, term.ExitFailure, "this build carries no valid source digest")
	}
	return answer(e, d.String()+"\n")
}

// verb is one row of C 3.3's table; run is nil while this build lacks it.
type verb struct {
	name  string
	class Class
	run   func(ctx context.Context, e Env, args []string) term.ExitCode
	help  func() string
}

// helps are the verbs with their own --help text; every other verb's names it and its class.
var helps = map[string]func() string{
	"team rotate-ca": rotateHelp,
	"restore-drill":  func() string { return drillHelp },
}

// usage is the verb's --help answer.
func (v verb) usage() string {
	if v.help != nil {
		return v.help()
	}
	return "usage: " + paths.AdminBinary + " " + v.name + " [flags]\n" +
		"Run by " + v.class.String() + ". " + paths.AdminBinary + " --help lists every verb.\n"
}

// verbTable is C 3.3's verbs (CA1).
var verbTable = buildTable()

func buildTable() []verb {
	var table []verb
	runs := rootRuns()
	group := func(class Class, head string, words ...string) {
		if len(words) == 0 {
			table = append(table, verb{name: head, class: class, run: runs[head], help: helps[head]})
		}
		for _, w := range words {
			name := head + " " + w
			table = append(table, verb{name: name, class: class, run: runs[name], help: helps[name]})
		}
	}
	group(ClassRoot, "team", "apply", "approve", "remove", "rotate-ca", "seal", "export", "import", "carry-check", "traffic")
	group(ClassRoot, "member", "add", "return", "park", "retire", "reissue", "set", "serve", "list")
	group(ClassRoot, "role", "apply")
	group(ClassRoot, "human", "password", "devices", "logout", "lock", "unlock")
	group(ClassRoot, "redact")
	group(ClassRoot, "backup")
	group(ClassRoot, "backups")
	group(ClassRoot, "restore")
	group(ClassRoot, "restore-drill")
	group(ClassRoot, "health")
	group(ClassRoot, "lxc", "apply", "restart", "start", "stop", "reconcile", "record-running", "boot", "record-started")
	group(ClassRoot, "check")
	group(ClassRoot, "migrate", "preflight", "stage", "fence", "fence-status", "capture", "carry", "commit",
		"accept", "archive", "archive-check", "unfence", "rollback", "export", "export-verify")
	group(ClassRoot, "footprint")
	table = append(table, verb{name: "ctl-child", class: ClassCtl, run: ctlChild})
	group(ClassOther, "declare", "check")
	group(ClassOther, "element", "check", "apply")
	group(ClassOther, "status")
	group(ClassAny, "units", "list", "print")
	return append(table, verb{name: "version", class: ClassAny, run: version})
}

// HelpVerbs is every verb's words, from verbTable: the command lines the help detector
// (internal/helpcheck) runs with --help.
func HelpVerbs() [][]string {
	out := make([][]string, len(verbTable))
	for i, v := range verbTable {
		out[i] = strings.Fields(v.name)
	}
	return out
}

// lookup is the verb args name, two words before one (CA1), and the arguments after it.
func lookup(args []string) (verb, []string, bool) {
	for _, n := range []int{2, 1} {
		if len(args) < n {
			continue
		}
		name := strings.Join(args[:n], " ")
		if i := slices.IndexFunc(verbTable, func(v verb) bool { return v.name == name }); i >= 0 {
			return verbTable[i], args[n:], true
		}
	}
	return verb{}, nil, false
}
