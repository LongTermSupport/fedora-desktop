package ansible

import "strings"

// The policy-unit-by-side-effect rule (CLAUDE/QA.md, "policy-unit-by-side-effect"). Some packages
// bring a unit that Fedora's vendor preset (90-default.preset) enables at install, and that unit
// changes the host's network exposure (sshd, avahi-daemon, pluto) or imposes a host-wide access,
// login, audit or power policy (firewalld, sssd, auditd, tuned, power-profiles-daemon) from the
// next boot. A play that installs one
// for a narrower need, and never sets the unit's enabled state, changes the host's policy without
// anyone deciding it: play-vpn installed firewalld for one openvpn rule, so a host that had no
// firewall booted into firewalld's default zone (issue 641).
//
// The rule reports a package task (dnf, dnf5, package, yum; any state but absent or removed)
// that names one of policyUnitPackages, in a file with no systemd or service task that sets that
// unit's enabled or masked (true or false: either is a decision). A literal name is judged, and one that
// reads the loop item, once per item of a literal loop list; any other template is not resolved.
// The list is the preset's enabled policy units; a new one is added to it.

// rulePolicyUnit is the rule ID, printed with every finding and the anchor of its section.
const rulePolicyUnit = "policy-unit-by-side-effect"

// policyUnitPackages maps each package to the unit Fedora's preset enables when it is installed:
// the package that ships the unit, and each Fedora 44 package that requires it (mdapi's reverse
// requires, plus nss-mdns's rich dependency on avahi, which that query does not list).
var policyUnitPackages = map[string]string{
	"firewalld":                       "firewalld",
	"openssh-server":                  "sshd",
	"cephadm":                         "sshd",
	"audit":                           "auditd",
	"lynis":                           "auditd",
	"power-profiles-daemon":           "power-profiles-daemon",
	"tuned":                           "tuned",
	"tuned-gtk":                       "tuned",
	"tuned-switcher":                  "tuned",
	"tuned-utils":                     "tuned",
	"tuned-utils-systemtap":           "tuned",
	"tuned-profiles-atomic":           "tuned",
	"tuned-profiles-compat":           "tuned",
	"tuned-profiles-cpu-partitioning": "tuned",
	"tuned-profiles-mssql":            "tuned",
	"tuned-profiles-nfv":              "tuned",
	"tuned-profiles-nfv-guest":        "tuned",
	"tuned-profiles-nfv-host":         "tuned",
	"tuned-profiles-openshift":        "tuned",
	"tuned-profiles-oracle":           "tuned",
	"tuned-profiles-postgresql":       "tuned",
	"tuned-profiles-realtime":         "tuned",
	"tuned-profiles-sap":              "tuned",
	"tuned-profiles-sap-hana":         "tuned",
	"tuned-profiles-spectrumscale":    "tuned",
	"tuned-ppd":                       "tuned-ppd",
	"avahi":                           "avahi-daemon",
	"avahi-dnsconfd":                  "avahi-daemon",
	"avahi-tools":                     "avahi-daemon",
	"avahi-ui-tools":                  "avahi-daemon",
	"nss-mdns":                        "avahi-daemon",
	"cups-filters-driverless":         "avahi-daemon",
	"cups-ipptool":                    "avahi-daemon",
	"cups-printerapp":                 "avahi-daemon",
	"lprint":                          "avahi-daemon",
	"nvme-stas":                       "avahi-daemon",
	"shairport-sync":                  "avahi-daemon",
	"spice-webdavd":                   "avahi-daemon",
	"systemtap-testsuite":             "avahi-daemon",
	"libreswan":                       "pluto",
	"sssd":                            "sssd",
}

// unitStateModules set a unit's state and its enabled state.
var unitStateModules = map[string]bool{"systemd": true, "systemd_service": true, "service": true}

// policyUnitBySideEffect returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in document order. A file the YAML library cannot parse is skipped:
// command-always-changed reports it.
func policyUnitBySideEffect(rel string, data []byte) []string {
	var tasks []uxTask
	for _, doc := range parsedDocs(data) {
		for _, top := range doc.Content {
			tasks = append(tasks, runTasks(top)...)
		}
	}
	owned := unitsWithEnabled(tasks)
	var findings []string
	for _, t := range tasks {
		if !packageModules[t.module] {
			continue
		}
		state := scalarArg(managedArgs(t), "state")
		if state == "absent" || state == "removed" {
			continue
		}
		for _, pkg := range packageNames(t) {
			unit, policy := policyUnitPackages[pkg]
			if !policy || owned[unit] {
				continue
			}
			findings = append(findings, rel+":"+t.line()+": "+rulePolicyUnit+": installs "+pkg+", which brings the unit "+unit+
				" that Fedora's preset enables at boot, and nothing in this file sets that unit's enabled state, so the "+
				"host's policy changes at the next boot without anyone deciding it; install it only in the play that "+
				"owns that policy and sets the unit's enabled state, or act only where it is already installed")
			break
		}
	}
	return findings
}

// unitsWithEnabled is the units, without a .service suffix, that a systemd or service task sets
// the enabled state of.
func unitsWithEnabled(tasks []uxTask) map[string]bool {
	owned := map[string]bool{}
	for _, t := range tasks {
		if !unitStateModules[t.module] {
			continue
		}
		args := managedArgs(t)
		enabled := false
		for _, holder := range args {
			if mappingValue(holder, "enabled") != nil || mappingValue(holder, "masked") != nil {
				enabled = true
			}
		}
		if name := scalarArg(args, "name"); enabled && name != "" {
			owned[strings.TrimSuffix(name, ".service")] = true
		}
	}
	return owned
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
