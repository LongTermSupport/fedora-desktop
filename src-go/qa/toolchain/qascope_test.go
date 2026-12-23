package toolchain

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/ciscope"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/pushgate"
)

// qaRecord is the actions-qa-ci project record: the scope gate of qa.yml reads its full-run
// triggers.
const qaRecord = ".github/actions-qa-ci.yml"

// requiredCheck is the name of qa.yml's verdict job, the one QA check a protected line requires.
// It names no mode: a check named for one scope never reports in another (actionsqaci.scopedRun),
// and a protected line waits for it for ever.
const requiredCheck = "QA"

// scopeJobs is what these tests read of qa.yml: the parts and the verdict, with their steps.
type scopeJobs struct {
	Jobs map[string]struct {
		Name  string `yaml:"name"`
		If    string `yaml:"if"`
		Steps []struct {
			Name string `yaml:"name"`
			If   string `yaml:"if"`
			Run  string `yaml:"run"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func readScopeJobs(t *testing.T) scopeJobs {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), qaWorkflow))
	if err != nil {
		t.Fatal(err)
	}
	var wf scopeJobs
	if err = yaml.Unmarshal(data, &wf); err != nil {
		t.Fatal(err)
	}
	return wf
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// verdictScript is the run of the verdict job's one step.
func verdictScript(t *testing.T, wf scopeJobs) string {
	t.Helper()
	job, found := wf.Jobs["qa"]
	if !found || len(job.Steps) != 1 || job.Steps[0].Run == "" {
		t.Fatalf("qa.yml's qa job is not one step with a script: %+v", job)
	}
	return job.Steps[0].Run
}

// The verdict job is the required check, named QA in every scope, and its script passes exactly a
// judged scope: the scope job passed and every part passed. A documentation-only change runs the
// parts too (a matrix job that is skipped reports no check of its own), each skipping its steps,
// so a part that was skipped is never a pass, in any scope.
func TestTheQAVerdictPassesOnlyAJudgedScope(t *testing.T) {
	wf := readScopeJobs(t)
	if name := wf.Jobs["qa"].Name; name != requiredCheck {
		t.Errorf("the verdict job is named %q, not the constant %q, so the required check does not report in every scope", name, requiredCheck)
	}
	script := verdictScript(t, wf)
	cases := []struct {
		base, scope, parts string
		pass               bool
	}{
		{"success", "full", "success", true},
		{"success", "changed", "success", true},
		{"success", "docs", "success", true},
		{"success", "docs", "skipped", false},
		{"success", "full", "skipped", false},
		{"success", "changed", "skipped", false},
		{"success", "", "skipped", false},
		{"success", "", "success", false},
		{"success", "docs", "failure", false},
		{"success", "changed", "failure", false},
		{"success", "full", "cancelled", false},
		{"success", "unknown", "success", false},
		{"failure", "docs", "skipped", false},
		{"failure", "", "skipped", false},
		{"cancelled", "full", "success", false},
	}
	for _, c := range cases {
		res, err := proc.OS{}.Run(t.Context(), proc.Cmd{
			Argv: []string{"bash", "-c", script},
			Env:  []string{"BASE_RESULT=" + c.base, "SCOPE=" + c.scope, "PARTS_RESULT=" + c.parts},
		})
		if err != nil {
			t.Fatal(err)
		}
		if passed := res.Code == 0; passed != c.pass {
			t.Errorf("scope job %s, scope %q, parts %s: exit %d, want pass %v\n%s%s", c.base, c.scope, c.parts, res.Code, c.pass, res.Stdout, res.Stderr)
		}
	}
}

// docsStepExceptions are the qa-part steps that may run on a documentation-only change: the one
// that judges the scope, which has to accept docs, and the upload, which finds no file to keep.
var docsStepExceptions = []string{"Require a known scope", "Upload QA results"}

// The parts run for every scope, a documentation-only change included, and skip their steps on
// docs: a matrix job that is skipped as a whole reports no check of its own. The scope chooses
// their work: qa-all for full, qa-changed against the base for changed.
func TestTheQAPartsRunByTheScope(t *testing.T) {
	wf := readScopeJobs(t)
	part := wf.Jobs["qa-part"]
	if part.If != "" {
		t.Errorf("qa-part runs on %q, not on every scope: a skipped matrix job reports no check", part.If)
	}
	for _, step := range part.Steps {
		if slices.Contains(docsStepExceptions, step.Name) {
			continue
		}
		if !strings.Contains(step.If, "needs.base.outputs.scope") {
			t.Errorf("the step %q runs on %q: it must not run on a documentation-only change", step.Name, step.If)
		}
	}
	want := map[string]string{"./scripts/qa-all.bash": "needs.base.outputs.scope == 'full'", "./scripts/qa-changed.bash --base": "needs.base.outputs.scope == 'changed'"}
	for command, cond := range want {
		found := false
		for _, step := range part.Steps {
			if strings.Contains(step.Run, command) {
				found = true
				if step.If != cond {
					t.Errorf("the step running %s runs on %q, not %q", command, step.If, cond)
				}
			}
		}
		if !found {
			t.Errorf("no qa-part step runs %s", command)
		}
	}
}

// The part's first step judges the scope on every run, so it passes docs, full and changed (with
// its base) and refuses anything else: a scope it did not know would run no QA and pass.
func TestTheQAPartKnowsTheDocsScope(t *testing.T) {
	var script string
	for _, step := range readScopeJobs(t).Jobs["qa-part"].Steps {
		if step.Name == "Require a known scope" {
			script = step.Run
		}
	}
	if script == "" {
		t.Fatal("qa-part has no step named Require a known scope")
	}
	for _, c := range []struct {
		scope, base string
		pass        bool
	}{
		{"docs", "", true},
		{"full", "", true},
		{"changed", "abc", true},
		{"changed", "", false},
		{"", "", false},
		{"unknown", "abc", false},
	} {
		res, err := proc.OS{}.Run(t.Context(), proc.Cmd{
			Argv: []string{"bash", "-c", script},
			Env:  []string{"SCOPE=" + c.scope, "BASE=" + c.base},
		})
		if err != nil {
			t.Fatal(err)
		}
		if passed := res.Code == 0; passed != c.pass {
			t.Errorf("scope %q base %q: exit %d, want pass %v\n%s%s", c.scope, c.base, res.Code, c.pass, res.Stdout, res.Stderr)
		}
	}
}

// The verdict's test can fail: a script that passes skipped parts in every scope, or fails a docs
// scope whose parts passed, is found.
func TestTheQAVerdictTestCanFail(t *testing.T) {
	run := func(script, scope, parts string) int {
		t.Helper()
		res, err := proc.OS{}.Run(t.Context(), proc.Cmd{
			Argv: []string{"bash", "-c", script},
			Env:  []string{"BASE_RESULT=success", "SCOPE=" + scope, "PARTS_RESULT=" + parts},
		})
		if err != nil {
			t.Fatal(err)
		}
		return res.Code
	}
	const noDocs = `if [ "$SCOPE" = docs ]; then exit 1; fi`
	if run(noDocs, "docs", "success") == 0 {
		t.Error("a verdict that fails every docs scope passed docs/success; the case table would not see it")
	}
	const lax = `[ "$BASE_RESULT" = success ]`
	if run(lax, "full", "skipped") != 0 {
		t.Error("a verdict that ignores the parts did not pass full/skipped; the case table would not see it")
	}
}

// fullRunRecord is what this test reads of the record.
type fullRunRecord struct {
	FullRun struct {
		Triggers        []string `yaml:"triggers"`
		ReleaseBranches []string `yaml:"releaseBranches"`
		JudgePaths      []string `yaml:"judgePaths"`
	} `yaml:"fullRun"`
}

// judgedByRecord are files that judge everything (issue #552) and that the scope gate's own
// judge-change list (.github/**, any qa/ directory, .golangci.*, go.mod, go.sum, package.json,
// the lock files) does not name: the record's judgePaths must, or a change to one runs only the
// diff. notJudged are feature files that must not send a run to the full suite.
var (
	judgedByRecord = []string{
		"scripts/qa-all.bash", "scripts/qa-changed.bash", "scripts/qa-gates.tsv", "scripts/qa-routing.tsv",
		"scripts/qa-trees.tsv", "scripts/ci-install-gitleaks.bash", "scripts/lib/go-tool.bash",
		"scripts/branch-policy.toml", "scripts/bash-limits.allowlist", "scripts/shellcheck-disable.allowlist",
		"ruff.toml", ".semgrep/gh-poll.yml", "extensions/.eslintrc.json", ".qa-versions", "vars/fzf-pin.yml",
		"requirements.yml", "extensions/package-lock.json",
	}
	notJudged = []string{
		"playbooks/imports/play-podman.yml", "src-go/internal/teams/ops/ops.go", "files/home/.bashrc",
		"CLAUDE/QA.md", "scripts/run-something.bash", "vars/golang.yml",
	}
)

// judgeFindings is each file of judged that no judgePaths pattern names, and each of free that one
// does; a pattern the filter reader cannot read is a finding too.
func judgeFindings(patterns, judged, free []string) []string {
	var out []string
	var compiled []*regexp.Regexp
	for _, p := range patterns {
		re, err := pushgate.CompileGlob(p)
		if err != nil {
			out = append(out, qaRecord+": judgePaths "+err.Error())
			continue
		}
		compiled = append(compiled, re)
	}
	named := func(file string) bool {
		return slices.ContainsFunc(compiled, func(re *regexp.Regexp) bool { return re.MatchString(file) })
	}
	for _, f := range judged {
		if !named(f) {
			out = append(out, qaRecord+": judgePaths does not name "+f+", so a change to it is judged in diff mode only")
		}
	}
	for _, f := range free {
		if named(f) {
			out = append(out, qaRecord+": judgePaths names "+f+", so a change to it runs the full suite")
		}
	}
	return out
}

func TestTheRecordNamesWhatJudgesEverything(t *testing.T) {
	data, err := fs.ReadFile(os.DirFS(repoRoot(t)), qaRecord)
	if err != nil {
		t.Fatal(err)
	}
	var rec fullRunRecord
	if err = yaml.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	for _, f := range judgeFindings(rec.FullRun.JudgePaths, judgedByRecord, notJudged) {
		t.Error(f)
	}
}

func TestEachJudgePathGapIsFound(t *testing.T) {
	if got := judgeFindings([]string{"scripts/qa-*.bash"}, []string{"scripts/qa-all.bash"}, []string{"scripts/run.bash"}); len(got) != 0 {
		t.Fatalf("a covering list was refused: %v", got)
	}
	for name, c := range map[string]struct{ patterns, judged, free []string }{
		"a judged file left out": {[]string{"ruff.toml"}, []string{"scripts/qa-all.bash"}, nil},
		"a feature file named":   {[]string{"scripts/**"}, nil, []string{"scripts/run.bash"}},
		"an unreadable pattern":  {[]string{"/abs/**"}, nil, nil},
	} {
		if got := judgeFindings(c.patterns, c.judged, c.free); len(got) == 0 {
			t.Errorf("%s: no finding", name)
		}
	}
}

// releaseFindings is why the scope gate would not run the release flow in full: the record does
// not declare the release triggers, or its release branches are not the branch the release
// workflow cuts (ciscope.ReleasePrefix), whose run the release's tag job waits on.
func releaseFindings(data []byte) []string {
	var rec fullRunRecord
	if err := yaml.Unmarshal(data, &rec); err != nil {
		return []string{qaRecord + ": " + err.Error()}
	}
	var out []string
	for _, trigger := range []string{"release-branch", "release-pr", "judge-change", "manual"} {
		if !slices.Contains(rec.FullRun.Triggers, trigger) {
			out = append(out, qaRecord+": fullRun.triggers does not declare "+trigger)
		}
	}
	if want := ciscope.ReleasePrefix + "*"; !slices.Equal(rec.FullRun.ReleaseBranches, []string{want}) {
		out = append(out, qaRecord+": fullRun.releaseBranches is "+strings.Join(rec.FullRun.ReleaseBranches, ",")+", not "+want+", the branch the release workflow cuts")
	}
	return out
}

func TestTheRecordRunsTheReleaseFlowInFull(t *testing.T) {
	data, err := fs.ReadFile(os.DirFS(repoRoot(t)), qaRecord)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range releaseFindings(data) {
		t.Error(f)
	}
}

func TestEachReleaseRecordGapIsFound(t *testing.T) {
	good := "fullRun:\n  triggers: [release-pr, release-branch, manual, judge-change]\n  releaseBranches: [\"release-*\"]\n"
	if got := releaseFindings([]byte(good)); len(got) != 0 {
		t.Fatalf("a good record was refused: %v", got)
	}
	for name, rec := range map[string]string{
		"no release-branch": "fullRun:\n  triggers: [release-pr, manual, judge-change]\n  releaseBranches: [\"release-*\"]\n",
		"another prefix":    "fullRun:\n  triggers: [release-pr, release-branch, manual, judge-change]\n  releaseBranches: [\"rel-*\"]\n",
		"no fullRun":        "version: 1\n",
	} {
		if got := releaseFindings([]byte(rec)); len(got) == 0 {
			t.Errorf("%s: no finding", name)
		}
	}
}
