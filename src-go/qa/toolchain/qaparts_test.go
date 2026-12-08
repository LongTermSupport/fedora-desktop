package toolchain

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/gates"
)

// qaParts is what this test reads of qa.yml: the parts the QA runs in, and the verdict job.
type qaParts struct {
	Jobs struct {
		Part struct {
			RunsOn   string `yaml:"runs-on"`
			Strategy struct {
				Matrix struct {
					Include []map[string]string `yaml:"include"`
				} `yaml:"matrix"`
			} `yaml:"strategy"`
		} `yaml:"qa-part"`
		Verdict struct {
			Needs []string `yaml:"needs"`
			If    string   `yaml:"if"`
		} `yaml:"qa"`
	} `yaml:"jobs"`
}

// partFindings judges the parts' lists for one mode (the matrix key "full" or "diff"): every
// part but one selects --only, the one other --except, and the --except list is exactly the
// union of the --only lists with no name twice. Then the parts run every gate exactly once,
// whatever the table holds; a part that is missing, or a list edited on one side alone, leaves a
// gate run by no part or by two.
func partFindings(include []map[string]string, mode string) []string {
	var findings, only, except []string
	excepts := 0
	for _, part := range include {
		names := strings.Split(part[mode], ",")
		switch part["select"] {
		case "--only":
			for _, name := range names {
				if slices.Contains(only, name) {
					findings = append(findings, fmt.Sprintf("%s: %s is in two --only parts", mode, name))
				}
				only = append(only, name)
			}
		case "--except":
			excepts++
			except = names
		default:
			findings = append(findings, fmt.Sprintf("%s: part %q selects %q, not --only or --except", mode, part["part"], part["select"]))
		}
	}
	if excepts != 1 {
		return append(findings, fmt.Sprintf("%s: %d parts take --except; exactly one takes the rest", mode, excepts))
	}
	if !slices.Equal(slices.Sorted(slices.Values(only)), slices.Sorted(slices.Values(except))) {
		findings = append(findings, fmt.Sprintf("%s: --except %v is not the --only parts' %v, so a gate runs in no part or two", mode, except, only))
	}
	return findings
}

// The runner of each architecture a QA part runs on (qa.yml, the qa-part matrix).
var qaRunners = map[string]string{"amd64": "ubuntu-latest", "arm64": "ubuntu-24.04-arm"}

// The parts that run compiled code or per-architecture binaries, and so must run on arm64 too
// (issue #426): a QA run on amd64 alone ships an arm64-only break unseen.
var arm64Parts = []string{"go", "helpers"}

// arm64Findings judges the matrix's architectures: the job runs on the matrix's runner, every
// entry names a known arch with its runner, and each part of arm64Parts has an arm64 leg that
// runs exactly what its amd64 part runs. An arm64 leg of any other part is allowed; it repeats
// an amd64 part and adds no gate to the partition.
func arm64Findings(include []map[string]string, runsOn string) []string {
	findings := runnerFindings(include, runsOn)
	for _, name := range arm64Parts {
		findings = append(findings, legFindings(include, name)...)
	}
	return findings
}

// runnerFindings judges that the job runs on the matrix's runner and each entry's runner is its
// arch's.
func runnerFindings(include []map[string]string, runsOn string) []string {
	var findings []string
	if runsOn != "${{ matrix.runner }}" {
		findings = append(findings, fmt.Sprintf("qa-part runs on %q, not the matrix's runner: every part runs on one architecture", runsOn))
	}
	for _, part := range include {
		arch := partArch(part)
		runner, known := qaRunners[arch]
		if !known {
			findings = append(findings, fmt.Sprintf("part %s has arm64 %q, not true or absent", part["part"], part["arm64"]))
			continue
		}
		if part["runner"] != runner {
			findings = append(findings, fmt.Sprintf("part %s (%s) runs on %q, not %q", part["part"], arch, part["runner"], runner))
		}
	}
	return findings
}

// partArch is the architecture a matrix entry runs on: an entry marked `arm64: true` is an arm64
// leg, an unmarked one an amd64 part (the mark keeps a one-architecture literal out of the
// matrix, which the arch-pinned-artefact gate refuses); any other mark is "".
func partArch(part map[string]string) string {
	switch mark, marked := part["arm64"]; {
	case !marked:
		return "amd64"
	case mark == "true":
		return "arm64"
	default:
		return ""
	}
}

// matrixLeg is the entry of one part on one arch, or nil.
func matrixLeg(include []map[string]string, name, arch string) map[string]string {
	for _, part := range include {
		if part["part"] == name && partArch(part) == arch {
			return part
		}
	}
	return nil
}

// legFindings judges that one part has an arm64 leg running exactly what its amd64 part runs.
func legFindings(include []map[string]string, name string) []string {
	amd, arm := matrixLeg(include, name, "amd64"), matrixLeg(include, name, "arm64")
	switch {
	case arm == nil:
		return []string{fmt.Sprintf("the %s part has no arm64 leg, so an arm64-only break in it ships unseen (issue #426)", name)}
	case amd == nil:
		return []string{fmt.Sprintf("the %s part has an arm64 leg and no amd64 part", name)}
	}
	var findings []string
	for _, key := range []string{"select", "full", "diff"} {
		if amd[key] != arm[key] {
			findings = append(findings, fmt.Sprintf("the %s part's arm64 leg has %s %q, its amd64 part %q", name, key, arm[key], amd[key]))
		}
	}
	return findings
}

// amd64Parts is the matrix's amd64 entries: the parts that partition the table.
func amd64Parts(include []map[string]string) []map[string]string {
	var parts []map[string]string
	for _, part := range include {
		if partArch(part) == "amd64" {
			parts = append(parts, part)
		}
	}
	return parts
}

// readQAParts reads what the tests here judge of qa.yml.
func readQAParts(t *testing.T) qaParts {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(os.DirFS(root), qaWorkflow)
	if err != nil {
		t.Fatal(err)
	}
	var wf qaParts
	if err = yaml.Unmarshal(data, &wf); err != nil {
		t.Fatal(err)
	}
	return wf
}

// The Go gate and the helper suites run on arm64 as well as amd64 (issue #426).
func TestTheQAHasAnArm64Leg(t *testing.T) {
	wf := readQAParts(t)
	for _, f := range arm64Findings(wf.Jobs.Part.Strategy.Matrix.Include, wf.Jobs.Part.RunsOn) {
		t.Error(f)
	}
}

// Each way the arm64 legs can be lost or drift is found.
func TestEachMissingArm64LegIsFound(t *testing.T) {
	amd := func(name, list string) map[string]string {
		return map[string]string{"part": name, "runner": "ubuntu-latest", "select": "--only", "full": list, "diff": list}
	}
	entry := func(name, mark, runner, list string) map[string]string {
		part := amd(name, list)
		part["arm64"], part["runner"] = mark, runner
		return part
	}
	arm := func(name, list string) map[string]string { return entry(name, "true", "ubuntu-24.04-arm", list) }
	const runsOn = "${{ matrix.runner }}"
	good := []map[string]string{amd("go", "go"), arm("go", "go"), amd("helpers", "h"), arm("helpers", "h"), amd("rest", "x")}
	if got := arm64Findings(good, runsOn); len(got) != 0 {
		t.Fatalf("a matrix with its arm64 legs was refused: %v", got)
	}
	for name, c := range map[string]struct {
		include []map[string]string
		runsOn  string
	}{
		"the go arm64 leg dropped":      {[]map[string]string{amd("go", "go"), amd("helpers", "h"), arm("helpers", "h")}, runsOn},
		"the helpers arm64 leg dropped": {[]map[string]string{amd("go", "go"), arm("go", "go"), amd("helpers", "h")}, runsOn},
		"a fixed runner":                {good, "ubuntu-latest"},
		"an arm64 leg on amd64":         {[]map[string]string{amd("go", "go"), entry("go", "true", "ubuntu-latest", "go"), amd("helpers", "h"), arm("helpers", "h")}, runsOn},
		"an unknown arm64 mark":         {[]map[string]string{amd("go", "go"), arm("go", "go"), amd("helpers", "h"), arm("helpers", "h"), entry("rest", "yes", "ubuntu-24.04-arm", "x")}, runsOn},
		"an amd64 part on arm":          {[]map[string]string{amd("go", "go"), arm("go", "go"), amd("helpers", "h"), arm("helpers", "h"), entry("rest", "false", "ubuntu-24.04-arm", "x")}, runsOn},
		"an arm64 leg running less":     {[]map[string]string{amd("go", "go"), arm("go", "go"), amd("helpers", "h"), arm("helpers", "go")}, runsOn},
		"an arm64 leg with no amd64":    {[]map[string]string{arm("go", "go"), amd("helpers", "h"), arm("helpers", "h")}, runsOn},
	} {
		if got := arm64Findings(c.include, c.runsOn); len(got) == 0 {
			t.Errorf("%s: no finding", name)
		}
	}
}

// The QA runs in parallel parts (qa.yml, job qa-part), and the run must still judge every gate:
// each mode's lists over the amd64 parts partition the table, every --only name of the full run
// is a gate of qa-gates.tsv, and the one verdict job needs the parts and runs after a failed one.
func TestTheQAPartsRunEveryGateOnce(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	wf := readQAParts(t)
	include := amd64Parts(wf.Jobs.Part.Strategy.Matrix.Include)
	if len(include) < 2 {
		t.Fatalf("qa.yml's qa-part has %d parts", len(include))
	}
	for _, mode := range []string{"full", "diff"} {
		for _, f := range partFindings(include, mode) {
			t.Error(f)
		}
	}
	table, err := gates.Load(filepath.Join(root, "scripts", "qa-gates.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range include {
		for _, name := range strings.Split(part["full"], ",") {
			if !slices.ContainsFunc(table, func(g gates.Gate) bool { return g.Name == name }) {
				t.Errorf("part %s names %q, which is no gate of qa-gates.tsv", part["part"], name)
			}
		}
	}
	if !slices.Contains(wf.Jobs.Verdict.Needs, "qa-part") || !strings.Contains(wf.Jobs.Verdict.If, "!cancelled()") {
		t.Errorf("the qa job must need qa-part and run after a failed part (needs %v, if %q)", wf.Jobs.Verdict.Needs, wf.Jobs.Verdict.If)
	}
}

// Each way the lists can stop partitioning the table is found.
func TestEachBrokenPartitionIsFound(t *testing.T) {
	part := func(name, sel, list string) map[string]string {
		return map[string]string{"part": name, "select": sel, "full": list}
	}
	good := []map[string]string{part("go", "--only", "go"), part("h", "--only", "helper-tests"), part("rest", "--except", "go,helper-tests")}
	if got := partFindings(good, "full"); len(got) != 0 {
		t.Fatalf("a partition was refused: %v", got)
	}
	for name, include := range map[string][]map[string]string{
		"an --only part dropped":     {part("go", "--only", "go"), part("rest", "--except", "go,helper-tests")},
		"a name only in --except":    {part("go", "--only", "go"), part("rest", "--except", "go,docs")},
		"a name in two parts":        {part("go", "--only", "go"), part("g2", "--only", "go"), part("rest", "--except", "go")},
		"no rest part":               {part("go", "--only", "go")},
		"two rest parts":             {part("a", "--except", "go"), part("b", "--except", "go"), part("go", "--only", "go")},
		"a selector that is no flag": {part("go", "--all", "go"), part("rest", "--except", "go")},
	} {
		if got := partFindings(include, "full"); len(got) == 0 {
			t.Errorf("%s: no finding", name)
		}
	}
}
