package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// policyUnitFixtureDir is the repository's fixtures for policy-unit-by-side-effect.
var policyUnitFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-policy-unit-by-side-effect")

// policyRepoFS is the repository, from which the rule reads the unit files tasks copy.
var policyRepoFS = os.DirFS(filepath.Join("..", "..", ".."))

func TestPolicyUnitBySideEffectReadsAUnitFilesDependencies(t *testing.T) {
	unitFS := fstest.MapFS{
		"files/a.service":                 {Data: []byte("[Unit]\nAfter=sshd.service\nRequires=docker.service\n")},
		"files/b.service":                 {Data: []byte("[Unit]\nAfter=sshd.service\nPartOf=docker.service\n")},
		"files/c.socket.j2":               {Data: []byte("[Unit]\nBindsTo=firewalld.service other.service\n")},
		"files/d.service.d/override.conf": {Data: []byte("[Unit]\nWants=sshd.service\n")},
		"files/e.timer":                   {Data: []byte("[Timer]\nUnit=firewalld.service\n")},
		"files/f.service":                 {Data: []byte("[Unit]\nOnFailure=sshd.service\n")},
		"files/g.service":                 {Data: []byte("[Install]\nAlso=sshd.service\n")},
		"files/h.service":                 {Data: []byte("[Unit]\nWants = sshd.service\n")},
		"files/other.conf":                {Data: []byte("Wants=sshd.service\n")},
		"files/agents.slice.j2":           {Data: []byte("[Unit]\nWants=sshd.service\n")},
		"files/x.d/y.service.d/z.conf":    {Data: []byte("[Unit]\nWants=sshd.service\n")},
	}
	for task, want := range map[string]string{
		"- ansible.builtin.copy:\n    dest: /x\n    content: |\n      [Unit]\n      Wants=sshd.service\n":                                                               "with Wants=sshd.service",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/a.service'\n    dest: /x\n":                                                                            "with Requires=docker.service",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/b.service'\n    dest: /x\n":                                                                            "",
		"- ansible.builtin.template:\n    src: '{{ root_dir }}/files/c.socket.j2'\n    dest: /x\n":                                                                      "enables the policy unit firewalld",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/gone.service'\n    dest: /x\n":                                                                         "could not be read",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/d.service.d/override.conf'\n    dest: /x\n":                                                            "with Wants=sshd.service",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/e.timer'\n    dest: /x\n":                                                                              "with Unit=firewalld.service",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/f.service'\n    dest: /x\n":                                                                            "with OnFailure=sshd.service",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/g.service'\n    dest: /x\n":                                                                            "with Also=sshd.service",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/h.service'\n    dest: /x\n":                                                                            "with Wants=sshd.service",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/other.conf'\n    dest: /x\n":                                                                           "",
		"- ansible.builtin.template:\n    src: '{{ root_dir }}/files/agents.slice.j2'\n    dest: /x\n":                                                                  "with Wants=sshd.service",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/x.d/y.service.d/z.conf'\n    dest: /x\n":                                                               "with Wants=sshd.service",
		"- ansible.builtin.file:\n    src: /usr/lib/systemd/system/sshd.service\n    dest: /etc/systemd/system/multi-user.target.wants/sshd.service\n    state: link\n": "enables the policy unit sshd",
		"- ansible.builtin.file:\n    path: /etc/systemd/system/multi-user.target.wants/sshd.service\n    state: absent\n":                                              "",
		"- ansible.builtin.file:\n    src: /x\n    dest: /etc/systemd/system/multi-user.target.wants/mine.service\n    state: link\n":                                   "",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/dir/'\n    dest: /x\n":                                                                                 "",
		"- ansible.builtin.copy:\n    dest: /x\n    content: \"After=sshd.service\\n\"\n":                                                                               "",
	} {
		got := policyUnitBySideEffect("t.yml", []byte(task), unitFS)
		switch {
		case want == "" && len(got) != 0:
			t.Errorf("for\n%s\nwant nothing, got %q", task, got)
		case want != "" && (len(got) != 1 || !strings.Contains(got[0], want)):
			t.Errorf("for\n%s\nwant one finding with %q, got %q", task, want, got)
		}
	}
}

func TestPolicyUnitBySideEffectReadsEverySpellingOfAStart(t *testing.T) {
	for task, want := range map[string]bool{
		"- ansible.builtin.systemd:\n    name: firewalld\n    state: reloaded\n":       true,
		"- ansible.builtin.systemd:\n    name: firewalld\n    state: '{{ wanted }}'\n": true,
		"- ansible.builtin.systemd:\n    unit: firewalld\n    state: started\n":        true,
		"- ansible.builtin.service:\n    service: sshd\n    enabled: true\n":           true,
		"- ansible.builtin.dnf:\n    pkg: firewalld\n":                                 true,
		"- ansible.builtin.sysvinit:\n    name: sshd\n    enabled: true\n":             true,
		"- ansible.builtin.systemd:\n    unit: firewalld\n    state: stopped\n":        false,
	} {
		if got := policyUnitBySideEffect("t.yml", []byte(task), policyRepoFS); (len(got) == 1) != want {
			t.Errorf("for\n%s\nwant a finding %v, got %q", task, want, got)
		}
	}
}

func TestPolicyUnitBySideEffectExpandsALiteralLoopForUnits(t *testing.T) {
	unitFS := fstest.MapFS{
		"files/units/pull.service": {Data: []byte("[Unit]\nWants=sshd.service\n")},
		"files/units/mine.service": {Data: []byte("[Unit]\nAfter=sshd.service\n")},
	}
	for task, want := range map[string]string{
		"- ansible.builtin.systemd:\n    name: '{{ item }}'\n    state: started\n  loop: [mine, sshd]\n":                                                    "starts or enables the policy unit sshd",
		"- ansible.builtin.systemd:\n    name: '{{ item.unit }}'\n    enabled: true\n  loop:\n    - unit: firewalld\n":                                      "the policy unit firewalld",
		"- ansible.builtin.file:\n    src: /x\n    dest: /etc/systemd/system/multi-user.target.wants/{{ item }}\n    state: link\n  loop: [sshd.service]\n": "enables the policy unit sshd",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/units/{{ item }}'\n    dest: /x\n  loop: [mine.service, pull.service]\n":                   "with Wants=sshd.service",
		"- ansible.builtin.copy:\n    src: '{{ root_dir }}/files/units/{{ item }}'\n    dest: /x\n  loop: [mine.service]\n":                                 "",
		"- ansible.builtin.systemd:\n    name: '{{ item }}'\n    state: started\n  loop: '{{ units }}'\n":                                                   "",
		"- ansible.builtin.systemd:\n    name: '{{ item }}'\n    state: stopped\n  loop: [sshd]\n":                                                          "",
	} {
		got := policyUnitBySideEffect("t.yml", []byte(task), unitFS)
		switch {
		case want == "" && len(got) != 0:
			t.Errorf("for\n%s\nwant nothing, got %q", task, got)
		case want != "" && (len(got) != 1 || !strings.Contains(got[0], want)):
			t.Errorf("for\n%s\nwant one finding with %q, got %q", task, want, got)
		}
	}
}

func TestPolicyUnitBySideEffectRecordsEveryLoopItemsDecision(t *testing.T) {
	task := []byte("- ansible.builtin.systemd:\n    name: '{{ item }}'\n    enabled: true\n  loop: [sshd, firewalld]\n")
	got := policyUnitFindings("t.yml", task, []string{"firewalld"}, policyRepoFS)
	if len(got) != 1 || !strings.Contains(got[0], "starts or enables the policy unit sshd") {
		t.Errorf("want only the sshd finding, got %q", got)
	}
}

func readPolicyUnitFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(policyUnitFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestPolicyUnitBySideEffectProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readPolicyUnitFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 10 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := policyUnitBySideEffect("flagged.yml", body, policyRepoFS)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestPolicyUnitBySideEffectIsSilentOnTheCleanFixtureItOwns(t *testing.T) {
	body := readPolicyUnitFixture(t, "clean.yml")
	findings := policyUnitFindings("clean.yml", body, []string{"firewalld", "tuned-ppd", "sshd"}, policyRepoFS)
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
	if unowned := policyUnitFindings("clean.yml", body, nil, policyRepoFS); len(unowned) != 4 {
		t.Fatalf("with no owner recorded, the clean fixture's 4 owned installs and starts must be reported, got:\n%s",
			strings.Join(unowned, "\n"))
	}
}

func TestPolicyUnitBySideEffectNamesThePackageAndUnit(t *testing.T) {
	list := "- ansible.builtin.dnf:\n    name: [wireguard-tools, firewalld]\n"
	got := policyUnitBySideEffect("tasks/x.yml", []byte(list), policyRepoFS)
	want := []string{"tasks/x.yml:1: " + rulePolicyUnit + ": installs firewalld, which brings the policy unit " +
		"firewalld that Fedora's preset enables, in a file not recorded as owning it; " + policyUnitFix}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestPolicyUnitBySideEffectNamesAStartedUnit(t *testing.T) {
	list := "- hosts: all\n  tasks:\n    - ansible.builtin.systemd:\n        name: firewalld\n        state: started\n"
	got := policyUnitBySideEffect("p.yml", []byte(list), policyRepoFS)
	want := []string{"p.yml:3: " + rulePolicyUnit + ": starts or enables the policy unit firewalld, in a file " +
		"not recorded as owning it; " + policyUnitFix}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestPolicyUnitBySideEffectNamesAnOwnedUnitNobodyDecides(t *testing.T) {
	play := "- hosts: all\n  tasks:\n    - ansible.builtin.dnf:\n        name: openssh-server\n"
	got := policyUnitFindings("p.yml", []byte(play), []string{"sshd"}, policyRepoFS)
	want := []string{"p.yml:1: " + rulePolicyUnit + ": this file is recorded as owning the policy unit sshd " +
		"(src-go/qa/ansible/policyowners.tsv), but no systemd or service task of it sets its enabled or masked state; " +
		"the file that owns a policy unit decides its boot state"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestPolicyOwnersNameRealFilesAndPolicyUnits(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	for file, units := range policyOwners {
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			t.Errorf("policyowners.tsv names %s, which is not in the repository: %v", file, err)
			continue
		}
		if got := policyUnitFindings(file, body, units, policyRepoFS); len(got) != 0 {
			t.Errorf("%s, owning %v, is not clean:\n%s", file, units, strings.Join(got, "\n"))
		}
	}
}

func TestPolicyUnitBySideEffectExpandsACompsGroupLessItsExcludes(t *testing.T) {
	for task, want := range map[string]string{
		"- ansible.builtin.dnf:\n    name: '@lxde-desktop'\n":                                    "installs firewall-config",
		"- ansible.builtin.dnf:\n    name: '@^lxde-desktop-environment'\n    exclude: [audit]\n": "installs firewalld",
		"- ansible.builtin.dnf:\n    name: '@lxde-desktop'\n    exclude: [firewall-config]\n":    "",
		"- ansible.builtin.dnf:\n    name: '@multimedia'\n":                                      "",
	} {
		got := policyUnitBySideEffect("t.yml", []byte(task), policyRepoFS)
		switch {
		case want == "" && len(got) != 0:
			t.Errorf("for\n%s\nwant nothing, got %q", task, got)
		case want != "" && (len(got) != 1 || !strings.Contains(got[0], want)):
			t.Errorf("for\n%s\nwant one finding with %q, got %q", task, want, got)
		}
	}
}

func TestPolicyGroupsTableIsWellFormed(t *testing.T) {
	for _, group := range []string{"@core", "@lxde-desktop", "@^workstation-product-environment", "@virtualization"} {
		if len(policyGroups[group]) == 0 {
			t.Errorf("policygroups.tsv lost %s", group)
		}
	}
	for _, text := range []string{"core\tfirewalld\n", "@a\tnot-a-package\n", "@a\tfirewalld\n@a\tfirewalld\n"} {
		if _, err := parsePolicyGroups(text, policyUnitPackages); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestParsePolicyOwnersRefusesABadRow(t *testing.T) {
	units := map[string]bool{"sshd": true}
	for _, text := range []string{"a\tsshd\n", "a\tchronyd\twhy\n", "a\tsshd\twhy\na\tsshd\twhy\n", "a\tsshd\t\n"} {
		if _, err := parsePolicyOwners(text, units); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
	got, err := parsePolicyOwners("# c\n\np.yml\tsshd\tthe owner, Q1\n", units)
	if err != nil || !slices.Equal(got["p.yml"], []string{"sshd"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestPolicyUnitBySideEffectReportsATaskOnce(t *testing.T) {
	list := "- ansible.builtin.dnf:\n    name: [firewalld, audit]\n"
	if got := policyUnitBySideEffect("tasks/x.yml", []byte(list), policyRepoFS); len(got) != 1 || !strings.Contains(got[0], "firewalld") {
		t.Fatalf("want one finding naming the first policy package, got %q", got)
	}
}

func TestPolicyUnitBySideEffectSkipsUnparsableYAML(t *testing.T) {
	if got := policyUnitBySideEffect("tasks/x.yml", []byte("- a: [\n"), policyRepoFS); len(got) != 0 {
		t.Fatalf("an unparsable file reported %q", got)
	}
}

func TestPolicyUnitBySideEffectJudgesHandlers(t *testing.T) {
	play := "- hosts: all\n  handlers:\n    - name: bounce\n      ansible.builtin.service:\n        name: avahi-daemon\n        state: restarted\n"
	if got := policyUnitBySideEffect("p.yml", []byte(play), policyRepoFS); len(got) != 1 {
		t.Fatalf("a handler that restarts a policy unit: got %q", got)
	}
}

func TestPolicyUnitStartsOrEnables(t *testing.T) {
	for text, want := range map[string]bool{
		"name: auditd\n    enabled: true\n":           true,
		"name: auditd.service\n    state: started\n":  true,
		"name: docker.socket\n    state: restarted\n": true,
		"name: auditd\n    enabled: false\n":          false,
		"name: auditd\n    state: stopped\n":          false,
		"name: auditd\n    masked: true\n":            false,
		"name: chronyd\n    enabled: true\n":          false,
		"name: \"{{ unit }}\"\n    enabled: true\n":   false,
	} {
		got := policyUnitBySideEffect("t.yml", []byte("- ansible.builtin.systemd:\n    "+text), policyRepoFS)
		if (len(got) == 1) != want {
			t.Errorf("finding=%v expected for\n%s\ngot %q", want, text, got)
		}
	}
}

func TestPolicyUnitTableIsWellFormed(t *testing.T) {
	units := map[string]bool{}
	for pkg, brought := range policyUnitPackages {
		for _, unit := range brought {
			if pkg == "" || unit == "" || strings.ContainsAny(pkg+unit, " \t.") {
				t.Errorf("row %q -> %q", pkg, unit)
			}
			units[unit] = true
		}
	}
	for _, unit := range []string{
		"firewalld", "sshd", "avahi-daemon", "thermald", "intel_lpmd", "pmcd", "docker",
		"bluetooth", "virtnetworkd", "cloud-init-main", "dnssec-triggerd", "qemu-guest-agent", "ksm", "vgauthd",
		"waydroid-container", "google-startup-scripts",
	} {
		if !units[unit] {
			t.Errorf("the table lost the policy unit %s", unit)
		}
	}
}

func TestParsePolicyUnitsRefusesABadRow(t *testing.T) {
	for _, text := range []string{"a\n", "a\tb\tc\n", "a\tb\na\tb\n", "\tb\n", "a\t\n"} {
		if _, err := parsePolicyUnits(text); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
	got, err := parsePolicyUnits("# c\n\nx\ty\nx\tz\n")
	if err != nil || len(got) != 1 || !slices.Equal(got["x"], []string{"y", "z"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}
