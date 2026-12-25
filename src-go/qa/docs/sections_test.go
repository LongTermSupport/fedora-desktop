package docs

import "testing"

func TestSectionsAnIdentifierWithTwoSectionsIsAFindingNamingBoth(t *testing.T) {
	w := newWorld(t, map[string]string{
		"CLAUDE/GoProjectRules.md": "# Rules\n\n### project_a_rule\n\nOne.\n\n### `project_b_rule`\n\n### project_a_rule\n\nTwo.\n",
		"CLAUDE.md":                claudeText + "| [GoProjectRules.md](CLAUDE/GoProjectRules.md) | rules |\n",
		"docs/README.md":           "# Docs\n\n## a-gate-id\n\n## `a-gate-id`\n",
	})
	w.wantFindings(
		"CLAUDE/GoProjectRules.md:9  project_a_rule  — has a section of its own already, at line 3",
		"docs/README.md:5  a-gate-id  — has a section of its own already, at line 3",
	)
}

func TestSectionsOrdinaryHeadingsAndOneIDInTwoDocumentsAreClean(t *testing.T) {
	w := newWorld(t, map[string]string{
		"docs/README.md": "# Docs\n\n## Usage\n\n## Usage\n\n## pre-commit checks\n\n## pre-commit checks\n\n## one-gate\n\n```\n## one-gate\n```\n",
		"docs/other.md":  "# Other\n\n## one-gate\n",
	})
	w.wantFindings()
}
