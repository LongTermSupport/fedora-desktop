// Package skills is the value a verified skill set travels as: a version and the skill texts
// the kit places (Plan 00014 Task 2.2). Where the texts came from, the binary's embedded copy or
// a fetched and verified tag, is the producer's business; the kit takes only this value.
package skills

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The keys of Skills.Files: the path of each skill's SKILL.md below the skills directory.
const (
	Member      = "teamchat/SKILL.md"
	Coordinator = "coordinator/SKILL.md"
	Liaison     = "liaison/SKILL.md"
)

// Required are the files a skill set holds, and no others.
var Required = []string{Member, Coordinator, Liaison}

// ErrIncomplete is a skill set that lacks a version or a required file, has an empty one, or
// holds a file no skill is known by.
var ErrIncomplete = errors.New("the skill set is incomplete")

// Skills is one version of the skill texts.
type Skills struct {
	// Version names where the set came from: a stable tag, or "embedded".
	Version string
	// Files maps a Required key to the file's content.
	Files map[string][]byte
}

// Validate returns ErrIncomplete, wrapped, unless the set has a version and exactly the
// required files, each with content.
func (s Skills) Validate() error {
	if strings.TrimSpace(s.Version) == "" {
		return fmt.Errorf("%w: no version", ErrIncomplete)
	}
	for _, name := range Required {
		if len(s.Files[name]) == 0 {
			return fmt.Errorf("%w: %s is missing or empty", ErrIncomplete, name)
		}
	}
	for name := range s.Files {
		if !slices.Contains(Required, name) {
			return fmt.Errorf("%w: %s is not a skill file", ErrIncomplete, name)
		}
	}
	return nil
}
