package commandclass

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

// Result is the gate's verdict: each finding as one line, and how many of the rows the gate can
// discover were matched to an install it found.
type Result struct {
	Findings []string
	// Matched is the rows matched to an install found; Discoverable is the rows not marked as
	// linked at run time.
	Matched, Discoverable int
	// Unplaced is the dests whose directory is a template, which the gate cannot judge.
	Unplaced int
}

// Check holds every install to its row and every row to its name.
func Check(rows []Row, installs []Install) Result {
	var res Result
	byPath := make(map[string]Row, len(rows))
	for _, r := range rows {
		byPath[r.Path] = r
	}
	found := make(map[string]bool, len(installs))
	for _, in := range installs {
		if in.Unplaced {
			res.Unplaced++
			continue
		}
		found[in.Path] = true
		if _, ok := byPath[in.Path]; !ok {
			res.Findings = append(res.Findings, fmt.Sprintf(
				"%s (%s): installed onto PATH but not in %s; add its row and declare HUMAN, MACHINE or BOTH",
				in.Path, in.Source, TablePath))
		}
	}
	for _, r := range rows {
		if r.Runtime == "" {
			res.Discoverable++
			if found[r.Path] {
				res.Matched++
			} else {
				res.Findings = append(res.Findings, fmt.Sprintf(
					"%s: no install of it was found (%s line %d); remove the row, rename it with its command, or name the program that links it at run time",
					r.Path, TablePath, r.Line))
			}
		}
		if msg := nameProblem(r); msg != "" {
			res.Findings = append(res.Findings, fmt.Sprintf("%s: %s (%s line %d)", r.Path, msg, TablePath, r.Line))
		}
	}
	res.Findings = append(res.Findings, shadowFindings(rows)...)
	return res
}

// ReleaseRuntime is the runtime column's word for a program of the pinned ccy release links the
// command. That program's source is ccy's, not this tree's, so nothing here is read for the link;
// the gate holds only that the release is pinned (CcyReleasePin is in the tree).
const ReleaseRuntime = "ccy-release"

// CcyReleasePin is the file that pins the ccy release this repository installs.
const CcyReleasePin = "files/usr/local/share/ccy/ccy-release.pin"

// CheckRuntime proves each runtime column true: the file it names is in the tree and holds the
// row's path literally (a home row's from the home on), so that a row cannot be marked as linked at run time by a program that does not link it,
// and a renamed link leaves its row reported. A ReleaseRuntime column is held to the pin alone.
func CheckRuntime(fsys fs.FS, rows []Row) ([]string, error) {
	var findings []string
	for _, r := range rows {
		if r.Runtime == "" {
			continue
		}
		if r.Runtime == ReleaseRuntime {
			found, err := pinned(fsys)
			if err != nil {
				return nil, fmt.Errorf("the runtime column of %s: %w", r.Path, err)
			}
			if !found {
				findings = append(findings, fmt.Sprintf(
					"%s: the runtime column names the pinned ccy release, but %s does not exist (%s line %d)",
					r.Path, CcyReleasePin, TablePath, r.Line))
			}
			continue
		}
		body, err := fs.ReadFile(fsys, r.Runtime)
		if errors.Is(err, fs.ErrNotExist) {
			findings = append(findings, fmt.Sprintf("%s: the runtime column names %s, which does not exist (%s line %d)",
				r.Path, r.Runtime, TablePath, r.Line))
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("the runtime column of %s: %w", r.Path, err)
		}
		linked := runtimeLink(r.Path)
		if !regexp.MustCompile(regexp.QuoteMeta(linked) + `(?:[^A-Za-z0-9_.-]|$)`).Match(body) {
			findings = append(findings, fmt.Sprintf(
				"%s: the runtime column names %s, which does not link %s; name the program that does, or remove the row (%s line %d)",
				r.Path, r.Runtime, linked, TablePath, r.Line))
		}
	}
	return findings, nil
}

// Linker is the file whose content the row's runtime verdict reads: the runtime column's file, or
// CcyReleasePin for a ReleaseRuntime row; "" for a row with no runtime column. A change to it can
// change the verdict, so a routing row must send it to the command-class check.
func (r Row) Linker() string {
	if r.Runtime == ReleaseRuntime {
		return CcyReleasePin
	}
	return r.Runtime
}

// pinned is whether CcyReleasePin is a file in the tree; any other error is the gate's.
func pinned(fsys fs.FS) (bool, error) {
	_, err := fs.Stat(fsys, CcyReleasePin)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// runtimeLink is the text a linking program holds for a row: its path, a home row's from the
// home on (/.local/bin/name). It must end where a name ends, so /usr/local/bin/x-renamed does
// not link /usr/local/bin/x.
func runtimeLink(p string) string {
	if p != "" && p[0] == homeMark {
		// The table's home is the desktop user's, never this process's, so it is only stripped.
		return p[1:]
	}
	return p
}

// Gate runs every check over the tree at fsys: the installs the plays make and the runtime
// columns. It returns the verdict and every install it judged.
func Gate(fsys fs.FS, rows []Row) (Result, []Install, error) {
	installs, err := Discover(fsys)
	if err != nil {
		return Result{}, nil, err
	}
	res := Check(rows, installs)
	runtime, err := CheckRuntime(fsys, rows)
	if err != nil {
		return Result{}, nil, err
	}
	res.Findings = append(res.Findings, runtime...)
	return res, installs, nil
}

// shadowFindings reports each command name the table declares in two PATH directories:
// whichever comes first on a login user's PATH shadows the other (issue #632: /usr/local/bin
// before /usr/local/sbin).
func shadowFindings(rows []Row) []string {
	dirs := make(map[string][]string)
	var order []string
	for _, r := range rows {
		if !OnPath(r.Path) {
			continue
		}
		name := r.Name()
		dir := strings.TrimSuffix(r.Path, "/"+name)
		if !slices.Contains(dirs[name], dir) {
			if len(dirs[name]) == 0 {
				order = append(order, name)
			}
			dirs[name] = append(dirs[name], dir)
		}
	}
	var findings []string
	for _, name := range order {
		if len(dirs[name]) < 2 {
			continue
		}
		slices.Sort(dirs[name])
		findings = append(findings, fmt.Sprintf(
			"%s is installed in two PATH directories (%s): the one earlier on PATH shadows the other; keep one",
			name, strings.Join(dirs[name], ", ")))
	}
	return findings
}

func nameProblem(r Row) string {
	name := r.Name()
	switch {
	case r.Class != Machine && strings.HasPrefix(name, "_"):
		return fmt.Sprintf("a %s command is named with a leading _, which marks a command only programs call", r.Class)
	case r.Class == Machine && r.Exempt == "" && OnPath(r.Path) && !strings.HasPrefix(name, "_"+r.Family+"-"):
		return fmt.Sprintf("a MACHINE command on PATH without the _%s- prefix; rename it to _%s-<name> with its callers, or record why it is exempt", r.Family, r.Family)
	default:
		return ""
	}
}
