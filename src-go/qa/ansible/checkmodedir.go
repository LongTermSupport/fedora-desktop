package ansible

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The write-into-uncreated-dir-in-check-mode rule (CLAUDE/QA.md, "write-into-uncreated-dir-in-check-mode").
// ansible-playbook --check only simulates a file task that makes a directory, so on a host
// that lacks it the directory is still missing when a later task writes into it, and
// get_url, copy, template, unarchive and assemble fail for their missing destination.
//
// The rule reports a get_url, copy, template, unarchive or assemble task whose dest is a
// directory an earlier task of the same list makes (file with state: directory), or a path
// below it, when the writer has no when naming ansible_check_mode (its own, or one a block or
// play around it has) and no check_mode: false. A directory task with check_mode: false makes
// the directory for real and is not one the rule counts. Paths are compared as written, with
// the spaces inside {{ }} and a trailing slash ignored: a directory and a dest spelled
// differently (a variable against the path it holds) are not matched, so the rule is a lower bound.

// ruleWriteIntoUncreatedDir is the rule ID, printed with every finding and the anchor of its section.
const ruleWriteIntoUncreatedDir = "write-into-uncreated-dir-in-check-mode"

// destWriters are the modules that write a file or a tree to the path of their dest argument.
var destWriters = map[string]bool{"get_url": true, "copy": true, "template": true, "unarchive": true, "assemble": true}

// templateBraces is a {{ expression }}, whatever the spacing.
var templateBraces = regexp.MustCompile(`\{\{\s*(.*?)\s*\}\}`)

// madeDir is a directory a task of the list makes, as written.
type madeDir struct {
	path     string
	line     string
	register string
}

// writeIntoUncreatedDir returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in document order. A file the YAML library cannot parse is a finding.
func writeIntoUncreatedDir(rel string, data []byte) []string {
	return eachTaskList(rel, data, writesIntoMadeDirs)
}

// eachTaskList runs a check over the run-unasked task list of each document of a YAML file and
// returns every finding, in document order. A file the YAML library cannot parse is a finding.
func eachTaskList(rel string, data []byte, check func(rel string, tasks []uxTask) []string) []string {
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
			return append(findings, rel+":"+line+": cannot be parsed as YAML, so its tasks cannot be judged: "+err.Error())
		}
		for _, top := range doc.Content {
			findings = append(findings, check(rel, runTasks(top))...)
		}
	}
}

// writesIntoMadeDirs is the findings of one task list, tasks in run order.
func writesIntoMadeDirs(rel string, tasks []uxTask) []string {
	var made []madeDir
	var findings []string
	for _, t := range tasks {
		if dir, ok := madeByRealDirTask(t); ok {
			made = append(made, dir)
			continue
		}
		if !destWriters[t.module] || runsInCheckMode(t) {
			continue
		}
		dest := normalPath(argText(t, "dest"))
		dir, ok := innermostMadeDir(made, dest)
		if ok && !guardsWriteInto(t, dir) {
			findings = append(findings, rel+":"+t.line()+": "+ruleWriteIntoUncreatedDir+": this "+t.module+
				" writes into a directory the task at line "+dir.line+" creates, which ansible-playbook "+
				"--check only simulates, so on a host without it the dry run fails for the missing "+
				"directory; give that task a register and skip the write only where it would make the "+
				"directory, with when: not (ansible_check_mode and <register> is changed), or skip it "+
				"under --check everywhere with when: not ansible_check_mode (guard each task that reads "+
				"its result either way), never check_mode: false: a write is not run in a dry run")
		}
	}
	return findings
}

// innermostMadeDir is the made directory a dest is, or is below, that has the longest path, and
// of two with the same path the later task: a write is skipped where the directory nearest to
// it would be made, because making that one also makes any directory above it that is missing.
func innermostMadeDir(made []madeDir, dest string) (madeDir, bool) {
	var best madeDir
	found := false
	for _, dir := range made {
		if dest != dir.path && !strings.HasPrefix(dest, dir.path+"/") {
			continue
		}
		if !found || len(dir.path) >= len(best.path) {
			best, found = dir, true
		}
	}
	return best, found
}

// madeByRealDirTask is the directory a file task with state: directory makes, when it is made
// only in a simulation: not when the task has check_mode: false, which makes it for real.
func madeByRealDirTask(t uxTask) (madeDir, bool) {
	if t.module != "file" || runsInCheckMode(t) {
		return madeDir{}, false
	}
	if argText(t, "state") != "directory" {
		return madeDir{}, false
	}
	for _, key := range []string{"path", "dest", "name"} {
		if path := normalPath(argText(t, key)); path != "" {
			return madeDir{path: path, line: t.line(), register: argRegister(t)}, true
		}
	}
	return madeDir{}, false
}

// argText is the text of one argument of a task's module, or "" when it is not a plain scalar.
func argText(t uxTask, key string) string {
	args := t.moduleValue()
	if args == nil || args.Kind != yaml.MappingNode {
		return ""
	}
	v := mappingValue(args, key)
	if v == nil || v.Kind != yaml.ScalarNode {
		return ""
	}
	return strings.TrimSpace(v.Value)
}

// normalPath is a path as compared by the rule: no space inside {{ }}, no trailing slash.
func normalPath(p string) string {
	return strings.TrimRight(templateBraces.ReplaceAllString(strings.TrimSpace(p), "{{$1}}"), "/")
}

// argRegister is the name a task registers its result under, or "".
func argRegister(t uxTask) string {
	v := mappingValue(t.node, "register")
	if v == nil || v.Kind != yaml.ScalarNode {
		return ""
	}
	return strings.TrimSpace(v.Value)
}

// guardsWriteInto is whether a when of the writer, or of a block or play around it, is either
// the plain `not ansible_check_mode` (skip under --check everywhere) or names ansible_check_mode
// together with the register of the directory task the write goes below, which says the write
// is skipped only where --check leaves the directory unmade. A when that names ansible_check_mode
// with neither is not a guard for this directory.
func guardsWriteInto(t uxTask, dir madeDir) bool {
	for _, scope := range append([]*yaml.Node{t.node}, t.enclosing...) {
		w := mappingValue(scope, "when")
		if w == nil {
			continue
		}
		for _, item := range strings.Split(scalarText(w), "\n") {
			item = strings.TrimSpace(item)
			if item == "not ansible_check_mode" {
				return true
			}
			if dir.register != "" && strings.Contains(item, "ansible_check_mode") && strings.Contains(item, dir.register) {
				return true
			}
		}
	}
	return false
}

// guardedInCheckMode is whether a when of the task, or of a block or play around it, names
// ansible_check_mode, which says the author decided what a dry run does with the task.
func guardedInCheckMode(t uxTask) bool {
	for _, scope := range append([]*yaml.Node{t.node}, t.enclosing...) {
		if w := mappingValue(scope, "when"); w != nil && strings.Contains(scalarText(w), "ansible_check_mode") {
			return true
		}
	}
	return false
}
