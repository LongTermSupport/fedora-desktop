// Package specbugs holds a golden replay's deviation tags to its spec's latent-bug table (issue
// #629). A port's spec numbers the old tool's defects in a table under "## 10. Latent bugs"
// (`| Bn | where | defect | disposition |`), and each entry of the replay's deviations.json
// names the bugs it fixes. Nothing else ties the two: a tag naming no row, or a row the spec
// keeps (reproduced, so never a deviation), would leave the replay green.
//
// What it does not catch: a tag moved from one fixed row to another (B76 relabelled B75, both
// fixes). Telling them apart would mean matching a deviation's reason to a row's defect, which is
// not mechanical, and tags are not unique (one bug is fixed by many deviations), so a tag claimed
// twice is no signal either.
//
// It is a test helper: the golden tests of qa/changed and qa/all read their spec through it.
package specbugs

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

// Row is one bug of the table; Kept is a disposition of Keep (reproduced on purpose).
type Row struct {
	Kept bool
}

var tagPattern = regexp.MustCompile(`^B[0-9]+$`)

// Table reads the bug rows of the section headed "## 10." of a spec's text. A spec with no such
// section, no row in it, or a number used twice is an error: the check would judge nothing.
func Table(text string) (map[string]Row, error) {
	rows := map[string]Row{}
	inside := false
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			inside = strings.HasPrefix(line, "## 10.")
			continue
		}
		if !inside || !strings.HasPrefix(line, "|") {
			continue
		}
		cells := splitRow(line)
		if len(cells) < 4 || !tagPattern.MatchString(cells[1]) {
			continue
		}
		tag := cells[1]
		if _, dup := rows[tag]; dup {
			return nil, fmt.Errorf("bug %s is numbered twice in section 10", tag)
		}
		disposition := strings.TrimLeft(cells[len(cells)-2], "*")
		rows[tag] = Row{Kept: strings.HasPrefix(disposition, "Keep")}
	}
	if len(rows) == 0 {
		return nil, errors.New("no bug row (| Bn | ...) under a heading \"## 10.\"")
	}
	return rows, nil
}

// splitRow splits a table line on its unescaped pipes and trims each cell.
func splitRow(line string) []string {
	var cells []string
	var cell strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			cell.WriteByte('|')
			i++
		case line[i] == '|':
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
		default:
			cell.WriteByte(line[i])
		}
	}
	return append(cells, strings.TrimSpace(cell.String()))
}

// Check returns one line per tag that names no row of the table or a kept row, in a stable order;
// tags maps each deviation's name to its bug tags.
func Check(rows map[string]Row, tags map[string][]string) []string {
	var problems []string
	for name, list := range tags {
		for _, tag := range list {
			row, found := rows[tag]
			switch {
			case !found:
				problems = append(problems, fmt.Sprintf("%s: %s names no row of the spec's bug table", name, tag))
			case row.Kept:
				problems = append(problems, fmt.Sprintf("%s: %s is a row the spec keeps (reproduced), never a deviation", name, tag))
			}
		}
	}
	sort.Strings(problems)
	return problems
}

// Find returns the path, in repo (the repository root), of the one spec of this name in an
// active or completed plan folder, so the check survives the plan's move to Completed/.
func Find(repo fs.FS, name string) (string, error) {
	var found []string
	for _, pattern := range []string{"CLAUDE/Plan/*/" + name, "CLAUDE/Plan/Completed/*/" + name} {
		matches, err := fs.Glob(repo, pattern)
		if err != nil {
			return "", err
		}
		found = append(found, matches...)
	}
	if len(found) != 1 {
		return "", fmt.Errorf("want one %s in a plan folder, found %d: %v", name, len(found), found)
	}
	return found[0], nil
}

// Read is Find, then Table over the file it found.
func Read(repo fs.FS, name string) (map[string]Row, error) {
	path, err := Find(repo, name)
	if err != nil {
		return nil, err
	}
	info, err := fs.Stat(repo, path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	text, err := fs.ReadFile(repo, path)
	if err != nil {
		return nil, err
	}
	return Table(string(text))
}
