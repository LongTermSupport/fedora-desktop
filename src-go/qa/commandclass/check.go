package commandclass

import (
	"fmt"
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
	return res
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
