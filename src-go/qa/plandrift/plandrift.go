// Package plandrift is the plan drift detector (Plan 00284, hooks-daemon issue #342): plans live
// in CLAUDE/Plan/NNNNN-name/ in the same branches as the code, so every long-lived line carries
// its own copy of each plan, and a coordinator reading this tree's copy cannot see that another
// line has moved on. Agents were once sent to rebuild phases another line had finished.
//
// D1 The local copy is the work tree as it is on disk (uncommitted edits count), walked under
// CLAUDE/Plan. A plan is a folder named NNNNN-name directly under CLAUDE/Plan or one level
// below (Completed/, Cancelled/), so a plan moved there on one line is the same plan.
// D2 The lines are the remote-tracking refs given with --line, or by default origin's default
// branch (refs/remotes/origin/HEAD) plus every origin branch not merged into it, except ci/*.
// Each line's plans are read with git plumbing only (ls-tree, cat-file): no checkout, no fetch.
// D3 A plan is reported for a line when that line's copy has a JOURNAL/ file this tree lacks, or
// a task ticked that this tree's copy shows open. A task is a markdown checkbox line; its key is
// its leading bold label (**Task 2.1**) or else its text. A key found twice in either copy is
// ambiguous and never compared. A plan only one side has is not drift.
// D4 Stdout is the report, empty when no line is ahead; exit 1 when it is not empty. It warns:
// nothing here blocks, and the session-start handler shows it as advice.
// D5 Any git failure, a missing origin/HEAD, or a --line that does not resolve is exit 2 with
// the reason on stderr: a detector that could not look must not read as "no drift".
package plandrift

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootpath"
)

// ExitCode is the status plan-drift exits with.
type ExitCode int

// The statuses callers read.
const (
	ExitOK        ExitCode = 0
	ExitDrift     ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// PlanRoot is where plans live, from the checkout root.
const PlanRoot = "CLAUDE/Plan"

const (
	remotePrefix  = "refs/remotes/"
	defaultRef    = "refs/remotes/origin/HEAD"
	originPrefix  = "refs/remotes/origin/"
	ciPrefix      = "refs/remotes/origin/ci/"
	gitTimeout    = 20 * time.Second
	maxKeyRunes   = 80
	journalFolder = "JOURNAL/"
	planFile      = "PLAN.md"
)

// Git runs git in dir with stdin and returns its stdout; a non-zero exit is an error.
type Git func(dir, stdin string, args ...string) (string, error)

// Env is everything the command touches outside the repository tree.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	// Cwd is the root when neither --root nor --scripts is given.
	Cwd string
	Git Git
}

const usageText = `usage: plan-drift [--root DIR] [--scripts DIR] [--line REF]...

Reports each plan another long-lived line holds a newer copy of: JOURNAL/ entries this tree
lacks, or a task ticked there that is open here. Read that line's copy before dispatching work
from this one. It reads the remote-tracking refs as they are; run git fetch first for news.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  --line REF      a line to compare with (repeatable); default: origin's default branch and every
                  origin branch not merged into it, except ci/*
  -h, --help      this text

Exit codes: 0 no line is ahead, 1 a plan is reported, 2 bad usage or git could not answer.
`

type args struct {
	help          bool
	root, scripts string
	lines         []string
}

func parse(argv []string) (args, error) {
	var a args
	for i := 0; i < len(argv); i++ {
		flag := argv[i]
		if flag == "-h" || flag == "--help" {
			a.help = true
			continue
		}
		if flag != "--root" && flag != "--scripts" && flag != "--line" {
			return a, fmt.Errorf("unknown argument '%s'", flag)
		}
		if i+1 >= len(argv) || argv[i+1] == "" || strings.HasPrefix(argv[i+1], "-") {
			return a, fmt.Errorf("%s needs a value", flag)
		}
		i++
		switch flag {
		case "--root":
			a.root = argv[i]
		case "--scripts":
			a.scripts = argv[i]
		default:
			a.lines = append(a.lines, argv[i])
		}
	}
	return a, nil
}

// Main runs the command and returns the exit status.
func Main(argv []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	return emit.Finish(out, errOut, judge(argv, env, out, errOut), ExitCannotRun)
}

func judge(argv []string, env Env, out, errOut *emit.Emitter) ExitCode {
	a, err := parse(argv)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		errOut.Block(usageText)
		return ExitCannotRun
	}
	if a.help {
		out.Block(usageText)
		return ExitOK
	}
	root, err := rootpath.RootVia(filepath.EvalSymlinks, env.Cwd, a.root, a.scripts)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	report, err := Detect(root, env.Git, a.lines)
	if err != nil {
		errOut.Line("ERROR: plan drift could not be checked, so nothing is known about it: " + err.Error())
		return ExitCannotRun
	}
	if len(report) == 0 {
		return ExitOK
	}
	out.Line(fmt.Sprintf("PLAN DRIFT: another line holds a newer copy of %d plan(s). Read that line's copy "+
		"before dispatching work from this tree's, or merge it:", countPlans(report)))
	for _, f := range report {
		out.Line(f.String())
	}
	return ExitDrift
}

// Finding is one plan on one line that is ahead of this tree.
type Finding struct {
	Plan     string // the folder name, NNNNN-name
	Line     string // as shown: origin/F44-arm
	LinePath string // the plan's folder on that line
	Journal  []string
	Ticked   []string
}

func (f Finding) String() string {
	var parts []string
	if n := len(f.Journal); n > 0 {
		noun := "entries"
		if n == 1 {
			noun = "entry"
		}
		parts = append(parts, fmt.Sprintf("%d journal %s this tree lacks (newest %s)", n, noun, f.Journal[n-1]))
	}
	if len(f.Ticked) > 0 {
		parts = append(parts, "ticked there, open here: "+strings.Join(f.Ticked, "; "))
	}
	return fmt.Sprintf("  Plan %s (%s): %s: %s\n    read it: git show %s:%s/PLAN.md",
		f.Plan[:5], f.Plan, f.Line, strings.Join(parts, "; and "), f.Line, f.LinePath)
}

func countPlans(report []Finding) int {
	seen := map[string]bool{}
	for _, f := range report {
		seen[f.Plan] = true
	}
	return len(seen)
}

// copyOf is one plan's copy: its folder, its journal files and its PLAN.md (text locally, a
// blob id on a line).
type copyOf struct {
	folder  string
	journal map[string]bool
	plan    string
}

// Detect compares every plan in the work tree at root with the same plan on each line.
func Detect(root string, git Git, lines []string) ([]Finding, error) {
	refs, err := resolveLines(root, git, lines)
	if err != nil {
		return nil, err
	}
	local, err := localPlans(root)
	if err != nil {
		return nil, err
	}
	var report []Finding
	for _, ref := range refs {
		found, err := compareLine(root, git, ref, local)
		if err != nil {
			return nil, err
		}
		report = append(report, found...)
	}
	slices.SortStableFunc(report, func(a, b Finding) int { return strings.Compare(a.Plan, b.Plan) })
	return report, nil
}

func resolveLines(root string, git Git, lines []string) ([]string, error) {
	if len(lines) > 0 {
		for _, l := range lines {
			if _, err := git(root, "", "rev-parse", "--verify", "--quiet", l+"^{commit}"); err != nil {
				return nil, fmt.Errorf("line %s does not resolve to a commit: %w", l, err)
			}
		}
		return lines, nil
	}
	def, err := git(root, "", "symbolic-ref", "--quiet", defaultRef)
	if err != nil {
		return nil, fmt.Errorf("%s is not set, so the default line is unknown "+
			"(git remote set-head origin --auto sets it): %w", defaultRef, err)
	}
	def = strings.TrimSpace(def)
	listed, err := git(root, "", "for-each-ref", "--format=%(refname)", "--no-merged="+def, originPrefix)
	if err != nil {
		return nil, fmt.Errorf("listing origin's branches: %w", err)
	}
	refs := []string{def}
	for ref := range strings.SplitSeq(strings.TrimSpace(listed), "\n") {
		if ref == "" || ref == defaultRef || ref == def || strings.HasPrefix(ref, ciPrefix) {
			continue
		}
		refs = append(refs, ref)
	}
	return refs, nil
}

var planFolder = regexp.MustCompile(`^[0-9]{5}-`)

// split names the plan folder a path under CLAUDE/Plan belongs to: its folder path, its folder
// name and the path inside it.
func split(rel string) (string, string, string, bool) {
	rest, isPlan := strings.CutPrefix(rel, PlanRoot+"/")
	if !isPlan {
		return "", "", "", false
	}
	parts := strings.Split(rest, "/")
	for depth := 0; depth < 2 && depth < len(parts)-1; depth++ {
		if planFolder.MatchString(parts[depth]) {
			return path.Join(PlanRoot, path.Join(parts[:depth+1]...)), parts[depth], path.Join(parts[depth+1:]...), true
		}
	}
	return "", "", "", false
}

func localPlans(root string) (map[string]*copyOf, error) {
	plans := map[string]*copyOf{}
	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, PlanRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		folder, name, inside, isPlan := split(p)
		if !isPlan {
			return nil
		}
		c := entry(plans, name, folder)
		switch {
		case strings.HasPrefix(inside, journalFolder):
			c.journal[inside] = true
		case inside == planFile:
			body, readErr := fs.ReadFile(fsys, p)
			if readErr != nil {
				return readErr
			}
			c.plan = string(body)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading this tree's plans: %w", err)
	}
	return plans, nil
}

func entry(plans map[string]*copyOf, name, folder string) *copyOf {
	c, known := plans[name]
	if !known {
		c = &copyOf{folder: folder, journal: map[string]bool{}}
		plans[name] = c
	}
	return c
}

func compareLine(root string, git Git, ref string, local map[string]*copyOf) ([]Finding, error) {
	listing, err := git(root, "", "ls-tree", "-r", "-z", "--full-tree", ref, "--", PlanRoot)
	if err != nil {
		return nil, fmt.Errorf("reading the plans on %s: %w", ref, err)
	}
	theirs, err := lineCopies(listing, ref, local)
	if err != nil {
		return nil, err
	}
	bodies, err := readBlobs(root, git, theirs)
	if err != nil {
		return nil, fmt.Errorf("reading the plans on %s: %w", ref, err)
	}
	shown := strings.TrimPrefix(ref, remotePrefix)
	var found []Finding
	for name, there := range theirs {
		if f := findingFor(name, shown, there, local[name], bodies); len(f.Journal) > 0 || len(f.Ticked) > 0 {
			found = append(found, f)
		}
	}
	slices.SortFunc(found, func(a, b Finding) int { return strings.Compare(a.Plan, b.Plan) })
	return found, nil
}

func findingFor(name, line string, there, here *copyOf, bodies map[string]string) Finding {
	f := Finding{Plan: name, Line: line, LinePath: there.folder}
	for j := range there.journal {
		if !here.journal[j] {
			f.Journal = append(f.Journal, j)
		}
	}
	slices.Sort(f.Journal)
	if there.plan != "" && here.plan != "" {
		f.Ticked = tickedThereOpenHere(bodies[there.plan], here.plan)
	}
	return f
}

// lineCopies reads a line's ls-tree listing into its copies of the plans this tree also has.
func lineCopies(listing, ref string, local map[string]*copyOf) (map[string]*copyOf, error) {
	theirs := map[string]*copyOf{}
	for rec := range strings.SplitSeq(listing, "\x00") {
		meta, p, hasTab := strings.Cut(rec, "\t")
		fields := strings.Fields(meta)
		if !hasTab || len(fields) != 3 {
			if rec != "" {
				return nil, fmt.Errorf("unreadable ls-tree record on %s: %q", ref, rec)
			}
			continue
		}
		folder, name, inside, isPlan := split(p)
		if !isPlan || local[name] == nil || fields[1] != "blob" {
			continue
		}
		c := entry(theirs, name, folder)
		switch {
		case strings.HasPrefix(inside, journalFolder):
			c.journal[inside] = true
		case inside == planFile:
			c.plan = fields[2]
		}
	}
	return theirs, nil
}

// readBlobs reads every PLAN.md blob named in plans with one git cat-file --batch.
func readBlobs(root string, git Git, plans map[string]*copyOf) (map[string]string, error) {
	var ids []string
	for _, c := range plans {
		if c.plan != "" && !slices.Contains(ids, c.plan) {
			ids = append(ids, c.plan)
		}
	}
	slices.Sort(ids)
	bodies := map[string]string{}
	if len(ids) == 0 {
		return bodies, nil
	}
	raw, err := git(root, strings.Join(ids, "\n")+"\n", "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	r := bufio.NewReader(strings.NewReader(raw))
	for range ids {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("cat-file ended early: %w", err)
		}
		fields := strings.Fields(header)
		if len(fields) != 3 {
			return nil, fmt.Errorf("cat-file answered %q", strings.TrimSpace(header))
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, fmt.Errorf("cat-file size %q: %w", fields[2], err)
		}
		body := make([]byte, size+1)
		if _, err := io.ReadFull(r, body); err != nil {
			return nil, fmt.Errorf("cat-file body of %s: %w", fields[0], err)
		}
		bodies[fields[0]] = string(body[:size])
	}
	return bodies, nil
}

// tickedThereOpenHere is D3's task half: each key ticked in there and open in here, in there's
// order, where the key is found exactly once in each.
func tickedThereOpenHere(there, here string) []string {
	hereTasks := tasks(here)
	thereTasks := tasks(there)
	var out []string
	for _, key := range thereTasks.order {
		t, h := thereTasks.byKey[key], hereTasks.byKey[key]
		if t.count == 1 && h.count == 1 && t.ticked && !h.ticked {
			out = append(out, key)
		}
	}
	return out
}

// taskList is a PLAN.md's checkbox tasks by key, and the keys in the order first found.
type taskList struct {
	byKey map[string]task
	order []string
}

type task struct {
	ticked bool
	count  int
}

func tasks(text string) taskList {
	list := taskList{byKey: map[string]task{}}
	for line := range strings.SplitSeq(text, "\n") {
		key, ticked, isTask := taskOf(line)
		if !isTask {
			continue
		}
		t, seen := list.byKey[key]
		if !seen {
			list.order = append(list.order, key)
		}
		list.byKey[key] = task{ticked: ticked, count: t.count + 1}
	}
	return list
}

var checkbox = regexp.MustCompile(`^\s*[-*+] \[([ xX])\]\s*(.*)$`)

// taskOf reads a markdown checkbox line: its key, whether it is ticked, and whether it is one.
func taskOf(line string) (string, bool, bool) {
	m := checkbox.FindStringSubmatch(strings.TrimRight(line, "\r"))
	if m == nil {
		return "", false, false
	}
	rest := strings.TrimLeftFunc(m[2], func(r rune) bool {
		return unicode.IsSpace(r) || unicode.Is(unicode.So, r) || unicode.Is(unicode.Mn, r) ||
			unicode.Is(unicode.Variation_Selector, r)
	})
	key := rest
	if inner, isBold := strings.CutPrefix(rest, "**"); isBold {
		if label, _, closed := strings.Cut(inner, "**"); closed && strings.TrimSpace(label) != "" {
			key = label
		}
	}
	key = strings.Join(strings.Fields(key), " ")
	if key == "" {
		return "", false, false
	}
	if runes := []rune(key); len(runes) > maxKeyRunes {
		key = string(runes[:maxKeyRunes])
	}
	return key, m[1] != " ", true
}

// OSGit runs the machine's git.
func OSGit(dir, stdin string, args ...string) (string, error) {
	return gitWith(dir, stdin, nil, args...)
}

func gitWith(dir, stdin string, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	cmd := proc.Cmd{Argv: append([]string{"git"}, args...), Dir: dir, Env: env}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	res, err := proc.OS{}.Run(ctx, cmd)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	if res.TimedOut {
		return "", fmt.Errorf("git %s did not answer within %s", args[0], gitTimeout)
	}
	if res.Code != 0 || res.Leftover {
		return "", errors.New("git " + strings.Join(args, " ") + " exited " + strconv.Itoa(res.Code) + ": " + strings.TrimSpace(res.Stderr))
	}
	return res.Stdout, nil
}
