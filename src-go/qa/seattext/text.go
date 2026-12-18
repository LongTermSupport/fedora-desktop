package seattext

import (
	"path"
	"regexp"
	"strings"
)

// Kind is how a file in scope is read.
type Kind int

// The kinds of file: out of scope, or text judged line by line.
const (
	KindNone Kind = iota
	KindText
)

// ScanPaths are the trees git is asked to list.
func ScanPaths() []string {
	return []string{"docs", "src-go"}
}

// InScope is how p, a slash path from the root, is read (S3).
func InScope(p string) Kind {
	switch {
	case strings.HasPrefix(p, "docs/") && strings.HasSuffix(p, ".md"):
		if p == "docs/ccy-changelog.md" {
			return KindNone
		}
		return KindText
	case strings.HasPrefix(p, "src-go/"):
		if base := path.Base(p); base == "usage.txt" || base == "help.txt" {
			return KindText
		}
	}
	return KindNone
}

// Line is one judged line: its number, its template and the names of its filled-in values.
type Line struct {
	No       int
	Text     string
	Template string
	Operands []string
}

// A handle's format and a path's directory: what the machine names (S4).
var machineShapeRe = regexp.MustCompile(`\.<seat>\+|/<seat>/`)

// Lines is the lines of text a person reads, by its kind.
func Lines(kind Kind, text string) []Line {
	switch kind {
	case KindText:
		var lines []Line
		for i, raw := range strings.Split(text, "\n") {
			lines = append(lines, Line{No: i + 1, Text: raw, Template: machineShapeRe.ReplaceAllString(raw, "")})
		}
		return lines
	case KindNone:
	}
	return nil
}
