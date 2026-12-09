package ansible

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// The system-write-without-become rule (CLAUDE/QA.md, "system-write-without-become"). A play runs
// as the connecting user unless become is on, so a task in it that writes a path only root may
// change, or gives a file to root, fails on every real run with "not writable" or "chown failed"
// (Plan 00286's forwarding shim to /usr/local/bin, in a become: false play, broke every install).
//
// The rule reports a task of a play, a block or a handler that does not run as root (become off
// for it after the play's, its blocks' and its own become, or a become_user other than root),
// whose module writes files (copy, template, file, lineinfile, ...) with a dest or path under a
// system tree, or with owner or group root. A task list outside a play (tasks/) is left to the
// play that imports it, which decides its become.

// ruleSystemWrite is the rule ID, printed with every finding and the anchor of its section.
const ruleSystemWrite = "system-write-without-become"

// fileWriteModules are the modules that create, change or remove the file their dest or path
// names.
var fileWriteModules = map[string]bool{
	"copy": true, "template": true, "file": true, "lineinfile": true, "blockinfile": true, "get_url": true,
	"unarchive": true, "ini_file": true, "replace": true, "git": true, "assemble": true,
}

// rootOnlyPath is a path under a tree only root may change. /tmp and /var/tmp are anyone's.
var rootOnlyPath = regexp.MustCompile(`^/(?:usr|etc|opt|boot|srv|root|bin|sbin|lib|lib64|var/(?:local|lib|cache|log|spool|opt))(?:/|$)`)

// systemWriteWithoutBecome returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in document order. A file that is not YAML has none: the other rules report it.
func systemWriteWithoutBecome(rel string, data []byte) []string {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var findings []string
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			if errors.Is(err, io.EOF) {
				return findings
			}
			return nil
		}
		for _, top := range doc.Content {
			if top.Kind != yaml.SequenceNode {
				continue
			}
			for _, play := range top.Content {
				if play.Kind == yaml.MappingNode && mappingValue(play, "hosts") != nil {
					findings = systemWriteTasks(play, applyPrivilege(play, privilege{vars: playVars(play)}), rel, findings)
				}
			}
		}
	}
}

// systemWriteTasks walks the task lists of a play or block.
func systemWriteTasks(m *yaml.Node, p privilege, rel string, findings []string) []string {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if !taskListKeys[m.Content[i].Value] || m.Content[i+1].Kind != yaml.SequenceNode {
			continue
		}
		for _, task := range m.Content[i+1].Content {
			if task.Kind == yaml.MappingNode {
				findings = systemWriteTask(task, p, rel, findings)
			}
		}
	}
	return findings
}

// systemWriteTask judges one task, or walks a block.
func systemWriteTask(task *yaml.Node, inherited privilege, rel string, findings []string) []string {
	p := applyPrivilege(task, inherited)
	if mappingValue(task, "block") != nil {
		return systemWriteTasks(task, p, rel, findings)
	}
	key := moduleOf(task)
	if p.root() || key == nil || !fileWriteModules[shortName(key.Value)] {
		return findings
	}
	args := moduleArgs(task, mappingValue(task, key.Value))
	target := scalarValue(args, "dest")
	if target == "" {
		target = scalarValue(args, "path")
	}
	const notRoot = " in a task that does not run as root (no become: true on the task, a block around it or " +
		"the play, or a become_user other than root), so the run fails there; add become: true to the task"
	at := rel + ":" + strconv.Itoa(key.Line) + ": " + ruleSystemWrite + ": "
	if resolved := p.resolve(target); rootOnlyPath.MatchString(resolved) {
		return append(findings, at+"writes "+resolved+", which only root may change,"+notRoot)
	}
	if scalarValue(args, "owner") == "root" || scalarValue(args, "group") == "root" {
		return append(findings, at+"sets owner or group root on "+target+", which only root may do,"+notRoot)
	}
	return findings
}
