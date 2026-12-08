package toolchain

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// arm64Workflow is the aarch64 install lane. F44 is the aarch64 line as well as the x86_64 one
// (CLAUDE/QA.md, "Branch hygiene"), so the lane must run on every push to it (a burst of
// pushes is tested at its newest commit: GitHub keeps one waiting run per concurrency group).
const (
	arm64Workflow = ".github/workflows/arm64-install.yml"
	armLine       = "F44"
	// spareDefaultBranch is the one cancel-in-progress that cancels a superseded run on any
	// branch but the default one. A substring test would pass an inverted expression.
	spareDefaultBranch = "${{ github.ref != format('refs/heads/{0}', github.event.repository.default_branch) }}"
)

type laneWorkflow struct {
	On struct {
		Push struct {
			Branches []string `yaml:"branches"`
			Paths    []string `yaml:"paths"`
		} `yaml:"push"`
	} `yaml:"on"`
	Concurrency struct {
		CancelInProgress string `yaml:"cancel-in-progress"`
	} `yaml:"concurrency"`
	Jobs map[string]struct {
		RunsOn string `yaml:"runs-on"`
	} `yaml:"jobs"`
}

// arm64LaneFindings says why the aarch64 lane would let a commit reach F44 untested on aarch64:
// no push trigger on F44 (F44 is landed by a direct push, which no pull_request trigger sees), a
// paths filter other than qa.yml's (a change QA judges but this lane skips), a run on F44 that a
// newer push cancels, or no job on an arm runner.
func arm64LaneFindings(lane, qa []byte) []string {
	var lw, qw laneWorkflow
	if err := yaml.Unmarshal(lane, &lw); err != nil {
		return []string{arm64Workflow + ": " + err.Error()}
	}
	if err := yaml.Unmarshal(qa, &qw); err != nil {
		return []string{qaWorkflow + ": " + err.Error()}
	}
	var out []string
	if !triggers(lw.On.Push.Branches, armLine) {
		out = append(out, arm64Workflow+": a push to "+armLine+" does not run the aarch64 lane (push branches "+
			strings.Join(lw.On.Push.Branches, ",")+")")
	}
	if !slices.Equal(lw.On.Push.Paths, qw.On.Push.Paths) {
		out = append(out, arm64Workflow+": the push paths filter differs from "+qaWorkflow+"'s, so a change QA judges can skip the aarch64 lane")
	}
	if strings.TrimSpace(lw.Concurrency.CancelInProgress) != spareDefaultBranch {
		out = append(out, arm64Workflow+": cancel-in-progress does not spare the default branch, so a newer F44 push cancels the run on the older one")
	}
	arm := false
	for _, j := range lw.Jobs {
		arm = arm || strings.Contains(j.RunsOn, "arm")
	}
	if !arm {
		out = append(out, arm64Workflow+": no job runs on an arm runner")
	}
	return out
}

func readWorkflow(t *testing.T, name string) []byte {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(os.DirFS(root), name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestTheArm64LaneRunsOnEveryPushToTheDefaultBranch(t *testing.T) {
	for _, f := range arm64LaneFindings(readWorkflow(t, arm64Workflow), readWorkflow(t, qaWorkflow)) {
		t.Error(f)
	}
}

// The lane as it was while F44-arm was a separate line: keyed to pull requests into F44 and
// pushes to F44-arm, so a direct push to F44 ran nothing on aarch64.
func TestTheArm64LaneCheckFailsOnTheOldTrigger(t *testing.T) {
	old := []byte(`on:
  pull_request:
    branches: ["F44"]
  push:
    branches: ["F44-arm"]
    paths: ["**"]
concurrency:
  cancel-in-progress: true
jobs:
  install:
    runs-on: ubuntu-24.04
`)
	qa := []byte(`on:
  push:
    paths: ["**", "!**.md"]
`)
	got := arm64LaneFindings(old, qa)
	want := []string{"does not run the aarch64 lane", "push paths filter differs", "does not spare the default branch", "no job runs on an arm runner"}
	if len(got) != len(want) {
		t.Fatalf("want %d findings %q, got %d: %v", len(want), want, len(got), got)
	}
	for i, w := range want {
		if !strings.Contains(got[i], w) {
			t.Errorf("finding %d: want %q, got %q", i, w, got[i])
		}
	}
}

// An inverted expression (cancelling only on the default branch) names the default branch too,
// and must still be a finding.
func TestTheArm64LaneCheckFailsOnAnInvertedCancel(t *testing.T) {
	lane := []byte(`on:
  push:
    branches: ["F44"]
    paths: ["**"]
concurrency:
  cancel-in-progress: ${{ github.ref == format('refs/heads/{0}', github.event.repository.default_branch) }}
jobs:
  install:
    runs-on: ubuntu-24.04-arm
`)
	qa := []byte(`on:
  push:
    paths: ["**"]
`)
	got := arm64LaneFindings(lane, qa)
	if len(got) != 1 || !strings.Contains(got[0], "does not spare the default branch") {
		t.Fatalf("want only the cancel finding, got %v", got)
	}
}
