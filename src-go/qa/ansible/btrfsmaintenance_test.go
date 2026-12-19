package ansible

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	task := findTaskByPrefix(playbookTaskNodes(t, btrfsPlay), "Configure btrfsmaintenance")
	if task == nil {
		t.Fatal("no \"Configure btrfsmaintenance\" task")
	}
	args := mappingValue(task, "ansible.builtin.copy")
	if args == nil {
		t.Fatal("the configure task is not an ansible.builtin.copy task")
	}
	if got := scalarValue(args, "dest"); got != "/etc/sysconfig/btrfsmaintenance" {
		t.Errorf("dest is %q, want /etc/sysconfig/btrfsmaintenance", got)
	}
	lines := dropInDirectives(scalarValue(args, "content"))
	for _, want := range []string{
		`BTRFS_BALANCE_PERIOD="monthly"`,
		`BTRFS_BALANCE_MOUNTPOINTS="/"`,
		`BTRFS_BALANCE_DUSAGE="0 5 10 20"`,
		`BTRFS_BALANCE_MUSAGE="0 5 10"`,
		`BTRFS_SCRUB_PERIOD="monthly"`,
		`BTRFS_SCRUB_MOUNTPOINTS="/"`,
		`BTRFS_TRIM_PERIOD="none"`,
		`BTRFS_DEFRAG_PERIOD="none"`,
	} {
		if !lines[want] {
			t.Errorf("the sysconfig has no directive line %s (a comment naming it does not count)", want)
		}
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
	if when := whenText(mappingValue(refresh, "when")); !strings.Contains(when, "is changed") {
		t.Errorf("the refresh runs when %q, want only after the sysconfig changed", when)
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
	if when := whenText(mappingValue(balance, "when")); !strings.Contains(when, "is changed") {
		t.Errorf("the first balance starts when %q, want only after the sysconfig changed", when)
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
