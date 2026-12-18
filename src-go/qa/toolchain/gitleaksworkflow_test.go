package toolchain

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// gitleaksWorkflow is the leak scan that runs for every change, documentation included: pasted
// secrets turn up in prose and logs, so it has no scope gate and no path filter, and the record
// lists it under docsOnly.exempt (actionsqaci.scopedRun, "Work no scope can narrow").
const gitleaksWorkflow = ".github/workflows/gitleaks.yml"

type leakWorkflow struct {
	On   map[string]yaml.Node `yaml:"on"`
	Jobs map[string]struct {
		Needs any `yaml:"needs"`
		If    string
		Steps []struct {
			Run string `yaml:"run"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func TestTheLeakScanWorkflowRunsOnEveryChange(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, gitleaksWorkflow))
	if err != nil {
		t.Fatalf("the leak scan has no workflow of its own: %v", err)
	}
	var wf leakWorkflow
	if err = yaml.Unmarshal(data, &wf); err != nil {
		t.Fatal(err)
	}
	push, ok := wf.On["push"]
	if !ok {
		t.Error("the leak scan does not run on push")
	}
	if push.Kind == yaml.MappingNode && slices.ContainsFunc(push.Content, func(n *yaml.Node) bool {
		return n.Value == "paths" || n.Value == "paths-ignore"
	}) {
		t.Error("the leak scan's push trigger filters by path: documentation must be scanned too")
	}
	if strings.Contains(string(data), "actions-qa scope") {
		t.Error("the leak scan has a scope gate; an exempt workflow has none")
	}
	scans := false
	for _, job := range wf.Jobs {
		if job.Needs != nil || job.If != "" {
			t.Error("a leak scan job waits on another job or has a condition")
		}
		for _, step := range job.Steps {
			scans = scans || strings.Contains(step.Run, "scripts/qa-gitleaks.bash")
		}
	}
	if !scans {
		t.Error("no job runs scripts/qa-gitleaks.bash")
	}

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
	if !slices.ContainsFunc(rec.DocsOnly.Exempt, func(e struct {
		Workflow string `yaml:"workflow"`
		Reason   string `yaml:"reason"`
	},
	) bool {
		return e.Workflow == gitleaksWorkflow && e.Reason != ""
	}) {
		t.Errorf("%s does not list %s under docsOnly.exempt with a reason", qaRecord, gitleaksWorkflow)
	}
}
