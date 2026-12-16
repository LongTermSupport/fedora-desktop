package ansible

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
// failure test (failureTestPattern) on a register that a task of the same file probes with
// failed_when: false or ignore_errors, or that only another file registers and probes. Live
// state: a command or shell that stopsLiveCommand matches; a module whose state stopModules
// lists, a unit masked, or a reboot. Not reported: a failure test alone or in an and (a
// reaction to a known failure, not a failure read as "nothing found"); a gated task that
// installs, starts or reports; a package removal (reinstallable, no live state).

// ruleProbeFailurePermits is the rule ID, printed with every finding and the anchor of its section.
const ruleProbeFailurePermits = "probe-failure-permits"

// stopsLiveCommand is a command line that stops, removes or resets running work or data: a
// container engine's stop, kill, removal, prune or reset of any object; a signal to a process
// (not kill -0, which only asks); a systemctl verb that stops, masks or reboots, flags allowed
// before it; a libvirt domain or LXC container stopped or deleted; the machine rebooted or shut
// down; any rm.
var stopsLiveCommand = regexp.MustCompile(
	`\b(?:(?:podman|docker|nerdctl)(?:\s+compose)?|(?:podman|docker)-compose)\s+(?:system\s+(?:migrate|reset|prune)|` +
		`(?:(?:container|pod|volume|image|network|machine|secret)\s+)?(?:stop|kill|restart|rm|rmi|prune|down|reset))\b|` +
		`\b(?:pkill|killall)\b|\bkill\s+(?:-s\s+\S+\s+|-[1-9A-Za-z]\S*\s+)*[0-9$%"'{]|` +
		`\bsystemctl\s+(?:-\S+\s+)*(?:stop|kill|restart|try-restart|reload-or-restart|disable|mask|isolate|` +
		`reboot|poweroff|halt|kexec)\b|` +
		`\bvirsh\s+(?:destroy|undefine|shutdown|reboot|reset)\b|\blxc\s+(?:stop|delete|restart)\b|` +
		`\blxc-(?:stop|destroy)\b|(?:^|[;&|(]\s*|\bsudo\s+)(?:reboot|shutdown|poweroff|halt)\b|\brm\s`)

// stopsLiveScript is whether a command or shell task's text stops, removes or resets live
// state.
func stopsLiveScript(text string) bool {
	return stopsLiveCommand.MatchString(text)
}

// stopModules is each module whose state can stop or remove live work, with those states.
var stopModules = map[string]map[string]bool{
	"systemd":           {"stopped": true, "restarted": true},
	"systemd_service":   {"stopped": true, "restarted": true},
	"service":           {"stopped": true, "restarted": true},
	"podman_container":  {"absent": true, "stopped": true},
	"docker_container":  {"absent": true, "stopped": true},
	"podman_pod":        {"absent": true, "stopped": true, "killed": true},
	"podman_volume":     {"absent": true},
	"docker_volume":     {"absent": true},
	"podman_image":      {"absent": true},
	"docker_image":      {"absent": true},
	"podman_network":    {"absent": true},
	"docker_network":    {"absent": true},
	"podman_play":       {"absent": true},
	"docker_compose_v2": {"absent": true, "stopped": true, "restarted": true},
	"lxc_container":     {"absent": true, "stopped": true, "restarted": true, "frozen": true},
	"virt":              {"destroyed": true, "shutdown": true, "paused": true},
	"file":              {"absent": true},
}

// alwaysStops is each module that stops live work whatever its arguments.
var alwaysStops = map[string]bool{"reboot": true}

// masksUnit is the modules whose masked: true stops a unit from running.
var masksUnit = map[string]bool{"systemd": true, "systemd_service": true}

// rcFilters is the filters a failure test may pipe a value through without changing what it
// tests: int, bool, and default (d) with any fallback.
const rcFilters = `(?:\s*\|\s*(?:int|bool|default\([^()]*\)|d\([^()]*\)))*`

// failureTestPattern is a failure test on one register, %[1]s being its quoted name and %[2]s
// the rc reference: rc compared above zero or equal to a non-zero code, on either side, rc not
// in [0], a negated rc == 0, or the failed/failure and succeeded/success/successful tests.
const failureTestPattern = `^(?:\(?%[1]s%[2]s` + rcFilters + `\)?\s*` +
	`(?:!=\s*0|>\s*0|>=\s*1|==\s*[1-9][0-9]*|not\s+in\s+\[\s*0\s*\])|` +
	`(?:0\s*(?:!=|<)|1\s*<=|[1-9][0-9]*\s*==)\s*\(?%[1]s%[2]s` + rcFilters + `\)?|` +
	`not\s+\(?\s*%[1]s%[2]s` + rcFilters + `\s*==\s*0\s*\)?|` +
	`%[1]s\s+is\s+(?:failed|failure)|\(?%[1]s\.failed` + rcFilters + `\)?(?:\s*==\s*(?:true|True))?|` +
	`%[1]s\s+is\s+not\s+(?:succeeded|success|successful)|not\s+%[1]s\s+is\s+(?:succeeded|success|successful))$`

// probeFailurePermits returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in document order. elsewhere is the registers other files probe, used for a register
// this file never registers. A file the YAML library cannot parse is a finding.
func probeFailurePermits(rel string, data []byte, elsewhere map[string]bool) []string {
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
			findings = append(findings, probeFailureFindings(rel, runTasks(top), elsewhere)...)
		}
	}
}

// fileProbeRegisters is the registers the tasks of one YAML file probe; a file that does not
// parse has none (its parse failure is that file's own finding).
func fileProbeRegisters(data []byte) map[string]bool {
	probes := map[string]bool{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc yaml.Node
		if dec.Decode(&doc) != nil {
			return probes
		}
		for _, top := range doc.Content {
			for reg := range probeRegisters(runTasks(top)) {
				probes[reg] = true
			}
		}
	}
}

// probeRegistersByFile is, for each YAML file the scan reads, the registers its tasks probe.
func probeRegistersByFile(fsys fs.FS, dirs []string) (map[string]map[string]bool, error) {
	byFile := map[string]map[string]bool{}
	for _, dir := range dirs {
		files, err := yamlFiles(fsys, dir, true)
		if err != nil {
			return nil, err
		}
		for _, rel := range files {
			data, err := fs.ReadFile(fsys, rel)
			if err != nil {
				return nil, fmt.Errorf("a file could not be read: %w", err)
			}
			byFile[rel] = fileProbeRegisters(data)
		}
	}
	return byFile, nil
}

// probesElsewhere is the registers that files other than rel probe.
func probesElsewhere(byFile map[string]map[string]bool, rel string) map[string]bool {
	elsewhere := map[string]bool{}
	for file, regs := range byFile {
		if file == rel {
			continue
		}
		for reg := range regs {
			elsewhere[reg] = true
		}
	}
	return elsewhere
}

// probeFailureFindings is the rule's findings among one document's tasks.
func probeFailureFindings(rel string, tasks []uxTask, elsewhere map[string]bool) []string {
	probes := probeRegisters(tasks)
	registered := map[string]bool{}
	for _, t := range tasks {
		if reg := scalarValue(t.node, "register"); reg != "" {
			registered[reg] = true
		}
	}
	for reg := range elsewhere {
		if !registered[reg] {
			probes[reg] = true
		}
	}
	facts := failureFacts(tasks, probes)
	var findings []string
	for _, t := range tasks {
		if !stopsLive(t) {
			continue
		}
		if reg := permittedFailure(t, probes, facts); reg != "" {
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

// failureFacts is each fact a set_fact derives from a probe's failure (a value whose top-level
// or has a failure test on a probe), mapped to that probe: the fact is true when the probe
// failed, so a when: that needs it true lets the failure through.
func failureFacts(tasks []uxTask, probes map[string]bool) map[string]string {
	facts := map[string]string{}
	for _, t := range tasks {
		if t.module != "set_fact" {
			continue
		}
		args := moduleArgs(t.node, t.moduleValue())
		if args == nil || args.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(args.Content); i += 2 {
			value := args.Content[i+1]
			if value.Kind != yaml.ScalarNode {
				continue
			}
			expr := strings.TrimSpace(value.Value)
			expr = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(expr, "{{"), "}}"))
			if reg := orFailure(&yaml.Node{Kind: yaml.ScalarNode, Value: expr}, probes); reg != "" {
				facts[args.Content[i].Value] = reg
			}
		}
	}
	return facts
}

// factGate is the probe behind a failure fact that a condition needs true (the fact, or the
// fact | bool, as one side of its top-level or or one term of a side's and); "" when none.
func factGate(c *yaml.Node, facts map[string]string) string {
	if c.Kind != yaml.ScalarNode || len(facts) == 0 {
		return ""
	}
	for _, side := range splitTop(normaliseCondition(c.Value), "or") {
		for _, term := range splitTop(normaliseCondition(side), "and") {
			term = strings.TrimSpace(normaliseCondition(term))
			if m := factTerm.FindStringSubmatch(term); m != nil && facts[m[1]] != "" {
				return facts[m[1]]
			}
		}
	}
	return ""
}

// factTerm is a bare variable, or one piped through bool and default (d), which a when: reads
// as true or false.
var factTerm = regexp.MustCompile(`^\(?([A-Za-z_][A-Za-z0-9_]*)(?:\s*\|\s*(?:bool|default\([^()]*\)|d\([^()]*\)))*\)?$`)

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
		return stopsLiveScript(text)
	}
	if alwaysStops[t.module] {
		return true
	}
	args := moduleArgs(t.node, t.moduleValue())
	if masksUnit[t.module] {
		if m := mappingValue(args, "masked"); m != nil && constantTrue(m) {
			return true
		}
	}
	return stopModules[t.module][scalarValue(args, "state")]
}

// permittedFailure is the probe register whose failure the task's own when, or an enclosing
// block's, lets through, as one side of a top-level or or through a failure fact; "" when
// there is none.
func permittedFailure(t uxTask, probes map[string]bool, facts map[string]string) string {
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
			if reg := factGate(c, facts); reg != "" {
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
	failed := fmt.Sprintf(failureTestPattern, regexp.QuoteMeta(reg), rcRef)
	return regexp.MustCompile(failed).MatchString(strings.TrimSpace(s))
}
