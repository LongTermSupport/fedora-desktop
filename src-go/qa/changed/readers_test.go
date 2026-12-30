package changed

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const rootedTest = "import pathlib\nREPO_ROOT = pathlib.Path(__file__).resolve().parents[3]\n"

// readersPlan runs the test-reader selection over the world for the changed files.
func (w *world) readersPlan(existing []string, deleted ...string) *plan {
	w.t.Helper()
	s := w.session()
	s.plan.existing, s.plan.deleted = existing, deleted
	if err := s.selectReaders(); err != nil {
		w.t.Fatal(err)
	}
	return s.plan
}

// The instance of issue 334's last comment: a helper test read the ccy Dockerfile, which no
// routing row sent to it, so the diff gate never ran it.
func TestADockerfileChangeSelectsTheHelperTestThatReadsIt(t *testing.T) {
	w := newWorld(t)
	writeFile(t, w.root, "files/var/local/claude-yolo/Dockerfile", "FROM x\n")
	writeFile(t, w.root, "tests/helpers/pingbus/test_bundle.py", rootedTest+
		"def test_gate():\n    dockerfile = (REPO_ROOT / \"files\" / \"var\" / \"local\" / \"claude-yolo\" / \"Dockerfile\").read_text()\n")
	writeFile(t, w.root, "tests/helpers/pingbus/test_other.py", rootedTest+"X = REPO_ROOT / \"docs\" / \"other.md\"\n")
	p := w.readersPlan([]string{"files/var/local/claude-yolo/Dockerfile"})
	if got := p.items(unitTestsID); !reflect.DeepEqual(got, []string{"tests.helpers.pingbus.test_bundle"}) {
		t.Fatalf("unit-tests: %v", got)
	}
	if !p.covered["files/var/local/claude-yolo/Dockerfile"] {
		t.Fatal("the Dockerfile a test reads is not covered")
	}
	if !slices.ContainsFunc(p.notes, func(n string) bool {
		return strings.Contains(n, "tests.helpers.pingbus.test_bundle") && strings.Contains(n, "files/var/local/claude-yolo/Dockerfile")
	}) {
		t.Fatalf("no note says why: %q", p.notes)
	}
}

func TestAFileATestNamesLiterallyOrThroughAConstantSelectsIt(t *testing.T) {
	w := newWorld(t)
	writeFile(t, w.root, "tests/helpers/gitleaks_config/test_rule.py", rootedTest+"PINS = \".qa-versions\"\npinned = (REPO_ROOT / PINS).read_text()\n")
	writeFile(t, w.root, "tests/helpers/x/test_scratch.py", "def test(tmp):\n    (tmp / \".qa-versions\").write_text(\"x\")\n    open(\".qa-versions\")\n")
	writeFile(t, w.root, "tests/helpers/agent_bus/test_member_docs.py", "DOC = \"docs/agent-bus.md\"\n")
	writeFile(t, w.root, "tests/helpers/agent_bus/test_unrelated.py",
		"\"\"\"Cites docs/agent-bus.md in prose only.\"\"\"\n# docs/agent-bus.md\nX = \"docs/agent-bus.mdx\", \"agent-bus.md\"\n")
	p := w.readersPlan([]string{".qa-versions", "docs/agent-bus.md"})
	want := []string{"tests.helpers.agent_bus.test_member_docs", "tests.helpers.gitleaks_config.test_rule"}
	if got := slices.Sorted(slices.Values(p.items(unitTestsID))); !reflect.DeepEqual(got, want) {
		t.Fatalf("unit-tests: %v, want %v", got, want)
	}
}

func TestAPlanTestThatReadsAChangedFileRunsThePlanTestsGate(t *testing.T) {
	w := newWorld(t)
	writeFile(t, w.root, "CLAUDE/Plan/00123-x/test_check.py", "import pathlib\nPLAN = pathlib.Path(__file__).resolve().parent\nREPO = PLAN.parents[2]\nT = REPO / \"tasks\" / \"a.yml\"\n")
	writeFile(t, w.root, "CLAUDE/Plan/Completed/00001-y/test_old.py", "\"\"\"docs/b.md\"\"\"\n")
	if p := w.readersPlan([]string{"docs/b.md"}); p.has("plan-tests") {
		t.Fatal("a file only a completed plan's test reads ran the plan tests")
	}
	p := w.readersPlan(nil, "tasks/a.yml")
	if !p.has("plan-tests") || p.has(unitTestsID) {
		t.Fatalf("checks: %v", keys(p))
	}
}

func TestATestIsNotSelectedByItsOwnPath(t *testing.T) {
	w := newWorld(t)
	writeFile(t, w.root, "tests/helpers/x/test_self.py", "\"\"\"tests/helpers/x/test_self.py\"\"\"\n")
	if p := w.readersPlan([]string{"tests/helpers/x/test_self.py"}); p.has(unitTestsID) {
		t.Fatalf("selected by its own path: %v", p.items(unitTestsID))
	}
}

func TestNoTestTreeSelectsNothing(t *testing.T) {
	w := newWorld(t)
	if p := w.readersPlan([]string{"docs/a.md"}); p.has(unitTestsID) || p.has("plan-tests") {
		t.Fatalf("checks: %v", keys(p))
	}
}

// maxDocReaders bounds the helper test modules one real markdown file may select: a docs-only
// change runs the few tests that read the doc, never the whole suite or the plan-tests gate.
const maxDocReaders = 12

func TestARealDocChangeSelectsOnlyTheFewTestsThatReadIt(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	var docs []string
	for _, pattern := range []string{"*.md", "docs/*.md", "CLAUDE/*.md", "helpers/*.md", ".claude/rules/*.md"} {
		found, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range found {
			rel, err := filepath.Rel(root, f)
			if err != nil {
				t.Fatal(err)
			}
			docs = append(docs, filepath.ToSlash(rel))
		}
	}
	if len(docs) < 20 {
		t.Fatalf("found only %d markdown files under %s", len(docs), root)
	}
	s := &session{root: root, plan: &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}}
	readers, err := s.loadTestReaders()
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range docs {
		var modules []string
		for _, r := range readers {
			switch {
			case !r.reads(doc):
			case r.module == "":
				t.Errorf("a change to %s alone runs the plan-tests gate (%s reads it)", doc, r.rel)
			default:
				modules = append(modules, r.module)
			}
		}
		if len(modules) > maxDocReaders {
			t.Errorf("a change to %s alone selects %d helper test modules (over %d): %v", doc, len(modules), maxDocReaders, modules)
		}
	}
}

// Issue 625: the test readers cost a lex of every Python test module, and a test that routes many
// files built that for each one. A session given its readers selects from them and walks nothing.
func TestASessionGivenItsReadersSelectsFromThemAndDoesNotWalkTheTree(t *testing.T) {
	w := newWorld(t)
	writeFile(t, w.root, "docs/a.md", "x\n")
	writeFile(t, w.root, "tests/helpers/ondisk/test_ondisk.py", rootedTest+"X = REPO_ROOT / \"docs\" / \"a.md\"\n")
	s := w.session()
	s.readers = []testReader{{rel: "tests/helpers/given/test_given.py", module: "tests.helpers.given.test_given", mentions: map[string]bool{"docs/a.md": true}}}
	s.readersLoaded = true
	s.plan.existing = []string{"docs/a.md"}
	if err := s.selectReaders(); err != nil {
		t.Fatal(err)
	}
	if got := s.plan.items(unitTestsID); !reflect.DeepEqual(got, []string{"tests.helpers.given.test_given"}) {
		t.Fatalf("unit-tests %v, want only the given reader (the tree was walked)", got)
	}
}

// The readers the route checks share must be the real tree's: a wrong root would leave every route
// check green on readers that read nothing (go-qa-ci's mutant on issue 625).
func TestTheSharedRealTreeReadersAreTheRealTreesAndARootWithoutTheirTestsIsRefused(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	readers, err := loadRealTreeReaders(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(readers, func(r testReader) bool { return r.module == knownRealReaderModule }) {
		t.Fatalf("the real tree's readers lack %s", knownRealReaderModule)
	}
	if _, err := loadRealTreeReaders(t.TempDir()); err == nil {
		t.Fatal("a root with no helper tests was accepted as the real tree")
	}
}

// The real tree: issue 334's instances select the modules that read the changed file.
func TestTheRealTestsThatReadAChangedFileAreSelected(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		".qa-versions":      "tests.helpers.gitleaks_config.test_config_as_written_rule",
		"docs/agent-bus.md": "tests.helpers.agent_bus.test_member_docs",
	}
	for changed, module := range cases {
		s := &session{root: root, plan: &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}}
		s.plan.existing = []string{changed}
		if err := s.selectReaders(); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(s.plan.items(unitTestsID), module) {
			t.Errorf("a change to %s alone does not select %s: %v", changed, module, s.plan.items(unitTestsID))
		}
	}
}
