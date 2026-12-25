package changed

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/commandclass"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/gates"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// These tests read the repository's own tables: they are what catches a hand edit that leaves
// the data or the registry disagreeing.

func TestTheRealRoutingTableLoads(t *testing.T) {
	r, err := loadRouting(filepath.Join(realScripts, "qa-routing.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	for _, gate := range r.perFileGates {
		if _, err := os.Stat(filepath.Join(realScripts, gate+".bash")); err != nil {
			t.Errorf("per-file gate %s is not a script: %v", gate, err)
		}
	}
}

func TestEveryDeployedCommandHasASuiteRowAndEverySuiteIsRunByQAAll(t *testing.T) {
	r, err := loadRouting(filepath.Join(realScripts, "qa-routing.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	population, err := loadPopulation(realScripts, r.perFileGates)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := loadGoRows(filepath.Join(realScripts, "go-binary-suites.tsv"), population)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, row := range rows {
		have[row.command] = true
	}
	commands, err := os.ReadDir("../../cmd")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range commands {
		if c.IsDir() && !have[c.Name()] {
			t.Errorf("src-go/cmd/%s is built and deployed but has no row in scripts/go-binary-suites.tsv", c.Name())
		}
	}
}

func TestThePopulationHoldsTheSuitesAFreshReaderWouldExpect(t *testing.T) {
	r, err := loadRouting(filepath.Join(realScripts, "qa-routing.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	population, err := loadPopulation(realScripts, r.perFileGates)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"test-qa-changed.bash", "test-qa-docs-exit-codes.bash"} {
		found := false
		for _, name := range population {
			found = found || name == want
		}
		if !found {
			t.Errorf("%s missing from the population %v", want, population)
		}
	}
	for _, name := range population {
		for _, gate := range r.perFileGates {
			if name == gate+".bash" {
				t.Errorf("per-file gate %s is in the population", gate)
			}
		}
	}
}

func TestRoutingAndShellcheckArgumentsMatchTheGatesTheyDuplicate(t *testing.T) {
	gate, err := os.ReadFile(filepath.Join(realScripts, "..", "src-go", "qa", "bash", "shellcheck.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gate), `d.level == "error" || d.level == "warning"`) {
		t.Errorf("the shell gate no longer gates on error and warning; qa-changed's %s has drifted", shellcheckSeverity)
	}
	if !strings.Contains(string(gate), `"--external-sources"`) {
		t.Errorf("the shell gate no longer follows sources; qa-changed's %s has drifted", shellcheckFollow)
	}
	if !strings.Contains(readReal(t, "qa-patterns.bash"), ".semgrep/bash-conventions.yml") {
		t.Error("qa-patterns.bash no longer uses .semgrep/bash-conventions.yml; qa-changed's copy has drifted")
	}
}

// qa-changed treats a suite that exits 0 without a "passed: <n>" line as having proved
// nothing, so a suite it can select must print one. This reads each suite's source (it runs
// nothing) for a printed "passed: <counter>" line.
func TestEverySelectableSuitePrintsTheCanonicalCountLine(t *testing.T) {
	r, err := loadRouting(filepath.Join(realScripts, "qa-routing.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	population, err := loadPopulation(realScripts, r.perFileGates)
	if err != nil {
		t.Fatal(err)
	}
	printsCount := regexp.MustCompile(`passed:[[:space:]]*(%[ds]|[$][{(]?[A-Za-z_])`)
	rows, err := rowsByScript(realScripts)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range population {
		if !strings.HasPrefix(name, "test-") || !slices.ContainsFunc(rows[name], func(g gates.Gate) bool {
			return slices.ContainsFunc(g.Readers, func(r gates.Reader) bool { return r.Detail == nil })
		}) {
			continue
		}
		text, err := os.ReadFile(filepath.Join(realScripts, name))
		if err != nil {
			t.Fatal(err)
		}
		if !printsCount.Match(text) {
			t.Errorf("%s can be selected by qa-changed but prints no 'passed: <n> failed: <m>' line, so qa-changed would call it a suite that proved nothing", name)
		}
	}
}

// A change to the cc launcher must not select the suites that only contain "cc" inside a word.
func TestACcChangeDoesNotSelectScriptsThatOnlyHaveCcInsideAWord(t *testing.T) {
	for _, name := range []string{"qa-nokill-containerwatch.bash", "qa-vmtest-manifest.bash", "qa-version-pins.bash"} {
		if namesFile(readReal(t, name), "files/var/local/claude-yolo/cc") {
			t.Errorf("%s is selected by a cc change only through a word that contains cc", name)
		}
	}
}

// Every input of the toolchain gate, routed by the real table, runs the toolchain check and is
// covered by something (SPEC-qa-toolchain).
func TestTheRealRoutingSendsEveryToolchainInputToTheToolchainCheck(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		".qa-versions", "src-go/go.mod", "scripts/qa-toolchain.bash", "scripts/lib/go-tool.bash",
		"src-go/qa/toolchain/versions.go", "src-go/qa/cmd/qa-toolchain/main.go",
	} {
		checkSemgrepRoute(t, root, rel, "check:toolchain")
	}
}

// A workflow is read by a Go test (toolchain's TestEveryWorkflowSetsUpTheGoFloor), so the real
// table sends it to the go check and counts it covered.
func TestTheRealRoutingSendsAWorkflowToTheGoCheck(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	checkSemgrepRoute(t, root, ".github/workflows/qa.yml", "check:go")
}

// goPathLiteral is a Go string literal that names a repository path outside src-go/, from the
// repository root or relative to a test's package directory (leading ../ steps).
var goPathLiteral = regexp.MustCompile(`"(?:\.\./)*((?:docs|files|helpers|playbooks|tasks|vars|tests|CLAUDE|scripts|extensions|\.github)/[^"\\]*)"`)

// goJoinPath is a filepath.Join or path.Join whose leading arguments are string literals, the
// form a test uses to name a fixture from its package directory ("..", "..", "tests",
// "fixtures", "x"). goJoinLiteral is one of those literals.
var (
	goJoinPath    = regexp.MustCompile(`(?:filepath|path)\.Join\(\s*((?:"[^"\\]*"\s*,\s*)*"[^"\\]*")`)
	goJoinLiteral = regexp.MustCompile(`"([^"\\]*)"`)
	goTopDirs     = regexp.MustCompile(`^(?:docs|files|helpers|playbooks|tasks|vars|tests|CLAUDE|scripts|extensions|\.github)/`)
)

// goJoinedPaths is each repository path outside src-go/ that a Join of literals in body builds,
// its leading ../ steps dropped.
func goJoinedPaths(body string) []string {
	var out []string
	for _, m := range goJoinPath.FindAllStringSubmatch(body, -1) {
		var parts []string
		for _, lit := range goJoinLiteral.FindAllStringSubmatch(m[1], -1) {
			if lit[1] == ".." && len(parts) == 0 {
				continue
			}
			parts = append(parts, lit[1])
		}
		if joined := path.Join(parts...); goTopDirs.MatchString(joined) {
			out = append(out, joined)
		}
	}
	return out
}

// goMentionsOnlyPackages name routed paths without reading the real files, whatever the path, with
// why. The routing tests name every routed path as a sample; the only real files they read are the
// routing tables, whose rows run the whole Go gate.
var goMentionsOnlyPackages = map[string]string{
	"qa/changed": "names routed paths as routing samples",
}

// goMentionsOnly are a package and a path it names without reading the real file, with why. Each
// entry is one path, so a later test of the package that does read a routed file is still caught.
var goMentionsOnly = map[[2]string]string{
	{"qa/ccyversionbase", "files/var/local/claude-yolo/claude-yolo"}:             "the version gate reads it from git at a revision; its tests fake git",
	{"qa/ccyversionbase", "files/var/local/claude-yolo/Dockerfile"}:              "the version gate reads it from git at a revision; its tests fake git",
	{"qa/teamchatseparate", "files/var/local/claude-yolo/claude-yolo"}:           "a scope sample; the real tree is read by the gate, not this package's tests",
	{"qa/teamchatseparate", "files/etc/systemd/system/teamchat-server@.service"}: "a scope sample of a file that does not exist",
	{"qa/teamchatseparate", "vars/golang.yml"}:                                   "an allowlist entry, read by the gate over the real tree, not by this package's tests",
	{"qa/cmd/qa-stdin-wait", "helpers/stdin_text/stdin_text.py"}:                 "written into a scratch tree by the test",
	{"qa/cmd/qa-boot-hold", "files/bad.service"}:                                 "written into a scratch tree by the test",
	{"qa/cmd/qa-boot-hold", "files/good.service"}:                                "written into a scratch tree by the test",
	{"qa/cmd/qa-notice-stack", "files/bad.service"}:                              "written into a scratch tree by the test",
	{"qa/cmd/qa-notice-stack", "files/good.service"}:                             "written into a scratch tree by the test",
	{"qa/cmd/qa-exit-count", "tools/bad.py"}:                                     "written into a scratch tree by the test",
	{"qa/cmd/qa-exit-count", "tools/good.py"}:                                    "written into a scratch tree by the test",
	{"qa/cmd/qa-statvfs-size", "tools/bad.py"}:                                   "written into a scratch tree by the test",
	{"qa/cmd/qa-statvfs-size", "tools/good.py"}:                                  "written into a scratch tree by the test",
	{"qa/cmd/qa-path-run-import", "tools/bad.py"}:                                "written into a scratch tree by the test",
	{"qa/cmd/qa-path-run-import", "tools/nomain.py"}:                             "written into a scratch tree by the test",
	{"qa/cmd/qa-path-run-import", "tools/bootstrapped.py"}:                       "written into a scratch tree by the test",
	{"qa/internal/semgrepreport", "helpers/pingbus/cli.py"}:                      "an exclude-glob sample",
	{"qa/internal/semgrepreport", "helpers/stdin_text/stdin_text.py"}:            "an exclude-glob sample",
	{"qa/internal/semgrepreport", "helpers/stdin_text/sub/deeper.py"}:            "an exclude-glob sample",
	{"qa/bashlimits", "tests/fixtures/x.bash"}:                                   "an entry of an in-memory tree, no real fixture",
	{"qa/sttrules", "tests/fixtures/f.py"}:                                       "an entry of an in-memory tree, no real fixture",
	{"qa/cmd/qa-ansible-pause", "tests/fixtures/f.yml"}:                          "an entry of an in-memory tree, no real fixture",
	// Packages that name a file a row of issue #674 routes, for a reader its tests do have.
	{"internal/ccylimits", "playbooks/imports/play-claude-yolo.yml"}:                       "named in its refusal messages; the play is not read",
	{"qa/teamchatseparate", "playbooks/imports/play-teamchat.yml"}:                         "a scope sample and a scratch tree's entry",
	{"qa/docs", "docs/README.md"}:                                                          "an entry of an in-memory tree; the gate reads the real one, not its tests",
	{"qa/docs", "docs/architecture.md"}:                                                    "an entry of an in-memory tree, and the gate's own path under the root it is given",
	{"qa/docs", "docs/playbooks.md"}:                                                       "an entry of an in-memory tree, and the gate's own path under the root it is given",
	{"qa/cmd/qa-docs", "docs/architecture.md"}:                                             "written into a scratch tree by the test",
	{"qa/cmd/qa-docs", "docs/playbooks.md"}:                                                "written into a scratch tree by the test",
	{"qa/pushgate", "docs/README.md"}:                                                      "a glob example in a comment",
	{"qa/seattext", "docs/ccy.md"}:                                                         "a scope sample",
	{"qa/seattext", "docs/ccy-changelog.md"}:                                               "a scope sample",
	{"qa/deployeddrift", "CLAUDE/InfrastructureAsCode.md"}:                                 "named in its advice text",
	{"qa/teamchatseparate", "playbooks/imports/play-agent-bus-v1-removal.yml"}:             "a scope sample",
	{"qa/teamchatseparate", "playbooks/imports/optional/common/play-teamchat-element.yml"}: "a scope sample",
	{"qa/teamchatseparate", "vars/version-pins.yml"}:                                       "a scope sample and the text of a sample line",
	{"qa/cmd/qa-teamchat-separate", "playbooks/imports/play-teamchat.yml"}:                 "written into a scratch git repository by the test",
	{"qa/all", "scripts/go-binary-suites.tsv"}:                                             "written into a scratch tree by the test",
	{"qa/gates", "scripts/go-binary-suites.tsv"}:                                           "written into a scratch tree by the test",
	{"qa/versionpins", "vars/version-pins.yml"}:                                            "the manifest's path under the root the gate is given; its tests give a fake tree",
	{"qa/docs", "CLAUDE/QA.md"}:                                                            "the document's path under the root the gate is given; its tests give in-memory trees",
	{"qa/cmd/qa-docs", "CLAUDE/QA.md"}:                                                     "written into a scratch tree by the test",
	{"qa/toolchain", "CLAUDE/QA.md"}:                                                       "a scope sample, and the document its findings point at",
	{"qa/toolchain", "scripts/bash-limits.allowlist"}:                                      "a scope sample",
}

// A row that sends a file outside src-go/ to the go check names the packages whose tests read the
// file, and go-qa runs only those (and their importers). A reader left off the row is a test that
// a change to the file would never run, silently. So every src-go package whose Go source names a
// path the row matches (a string literal holding the path, a Join of literals building it, or a
// directory above the row's files) is named on the row, unless the row runs the whole gate. A path
// built from a variable or at run time is not seen here; the row's comment names such a reader.
// A walked row matches whole trees for the packages that walk them, so a package that names one of
// its files is judged file by file instead (TestEveryPackageThatNamesAWalkedFileRunsForIt).
func TestEveryRealGoReaderOfARoutedFileIsNamedOnItsRow(t *testing.T) {
	t.Parallel()
	r, err := loadRouting(filepath.Join(realScripts, "qa-routing.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	mentions := goPathMentions(t, "../..")
	for _, rl := range r.also {
		if len(rl.goPackages) == 0 || rl.walked {
			continue
		}
		var missing []string
		for pkg, paths := range mentions {
			if _, ok := goMentionsOnlyPackages[pkg]; ok || goPackageNamed(rl.goPackages, pkg) {
				continue
			}
			if slices.ContainsFunc(paths, func(p string) bool {
				_, mentionOnly := goMentionsOnly[[2]string{pkg, p}]
				return !mentionOnly && rowNamesPath(rl.m, p)
			}) {
				missing = append(missing, pkg)
			}
		}
		slices.Sort(missing)
		if len(missing) > 0 {
			t.Errorf("qa-routing.tsv:%d: these packages name a file the row routes to go but are not in its go packages column: %s", rl.line, strings.Join(missing, ","))
		}
	}
}

// Every package a row names exists: a stale name makes go-qa refuse the run.
func TestEveryRealGoPackageColumnNamesPackagesThatExist(t *testing.T) {
	r, err := loadRouting(filepath.Join(realScripts, "qa-routing.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	for _, rl := range slices.Concat(r.also, r.comments) {
		for _, pkg := range rl.goPackages {
			dir := strings.TrimSuffix(pkg, goTree)
			matches, err := filepath.Glob(filepath.Join("../..", filepath.FromSlash(dir), "*.go"))
			if err != nil {
				t.Fatal(err)
			}
			if len(matches) == 0 {
				t.Errorf("qa-routing.tsv:%d: go package %s has no Go file in src-go/%s", rl.line, pkg, dir)
			}
		}
	}
}

func TestGoPackageNamedAndRowNamesPath(t *testing.T) {
	for _, c := range []struct {
		named []string
		pkg   string
		want  bool
	}{
		{[]string{"internal/a"}, "internal/a", true},
		{[]string{"internal/a"}, "internal/a/b", false},
		{[]string{"internal/a/..."}, "internal/a/b", true},
		{[]string{"internal/a/..."}, "internal/a", true},
		{[]string{"internal/a/..."}, "internal/ab", false},
	} {
		if got := goPackageNamed(c.named, c.pkg); got != c.want {
			t.Errorf("goPackageNamed(%v, %s) = %v", c.named, c.pkg, got)
		}
	}
	m, err := parseMatcher("helpers/pingbus/*.py,files/x/tool")
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{
		"helpers/pingbus/a.py": true, "helpers/pingbus": true, "helpers": false, "files/x/tool": true,
		"files/x": false, "helpers/pingbusy": false, "files/x/tool2": false, "helpers/other/a.py": false,
	} {
		if got := rowNamesPath(m, p); got != want {
			t.Errorf("rowNamesPath(%s) = %v, want %v", p, got, want)
		}
	}
}

// goPathMentions maps each src-go package (its directory relative to src-go) to the repository
// paths outside src-go its Go files name in string literals. vendor and testdata are not read.
func goPathMentions(t *testing.T, srcGo string) map[string][]string {
	t.Helper()
	mentions := map[string][]string{}
	tree := os.DirFS(srcGo)
	err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "vendor" || d.Name() == "testdata") {
			return fs.SkipDir
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(p, ".go") {
			return nil
		}
		body, err := fs.ReadFile(tree, p)
		if err != nil {
			return err
		}
		pkg := path.Dir(p)
		for _, m := range goPathLiteral.FindAllStringSubmatch(string(body), -1) {
			mentions[pkg] = append(mentions[pkg], path.Clean(m[1]))
		}
		mentions[pkg] = append(mentions[pkg], goJoinedPaths(string(body))...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return mentions
}

// goPackageNamed is whether a go packages column names the package, directly or by a tree.
func goPackageNamed(named []string, pkg string) bool {
	return slices.ContainsFunc(named, func(n string) bool {
		dir, tree := strings.CutSuffix(n, goTree)
		return dir == pkg || (tree && strings.HasPrefix(pkg, dir+"/"))
	})
}

// rowNamesPath is whether a path a Go file names is one the row matches, or the directory a glob's
// files sit in (the glob's text before its star, as helpers/pingbus for helpers/pingbus/*.py). A
// top-level directory (files, for files/*.service) or a higher one is a tree walk's scope, which
// every gate has, not a reader of the row's files.
func rowNamesPath(m matcher, p string) bool {
	return slices.ContainsFunc(m.globs, func(g string) bool {
		star := strings.IndexByte(g, '*')
		return globMatch(g, p) || (star > 0 && strings.Contains(p, "/") && g[:star] == p+"/")
	})
}

// Every input of the vmtest-manifest gate, routed by the real table, runs the check: the manifest
// (covered by it), the Fedora version, the host's validator, the gate's own files, and every guest
// acceptance and prepare script the tree holds (read from git, so a script this test has not met
// is still routed). SPEC-qa-vmtest-manifest, SPEC-qa-changed B46.
func TestTheRealRoutingSendsEveryVmtestManifestInputToTheCheck(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	inputs := []string{
		"vars/vm-test-scenarios.yml", "vars/fedora-version.yml",
		"helpers/vmtest/scenarios.py", "helpers/vmtest/upstream.py", "helpers/vmtest/validate_manifest.py",
		"scripts/qa-vmtest-manifest.bash", "src-go/qa/vmtestmanifest/guest.go", "src-go/qa/cmd/qa-vmtest-manifest/main.go",
	}
	guests := 0
	for _, rel := range publishedUnder(t, root, "files/home/.local/share/vmtest") {
		if name := path.Base(rel); strings.HasPrefix(name, "guest-acceptance-") || strings.HasPrefix(name, "guest-prepare-") {
			inputs = append(inputs, rel)
			guests++
		}
	}
	if guests < 4 {
		t.Fatalf("found only %d guest scripts; the tree walk matched nothing: %v", guests, inputs)
	}
	for _, rel := range inputs {
		checkSemgrepRoute(t, root, rel, "check:vmtest-manifest")
	}
}

// The helper-tests gate's own files, routed by the real table: the Go package and command run the
// go check, the wrapper the shell checks, the Python runner ruff and the mirrored unit test; every
// one is covered (SPEC-qa-helper-tests B9).
func TestTheRealRoutingCoversEveryHelperTestsGateInput(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for rel, check := range map[string]string{
		"src-go/qa/helpertests/run.go":              "check:go",
		"src-go/qa/cmd/qa-helper-tests/main.go":     "check:go",
		"scripts/qa-helper-tests.bash":              "check:shellcheck",
		"helpers/qa_environment/unittest_counts.py": "check:unit-tests",
	} {
		checkSemgrepRoute(t, root, rel, check)
	}
}

// Every file under .semgrep/ is read by the gate or suite listed here; a change to one must run
// it, and none may be called covered when nothing checked it (SPEC-qa-changed B33).
var semgrepReaders = map[string]string{
	".semgrep/bash-conventions.yml":            "check:patterns",
	".semgrep/bash-conventions.bash":           "check:patterns",
	".semgrep/gh-scopes.yml":                   "check:gh-scopes",
	".semgrep/gh-scopes.fixture":               "check:gh-scopes",
	".semgrep/ready-wait.yml":                  "check:ready-wait",
	".semgrep/ready-wait.py":                   "check:ready-wait",
	".semgrep/ready-wait.bash":                 "check:ready-wait",
	".semgrep/speech-to-text.yml":              "check:stt-rules",
	".semgrep/speech-to-text.js":               "check:stt-rules",
	".semgrep/speech-to-text.py":               "check:stt-rules",
	".semgrep/hook-handlers.yml":               "check:hook-handler-rules",
	".semgrep/hook-handlers.py":                "check:hook-handler-rules",
	".semgrep/lxc-attach-streams.bash":         "check:lxc-attach-streams",
	".semgrep/find-race.yml":                   "check:find-race",
	".semgrep/find-race.fixture":               "check:find-race",
	".semgrep/arch-pin.yml":                    "check:arch-pin",
	".semgrep/arch-pin.fixture":                "check:arch-pin",
	".semgrep/argv-leak.yml":                   "check:argv-leak",
	".semgrep/argv-leak.fixture.yml":           "check:argv-leak",
	".semgrep/place-issued-token.yml":          "check:place-issued-token",
	".semgrep/place-issued-token.fixture":      "check:place-issued-token",
	".semgrep/boot-hold.yml":                   "check:boot-hold",
	".semgrep/boot-hold.fixture":               "check:boot-hold",
	".semgrep/gh-poll.yml":                     "check:gh-poll",
	".semgrep/gh-poll.fixture":                 "check:gh-poll",
	".semgrep/secret-screen.yml":               "check:secret-screen",
	".semgrep/secret-screen.bash":              "check:secret-screen",
	".semgrep/secret-screen.py":                "check:secret-screen",
	".semgrep/secret-screen.fixture.yml":       "check:secret-screen",
	".semgrep/temp-exclusive.yml":              "check:temp-exclusive",
	".semgrep/temp-exclusive.fixture":          "check:temp-exclusive",
	".semgrep/temp-exclusive.py":               "check:temp-exclusive",
	".semgrep/prompt-git.yml":                  "check:prompt-git",
	".semgrep/prompt-git.fixture":              "check:prompt-git",
	".semgrep/notice-stack.yml":                "check:notice-stack",
	".semgrep/notice-stack.fixture":            "check:notice-stack",
	".semgrep/exit-count.yml":                  "check:exit-count",
	".semgrep/exit-count.py":                   "check:exit-count",
	".semgrep/statvfs-size.yml":                "check:statvfs-size",
	".semgrep/statvfs-size.py":                 "check:statvfs-size",
	".semgrep/path-run-import.yml":             "check:path-run-import",
	".semgrep/path-run-import.py":              "check:path-run-import",
	".semgrep/path-run-import-nomain.py":       "check:path-run-import",
	".semgrep/path-run-import-bootstrapped.py": "check:path-run-import",
	".semgrep/walk-open.yml":                   "check:walk-open",
	".semgrep/walk-open.py":                    "check:walk-open",
	".semgrep/stdin-wait.yml":                  "check:stdin-wait",
	".semgrep/stdin-wait.py":                   "check:stdin-wait",
	".semgrep/probe-exit.yml":                  "check:go",
	".semgrep/probe-exit.py":                   "check:go",
}

func TestEverySemgrepFileRoutesToTheGateThatReadsIt(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range publishedUnder(t, root, ".semgrep") {
		if _, ok := semgrepReaders[rel]; !ok {
			t.Errorf("%s is in the tree but has no reader in this test: name the gate that reads it, or delete the file", rel)
		}
	}
	for rel, reader := range semgrepReaders {
		checkSemgrepRoute(t, root, rel, reader)
	}
}

// publishedUnder lists the files under dir that git would publish (tracked, or untracked and not
// ignored), the scope every gate uses, so a gitignored __pycache__ is not "in the tree". A tracked
// file deleted and not yet staged is still in git's index, and is left out: there is nothing to read.
func publishedUnder(t *testing.T, root, dir string) []string {
	t.Helper()
	tree, err := gittree.Open(context.Background(), proc.OS{}, filepath.EvalSymlinks, root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := proc.OS{}.Run(context.Background(), tree.Cmd("ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", dir))
	if err != nil || res.Code != 0 {
		t.Fatalf("git ls-files under %s: %v %+v", dir, err, res)
	}
	var out []string
	for f := range strings.SplitSeq(res.Stdout, "\x00") {
		if f == "" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, f)); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

func TestPublishedUnderSkipsIgnoredAndDeletedFilesButCatchesNewUntrackedOnes(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: append([]string{"git"}, args...), Dir: repo})
		if err != nil || res.Code != 0 {
			t.Fatalf("git %v: %v %+v", args, err, res)
		}
	}
	git("init", "-q")
	writeFile(t, repo, ".gitignore", "__pycache__/\n")
	writeFile(t, repo, ".semgrep/tracked.yml", "x")
	writeFile(t, repo, ".semgrep/deleted.yml", "x")
	git("add", ".gitignore", ".semgrep/tracked.yml", ".semgrep/deleted.yml")
	if err := os.Remove(filepath.Join(repo, ".semgrep/deleted.yml")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, repo, ".semgrep/__pycache__/x.pyc", "x")
	writeFile(t, repo, ".semgrep/new-untracked.yml", "x")
	got := publishedUnder(t, repo, ".semgrep")
	slices.Sort(got)
	want := []string{".semgrep/new-untracked.yml", ".semgrep/tracked.yml"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("published files %v, want %v", got, want)
	}
}

// realTreeReaders are the test readers of the real tree, lexed once for every route check in this
// package: each check used to lex every Python test module again, 41 times in one test (issue 625).
var realTreeReaders = sync.OnceValues(func() ([]testReader, error) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		return nil, err
	}
	return loadRealTreeReaders(root)
})

// realTreeSuiteScans are the real tree's suites, read and scanned once for every route check in
// this package: each check used to scan every suite again, the most of the test's time under
// -race once the readers were shared (issue 625).
var realTreeSuiteScans = sync.OnceValues(func() (map[string]suiteScan, error) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		return nil, err
	}
	s := &session{root: root, scripts: filepath.Join(root, "scripts")}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s.loadSuiteScans()
})

// knownRealReaderModule is a helper test module the repository has; the shared readers must hold
// it, or they were lexed from somewhere that is not the real tree.
const knownRealReaderModule = "tests.helpers.gitleaks_config.test_config_as_written_rule"

// loadRealTreeReaders is the test readers under root, refused when they lack a module the real
// tree has, so a wrong root cannot leave every route check green on readers that read nothing.
func loadRealTreeReaders(root string) ([]testReader, error) {
	readers, err := (&session{root: root}).loadTestReaders()
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(readers, func(r testReader) bool { return r.module == knownRealReaderModule }) {
		return nil, fmt.Errorf("the test readers under %s lack %s: this is not the repository", root, knownRealReaderModule)
	}
	return readers, nil
}

func checkSemgrepRoute(t *testing.T, root, rel, reader string) {
	t.Helper()
	readers, err := realTreeReaders()
	if err != nil {
		t.Fatal(err)
	}
	scans, err := realTreeSuiteScans()
	if err != nil {
		t.Fatal(err)
	}
	{
		s := &session{
			env:           Env{Getenv: noEnv, Umask: keepUmask, Runner: &scriptedRunner{replies: map[string]proc.Result{}}, Stderr: &strings.Builder{}, Stdout: &strings.Builder{}},
			root:          root,
			scripts:       filepath.Join(root, "scripts"),
			opts:          options{base: "HEAD"},
			readers:       readers,
			readersLoaded: true,
			suiteScans:    scans,
		}
		if err := s.load(); err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		if err := s.classify(ctx, collected{existing: []string{rel}}); err != nil {
			t.Fatal(err)
		}
		if err := s.selectSuites(ctx); err != nil {
			t.Fatal(err)
		}
		p := s.plan
		if id, isCheck := strings.CutPrefix(reader, "check:"); isCheck {
			if !p.has(id) {
				t.Errorf("%s does not run the %s check: %v", rel, id, keys(p))
			}
		} else if !slices.ContainsFunc(p.suites, func(ps pickedSuite) bool { return ps.name == reader }) {
			t.Errorf("%s does not run %s: suites %+v", rel, reader, p.suites)
		}
		if len(p.uncovered) != 0 || len(p.skipped) != 0 {
			t.Errorf("%s: uncovered %v skipped %v", rel, p.uncovered, p.skipped)
		}
		if !p.covered[rel] {
			t.Errorf("%s is not covered by the check or suite that reads it", rel)
		}
	}
}

// Every file the repository's own manifest names, the manifest and the gate's own files run the
// version-pins check against the repository's own routing table. The pins are read from the live
// manifest, so a pin added later is routed without a change here.
func TestEveryRealPinnedFileRunsTheVersionPinsCheck(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(root, "vars/version-pins.yml"))
	if err != nil {
		t.Fatal(err)
	}
	inputs := []string{"vars/version-pins.yml", "scripts/qa-version-pins.bash", "src-go/qa/versionpins/resolve.go", "src-go/qa/cmd/qa-version-pins/main.go"}
	for line := range strings.SplitSeq(string(text), "\n") {
		if file, ok := strings.CutPrefix(strings.TrimSpace(line), "- playbook: "); ok {
			inputs = append(inputs, file)
		}
	}
	if len(inputs) < 10 {
		t.Fatalf("found only %d inputs; the manifest read matched nothing: %v", len(inputs), inputs)
	}
	s := &session{
		env:     Env{Getenv: noEnv, Umask: keepUmask, Runner: &scriptedRunner{replies: map[string]proc.Result{}}, Stderr: &strings.Builder{}, Stdout: &strings.Builder{}},
		root:    root,
		scripts: filepath.Join(root, "scripts"),
		opts:    options{base: "HEAD"},
	}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	for _, rel := range inputs {
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(context.Background(), collected{existing: []string{rel}}); err != nil {
			t.Fatal(err)
		}
		if !s.plan.has("version-pins") {
			t.Errorf("%s does not run the version-pins check: %v", rel, keys(s.plan))
		}
	}
}

// The docs gate's inputs, read from the repository's own tree, run the docs check against the
// repository's own routing table: every document the gate scans, and every file it reads or is
// built from.
func TestEveryRealDocsGateInputRunsTheDocsCheck(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	inputs := []string{
		"scripts/qa-docs.bash", "scripts/qa-gates.tsv", "scripts/qa-trees.tsv", "playbooks/playbook-main.yml",
		"src-go/qa/docs/run.go", "src-go/qa/cmd/qa-docs/main.go", "src-go/qa/internal/repofiles/repofiles.go", "src-go/qa/gates/gates.go",
		"CLAUDE/QA.md", "CLAUDE.md", "docs/playbooks.md", "docs/architecture.md",
	}
	if len(publishedUnder(t, root, "docs")) == 0 {
		t.Fatal("found no document under docs/: the tree walk matched nothing")
	}
	s := &session{
		env:     Env{Getenv: noEnv, Umask: keepUmask, Runner: &scriptedRunner{replies: map[string]proc.Result{}}, Stderr: &strings.Builder{}, Stdout: &strings.Builder{}},
		root:    root,
		scripts: filepath.Join(root, "scripts"),
		opts:    options{base: "HEAD"},
	}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	for _, rel := range inputs {
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(context.Background(), collected{existing: []string{rel}}); err != nil {
			t.Fatal(err)
		}
		if !s.plan.has("docs") {
			t.Errorf("%s does not run the docs check: %v", rel, keys(s.plan))
		}
	}
}

// Every linker a command-class row names in its runtime column is a file the gate reads, so a
// change to it must run the command-class check: otherwise a diff-mode run that changes only the
// linker (one that stops linking the row's path) never judges the row (Plan 00286). The linkers
// are read from the live table, so a row added later is held without a change here.
func TestEveryRealCommandClassLinkerRunsTheCommandClassCheck(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(root, commandclass.TablePath))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := commandclass.Parse(string(text))
	if err != nil {
		t.Fatal(err)
	}
	var linkers []string
	for _, row := range rows {
		if l := row.Linker(); l != "" && !slices.Contains(linkers, l) {
			linkers = append(linkers, l)
		}
	}
	if len(linkers) == 0 {
		t.Fatal("the class table names no runtime linker; the table read matched nothing")
	}
	s := &session{
		env:     Env{Getenv: noEnv, Umask: keepUmask, Runner: &scriptedRunner{replies: map[string]proc.Result{}}, Stderr: &strings.Builder{}, Stdout: &strings.Builder{}},
		root:    root,
		scripts: filepath.Join(root, "scripts"),
		opts:    options{base: "HEAD"},
	}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	for _, rel := range linkers {
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(context.Background(), collected{existing: []string{rel}}); err != nil {
			t.Fatal(err)
		}
		if !s.plan.has("command-class") {
			t.Errorf("%s links a command-class row at run time but a change to it does not run the command-class check: add it to a command-class row of scripts/qa-routing.tsv", rel)
		}
	}
}

// Every active plan script of the tree, and the gate's own files, run the plan-script-logging
// check against the repository's own routing table. The scripts are read from the tree, so a plan
// script this test has not met is still routed.
func TestEveryRealActivePlanScriptRunsThePlanScriptLoggingCheck(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	active := regexp.MustCompile(`^CLAUDE/Plan/[0-9]+-[^/]+/.*\.(bash|sh)$`)
	inputs := []string{"scripts/qa-plan-script-logging.bash", "src-go/qa/planscriptlogging/scan.go", "src-go/qa/cmd/qa-plan-script-logging/main.go"}
	for _, rel := range publishedUnder(t, root, "CLAUDE/Plan") {
		if active.MatchString(rel) {
			inputs = append(inputs, rel)
		}
	}
	if len(inputs) < 10 {
		t.Fatalf("found only %d inputs; the tree walk matched nothing: %v", len(inputs), inputs)
	}
	s := &session{
		env:     Env{Getenv: noEnv, Umask: keepUmask, Runner: &scriptedRunner{replies: map[string]proc.Result{}}, Stderr: &strings.Builder{}, Stdout: &strings.Builder{}},
		root:    root,
		scripts: filepath.Join(root, "scripts"),
		opts:    options{base: "HEAD"},
	}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	for _, rel := range inputs {
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(context.Background(), collected{existing: []string{rel}}); err != nil {
			t.Fatal(err)
		}
		if !s.plan.has("plan-script-logging") {
			t.Errorf("%s does not run the plan-script-logging check: %v", rel, keys(s.plan))
		}
	}
}

// Every test module a row of the real routing table names is a file of the tree, so a renamed or
// moved sweep fails here rather than as an import error on someone else's commit.
func TestEveryRealNamedTestModuleExists(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	r, err := loadRouting(filepath.Join(realScripts, "qa-routing.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, rl := range slices.Concat(r.also, r.first) {
		for _, m := range rl.modules {
			named++
			if _, err := os.Stat(filepath.Join(root, strings.ReplaceAll(m, ".", "/")+".py")); err != nil {
				t.Errorf("routing line %d names test module %s, which is not a file: %v", rl.line, m, err)
			}
		}
	}
	if named == 0 {
		t.Fatal("the real routing names no test module; the checker sweeps are unrouted")
	}
}

// Every active plan checker of the tree (its Python and shell), read from the tree, runs the
// checker-copies-cited-constant sweep against the repository's own routing table (issue 406).
func TestEveryRealActivePlanCheckerRunsTheCitedConstantSweep(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	const sweep = "tests.helpers.plan_acceptance.test_cited_constant_copy_rule"
	active := regexp.MustCompile(`^CLAUDE/Plan/[0-9]+-[^/]+/.*\.(bash|sh|py)$`)
	var inputs []string
	for _, rel := range publishedUnder(t, root, "CLAUDE/Plan") {
		if active.MatchString(rel) {
			inputs = append(inputs, rel)
		}
	}
	if len(inputs) < 10 {
		t.Fatalf("found only %d inputs; the tree walk matched nothing: %v", len(inputs), inputs)
	}
	s := &session{
		env:     Env{Getenv: noEnv, Umask: keepUmask, Runner: &scriptedRunner{replies: map[string]proc.Result{}}, Stderr: &strings.Builder{}, Stdout: &strings.Builder{}},
		root:    root,
		scripts: filepath.Join(root, "scripts"),
		opts:    options{base: "HEAD"},
	}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	for _, rel := range inputs {
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(context.Background(), collected{existing: []string{rel}}); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(s.plan.items("unit-tests"), sweep) {
			t.Errorf("%s does not run %s: %v", rel, sweep, s.plan.items("unit-tests"))
		}
	}
}
