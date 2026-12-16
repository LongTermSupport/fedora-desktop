package ansible

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The policy-unit-by-side-effect rule (CLAUDE/QA.md, "policy-unit-by-side-effect"). A policy
// unit is one Fedora's vendor preset (90-default.preset) enables at install and whose start
// filters, opens or exposes the host's network, lets another machine act on the host, or sets a
// host-wide access, audit, power or update policy (policyunits.tsv). Installing, starting or
// enabling one turns that policy on; done by a play whose purpose is something else, the host's
// policy changes without anyone deciding it. play-vpn installed firewalld for one openvpn rule
// and play-lxc-install-config started it for one zone bind, so a host that had no firewall came
// up behind firewalld's default zone (issue 641).
//
// Only a play that declares the unit in its vars.policy_units owns it, and it must decide the
// unit's boot state. The rule reports:
//   - a package task (any state but absent or removed) naming a package of policyunits.tsv,
//   - a systemd or service task (a handler too) that starts, restarts or enables a policy unit
//     (an enabled value that is a template counts as enabling),
//
// outside a play that declares that unit (a task file has no play, so it never owns one); and a
// declared unit that is not a policy unit, or whose enabled or masked state no unit task of the
// play sets. A literal name is judged, and one that reads the loop item, once per item of a
// literal loop list; any other template is not resolved.

// rulePolicyUnit is the rule ID, printed with every finding and the anchor of its section.
const rulePolicyUnit = "policy-unit-by-side-effect"

// policyUnitFix is the remedy every install or start finding ends with.
const policyUnitFix = "turn it on only in the play whose purpose is that policy, which declares it and sets its enabled " +
	"state; elsewhere act only where it is already there (branch on a probe of it, or fail where the feature cannot " +
	"work without it)"

//go:embed policyunits.tsv
var policyUnitsTSV string

// policyUnitPackages maps each package of policyunits.tsv to the policy units it brings, in
// the table's order.
var policyUnitPackages = mustPolicyUnits(policyUnitsTSV)

// policyUnits is the policy units themselves.
var policyUnits = func() map[string]bool {
	units := map[string]bool{}
	for _, brought := range policyUnitPackages {
		for _, unit := range brought {
			units[unit] = true
		}
	}
	return units
}()

// unitStateModules set a unit's state and its enabled state.
var unitStateModules = map[string]bool{"systemd": true, "systemd_service": true, "service": true}

// startingStates are the unit states that leave a stopped unit running.
var startingStates = map[string]bool{"started": true, "restarted": true}

// mustPolicyUnits is the embedded table; a malformed one is a defect of this package, which
// TestParsePolicyUnitsRefusesABadRow and the table test hold.
func mustPolicyUnits(text string) map[string][]string {
	table, err := parsePolicyUnits(text)
	if err != nil {
		panic("policyunits.tsv: " + err.Error())
	}
	return table
}

// parsePolicyUnits reads the table: "package<TAB>unit" rows, # comments and blank lines.
func parsePolicyUnits(text string) (map[string][]string, error) {
	table := map[string][]string{}
	for i, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 2 || fields[0] == "" || fields[1] == "" {
			return nil, fmt.Errorf("line %d is not package<TAB>unit: %q", i+1, line)
		}
		if slices.Contains(table[fields[0]], fields[1]) {
			return nil, fmt.Errorf("line %d repeats the row %s %s", i+1, fields[0], fields[1])
		}
		table[fields[0]] = append(table[fields[0]], fields[1])
	}
	return table, nil
}

// policyUnitBySideEffect returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", play by play. A file the YAML library cannot parse is skipped: command-always-changed
// reports it.
func policyUnitBySideEffect(rel string, data []byte) []string {
	var findings []string
	for _, doc := range parsedDocs(data) {
		for _, top := range doc.Content {
			if top.Kind != yaml.SequenceNode {
				continue
			}
			for _, item := range top.Content {
				findings = append(findings, policyUnitsOf(rel, item)...)
			}
		}
	}
	return findings
}

// policyUnitsOf judges one item of a document's top-level list: a play with its declaration,
// or a task of a task file, which declares nothing.
func policyUnitsOf(rel string, item *yaml.Node) []string {
	if item.Kind != yaml.MappingNode || mappingValue(item, "import_playbook") != nil {
		return nil
	}
	var tasks []uxTask
	var declared []*yaml.Node
	if mappingValue(item, "hosts") == nil {
		flatten(&yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{item}}, false, &tasks)
	} else {
		for _, key := range []string{keyPreTasks, tasksKey, keyPostTasks, "handlers"} {
			flattenUnder(mappingValue(item, key), item, false, &tasks)
		}
		if vars := mappingValue(item, "vars"); vars != nil && vars.Kind == yaml.MappingNode {
			if list := mappingValue(vars, "policy_units"); list != nil && list.Kind == yaml.SequenceNode {
				declared = list.Content
			}
		}
	}
	owned := map[string]bool{}
	for _, unit := range declared {
		owned[unit.Value] = true
	}
	type finding struct {
		line int
		text string
	}
	var found []finding
	decided := map[string]bool{}
	for _, t := range tasks {
		if why := sideEffect(t, owned, decided); why != "" {
			found = append(found, finding{t.moduleKey.Line, why + ", outside a play that declares it in vars.policy_units; " + policyUnitFix})
		}
	}
	for _, node := range declared {
		switch unit := node.Value; {
		case !policyUnits[unit]:
			found = append(found, finding{node.Line, "declares " + unit + ", which is not a policy unit " +
				"(src-go/qa/ansible/policyunits.tsv); declare only the policy units this play decides"})
		case !decided[unit]:
			found = append(found, finding{node.Line, "declares " + unit + ", but no systemd or service task of this " +
				"play sets its enabled or masked state; a play that owns a policy unit decides its boot state"})
		}
	}
	slices.SortStableFunc(found, func(a, b finding) int { return a.line - b.line })
	findings := make([]string, 0, len(found))
	for _, f := range found {
		findings = append(findings, fmt.Sprintf("%s:%d: %s: %s", rel, f.line, rulePolicyUnit, f.text))
	}
	return findings
}

// sideEffect is why one task turns on a policy unit the play has not declared, or "". It
// records in decided each unit whose enabled or masked state the task sets.
func sideEffect(t uxTask, owned, decided map[string]bool) string {
	args := managedArgs(t)
	if unitStateModules[t.module] {
		unit, starts := unitTask(args, decided)
		if policyUnits[unit] && starts && !owned[unit] {
			return "starts or enables the policy unit " + unit
		}
		return ""
	}
	if !packageModules[t.module] {
		return ""
	}
	if state := scalarArg(args, "state"); state == "absent" || state == "removed" {
		return ""
	}
	for _, pkg := range packageNames(t) {
		for _, unit := range policyUnitPackages[pkg] {
			if !owned[unit] {
				return "installs " + pkg + ", which brings the policy unit " + unit + " that Fedora's preset enables"
			}
		}
	}
	return ""
}

// unitTask is the unit a systemd or service task names and whether the task starts or enables
// it (an enabled value that is a template counts as enabling). It records the unit in decided
// when the task sets its enabled or masked state.
func unitTask(args []*yaml.Node, decided map[string]bool) (string, bool) {
	unit := unitName(scalarArg(args, "name"))
	starts := startingStates[scalarArg(args, "state")]
	for _, holder := range args {
		if v := mappingValue(holder, "enabled"); v != nil {
			decided[unit] = true
			value, literal := boolOf(v)
			starts = starts || value || !literal
		}
		if mappingValue(holder, "masked") != nil {
			decided[unit] = true
		}
	}
	return unit, starts
}

// unitName is a unit's name without its .service or .socket suffix.
func unitName(name string) string {
	return strings.TrimSuffix(strings.TrimSuffix(name, ".service"), ".socket")
}

// packageNames is each package a package task names: its name's list items or comma-separated
// words, once per loop item where a word is the item; none where a template is not resolved.
func packageNames(t uxTask) []string {
	var text string
	for _, holder := range managedArgs(t) {
		if v := mappingValue(holder, "name"); v != nil {
			text = nodeText(v)
			break
		}
	}
	items, literal := loopItems(t.node)
	if text == "" || !literal {
		return nil
	}
	var out []string
	for _, item := range items {
		for _, word := range strings.FieldsFunc(withItem(text, item), func(r rune) bool { return r == '\n' || r == ',' }) {
			if word = strings.TrimSpace(word); word != "" && !strings.Contains(word, "{{") {
				out = append(out, word)
			}
		}
	}
	return out
}
