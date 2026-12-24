// Package extractedtrees is the freeze gate for trees moved out of this repository (Plan 00270
// Task 2.1): once a tree has been extracted into a repository of its own, a change here that
// adds or modifies a file under it is refused, naming the repository the tree now lives in, so
// the two copies never diverge. Deleting a file under a frozen tree is allowed: removing the
// moved tree is how an extraction ends (Plan 00270 Task 2.6). A change to a file under one that
// only removes lines (git's numstat: none added, some removed) is allowed too, by the owner's
// decision Q118: deleting one tree can leave code in a frozen neighbour unused, and the dead-code
// gates require it gone. Nothing can be added that way, so the copies only ever shrink here.
//
// The trees are the rows of TablePath, one per tree: the tree's path from the repository root,
// a tab, then the repository it now lives in. The table ships with a header and no row; a row is
// added in the commit that extracts its tree.
//
// Exit 0 nothing frozen was touched, 1 a finding, 2 bad usage or the run could not complete.
package extractedtrees

import (
	"fmt"
	"path"
	"strings"
)

// TablePath is the table of extracted trees, from the repository root.
const TablePath = "src-go/extracted-trees.tsv"

// Row is one extracted tree.
type Row struct {
	// Tree is the tree's clean, slash-separated path from the repository root.
	Tree string
	// Repository is where the tree now lives.
	Repository string
	// Line is the row's line in the table.
	Line int
}

// Finding is a changed file under an extracted tree.
type Finding struct {
	File string
	Row  Row
}

// Parse reads the table strictly: every line that is not blank and not a # comment is a row of
// exactly two tab-separated columns, a clean relative tree and a repository with no whitespace,
// and no tree is listed twice. A tree is a plain path: a row is matched by its text, so a pattern
// would freeze nothing and name no tree. Any other line is an error naming it.
func Parse(text string) ([]Row, error) {
	var rows []Row
	seen := map[string]int{}
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		row, err := parseRow(line, n)
		if err != nil {
			return nil, err
		}
		if first, dup := seen[row.Tree]; dup {
			return nil, fmt.Errorf("%s line %d: tree %s is already listed on line %d", TablePath, n, row.Tree, first)
		}
		seen[row.Tree] = n
		rows = append(rows, row)
	}
	return rows, nil
}

func parseRow(line string, n int) (Row, error) {
	cols := strings.Split(line, "\t")
	if len(cols) != 2 {
		return Row{}, fmt.Errorf("%s line %d: want a tree, a tab, then the repository it now lives in; got %d column(s): %q", TablePath, n, len(cols), line)
	}
	tree := strings.TrimSuffix(cols[0], "/")
	repo := cols[1]
	switch {
	case tree == "" || tree == ".":
		return Row{}, fmt.Errorf("%s line %d: the tree is empty", TablePath, n)
	case strings.HasPrefix(tree, "/"):
		return Row{}, fmt.Errorf("%s line %d: tree %s is absolute; give it from the repository root", TablePath, n, cols[0])
	case path.Clean(tree) != tree:
		return Row{}, fmt.Errorf("%s line %d: tree %s is not a clean path (want %s)", TablePath, n, cols[0], path.Clean(tree))
	case tree == ".." || strings.HasPrefix(tree, "../"):
		return Row{}, fmt.Errorf("%s line %d: tree %s is outside the repository", TablePath, n, cols[0])
	case strings.ContainsAny(tree, `*?[]{}\ `+"\r"):
		return Row{}, fmt.Errorf("%s line %d: tree %q is not a plain path: a pattern or a space names no tree", TablePath, n, tree)
	case repo == "":
		return Row{}, fmt.Errorf("%s line %d: tree %s names no repository", TablePath, n, tree)
	case strings.ContainsAny(repo, " \t\r"):
		return Row{}, fmt.Errorf("%s line %d: repository %q holds whitespace", TablePath, n, repo)
	}
	return Row{Tree: tree, Repository: repo, Line: n}, nil
}

// Touched is every file, in the order given, that is a listed tree or lies under one.
func Touched(rows []Row, files []string) []Finding {
	var out []Finding
	for _, f := range files {
		for _, r := range rows {
			if f == r.Tree || strings.HasPrefix(f, r.Tree+"/") {
				out = append(out, Finding{File: f, Row: r})
				break
			}
		}
	}
	return out
}

// Message is the finding as one line: the file, the repository the tree moved to, and the fix.
func (f Finding) Message() string {
	return fmt.Sprintf("%s: %s was extracted to %s (%s line %d); make this change there, not here",
		f.File, f.Row.Tree, f.Row.Repository, TablePath, f.Row.Line)
}
