package ansible

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The read-skipped-in-check-mode rule (CLAUDE/QA.md, "read-skipped-in-check-mode"). A command
// task cannot be run in check mode (--check): Ansible skips it, and a registered result of a
// skipped task has no stdout, so a task that reads it (from_json on an empty string, a test on
// a missing field) fails. A task that only reads the machine and says so with changed_when:
// false is safe to run in check mode, and needs check_mode: false to be run.
//
// The rule reports a command, shell, raw, script or expect task with a registered result, a
// changed_when that is the constant false, and no check_mode that is false (on the task, or on
// a block or play around it), when a later task in the same file names the registered result
// and does not itself test ansible_check_mode. Not reported: a registered result nothing
// reads, a reader that tests ansible_check_mode (it knows the result may be empty), a task
// that may change something (the always-changed rules judge it), and a task whose check_mode
// is an expression, which is a decision the author made.

// ruleReadSkippedInCheck is the rule ID, printed with every finding and the anchor of its section.
const ruleReadSkippedInCheck = "read-skipped-in-check-mode"

// keyCheckMode is the task keyword that says whether a task runs in check mode.
const keyCheckMode = "check_mode"

// readSkippedInCheckMode returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in document order. A file the YAML library cannot parse is a finding.
func readSkippedInCheckMode(rel string, data []byte) []string {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var findings []string
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return findings
		}
		if err != nil {
			line := "1"
			if m := yamlErrorLine.FindStringSubmatch(err.Error()); m != nil {
				line = m[1]
			}
			return append(findings, rel+":"+line+": cannot be parsed as YAML, so its command tasks cannot be judged: "+err.Error())
		}
		for _, top := range doc.Content {
			tasks := runTasks(top)
			for i, t := range tasks {
				if name := skippedRead(t); name != "" && readLater(tasks[i+1:], name) {
					findings = append(findings, rel+":"+t.line()+": "+ruleReadSkippedInCheck+": this command is "+
						"skipped by ansible-playbook --check, so a later task reads its registered result empty; "+
						"if it only reads, add check_mode: false to it; if it can write (config, a cache, "+
						"a state file, a login), do not: skip it under --check and guard each task that "+
						"reads its result with not ansible_check_mode")
				}
			}
		}
	}
}

// skippedRead is the registered name of a command task that only reads (changed_when: false)
// and is skipped in check mode, or "" for any other task.
func skippedRead(t uxTask) string {
	if !unseenChangeModules[t.module] {
		return ""
	}
	register := mappingValue(t.node, "register")
	if register == nil || register.Kind != yaml.ScalarNode {
		return ""
	}
	if changes, plain := boolOf(mappingValue(t.node, "changed_when")); !plain || changes {
		return ""
	}
	if runsInCheckMode(t) {
		return ""
	}
	return register.Value
}

// runsInCheckMode is whether the task's own check_mode, or the nearest one on a block or play
// around it, is anything but the constant true.
func runsInCheckMode(t uxTask) bool {
	scopes := append([]*yaml.Node{t.node}, reversed(t.enclosing)...)
	for _, scope := range scopes {
		cm := mappingValue(scope, keyCheckMode)
		if cm == nil {
			continue
		}
		value, plain := boolOf(cm)
		return !plain || !value
	}
	return false
}

// reversed is a list the other way round, the innermost enclosing scope first.
func reversed(in []*yaml.Node) []*yaml.Node {
	out := make([]*yaml.Node, len(in))
	for i, n := range in {
		out[len(in)-1-i] = n
	}
	return out
}

// readLater is whether a task of the list reads the registered name and does not itself test
// ansible_check_mode.
func readLater(later []uxTask, name string) bool {
	word := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
	for _, t := range later {
		text := scalarText(t.node)
		if word.MatchString(text) && !strings.Contains(text, "ansible_check_mode") {
			return true
		}
	}
	return false
}

// scalarText is every scalar under a node, joined by newlines.
func scalarText(n *yaml.Node) string {
	var b strings.Builder
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			b.WriteString(n.Value)
			b.WriteByte('\n')
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}
