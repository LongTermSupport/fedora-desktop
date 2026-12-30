package changed

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// treeWalker is a package whose tests walk trees of the checkout, so no Go source names the files
// they read and the scans of goPathMentions and goreads_test.go cannot see the reader.
type treeWalker struct {
	pkg   string
	test  string // the file that walks
	reads func(rel string) bool
}

func under(rel string, tops ...string) bool {
	return slices.ContainsFunc(tops, func(top string) bool { return rel == top || strings.HasPrefix(rel, top+"/") })
}

func hasPart(rel string, names ...string) bool {
	return slices.ContainsFunc(strings.Split(rel, "/"), func(part string) bool { return slices.Contains(names, part) })
}

func isYAML(rel string) bool { return path.Ext(rel) == ".yml" || path.Ext(rel) == ".yaml" }

// keptOutOfGates is a tracked file of a tree scripts/qa-trees.tsv keeps out of the gates.
func keptOutOfGates(rel string) bool {
	return under(rel, ".claude/ccy", ".claude/hooks", ".claude/skills", ".claude/init.sh", ".claude/provision.sh",
		"CLAUDE/Plan/mkplan.bash", "CLAUDE/core", ".semgrep")
}

// treeWalkers says what each walk opens, in the walker's own terms. A change under src-go reaches
// go-qa without a row, so those files are not judged here.
var treeWalkers = []treeWalker{
	{"qa/ansible", "qa/ansible/probecensus_test.go", func(rel string) bool {
		return under(rel, "files") && path.Ext(rel) == ".j2" ||
			under(rel, "playbooks", "tasks", "vars", "environment") && isYAML(rel) && !hasPart(rel, "host_vars")
	}},
	{"internal/matrixclientguards", "internal/matrixclientguards/guards_test.go", func(rel string) bool {
		return under(rel, "helpers", "files", "scripts", "tasks", "playbooks", "run.bash") &&
			!hasPart(rel, "vendor", "testdata", "node_modules", "__pycache__") && !strings.HasPrefix(rel, "scripts/test-")
	}},
	{"qa/extractedtrees", "qa/extractedtrees/readers_test.go", func(rel string) bool {
		return under(rel, "playbooks", "tasks", "vars", "files", "helpers", "scripts", "tests", "CLAUDE/Plan",
			".github", ".claude/hooks", "extensions", "run.bash", "vault.bash") &&
			!under(rel, "CLAUDE/Plan/Completed") && !hasPart(rel, "node_modules", "__pycache__") && path.Ext(rel) != ".md"
	}},
	{"qa/toolchain", "qa/toolchain/provisionedgo_test.go", func(rel string) bool {
		return isYAML(rel) && !hasPart(rel, ".claude", "vendor", "testdata", "node_modules")
	}},
	{"qa/pushgate", "qa/pushgate/pushgate_test.go", func(rel string) bool {
		return slices.Contains([]string{".md", ".bash", ".sh", ".yml", ".yaml", ".j2"}, path.Ext(rel)) &&
			!hasPart(rel, "vendor") && (!under(rel, "CLAUDE/Plan") || !hasPart(rel, "JOURNAL")) &&
			(!under(rel, ".semgrep") || path.Ext(rel) == ".yml")
	}},
	{"internal/checkoutguards", "internal/checkoutguards/staticunits_test.go", func(rel string) bool {
		return strings.Contains(path.Base(rel), ".service") || strings.Contains(rel, ".service.d/")
	}},
	{"internal/checkoutguards", "internal/checkoutguards/unitsandbox_test.go", func(rel string) bool {
		return !under(rel, ".claude") && path.Ext(rel) != ".md"
	}},
	{"internal/consumer", "internal/consumer/plays_test.go", func(rel string) bool {
		return under(path.Dir(rel), "playbooks/imports/optional/common", "playbooks/imports/optional/hardware-specific") &&
			path.Ext(rel) == ".yml"
	}},
	{"internal/watchlist", "internal/watchlist/runs_test.go", func(rel string) bool { return under(rel, "CLAUDE/WatchlistRuns") }},
	{"qa/bashlimits", "qa/bashlimits/trees_test.go", keptOutOfGates},
	{"qa/ghscopes", "qa/ghscopes/trees_test.go", keptOutOfGates},
	{"qa/deployeddrift", "qa/deployeddrift/review_test.go", func(rel string) bool {
		return under(rel, "playbooks") && path.Ext(rel) == ".yml"
	}},
	{"qa/commandclass", "qa/commandclass/commandclass_test.go", func(rel string) bool {
		return under(rel, "playbooks", "tasks") && isYAML(rel)
	}},
	{"qa/ansible", "qa/ansible/installershell_test.go", func(rel string) bool {
		return under(rel, "fedora-install") && slices.Contains([]string{".bash", ".sh", ".cfg"}, path.Ext(rel))
	}},
	{"qa/ansible", "qa/ansible/catalogue_test.go", func(rel string) bool {
		dir := path.Dir(rel)
		return path.Ext(rel) == ".md" && (dir == "CLAUDE" || dir == "docs" || path.Dir(dir) == "docs")
	}},
	{"qa/ansible", "qa/ansible/deployedverb_test.go", func(rel string) bool {
		return under(rel, "tests/fixtures/ansible-deployed-command-verb-unchecked") && path.Ext(rel) == ".yml"
	}},
	// pin: passes before and after. No test fails without this row; with it, the walk test
	// holds the routing for these files.
	{"qa/toolchain", "qa/toolchain/galaxypins_test.go", func(rel string) bool {
		base := path.Base(rel)
		switch {
		case strings.HasPrefix(base, "requirements") && isYAML(rel), strings.Contains(base, "Dockerfile"):
			return true
		case path.Ext(base) == ".bash" || path.Ext(base) == ".sh":
			return !strings.HasPrefix(base, "test-") && !strings.HasPrefix(rel, "tests/")
		}
		return path.Dir(rel) == ".github/workflows" && isYAML(rel)
	}},
	{"qa/toolchain", "qa/toolchain/pins_test.go", func(rel string) bool { return path.Dir(rel) == ".github/workflows" && isYAML(rel) }},
	{"qa/toolchain", "qa/toolchain/releaseworkflow_test.go", func(rel string) bool {
		return under(rel, ".github/actions") && path.Base(rel) == "action.yml"
	}},
	{"qa/internal/semgrepreport", "qa/internal/semgrepreport/report_test.go", func(rel string) bool {
		return path.Dir(rel) == ".semgrep" && path.Ext(rel) == ".yml"
	}},
	{"qa/all", "qa/all/real_table_test.go", func(rel string) bool {
		return path.Dir(rel) == "scripts" && strings.HasPrefix(path.Base(rel), "qa-") && path.Ext(rel) == ".bash"
	}},
	{"qa/all", "qa/all/spectags_test.go", func(rel string) bool { return path.Base(rel) == "SPEC-qa-all.md" }},
	{"qa/changed", "qa/changed/spectags_test.go", func(rel string) bool { return path.Base(rel) == "SPEC-qa-changed.md" }},
	{"qa/changed", "qa/changed/readers_test.go", func(rel string) bool {
		return under(rel, "tests/helpers", "CLAUDE/Plan") && path.Ext(rel) == ".py"
	}},
	{"qa/changed", "qa/changed/realtree_test.go", func(rel string) bool {
		return under(rel, ".semgrep", "files/home/.local/share/vmtest") || under(rel, "CLAUDE/Plan") && path.Ext(rel) == ".bash"
	}},
	{"qa/cmd/qa-vmtest-manifest", "qa/cmd/qa-vmtest-manifest/main_test.go", func(rel string) bool {
		return under(rel, "helpers/vmtest", "files/home/.local/share/vmtest", "playbooks/imports/optional")
	}},
	{"qa/gates", "qa/gates/isolation_test.go", func(rel string) bool { return path.Dir(rel) == "files/home/.local/bin" }},
	{"qa/internal/repofiles", "qa/internal/repofiles/repofiles_test.go", func(string) bool { return true }},
}

func TestEveryFileATreeWalkReadsRunsTheWalkingTest(t *testing.T) {
	t.Parallel()
	s := realSession(t)
	files := publishedUnder(t, s.root, ".")
	kept := s.plan
	defer func() { s.plan = kept }()
	judged, missed := make([]int, len(treeWalkers)), make([][]string, len(treeWalkers))
	for _, rel := range files {
		info, err := os.Lstat(filepath.Join(s.root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if under(rel, "src-go") || !info.Mode().IsRegular() {
			continue // no walk opens a symlink
		}
		planFor(t, s, rel)
		for i, w := range treeWalkers {
			if !w.reads(rel) {
				continue
			}
			judged[i]++
			if s.plan.checks["go"] == nil || !runsPackage(s.plan, w.pkg) {
				missed[i] = append(missed[i], rel)
			}
		}
	}
	for i, w := range treeWalkers {
		if judged[i] == 0 {
			t.Errorf("%s: no file it reads was judged: the walk's scope here is out of date", w.test)
		}
		if n := len(missed[i]); n > 0 {
			t.Errorf("%s walks %d files, and a change to %d of them does not run it (scripts/qa-routing.tsv), the first: %v",
				w.test, judged[i], n, missed[i][:min(3, n)])
		}
	}
}

// The routing tests judge the name of every file, so a name that comes or goes runs them, whatever
// the file is, and an edit of the same file does not.
func TestAnAddedOrDeletedFileRunsTheTestsThatJudgeNames(t *testing.T) {
	s := realSession(t)
	kept := s.plan
	defer func() { s.plan = kept }()
	const rel, judge = "docs/README.md", "qa/changed"
	for name, c := range map[string]struct {
		files collected
		runs  bool
	}{
		"added":   {collected{existing: []string{rel}, added: []string{rel}}, true},
		"deleted": {collected{deleted: []string{rel}}, true},
		"edited":  {collected{existing: []string{rel}}, false},
	} {
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(context.Background(), c.files); err != nil {
			t.Fatal(err)
		}
		if got := runsPackage(s.plan, judge); got != c.runs {
			t.Errorf("%s: runs %s: %v, want %v", name, judge, got, c.runs)
		}
	}
}

// planFor sets s.plan to what a change to rel alone runs.
func planFor(t *testing.T, s *session, rel string) {
	t.Helper()
	s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
	if err := s.classify(context.Background(), collected{existing: []string{rel}}); err != nil {
		t.Fatal(err)
	}
}

// A package that names a file only a walked row matches is not named on that row, so some other
// row must run it for the file.
func TestEveryPackageThatNamesAWalkedFileRunsForIt(t *testing.T) {
	t.Parallel()
	s := realSession(t)
	published := map[string]bool{}
	for _, rel := range publishedUnder(t, s.root, ".") {
		info, err := os.Lstat(filepath.Join(s.root, rel))
		if err != nil {
			t.Fatal(err)
		}
		published[rel] = info.Mode().IsRegular() // no walk opens a symlink
	}
	kept := s.plan
	defer func() { s.plan = kept }()
	judged := 0
	for pkg, paths := range goPathMentions(t, "../..") {
		if _, ok := goMentionsOnlyPackages[pkg]; ok {
			continue
		}
		slices.Sort(paths)
		for _, rel := range slices.Compact(paths) {
			_, mentionOnly := goMentionsOnly[[2]string{pkg, rel}]
			if mentionOnly || !published[rel] || under(rel, "src-go") || !walkedRowMatches(s.routing, rel) {
				continue
			}
			judged++
			planFor(t, s, rel)
			if s.plan.checks["go"] == nil || !runsPackage(s.plan, pkg) {
				t.Errorf("%s names %s, which a walked row matches, and no row runs the package for it: add one to scripts/qa-routing.tsv", pkg, rel)
			}
		}
	}
	if judged == 0 {
		t.Error("no package names a file a walked row matches: this test judged nothing")
	}
}

func walkedRowMatches(r *routing, rel string) bool {
	return slices.ContainsFunc(r.also, func(rl rule) bool {
		return rl.walked && slices.ContainsFunc(rl.m.globs, func(g string) bool { return globMatch(g, rel) })
	})
}

// listsFiles is whether a test file itself walks a tree, reads a directory, globs or asks git for a
// file list, so it may read files no source names. A list made by a function it calls is not seen.
func listsFiles(body string) bool {
	return slices.ContainsFunc([]string{".WalkDir(", "filepath.Walk(", ".ReadDir(", ".Glob(", `"ls-files"`}, func(call string) bool {
		return strings.Contains(body, call)
	})
}

// A test that lists files is in treeWalkers, or in ownTreeWalkers with the tree it lists, so a new
// one cannot read the checkout unrouted.
func TestEveryTestThatListsFilesSaysWhatItLists(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, rel := range publishedUnder(t, root, "src-go") {
		if !strings.HasSuffix(rel, "_test.go") || hasPart(rel, "vendor", "testdata") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(rel, "src-go/")
		if !listsFiles(string(body)) {
			continue
		}
		seen[name] = true
		_, own := ownTreeWalkers[name]
		if !own && !slices.ContainsFunc(treeWalkers, func(w treeWalker) bool { return w.test == name }) {
			t.Errorf("%s lists files: name what it reads in treeWalkers, or its own tree in ownTreeWalkers", name)
		}
	}
	for name := range ownTreeWalkers {
		if !seen[name] {
			t.Errorf("%s lists no files any more: remove its row", name)
		}
	}
}

// ownTreeWalkers are the tests that list files a row need not route to them, each with what it lists.
var ownTreeWalkers = map[string]string{
	"qa/internal/gittree/gittree_test.go":          "no files: it reads the words of a command it does not run",
	"qa/toolchain/ccyimagego_test.go":              "every go.mod, and src-go holds all of them",
	"internal/bus/declare/parity_test.go":          "the parity fixtures under src-go",
	"internal/consumer/app_test.go":                "the runtime directory the test makes",
	"internal/convert/app_test.go":                 "the scratch directory the test makes",
	"internal/ghaccount/app_test.go":               "the scratch home the test makes",
	"internal/histclean/histclean_test.go":         "the scratch directory the test makes",
	"internal/lightning/lightning_test.go":         "the scratch home the test makes",
	"internal/lightning/restart_test.go":           "a file system in memory",
	"internal/lightning/watch/guard_test.go":       "the scratch log directory the test makes",
	"internal/lightning/watch/tripwire_test.go":    "the scratch log directory the test makes",
	"internal/lightning/watch/watch_test.go":       "the scratch log directory the test makes",
	"internal/metadeploy/app_test.go":              "the scratch checkout the test makes",
	"internal/reclaim/world_test.go":               "the scratch home the test makes",
	"internal/toolrange/switch_test.go":            "the runtime directory the test makes",
	"internal/vmtest/fetch_test.go":                "the scratch image directory the test makes",
	"internal/vmtest/probe_test.go":                "the scratch directory the test makes",
	"qa/all/report_test.go":                        "the report directory the test makes",
	"qa/ansible/managedblock_test.go":              "its fixtures, routed with tests/fixtures",
	"qa/cmd/qa-private-names/main_test.go":         "the scratch directory the test makes",
	"qa/helpertests/run_test.go":                   "a file system in memory",
	"qa/plantests/run_test.go":                     "the scratch directory the test makes",
	"qa/python/check_test.go":                      "the scratch directory the test makes",
	"qa/rules/repoboundary_test.go":                "src-go",
	"internal/helpcheck/helpcheck_test.go":         "src-go, and the sandbox a command ran in",
	"internal/importrewrite/importrewrite_test.go": "its fixture module, which its package holds",
	"internal/reclaim/buildtrees_test.go":          "the scratch home the test makes",
	"internal/reclaim/scenarios_test.go":           "the scratch home the test makes",
	"internal/watchlist/help_test.go":              "the scratch root the test makes",
	"qa/ansible/pinnednotbuilt_test.go":            "the plays and task files, with probecensus_test.go's walk",
	"qa/ansiblesyntax/helpers_test.go":             "the scratch repository the test makes",
	"qa/bash/helpers_test.go":                      "the scratch repository the test makes",
	"qa/bashlimits/gitrun_test.go":                 "a scripted git answer, and the scratch directory the test makes",
	"qa/internal/judgedrun/judgedrun_test.go":      "no files: it reads the words of a command it does not run",
	"qa/changed/checks_test.go":                    "the mirror the test makes",
	"qa/changed/fixturerouting_test.go":            "the fixtures its own rows route",
	"qa/changed/golden_test.go":                    "the mirror the test makes",
	"qa/changed/goreads_test.go":                   "src-go",
	"qa/changed/walkers_test.go":                   "the checkout's file names, to judge the routing table",
	"qa/extractedtrees/table_test.go":              "whether a moved tree holds a file, with readers_test.go's walk",
	"qa/ghscopes/run_test.go":                      "a scripted git answer",
	"qa/js/helpers_test.go":                        "the scratch repository the test makes",
	"qa/patterns/helpers_test.go":                  "the scratch repository the test makes",
	"qa/patterns/run_test.go":                      "a scripted git answer",
	"qa/python/helpers_test.go":                    "the scratch repository the test makes",
	"qa/rules/repoboundary_tags_test.go":           "src-go",
}
