package ansible

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// btrfsPlay is the optional play that keeps a btrfs root from running out of unallocated space
// (Plan 00297, L1): a monthly balance with a rising usage list, and a monthly scrub.
var btrfsPlay = filepath.Join("..", "..", "..", "playbooks", "imports", "optional", "common", "play-btrfs-maintenance.yml")

func btrfsTask(t *testing.T, prefix string) map[string]string {
	t.Helper()
	task := findTaskByPrefix(playbookTaskNodes(t, btrfsPlay), prefix)
	if task == nil {
		t.Fatalf("no %q task in %s", prefix, btrfsPlay)
	}
	return map[string]string{"when": whenText(mappingValue(task, "when"))}
}

// A host whose root is not btrfs has nothing to maintain. The play says so in its output and
// ends, so the skip is shown and the host is not touched.
func TestTheBtrfsPlayEndsWithAShownSkipWhereTheRootIsNotBtrfs(t *testing.T) {
	tasks := playbookTaskNodes(t, btrfsPlay)
	say := findTaskByPrefix(tasks, "Say that the root is not btrfs")
	if say == nil || mappingValue(say, "ansible.builtin.debug") == nil {
		t.Fatal("no debug task \"Say that the root is not btrfs\": the skip is silent")
	}
	end := findTaskByPrefix(tasks, "End the play where the root is not btrfs")
	if end == nil || mappingValue(end, "ansible.builtin.meta") == nil {
		t.Fatal("no meta task \"End the play where the root is not btrfs\"")
	}
	for _, task := range []string{"Say that the root is not btrfs", "End the play where the root is not btrfs"} {
		when := btrfsTask(t, task)["when"]
		if !strings.Contains(when, "btrfs") || !strings.Contains(when, "!=") {
			t.Errorf("%q has when %q, want a test that the root's filesystem is not btrfs", task, when)
		}
	}
}

// The package gives the maintenance scripts and the timers; nothing else installs them.
func TestTheBtrfsPlayInstallsTheMaintenancePackage(t *testing.T) {
	task := findTaskByPrefix(playbookTaskNodes(t, btrfsPlay), "Install btrfsmaintenance")
	if task == nil {
		t.Fatal("no \"Install btrfsmaintenance\" task")
	}
	args := mappingValue(task, "ansible.builtin.package")
	if args == nil {
		t.Fatal("the install task is not an ansible.builtin.package task")
	}
	if scalarValue(args, "name") != "btrfsmaintenance" || scalarValue(args, "state") != "present" {
		t.Errorf("the install task has name %q state %q, want btrfsmaintenance present",
			scalarValue(args, "name"), scalarValue(args, "state"))
	}
}

// The balance runs monthly with a rising usage list (it moves the emptiest chunks first, so a
// disk with no room still makes progress), the scrub monthly; trim stays with fstrim.timer and
// defrag is left off. Each is a directive line, so a comment naming it does not count.
func TestTheBtrfsSysconfigStatesThePeriodsAndTheMountpoint(t *testing.T) {
	task := findTaskByPrefix(playbookTaskNodes(t, btrfsPlay), "Set btrfsmaintenance's")
	if task == nil {
		t.Fatal("no \"Set btrfsmaintenance's\" task")
	}
	args := mappingValue(task, "ansible.builtin.lineinfile")
	if args == nil {
		t.Fatal("the settings task is not an ansible.builtin.lineinfile task: " +
			"the package's own file carries more keys than these eight, and a whole-file write drops them")
	}
	if got := scalarValue(args, "path"); got != "/etc/sysconfig/btrfsmaintenance" {
		t.Errorf("path is %q, want /etc/sysconfig/btrfsmaintenance", got)
	}
	// One key changes in place; every other line of the package's file is left as it is.
	if got := scalarValue(args, "regexp"); got != "^{{ item.key }}=" {
		t.Errorf("regexp is %q, want ^{{ item.key }}= (one key's own line, anchored)", got)
	}
	if got := scalarValue(args, "line"); got != `{{ item.key }}="{{ item.value }}"` {
		t.Errorf("line is %q, want the key and its value in the file's quoted form", got)
	}
	if got := scalarValue(args, "create"); got == "true" || got == "yes" {
		t.Error("the task creates the file: a missing file means the package did not install, which must fail")
	}
	got := map[string]string{}
	loop := mappingValue(task, "loop")
	if loop == nil {
		t.Fatal("the settings task has no loop of keys")
	}
	for _, item := range loop.Content {
		got[scalarValue(item, "key")] = scalarValue(item, "value")
	}
	want := map[string]string{
		"BTRFS_BALANCE_PERIOD":      "monthly",
		"BTRFS_BALANCE_MOUNTPOINTS": "/",
		"BTRFS_BALANCE_DUSAGE":      "0 5 10 20",
		"BTRFS_BALANCE_MUSAGE":      "0 5 10",
		"BTRFS_SCRUB_PERIOD":        "monthly",
		"BTRFS_SCRUB_MOUNTPOINTS":   "/",
		"BTRFS_TRIM_PERIOD":         "none",
		"BTRFS_DEFRAG_PERIOD":       "none",
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s is %q, want %q", key, got[key], value)
		}
	}
	if len(got) != len(want) {
		t.Errorf("the loop sets %d keys, want exactly the %d the plan names", len(got), len(want))
	}
	if !strings.Contains(whenText(mappingValue(task, "when")), "not btrfs_units_absent") {
		t.Error("the settings task has no not btrfs_units_absent gate: in --check without the package the file is missing")
	}
}

// No task writes the whole file: the package's other keys (log output, scrub priority, trim and
// defrag mountpoints) stay as the package ships them.
func TestNoTaskReplacesTheWholeSysconfig(t *testing.T) {
	for _, task := range playbookTaskNodes(t, btrfsPlay) {
		for _, module := range []string{"ansible.builtin.copy", "ansible.builtin.template"} {
			if args := mappingValue(task, module); args != nil && scalarValue(args, "dest") == "/etc/sysconfig/btrfsmaintenance" {
				t.Errorf("task %q replaces the whole /etc/sysconfig/btrfsmaintenance with %s", scalarValue(task, "name"), module)
			}
		}
	}
}

// A balance on a filesystem with no unallocated space can end in a read-only remount, so the
// play reads the figures and shows them first, and refuses a root that is already read-only.
func TestTheBtrfsUsageIsReadAndShownBeforeTheBalanceAndAReadOnlyRootFails(t *testing.T) {
	tasks := playbookTaskNodes(t, btrfsPlay)
	read := findTaskByPrefix(tasks, "Read the root's btrfs usage")
	if read == nil {
		t.Fatal("no \"Read the root's btrfs usage\" task")
	}
	cmd := mappingValue(read, "ansible.builtin.command")
	if cmd == nil || !strings.Contains(scalarValue(cmd, "cmd"), "btrfs filesystem usage -b /") {
		t.Fatal("the usage read is not `btrfs filesystem usage -b /`")
	}
	if boolText(read, "check_mode") != "false" || boolText(read, "changed_when") != "false" {
		t.Error("the usage read needs check_mode: false and changed_when: false, so a dry run reads it too")
	}
	show := findTaskByPrefix(tasks, "Show the root's btrfs usage")
	if show == nil || mappingValue(show, "ansible.builtin.debug") == nil {
		t.Fatal("no debug task \"Show the root's btrfs usage\"")
	}
	order := map[string]int{}
	for i, task := range tasks {
		order[scalarValue(task, "name")] = i
	}
	if order["Show the root's btrfs usage"] >= order["Start the first balance"] {
		t.Error("the usage is shown after the balance starts")
	}
	ro := findTaskByPrefix(tasks, "Assert the root is writable")
	if ro == nil || mappingValue(ro, "ansible.builtin.assert") == nil {
		t.Fatal("no assert \"Assert the root is writable\": a read-only root must fail the play, not skip quietly")
	}
}

func boolText(task *yaml.Node, key string) string {
	if v := mappingValue(task, key); v != nil {
		return v.Value
	}
	return ""
}

// btrfs_units_absent is what keeps a dry run from asking for units its skipped install never
// made. A test that only reads the gate on each task passes if the variable becomes always false,
// so the variable is pinned too.
func TestTheUnitGateIsADryRunWhoseInstallWouldHaveChangedSomething(t *testing.T) {
	data, err := os.ReadFile(btrfsPlay)
	if err != nil {
		t.Fatal(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var vars *yaml.Node
	for _, plays := range doc.Content {
		for _, play := range plays.Content {
			if v := mappingValue(play, "vars"); v != nil {
				vars = v
			}
		}
	}
	if vars == nil {
		t.Fatal("no play vars")
	}
	got := strings.Join(strings.Fields(scalarValue(vars, "btrfs_units_absent")), " ")
	if got != "{{ ansible_check_mode and btrfs_package is changed }}" {
		t.Errorf("btrfs_units_absent is %q, want it to be a dry run whose package install would have changed", got)
	}
}

// The maintenance package turns the sysconfig into timer drop-ins only when its refresh unit
// runs, so a changed file is followed by a start of that unit, and only a changed file is.
func TestAChangedSysconfigStartsTheRefreshUnitAndTheFirstBalance(t *testing.T) {
	tasks := playbookTaskNodes(t, btrfsPlay)
	refresh := findTaskByPrefix(tasks, "Apply the new periods")
	if refresh == nil {
		t.Fatal("no \"Apply the new periods\" task")
	}
	args := mappingValue(refresh, "ansible.builtin.systemd")
	if args == nil || scalarValue(args, "name") != "btrfsmaintenance-refresh.service" || scalarValue(args, "state") != "started" {
		t.Fatal("\"Apply the new periods\" does not start btrfsmaintenance-refresh.service")
	}
	if when := whenText(mappingValue(refresh, "when")); !strings.Contains(when, "btrfs_sysconfig is changed") ||
		!strings.Contains(when, "not btrfs_units_absent") {
		t.Errorf("the refresh runs when %q, want only after the sysconfig changed and not in a dry run without the units", when)
	}
	balance := findTaskByPrefix(tasks, "Start the first balance")
	if balance == nil {
		t.Fatal("no \"Start the first balance\" task")
	}
	bargs := mappingValue(balance, "ansible.builtin.systemd")
	if bargs == nil || scalarValue(bargs, "name") != "btrfs-balance.service" || scalarValue(bargs, "state") != "started" {
		t.Fatal("\"Start the first balance\" does not start btrfs-balance.service")
	}
	if scalarValue(bargs, "no_block") != "true" {
		t.Error("the first balance is started without no_block: the play would wait for a balance that runs for hours")
	}
	if when := whenText(mappingValue(balance, "when")); !strings.Contains(when, "btrfs_sysconfig is changed") ||
		!strings.Contains(when, "not btrfs_units_absent") {
		t.Errorf("the first balance starts when %q, want only after the sysconfig changed and not in a dry run without the units", when)
	}
}

// The timers and the watcher that re-applies the sysconfig stay enabled on every run, but a
// unit the package would have installed is not asked for in a dry run that skipped the install.
func TestTheBtrfsTimersAndTheRefreshWatcherAreEnabled(t *testing.T) {
	tasks := playbookTaskNodes(t, btrfsPlay)
	for prefix, unit := range map[string]string{
		"Enable the balance timer":          "btrfs-balance.timer",
		"Enable the scrub timer":            "btrfs-scrub.timer",
		"Enable the sysconfig refresh path": "btrfsmaintenance-refresh.path",
	} {
		task := findTaskByPrefix(tasks, prefix)
		if task == nil {
			t.Errorf("no %q task", prefix)
			continue
		}
		args := mappingValue(task, "ansible.builtin.systemd")
		if args == nil || scalarValue(args, "name") != unit || scalarValue(args, "enabled") != "true" {
			t.Errorf("%q does not enable %s", prefix, unit)
			continue
		}
		if when := whenText(mappingValue(task, "when")); !strings.Contains(when, "not btrfs_units_absent") {
			t.Errorf("%q runs when %q: in --check the install writes nothing and the unit is missing, "+
				"so it must wait on not btrfs_units_absent", prefix, when)
		}
	}
}

// The play is an optional one: executable, with the run.bash shebang and the audience and scope
// guards every play has.
func TestTheBtrfsPlayIsExecutableWithTheShebang(t *testing.T) {
	info, err := os.Stat(btrfsPlay)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Error("the play is not executable")
	}
	data, err := os.ReadFile(btrfsPlay)
	if err != nil {
		t.Fatal(err)
	}
	first := strings.SplitN(string(data), "\n", 2)[0]
	if !strings.HasPrefix(first, "#!/usr/bin/env -S bash -c ") {
		t.Errorf("first line is %q, want the run.bash shebang", first)
	}
	for _, want := range []string{"scope: general", "audience: developer"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the play does not declare %q", want)
		}
	}
}
