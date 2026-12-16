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
// host-wide access, audit, boot, memory, power or update policy (policyunits.tsv). Installing,
// starting or enabling one turns that policy on; done by a play whose purpose is something else,
// the host's policy changes without anyone deciding it. play-vpn installed firewalld for one
// openvpn rule and play-lxc-install-config started it for one zone bind, so a host that had no
// firewall came up behind firewalld's default zone (issue 641).
//
// A file owns a policy unit only where the owner has recorded it in policyowners.tsv: a play's
// purpose cannot be read from its tasks, and an owner's decision is never an agent's to make,
// so the record lives in one table the owner reviews, not in the play. The rule reports, in a
// file that does not own the unit:
//   - a package task (any state but absent or removed) naming a package of policyunits.tsv,
//   - a systemd or service task (a handler too) that starts, restarts or enables a policy unit
//     (an enabled value that is a template counts as enabling);
//
// and, in a file that owns one, an owned unit whose enabled or masked state no unit task of the
// file sets. A literal name is judged, and one that reads the loop item, once per item of a
// literal loop list; any other template is not resolved.

// rulePolicyUnit is the rule ID, printed with every finding and the anchor of its section.
const rulePolicyUnit = "policy-unit-by-side-effect"

// policyUnitFix is the remedy every install or start finding ends with.
const policyUnitFix = "act only where it is already there (branch on a probe of it, or fail where the feature cannot " +
	"work without it); only the owner records a play as owning a policy unit, in src-go/qa/ansible/policyowners.tsv"

//go:embed policyunits.tsv
var policyUnitsTSV string

//go:embed policyowners.tsv
var policyOwnersTSV string

// policyUnitPackages maps each package of policyunits.tsv to the policy units it brings, in
// the table's order.
var policyUnitPackages = mustTable(parsePolicyUnits(policyUnitsTSV))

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

// policyOwners maps each file of policyowners.tsv to the policy units the owner recorded it as
// owning.
var policyOwners = mustTable(parsePolicyOwners(policyOwnersTSV, policyUnits))

//go:embed policygroups.tsv
var policyGroupsTSV string

// policyGroups maps each comps group or environment of policygroups.tsv (as a task names it,
// @group or @^environment) to its members there: packages of policyunits.tsv, or groups.
var policyGroups = mustTable(parsePolicyGroups(policyGroupsTSV, policyUnitPackages))

// unitStateModules set a unit's state and its enabled state.
var unitStateModules = map[string]bool{"systemd": true, "systemd_service": true, "service": true}

// startingStates are the unit states that leave a stopped unit running.
var startingStates = map[string]bool{"started": true, "restarted": true}

// mustTable is an embedded table; a malformed one is a defect of this package, which the table
// tests hold.
func mustTable(table map[string][]string, err error) map[string][]string {
	if err != nil {
		panic(err.Error())
	}
	return table
}

// parsePolicyUnits reads policyunits.tsv: "package<TAB>unit" rows, # comments and blank lines.
func parsePolicyUnits(text string) (map[string][]string, error) {
	table := map[string][]string{}
	err := tableRows(text, 2, func(fields []string) error {
		if slices.Contains(table[fields[0]], fields[1]) {
			return fmt.Errorf("repeats the row %s %s", fields[0], fields[1])
		}
		table[fields[0]] = append(table[fields[0]], fields[1])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("policyunits.tsv: %w", err)
	}
	return table, nil
}

// parsePolicyOwners reads policyowners.tsv: "file<TAB>unit<TAB>the owner's decision" rows, each
// unit one of units.
func parsePolicyOwners(text string, units map[string]bool) (map[string][]string, error) {
	table := map[string][]string{}
	err := tableRows(text, 3, func(fields []string) error {
		switch {
		case !units[fields[1]]:
			return fmt.Errorf("%s is not a policy unit of policyunits.tsv", fields[1])
		case slices.Contains(table[fields[0]], fields[1]):
			return fmt.Errorf("repeats the row %s %s", fields[0], fields[1])
		}
		table[fields[0]] = append(table[fields[0]], fields[1])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("policyowners.tsv: %w", err)
	}
	return table, nil
}

// parsePolicyGroups reads policygroups.tsv: "group<TAB>member" rows, each group named @group or
// @^environment and each member a package of packages or a group of the table itself.
func parsePolicyGroups(text string, packages map[string][]string) (map[string][]string, error) {
	table := map[string][]string{}
	err := tableRows(text, 2, func(fields []string) error {
		switch {
		case !strings.HasPrefix(fields[0], "@"):
			return fmt.Errorf("names %s, which is not a @group", fields[0])
		case slices.Contains(table[fields[0]], fields[1]):
			return fmt.Errorf("repeats the row %s %s", fields[0], fields[1])
		}
		table[fields[0]] = append(table[fields[0]], fields[1])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("policygroups.tsv: %w", err)
	}
	for group, members := range table {
		for _, member := range members {
			if packages[member] == nil && table[member] == nil {
				return nil, fmt.Errorf("policygroups.tsv: %s has the member %s, which is neither a package of "+
					"policyunits.tsv nor a group of this table", group, member)
			}
		}
	}
	return table, nil
}

// tableRows hands each row of a tab-separated table to row, after checking it has width
// non-empty fields; # comments and blank lines are skipped.
func tableRows(text string, width int, row func([]string) error) error {
	for i, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != width || slices.Contains(fields, "") {
			return fmt.Errorf("line %d is not %d tab-separated fields: %q", i+1, width, line)
		}
		if err := row(fields); err != nil {
			return fmt.Errorf("line %d %w", i+1, err)
		}
	}
	return nil
}

// policyUnitBySideEffect returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in line order, judged against the owners the owner recorded for rel. A file the YAML
// library cannot parse is skipped: command-always-changed reports it.
func policyUnitBySideEffect(rel string, data []byte) []string {
	return policyUnitFindings(rel, data, policyOwners[rel])
}

// policyUnitFindings is the rule over one file whose owned policy units are owns.
func policyUnitFindings(rel string, data []byte, owns []string) []string {
	docs := parsedDocs(data)
	if docs == nil {
		return nil
	}
	var tasks []uxTask
	for _, doc := range docs {
		for _, top := range doc.Content {
			tasks = append(tasks, policyTasks(top)...)
		}
	}
	owned := map[string]bool{}
	for _, unit := range owns {
		owned[unit] = true
	}
	type finding struct {
		line int
		text string
	}
	var found []finding
	decided := map[string]bool{}
	for _, t := range tasks {
		if why := sideEffect(t, owned, decided); why != "" {
			found = append(found, finding{t.moduleKey.Line, why + ", in a file the owner has not recorded as owning it; " + policyUnitFix})
		}
	}
	for _, unit := range owns {
		if !decided[unit] {
			found = append(found, finding{1, "the owner recorded this file as owning the policy unit " + unit +
				" (src-go/qa/ansible/policyowners.tsv), but no systemd or service task of it sets its enabled or masked " +
				"state; the file that owns a policy unit decides its boot state"})
		}
	}
	slices.SortStableFunc(found, func(a, b finding) int { return a.line - b.line })
	findings := make([]string, 0, len(found))
	for _, f := range found {
		findings = append(findings, fmt.Sprintf("%s:%d: %s: %s", rel, f.line, rulePolicyUnit, f.text))
	}
	return findings
}

// policyTasks is every task of a document's top-level list: each play's pre_tasks, tasks,
// post_tasks and handlers, and a task file's own tasks.
func policyTasks(top *yaml.Node) []uxTask {
	if top.Kind != yaml.SequenceNode {
		return nil
	}
	var tasks []uxTask
	for _, item := range top.Content {
		switch {
		case item.Kind != yaml.MappingNode || mappingValue(item, "import_playbook") != nil:
		case mappingValue(item, "hosts") == nil:
			flatten(&yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{item}}, false, &tasks)
		default:
			for _, key := range []string{keyPreTasks, tasksKey, keyPostTasks, "handlers"} {
				flattenUnder(mappingValue(item, key), item, false, &tasks)
			}
		}
	}
	return tasks
}

// sideEffect is why one task turns on a policy unit the file does not own, or "". It records
// in decided each unit whose enabled or masked state the task sets.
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
// words, once per loop item where a word is the item; none where a template is not resolved. A
// comps group or environment of policygroups.tsv stands for its members there, less those the
// task's exclude names.
func packageNames(t uxTask) []string {
	args := managedArgs(t)
	text := argWords(args, "name")
	items, literal := loopItems(t.node)
	if text == "" || !literal {
		return nil
	}
	excluded := map[string]bool{}
	for _, word := range packageWords(argWords(args, "exclude")) {
		excluded[word] = true
	}
	var out []string
	for _, item := range items {
		for _, word := range packageWords(withItem(text, item)) {
			out = append(out, groupMembers(word, excluded, map[string]bool{})...)
		}
	}
	return out
}

// argWords is the text of a task's argument key, or "".
func argWords(args []*yaml.Node, key string) string {
	for _, holder := range args {
		if v := mappingValue(holder, key); v != nil {
			return nodeText(v)
		}
	}
	return ""
}

// packageWords is the list items or comma-separated words of a package argument's text, less
// any that hold a template.
func packageWords(text string) []string {
	var out []string
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == ',' }) {
		if word = strings.TrimSpace(word); word != "" && !strings.Contains(word, "{{") {
			out = append(out, word)
		}
	}
	return out
}

// groupMembers is word itself, or, for a group of policygroups.tsv, its members' packages, less
// the excluded ones; seen stops a group being expanded twice.
func groupMembers(word string, excluded, seen map[string]bool) []string {
	if excluded[word] || seen[word] {
		return nil
	}
	members, group := policyGroups[word]
	if !group {
		return []string{word}
	}
	seen[word] = true
	var out []string
	for _, member := range members {
		out = append(out, groupMembers(member, excluded, seen)...)
	}
	return out
}
