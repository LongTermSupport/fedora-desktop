package ansible

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The probe-failure-permits rule (CLAUDE/QA.md, "probe-failure-permits"; issue #640). A probe
// run with failed_when: false or ignore_errors answers "I could not tell" when it fails, yet a
// when: whose top-level or holds a failure test on it treats that answer as one of the safe
// ones, so the task it gates runs exactly when the play knows least. play-podman ran podman
// system migrate, which stops every rootless container, when podman ps had failed or listed
// nothing.
//
// The rule reports a task, in a play's pre_tasks, tasks and post_tasks (blocks, rescues and
// always opened) or in a task list outside a play, that stops, removes or resets live state,
// whose own when: or an enclosing block's has, in a top-level or of one of its conditions, a
// failure test (rc != 0, rc > 0, is failed, .failed, is not succeeded, not ... is succeeded)
// on a register that a task of the same file probes with failed_when: false or ignore_errors.
// Live state: a command or shell running a stop, kill, rm, migrate, reset, prune or down of
// podman or docker, a stop, kill or disable of systemctl, or a recursive rm; a systemd or
// service task stopping or restarting a unit; a container module making a container absent or
// stopped; a file task making a path absent. Not reported: a failure test alone or in an and
// (a reaction to a known failure, not a failure read as "nothing found"); a gated task that
// installs, starts or reports; a package removal (reinstallable, no live state).

// ruleProbeFailurePermits is the rule ID, printed with every finding and the anchor of its section.
const ruleProbeFailurePermits = "probe-failure-permits"

// stopsLiveCommand is a command line that stops, removes or resets running work or data.
var stopsLiveCommand = regexp.MustCompile(`\b(?:podman|docker)(?:\s+compose)?\s+(?:system\s+(?:migrate|reset|prune)|` +
	`(?:container\s+|pod\s+|volume\s+)?(?:stop|kill|rm|rmi|prune|down))\b|` +
	`\bsystemctl\s+(?:--user\s+)?(?:stop|kill|disable)\b|\brm\s+-[a-zA-Z]*[rR]`)

// stopModules is each module whose state can stop or remove live work, with those states.
var stopModules = map[string]map[string]bool{
	"systemd":          {"stopped": true, "restarted": true},
	"systemd_service":  {"stopped": true, "restarted": true},
	"service":          {"stopped": true, "restarted": true},
	"podman_container": {"absent": true, "stopped": true},
	"docker_container": {"absent": true, "stopped": true},
	"podman_pod":       {"absent": true, "stopped": true, "killed": true},
	"file":             {"absent": true},
}

// probeFailurePermits returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in document order. A file the YAML library cannot parse is a finding.
func probeFailurePermits(rel string, data []byte) []string {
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
			return append(findings, rel+":"+line+": cannot be parsed as YAML, so its when: conditions cannot be judged: "+err.Error())
		}
		for _, top := range doc.Content {
			findings = append(findings, probeFailureFindings(rel, runTasks(top))...)
		}
	}
}

// probeFailureFindings is the rule's findings among one document's tasks.
func probeFailureFindings(rel string, tasks []uxTask) []string {
	probes := probeRegisters(tasks)
	var findings []string
	for _, t := range tasks {
		if !stopsLive(t) {
			continue
		}
		if reg := permittedFailure(t, probes); reg != "" {
			findings = append(findings, rel+":"+t.line()+": "+ruleProbeFailurePermits+": this task stops, removes or "+
				"resets live state, and its when: lets it run when the probe "+reg+" failed, which means the state is "+
				"unknown; fail the play on a failed probe (or make running anyway an explicit opt-in) and gate the task "+
				"on the probe having succeeded")
		}
	}
	return findings
}

// probeRegisters is the registers of the tasks that run as probes: failed_when false, or
// ignore_errors true.
func probeRegisters(tasks []uxTask) map[string]bool {
	probes := map[string]bool{}
	for _, t := range tasks {
		reg := scalarValue(t.node, "register")
		if reg == "" {
			continue
		}
		fw := mappingValue(t.node, "failed_when")
		if fw != nil && fw.Kind == yaml.ScalarNode {
			if value, plain := boolOf(fw); plain && !value {
				probes[reg] = true
			}
		}
		if ie := mappingValue(t.node, "ignore_errors"); ie != nil && constantTrue(ie) {
			probes[reg] = true
		}
	}
	return probes
}

// stopsLive is whether a task stops, removes or resets live state.
func stopsLive(t uxTask) bool {
	if t.module == "" || t.moduleKey == nil {
		return false
	}
	if t.module == modCommand || t.module == modShell {
		text := commandText(t.moduleValue())
		if text == "" {
			if args := mappingValue(t.node, "args"); args != nil {
				text = commandText(args)
			}
		}
		return stopsLiveCommand.MatchString(text)
	}
	states, ok := stopModules[t.module]
	if !ok {
		return false
	}
	return states[scalarValue(moduleArgs(t.node, t.moduleValue()), "state")]
}

// permittedFailure is the probe register whose failure the task's own when, or an enclosing
// block's, lets through as one side of a top-level or; "" when there is none.
func permittedFailure(t uxTask, probes map[string]bool) string {
	holders := append(append([]*yaml.Node{}, t.enclosing...), t.node)
	for _, h := range holders {
		w := mappingValue(h, "when")
		if w == nil {
			continue
		}
		conditions := []*yaml.Node{w}
		if w.Kind == yaml.SequenceNode {
			conditions = w.Content
		}
		for _, c := range conditions {
			if reg := orFailure(c, probes); reg != "" {
				return reg
			}
		}
	}
	return ""
}

// orFailure is the probe register one side of a condition's top-level or tests for failure;
// "" when the condition has no such or.
func orFailure(c *yaml.Node, probes map[string]bool) string {
	if c.Kind != yaml.ScalarNode {
		return ""
	}
	sides := splitTop(normaliseCondition(c.Value), "or")
	if len(sides) < 2 {
		return ""
	}
	for _, side := range sides {
		for reg := range probes {
			if failureTestOn(normaliseCondition(side), reg) {
				return reg
			}
		}
	}
	return ""
}

// failureTestOn is whether a normalised condition with no top-level or is a failure test on
// the register reg and nothing else.
func failureTestOn(s, reg string) bool {
	if len(splitTop(s, "and")) > 1 || len(splitTop(s, "or")) > 1 {
		return false
	}
	r := regexp.QuoteMeta(reg)
	failed := `^(?:` + r + rcRef + `\s*(?:!=|>)\s*0|` + r + `\s+is\s+failed|` + r + `\.failed|` +
		r + `\s+is\s+not\s+succeeded|not\s+` + r + `\s+is\s+succeeded)$`
	return regexp.MustCompile(failed).MatchString(strings.TrimSpace(s))
}
