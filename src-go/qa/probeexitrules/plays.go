// Package probeexitrules is the gate for the rule probe-exit-read-as-answer-shell (CLAUDE/QA.md;
// issue #719): shell files, the scripts plays run and write, and, through semgrep
// (.semgrep/probe-exit.yml), Python. The shell judge is qa/internal/probeexit.
package probeexitrules

import (
	"fmt"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/playscripts"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/probeexit"
)

// playFindings are the rule's findings in the scripts of one YAML file, at their lines in it.
func playFindings(rel string, data []byte) ([]probeexit.Finding, error) {
	scripts, err := playscripts.Of(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	var out []probeexit.Finding
	for _, sc := range scripts {
		found, err := probeexit.FindingsInTemplate(sc.Text)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", rel, sc.LineOf(1), err)
		}
		for _, f := range found {
			f.Line = sc.LineOf(f.Line)
			out = append(out, f)
		}
	}
	return out, nil
}
