// Package nestedscratch is the gate for the defect class "tool scratch output committed under a
// nested untracked/ directory, or any file too large to be source". .gitignore once ignored only
// the top-level untracked/*, so a Go build run from src-go/ left a 9.6 MB binary under
// src-go/untracked/scratch/ and a commit carried it; a later commit deleted it, so the pushed
// tree was clean and only the commits held it.
//
// The rule judges every path a change ADDS: a path with an "untracked" segment is refused unless
// it is exactly untracked/.gitignore, and a file over SizeLimit is refused wherever it is. The
// commands differ in what they read:
//
//	staged            the staged additions (pre-commit)
//	push REMOTE URL   the additions of every commit the remote lacks, ref lines on stdin (pre-push)
//	range ARG...      the additions of each commit `git log` selects (CI, in diff mode)
//	tree REV          every file of a commit (the full gate)
//
// The range and push forms read each commit's own additions, so a file added and then deleted
// inside the range is still found. Exit codes: 0 clean, 1 findings, 2 bad usage or no verdict.
package nestedscratch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/prepush"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/emit"
	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
)

// ExitCode is the status qa-nested-scratch exits with.
type ExitCode int

// The statuses callers read.
const (
	ExitOK        ExitCode = 0
	ExitFindings  ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// SizeLimit is the largest file a commit may add: 5 MiB.
const SizeLimit int64 = 5 * 1024 * 1024

// AllowedPath is the one tracked path with an untracked segment.
const AllowedPath = "untracked/.gitignore"

const gitTimeout = 10 * time.Minute

// Env is everything the command touches outside the repository.
type Env struct {
	Stdout, Stderr io.Writer
	// Stdin carries the pre-push ref lines.
	Stdin io.Reader
	// Cwd is where git runs.
	Cwd string
	// Run runs git.
	Run proc.Runner
	// Clock times the wait for the ref lines; nil is the real clock.
	Clock stdinread.Clock
}

// Judge says why a path of the given size may not be added; no reasons means it may.
func Judge(path string, size int64) []string {
	var reasons []string
	if path != AllowedPath {
		for seg := range strings.SplitSeq(path, "/") {
			if seg == "untracked" {
				reasons = append(reasons, "has an untracked/ segment: tool scratch, not source (only "+AllowedPath+" is tracked)")
				break
			}
		}
	}
	if size > SizeLimit {
		reasons = append(reasons, fmt.Sprintf("is %d bytes, over the %d byte (5 MiB) limit", size, SizeLimit))
	}
	return reasons
}

type addition struct {
	where, path, blob string
	size              int64
}

const usageText = `usage: qa-nested-scratch COMMAND

No commit may add a path with an untracked/ segment (except untracked/.gitignore) or a file over
5 MiB.

  staged            the staged additions (pre-commit)
  push REMOTE URL   every commit the remote lacks, ref lines on stdin (pre-push)
  range ARG...      each commit 'git log' selects with ARG...
  tree REV          every file of a commit
  -h, --help        this text

Exit codes: 0 clean, 1 findings, 2 bad usage or the gate could not judge.
`

// Main runs the command and returns the exit status.
func Main(args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	return emit.Finish(out, errOut, run(args, env, out, errOut), ExitCannotRun)
}

func run(args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	if len(args) == 0 {
		errOut.Block(usageText)
		return ExitCannotRun
	}
	if args[0] == "-h" || args[0] == "--help" {
		out.Block(usageText)
		return ExitOK
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	a := app{env: env, ctx: ctx, work: &gittree.Tree{}}
	adds, scanned, err := a.collect(args)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	return report(adds, scanned, out, errOut)
}

type app struct {
	env Env
	ctx context.Context
	// work is the work tree git finds from Cwd, found at the first git question (issue #752).
	work *gittree.Tree
}

// git runs git in the repository this runs in: the hooks and CI start it at the top level.
func (a app) git(stdin io.Reader, argv ...string) (string, error) {
	if a.work.Top() == "" {
		found, err := gittree.Open(a.ctx, a.env.Run, filepath.EvalSymlinks, a.env.Cwd)
		if err != nil {
			return "", err
		}
		*a.work = found
	}
	cmd := a.work.Cmd(argv...)
	cmd.Stdin = stdin
	res, err := a.env.Run.Run(a.ctx, cmd)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", argv[0], err)
	}
	if res.TimedOut {
		return "", fmt.Errorf("git %s did not finish within its bound", strings.Join(argv, " "))
	}
	if res.Leftover {
		return "", fmt.Errorf("git %s left a process holding its output open", strings.Join(argv, " "))
	}
	if res.Code != 0 {
		return "", fmt.Errorf("git %s exited %d: %s", strings.Join(argv, " "), res.Code, strings.TrimSpace(res.Stderr))
	}
	return res.Stdout, nil
}

func (a app) collect(args []string) ([]addition, string, error) {
	switch args[0] {
	case "staged":
		adds, err := a.rawAdditions("diff", "--cached", "--raw", "--no-abbrev", "--no-renames", "--diff-filter=AMT")
		return adds, "the staged change", err
	case "range":
		if len(args) < 2 {
			return nil, "", errors.New("range needs a revision argument")
		}
		adds, err := a.logAdditions(args[1:])
		return adds, strings.Join(args[1:], " "), err
	case "push":
		return a.push(args[1:])
	case "tree":
		if len(args) != 2 {
			return nil, "", errors.New("tree needs one revision")
		}
		adds, err := a.tree(args[1])
		return adds, args[1], err
	}
	return nil, "", fmt.Errorf("unknown command %q (try --help)", args[0])
}

func (a app) push(rest []string) ([]addition, string, error) {
	remote := ""
	if len(rest) > 0 {
		remote = rest[0]
	}
	refs, err := prepush.ReadStdin(a.env.Stdin, stdinread.Options{Prog: "qa-nested-scratch push", Err: a.env.Stderr, GiveUpAfter: stdinread.PipedGiveUp, Clock: a.env.Clock})
	if err != nil {
		return nil, "", err
	}
	var all []addition
	for _, ref := range refs {
		if ref.Deletes() {
			continue
		}
		adds, err := a.logAdditions(ref.Selection(remote))
		if err != nil {
			return nil, "", err
		}
		all = append(all, adds...)
	}
	return all, "the pushed commits", nil
}

// logAdditions reads each selected commit's own additions. A merge is read as its combined diff,
// which lists a path only where the merge's result differs from every parent: a file the merge
// itself adds (a hand-resolved merge) is judged, and a file it takes unchanged from one parent is
// not, so merging the line into a topic is never charged with the line's own files. The commits of
// the branch merged in are judged through their own entries.
func (a app) logAdditions(sel []string) ([]addition, error) {
	argv := append([]string{"log", "--raw", "--no-abbrev", "--no-renames", "--diff-merges=combined", "--diff-filter=AMT", "--format=%x01%H"}, sel...)
	text, err := a.git(nil, argv...)
	if err != nil {
		return nil, err
	}
	var adds []addition
	commit := ""
	for line := range strings.SplitSeq(text, "\n") {
		if rest, ok := strings.CutPrefix(line, "\x01"); ok {
			commit = rest
			continue
		}
		add, ok, err := parseRaw(line, commit)
		if err != nil {
			return nil, err
		}
		if ok {
			adds = append(adds, add)
		}
	}
	return a.withSizes(adds)
}

func (a app) rawAdditions(argv ...string) ([]addition, error) {
	text, err := a.git(nil, argv...)
	if err != nil {
		return nil, err
	}
	var adds []addition
	for line := range strings.SplitSeq(text, "\n") {
		add, ok, err := parseRaw(line, "staged")
		if err != nil {
			return nil, err
		}
		if ok {
			adds = append(adds, add)
		}
	}
	return a.withSizes(adds)
}

// parseRaw reads ":MODE MODE OLD NEW A<TAB>PATH", or a merge's combined form with one colon per
// parent ("::P1 P2 RESULT H1 H2 RESULT AA<TAB>PATH"): the result's mode and blob are the last of
// each run. A submodule (mode 160000) has no blob to weigh, and a deleted result none to judge.
// A line that is not a raw entry (a blank, a commit marker) is not an addition; one that starts
// as a raw entry and does not parse is an error, so a change in git's format stops the gate
// instead of passing what it could not read (#631).
func parseRaw(line, where string) (addition, bool, error) {
	parents := len(line) - len(strings.TrimLeft(line, ":"))
	if parents == 0 {
		return addition{}, false, nil
	}
	meta, path, ok := strings.Cut(line, "\t")
	f := strings.Fields(meta[parents:])
	if !ok || path == "" || len(f) != 2*(parents+1)+1 {
		return addition{}, false, fmt.Errorf("%s: unreadable raw diff line from git: %q", where, line)
	}
	mode, blob := f[parents], f[2*parents+1]
	if mode == "160000" || mode == "000000" {
		return addition{}, false, nil
	}
	return addition{where: where, path: path, blob: blob}, true, nil
}

// withSizes weighs every blob through one `git cat-file --batch-check`.
func (a app) withSizes(adds []addition) ([]addition, error) {
	if len(adds) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	var in strings.Builder
	for _, add := range adds {
		if !seen[add.blob] {
			seen[add.blob] = true
			in.WriteString(add.blob + "\n")
		}
	}
	text, err := a.git(strings.NewReader(in.String()), "cat-file", "--batch-check=%(objectname) %(objecttype) %(objectsize)")
	if err != nil {
		return nil, err
	}
	sizes := map[string]int64{}
	for line := range strings.SplitSeq(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && f[1] == "blob" {
			n, err := strconv.ParseInt(f[2], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("git cat-file size %q: %w", f[2], err)
			}
			sizes[f[0]] = n
		}
	}
	for i := range adds {
		size, ok := sizes[adds[i].blob]
		if !ok {
			return nil, fmt.Errorf("git cat-file did not weigh blob %s of %s", adds[i].blob, adds[i].path)
		}
		adds[i].size = size
	}
	return adds, nil
}

// tree reads "MODE TYPE SHA SIZE<TAB>PATH" records of every file of a commit.
func (a app) tree(rev string) ([]addition, error) {
	text, err := a.git(nil, "ls-tree", "-r", "-l", "-z", rev)
	if err != nil {
		return nil, err
	}
	var adds []addition
	for rec := range strings.SplitSeq(text, "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 4 || f[1] != "blob" {
			continue
		}
		n, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("git ls-tree size %q: %w", f[3], err)
		}
		adds = append(adds, addition{where: rev, path: path, blob: f[2], size: n})
	}
	return adds, nil
}

func report(adds []addition, scanned string, out, errOut *emit.Emitter) ExitCode {
	var lines []string
	for _, add := range adds {
		for _, why := range Judge(add.path, add.size) {
			lines = append(lines, fmt.Sprintf("✗ qa-nested-scratch: %s: %s %s", add.where, add.path, why))
		}
	}
	if len(lines) == 0 {
		out.Line(fmt.Sprintf("NESTED-SCRATCH-OK %d added path(s) in %s, 0 finding(s)", len(adds), scanned))
		return ExitOK
	}
	sort.Strings(lines)
	for _, l := range lines {
		errOut.Line(l)
	}
	errOut.Line("Fix: keep tool scratch under the top-level untracked/ (ignored), run builds with their output there, and never `git add -f` it.")
	return ExitFindings
}
