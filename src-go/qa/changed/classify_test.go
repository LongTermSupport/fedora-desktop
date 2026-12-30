package changed

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// realScripts is the repository's own scripts directory, so the tests run the real tables.
const realScripts = "../../../scripts"

func readReal(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(realScripts, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// world is a scratch repository root whose scripts directory carries the real routing and
// tree tables, an allowlist naming one extensionless tool, and whatever else a test writes.
type world struct {
	t      *testing.T
	root   string
	runner *scriptedRunner
}

func newWorld(t *testing.T) *world {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "scripts/qa-routing.tsv", readReal(t, "qa-routing.tsv"))
	seedRuleGates(t, root)
	writeFile(t, root, "scripts/bash-limits.allowlist", "# header\nfiles/home/.local/bin/listed-tool\t10\t1\t10\t-\n")
	return &world{t: t, root: root, runner: &scriptedRunner{replies: map[string]proc.Result{}}}
}

// touch writes a file whose first line is the given text.
func (w *world) touch(rel, first string) {
	w.t.Helper()
	writeFile(w.t, w.root, rel, first+"\n:\n")
}

func (w *world) session() *session {
	w.t.Helper()
	s := &session{
		env:     Env{Getenv: noEnv, Umask: keepUmask, Runner: w.runner, Stderr: &strings.Builder{}, Stdout: &strings.Builder{}},
		root:    w.root,
		scripts: filepath.Join(w.root, "scripts"),
		opts:    options{base: "HEAD"},
	}
	if err := s.load(); err != nil {
		w.t.Fatal(err)
	}
	return s
}

// classify classifies the files (existing ones must have been touched) and returns the plan.
func (w *world) classify(existing []string, deleted ...string) *plan {
	w.t.Helper()
	s := w.session()
	if err := s.classify(context.Background(), collected{existing: existing, deleted: deleted}); err != nil {
		w.t.Fatal(err)
	}
	s.settleUncovered()
	return s.plan
}

func (p *plan) items(id string) []string {
	if cp := p.checks[id]; cp != nil {
		return cp.items
	}
	return nil
}

func (p *plan) has(id string) bool { return p.checks[id] != nil }

func TestShellFileGetsTheShellChecks(t *testing.T) {
	w := newWorld(t)
	w.touch("scripts/qa-bash.bash", "#!/usr/bin/bash")
	p := w.classify([]string{"scripts/qa-bash.bash"})
	for _, id := range []string{"bash-syntax", "shellcheck", "shell-directives", "semgrep"} {
		if !reflect.DeepEqual(p.items(id), []string{"scripts/qa-bash.bash"}) {
			t.Errorf("%s: %v", id, p.items(id))
		}
	}
	if !p.has("toolchain") || !p.has("bash-limits") || p.has("ruff") || p.has("docs") || !p.has("go") {
		t.Fatalf("checks: %v", keys(p))
	}
	if len(p.uncovered) != 0 {
		t.Fatalf("uncovered: %v", p.uncovered)
	}
}

func keys(p *plan) []string {
	out := make([]string, 0, len(p.checks))
	for id := range p.checks {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

func TestExtensionlessShebangIsShellOrPythonByContent(t *testing.T) {
	w := newWorld(t)
	w.touch("files/home/.local/bin/tmate-share", "#!/usr/bin/bash")
	w.touch("files/home/.local/bin/clip-scan", "#!/usr/bin/env python3")
	p := w.classify([]string{"files/home/.local/bin/tmate-share"})
	if !p.has("shellcheck") || !p.has("bash-limits") {
		t.Fatalf("a bash tool off the allowlist: %v", keys(p))
	}
	p = w.classify([]string{"files/home/.local/bin/clip-scan"})
	if !p.has("ruff") || p.has("bash-limits") || p.has("shellcheck") || !p.has("toolchain") {
		t.Fatalf("a python tool: %v", keys(p))
	}
}

func TestAllowlistedPathRunsTheBashLimitsGateWhateverItIs(t *testing.T) {
	w := newWorld(t)
	w.touch("files/home/.local/bin/listed-tool", "#!/usr/bin/env python3")
	p := w.classify([]string{"files/home/.local/bin/listed-tool"})
	if !p.has("bash-limits") {
		t.Fatalf("a listed path: %v", keys(p))
	}
	writeFile(t, w.root, "scripts/bash-limits.allowlist", "# x\n")
	p = w.classify([]string{"scripts/bash-limits.allowlist"})
	if !p.has("bash-limits") || len(p.uncovered) != 0 {
		t.Fatalf("the allowlist itself: %v %v", keys(p), p.uncovered)
	}
}

func TestPythonGetsRuffAndItsMirroredUnitTest(t *testing.T) {
	w := newWorld(t)
	w.touch("helpers/gnome/check_panel_contract.py", "# x")
	w.touch("tests/helpers/gnome/test_check_panel_contract.py", "# x")
	w.touch("helpers/gnome/lonely.py", "# x")
	w.touch("helpers/gnome/__init__.py", "# x")
	w.touch("helpers/top.py", "# x")
	w.touch("tests/helpers/test_top.py", "# x")
	w.touch("tools/other.py", "# x")
	p := w.classify([]string{
		"helpers/gnome/check_panel_contract.py", "tests/helpers/gnome/test_check_panel_contract.py",
		"helpers/gnome/lonely.py", "helpers/gnome/__init__.py", "helpers/top.py", "tools/other.py",
	})
	// A changed test module is a file the checker sweeps judge, so they run too (issue 406), and so
	// does the rule that reads every suite and helper (issues #752 and #791).
	wantMods := []string{
		"tests.helpers.test_git_top",
		"tests.helpers.gnome.test_check_panel_contract",
		"tests.helpers.plan_acceptance.test_cited_constant_copy_rule",
		"tests.helpers.plan_acceptance.test_plain_member_bundle_rule",
		"tests.helpers.test_top",
	}
	if !reflect.DeepEqual(p.items("unit-tests"), wantMods) {
		t.Fatalf("modules (de-duplicated, first seen): %v", p.items("unit-tests"))
	}
	if len(p.items("ruff")) != 6 || p.has("shellcheck") || !p.has("toolchain") {
		t.Fatalf("ruff %v / %v", p.items("ruff"), keys(p))
	}
	if !reflect.DeepEqual(p.notes, []string{"helpers/gnome/lonely.py: no mirrored unit test (tests/helpers/gnome/test_lonely.py)"}) {
		t.Fatalf("notes: %v", p.notes)
	}
}

func TestPlaybookAndTaskAndVarsYAML(t *testing.T) {
	w := newWorld(t)
	w.touch("playbooks/imports/play-x.yml", "- hosts: all")
	w.touch("untracked/pb.yml", "- hosts: all")
	p := w.classify([]string{"playbooks/imports/play-x.yml"})
	if !reflect.DeepEqual(p.items("ansible-syntax"), []string{"playbooks/imports/play-x.yml"}) || !p.has("ansible-patterns") || !p.has("docs") {
		t.Fatalf("a playbook: %v", keys(p))
	}
	p = w.classify([]string{"untracked/pb.yml"})
	// B64: an existing file, skipped or not, runs only the whole gates that cover no file (gitleaks,
	// nested-scratch), and the Go tests that walk every play's file (B83).
	if !reflect.DeepEqual(p.skipped, []string{"untracked/pb.yml"}) || len(p.uncovered) != 0 || !reflect.DeepEqual(keys(p), []string{"gitleaks", "go", "hooks-path", "nested-scratch"}) {
		t.Fatalf("an excluded yml: %v", p.skipped)
	}
}

// B57: a deleted play, task or vars file breaks the syntax check of a playbook that imports it
// (ansible-playbook --syntax-check fails on an import it cannot find), so the playbooks still
// naming it are checked (issue #222). A changed playbook is checked alone: its importers parse
// the same text.
func TestADeletedAnsibleFileChecksThePlaybooksThatStillNameIt(t *testing.T) {
	w := newWorld(t)
	w.touch("playbooks/playbook-main.yml", "- import_playbook: imports/play-x.yml\n")
	w.touch("playbooks/imports/play-y.yml", "- hosts: all\n  tasks:\n    - import_tasks: ../../tasks/do-it.yml")
	w.runner.replies["git ls-files -z -- *.yml *.yaml"] = proc.Result{Stdout: "playbooks/playbook-main.yml\x00playbooks/imports/play-y.yml\x00"}
	p := w.classify(nil, "tasks/do-it.yml", "playbooks/imports/play-x.yml", "other/gone.yml")
	want := []string{"playbooks/imports/play-y.yml", "playbooks/playbook-main.yml"}
	if got := slices.Sorted(slices.Values(p.items("ansible-syntax"))); !reflect.DeepEqual(got, want) {
		t.Fatalf("the importers of a deleted file: %v", got)
	}
	if !p.covered["tasks/do-it.yml"] || !p.covered["playbooks/imports/play-x.yml"] {
		t.Fatalf("covered: %v", p.covered)
	}
	p = w.classify([]string{"playbooks/imports/play-y.yml"})
	if !reflect.DeepEqual(p.items("ansible-syntax"), []string{"playbooks/imports/play-y.yml"}) {
		t.Fatalf("a changed playbook is checked alone: %v", p.items("ansible-syntax"))
	}
}

func TestTaskAndVarsYAMLMapToThePlaybooksThatNameThem(t *testing.T) {
	w := newWorld(t)
	w.touch("playbooks/imports/play-x.yml", "- hosts: all")
	w.touch("tasks/do-it.yml", "- name: step")
	w.touch("vars/unnamed.yml", "k: v")
	w.touch("other/thing.yml", "k: v")
	w.touch("untracked/pb.yml", "- hosts: all")
	w.touch("playbooks/imports/play-y.yml", "- hosts: all\n  tasks:\n    - include_tasks: ../../tasks/do-it.yml")
	w.runner.replies["git ls-files -z -- *.yml *.yaml"] = proc.Result{Stdout: "playbooks/imports/play-x.yml\x00playbooks/imports/play-y.yml\x00tasks/do-it.yml\x00untracked/pb.yml\x00"}
	p := w.classify([]string{"tasks/do-it.yml"})
	if !reflect.DeepEqual(p.items("ansible-syntax"), []string{"playbooks/imports/play-y.yml"}) || !p.has("ansible-patterns") || p.has("docs") {
		t.Fatalf("a task file: %v %v", p.items("ansible-syntax"), keys(p))
	}
	p = w.classify([]string{"vars/unnamed.yml"})
	if p.has("ansible-syntax") || !p.has("ansible-patterns") || len(p.uncovered) != 0 {
		t.Fatalf("an unnamed vars file: %v", keys(p))
	}
	if !reflect.DeepEqual(p.notes, []string{"vars/unnamed.yml: no playbook names 'unnamed.yml', so no ansible-syntax target (patterns gate only)"}) {
		t.Fatalf("notes: %v", p.notes)
	}
	p = w.classify([]string{"other/thing.yml"})
	if !reflect.DeepEqual(keys(p), []string{"gitleaks", "go", "hooks-path", "nested-scratch"}) || !reflect.DeepEqual(p.uncovered, []string{"other/thing.yml"}) {
		t.Fatalf("an unmapped yml is named, not dropped: %v %v", keys(p), p.uncovered)
	}
}

func TestMarkdownAndJavaScript(t *testing.T) {
	w := newWorld(t)
	w.touch("CLAUDE/QA.md", "# x")
	w.touch("extensions/speech@x/extension.js", "// x")
	w.touch("tools/plain.mjs", "// x")
	w.touch("extensions/node_modules/m/i.js", "// x")
	p := w.classify([]string{"CLAUDE/QA.md"})
	if !p.has("docs") || p.has("ansible-patterns") || len(p.uncovered) != 0 {
		t.Fatalf("markdown: %v", keys(p))
	}
	p = w.classify([]string{"extensions/speech@x/extension.js", "tools/plain.mjs"})
	if !reflect.DeepEqual(p.items("node-check"), []string{"extensions/speech@x/extension.js", "tools/plain.mjs"}) {
		t.Fatalf("node-check: %v", p.items("node-check"))
	}
	if !reflect.DeepEqual(p.items("eslint"), []string{"extensions/speech@x/extension.js"}) || p.checks["eslint"].rel != "extensions" {
		t.Fatalf("eslint only under extensions: %v", p.items("eslint"))
	}
	p = w.classify([]string{"extensions/node_modules/m/i.js"})
	if p.has("node-check") || p.has("eslint") || !reflect.DeepEqual(p.skipped, []string{"extensions/node_modules/m/i.js"}) {
		t.Fatalf("an excluded js: %v %v", keys(p), p.skipped)
	}
}

// A shell script under src-go/ (a testdata stand-in) keeps the go check and also gets the shell
// checks and the shell-kind post rules (issue 585); a Go file or a vendored script does not.
func TestShellScriptUnderSrcGoGetsTheShellChecksAsWellAsGo(t *testing.T) {
	w := newWorld(t)
	w.touch("src-go/internal/ccclaude/testdata/claude", "#!/bin/sh")
	w.touch("src-go/internal/x/run.bash", "#!/usr/bin/bash")
	w.touch("src-go/internal/x/x.go", "// x")
	w.touch("src-go/vendor/m/dep.sh", "#!/bin/sh")
	p := w.classify([]string{
		"src-go/internal/ccclaude/testdata/claude", "src-go/internal/x/run.bash", "src-go/internal/x/x.go",
	})
	want := []string{"src-go/internal/ccclaude/testdata/claude", "src-go/internal/x/run.bash"}
	for _, id := range []string{"bash-syntax", "shellcheck", "shell-directives", "semgrep", "ready-wait-files"} {
		if !reflect.DeepEqual(p.items(id), want) {
			t.Errorf("%s: %v, want %v", id, p.items(id), want)
		}
	}
	for _, id := range []string{"go", "argv-leak", "gh-poll", "secret-screen"} {
		if !p.has(id) {
			t.Errorf("no %s check in %v", id, keys(p))
		}
	}
	if !reflect.DeepEqual(p.items("go"), []string{"src-go/internal/ccclaude/testdata/claude", "src-go/internal/x/run.bash", "src-go/internal/x/x.go"}) {
		t.Errorf("go items: %v", p.items("go"))
	}
	if len(p.uncovered) != 0 {
		t.Errorf("uncovered: %v", p.uncovered)
	}
	p = w.classify([]string{"src-go/vendor/m/dep.sh"})
	if p.has("shellcheck") {
		t.Errorf("a vendored script got shellcheck: %v", keys(p))
	}
	p = w.classify([]string{"src-go/internal/x/x.go"})
	if p.has("shellcheck") || p.has("bash-syntax") || p.has("bash-limits") {
		t.Errorf("a Go file got the shell checks: %v", keys(p))
	}
}

func TestSrcGoRoutingIncludingTheLintConfigAndTheNestedModule(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{"src-go/internal/ui/ui.go", "src-go/go.mod", "src-go/.golangci.yml", "src-go/qa/rules/seamexec.go", "src-go/qa/go.mod", "src-go/notes.md"} {
		w.touch(f, "// x")
	}
	files := []string{"src-go/internal/ui/ui.go", "src-go/go.mod", "src-go/.golangci.yml", "src-go/qa/rules/seamexec.go"}
	p := w.classify(files)
	if !p.has("go") || len(p.uncovered) != 0 || p.has("bash-limits") || p.has("ansible-patterns") {
		t.Fatalf("checks %v uncovered %v", keys(p), p.uncovered)
	}
	// The kit's version is named there, and the kit's code runs in every gate, bash-limits included.
	p = w.classify(append(files, "src-go/qa/go.mod"))
	if !p.has("go") || len(p.uncovered) != 0 || !p.has("bash-limits") {
		t.Fatalf("with the nested module's go.mod: checks %v uncovered %v", keys(p), p.uncovered)
	}
	if len(p.goFiles) != 5 {
		t.Fatalf("the closure list: %v", p.goFiles)
	}
	p = w.classify([]string{"src-go/notes.md"})
	if len(p.goFiles) != 0 || !p.has("docs") {
		t.Fatalf("markdown under src-go is docs: %v", keys(p))
	}
	w.touch("src-go/qa/bashlimits/measure.go", "// x")
	w.touch("src-go/qa/cmd/qa-bash-limits/main.go", "// x")
	for _, f := range []string{"src-go/qa/bashlimits/measure.go", "src-go/qa/cmd/qa-bash-limits/main.go"} {
		if p := w.classify([]string{f}); !p.has("bash-limits") || !p.has("go") {
			t.Errorf("%s: %v", f, keys(p))
		}
	}
	w.touch("src-go/internal/ui/ui_test.go", "// x")
	if p := w.classify([]string{"src-go/internal/ui/ui_test.go"}); p.has("bash-limits") {
		t.Fatalf("an unrelated Go file: %v", keys(p))
	}
}

// The arch-pin gate runs whole for a change to any file kind it guards (a Dockerfile, a play,
// task or vars file, a files/ script, a CI workflow, an installer, a helper, Go outside the QA
// module), deleted ones included, and for its own rule, fixture (which it covers), wrapper and
// Go source; not for prose.
func TestTheArchPinGateRunsForTheFilesItGuards(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{
		"files/var/local/claude-yolo/Dockerfile", "playbooks/imports/play-x.yml", "tasks/x.yml",
		"vars/x.yml", "files/home/.local/bin/tool", ".github/workflows/qa.yml", "fedora-install/build-iso.bash",
		"helpers/vmtest/freshness_gate.py", "src-go/internal/vmtest/fetch.go", "src-go/cmd/vmtest/main.go",
		".semgrep/arch-pin.yml", ".semgrep/arch-pin.fixture",
		"scripts/qa-arch-pin.bash", "src-go/qa/cmd/qa-arch-pin/main.go",
	} {
		w.touch(f, "#!/usr/bin/bash")
		if p := w.classify([]string{f}); !p.has("arch-pin") {
			t.Errorf("%s does not run arch-pin: %v", f, keys(p))
		}
	}
	for _, f := range []string{".semgrep/arch-pin.yml", ".semgrep/arch-pin.fixture"} {
		if p := w.classify([]string{f}); len(p.uncovered) != 0 {
			t.Errorf("%s is the gate's own data and covered by it: uncovered %v", f, p.uncovered)
		}
	}
	w.touch("docs/x.md", "# x")
	if p := w.classify([]string{"docs/x.md"}); p.has("arch-pin") {
		t.Errorf("prose runs arch-pin: %v", keys(p))
	}
	// .claude/ccy/ is a tree scripts/qa-trees.tsv keeps out of every gate, but the gate still
	// reads this project's image Dockerfile in it (issue #408), so a change of it alone plans the
	// gate, and a change of anything else there does not (B65). (A fresh world: the loop above
	// wrote over the rule file.)
	w = newWorld(t)
	w.touch(".claude/ccy/Dockerfile", "FROM x")
	if p := w.classify([]string{".claude/ccy/Dockerfile"}); !p.has("arch-pin") {
		t.Errorf("the image Dockerfile the gate still reads does not plan arch-pin: %v", keys(p))
	}
	w.touch(".claude/ccy/claude-supervise.py", "URL = 'x86_64'")
	if p := w.classify([]string{".claude/ccy/claude-supervise.py"}); p.has("arch-pin") {
		t.Errorf("a file the gate never reads plans arch-pin: %v", keys(p))
	}
	if p := w.classify(nil, "playbooks/imports/gone.yml"); !p.has("arch-pin") {
		t.Errorf("a deleted play must run the gate: %v", keys(p))
	}
}

// Every semgrep rule gate still reads this project's own config inside .claude/ccy (issue
// #412), so a change of one of those files alone plans each gate; a change of a file the gates
// never read there plans none of them.
func TestTheSemgrepGatesRunForTheCCYConfigTheyStillRead(t *testing.T) {
	gates := []string{"gh-scopes", "find-race", "arch-pin", "argv-leak", "place-issued-token", "boot-hold", "gh-poll", "secret-screen", "temp-exclusive", "prompt-git", "notice-stack"}
	files := []string{".claude/ccy/.gitignore", ".claude/ccy/ccy.env", ".claude/ccy/ccy.env.local.dist", ".claude/ccy/mounts"}
	for _, f := range files {
		w := newWorld(t)
		w.touch(f, "X=1")
		p := w.classify([]string{f})
		for _, g := range gates {
			if !p.has(g) {
				t.Errorf("%s does not plan %s: %v", f, g, keys(p))
			}
		}
	}
	w := newWorld(t)
	w.touch(".claude/ccy/claude-supervise.py", "X = 1")
	p := w.classify([]string{".claude/ccy/claude-supervise.py"})
	for _, g := range gates {
		if p.has(g) {
			t.Errorf("a file the gates never read plans %s: %v", g, keys(p))
		}
	}
}

func TestThePatternsGateRunsWhenItsRulesFixtureOrToolChange(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{".semgrep/bash-conventions.yml", ".semgrep/bash-conventions.bash", "src-go/qa/patterns/run.go", "src-go/qa/cmd/qa-patterns/main.go"} {
		w.touch(f, "// x")
		p := w.classify([]string{f})
		if !p.has("patterns") || len(p.uncovered) != 0 || len(p.skipped) != 0 {
			t.Errorf("%s: checks %v uncovered %v skipped %v", f, keys(p), p.uncovered, p.skipped)
		}
	}
	// The wrapper, the library it runs and the table it reads change what the gate does.
	for _, f := range []string{"scripts/qa-patterns.bash", "scripts/lib/go-tool.bash", "scripts/qa-trees.tsv"} {
		if f != "scripts/qa-trees.tsv" {
			w.touch(f, "#!/usr/bin/bash")
		}
		if p := w.classify([]string{f}); !p.has("patterns") {
			t.Errorf("%s: checks %v", f, keys(p))
		}
	}
	w.touch(".semgrep/gh-scopes.yml", "# x")
	if p := w.classify([]string{".semgrep/gh-scopes.yml"}); p.has("patterns") {
		t.Fatalf("another rule file: %v", keys(p))
	}
}

func TestTheShellGateRunsWhenItsToolDiscoveryWrapperOrTableChange(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{"src-go/qa/bash/run.go", "src-go/qa/cmd/qa-bash/main.go", "src-go/qa/internal/repofiles/repofiles.go"} {
		w.touch(f, "// x")
		p := w.classify([]string{f})
		if !p.has("bash") || len(p.uncovered) != 0 || len(p.skipped) != 0 {
			t.Errorf("%s: checks %v uncovered %v skipped %v", f, keys(p), p.uncovered, p.skipped)
		}
	}
	for _, f := range []string{"scripts/qa-bash.bash", "scripts/lib/go-tool.bash", "scripts/qa-trees.tsv"} {
		if f != "scripts/qa-trees.tsv" {
			w.touch(f, "#!/usr/bin/bash")
		}
		if p := w.classify([]string{f}); !p.has("bash") {
			t.Errorf("%s: checks %v", f, keys(p))
		}
	}
	w.touch("scripts/other.bash", "#!/usr/bin/bash")
	if p := w.classify([]string{"scripts/other.bash"}); p.has("bash") {
		t.Fatalf("an ordinary shell script runs the whole shell gate: %v", keys(p))
	}
}

func TestThePythonGateRunsWhenItsToolPinConfigOrTableChange(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{"src-go/qa/python/run.go", "src-go/qa/cmd/qa-python/main.go", "src-go/qa/internal/repofiles/repofiles.go", "ruff.toml"} {
		w.touch(f, "// x")
		p := w.classify([]string{f})
		if !p.has("python") || len(p.uncovered) != 0 || len(p.skipped) != 0 {
			t.Errorf("%s: checks %v uncovered %v skipped %v", f, keys(p), p.uncovered, p.skipped)
		}
	}
	// The wrapper, the library it runs, the pin and the table it reads change what the gate does.
	for _, f := range []string{"scripts/qa-python.bash", "scripts/lib/go-tool.bash", "scripts/qa-trees.tsv", ".qa-versions"} {
		switch f {
		case "scripts/qa-python.bash", "scripts/lib/go-tool.bash":
			w.touch(f, "#!/usr/bin/bash")
		case ".qa-versions":
			w.touch(f, "RUFF=1\n")
		}
		if p := w.classify([]string{f}); !p.has("python") {
			t.Errorf("%s: checks %v", f, keys(p))
		}
	}
	w.touch("scripts/other.py", "# x")
	if p := w.classify([]string{"scripts/other.py"}); p.has("python") {
		t.Fatalf("an ordinary Python file runs the whole gate: %v", keys(p))
	}
}

// J: the js gate runs whole when its tool, its wrapper, the shared discovery, the lint config or
// the table it reads change; an ordinary extension file is still only parse-checked and linted.
func TestTheJSGateRunsWhenItsToolWrapperConfigOrTableChange(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{"src-go/qa/js/run.go", "src-go/qa/cmd/qa-js/main.go", "src-go/qa/internal/repofiles/repofiles.go", "extensions/.eslintrc.json"} {
		w.touch(f, "// x")
		p := w.classify([]string{f})
		if !p.has("js") || len(p.uncovered) != 0 || len(p.skipped) != 0 {
			t.Errorf("%s: checks %v uncovered %v skipped %v", f, keys(p), p.uncovered, p.skipped)
		}
	}
	for _, f := range []string{"scripts/qa-js.bash", "scripts/lib/go-tool.bash", "scripts/qa-trees.tsv"} {
		if f != "scripts/qa-trees.tsv" {
			w.touch(f, "#!/usr/bin/bash")
		}
		if p := w.classify([]string{f}); !p.has("js") {
			t.Errorf("%s: checks %v", f, keys(p))
		}
	}
	w.touch("extensions/ext@x/extension.js", "// x")
	if p := w.classify([]string{"extensions/ext@x/extension.js"}); p.has("js") || !p.has("eslint") {
		t.Fatalf("an ordinary extension file runs only the per-file checks: %v", keys(p))
	}
}

func TestParityReferencesRunTheGoGateAndStillClassify(t *testing.T) {
	w := newWorld(t)
	w.touch("files/var/local/claude-yolo/lib/common-pure.bash", "#!/usr/bin/bash")
	w.touch("helpers/agent_bus/declare.py", "# x")
	p := w.classify([]string{"files/var/local/claude-yolo/lib/common-pure.bash"})
	if !p.has("go") || !p.has("shellcheck") {
		t.Fatalf("shell parity reference: %v", keys(p))
	}
	p = w.classify([]string{"helpers/agent_bus/declare.py"})
	if !p.has("go") || !p.has("ruff") {
		t.Fatalf("python parity reference: %v", keys(p))
	}
}

func TestTemplatesRunTheCheapGateButAreNotCovered(t *testing.T) {
	w := newWorld(t)
	w.touch("files/home/x.j2", "#!/usr/bin/bash")
	p := w.classify([]string{"files/home/x.j2"})
	if !p.has("bash-limits") || p.has("shellcheck") || p.has("ruff") || p.covered["files/home/x.j2"] {
		t.Fatalf("a template: %v", keys(p))
	}
}

// A Python template is compiled by the python gate, so an edit to one runs it; another template
// still only asks the cheap gate.
func TestAPythonTemplateRunsThePythonGate(t *testing.T) {
	w := newWorld(t)
	w.touch("files/home/tool.j2", "#!/usr/bin/env python3")
	p := w.classify([]string{"files/home/tool.j2"})
	if !p.has("python") || p.has("ruff") || p.covered["files/home/tool.j2"] {
		t.Fatalf("a Python template: %v", keys(p))
	}
	w.touch("files/home/other.j2", "#!/usr/bin/bash")
	if p := w.classify([]string{"files/home/other.j2"}); p.has("python") {
		t.Fatalf("a shell template runs the python gate: %v", keys(p))
	}
}

func TestExcludedShellIsSkippedButStillAsksTheBashLimitsGateLikeBefore(t *testing.T) {
	w := newWorld(t)
	w.touch("untracked/x.bash", "#!/usr/bin/bash")
	p := w.classify([]string{"untracked/x.bash"})
	if !reflect.DeepEqual(p.skipped, []string{"untracked/x.bash"}) || p.has("shellcheck") || p.has("toolchain") || len(p.uncovered) != 0 {
		t.Fatalf("skipped %v checks %v", p.skipped, keys(p))
	}
}

func TestDeletedFilesOweOnlyTheWholeGates(t *testing.T) {
	w := newWorld(t)
	w.touch("scripts/keep.bash", "#!/usr/bin/bash")
	p := w.classify(nil, "scripts/gone.bash", "src-go/internal/old/old.go", "docs/gone.md", "playbooks/old.yml", "scripts/gone.py", "files/home/.local/bin/listed-tool", "untracked/gone.js", ".semgrep/gh-scopes.fixture", ".qa-versions")
	if !p.has("bash-limits") || !p.has("go") || !p.has("docs") || !p.has("gh-scopes") || !p.has("toolchain") {
		t.Fatalf("whole gates: %v", keys(p))
	}
	for _, id := range []string{"bash-syntax", "shellcheck", "shell-directives", "semgrep", "ruff", "ansible-syntax", "ansible-patterns"} {
		if p.has(id) {
			t.Errorf("a deleted file has nothing for %s", id)
		}
	}
	if !reflect.DeepEqual(p.goFiles, []string{"src-go/internal/old/old.go"}) {
		t.Fatalf("a deleted Go file is in the closure list: %v", p.goFiles)
	}
	if !p.covered["src-go/internal/old/old.go"] || !p.covered["docs/gone.md"] {
		t.Fatalf("covered: %v", p.covered)
	}
	if !p.has("ansible-pause") {
		t.Fatalf("a deleted playbook runs the pause gate over what remains: %v", keys(p))
	}
	want := []string{"scripts/gone.py"}
	slices.Sort(want)
	got := slices.Clone(p.uncovered)
	slices.Sort(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("a deleted file nothing covers is named: %v", got)
	}
	if !reflect.DeepEqual(p.skipped, []string{"untracked/gone.js"}) {
		t.Fatalf("skipped: %v", p.skipped)
	}
}

func TestUnreadableFileStopsClassification(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	if err := s.classify(context.Background(), collected{existing: []string{"no-such-file"}}); err == nil {
		t.Fatal("a file that cannot be opened must not be classified as 'not a script'")
	}
}

func TestUnmatchedFileIsUncovered(t *testing.T) {
	w := newWorld(t)
	w.touch(".github/workflows/ci.txt", "name: x")
	p := w.classify([]string{".github/workflows/ci.txt"})
	if !reflect.DeepEqual(p.uncovered, []string{".github/workflows/ci.txt"}) {
		t.Fatalf("uncovered: %v", p.uncovered)
	}
}

// GitHub runs a workflow under either extension, and toolchain's TestEveryWorkflowSetsUpTheGoFloor
// reads both, so the real routing sends both to the go check, covered.
func TestAWorkflowOfEitherExtensionRunsTheGoCheck(t *testing.T) {
	for _, rel := range []string{".github/workflows/ci.yml", ".github/workflows/ci.yaml"} {
		w := newWorld(t)
		w.touch(rel, "name: x")
		p := w.classify([]string{rel})
		if !p.has("go") || !p.covered[rel] || len(p.uncovered) != 0 {
			t.Errorf("%s: go check %v, covered %v, uncovered %v", rel, p.has("go"), p.covered[rel], p.uncovered)
		}
	}
}

// A .semgrep/ file that no gate reads is reported uncovered, not called covered and not hidden
// as an excluded tree (SPEC-qa-changed B33).
func TestASemgrepFileNothingReadsIsUncovered(t *testing.T) {
	w := newWorld(t)
	w.touch(".semgrep/unread.yml", "rules: []")
	w.touch(".semgrep/unread.py", "# x")
	for f, checks := range map[string][]string{
		".semgrep/unread.yml": {"gitleaks", "go", "hooks-path", "nested-scratch"},               // go: B83, the tree walks
		".semgrep/unread.py":  {"gitleaks", "go", "hooks-path", "nested-scratch", "unit-tests"}, // unit-tests: B85
	} {
		p := w.classify([]string{f})
		if !reflect.DeepEqual(p.uncovered, []string{f}) || len(p.skipped) != 0 || !reflect.DeepEqual(keys(p), checks) {
			t.Errorf("%s: uncovered %v skipped %v checks %v", f, p.uncovered, p.skipped, keys(p))
		}
	}
}

func TestPlaybookListFailureIsAnError(t *testing.T) {
	w := newWorld(t)
	w.touch("tasks/t.yml", "- name: x")
	w.runner.replies["git ls-files -z -- *.yml *.yaml"] = proc.Result{Stderr: "fatal", Code: 128}
	s := w.session()
	if err := s.classify(context.Background(), collected{existing: []string{"tasks/t.yml"}}); err == nil {
		t.Fatal("a failed playbook listing must stop the run")
	}
}

// Review nit 8: the whole ansible-syntax and deployed-drift gates rerun when their Go tool, their
// wrapper or (for the first) the shared discovery change, as the other ports' gates do.
func TestAnEditToAGateWithNoPerFileCheckRunsItWhole(t *testing.T) {
	for check, files := range map[string][]string{
		"ansible-syntax-gate": {
			"src-go/qa/ansiblesyntax/run.go", "src-go/qa/cmd/qa-ansible-syntax/main.go", "scripts/qa-ansible-syntax.bash",
			"scripts/lib/go-tool.bash", "scripts/qa-trees.tsv", "src-go/qa/internal/repofiles/repofiles.go",
		},
		"deployed-drift": {"src-go/qa/deployeddrift/run.go", "src-go/qa/cmd/qa-deployed-drift/main.go", "scripts/qa-deployed-drift.bash"},
	} {
		for _, f := range files {
			w := newWorld(t)
			if f != "scripts/qa-trees.tsv" { // the world already holds the real table, which must stay valid
				w.touch(f, "// x")
			}
			if p := w.classify([]string{f}); !p.has(check) || len(p.uncovered) != 0 {
				t.Errorf("%s does not run %s: %v uncovered %v", f, check, keys(p), p.uncovered)
			}
		}
	}
	w := newWorld(t)
	w.touch("src-go/qa/bash/run.go", "// x")
	if p := w.classify([]string{"src-go/qa/bash/run.go"}); p.has("ansible-syntax-gate") || p.has("deployed-drift") {
		t.Errorf("an unrelated port runs the wrong gate: %v", keys(p))
	}
}

// An edit to a playbook or task file, to the pause gate's own sources or to its fixtures runs the
// whole pause gate, and the fixtures count as covered.
func TestAPauseGateEditRunsTheGate(t *testing.T) {
	for _, f := range []string{
		"playbooks/imports/play-x.yml", "tasks/deep/t.yml", "tasks/t.yaml",
		"src-go/qa/ansiblepause/scan.go", "src-go/qa/cmd/qa-ansible-pause/main.go", "scripts/qa-ansible-pause.bash",
	} {
		w := newWorld(t)
		w.touch(f, "- name: x")
		p := w.classify([]string{f})
		if !p.has("ansible-pause") || len(p.uncovered) != 0 {
			t.Errorf("%s: %v uncovered %v", f, keys(p), p.uncovered)
		}
	}
	// The fixtures are read by the Go tests of the rule (E17), so they run the go check, which
	// covers them; the gate itself never reads them.
	for _, f := range []string{"tests/fixtures/ansible-pause/flagged.yml", "tests/fixtures/ansible-pause/clean.yml"} {
		w := newWorld(t)
		w.touch(f, "- name: x")
		p := w.classify([]string{f})
		if !p.has("go") || p.has("ansible-pause") || len(p.uncovered) != 0 {
			t.Errorf("%s: %v uncovered %v", f, keys(p), p.uncovered)
		}
	}
	w := newWorld(t)
	w.touch("vars/v.yml", "a: 1")
	if p := w.classify([]string{"vars/v.yml"}); p.has("ansible-pause") {
		t.Errorf("a vars file must not run the pause gate: %v", keys(p))
	}
}

// A change to a file whose scripts the shell half of proc-read-ends-with-process judges (a shell
// script, a play, a template), or to the gate itself, runs the gate whole; its fixtures run the go
// check too.
func TestTheProcReadShellGateRunsForTheFilesItJudges(t *testing.T) {
	for f, text := range map[string]string{
		"scripts/x.bash": "#!/usr/bin/bash", "files/x/tool": "#!/usr/bin/env bash",
		"playbooks/imports/play-x.yml": "- name: x", "tasks/t.yaml": "- name: x", "roles/r/tasks/main.yml": "- name: x",
		"files/x/tool.bash.j2": "#!/usr/bin/bash", "scripts/qa-proc-read-shell.bash": "#!/usr/bin/bash",
		"src-go/qa/procreadshell/run.go": "// x", "src-go/qa/cmd/qa-proc-read-shell/main.go": "// x",
		"src-go/qa/internal/procread/procread.go": "// x", "src-go/qa/internal/playscripts/playscripts.go": "// x",
		"src-go/qa/internal/probeexit/jinja.go":     "// x",
		"tests/fixtures/proc-read-shell/clean.bash": "#!/usr/bin/bash",
	} {
		w := newWorld(t)
		w.touch(f, text)
		if p := w.classify([]string{f}); !p.has("proc-read-shell") {
			t.Errorf("%s does not run proc-read-shell: %v", f, keys(p))
		}
	}
	w := newWorld(t)
	w.touch("tests/fixtures/proc-read-shell/flagged.bash", "#!/usr/bin/bash")
	if p := w.classify([]string{"tests/fixtures/proc-read-shell/flagged.bash"}); !p.has("go") {
		t.Errorf("a fixture does not run the go check: %v", keys(p))
	}
	w.touch("vars/v.yml", "a: 1")
	if p := w.classify([]string{"vars/v.yml"}); p.has("proc-read-shell") {
		t.Errorf("a vars file runs the gate: %v", keys(p))
	}
}

// A change to a file whose scripts the download gate judges (a shell script, a play, a document, a
// template, an image's build file), or to the gate itself, runs the gate whole; its fixtures run
// the go check too.
func TestTheDownloadGateRunsForTheFilesItJudges(t *testing.T) {
	for f, text := range map[string]string{
		"scripts/x.bash": "#!/usr/bin/bash", "files/x/tool": "#!/usr/bin/env bash",
		"playbooks/imports/play-x.yml": "- name: x", "tasks/t.yaml": "- name: x", "roles/r/tasks/main.yml": "- name: x",
		"docs/x.md": "# x", "CLAUDE/Plan/00001-x/notes.md": "# x", "files/x/tool.bash.j2": "#!/usr/bin/bash",
		"files/x/Dockerfile": "FROM x", "files/x/Containerfile.build": "FROM x",
		"scripts/qa-download-fail.bash": "#!/usr/bin/bash", "src-go/qa/downloadfail/run.go": "// x",
		"src-go/qa/cmd/qa-download-fail/main.go": "// x", "src-go/qa/internal/fetchfail/use.go": "// x",
		"src-go/qa/internal/playscripts/playscripts.go": "// x", "src-go/qa/internal/probeexit/jinja.go": "// x",
		"tests/fixtures/download-without-fail/flagged.bash": "#!/usr/bin/bash",
	} {
		w := newWorld(t)
		w.touch(f, text)
		if p := w.classify([]string{f}); !p.has("download-fail") {
			t.Errorf("%s does not run download-fail: %v", f, keys(p))
		}
	}
	w := newWorld(t)
	w.touch("tests/fixtures/download-without-fail/clean.bash", "#!/usr/bin/bash")
	if p := w.classify([]string{"tests/fixtures/download-without-fail/clean.bash"}); !p.has("go") {
		t.Errorf("a fixture does not run the go check: %v", keys(p))
	}
	w.touch("vars/v.yml", "a: 1")
	if p := w.classify([]string{"vars/v.yml"}); p.has("download-fail") {
		t.Errorf("a vars file runs the download gate: %v", keys(p))
	}
}

// An edit to the VM-test manifest, the Fedora version, the host's validator, a guest script, the
// gate's wrapper, Go package or command, the shared discovery or the trees table runs the whole
// vmtest-manifest gate (SPEC-qa-changed B46); the manifest counts as covered by it; the wrapper
// is not also picked as a suite. A deleted input owes the gate. Other vars files, other
// helpers/vmtest modules and the vmtest CLI do not.
func TestAVmtestManifestInputEditRunsTheGate(t *testing.T) {
	t.Parallel()
	inputs := []string{
		"vars/vm-test-scenarios.yml", "vars/fedora-version.yml",
		"helpers/vmtest/scenarios.py", "helpers/vmtest/upstream.py", "helpers/vmtest/validate_manifest.py",
		"files/home/.local/share/vmtest/guest-acceptance-server.bash", "files/home/.local/share/vmtest/guest-prepare-x.bash",
		"scripts/qa-vmtest-manifest.bash", "src-go/qa/vmtestmanifest/guest.go", "src-go/qa/cmd/qa-vmtest-manifest/main.go",
		"src-go/qa/internal/repofiles/repofiles.go", "scripts/lib/go-tool.bash", "scripts/qa-trees.tsv",
	}
	for _, f := range inputs {
		w := newWorld(t)
		if f != "scripts/qa-trees.tsv" { // the world already has a valid table
			w.touch(f, "a: 1\n")
		}
		p := w.classify([]string{f})
		if !p.has("vmtest-manifest") {
			t.Errorf("%s: %v", f, keys(p))
		}
		if f == "scripts/qa-vmtest-manifest.bash" && len(p.suites) != 0 {
			t.Errorf("%s was also picked as a suite: %+v", f, p.suites)
		}
		if f == "vars/vm-test-scenarios.yml" && len(p.uncovered) != 0 {
			t.Errorf("%s uncovered %v", f, p.uncovered)
		}
	}
	for _, f := range inputs {
		w := newWorld(t)
		if p := w.classify(nil, f); !p.has("vmtest-manifest") {
			t.Errorf("a deleted %s owes the gate: %v", f, keys(p))
		}
	}
	for _, f := range []string{"vars/other.yml", "helpers/vmtest/freshness.py", "src-go/internal/vmtest/run.go", "files/home/.local/share/vmtest/guest-cleanup.bash", "docs/vm-acceptance-testing.md"} {
		w := newWorld(t)
		w.touch(f, "x = 1\n")
		if p := w.classify([]string{f}); p.has("vmtest-manifest") {
			t.Errorf("%s must not run the vmtest-manifest gate: %v", f, keys(p))
		}
	}
}

// An edit to the pins, the Go floor, the toolchain gate's wrapper, Go package or command, or the
// wrapper library runs the whole toolchain gate; .qa-versions counts as covered by it. A deleted
// pin file still owes the gate (it is a whole check), and a vars file does not run it.
func TestAToolchainInputEditRunsTheGate(t *testing.T) {
	for _, f := range []string{
		".qa-versions", "src-go/go.mod", "src-go/qa/toolchain/versions.go", "src-go/qa/cmd/qa-toolchain/main.go",
		"scripts/qa-toolchain.bash", "scripts/lib/go-tool.bash",
	} {
		w := newWorld(t)
		w.touch(f, "RUFF=0.16.8")
		p := w.classify([]string{f})
		if !p.has("toolchain") || len(p.uncovered) != 0 {
			t.Errorf("%s: %v uncovered %v", f, keys(p), p.uncovered)
		}
	}
	w := newWorld(t)
	if p := w.classify(nil, ".qa-versions"); !p.has("toolchain") || len(p.uncovered) != 0 {
		t.Errorf("a deleted .qa-versions: %v uncovered %v", keys(p), p.uncovered)
	}
	w = newWorld(t)
	w.touch("vars/v.yml", "a: 1")
	if p := w.classify([]string{"vars/v.yml"}); p.has("toolchain") {
		t.Errorf("a vars file must not run the toolchain gate: %v", keys(p))
	}
}

// The helper-tests gate is not a qa-changed check (SPEC-qa-helper-tests B9): its Go package and
// command are src-go files, so the go check (which runs their tests) covers them; its wrapper is a
// shell file, so the shell checks cover it; the Python runner it drives is a helper, so ruff and the
// mirrored unit test cover it. None of them runs the whole 1400-test suite.
func TestTheHelperTestsGateInputsRouteToTheChecksThatCoverThem(t *testing.T) {
	cases := []struct {
		file string
		want []string
		not  []string
	}{
		{"src-go/qa/helpertests/run.go", []string{"go"}, []string{"unit-tests", "bash-syntax"}},
		{"src-go/qa/cmd/qa-helper-tests/main.go", []string{"go"}, []string{"unit-tests", "bash-syntax"}},
		{"scripts/qa-helper-tests.bash", []string{"bash-syntax", "shellcheck", "bash-limits", "go"}, nil},
		{"helpers/qa_environment/unittest_counts.py", []string{"ruff", "unit-tests", "go"}, nil},
	}
	for _, c := range cases {
		w := newWorld(t)
		body := "#!/usr/bin/env bash\n"
		if strings.HasSuffix(c.file, ".go") {
			body = "package x\n"
		}
		w.touch(c.file, body)
		w.touch("tests/helpers/qa_environment/test_unittest_counts.py", "x = 1\n")
		p := w.classify([]string{c.file})
		for _, id := range c.want {
			if !p.has(id) {
				t.Errorf("%s does not run %s: %v", c.file, id, keys(p))
			}
		}
		for _, id := range c.not {
			if p.has(id) {
				t.Errorf("%s runs %s: %v", c.file, id, keys(p))
			}
		}
		if len(p.uncovered) != 0 {
			t.Errorf("%s is uncovered: %v", c.file, p.uncovered)
		}
	}
}

// A changed Python or shell file (by name or by shebang) runs the ready-wait gate over that file
// only; other files do not, and a deleted file has nothing to judge.
func TestAChangedSourceFileRunsTheReadyWaitGateOnThatFile(t *testing.T) {
	w := newWorld(t)
	w.touch("helpers/one.py", "x = 1")
	w.touch("scripts/two.bash", "#!/usr/bin/bash")
	w.touch("files/home/.local/bin/py-tool", "#!/usr/bin/env python3")
	w.touch("files/home/.local/bin/sh-tool", "#!/usr/bin/bash")
	for _, f := range []string{"helpers/one.py", "scripts/two.bash", "files/home/.local/bin/py-tool", "files/home/.local/bin/sh-tool"} {
		p := w.classify([]string{f})
		if got := p.items("ready-wait-files"); !reflect.DeepEqual(got, []string{f}) {
			t.Errorf("%s: ready-wait-files items %v", f, got)
		}
		if p.has("ready-wait") {
			t.Errorf("%s ran the whole ready-wait gate: %v", f, keys(p))
		}
	}
	p := w.classify([]string{"helpers/one.py", "scripts/two.bash"})
	if got := p.items("ready-wait-files"); !reflect.DeepEqual(got, []string{"helpers/one.py", "scripts/two.bash"}) {
		t.Errorf("both files: %v", got)
	}
	w.touch("docs/a.md", "# a")
	if p = w.classify([]string{"docs/a.md"}); p.has("ready-wait-files") {
		t.Errorf("a markdown file ran the ready-wait gate: %v", keys(p))
	}
	if p = w.classify(nil, "helpers/gone.py", "scripts/gone.bash"); p.has("ready-wait-files") {
		t.Errorf("a deleted file has nothing for ready-wait-files: %v", keys(p))
	}
}

// An edit to the ready-wait rule, its fixtures, its script, Go package or command runs the whole
// ready-wait gate, the .semgrep files count as covered, and the script is not also picked as a
// suite. An ordinary Python or shell file does not run it (the gate scans every tracked file).
func TestAReadyWaitGateEditRunsTheGate(t *testing.T) {
	for _, f := range []string{
		".semgrep/ready-wait.yml", ".semgrep/ready-wait.py", ".semgrep/ready-wait.bash",
		"src-go/qa/readywait/rule.go", "src-go/qa/cmd/qa-ready-wait-rules/main.go", "scripts/qa-ready-wait-rules.bash",
	} {
		w := newWorld(t)
		w.touch(f, "x")
		p := w.classify([]string{f})
		if !p.has("ready-wait") || len(p.uncovered) != 0 {
			t.Errorf("%s: %v uncovered %v", f, keys(p), p.uncovered)
		}
		if f == "scripts/qa-ready-wait-rules.bash" || f == ".semgrep/ready-wait.yml" {
			if len(p.suites) != 0 {
				t.Errorf("%s was also picked as a suite: %+v", f, p.suites)
			}
		}
	}
	w := newWorld(t)
	w.touch("helpers/other.py", "x = 1\n")
	if p := w.classify([]string{"helpers/other.py"}); p.has("ready-wait") {
		t.Errorf("an ordinary Python file must not run the ready-wait gate: %v", keys(p))
	}
}

// A change to an active plan's shell script or to a file under a plan's logs/ directory, or to the
// plan-script-logging gate's own script, Go package, command or the shared discovery, runs the whole
// gate; so does the deletion of such a script (the gate judges what remains). The glob is
// deliberately wider than the gate's scope, so a shell file under Completed/ or the plan tooling
// runs it too (pinned below). A plan's Markdown file, a playbook and an ordinary Python file do not.
func TestAPlanScriptLoggingEditRunsTheGate(t *testing.T) {
	for _, f := range []string{
		"CLAUDE/Plan/00130-x/run.bash", "CLAUDE/Plan/00130-x/sub/deep.sh", "CLAUDE/Plan/00130-x/logs/run.txt",
		"scripts/qa-plan-script-logging.bash", "src-go/qa/planscriptlogging/scan.go",
		"src-go/qa/cmd/qa-plan-script-logging/main.go", "src-go/qa/go.mod",
	} {
		w := newWorld(t)
		w.touch(f, "#!/usr/bin/bash\n")
		p := w.classify([]string{f})
		if !p.has("plan-script-logging") || len(p.uncovered) != 0 {
			t.Errorf("%s: %v uncovered %v", f, keys(p), p.uncovered)
		}
		if f == "scripts/qa-plan-script-logging.bash" && len(p.suites) != 0 {
			t.Errorf("%s was also picked as a suite: %+v", f, p.suites)
		}
	}
	for _, f := range []string{"CLAUDE/Plan/Completed/00099-x/run.bash", "CLAUDE/Plan/_planlib.inc.bash", "CLAUDE/Plan/mkplan.bash"} {
		w := newWorld(t)
		w.touch(f, "#!/usr/bin/bash\n")
		if p := w.classify([]string{f}); !p.has("plan-script-logging") {
			t.Errorf("%s: the over-match is pinned, it must run the gate: %v", f, keys(p))
		}
	}
	w := newWorld(t)
	if p := w.classify(nil, "CLAUDE/Plan/00130-x/gone.bash"); !p.has("plan-script-logging") {
		t.Errorf("a deleted plan script owes the gate: %v", keys(p))
	}
	for _, f := range []string{"CLAUDE/Plan/00130-x/PLAN.md", "playbooks/imports/play-x.yml", "helpers/other.py"} {
		w = newWorld(t)
		w.touch(f, "x")
		if p := w.classify([]string{f}); p.has("plan-script-logging") {
			t.Errorf("%s must not run the plan-script-logging gate: %v", f, keys(p))
		}
	}
}

// A change to the version-pin manifest (which it covers), to a playbook, to the agent-bus pin file
// or to the gate's own script, Go package or command runs the whole version-pins gate; so does the
// deletion of a playbook (the pin naming it is then wrong). A task file and an ordinary Python file
// do not, and the gate's script is not also picked as a suite.
func TestAVersionPinsEditRunsTheGate(t *testing.T) {
	for _, f := range []string{
		"vars/version-pins.yml", "playbooks/imports/play-x.yml", "playbooks/imports/optional/common/play-y.yml",
		"files/usr/local/share/agent-bus/tuwunel.pin", "scripts/qa-version-pins.bash",
		"src-go/qa/versionpins/resolve.go", "src-go/qa/cmd/qa-version-pins/main.go",
	} {
		w := newWorld(t)
		w.touch(f, "a: 1\n")
		p := w.classify([]string{f})
		if !p.has("version-pins") || len(p.uncovered) != 0 {
			t.Errorf("%s: %v uncovered %v", f, keys(p), p.uncovered)
		}
		if (f == "scripts/qa-version-pins.bash" || f == "vars/version-pins.yml") && len(p.suites) != 0 {
			t.Errorf("%s was also picked as a suite: %+v", f, p.suites)
		}
	}
	w := newWorld(t)
	w.touch("vars/version-pins.yml", "version_pins: []\n")
	if p := w.classify([]string{"vars/version-pins.yml"}); !p.covered["vars/version-pins.yml"] {
		t.Errorf("the manifest must count as covered by the gate: %+v", p.covered)
	}
	// The Python validator is pinned to the gate's shape by a Go test, so a change to it runs the go check.
	w = newWorld(t)
	w.touch("helpers/version_pins/manifest.py", "x = 1\n")
	if p := w.classify([]string{"helpers/version_pins/manifest.py"}); !p.has("go") {
		t.Errorf("the Python manifest validator must run the go check: %v", keys(p))
	}
	w = newWorld(t)
	if p := w.classify(nil, "playbooks/imports/play-gone.yml"); !p.has("version-pins") {
		t.Errorf("a deleted playbook owes the gate: %v", keys(p))
	}
	for _, f := range []string{"tasks/x.yml", "helpers/other.py", "CLAUDE/Plan/00130-x/PLAN.md"} {
		w = newWorld(t)
		w.touch(f, "x")
		if p := w.classify([]string{f}); p.has("version-pins") {
			t.Errorf("%s must not run the version-pins gate: %v", f, keys(p))
		}
	}
}

// The dependency gates (Plan 00204) run whole for src-go's go.mod, go.sum, allowlist and vendor
// tree, and for their own wrappers and Go code; govulncheck's pin (the qa module's go.mod) runs
// go-vuln. The allowlist is covered by go-deps; an ordinary src-go file runs neither.
func TestADependencyChangeRunsTheDependencyGates(t *testing.T) {
	for f, want := range map[string][]string{
		"src-go/go-deps.allowlist":                     {"go-deps"},
		"src-go/go.mod":                                {"go-deps", "go-vuln", "go"},
		"src-go/go.sum":                                {"go-deps", "go-vuln", "go"},
		"src-go/vendor/modules.txt":                    {"go-deps", "go-vuln", "go"},
		"src-go/vendor/golang.org/x/sys/unix/mkall.sh": {"go-deps", "go-vuln"},
		"src-go/qa/go.mod":                             {"go-vuln", "go"},
		"scripts/qa-go-deps.bash":                      {"go-deps", "go-vuln"},
		"scripts/qa-go-vuln.bash":                      {"go-deps", "go-vuln"},
		"src-go/qa/godeps/run.go":                      {"go-deps", "go-vuln", "go"},
		"src-go/qa/cmd/qa-go-vuln/main.go":             {"go-deps", "go-vuln", "go"},
	} {
		w := newWorld(t)
		w.touch(f, "x\n")
		p := w.classify([]string{f})
		for _, check := range want {
			if !p.has(check) {
				t.Errorf("%s does not run %s: %v", f, check, keys(p))
			}
		}
		if len(p.uncovered) != 0 {
			t.Errorf("%s is uncovered: %v", f, p.uncovered)
		}
	}
	for _, f := range []string{"src-go/internal/ui/frame/frame.go", "src-go/qa/versionpins/run.go"} {
		w := newWorld(t)
		w.touch(f, "x\n")
		if p := w.classify([]string{f}); p.has("go-deps") || p.has("go-vuln") {
			t.Errorf("%s must not run the dependency gates: %v", f, keys(p))
		}
	}
	w := newWorld(t)
	if p := w.classify(nil, "src-go/go.sum"); !p.has("go-deps") {
		t.Errorf("a deleted go.sum owes the gate: %v", keys(p))
	}
}

// A PLAN.md change, and the plan-coherence gate's own files, run the gate whole.
func TestAPlanMdChangeRunsThePlanCoherenceGate(t *testing.T) {
	for _, f := range []string{
		"CLAUDE/Plan/00001-x/PLAN.md",
		"CLAUDE/Plan/Completed/00002-y/PLAN.md",
		"scripts/qa-plan-coherence.bash",
		"src-go/qa/plancoherence/scan.go",
		"src-go/qa/cmd/qa-plan-coherence/main.go",
	} {
		w := newWorld(t)
		w.touch(f, "x = 1\n")
		p := w.classify([]string{f})
		if !p.has("plan-coherence") {
			t.Errorf("%s does not run plan-coherence: %v", f, keys(p))
		}
	}
	w := newWorld(t)
	w.touch("CLAUDE/Plan/00001-x/README.md", "x\n")
	if p := w.classify([]string{"CLAUDE/Plan/00001-x/README.md"}); p.has("plan-coherence") {
		t.Errorf("a plan README must not run plan-coherence: %v", keys(p))
	}
}

// The plan folders' own tests run whole for a change to a plan's Python or shell (the checkers
// the tests load, and the tests themselves), for a deleted one, and for a change to the gate's
// script, Go package, command or runner, and for the agent-bus helpers the plan checkers import;
// a plan's Markdown and an ordinary helper do not run them.
func TestAPlanCheckerChangeRunsThePlanTestsGate(t *testing.T) {
	for _, f := range []string{
		"CLAUDE/Plan/00161-agent-team-bus-matrix/acceptance_check.py",
		"CLAUDE/Plan/00161-agent-team-bus-matrix/test_acceptance_check.py",
		"CLAUDE/Plan/00214-update-all-changed-plays/check-changed-plays.bash",
		"CLAUDE/Plan/00194-agent-bus-live-delivery-supervisor-plugin/_acceptance-goodbye.inc.bash",
		"scripts/qa-plan-tests.bash",
		"src-go/qa/plantests/run.go",
		"src-go/qa/cmd/qa-plan-tests/main.go",
		"helpers/qa_environment/unittest_counts.py",
		"helpers/pingbus/protocol.py",
		"helpers/agent_bus/teamfile.py",
		"helpers/agent_bus_lxc/members.py",
	} {
		w := newWorld(t)
		w.touch(f, "x = 1\n")
		p := w.classify([]string{f})
		if !p.has("plan-tests") {
			t.Errorf("%s does not run plan-tests: %v", f, keys(p))
		}
		if len(p.uncovered) != 0 {
			t.Errorf("%s is uncovered: %v", f, p.uncovered)
		}
	}
	w := newWorld(t)
	if p := w.classify(nil, "CLAUDE/Plan/00161-agent-team-bus-matrix/test_gone.py"); !p.has("plan-tests") {
		t.Errorf("a deleted plan test owes the gate: %v", keys(p))
	}
	for _, f := range []string{"CLAUDE/Plan/00161-agent-team-bus-matrix/PLAN.md", "helpers/other.py"} {
		w = newWorld(t)
		w.touch(f, "x = 1\n")
		if p := w.classify([]string{f}); p.has("plan-tests") {
			t.Errorf("%s must not run plan-tests: %v", f, keys(p))
		}
	}
}

// The checker sweeps (checker-copies-cited-constant, plain-member-bundle) judge every active plan
// checker, test suite and script; a change to one runs those two modules, and only those, so a
// copy of a product value is caught on the branch that adds it (issue 406). A plan's Markdown,
// a deleted checker and an ordinary helper do not run them.
func TestAPlanCheckerChangeRunsTheCheckerSweeps(t *testing.T) {
	sweeps := []string{
		"tests.helpers.plan_acceptance.test_cited_constant_copy_rule",
		"tests.helpers.plan_acceptance.test_plain_member_bundle_rule",
	}
	for _, f := range []string{
		"CLAUDE/Plan/00178-agent-team-history-export/export.bash",
		"CLAUDE/Plan/00201-x/m7_check.py",
		"CLAUDE/Plan/00203-x/_triage-hs.inc.bash",
		"scripts/test-ccy-teams-command.bash",
		"tests/helpers/agent_bus/test_health.py",
	} {
		w := newWorld(t)
		w.touch(f, "x = 1")
		p := w.classify([]string{f})
		for _, m := range sweeps {
			if !slices.Contains(p.items("unit-tests"), m) {
				t.Errorf("%s does not run %s: %v", f, m, p.items("unit-tests"))
			}
		}
		if len(p.uncovered) != 0 {
			t.Errorf("%s is uncovered: %v", f, p.uncovered)
		}
	}
	w := newWorld(t)
	w.touch("CLAUDE/Plan/00178-x/export.bash", "#!/usr/bin/env bash")
	if got := w.classify([]string{"CLAUDE/Plan/00178-x/export.bash"}).items("unit-tests"); !reflect.DeepEqual(got, sweeps) {
		t.Errorf("a plan script runs exactly the sweeps, got %v", got)
	}
	for _, f := range []string{"CLAUDE/Plan/00178-x/PLAN.md", "helpers/other.py"} {
		w = newWorld(t)
		w.touch(f, "x = 1")
		for _, m := range sweeps {
			if slices.Contains(w.classify([]string{f}).items("unit-tests"), m) {
				t.Errorf("%s must not run %s", f, m)
			}
		}
	}
	w = newWorld(t)
	if got := w.classify(nil, "CLAUDE/Plan/00178-x/gone.bash").items("unit-tests"); len(got) != 0 {
		t.Errorf("a deleted checker has nothing left to sweep: %v", got)
	}
}

// The project hook handlers' tests run whole, under the daemon's interpreter, for a change to a
// handler, a handler test or the gate's script, Go package or command, and for a deleted handler;
// an ordinary helper does not run them (Plan 00191 Task 4.6).
func TestAHookHandlerChangeRunsTheHookHandlersGate(t *testing.T) {
	for _, f := range []string{
		".claude/hooks/handlers/pre_tool_use/system_paths.py",
		".claude/hooks/handlers/pre_tool_use/tests/test_system_paths.py",
		"scripts/qa-hook-handlers.bash",
		"src-go/qa/hookhandlers/run.go",
		"src-go/qa/cmd/qa-hook-handlers/main.go",
	} {
		w := newWorld(t)
		w.touch(f, "x = 1\n")
		p := w.classify([]string{f})
		if !p.has("hook-handlers") {
			t.Errorf("%s does not run hook-handlers: %v", f, keys(p))
		}
		if len(p.uncovered) != 0 {
			t.Errorf("%s is uncovered: %v", f, p.uncovered)
		}
	}
	w := newWorld(t)
	if p := w.classify(nil, ".claude/hooks/handlers/pre_tool_use/gone.py"); !p.has("hook-handlers") {
		t.Errorf("a deleted handler owes the gate: %v", keys(p))
	}
	w = newWorld(t)
	w.touch("helpers/other.py", "x = 1")
	if p := w.classify([]string{"helpers/other.py"}); p.has("hook-handlers") {
		t.Errorf("an ordinary helper must not run hook-handlers: %v", keys(p))
	}
}

// Any deleted file owes the docs check: a document may link to it (SPEC-qa-changed B47).
func TestAnyDeletionOwesTheDocsCheck(t *testing.T) {
	for _, f := range []string{"scripts/gone.bash", "helpers/gone.py", "playbooks/gone.yml", "scripts/gone.tsv", "files/gone.json"} {
		w := newWorld(t)
		if p := w.classify(nil, f); !p.has("docs") {
			t.Errorf("deleting %s does not owe the docs check: %v", f, keys(p))
		}
	}
	w := newWorld(t)
	w.touch("helpers/other.py", "x = 1")
	if p := w.classify([]string{"helpers/other.py"}); p.has("docs") {
		t.Errorf("an ordinary edit must not run the docs check: %v", keys(p))
	}
}

// A change to the docs gate's own script, Go package or command, to the gate table or the trees table
// it reads, to the shared discovery or gate loader it calls, or to the QA module's dependencies,
// runs the whole docs check (SPEC-qa-docs D4, D20); an ordinary Python file does not.
func TestADocsGateInputEditRunsTheDocsCheck(t *testing.T) {
	for _, f := range []string{
		"scripts/qa-docs.bash", "scripts/qa-gates.tsv", "scripts/qa-trees.tsv", "src-go/qa/docs/links.go",
		"src-go/qa/cmd/qa-docs/main.go", "src-go/qa/internal/repofiles/repofiles.go", "src-go/qa/gates/gates.go",
		"src-go/qa/go.mod", "src-go/qa/go.sum", "scripts/lib/go-tool.bash",
	} {
		w := newWorld(t)
		if f != "scripts/qa-trees.tsv" { // the world's own table is read by the session, so it stays valid
			w.touch(f, "x")
		}
		if p := w.classify([]string{f}); !p.has("docs") {
			t.Errorf("%s does not run the docs check: %v", f, keys(p))
		}
	}
	w := newWorld(t)
	w.touch("helpers/other.py", "x = 1\n")
	if p := w.classify([]string{"helpers/other.py"}); p.has("docs") {
		t.Errorf("an ordinary Python file must not run the docs check: %v", keys(p))
	}
	w = newWorld(t)
	if p := w.classify(nil, "docs/gone.md"); !p.has("docs") {
		t.Errorf("a deleted document owes the docs check: %v", keys(p))
	}
}

// A changed JavaScript or Python file (by name, or a Python shebang) runs the speech-to-text rules
// over that file only; other files do not, and a deleted file has nothing to judge.
func TestAChangedScriptRunsTheSpeechToTextRulesOnThatFile(t *testing.T) {
	w := newWorld(t)
	w.touch("helpers/one.py", "x = 1")
	w.touch("extensions/panel.js", "// x")
	w.touch("tools/plain.mjs", "// x")
	w.touch("files/home/.local/bin/py-tool", "#!/usr/bin/env python3")
	for _, f := range []string{"helpers/one.py", "extensions/panel.js", "tools/plain.mjs", "files/home/.local/bin/py-tool"} {
		p := w.classify([]string{f})
		if got := p.items("stt-rules-files"); !reflect.DeepEqual(got, []string{f}) {
			t.Errorf("%s: stt-rules-files items %v", f, got)
		}
		if p.has("stt-rules") {
			t.Errorf("%s ran the whole speech-to-text gate: %v", f, keys(p))
		}
	}
	p := w.classify([]string{"helpers/one.py", "extensions/panel.js"})
	if got := p.items("stt-rules-files"); !reflect.DeepEqual(got, []string{"helpers/one.py", "extensions/panel.js"}) {
		t.Errorf("both files: %v", got)
	}
	w.touch("scripts/two.bash", "#!/usr/bin/bash")
	w.touch("docs/a.md", "# a")
	for _, f := range []string{"scripts/two.bash", "docs/a.md"} {
		if p = w.classify([]string{f}); p.has("stt-rules-files") {
			t.Errorf("%s ran the speech-to-text rules: %v", f, keys(p))
		}
	}
	if p = w.classify(nil, "helpers/gone.py", "extensions/gone.js"); p.has("stt-rules-files") {
		t.Errorf("a deleted file has nothing for stt-rules-files: %v", keys(p))
	}
}

// A vendored skill payload is an excluded tree for Python as it is for shell and JavaScript: the
// per-file speech-to-text check is never handed one, so the commit check is no stricter than the
// push gate (review STT-3).
func TestAVendoredSkillPythonFileIsSkippedNotJudgedBySpeechToText(t *testing.T) {
	w := newWorld(t)
	w.touch(".claude/skills/s/run.py", "x = 1")
	p := w.classify([]string{".claude/skills/s/run.py"})
	if p.has("stt-rules-files") || !reflect.DeepEqual(p.skipped, []string{".claude/skills/s/run.py"}) {
		t.Fatalf("checks %v skipped %v", keys(p), p.skipped)
	}
}

// An edit to the speech-to-text rules, their fixtures, the wrapper, Go package or command runs
// the whole gate (and a deletion owes it), the .semgrep files count as covered, and the wrapper is
// not also picked as a suite.
func TestASpeechToTextGateEditRunsTheGate(t *testing.T) {
	for _, f := range []string{
		".semgrep/speech-to-text.yml", ".semgrep/speech-to-text.js", ".semgrep/speech-to-text.py",
		"src-go/qa/sttrules/scan.go", "src-go/qa/cmd/qa-speech-to-text-rules/main.go", "scripts/qa-speech-to-text-rules.bash",
	} {
		w := newWorld(t)
		w.touch(f, "x")
		p := w.classify([]string{f})
		if !p.has("stt-rules") || len(p.uncovered) != 0 {
			t.Errorf("%s: %v uncovered %v", f, keys(p), p.uncovered)
		}
		if p.has("stt-rules-files") {
			t.Errorf("%s was also judged as a changed script: %v", f, keys(p))
		}
		if len(p.suites) != 0 && (f == "scripts/qa-speech-to-text-rules.bash" || f == ".semgrep/speech-to-text.yml") {
			t.Errorf("%s was also picked as a suite: %+v", f, p.suites)
		}
	}
	w := newWorld(t)
	if p := w.classify(nil, ".semgrep/speech-to-text.js", "src-go/qa/sttrules/gone.go"); !p.has("stt-rules") {
		t.Errorf("a deleted fixture or Go file owes the whole gate: %v", keys(p))
	}
	w.touch("helpers/other.py", "x = 1\n")
	if p := w.classify([]string{"helpers/other.py"}); p.has("stt-rules") {
		t.Errorf("an ordinary Python file must not run the whole gate: %v", keys(p))
	}
}

// A changed Python file (by name or shebang) runs the hook handler rules over that file only;
// JavaScript, shell and deleted files do not.
func TestAChangedPythonFileRunsTheHookHandlerRulesOnThatFile(t *testing.T) {
	assertPerFilePythonCheck(t, "hook-handler-rules-files", "hook-handler-rules", ".claude/hooks/handlers/one.py")
}

// A changed Python file (by name or shebang) runs the walk-open rule over that file only;
// JavaScript, shell and deleted files do not.
func TestAChangedPythonFileRunsTheWalkOpenRuleOnThatFile(t *testing.T) {
	assertPerFilePythonCheck(t, "walk-open-files", "walk-open", "helpers/play_ledger/group_vars.py")
}

// A changed Python file (by name or shebang) runs the stdin-wait rule over that file only;
// JavaScript, shell and deleted files do not.
func TestAChangedPythonFileRunsTheStdinWaitRuleOnThatFile(t *testing.T) {
	assertPerFilePythonCheck(t, "stdin-wait-files", "stdin-wait", "helpers/pingbus/cli.py")
}

// assertPerFilePythonCheck holds a per-file Python gate check: a changed .py file and an
// extensionless Python script each get exactly themselves as its items and never the whole gate;
// a JavaScript file, a shell script and a deleted Python file get no such check.
func assertPerFilePythonCheck(t *testing.T, perFile, whole, pyFile string) {
	t.Helper()
	w := newWorld(t)
	w.touch(pyFile, "x = 1")
	w.touch("files/home/.local/bin/py-tool", "#!/usr/bin/env python3")
	for _, f := range []string{pyFile, "files/home/.local/bin/py-tool"} {
		p := w.classify([]string{f})
		if got := p.items(perFile); !reflect.DeepEqual(got, []string{f}) {
			t.Errorf("%s: %s items %v", f, perFile, got)
		}
		if p.has(whole) {
			t.Errorf("%s ran the whole %s gate: %v", f, whole, keys(p))
		}
	}
	w.touch("extensions/panel.js", "// x")
	w.touch("scripts/two.bash", "#!/usr/bin/bash")
	for _, f := range []string{"extensions/panel.js", "scripts/two.bash"} {
		if p := w.classify([]string{f}); p.has(perFile) {
			t.Errorf("%s ran %s: %v", f, perFile, keys(p))
		}
	}
	if p := w.classify(nil, "helpers/gone.py"); p.has(perFile) {
		t.Errorf("a deleted file has nothing for %s: %v", perFile, keys(p))
	}
}

// An edit to the hook handler rules, their fixture, the wrapper, the shared Go package or the
// command runs the whole gate (and a deletion owes it), and the .semgrep files count as covered.
func TestAHookHandlerRulesGateEditRunsTheGate(t *testing.T) {
	for _, f := range []string{
		".semgrep/hook-handlers.yml", ".semgrep/hook-handlers.py",
		"src-go/qa/sttrules/scan.go", "src-go/qa/cmd/qa-hook-handler-rules/main.go", "scripts/qa-hook-handler-rules.bash",
	} {
		w := newWorld(t)
		w.touch(f, "x")
		p := w.classify([]string{f})
		if !p.has("hook-handler-rules") || len(p.uncovered) != 0 {
			t.Errorf("%s: %v uncovered %v", f, keys(p), p.uncovered)
		}
		if p.has("hook-handler-rules-files") {
			t.Errorf("%s was also judged as a changed script: %v", f, keys(p))
		}
		if len(p.suites) != 0 && (f == "scripts/qa-hook-handler-rules.bash" || f == ".semgrep/hook-handlers.yml") {
			t.Errorf("%s was also picked as a suite: %+v", f, p.suites)
		}
	}
	w := newWorld(t)
	if p := w.classify(nil, ".semgrep/hook-handlers.py"); !p.has("hook-handler-rules") {
		t.Errorf("a deleted fixture owes the whole gate: %v", keys(p))
	}
}

// Review F9: an edit to the container-watch watchdog or its two panel files runs the no-kill gate
// before the commit, not only at the push; a deletion does too (the gate judges what remains).
func TestAContainerWatchEditRunsTheNoKillGate(t *testing.T) {
	for _, f := range []string{
		"helpers/containerwatch/core.py",
		"helpers/containerwatch/sub/nested.py",
		"extensions/fedora-desktop@fedora-desktop/containerReport.js",
		"extensions/fedora-desktop@fedora-desktop/sections/containers.js",
	} {
		w := newWorld(t)
		w.touch(f, "// x")
		if p := w.classify([]string{f}); !p.has("nokill-containerwatch") {
			t.Errorf("%s: %v", f, keys(p))
		}
	}
	for _, f := range []string{"scripts/qa-nokill-containerwatch.bash", "scripts/lib/ccy-test-release-pin.bash", "files/usr/local/share/ccy/ccy-release.pin"} {
		w := newWorld(t)
		w.touch(f, "// x")
		if p := w.classify([]string{f}); !p.has("nokill-containerwatch") {
			t.Errorf("the gate's own file %s: %v", f, keys(p))
		}
	}
	w := newWorld(t)
	if p := w.classify(nil, "helpers/containerwatch/gone.py"); !p.has("nokill-containerwatch") {
		t.Errorf("a deleted watchdog file: %v", keys(p))
	}
	w = newWorld(t)
	w.touch("helpers/other/tool.py", "# x")
	if p := w.classify([]string{"helpers/other/tool.py"}); p.has("nokill-containerwatch") {
		t.Errorf("an unrelated helper must not run the gate: %v", keys(p))
	}
}

// Plan 00209 D 4.1: a change to a file v2 owns, or to the gate's own files, runs
// teamchat-keeps-off-v1 before the commit; a deletion does too; a v1 or shared file does not.
func TestAV2EditRunsTheKeepsOffV1Gate(t *testing.T) {
	for _, f := range []string{
		"src-go/internal/teamchat/paths/paths.go",
		"src-go/cmd/teamchat/main.go",
		"files/opt/claude-yolo/optional/teamchat/settings.json",
		"tasks/teamchat-units.yml",
		"vars/teamchat.yml",
		"playbooks/imports/play-teamchat.yml",
		"playbooks/imports/play-teamchat.yaml",
		"playbooks/imports/optional/common/play-teamchat-element.yml",
		"scripts/qa-teamchat-separate.bash",
		"src-go/qa/teamchatseparate/run.go",
		"src-go/qa/teamchatseparate/v1-names.txt",
		"src-go/qa/teamchatseparate/v1-names-corpus.tsv",
		"src-go/qa/teamchatseparate/allowed.tsv",
		"src-go/qa/cmd/qa-teamchat-separate/main.go",
	} {
		w := newWorld(t)
		w.touch(f, "# x")
		if p := w.classify([]string{f}); !p.has("teamchat-keeps-off-v1") {
			t.Errorf("%s: %v", f, keys(p))
		}
	}
	w := newWorld(t)
	if p := w.classify(nil, "src-go/internal/teamchat/paths/gone.go"); !p.has("teamchat-keeps-off-v1") {
		t.Errorf("a deleted v2 file: %v", keys(p))
	}
	for _, f := range []string{
		"src-go/internal/teams/board/board.go", "playbooks/imports/play-agent-bus-v1-removal.yml",
		"playbooks/imports/optional/common/play-agent-bus-element.yml",
	} {
		w := newWorld(t)
		w.touch(f, "# x")
		if p := w.classify([]string{f}); p.has("teamchat-keeps-off-v1") {
			t.Errorf("%s must not run the gate: %v", f, keys(p))
		}
	}
}

// Every gate command below is built on the kit's qakit (cmdmain refuses a closed stdout, proc runs
// what it starts), and a new version of it reaches this module only as a change of its go.mod and
// go.sum, so either file reruns those gates.
func TestAChangeOfTheKitsVersionRunsTheGatesBuiltOnIt(t *testing.T) {
	for _, file := range []string{"src-go/qa/go.mod", "src-go/qa/go.sum"} {
		w := newWorld(t)
		w.touch(file, "// x")
		p := w.classify([]string{file})
		for _, check := range []string{
			"ansible-patterns", "ansible-pause", "ansible-syntax-gate", "arch-pin", "argv-leak", "bash",
			"bash-limits", "boot-hold", "command-class", "deployed-drift", "docs", "download-fail", "exit-count",
			"extracted-trees", "find-race", "gh-scopes", "go-deps", "go-vuln", "hidden-bindings",
			"hook-handler-rules", "hook-handlers", "js", "notice-stack", "path-run-import", "patterns",
			"place-issued-token", "plan-coherence", "plan-script-logging", "plan-tests", "prompt-git",
			"proc-read-shell", "python", "ready-wait", "seat-number-text", "secret-screen", "statvfs-size", "stdin-wait",
			"stt-rules", "teamchat-keeps-off-v1", "temp-exclusive", "toolchain", "version-pins",
			"vmtest-manifest", "walk-open",
		} {
			if !p.has(check) {
				t.Errorf("%s does not run %s: %v", file, check, keys(p))
			}
		}
	}
}

// The token-bundle-into-place-issued gate runs whole for a change where a teamchat issue-and-place
// pipe is written down (the user docs, the CLAUDE/ tree, teamchat's Go) and for its own rule,
// fixture (which it covers), wrapper and Go source; not for an unrelated play.
func TestThePlaceIssuedTokenGateRunsForTheFilesItGuards(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{
		"docs/agent-bus-cross-network.md", "CLAUDE/Plan/00001-x/lab.bash", "src-go/internal/teamchat/admin/rotate.go",
		"src-go/cmd/teamchat-admin/main.go", ".semgrep/place-issued-token.yml", ".semgrep/place-issued-token.fixture",
		"scripts/qa-place-issued-token.bash", "src-go/qa/cmd/qa-place-issued-token/main.go",
	} {
		w.touch(f, "#!/usr/bin/bash")
		if p := w.classify([]string{f}); !p.has("place-issued-token") {
			t.Errorf("%s does not run place-issued-token: %v", f, keys(p))
		}
	}
	for _, f := range []string{".semgrep/place-issued-token.yml", ".semgrep/place-issued-token.fixture"} {
		if p := w.classify([]string{f}); len(p.uncovered) != 0 {
			t.Errorf("%s is the gate's own data and covered by it: uncovered %v", f, p.uncovered)
		}
	}
	w.touch("playbooks/imports/play-x.yml", "- hosts: all")
	if p := w.classify([]string{"playbooks/imports/play-x.yml"}); p.has("place-issued-token") {
		t.Errorf("an unrelated play runs place-issued-token: %v", keys(p))
	}
}

// The unit-holds-boot-target gate runs whole for a change to a file that can write a systemd unit
// (a files/ unit or template, a play or task, a helper, Go outside the QA module) and for its own
// rule, fixture (which it covers), wrapper and Go source; not for a document.
func TestTheBootHoldGateRunsForTheFilesItGuards(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{
		"files/etc/systemd/system/x.service", "files/etc/systemd/system/y.service.j2", "playbooks/imports/play-x.yml",
		"tasks/x.yml", "helpers/agent_bus_lxc/members.py", "src-go/internal/teamchat/unitfiles/unitfiles.go",
		"src-go/cmd/teamchat/main.go", ".semgrep/boot-hold.yml", ".semgrep/boot-hold.fixture",
		"scripts/qa-boot-hold.bash", "src-go/qa/cmd/qa-boot-hold/main.go",
	} {
		w.touch(f, "#!/usr/bin/bash")
		if p := w.classify([]string{f}); !p.has("boot-hold") {
			t.Errorf("%s does not run boot-hold: %v", f, keys(p))
		}
	}
	for _, f := range []string{".semgrep/boot-hold.yml", ".semgrep/boot-hold.fixture"} {
		if p := w.classify([]string{f}); len(p.uncovered) != 0 {
			t.Errorf("%s is the gate's own data and covered by it: uncovered %v", f, p.uncovered)
		}
	}
	w.touch("docs/x.md", "# x")
	if p := w.classify([]string{"docs/x.md"}); p.has("boot-hold") {
		t.Errorf("a document runs boot-hold: %v", keys(p))
	}
}

// The repeated-notice-stacks gate runs whole for a change to a unit file or template, or to a file
// under a systemd directory, and for its own rule, fixture (which it covers), wrapper and Go
// source; not for a document.
func TestTheNoticeStackGateRunsForTheFilesItGuards(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{
		"files/home/.config/systemd/user/x-failed.service", "files/etc/systemd/system/y.service.j2",
		"files/etc/systemd/system/z.service.d/override.conf", ".semgrep/notice-stack.yml",
		".semgrep/notice-stack.fixture", "scripts/qa-notice-stack.bash", "src-go/qa/cmd/qa-notice-stack/main.go",
	} {
		w.touch(f, "#!/usr/bin/bash")
		if p := w.classify([]string{f}); !p.has("notice-stack") {
			t.Errorf("%s does not run notice-stack: %v", f, keys(p))
		}
	}
	for _, f := range []string{".semgrep/notice-stack.yml", ".semgrep/notice-stack.fixture"} {
		if p := w.classify([]string{f}); len(p.uncovered) != 0 {
			t.Errorf("%s is the gate's own data and covered by it: uncovered %v", f, p.uncovered)
		}
	}
	w.touch("docs/x.md", "# x")
	if p := w.classify([]string{"docs/x.md"}); p.has("notice-stack") {
		t.Errorf("a document runs notice-stack: %v", keys(p))
	}
}

// The exit-count-read-as-code gate runs whole for a change to a Python file and for its own rule,
// fixture (which it covers), wrapper and Go source; not for a document or a shell script.
func TestTheExitCountGateRunsForTheFilesItGuards(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{
		"helpers/x/y.py", "CLAUDE/Plan/00001-x/probe.py", ".semgrep/exit-count.yml",
		".semgrep/exit-count.py", "scripts/qa-exit-count.bash", "src-go/qa/cmd/qa-exit-count/main.go",
	} {
		w.touch(f, "#!/usr/bin/bash")
		if p := w.classify([]string{f}); !p.has("exit-count") {
			t.Errorf("%s does not run exit-count: %v", f, keys(p))
		}
	}
	for _, f := range []string{".semgrep/exit-count.yml", ".semgrep/exit-count.py"} {
		if p := w.classify([]string{f}); len(p.uncovered) != 0 {
			t.Errorf("%s is the gate's own data and covered by it: uncovered %v", f, p.uncovered)
		}
	}
	w.touch("docs/x.md", "# x")
	if p := w.classify([]string{"docs/x.md"}); p.has("exit-count") {
		t.Errorf("a document runs exit-count: %v", keys(p))
	}
}

// The statvfs-block-size gate runs whole for a change to a Python file and for its own rule,
// fixture (which it covers), wrapper and Go source; not for a document.
func TestTheStatvfsSizeGateRunsForTheFilesItGuards(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{
		"helpers/x/y.py", "CLAUDE/Plan/00001-x/probe.py", ".semgrep/statvfs-size.yml",
		".semgrep/statvfs-size.py", "scripts/qa-statvfs-size.bash", "src-go/qa/cmd/qa-statvfs-size/main.go",
	} {
		w.touch(f, "#!/usr/bin/bash")
		if p := w.classify([]string{f}); !p.has("statvfs-size") {
			t.Errorf("%s does not run statvfs-size: %v", f, keys(p))
		}
	}
	for _, f := range []string{".semgrep/statvfs-size.yml", ".semgrep/statvfs-size.py"} {
		if p := w.classify([]string{f}); len(p.uncovered) != 0 {
			t.Errorf("%s is the gate's own data and covered by it: uncovered %v", f, p.uncovered)
		}
	}
	w.touch("docs/x.md", "# x")
	if p := w.classify([]string{"docs/x.md"}); p.has("statvfs-size") {
		t.Errorf("a document runs statvfs-size: %v", keys(p))
	}
}

// The path-run-import-unbootstrapped gate runs whole for a change to a Python file and for its own
// rule, fixtures (which it covers), wrapper and Go source; not for a document.
func TestThePathRunImportGateRunsForTheFilesItGuards(t *testing.T) {
	w := newWorld(t)
	own := []string{
		".semgrep/path-run-import.yml", ".semgrep/path-run-import.py",
		".semgrep/path-run-import-nomain.py", ".semgrep/path-run-import-bootstrapped.py",
	}
	for _, f := range append([]string{
		"helpers/x/y.py", "CLAUDE/Plan/00001-x/probe.py",
		"scripts/qa-path-run-import.bash", "src-go/qa/cmd/qa-path-run-import/main.go",
	}, own...) {
		w.touch(f, "#!/usr/bin/bash")
		if p := w.classify([]string{f}); !p.has("path-run-import") {
			t.Errorf("%s does not run path-run-import: %v", f, keys(p))
		}
	}
	for _, f := range own {
		if p := w.classify([]string{f}); len(p.uncovered) != 0 {
			t.Errorf("%s is the gate's own data and covered by it: uncovered %v", f, p.uncovered)
		}
	}
	w.touch("docs/x.md", "# x")
	if p := w.classify([]string{"docs/x.md"}); p.has("path-run-import") {
		t.Errorf("a document runs path-run-import: %v", keys(p))
	}
}

// The secret-on-normal-screen gate runs whole for a change to a file that can write a secret to
// a terminal (a shell script or Python file anywhere, a play, task or vars file, a files/ tool or
// template, a helper, the vault helper) and for its own rules, fixtures (which it covers), wrapper
// and Go source; not for a document or Go outside the QA module (project_secret_scrollback's).
func TestTheSecretScreenGateRunsForTheFilesItGuards(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{
		"files/var/local/claude-yolo/lib/x.bash", "files/home/.local/bin/tool", "playbooks/imports/play-x.yml",
		"tasks/x.yml", "vars/x.yml", "helpers/agent_bus/cli.py", "vault.bash", "scripts/x.bash",
		"CLAUDE/Plan/00001-x/check.py", ".semgrep/secret-screen.yml", ".semgrep/secret-screen.bash",
		".semgrep/secret-screen.py", ".semgrep/secret-screen.fixture.yml", "scripts/qa-secret-screen.bash",
		"src-go/qa/cmd/qa-secret-screen/main.go",
	} {
		w.touch(f, "#!/usr/bin/bash")
		if p := w.classify([]string{f}); !p.has("secret-screen") {
			t.Errorf("%s does not run secret-screen: %v", f, keys(p))
		}
	}
	for _, f := range []string{".semgrep/secret-screen.yml", ".semgrep/secret-screen.bash", ".semgrep/secret-screen.py", ".semgrep/secret-screen.fixture.yml"} {
		if p := w.classify([]string{f}); len(p.uncovered) != 0 {
			t.Errorf("%s is the gate's own data and covered by it: uncovered %v", f, p.uncovered)
		}
	}
	for _, f := range []string{"docs/x.md", "src-go/internal/teamchat/admin/verbs.go"} {
		w.touch(f, "x")
		if p := w.classify([]string{f}); p.has("secret-screen") {
			t.Errorf("%s runs secret-screen: %v", f, keys(p))
		}
	}
}

// The secret-in-argv gate runs whole for a change to any file that can start a process (a shell
// script anywhere, a play, task or vars file, a files/ tool, a CI workflow, an installer, a
// helper, Go outside the QA module), deleted ones included, and for its own rules, fixture
// (which it covers), wrapper and Go source; not for prose.
func TestTheArgvLeakGateRunsForTheFilesItGuards(t *testing.T) {
	w := newWorld(t)
	for _, f := range []string{
		"run.bash", "scripts/tool.bash", "CLAUDE/Plan/00001-x/triage.bash", "playbooks/imports/play-x.yml", "tasks/x.yml",
		"vars/x.yml", "files/home/.local/bin/tool", ".github/workflows/qa.yml", "fedora-install/build-iso.bash",
		"helpers/unifi/inform_host.py", "src-go/internal/vmtest/fetch.go", "src-go/cmd/vmtest/main.go",
		".semgrep/argv-leak.yml", ".semgrep/argv-leak.fixture.yml",
		"scripts/qa-argv-leak.bash", "src-go/qa/cmd/qa-argv-leak/main.go",
	} {
		w.touch(f, "#!/usr/bin/bash")
		if p := w.classify([]string{f}); !p.has("argv-leak") {
			t.Errorf("%s does not run argv-leak: %v", f, keys(p))
		}
	}
	for _, f := range []string{".semgrep/argv-leak.yml", ".semgrep/argv-leak.fixture.yml"} {
		if p := w.classify([]string{f}); len(p.uncovered) != 0 {
			t.Errorf("%s is the gate's own data and covered by it: uncovered %v", f, p.uncovered)
		}
	}
	w.touch("docs/x.md", "# x")
	if p := w.classify([]string{"docs/x.md"}); p.has("argv-leak") {
		t.Errorf("prose runs argv-leak: %v", keys(p))
	}
	if p := w.classify(nil, "playbooks/imports/gone.yml"); !p.has("argv-leak") {
		t.Errorf("a deleted play must run the gate: %v", keys(p))
	}
}

// Any existing changed file, even a doc or the gate's own Go, runs the nested-scratch gate, which
// judges the tracked tree and not a file; a change of deletions only does not.
func TestEveryExistingChangedFileRunsTheNestedScratchGateAndADeletionDoesNot(t *testing.T) {
	w := newWorld(t)
	w.touch("docs/ccy.md", "x")
	if p := w.classify([]string{"docs/ccy.md"}); !p.has("nested-scratch") {
		t.Fatalf("an existing file: checks %v", keys(p))
	}
	if p := w.classify(nil, "docs/gone.md"); p.has("nested-scratch") {
		t.Fatalf("a deletion: checks %v", keys(p))
	}
}

// B64: CI's gitleaks job scans the whole tree, and a secret can be in any file, so any changed
// file that still exists runs the gitleaks gate (a post rule, any:@file), which judges no file of
// its own: it covers nothing. A change of deletions only carries no new text and runs it not.
func TestEveryExistingChangedFileRunsTheGitleaksGateAndADeletionDoesNot(t *testing.T) {
	w := newWorld(t)
	w.touch("other/notes.txt", "x")
	p := w.classify([]string{"other/notes.txt"})
	if !p.has("gitleaks") || !reflect.DeepEqual(p.uncovered, []string{"other/notes.txt"}) {
		t.Fatalf("an existing file: checks %v uncovered %v", keys(p), p.uncovered)
	}
	p = w.classify(nil, "other/gone.txt")
	if p.has("gitleaks") || !reflect.DeepEqual(p.uncovered, []string{"other/gone.txt"}) {
		t.Fatalf("a deletion: checks %v uncovered %v", keys(p), p.uncovered)
	}
}

// Plan 00265 R84: a local run checks that the git hooks run in the checkout, whatever changed,
// because a commit made where they do not run passes every local gate by skipping it. CI makes
// no commit, so a CI run does not.
func TestALocalRunChecksTheHooksRunAndCIDoesNot(t *testing.T) {
	w := newWorld(t)
	w.touch("docs/x.md", "# x")
	if p := w.classify([]string{"docs/x.md"}); !p.has("hooks-path") {
		t.Fatalf("a local run of a markdown change did not plan hooks-path: %v", keys(p))
	}
	if p := w.classify(nil, "docs/gone.md"); !p.has("hooks-path") {
		t.Fatalf("a local run of a deletion did not plan hooks-path: %v", keys(p))
	}
	s := w.session()
	s.ci = true
	if err := s.classify(context.Background(), collected{existing: []string{"docs/x.md"}}); err != nil {
		t.Fatal(err)
	}
	if s.plan.has("hooks-path") {
		t.Fatal("a CI run planned hooks-path")
	}
	if d, ok := checkByID("hooks-path"); !ok || !d.gate || !d.whole {
		t.Fatalf("hooks-path check definition: %+v %v", d, ok)
	}
}

// Plan 00270 Task 2.1: a changed file under a tree src-go/extracted-trees.tsv lists plans the
// freeze gate; a file beside the tree, or a deletion under it, does not. A table with no row
// plans nothing.
func TestAChangeUnderAnExtractedTreePlansTheFreezeGate(t *testing.T) {
	w := newWorld(t)
	w.touch("src-go/internal/clock/clock.go", "package clock")
	w.touch("src-go/internal/clockwork/x.go", "package clockwork")
	writeFile(t, w.root, "src-go/extracted-trees.tsv", "# h\n")
	if p := w.classify([]string{"src-go/internal/clock/clock.go"}); p.has("extracted-trees") {
		t.Fatalf("a table with no row planned the freeze gate: %v", keys(p))
	}
	writeFile(t, w.root, "src-go/extracted-trees.tsv", "# h\nsrc-go/internal/clock\tgithub.com/example/kit\n")
	p := w.classify([]string{"src-go/internal/clock/clock.go"})
	if !p.has("extracted-trees") || !reflect.DeepEqual(p.items("extracted-trees"), []string{"src-go/internal/clock/clock.go"}) {
		t.Fatalf("a change under the tree: %v", keys(p))
	}
	if p := w.classify([]string{"src-go/internal/clockwork/x.go"}); p.has("extracted-trees") {
		t.Fatalf("a file beside the tree planned the freeze gate: %v", keys(p))
	}
	if p := w.classify(nil, "src-go/internal/clock/gone.go"); p.has("extracted-trees") {
		t.Fatalf("a deletion under the tree planned the freeze gate: %v", keys(p))
	}
	if d, ok := checkByID("extracted-trees"); !ok || !d.gate || !d.whole {
		t.Fatalf("extracted-trees check definition: %+v %v", d, ok)
	}
}

// A table that does not parse stops planning: the freeze gate cannot be judged.
func TestABadExtractedTreesTableStopsPlanning(t *testing.T) {
	w := newWorld(t)
	writeFile(t, w.root, "src-go/extracted-trees.tsv", "one-column\n")
	s := &session{root: w.root, scripts: filepath.Join(w.root, "scripts")}
	if err := s.load(); err == nil || !strings.Contains(err.Error(), "extracted-trees.tsv") {
		t.Fatalf("a bad table loaded: %v", err)
	}
}
