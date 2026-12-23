// Package commandclass is the gate for machine-only command names (Plan 00286, Defence Before
// Fix): every command this repository installs into a PATH directory declares who calls it
// (HUMAN, MACHINE or BOTH) in TablePath, and a MACHINE command on PATH is named
// `_<family>-<name>`, so a person's tab completion offers only the commands a person types.
//
// The class of a command cannot be decided mechanically, so a person declares it in the table;
// the gate makes the declaration mandatory and holds the name to it. It finds the installs it
// can read from the source (Discover) and fails when:
//
//   - an install onto PATH has no row (an undeclared command);
//   - a row names no install the gate found and is not marked as linked at run time (a stale
//     row, such as a command renamed without its row);
//   - a MACHINE row on PATH is not named `_<family>-` and carries no exemption;
//   - a HUMAN or BOTH row is named with a leading `_`;
//   - a package a global npm install in the Dockerfile installs has no line in NpmTablePath,
//     which declares the commands each package puts on PATH, or a line names a package no
//     global npm install installs (each declared command is then an install like any other);
//   - a row's runtime column names a file that does not exist or does not hold the row's path,
//     so a row is marked as linked at run time only by a program that links it; or it names
//     the pinned ccy release (ReleaseRuntime), whose source is not here, and no release is pinned.
//
// A Dockerfile `for` loop over literal words is expanded, as a literal Ansible loop is.
// A dest in a PATH directory whose name the gate cannot resolve (a loop over a variable, a
// variable passed in by an including play) is matched by its normalised text, so its row names
// the template. A dest whose directory is a template is not placed; the plan's triage on the
// machine lists what is really on PATH. Off PATH (libexec, /var/local, kit directories) nothing
// is held: decision Q1 of the plan.
//
// Exit 0 every install declared and every name right, 1 a finding, 2 the run could not judge.
package commandclass

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// TablePath is the class table, from the repository root.
const TablePath = "src-go/command-classes.tsv"

// Class is who calls a command.
type Class string

// The classes a row declares.
const (
	// Human is a command a person, or an agent from its instructions or --help, types.
	Human Class = "HUMAN"
	// Machine is a command only programs call.
	Machine Class = "MACHINE"
	// Both is a command a person types and programs call.
	Both Class = "BOTH"
)

// ImagePrefix marks a path inside the ccy image rather than on the host.
const ImagePrefix = "image:"

// Row is one installed command.
type Row struct {
	// Path is where it lands: `~/` for the desktop user's home, an absolute host path, or
	// ImagePrefix and an absolute path in the ccy image.
	Path  string
	Class Class
	// Family is the human command a helper serves (ccy, wsi, git), fd for none; "" for `-`.
	Family string
	// Exempt is why a MACHINE command keeps a name without `_`; "" for `-`.
	Exempt string
	// Runtime names the program that links the command at run time, which the gate cannot
	// discover from the source; "" for `-`.
	Runtime string
	// Line is the row's line in the table.
	Line int
}

const columns = 5

// homeMark starts a path in the desktop user's home: ~/.local/bin/name.
const homeMark = '~'

var familyShape = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Parse reads the table strictly: every line that is not blank and not a # comment is a row of
// exactly five tab-separated columns (path, class, family, exempt, runtime; `-` for none), and
// no path is listed twice. Any other line is an error naming it.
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
			return nil, fmt.Errorf("%s line %d: %w", TablePath, n, err)
		}
		if first, dup := seen[row.Path]; dup {
			return nil, fmt.Errorf("%s line %d: %s is already listed on line %d", TablePath, n, row.Path, first)
		}
		seen[row.Path] = n
		rows = append(rows, row)
	}
	return rows, nil
}

func parseRow(line string, n int) (Row, error) {
	cols := strings.Split(line, "\t")
	if len(cols) != columns {
		return Row{}, fmt.Errorf("want %d tab-separated columns (path, class, family, exempt, runtime), got %d: %q", columns, len(cols), line)
	}
	for i, c := range cols {
		if strings.TrimSpace(c) == "" {
			return Row{}, fmt.Errorf("column %d is empty; write - for none", i+1)
		}
	}
	row := Row{Path: cols[0], Class: Class(cols[1]), Family: dash(cols[2]), Exempt: dash(cols[3]), Runtime: dash(cols[4]), Line: n}
	if err := checkPath(row.Path); err != nil {
		return Row{}, err
	}
	switch row.Class {
	case Human, Both:
	case Machine:
		if row.Family == "" {
			return Row{}, fmt.Errorf("%s is MACHINE and names no family; use fd for a helper of no family", row.Path)
		}
	default:
		return Row{}, fmt.Errorf("class %q is not HUMAN, MACHINE or BOTH", cols[1])
	}
	if row.Family != "" && !familyShape.MatchString(row.Family) {
		return Row{}, fmt.Errorf("family %q is not a lower-case name", row.Family)
	}
	return row, nil
}

func dash(s string) string {
	if s == "-" {
		return ""
	}
	return s
}

func checkPath(p string) error {
	abs := strings.TrimPrefix(p, ImagePrefix)
	if abs != "" && abs[0] == homeMark {
		// The table's home is the desktop user's, never this process's, so it is only stripped.
		abs = abs[1:]
	}
	switch {
	case !strings.HasPrefix(abs, "/"):
		return fmt.Errorf("path %s is not ~/, absolute, or %s and absolute", p, ImagePrefix)
	case strings.HasSuffix(abs, "/"):
		return fmt.Errorf("path %s names a directory, not a command", p)
	case path.Clean(abs) != abs:
		return fmt.Errorf("path %s is not clean", p)
	}
	return nil
}

// Name is the command's name: the last element of its path.
func (r Row) Name() string { return path.Base(r.Path) }
