package changed

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/extractedtrees"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/gates"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/ghscopes"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/suitepass"
)

// checkPlan is what one check will be given.
type checkPlan struct {
	items []string
	// rel is the prefix stripped from the items when the tool runs (eslint under extensions/).
	rel string
}

// plan is the outcome of classification and suite selection.
type plan struct {
	checks    map[string]*checkPlan
	skipped   []string
	notes     []string
	uncovered []string
	covered   map[string]bool
	// goFiles are the src-go files whose Go build closure may select command suites.
	goFiles []string
	suites  []pickedSuite
	// existing and deleted are the changed files, in collection order.
	existing, deleted []string
	// goPackages are the src-go packages the go check runs because a file their tests read changed
	// that go-qa's diff mode reaches none of them through (one outside src-go/, or a src-go file
	// that is no Go source, embedded file or testdata of theirs; issue #674), goFull the changed
	// files that ask for the whole Go gate, and goNamed the files a row gave either answer for.
	goPackages []string
	goFull     []string
	goNamed    map[string]bool
	// commentsOnly are the changed files whose change is to their comments and blank lines alone
	// (their rows are those at the base), routed by their comments rows only (issue #413).
	commentsOnly []string
}

// addGo records what a routing row says the go check needs for a file its Go readers read.
func (p *plan) addGo(r rule, rel string) {
	if r.goFull {
		p.goFull = append(p.goFull, rel)
	}
	for _, pkg := range r.goPackages {
		if !slices.Contains(p.goPackages, pkg) {
			p.goPackages = append(p.goPackages, pkg)
		}
	}
	if r.goFull || len(r.goPackages) > 0 {
		if p.goNamed == nil {
			p.goNamed = map[string]bool{}
		}
		p.goNamed[rel] = true
	}
}

// add plans a check for an item. rel is the directory a check runs in, set only by routing
// rules; loadRouting refuses a table that gives one check two different rels, so the first rel
// kept here is the only one there can be.
func (p *plan) add(id, item, rel string) {
	cp := p.checks[id]
	if cp == nil {
		cp = &checkPlan{rel: rel}
		p.checks[id] = cp
	}
	if item != "" && !slices.Contains(cp.items, item) {
		cp.items = append(cp.items, item)
	}
}

// session is one run: the environment, the repository, the loaded tables and the plan.
type session struct {
	env     Env
	opts    options
	root    string
	tree    *gittree.Tree // nil until openTree; never the zero Tree, which would run in the cwd
	scripts string
	timeout time.Duration

	routing *routing
	trees   trees
	listed  map[string]bool
	// extracted is the trees moved out of the repository, whose change the freeze gate refuses.
	extracted []extractedtrees.Row
	probe     fileProbe

	plan *plan
	// added holds the changed files the base does not have, for the names-only rows.
	added map[string]bool
	// kinds counts the files each content predicate classified, for the post rules.
	kinds map[string]int

	playbooks       []string
	playbooksLoaded bool

	// readers are the Python tests and what each reads, kept when a caller that routes many files
	// through one tree has loaded them once (issue 625); a run loads them once, as it always did.
	readers       []testReader
	readersLoaded bool
	// suiteScans are the suites' texts and reaches by population name, kept the same way: nil
	// means selectSuites reads and scans them itself.
	suiteScans map[string]suiteScan
	// ruleReaders are the semgrep gates' readers by check id, kept by ruleReader.
	ruleReaders map[string]ghscopes.Reader

	temps    []string
	writeErr error
	iso      *gates.Isolation

	// ci is a run in CI (ciEnabled), which runs every gate as it always has; a local run narrows
	// the semgrep gates to the changed files and skips a suite whose inputs passed before.
	ci bool
	// narrowed holds, by wrapper script, how many changed files a semgrep gate was narrowed to.
	narrowed map[string]int
	// suiteDirs holds, by suite, the build closure directories of the commands it drives.
	suiteDirs map[string][]string
	// passes is the store of suite passes a local run reads and writes; nil in CI or with no
	// cache directory, when every picked suite runs.
	passes *suitepass.Store
}

// load reads the routing tables.
func (s *session) load() error {
	var err error
	if s.routing, err = loadRouting(filepath.Join(s.scripts, "qa-routing.tsv")); err != nil {
		return err
	}
	if s.trees, err = loadTrees(filepath.Join(s.scripts, "qa-trees.tsv")); err != nil {
		return err
	}
	table, err := os.ReadFile(filepath.Join(s.root, extractedtrees.TablePath))
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", extractedtrees.TablePath, err)
	}
	if s.extracted, err = extractedtrees.Parse(string(table)); err != nil {
		return err
	}
	s.listed = map[string]bool{}
	for _, r := range s.routing.also {
		if r.m.kind != kindListed {
			continue
		}
		if err := s.readListed(r.m.listed); err != nil {
			return err
		}
	}
	s.probe = fileProbe{root: s.root}
	s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
	s.kinds = map[string]int{}
	s.suiteDirs = map[string][]string{}
	return nil
}

// readListed adds the paths that begin a line of a scripts-directory file (path, then a tab).
func (s *session) readListed(name string) error {
	body, err := os.ReadFile(filepath.Join(s.scripts, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", name, err)
	}
	for n, line := range strings.Split(string(body), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		tab := strings.IndexByte(line, '\t')
		if tab <= 0 {
			return fmt.Errorf("%s:%d: want a path, a tab, then the record; got %q", name, n+1, line)
		}
		s.listed[line[:tab]] = true
	}
	return nil
}

// classify routes every changed file by the table: the also rules add checks and never stop;
// the first matching first rule classifies the file; the post rules run last.
func (s *session) classify(ctx context.Context, files collected) error {
	s.plan.existing, s.plan.deleted = files.existing, files.deleted
	s.plan.notes = append(s.plan.notes, files.notes...)
	s.added = make(map[string]bool, len(files.added))
	for _, f := range files.added {
		s.added[f] = true
	}
	for _, f := range files.existing {
		if err := s.classifyFile(ctx, f, false); err != nil {
			return err
		}
	}
	for _, f := range files.deleted {
		if err := s.classifyFile(ctx, f, true); err != nil {
			return err
		}
	}
	// A deleted file may be the target of a link in a core document, whatever its kind; the gate
	// takes under a second, so every deletion owes it (SPEC-qa-changed B47).
	if len(files.deleted) > 0 {
		s.plan.add("docs", "", "")
	}
	// A commit made where the git hooks do not run passes every local gate by skipping it (Plan
	// 00265 R84), so a local run checks they run, whatever changed. CI makes no commit.
	if !s.ci {
		s.plan.add("hooks-path", "", "")
	}
	// A file added or changed under a tree moved to its own repository is refused by the freeze
	// gate (Plan 00270 Task 2.1); a deletion there is how an extraction ends, and is not judged.
	for _, f := range extractedtrees.Touched(s.extracted, files.existing) {
		s.plan.add("extracted-trees", f.File, "")
	}
	s.kinds[kindFile] = len(files.existing)
	for _, pr := range s.routing.post {
		if slices.ContainsFunc(pr.anyOf, func(kind string) bool { return s.kinds[kind] > 0 }) {
			for _, id := range pr.checks {
				s.plan.add(id, "", "")
			}
		}
	}
	return s.dropUnreadRuleGates()
}

// applies is whether a rule is evaluated for the file: a deleted file has no content to test.
func (s *session) applies(r rule, rel string, deleted bool) (bool, error) {
	if deleted && r.m.contentBased() || r.namesOnly && !deleted && !s.added[rel] {
		return false, nil
	}
	return r.m.matches(rel, s.probe, s.listed)
}

// classifyFile routes one file. A change to a file's comments and blank lines alone is routed by
// its comments rows instead of its also and first rows (issue #413).
func (s *session) classifyFile(ctx context.Context, rel string, deleted bool) error {
	if !deleted {
		rows, err := s.commentRows(ctx, rel)
		if err != nil {
			return err
		}
		if rows != nil {
			for _, r := range rows {
				if err := s.apply(ctx, r, rel, false); err != nil {
					return err
				}
			}
			return nil
		}
	}
	if err := s.applyAlso(ctx, rel, deleted); err != nil {
		return err
	}
	return s.applyFirst(ctx, rel, deleted)
}

// applyFirst gives the file the first "first" rule that matches it; a match inside the rule's
// excluded tree skips the file instead.
func (s *session) applyFirst(ctx context.Context, rel string, deleted bool) error {
	for _, r := range s.routing.first {
		match, err := s.applies(r, rel, deleted)
		if err != nil {
			return err
		}
		if !match {
			continue
		}
		if r.tree != "" && s.trees.byName(r.tree).excludes(rel) {
			s.plan.skipped = append(s.plan.skipped, rel)
			return nil
		}
		if !deleted && r.m.contentBased() {
			s.kinds[r.m.kind]++
		}
		return s.apply(ctx, r, rel, deleted)
	}
	return nil
}

// applyAlso gives the file the checks of every additive rule it matches, which never end its
// classification.
func (s *session) applyAlso(ctx context.Context, rel string, deleted bool) error {
	for _, r := range s.routing.also {
		match, err := s.applies(r, rel, deleted)
		if err != nil {
			return err
		}
		if match && (r.tree == "" || !s.trees.byName(r.tree).excludes(rel)) {
			if !deleted && r.m.contentBased() {
				s.kinds[r.m.kind]++
			}
			if err := s.apply(ctx, r, rel, deleted); err != nil {
				return err
			}
		}
	}
	return nil
}

// apply gives the file the rule's checks. A deleted file has nothing left to check, so it asks
// only for the checks that run whole.
func (s *session) apply(ctx context.Context, r rule, rel string, deleted bool) error {
	added := false
	for _, id := range r.checks {
		if def, _ := checkByID(id); deleted && !def.whole {
			continue
		}
		added = true
		switch id {
		case "unit-tests":
			s.addUnitTests(rel)
		case "go":
			s.plan.add(id, rel, r.rel)
			s.plan.addGo(r, rel)
		default:
			s.plan.add(id, rel, r.rel)
		}
	}
	if !deleted {
		for _, m := range r.modules {
			added = true
			s.plan.add(unitTestsID, m, "")
		}
	}
	if r.yaml {
		classify := s.classifyYAML
		if deleted {
			classify = s.classifyDeletedYAML
		}
		if err := classify(ctx, rel); err != nil {
			return err
		}
	}
	if r.closure {
		s.plan.goFiles = append(s.plan.goFiles, rel)
	}
	// A walk that no longer finds a file checks nothing of it, so a walked row covers no deleted file.
	if (r.covered && !deleted) || (deleted && added && !r.walked) {
		s.plan.covered[rel] = true
	}
	return nil
}

var playbookMarker = regexp.MustCompile(`(?m)^[ \t]*-[ \t]+(hosts|import_playbook):`)

func isPlaybookText(text string) bool {
	return playbookMarker.MatchString(text)
}

// ansibleDirs are the top-level directories whose YAML is a task, vars or inventory file some
// playbook reaches; the patterns gate always runs for it.
var ansibleDirs = []string{"playbooks", "tasks", "vars", "environment", "roles"}

// topDir is the first path segment of a path that has more than one.
func topDir(rel string) (string, bool) {
	top, _, nested := strings.Cut(rel, "/")
	return top, nested
}

// classifyYAML is the playbook, task and vars logic that stays code because it computes the
// playbook set: a playbook checks itself; a task or vars file checks every playbook whose text
// names its basename (one level), and says so when none does.
func (s *session) classifyYAML(ctx context.Context, rel string) error {
	body, err := os.ReadFile(filepath.Join(s.root, rel))
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", rel, err)
	}
	if isPlaybookText(string(body)) {
		s.plan.add("ansible-syntax", rel, "")
		s.plan.add("ansible-patterns", "", "")
		s.plan.add("docs", "", "")
		s.plan.covered[rel] = true
		return nil
	}
	top, nested := topDir(rel)
	if !nested || !slices.Contains(ansibleDirs, top) {
		return nil
	}
	s.plan.add("ansible-patterns", "", "")
	s.plan.covered[rel] = true
	if top == "playbooks" {
		s.plan.add("docs", "", "")
	}
	return s.checkImporters(ctx, rel)
}

// classifyDeletedYAML is a deleted play, task or vars file: a playbook that still imports it no
// longer parses (ansible-playbook --syntax-check fails on an import it cannot find), so the
// playbooks that name it are checked (SPEC-qa-changed B57).
func (s *session) classifyDeletedYAML(ctx context.Context, rel string) error {
	if top, nested := topDir(rel); !nested || !slices.Contains(ansibleDirs, top) {
		return nil
	}
	s.plan.covered[rel] = true
	return s.checkImporters(ctx, rel)
}

// checkImporters plans the syntax check of every playbook whose text names the file's basename
// (one level), and says so when none does.
func (s *session) checkImporters(ctx context.Context, rel string) error {
	playbooks, err := s.allPlaybooks(ctx)
	if err != nil {
		return err
	}
	base := filepath.Base(rel)
	named := 0
	for _, pb := range playbooks {
		text, err := os.ReadFile(filepath.Join(s.root, pb))
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", pb, err)
		}
		if strings.Contains(string(text), base) {
			s.plan.add("ansible-syntax", pb, "")
			named++
		}
	}
	if named == 0 {
		s.plan.notes = append(s.plan.notes, fmt.Sprintf("%s: no playbook names '%s', so no ansible-syntax target (patterns gate only)", rel, base))
	}
	return nil
}

// allPlaybooks is every tracked, non-excluded YAML file that is a playbook, computed once.
func (s *session) allPlaybooks(ctx context.Context) ([]string, error) {
	if s.playbooksLoaded {
		return s.playbooks, nil
	}
	out, err := s.git(ctx, "ls-files", "-z", "--", "*.yml", "*.yaml")
	if err != nil {
		return nil, fmt.Errorf("cannot list the playbooks: %w", err)
	}
	for _, f := range nulList(out) {
		if s.trees.shell.excludes(f) {
			continue
		}
		text, err := os.ReadFile(filepath.Join(s.root, f))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cannot read %s: %w", f, err)
		}
		if isPlaybookText(string(text)) {
			s.playbooks = append(s.playbooks, f)
		}
	}
	s.playbooksLoaded = true
	return s.playbooks, nil
}

// addUnitTests adds the unit test module a Python file implies: a test file is its own
// module; helpers/x/y.py has the mirror tests/helpers/x/test_y.py, and a note when it is absent.
func (s *session) addUnitTests(rel string) {
	base := filepath.Base(rel)
	switch {
	case globMatch("tests/helpers/"+star+"/test_"+star+".py", rel) || globMatch("tests/helpers/test_"+star+".py", rel):
		s.plan.add("unit-tests", moduleName(rel), "")
	case globMatch("helpers/"+star+".py", rel):
		mirror := filepath.Join(filepath.Dir(filepath.Join("tests", rel)), "test_"+base)
		if regular, err := isRegular(filepath.Join(s.root, mirror)); err == nil && regular {
			s.plan.add("unit-tests", moduleName(mirror), "")
		} else if base != "__init__.py" {
			s.plan.notes = append(s.plan.notes, fmt.Sprintf("%s: no mirrored unit test (%s)", rel, mirror))
		}
	}
}

func moduleName(rel string) string {
	return strings.ReplaceAll(strings.TrimSuffix(rel, ".py"), "/", ".")
}
