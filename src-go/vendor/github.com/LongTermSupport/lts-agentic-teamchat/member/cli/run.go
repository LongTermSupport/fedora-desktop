package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/versiontag"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Env is what a run of the binary is given: its arguments after the program name, its
// standard streams, the source digest the build set, its environment, and the verbs built
// outside this package. cmd/teamchat passes those in Verbs, so cli imports none of the
// packages that build them (the keeper imports cli for its launch line; n3c-D5). Clock times
// the notice and the bound of a read of Stdin (internal/stdinread); nil is the real clock.
type Env struct {
	Args   []string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Digest string
	Getenv func(string) string
	Verbs  map[string]RunFunc
	Clock  stdinread.Clock
	// IsTerminal tells a terminal Stdin from a pipe, so a verb asks a person only at one; nil is
	// never a terminal.
	IsTerminal func(any) bool
	// Version is the release tag the build set (v<major>.<minor>.<patch>); empty is a build with
	// no release tag, which `--version` names "devel".
	Version string
}

// RunFunc is one verb's body: the binary's Env and its parsed command line, to its exit.
type RunFunc func(Env, Invocation) term.ExitCode

// runs are the verbs this package builds.
var runs = map[string]RunFunc{
	verbVersion:     runVersion,
	verbHelp:        runHelp,
	verbGuestCheck:  runGuestCheck,
	verbFindClaude:  runFindClaude,
	verbPlaceBundle: runPlaceBundle,
	verbMembership:  runMembership,
	verbGuestRemove: runGuestRemove,
	verbSetAside:    runSetAside,
	verbPlaceIssued: runPlaceIssued,
	verbPlaceLXC:    runPlaceLXC,
	verbSeatHandle:  runSeatHandle,
	verbKitAssemble: runKitAssemble,
	verbSkillsCheck: runSkillsCheck,
}

// outside are the verbs built outside this package, which cmd/teamchat passes in Env.Verbs.
var outside = []string{
	verbHook, verbStatusLine, verbWhoami,
	verbRun, "link", "recv", "wait", "inbox", "status", "verify", "history", "seat disconnected", "reach",
	"tls", "reply", verbBatch, "say", "ping", "restart", verbReport, verbAsk, "thread", "close", "reopen", "retitle", "bump", verbQuestions, verbDropped,
	verbPermalink, verbWork, "media",
}

// Outside is the verbs a binary must pass in Env.Verbs; a copy the caller may change.
func Outside() []string { return slices.Clone(outside) }

// unbuilt are the verbs a later slice builds, each with its slice (CL2); none is left.
var unbuilt = bySlice(map[string][]string{})

func bySlice(verbs map[string][]string) map[string]string {
	out := map[string]string{}
	for slice, names := range verbs {
		for _, name := range names {
			out[name] = slice
		}
	}
	return out
}

const (
	msgUnbuilt    exits.Template = "teamchat {} is not built in this binary; it lands with slice {}"
	msgUnwired    exits.Template = "teamchat {} is not wired into this binary; tell a human"
	msgNoDigest   exits.Template = "this teamchat was built without its source digest; tell a human"
	msgBadVersion exits.Template = "this teamchat was built with a release tag that is not v<major>.<minor>.<patch>; tell a human"
	msgHelpWhat   exits.Template = "teamchat help takes a verb or exit-codes; teamchat help lists the verbs"
)

// Run is the binary: `teamchat --version` alone, else one verb. Asking for help (term.AsksHelp)
// answers before anything is parsed, read or run.
func Run(e Env) term.ExitCode {
	if term.AsksHelp(e.Args) {
		return answer(e, askedHelp(e.Args))
	}
	if len(e.Args) == 1 && e.Args[0] == versionFlag {
		d, err := sourceDigest(e.Digest)
		if err != nil {
			return exits.Write(e.Stderr, err)
		}
		tag, err := releaseTag(e.Version)
		if err != nil {
			return exits.Write(e.Stderr, err)
		}
		return answer(e, tag+" "+d+"\n")
	}
	inv, err := Parse(e.Args)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	if run, ok := runs[inv.Verb.Name]; ok {
		return run(e, inv)
	}
	if run, ok := e.Verbs[inv.Verb.Name]; ok {
		return run(e, inv)
	}
	if slices.Contains(outside, inv.Verb.Name) {
		return exits.Write(e.Stderr, exits.New(exits.CodeInternal, inv.Team, msgUnwired, exits.Words(inv.Verb.Name)))
	}
	return exits.Write(e.Stderr, exits.New(exits.CodeInternal, inv.Team, msgUnbuilt,
		exits.Words(inv.Verb.Name), exits.Words(unbuilt[inv.Verb.Name])))
}

func sourceDigest(d string) (string, error) {
	if _, err := paths.ParseDigest(d); err != nil {
		return "", exits.New(exits.CodeInternal, nil, msgNoDigest)
	}
	return d, nil
}

// releaseTag is the tag `--version` prints: the build's release tag, or "devel" when it set none.
// Any other text is a build fault: it would break the one line a caller parses.
func releaseTag(v string) (string, error) {
	switch {
	case v == "":
		return versiontag.Devel, nil
	case versiontag.Release(v):
		return v, nil
	}
	return "", exits.New(exits.CodeInternal, nil, msgBadVersion)
}

func answer(e Env, text string) term.ExitCode {
	if _, err := io.WriteString(e.Stdout, text); err != nil {
		return exits.Write(e.Stderr, err)
	}
	return term.ExitOK
}

func runVersion(e Env, _ Invocation) term.ExitCode {
	d, err := sourceDigest(e.Digest)
	if err == nil {
		err = records.Write(e.Stdout, records.Version{Digest: d, Records: records.RecordVersion})
	}
	return exits.Write(e.Stderr, err)
}

// runHelp is `help`, `help <verb>` and `help exit-codes`, as text for a reader (B 2.2.1).
func runHelp(e Env, inv Invocation) term.ExitCode {
	topic := strings.Join(inv.Args, " ")
	switch topic {
	case "":
		return answer(e, helpAll())
	case topicCodes:
		return answer(e, helpExitCodes())
	}
	v, ok := lookup(topic)
	if !ok {
		return exits.Write(e.Stderr, usage(msgHelpWhat))
	}
	return answer(e, helpVerb(v))
}

// askedHelp is what a line with --help or -h is answered with: the verb it starts with's help,
// as `teamchat help <verb>`, or every verb's when it starts with no verb this binary knows.
func askedHelp(args []string) string {
	if strings.HasPrefix(args[0], "-") {
		return helpAll()
	}
	v, _, err := findVerb(args)
	if err != nil {
		return helpAll()
	}
	return helpVerb(v)
}

func helpVerb(v Verb) string {
	s := Usage(v) + "\n    " + v.Does + "\n"
	if v.Notes != nil {
		s += v.Notes()
	}
	return s
}

func helpAll() string {
	var b strings.Builder
	b.WriteString("teamchat <verb> [arguments] [flags]: flags follow the verb, as --flag value.\n\nFor agents:\n")
	for _, v := range Verbs() {
		if v.Agent {
			b.WriteString(helpVerb(v))
		}
	}
	b.WriteString("\nLifecycle (run by the launchers, the host and Claude Code; not for agents):\n")
	for _, v := range Verbs() {
		if !v.Agent {
			b.WriteString(helpVerb(v))
		}
	}
	b.WriteString("\nteamchat help <verb> shows one verb; teamchat help exit-codes shows the exit codes.\n")
	return b.String()
}

func helpExitLine(r exits.Row) string {
	codes := "-"
	if r.Codes != nil {
		codes = strings.Join(r.Codes, ", ")
	}
	return fmt.Sprintf("%3d  %-20s  %s; codes: %s; next: %s", int(r.Exit), r.Class, r.Meaning, codes, r.Next)
}

func helpExitCodes() string {
	var b strings.Builder
	b.WriteString("Each exit falls in a class, which says what to do; a failing verb's error object, the last\nline of stderr, names its code and, in its message, the next step.\n\n")
	for _, c := range exits.Classes {
		fmt.Fprintf(&b, "  %-12s  %s\n", c, c.Does())
	}
	b.WriteString("\nexit class                 meaning; codes; next step\n")
	for _, r := range exits.Table() {
		b.WriteString(helpExitLine(r) + "\n")
	}
	return b.String()
}
