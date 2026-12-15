package ansible

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Findings is what a scan found: the stdout lines of the violations in the order they were found,
// the recorded strings of each check, and how many playbooks the hygiene check examined.
type Findings struct {
	// Out is the violation lines as printed, in check order.
	Out                         []string
	FailFast, SelfRef, FactVars []string
	// GuessedUID is the guessed-uid-in-a-runtime-path findings, "<file>:<line>:<text>".
	GuessedUID []string
	// RegexBackref is the regex-backref-escape findings, "<file>:<line>: <why>".
	RegexBackref []string
	// RegexEscape is the regex-class-escape findings, "<file>:<line>: <why>".
	RegexEscape []string
	// RootUmask is the root-umask findings, "<file>:<line>: <why>".
	RootUmask []string
	// PlayUX is the play-UX findings, "<file>:<line>: <rule>: <why>" (playux.go).
	PlayUX []string
	// Sudoers is the sudoers-rule findings, "<file>:<line>: <why>".
	Sudoers                  []string
	Hygiene, Scope, Audience []Entry
	Playbooks                int
}

// Errors is how many violations there are.
func (f Findings) Errors() int {
	return len(f.FailFast) + len(f.Hygiene) + len(f.SelfRef) + len(f.Scope) + len(f.Audience) + len(f.FactVars) + len(f.GuessedUID) +
		len(f.RegexBackref) + len(f.RegexEscape) + len(f.RootUmask) + len(f.PlayUX) + len(f.Sudoers)
}

// Summary is the closing stdout lines: the tick naming every check that ran (from the
// catalogue, so none is left out), or the cross with the counts and the pointers.
func (f Findings) Summary(reportPath string) []string {
	if f.Errors() == 0 {
		return []string{fmt.Sprintf("✓ ansible: no violation of the %d checks (%s); %d playbook(s) have correct shebang+exec "+
			"(scoped to playbooks/ tasks/ vars/ environment/ roles/ — qa-ansible-syntax counts repo-wide and will be higher)",
			len(checkCatalogue), checkIDs(), f.Playbooks)}
	}
	counts := []struct {
		id string
		n  int
	}{
		{ruleFailFast, len(f.FailFast)},
		{ruleHygiene, len(f.Hygiene)},
		{ruleSelfRef, len(f.SelfRef)},
		{ruleScope, len(f.Scope)},
		{ruleAudience, len(f.Audience)},
		{ruleFactVar, len(f.FactVars)},
		{ruleGuessedUID, len(f.GuessedUID)},
		{ruleRegexBackref, len(f.RegexBackref)},
		{ruleRegexEscape, len(f.RegexEscape)},
		{ruleRootUmask, len(f.RootUmask)},
		{groupPlayUX, len(f.PlayUX)},
		{ruleSudoers, len(f.Sudoers)},
	}
	parts := make([]string, 0, len(counts))
	for _, c := range counts {
		parts = append(parts, strconv.Itoa(c.n)+" "+c.id)
	}
	return []string{
		fmt.Sprintf("✗ ansible: %d violation(s) — %s", f.Errors(), strings.Join(parts, ", ")),
		"  Hygiene fixer: ./scripts/make-playbooks-executable.bash",
		"  Details: jq '.failures[]' " + reportPath,
	}
}

// Entry is a violation of a whole file: the file and why.
type Entry struct {
	File, Why string
}

// String is the entry as the report's checks lists carry it, "<file> (<why>)".
func (e Entry) String() string { return e.File + " (" + e.Why + ")" }

func entryStrings(entries []Entry) []string {
	list := make([]string, 0, len(entries))
	for _, e := range entries {
		list = append(list, e.String())
	}
	return list
}

type jsonSummary struct {
	Total  int `json:"total"`
	Passed int `json:"passed"`
	Failed int `json:"failed"`
}

type jsonFailure struct {
	File   string `json:"file"`
	Type   string `json:"type"`
	Status string `json:"status"`
	Error  string `json:"error"`
}

type jsonChecks struct {
	FailFast     []string `json:"failFast"`
	Hygiene      []string `json:"hygiene"`
	SelfRef      []string `json:"selfRef"`
	Scope        []string `json:"scope"`
	Audience     []string `json:"audience"`
	FactVars     []string `json:"factVars"`
	GuessedUID   []string `json:"guessedUid"`
	RegexBackref []string `json:"regexBackref"`
	RegexEscape  []string `json:"regexEscape"`
	RootUmask    []string `json:"rootUmask"`
	PlayUX       []string `json:"playUx"`
	Sudoers      []string `json:"sudoersRule"`
}

type jsonReport struct {
	Type     string        `json:"type"`
	Status   string        `json:"status"`
	Summary  jsonSummary   `json:"summary"`
	Failures []jsonFailure `json:"failures"`
	Results  []string      `json:"results"`
	Checks   jsonChecks    `json:"checks"`
}

// failures is each violation as the report lists it, in stdout's order, its error naming its
// check by the ID its stdout line names and saying what the check reports (the catalogue's
// words, or the entry's own why for a whole-file check).
func (f Findings) failures() []jsonFailure {
	failures := []jsonFailure{}
	add := func(file, rule, why string) {
		failures = append(failures, jsonFailure{File: file, Type: "ansible", Status: "fail", Error: rule + ": " + why})
	}
	lines := func(rule string, list []string) {
		for _, entry := range list {
			add(entry, rule, checkWhat(rule))
		}
	}
	entries := func(rule string, list []Entry) {
		for _, entry := range list {
			add(entry.File, rule, entry.Why)
		}
	}
	lines(ruleFailFast, f.FailFast)
	entries(ruleHygiene, f.Hygiene)
	lines(ruleSelfRef, f.SelfRef)
	entries(ruleScope, f.Scope)
	entries(ruleAudience, f.Audience)
	lines(ruleFactVar, f.FactVars)
	lines(ruleGuessedUID, f.GuessedUID)
	lines(ruleRegexBackref, f.RegexBackref)
	lines(ruleRegexEscape, f.RegexEscape)
	lines(ruleRootUmask, f.RootUmask)
	for _, entry := range f.PlayUX {
		if m := findingRule.FindStringSubmatch(entry); m != nil {
			add(entry, m[1], checkWhat(m[1]))
		} else {
			add(entry, groupPlayUX, "a file that is not YAML cannot be judged")
		}
	}
	lines(ruleSudoers, f.Sudoers)
	return failures
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// JSON is the machine report, in the shape and formatting of the bash's `jq -n`.
func (f Findings) JSON() ([]byte, error) {
	total := f.Playbooks + 1
	status := "pass"
	if f.Errors() > 0 {
		status = "fail"
	}
	report := jsonReport{
		Type:     "ansible",
		Status:   status,
		Summary:  jsonSummary{Total: total, Passed: max(0, total-f.Errors()), Failed: f.Errors()},
		Failures: f.failures(),
		Results:  []string{},
		Checks: jsonChecks{
			FailFast: nonNil(f.FailFast), Hygiene: entryStrings(f.Hygiene), SelfRef: nonNil(f.SelfRef),
			Scope: entryStrings(f.Scope), Audience: entryStrings(f.Audience), FactVars: nonNil(f.FactVars),
			GuessedUID: nonNil(f.GuessedUID), RegexBackref: nonNil(f.RegexBackref), RegexEscape: nonNil(f.RegexEscape),
			RootUmask: nonNil(f.RootUmask), PlayUX: nonNil(f.PlayUX), Sudoers: nonNil(f.Sudoers),
		},
	}
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		return nil, fmt.Errorf("cannot encode the report: %w", err)
	}
	return body.Bytes(), nil
}
