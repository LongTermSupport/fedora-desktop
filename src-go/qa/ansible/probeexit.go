package ansible

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The probe-exit-read-as-answer rule (CLAUDE/QA.md, "probe-exit-read-as-answer"; issue #719).
// A probe run with failed_when: false or ignore_errors answers with its exit status, and a
// condition that reads that status two ways (success is one answer, any failure the other)
// takes a probe that could not run for the negative answer: rpm, grep, systemctl, dnf and gh
// all exit non-zero for their own failures too, and so do sudo and a missing program. The play
// then skips, removes or changes something on a reading nobody made.
//
// The rule reports a probe: a command, shell, raw or script task with a register and
// failed_when: false or ignore_errors: true, in a play's pre_tasks, tasks, post_tasks or
// handlers (blocks opened) or in a task list outside a play, whose rc (a loop's by index)
// another task's when, changed_when, failed_when, until or set_fact value, or an enclosing
// block's when, reads two ways (exitReading.twoWay), or whose stdout such a condition reads while
// none outside the probe's task reads its exit (exitReading.outputOnlyLine). Not reported: a probe whose exit some condition splits by an exact
// non-zero code (rc == 1, rc in [...]) or reads beside its stderr; a probe whose failure side a
// fail task's when, or whose success side an assert's that, stops the play; a condition whose top-level or
// puts the failure beside a wanted text missing from stdout ('1.2' not in r.stdout); and a probe
// read only in its own task, unless that task notifies a handler (its changed_when is then read).

// ruleProbeExitAnswer is the rule ID, printed with every finding and the anchor of its section.
const ruleProbeExitAnswer = "probe-exit-read-as-answer"

// probeExitModules is each module whose result is a program's exit status.
var probeExitModules = map[string]bool{modCommand: true, modShell: true, modRaw: true, "script": true}

// conditionKeys is each task or block key whose value is a condition Ansible evaluates.
var conditionKeys = []string{"when", "changed_when", "failed_when", "until"}

// notPrefixed is what may stand before a register's name in a condition: the start, or any
// character that cannot continue another name or attribute.
const notPrefixed = `(?:^|[^A-Za-z0-9_.])`

// probeExitReadAsAnswer returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in document order. A file the YAML library cannot parse is a finding.
func probeExitReadAsAnswer(rel string, data []byte) []string {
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
			return append(findings, rel+":"+line+": cannot be parsed as YAML, so its probes cannot be judged: "+err.Error())
		}
		for _, top := range doc.Content {
			findings = append(findings, probeExitFindings(rel, ruleTasks(top))...)
		}
	}
}

// exitCondition is one condition's normalised text and the line it is on.
type exitCondition struct {
	text string
	line int
}

// holderConditions is one task's or block's conditions.
type holderConditions struct {
	node       *yaml.Node
	conditions []exitCondition
}

// probeExitFindings is the rule's findings among one document's tasks.
func probeExitFindings(rel string, tasks []uxTask) []string {
	holders := conditionHolders(tasks)
	var asserted, failedOn []exitCondition
	for _, t := range tasks {
		switch t.module {
		case modAssert:
			if args := t.moduleValue(); args != nil && args.Kind == yaml.MappingNode {
				asserted = append(asserted, conditionsOf(mappingValue(args, "that"))...)
			}
		case modFail:
			failedOn = append(failedOn, conditionsOf(mappingValue(t.node, "when"))...)
		}
	}
	var findings []string
	for _, t := range tasks {
		reg := softProbeRegister(t)
		if reg == "" {
			continue
		}
		e := exitReads(reg)
		if e.excluded(holders, asserted, failedOn) {
			continue
		}
		line := e.twoWayLine(t.node, holders)
		if line == 0 {
			line = e.notifyingOwnReadLine(t.node)
		}
		if line > 0 {
			findings = append(findings, rel+":"+t.line()+": "+ruleProbeExitAnswer+": this probe runs with "+
				"failed_when: false or ignore_errors, and line "+strconv.Itoa(line)+" reads its exit two ways, so a "+
				"probe that could not run (the program or sudo failing, a file unreadable) gives the negative answer; "+
				"read only the program's own answer (its documented no code, with failed_when on any other, or "+
				"what it prints) and fail the play on every other exit")
		} else if line := e.outputOnlyLine(t.node, holders); line > 0 {
			findings = append(findings, rel+":"+t.line()+": "+ruleProbeExitAnswer+": this probe runs with "+
				"failed_when: false or ignore_errors, line "+strconv.Itoa(line)+" reads its output and no other task "+
				"reads its exit, so a probe that could not run prints nothing and gives the answer of an empty "+
				"output; fail the play on every exit but the program's own answers (failed_when) before reading "+
				"what it prints")
		}
	}
	return findings
}

// conditionHolders is every task and enclosing block of a document, each once, with its
// conditions; a play is not one.
func conditionHolders(tasks []uxTask) []holderConditions {
	seen := map[*yaml.Node]bool{}
	var holders []holderConditions
	add := func(n *yaml.Node) {
		if seen[n] || mappingValue(n, "hosts") != nil {
			return
		}
		seen[n] = true
		var cs []exitCondition
		for _, key := range conditionKeys {
			cs = append(cs, conditionsOf(mappingValue(n, key))...)
		}
		cs = append(cs, factValues(n)...)
		holders = append(holders, holderConditions{node: n, conditions: cs})
	}
	for _, t := range tasks {
		for _, b := range t.enclosing {
			add(b)
		}
		add(t.node)
	}
	return holders
}

// factValues is the values a set_fact task sets, each read as a condition: a fact set from a
// probe's exit carries the reading to every task that reads the fact.
func factValues(n *yaml.Node) []exitCondition {
	key := moduleOf(n)
	if key == nil || shortName(key.Value) != "set_fact" {
		return nil
	}
	args := moduleArgs(n, mappingValue(n, key.Value))
	if args == nil || args.Kind != yaml.MappingNode {
		return nil
	}
	var cs []exitCondition
	for i := 1; i < len(args.Content); i += 2 {
		cs = append(cs, conditionsOf(args.Content[i])...)
	}
	return cs
}

// conditionsOf is a condition value's conditions: a scalar, or each scalar of a list.
func conditionsOf(v *yaml.Node) []exitCondition {
	if v == nil {
		return nil
	}
	items := []*yaml.Node{v}
	if v.Kind == yaml.SequenceNode {
		items = v.Content
	}
	var cs []exitCondition
	for _, item := range items {
		if item.Kind == yaml.ScalarNode {
			cs = append(cs, exitCondition{text: normaliseCondition(item.Value), line: item.Line})
		}
	}
	return cs
}

// softProbeRegister is the register of a task that runs a program as a probe, whose failure
// does not fail the play; "" for any other task. A loop's register is one too: its results
// are read by index (exitReads).
func softProbeRegister(t uxTask) string {
	if !probeExitModules[t.module] {
		return ""
	}
	reg := scalarValue(t.node, "register")
	if reg == "" {
		return ""
	}
	if isFalse(mappingValue(t.node, "failed_when")) {
		return reg
	}
	if ie := mappingValue(t.node, "ignore_errors"); ie != nil && constantTrue(ie) {
		return reg
	}
	return ""
}

// exitReading is the patterns that read one register's exit status.
type exitReading struct {
	// twoWay is a test whose one side is success and other side any failure.
	twoWay *regexp.Regexp
	// split is a test of an exact non-zero code, or of membership in a list of codes.
	split *regexp.Regexp
	// stderr is a read of the register's stderr.
	stderr *regexp.Regexp
	// failureSide and successSide are a two-way test that holds on failure, and on success.
	failureSide, successSide *regexp.Regexp
	// failedAttr is the failed attribute read; a not before it makes it a success test.
	failedAttr *regexp.Regexp
	// wantedMissing is a wanted text tested missing from stdout.
	wantedMissing *regexp.Regexp
	// output is a read of the register's stdout.
	output *regexp.Regexp
	reg    string
}

// exitReads builds the patterns for the register reg.
func exitReads(reg string) exitReading {
	r := regexp.QuoteMeta(reg) + `(?:\.results\[\s*[0-9]+\s*\]|\[\s*['"]results['"]\s*\]\[\s*[0-9]+\s*\])?`
	rc := notPrefixed + `\(?` + r + rcRef + rcFilters + `\)?`
	rcAfter := `\(?` + r + rcRef
	failure := rc + `\s*(?:!=\s*0|>\s*0|>=\s*1)\b|\b(?:0\s*!=|0\s*<|1\s*<=)\s*` + rcAfter +
		`|` + notPrefixed + r + `\s+is\s+(?:failed|failure|not\s+(?:succeeded|success|successful))\b` +
		`|\bnot\s+\(?\s*` + r + rcRef + rcFilters + `\s*==\s*0\b`
	success := rc + `\s*(?:==\s*0|<=\s*0|<\s*1)\b|\b0\s*==\s*` + rcAfter +
		`|` + notPrefixed + r + `\s+is\s+(?:succeeded|success|successful|not\s+(?:failed|failure))\b` +
		`|\bnot\s+\(?\s*` + r + `\.failed\b|\bnot\s+` + r + `\s+is\s+failed\b`
	failedAttr := notPrefixed + r + `\.failed\b`
	return exitReading{
		twoWay:     regexp.MustCompile(failure + `|` + success + `|` + failedAttr),
		failedAttr: regexp.MustCompile(failedAttr),
		split: regexp.MustCompile(rc + `\s*==\s*[1-9][0-9]*\b|\b[1-9][0-9]*\s*==\s*` + rcAfter +
			`|` + rc + `\s+(?:not\s+)?in\b`),
		stderr:      regexp.MustCompile(notPrefixed + r + `(?:\.stderr|\[\s*['"]stderr['"]\s*\])`),
		failureSide: regexp.MustCompile(failure),
		successSide: regexp.MustCompile(success),
		wantedMissing: regexp.MustCompile(`\bnot\s+in\s+\(?` + r + `\.stdout(?:_lines)?\b|` + notPrefixed + `\(?` + r +
			`\.stdout(?:_lines)?(?:\s*\|\s*[a-z_]+(?:\([^()]*\))?)*\s*\)?\s*!=`),
		output: regexp.MustCompile(notPrefixed + r + `(?:\.stdout|\[\s*['"]stdout(?:_lines)?['"]\s*\])`),
		reg:    reg,
	}
}

// excluded is whether the register's exit is split by a code, read beside its stderr, or
// stopped on its failure side by a fail or assert.
func (e exitReading) excluded(holders []holderConditions, asserted, failedOn []exitCondition) bool {
	all := append(append([]exitCondition{}, asserted...), failedOn...)
	for _, h := range holders {
		all = append(all, h.conditions...)
	}
	for _, c := range all {
		if e.split.MatchString(c.text) || e.stderr.MatchString(c.text) {
			return true
		}
	}
	for _, c := range failedOn {
		if e.holdsOnFailure(c.text) {
			return true
		}
	}
	for _, c := range asserted {
		if e.successSide.MatchString(c.text) {
			return true
		}
	}
	return false
}

// holdsOnFailure is whether a condition holds a test that is true when the probe failed: a
// failure-side test, or the failed attribute read with no not before it.
func (e exitReading) holdsOnFailure(text string) bool {
	if e.failureSide.MatchString(text) {
		return true
	}
	for _, at := range e.failedAttr.FindAllStringIndex(text, -1) {
		if !strings.HasSuffix(strings.TrimRight(text[:at[0]+1], " ("), "not") {
			return true
		}
	}
	return false
}

// twoWayLine is the line of the first condition outside the probe's own task that reads its
// exit two ways; 0 when none does.
func (e exitReading) twoWayLine(probe *yaml.Node, holders []holderConditions) int {
	for _, h := range holders {
		if h.node == probe {
			continue
		}
		for _, c := range h.conditions {
			if e.twoWay.MatchString(c.text) && !e.sameActionForUnwanted(c.text) {
				return c.line
			}
		}
	}
	return 0
}

// notifyingOwnReadLine is the line of the probe's own changed_when that reads its exit two
// ways when the probe notifies a handler, which then runs on that reading; 0 otherwise.
func (e exitReading) notifyingOwnReadLine(probe *yaml.Node) int {
	if mappingValue(probe, "notify") == nil {
		return 0
	}
	for _, c := range conditionsOf(mappingValue(probe, "changed_when")) {
		if e.twoWay.MatchString(c.text) && !e.sameActionForUnwanted(c.text) {
			return c.line
		}
	}
	return 0
}

// outputOnlyLine is the line of the first condition outside the probe's own task that reads its
// stdout, when no condition outside that task reads its exit at all; 0 otherwise. A probe that
// could not run prints nothing, so its failure takes the answer an empty output gives.
func (e exitReading) outputOnlyLine(probe *yaml.Node, holders []holderConditions) int {
	line := 0
	for _, h := range holders {
		if h.node == probe {
			continue
		}
		for _, c := range h.conditions {
			if e.twoWay.MatchString(c.text) {
				return 0
			}
			if line == 0 && e.output.MatchString(c.text) {
				line = c.line
			}
		}
	}
	return line
}

// sameActionForUnwanted is whether a condition's top-level or puts the probe's failure beside a
// wanted text missing from its stdout: every answer but the wanted one takes the same action.
func (e exitReading) sameActionForUnwanted(text string) bool {
	sides := splitTop(text, "or")
	if len(sides) < 2 {
		return false
	}
	var failed, missing bool
	for _, side := range sides {
		side = normaliseCondition(side)
		switch {
		case failureTestOn(side, e.reg):
			failed = true
		case e.wantedMissing.MatchString(side) && len(splitTop(side, "and")) == 1:
			missing = true
		}
	}
	return failed && missing
}
