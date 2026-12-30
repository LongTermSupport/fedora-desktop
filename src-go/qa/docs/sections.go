package docs

import (
	"fmt"
	"regexp"
)

// identifier is a heading that is only the name of a rule or a gate (project_walk_open,
// branch-hygiene). An ordinary heading may stand twice in one document; the section of a name is
// the one home of what it says.
var identifier = regexp.MustCompile(`^[a-z0-9]+([_-][a-z0-9]+)+$`)

// checkSections requires each identifier to have one section in a document: with two, an edit
// changes one of them, and a link always opens the first.
func (g *gate) checkSections(population []string) ([]finding, error) {
	findings := []finding{}
	for _, rel := range population {
		doc, err := g.document(rel)
		if err != nil {
			return nil, err
		}
		first := map[string]int{}
		for _, s := range doc.sections {
			at, taken := first[s.name]
			if !taken {
				first[s.name] = s.line
				continue
			}
			findings = append(findings, finding{File: rel, Line: s.line, Target: s.name, Problem: fmt.Sprintf("has a section of its own already, at line %d", at)})
		}
	}
	return findings, nil
}
