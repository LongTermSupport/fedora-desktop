// Package plandrift is the plan drift detector (Plan 00284, hooks-daemon issue #342): plans live
// in CLAUDE/Plan/NNNNN-name/ in the same branches as the code, so every line carries its own copy
// of each plan, and a coordinator reading this tree's copy cannot see that another line has moved
// on. Agents were once sent to rebuild phases another line had finished.
//
// D1 The local copy is the work tree as it is on disk (uncommitted edits count), walked under
// CLAUDE/Plan. A plan is a folder named NNNNN-name directly under CLAUDE/Plan or one level
// below (Completed/, Cancelled/), so a plan moved there on one line is the same plan. Where one
// side holds a plan in both places, its PLAN.md is read from the deeper (archived) copy.
// D2 The lines are the remote-tracking refs given with --line (each once), or by default origin's
// default branch (refs/remotes/origin/HEAD) plus every origin branch not merged into it (work and
// wip/ branches included), except ci/*. origin is fetched first (no prompt can be answered:
// bounded, with terminal and askpass prompts off); a fetch that fails is exit 2, "drift unknown",
// never "no drift". --no-fetch compares the refs as they are. Everything else is git plumbing
// (ls-tree, cat-file, merge-base, hash-object): no checkout.
// D3 A line is ahead on a plan when, since the line and this tree's HEAD split (their merge
// base), the line added a JOURNAL/ file this tree lacks, changed a JOURNAL/ file this tree holds
// differently (an entry appended to a day file), or ticked a task this tree shows open. What
// this tree changed since the split (a task re-opened, an entry removed) is never reported. A
// task is a markdown checkbox line outside a fenced code block; its key is its leading bold label
// (**Task 2.1**) or else its text. A key found twice in a copy is ambiguous and never compared. A
// plan only one side has is not drift. Each report gives the newest journal entry's time on both
// sides, read from the entry's name (JOURNAL/<date>/<HHMMSS>Z-..., or a <date>.md day file).
// D4 Stdout is the report, empty when no line is ahead; exit 1 when it is not empty. It is read
// at every session start, so it is bounded: one line per plan, never per line, naming the line
// with the newest entry (the default line on a tie, so work branches that only carry its entries
// add nothing but a count), with at most maxListed files or tasks; at most maxPlans plans, newest
// first, then one line naming --all, which lists every plan and the other lines. A clean run
// says on stderr how many plans it compared with how many lines. It warns: nothing here blocks,
// and the session-start handler shows the report as advice.
// D5 Any git failure, a missing or dangling origin/HEAD, a --line that does not resolve, or a
// tree with no plan is exit 2 with the reason on stderr: a detector that could not look must not
// read as "no drift".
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

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/emit"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootpath"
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
	gitTimeout    = 10 * time.Second
	fetchTimeout  = 30 * time.Second
	maxKeyRunes   = 80
	journalFolder = "JOURNAL/"
	planFile      = "PLAN.md"
	// maxPlans bounds the report: it is read at every session start, so it must stay small
	// however many plans and branches there are (--all lifts it).
	maxPlans = 10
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

const usageText = `usage: plan-drift [--all] [--no-fetch] [--root DIR] [--scripts DIR] [--line REF]...

Reports each plan another line has moved on since it and this tree split: JOURNAL/ entries this
tree lacks or holds differently, or a task ticked there that is open here. Read that line's copy
before dispatching work from this one. It fetches origin first; a failed fetch is exit 2.
One line per plan names the line with the newest entry and counts the others; at most 10 plans.

  --all           every plan, and the other lines ahead on each named
  --no-fetch      compare origin's refs as they are, without fetching
  --root DIR     the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  --line REF      a line to compare with (repeatable); default: origin's default branch and every
                  origin branch not merged into it, except ci/*
  -h, --help      this text

Exit codes: 0 no line is ahead, 1 a plan is reported, 2 bad usage or git could not answer.
`

type args struct {
	help, noFetch, all bool
	root, scripts      string
	lines              []string
}

func parse(argv []string) (args, error) {
	var a args
	for i := 0; i < len(argv); i++ {
		flag := argv[i]
		if flag == "-h" || flag == "--help" {
			a.help = true
			continue
		}
		if flag == "--no-fetch" {
			a.noFetch = true
			continue
		}
		if flag == "--all" {
			a.all = true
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
			if !slices.Contains(a.lines, argv[i]) {
				a.lines = append(a.lines, argv[i])
			}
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
	if !a.noFetch {
		if _, err := env.Git(root, "", "fetch", "--quiet", "origin"); err != nil {
			errOut.Line("ERROR: could not fetch origin, so drift is unknown (no line was compared; " +
				"--no-fetch compares the refs as they are): " + err.Error())
			return ExitCannotRun
		}
	}
	result, err := Detect(root, env.Git, a.lines)
	if err != nil {
		errOut.Line("ERROR: plan drift could not be checked, so nothing is known about it: " + err.Error())
		return ExitCannotRun
	}
	if len(result.Findings) == 0 {
		errOut.Line(fmt.Sprintf("PLAN-DRIFT-OK: %d plan(s) compared with %d line(s); no line is ahead",
			result.Plans, len(result.Lines)))
		return ExitOK
	}
	entries := byPlan(result.Findings)
	out.Line(fmt.Sprintf("PLAN DRIFT on %d plan(s): another line moved on since it split from this tree; "+
		"read its copy before dispatching, or merge it:", len(entries)))
	shown := entries
	if !a.all && len(shown) > maxPlans {
		shown = shown[:maxPlans]
	}
	for _, e := range shown {
		out.Line(e.String())
		if a.all && len(e.others) > 0 {
			out.Line("    also ahead: " + strings.Join(e.others, ", "))
		}
	}
	if rest := len(entries) - len(shown); rest > 0 {
		out.Line(fmt.Sprintf("  and %d more %s: ./scripts/plan-drift.bash --all", rest, plural(rest, "plan", "plans")))
	}
	return ExitDrift
}

// entry is one plan in the report (D4): the finding of the line to read, and the other lines
// ahead on it, which are counted, never listed, unless --all asks.
type entry struct {
	Finding
	others []string
}

// byPlan turns the findings (in plan order, each plan's in line order, the default line first)
// into one entry per plan, newest first. The line named is the one with the newest journal entry;
// on a tie, the earlier line, so a work branch that only carries the default line's entries
// never displaces it.
func byPlan(findings []Finding) []entry {
	var entries []entry
	for _, f := range findings {
		last := len(entries) - 1
		switch {
		case last < 0 || entries[last].Plan != f.Plan:
			entries = append(entries, entry{Finding: f})
		case f.NewestThere > entries[last].NewestThere:
			entries[last].others = append(entries[last].others, entries[last].Line)
			entries[last].Finding = f
		default:
			entries[last].others = append(entries[last].others, f.Line)
		}
	}
	slices.SortStableFunc(entries, func(a, b entry) int { return strings.Compare(b.NewestThere, a.NewestThere) })
	return entries
}

func (e entry) String() string {
	s := e.Finding.String()
	if n := len(e.others); n > 0 {
		s += fmt.Sprintf("; and %d other %s", n, plural(n, "branch", "branches"))
	}
	return s
}

// Finding is one plan on one line that is ahead of this tree.
type Finding struct {
	Plan     string // the folder name, NNNNN-name
	Line     string // as shown: origin/F43
	LinePath string // the folder on that line its PLAN.md was read from
	Journal  []string
	Changed  []string
	Ticked   []string
	// NewestThere and NewestHere are the newest journal entry's time on each side, so the
	// warning says how far ahead the line is.
	NewestThere, NewestHere string
}

// String is one line, bounded whatever the plan holds: the git show line to read, then what
// that line has that this tree lacks, each list cut at maxListed.
func (f Finding) String() string {
	var parts []string
	if n := len(f.Journal); n > 0 {
		parts = append(parts, fmt.Sprintf("%d new journal %s", n, plural(n, "entry", "entries")))
	}
	if n := len(f.Changed); n > 0 {
		parts = append(parts, fmt.Sprintf("%d journal %s changed there (%s)", n, plural(n, "file", "files"), listed(f.Changed, ", ")))
	}
	if len(f.Ticked) > 0 {
		parts = append(parts, "ticked there, open here: "+listed(f.Ticked, "; "))
	}
	newest := ""
	if f.NewestThere != "" {
		here := f.NewestHere
		if here == "" {
			here = "none"
		}
		newest = fmt.Sprintf(" (newest there %s, here %s)", toMinute(f.NewestThere), toMinute(here))
	}
	return fmt.Sprintf("  git show %s:%s/%s: %s%s", f.Line, f.LinePath, planFile, strings.Join(parts, "; "), newest)
}

// toMinute shows an entryTime to the minute, which is all a reader needs to see how far ahead.
func toMinute(t string) string {
	if day, clock, hasClock := strings.Cut(t, " "); hasClock && len(clock) == len("15:04:05Z") {
		return day + " " + clock[:len("15:04")] + "Z"
	}
	return t
}

// maxListed is how many changed files or ticked tasks one entry names before it counts the rest.
const maxListed = 3

func listed(items []string, sep string) string {
	if len(items) <= maxListed {
		return strings.Join(items, sep)
	}
	return strings.Join(items[:maxListed], sep) + fmt.Sprintf("%sand %d more", sep, len(items)-maxListed)
}

var (
	entryFile = regexp.MustCompile(`^JOURNAL/([0-9]{4}-[0-9]{2}-[0-9]{2})/([0-9]{2})([0-9]{2})([0-9]{2})Z-`)
	dayFile   = regexp.MustCompile(`^JOURNAL/([0-9]{4}-[0-9]{2}-[0-9]{2})\.md$`)
)

// entryTime is when a journal file's name says it was written (UTC), or "" when it does not say.
func entryTime(p string) string {
	if m := entryFile.FindStringSubmatch(p); m != nil {
		return fmt.Sprintf("%s %s:%s:%sZ", m[1], m[2], m[3], m[4])
	}
	if m := dayFile.FindStringSubmatch(p); m != nil {
		return m[1]
	}
	return ""
}

// newestEntry is the latest entryTime among a copy's journal files.
func newestEntry(journal map[string]string) string {
	newest := ""
	for p := range journal {
		newest = max(newest, entryTime(p))
	}
	return newest
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Result is what Detect found: the findings, how many local plans, and the lines compared.
type Result struct {
	Findings []Finding
	Plans    int
	Lines    []string
}

// copyOf is one plan's copy on one side: the folder its PLAN.md is in, its journal files by path
// inside the plan with their blob ids, and its PLAN.md (the text locally, a blob id elsewhere).
type copyOf struct {
	folder  string
	journal map[string]string
	plan    string
}

type side map[string]*copyOf

// Detect compares every plan in the work tree at root with the same plan on each line.
func Detect(root string, git Git, lines []string) (Result, error) {
	refs, err := resolveLines(root, git, lines)
	if err != nil {
		return Result{}, err
	}
	local, err := localPlans(root, git)
	if err != nil {
		return Result{}, err
	}
	c := &comparer{root: root, git: git, local: local, trees: map[string]side{}, blobs: map[string]string{}}
	var report []Finding
	for _, ref := range refs {
		found, err := c.line(ref)
		if err != nil {
			return Result{}, err
		}
		report = append(report, found...)
	}
	slices.SortStableFunc(report, func(a, b Finding) int { return strings.Compare(a.Plan, b.Plan) })
	return Result{Findings: report, Plans: len(local), Lines: refs}, nil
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
	if _, err := git(root, "", "rev-parse", "--verify", "--quiet", def+"^{commit}"); err != nil {
		return nil, fmt.Errorf("%s points at %s, which git could not resolve to a commit "+
			"(git remote set-head origin --auto points it at origin's default again): %w", defaultRef, def, err)
	}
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

// entry is the copy of a plan on a side, made on first sight.
func (s side) entry(name, folder string) *copyOf {
	c, known := s[name]
	if !known {
		c = &copyOf{folder: folder, journal: map[string]string{}}
		s[name] = c
	}
	return c
}

// takePlan records a PLAN.md found in folder: the deeper (archived) copy wins (D1).
func (c *copyOf) takePlan(folder, plan string) {
	if c.plan == "" || strings.Count(folder, "/") > strings.Count(c.folder, "/") {
		c.folder, c.plan = folder, plan
	}
}

func localPlans(root string, git Git) (side, error) {
	plans := side{}
	fsys := os.DirFS(root)
	var journalPaths []string
	var journalOwners []*copyOf
	var journalInside []string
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
		c := plans.entry(name, folder)
		switch {
		case strings.HasPrefix(inside, journalFolder):
			journalPaths = append(journalPaths, p)
			journalOwners = append(journalOwners, c)
			journalInside = append(journalInside, inside)
		case inside == planFile:
			body, readErr := fs.ReadFile(fsys, p)
			if readErr != nil {
				return readErr
			}
			c.takePlan(folder, string(body))
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no plan folder: %s does not exist in this tree", PlanRoot)
	}
	if err != nil {
		return nil, fmt.Errorf("reading this tree's plans: %w", err)
	}
	if len(plans) == 0 {
		return nil, fmt.Errorf("no plan folder under %s in this tree", PlanRoot)
	}
	oids, err := hashFiles(root, git, journalPaths)
	if err != nil {
		return nil, err
	}
	for i, oid := range oids {
		journalOwners[i].journal[journalInside[i]] = oid
	}
	return plans, nil
}

// hashFiles is the blob id git would give each file, in order, from one git hash-object.
func hashFiles(root string, git Git, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	ids, err := git(root, strings.Join(paths, "\n")+"\n", "hash-object", "--stdin-paths")
	if err != nil {
		return nil, fmt.Errorf("hashing this tree's journal files: %w", err)
	}
	oids := strings.Fields(ids)
	if len(oids) != len(paths) {
		return nil, fmt.Errorf("git hash-object gave %d ids for %d journal files", len(oids), len(paths))
	}
	return oids, nil
}

// comparer holds one run's local plans and what it has read from git, so a tree or blob shared
// by several lines (a common merge base) is read once.
type comparer struct {
	root  string
	git   Git
	local side
	trees map[string]side
	blobs map[string]string
}

// tree is the plans this tree also has, as the commit at rev holds them.
func (c *comparer) tree(rev string) (side, error) {
	if s, read := c.trees[rev]; read {
		return s, nil
	}
	listing, err := c.git(c.root, "", "ls-tree", "-r", "-z", "--full-tree", rev, "--", PlanRoot)
	if err != nil {
		return nil, fmt.Errorf("reading the plans at %s: %w", rev, err)
	}
	s := side{}
	for rec := range strings.SplitSeq(listing, "\x00") {
		meta, p, hasTab := strings.Cut(rec, "\t")
		fields := strings.Fields(meta)
		if !hasTab || len(fields) != 3 {
			if rec != "" {
				return nil, fmt.Errorf("unreadable ls-tree record at %s: %q", rev, rec)
			}
			continue
		}
		folder, name, inside, isPlan := split(p)
		if !isPlan || c.local[name] == nil || fields[1] != "blob" {
			continue
		}
		cp := s.entry(name, folder)
		switch {
		case strings.HasPrefix(inside, journalFolder):
			cp.journal[inside] = fields[2]
		case inside == planFile:
			cp.takePlan(folder, fields[2])
		}
	}
	c.trees[rev] = s
	return s, nil
}

func (c *comparer) line(ref string) ([]Finding, error) {
	base, err := c.git(c.root, "", "merge-base", "HEAD", ref)
	if err != nil {
		return nil, fmt.Errorf("finding where %s and this tree's HEAD split: %w", ref, err)
	}
	theirs, err := c.tree(ref)
	if err != nil {
		return nil, err
	}
	before, err := c.tree(strings.TrimSpace(base))
	if err != nil {
		return nil, err
	}
	if err := c.readPlans(theirs, before); err != nil {
		return nil, fmt.Errorf("reading the plans on %s: %w", ref, err)
	}
	shown := strings.TrimPrefix(ref, remotePrefix)
	var found []Finding
	for name, there := range theirs {
		f := c.finding(name, shown, there, before[name])
		if len(f.Journal) > 0 || len(f.Changed) > 0 || len(f.Ticked) > 0 {
			found = append(found, f)
		}
	}
	slices.SortFunc(found, func(a, b Finding) int { return strings.Compare(a.Plan, b.Plan) })
	return found, nil
}

// finding is D3 for one plan: there is the line's copy, base the merge base's (nil when the plan
// did not exist there).
func (c *comparer) finding(name, line string, there, base *copyOf) Finding {
	here := c.local[name]
	if base == nil {
		base = &copyOf{journal: map[string]string{}}
	}
	f := Finding{
		Plan: name, Line: line, LinePath: there.folder,
		NewestThere: newestEntry(there.journal), NewestHere: newestEntry(here.journal),
	}
	for p, oid := range there.journal {
		hereOid, inHere := here.journal[p]
		baseOid, inBase := base.journal[p]
		switch {
		case !inHere && !inBase:
			f.Journal = append(f.Journal, p)
		case inHere && oid != hereOid && (!inBase || baseOid != oid):
			f.Changed = append(f.Changed, p)
		}
	}
	slices.Sort(f.Journal)
	slices.Sort(f.Changed)
	if there.plan != "" && here.plan != "" {
		f.Ticked = tickedThereOpenHere(c.blobs[there.plan], here.plan, c.blobs[base.plan])
	}
	return f
}

// readPlans reads every PLAN.md blob of the given sides not yet read, with one git cat-file --batch.
func (c *comparer) readPlans(sides ...side) error {
	var ids []string
	for _, s := range sides {
		for _, cp := range s {
			if _, read := c.blobs[cp.plan]; cp.plan != "" && !read && !slices.Contains(ids, cp.plan) {
				ids = append(ids, cp.plan)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	raw, err := c.git(c.root, strings.Join(ids, "\n")+"\n", "cat-file", "--batch")
	if err != nil {
		return err
	}
	r := bufio.NewReader(strings.NewReader(raw))
	for range ids {
		header, err := r.ReadString('\n')
		if err != nil {
			return fmt.Errorf("cat-file ended early: %w", err)
		}
		fields := strings.Fields(header)
		if len(fields) != 3 {
			return fmt.Errorf("cat-file answered %q", strings.TrimSpace(header))
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			return fmt.Errorf("cat-file size %q: %w", fields[2], err)
		}
		body := make([]byte, size+1)
		if _, err := io.ReadFull(r, body); err != nil {
			return fmt.Errorf("cat-file body of %s: %w", fields[0], err)
		}
		c.blobs[fields[0]] = string(body[:size])
	}
	return nil
}

// tickedThereOpenHere is D3's task half: each key ticked in there and open in here, and not
// already ticked at the merge base (so the tick is the line's, not a re-opening here), in there's
// order, where the key is found exactly once in each copy.
func tickedThereOpenHere(there, here, base string) []string {
	hereTasks, thereTasks, baseTasks := tasks(here), tasks(there), tasks(base)
	var out []string
	for _, key := range thereTasks.order {
		t, h, b := thereTasks.byKey[key], hereTasks.byKey[key], baseTasks.byKey[key]
		if t.count == 1 && h.count == 1 && t.ticked && !h.ticked && (b.count != 1 || !b.ticked) {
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
	fenced := false
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		key, ticked, isTask := taskOf(line)
		if fenced || !isTask {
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
	bound := gitTimeout
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	if args[0] == "fetch" {
		cancel()
		bound = fetchTimeout
		ctx, cancel = context.WithTimeout(context.Background(), fetchTimeout)
	}
	defer cancel()
	// A fetch at session start has no one to answer a password or passphrase prompt.
	env = append(slices.Clone(env), "GIT_TERMINAL_PROMPT=0", "SSH_ASKPASS_REQUIRE=never")
	// dir is the root plan-drift was given: a root inside another checkout is refused, never
	// compared as that checkout's plans (issue #752).
	tree, err := gittree.Open(ctx, proc.OS{}, filepath.EvalSymlinks, dir)
	if err != nil {
		return "", err
	}
	cmd := tree.Cmd(args...)
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	res, err := proc.OS{}.Run(ctx, cmd)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	if res.TimedOut {
		return "", fmt.Errorf("git %s did not answer within %s", args[0], bound)
	}
	if res.Leftover {
		return "", fmt.Errorf("git %s left a process holding its output open", args[0])
	}
	if res.Code != 0 {
		return "", errors.New("git " + strings.Join(args, " ") + " exited " + strconv.Itoa(res.Code) + ": " + strings.TrimSpace(res.Stderr))
	}
	return res.Stdout, nil
}
