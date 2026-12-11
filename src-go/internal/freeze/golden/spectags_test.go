package golden

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// bugItem is an item of SPEC-freeze.md section 10: "NN. **F. title**", F fixed by the port on
// purpose, K kept for parity, N neither.
var bugItem = regexp.MustCompile(`^([0-9]+)\. \*\*([A-Z])\.`)

// freezeBugs reads section 10 of the freeze spec, in an active or completed plan folder.
func freezeBugs(repo fs.FS) (map[int]string, error) {
	var found []string
	for _, pattern := range []string{"CLAUDE/Plan/*/SPEC-freeze.md", "CLAUDE/Plan/Completed/*/SPEC-freeze.md"} {
		matches, err := fs.Glob(repo, pattern)
		if err != nil {
			return nil, err
		}
		found = append(found, matches...)
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("want one SPEC-freeze.md in a plan folder, found %v", found)
	}
	info, err := fs.Stat(repo, found[0])
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", found[0])
	}
	text, err := fs.ReadFile(repo, found[0])
	if err != nil {
		return nil, err
	}
	bugs := map[int]string{}
	inside := false
	for line := range strings.SplitSeq(string(text), "\n") {
		if strings.HasPrefix(line, "## ") {
			inside = strings.HasPrefix(line, "## 10.")
			continue
		}
		m := bugItem.FindStringSubmatch(line)
		if !inside || m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, err
		}
		if _, dup := bugs[n]; dup {
			return nil, fmt.Errorf("bug %d is numbered twice in section 10", n)
		}
		bugs[n] = m[2]
	}
	if len(bugs) == 0 {
		return nil, fmt.Errorf("%s: no bug item under a heading \"## 10.\"", found[0])
	}
	return bugs, nil
}

// Every bug number in deviations.json names an item of SPEC-freeze.md section 10 that the port
// fixes (F), never a kept (K) or other item, nor a number the spec lacks (issue #629).
func TestEveryDeviationBugNamesAnItemTheSpecFixes(t *testing.T) {
	var deviations map[string]deviation
	decodeFile(t, "deviations.json", &deviations)
	bugs, err := freezeBugs(os.DirFS(filepath.Join("..", "..", "..", "..")))
	if err != nil {
		t.Fatal(err)
	}
	for name, d := range deviations {
		for _, n := range d.Bugs {
			switch kind, found := bugs[n]; {
			case !found:
				t.Errorf("%s: bug %d names no item of the spec's section 10", name, n)
			case kind != "F":
				t.Errorf("%s: bug %d is a %s item, not one the port fixes (F)", name, n, kind)
			}
		}
	}
}
