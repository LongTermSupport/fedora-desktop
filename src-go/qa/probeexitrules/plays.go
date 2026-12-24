// Package probeexitrules is the gate for the rule probe-exit-read-as-answer-shell (CLAUDE/QA.md;
// issue #719): shell files, the scripts plays run and write, and, through semgrep
// (.semgrep/probe-exit.yml), Python. The shell judge is qa/internal/probeexit.
package probeexitrules

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/probeexit"
)

// shellModules run their text as a script (shell, raw) or as one command (command, which the
// rule reads the same way: a command has no status read inside it to judge).
var shellModules = map[string]bool{
	"shell": true, "ansible.builtin.shell": true, "ansible.legacy.shell": true,
	"command": true, "ansible.builtin.command": true, "ansible.legacy.command": true,
	"raw": true, "ansible.builtin.raw": true,
}

// writeModules write a file from text a play holds: copy's content, blockinfile's block.
var writeModules = map[string]string{
	"copy": "content", "ansible.builtin.copy": "content", "ansible.legacy.copy": "content",
	"blockinfile": "block", "ansible.builtin.blockinfile": "block",
}

// bashDest is a destination that holds bash: a script by name, or a shell's startup file.
var bashDest = regexp.MustCompile(`(\.(bash|sh)(\.j2)?$|bashrc|bash_profile|(^|/)\.profile$|profile\.d/)`)

// script is one script a play runs or writes, and the line of the play its first line is on.
// A negative line is a scalar written on one source line: every finding in it is reported there.
type script struct {
	line int
	text string
}

// playFindings are the rule's findings in the scripts of one YAML file, at their lines in it.
func playFindings(rel string, data []byte) ([]probeexit.Finding, error) {
	sites, err := playSites(rel, data)
	if err != nil {
		return nil, err
	}
	var found []probeexit.Finding
	for _, s := range sites {
		if s.Verdict == probeexit.VerdictFinding {
			found = append(found, s)
		}
	}
	return found, nil
}

// playSites are every site of the scripts of one YAML file, at their lines in it.
func playSites(rel string, data []byte) ([]probeexit.Site, error) {
	scripts, err := playScripts(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	var out []probeexit.Site
	for _, sc := range scripts {
		sites, err := probeexit.SitesInTemplate(sc.text)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", rel, max(sc.line, -sc.line), err)
		}
		for _, s := range sites {
			if sc.line > 0 {
				s.Line += sc.line - 1
			} else {
				s.Line = -sc.line
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// playScripts are the scripts of every document of a YAML file.
func playScripts(data []byte) ([]script, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var scripts []script
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return scripts, nil
		}
		if err != nil {
			return nil, fmt.Errorf("cannot parse as YAML: %w", err)
		}
		collect(&doc, &scripts)
	}
}

func collect(n *yaml.Node, scripts *[]script) {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			taskScript(n.Content[i].Value, n.Content[i+1], scripts)
		}
	}
	for _, c := range n.Content {
		collect(c, scripts)
	}
}

// taskScript adds the script a module key's value holds, if it is one.
func taskScript(module string, v *yaml.Node, scripts *[]script) {
	if shellModules[module] {
		if v.Kind == yaml.ScalarNode {
			*scripts = append(*scripts, scalarScript(v))
		} else if cmd := mapValue(v, "cmd"); cmd != nil && cmd.Kind == yaml.ScalarNode {
			*scripts = append(*scripts, scalarScript(cmd))
		}
		return
	}
	key, ok := writeModules[module]
	if !ok || v.Kind != yaml.MappingNode {
		return
	}
	text := mapValue(v, key)
	if text == nil || text.Kind != yaml.ScalarNode {
		return
	}
	dest := mapValue(v, "dest")
	if dest == nil {
		dest = mapValue(v, "path")
	}
	if isBash(dest, text.Value) {
		*scripts = append(*scripts, scalarScript(text))
	}
}

// isBash is text a play writes that is bash: a bash or sh shebang, or a destination for bash.
func isBash(dest *yaml.Node, text string) bool {
	first := text
	if at := strings.IndexByte(text, '\n'); at >= 0 {
		first = text[:at]
	}
	if strings.HasPrefix(first, "#!") && (strings.Contains(first, "bash") || strings.HasSuffix(first, "/sh")) {
		return true
	}
	return dest != nil && dest.Kind == yaml.ScalarNode && bashDest.MatchString(dest.Value)
}

func scalarScript(v *yaml.Node) script {
	if v.Style&yaml.LiteralStyle != 0 {
		return script{line: v.Line + 1, text: v.Value}
	}
	return script{line: -v.Line, text: v.Value}
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	if m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}
