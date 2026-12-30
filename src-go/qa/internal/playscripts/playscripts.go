// Package playscripts finds the bash that lives outside shell files: the scripts plays run and
// write, and the templates that render one.
package playscripts

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/discovery"
)

// playDirs hold the YAML whose scripts are judged: plays, task files and roles.
var playDirs = []string{"playbooks/", "tasks/", "roles/"}

// vendoredRoles are roles another project wrote.
const vendoredRoles = "roles/vendor/"

// IsPlay is a YAML file whose scripts Of reads.
func IsPlay(rel string) bool {
	ext := path.Ext(rel)
	if ext != ".yml" && ext != ".yaml" || strings.HasPrefix(rel, vendoredRoles) {
		return false
	}
	return slices.ContainsFunc(playDirs, func(dir string) bool { return strings.HasPrefix(rel, dir) })
}

// IsShellTemplate is a .j2 file that renders a shell script: by name, else by its shebang.
func IsShellTemplate(rel string, data []byte) bool {
	base, isTemplate := strings.CutSuffix(rel, ".j2")
	if !isTemplate {
		return false
	}
	if ext := path.Ext(base); ext == ".bash" || ext == ".sh" {
		return true
	}
	return discovery.ShellShebang(string(bytes.SplitN(data, []byte("\n"), 2)[0]))
}

// shellModules run their text as a script (shell, raw) or as one command.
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

// Script is one script a play runs or writes. It may hold Jinja.
type Script struct {
	Text string
	// line is the play's line of the script's first line, and block says the lines after it
	// follow one by one, which they do not in a scalar written on one source line.
	line  int
	block bool
}

// LineOf is the play's line of the script's nth line.
func (s Script) LineOf(n int) int {
	if s.block {
		return s.line + n - 1
	}
	return s.line
}

// Of are the scripts of every document of a YAML file.
func Of(data []byte) ([]Script, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var scripts []Script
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

func collect(n *yaml.Node, scripts *[]Script) {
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
func taskScript(module string, v *yaml.Node, scripts *[]Script) {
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

func scalarScript(v *yaml.Node) Script {
	if v.Style&yaml.LiteralStyle != 0 {
		return Script{Text: v.Value, line: v.Line + 1, block: true}
	}
	return Script{Text: v.Value, line: v.Line}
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
