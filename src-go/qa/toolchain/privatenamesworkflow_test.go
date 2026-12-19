package toolchain

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// privateNamesWorkflow runs this repository's private-term scanner in CI (owner's decision Q167):
// a push or pull request is blocked only on the commits it adds, and a weekly run over every ref's
// history and the tree reports without blocking anything. Like the leak scan it has no scope gate
// and no path filter, since a name turns up in prose first, so the record lists it under
// docsOnly.exempt.
const privateNamesWorkflow = ".github/workflows/private-names.yml"

// The two jobs: the gate of a change, and the weekly report.
const (
	privateNamesAddedJob  = "added"
	privateNamesReportJob = "report"
)

type privateNamesStep struct {
	Run string            `yaml:"run"`
	Env map[string]string `yaml:"env"`
}

type privateNamesWF struct {
	On   map[string]yaml.Node `yaml:"on"`
	Jobs map[string]struct {
		If    string             `yaml:"if"`
		Steps []privateNamesStep `yaml:"steps"`
	} `yaml:"jobs"`
}

func TestThePrivateNamesWorkflowBlocksOnlyTheAddedCommits(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, privateNamesWorkflow))
	if err != nil {
		t.Fatalf("the private-names scan has no workflow: %v", err)
	}
	var wf privateNamesWF
	if err = yaml.Unmarshal(data, &wf); err != nil {
		t.Fatal(err)
	}
	checkPrivateNamesTriggers(t, wf, string(data))
	checkPrivateNamesAddedJob(t, wf, string(data))
	checkPrivateNamesReportJob(t, wf)
	if !slices.ContainsFunc(readExempt(t, root), func(w string) bool { return w == privateNamesWorkflow }) {
		t.Errorf("%s does not list %s under docsOnly.exempt with a reason", qaRecord, privateNamesWorkflow)
	}
}

// checkPrivateNamesTriggers holds the four triggers, none filtered by path, and no scope gate.
func checkPrivateNamesTriggers(t *testing.T, wf privateNamesWF, data string) {
	t.Helper()
	for _, event := range []string{"push", "pull_request", "schedule", "workflow_dispatch"} {
		trigger, ok := wf.On[event]
		if !ok {
			t.Errorf("the private-names scan does not run on %s", event)
			continue
		}
		if trigger.Kind == yaml.MappingNode && slices.ContainsFunc(trigger.Content, func(n *yaml.Node) bool {
			return n.Value == "paths" || n.Value == "paths-ignore"
		}) {
			t.Errorf("the private-names scan's %s trigger filters by path: documentation must be scanned too", event)
		}
	}
	if strings.Contains(data, "actions-qa scope") {
		t.Error("the private-names scan has a scope gate; an exempt workflow has none")
	}
	uses := usesLine.FindAllStringSubmatch(data, -1)
	if len(uses) == 0 {
		t.Error("the private-names workflow uses no action, so its pins are unchecked")
	}
	for _, u := range uses {
		if !fullSha.MatchString(u[2]) || u[3] == "" {
			t.Errorf("%s@%s is not pinned by full sha with its tag in a comment", u[1], u[2])
		}
	}
}

// usesLine is one `uses:` line: the action, its ref, and the tag comment after it.
var usesLine = regexp.MustCompile(`(?m)^\s*(?:-\s+)?uses:\s*([^@\s]+)@(\S+)(?:\s+#\s*(\S+))?`)

var fullSha = regexp.MustCompile(`^[0-9a-f]{40}$`)

// checkPrivateNamesAddedJob holds the gate of a change to the added range alone.
func checkPrivateNamesAddedJob(t *testing.T, wf privateNamesWF, data string) {
	t.Helper()
	added, ok := wf.Jobs[privateNamesAddedJob]
	if !ok {
		t.Fatalf("no %q job scans a change's added commits", privateNamesAddedJob)
	}
	if !strings.Contains(added.If, "push") || !strings.Contains(added.If, "pull_request") || strings.Contains(added.If, "schedule") {
		t.Errorf("the %q job must run on a push and a pull request only, not on the weekly report: if %q", privateNamesAddedJob, added.If)
	}
	addedRuns := scanRuns(t, privateNamesAddedJob, added.Steps)
	if !strings.Contains(addedRuns, "range \"${base}..${head}\"") {
		t.Errorf("the %q job does not scan exactly the added range base..head", privateNamesAddedJob)
	}
	if !strings.Contains(addedRuns, `= "$head" ]`) || !strings.Contains(addedRuns, "::error::") {
		t.Errorf("the %q job does not fail when the base is the head itself (an empty range would pass unjudged)", privateNamesAddedJob)
	}
	if !strings.Contains(addedRuns, `"$GITHUB_REF" = "refs/heads/${DEFAULT_BRANCH}"`) || !strings.Contains(addedRuns, "exit 0") {
		t.Errorf("the %q job's base-is-head guard must fail only on the default branch and pass any other ref (a new ci/ branch at its tip, a tag) that adds no commits", privateNamesAddedJob)
	}
	if strings.Contains(addedRuns, "--all") || strings.Contains(addedRuns, " tree ") {
		t.Errorf("the %q job scans more than the added commits, so old history would block a change", privateNamesAddedJob)
	}
	for _, want := range []string{"github.event.before", "github.event.pull_request.base.sha", "default_branch", "message "} {
		if !strings.Contains(data, want) {
			t.Errorf("the workflow never reads %s (the base of a push or pull request, the fallback, or the title and body scan)", want)
		}
	}
}

// checkPrivateNamesReportJob holds the weekly report to every ref's history and the tree.
func checkPrivateNamesReportJob(t *testing.T, wf privateNamesWF) {
	t.Helper()
	report, ok := wf.Jobs[privateNamesReportJob]
	if !ok {
		t.Fatalf("no %q job reports over every ref's history", privateNamesReportJob)
	}
	if !strings.Contains(report.If, "schedule") || !strings.Contains(report.If, "workflow_dispatch") || strings.Contains(report.If, "pull_request") {
		t.Errorf("the %q job must run on the schedule and by hand only: if %q", privateNamesReportJob, report.If)
	}
	reportRuns := scanRuns(t, privateNamesReportJob, report.Steps)
	if !strings.Contains(reportRuns, "range --all") || !strings.Contains(reportRuns, "tree HEAD") {
		t.Errorf("the %q job does not scan every ref's history and the tree", privateNamesReportJob)
	}
}

// scanRuns is the run text of a job's scan steps, after it has checked that the term list step
// comes first and fails on a missing or empty secret.
func scanRuns(t *testing.T, job string, steps []privateNamesStep) string {
	t.Helper()
	secretAt, firstScan := -1, -1
	var runs strings.Builder
	for i, s := range steps {
		if strings.Contains(s.Env["PRIVATE_TERMS"], "secrets.PRIVATE_TERMS") {
			secretAt = i
			if !strings.Contains(s.Run, "-z") || !strings.Contains(s.Run, "::error::") || !strings.Contains(s.Run, "exit 1") {
				t.Errorf("the %q job's term list step does not fail on a missing or empty PRIVATE_TERMS secret", job)
			}
			if !strings.Contains(s.Run, "RUNNER_TEMP") || !strings.Contains(s.Run, "umask 077") {
				t.Errorf("the %q job's term list is not an owner-only file under RUNNER_TEMP", job)
			}
		}
		if strings.Contains(s.Run, "scripts/qa-private-names.bash") {
			if firstScan < 0 {
				firstScan = i
			}
			runs.WriteString(s.Run + "\n")
		}
	}
	if firstScan < 0 {
		t.Errorf("the %q job never runs scripts/qa-private-names.bash", job)
	}
	if secretAt < 0 || secretAt > firstScan {
		t.Errorf("the %q job does not give the scanner the PRIVATE_TERMS list before it scans", job)
	}
	return runs.String()
}

// readExempt is the workflows the record lists under docsOnly.exempt with a reason.
func readExempt(t *testing.T, root string) []string {
	t.Helper()
	record, err := os.ReadFile(filepath.Join(root, qaRecord))
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		DocsOnly struct {
			Exempt []struct {
				Workflow string `yaml:"workflow"`
				Reason   string `yaml:"reason"`
			} `yaml:"exempt"`
		} `yaml:"docsOnly"`
	}
	if err = yaml.Unmarshal(record, &rec); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range rec.DocsOnly.Exempt {
		if e.Reason != "" {
			out = append(out, e.Workflow)
		}
	}
	return out
}
