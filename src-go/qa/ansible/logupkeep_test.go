package ansible

import (
	"path/filepath"
	"strings"
	"testing"
)

// basicConfigsPlay is the play that caps the journal and, with it, settles which program keeps
// the system log (Plan 00297, L4).
var basicConfigsPlay = filepath.Join("..", "..", "..", "playbooks", "imports", "play-basic-configs.yml")

// Fedora's journald default, Storage=auto, keeps the journal on disk only where /var/log/journal
// exists. The drop-in the play writes states the intent and makes the directory, so a host that
// lacks it still keeps the journal across a reboot, the one log once rsyslog is off.
func TestTheJournaldDropInStatesPersistentStorageAndKeepsTheCap(t *testing.T) {
	task := findTaskByPrefix(playbookTaskNodes(t, basicConfigsPlay), "Cap the journal's size")
	if task == nil {
		t.Fatalf("no \"Cap the journal's size\" task in %s: the test lost the task it guards", basicConfigsPlay)
	}
	args := mappingValue(task, "ansible.builtin.copy")
	if args == nil {
		t.Fatal("the journal cap task is no longer an ansible.builtin.copy: the test lost the task it guards")
	}
	content := scalarValue(args, "content")
	for _, want := range []string{"[Journal]", "SystemMaxUse={{ journald_system_max_use | default('500M') }}", "Storage=persistent"} {
		if !strings.Contains(content, want) {
			t.Errorf("the journald drop-in lacks %q:\n%s", want, content)
		}
	}
}

// rsyslog writes /var/log/messages beside the journal, the same lines twice, and its rotated
// files fill the disk. It is switched off, never masked (a masked unit cannot be started again
// by a person who wants it back), on every run, and only where the unit exists: stopping a unit
// a host never installed fails the play.
func TestRsyslogIsDisabledAndStoppedNotMaskedAndOnlyWhereItExists(t *testing.T) {
	tasks := playbookTaskNodes(t, basicConfigsPlay)
	facts := findTaskByPrefix(tasks, "Read the services this host has")
	if facts == nil || mappingValue(facts, "ansible.builtin.service_facts") == nil {
		t.Fatal("no service_facts task named \"Read the services this host has\": " +
			"the rsyslog task has no read of whether the unit exists")
	}
	task := findTaskByPrefix(tasks, "Keep the system log in the journal alone")
	if task == nil {
		t.Fatalf("no \"Keep the system log in the journal alone\" task in %s: rsyslog is not switched off", basicConfigsPlay)
	}
	args := mappingValue(task, "ansible.builtin.systemd")
	if args == nil {
		t.Fatal("the rsyslog task is not an ansible.builtin.systemd task")
	}
	if got := scalarValue(args, "name"); got != "rsyslog" {
		t.Errorf("the task stops %q, want rsyslog", got)
	}
	if got := scalarValue(args, "enabled"); got != "false" {
		t.Errorf("enabled is %q: rsyslog must be disabled so it does not start at the next boot", got)
	}
	if got := scalarValue(args, "state"); got != "stopped" {
		t.Errorf("state is %q: rsyslog must be stopped now", got)
	}
	if got := scalarValue(args, "masked"); got == "true" || got == "yes" {
		t.Error("the task masks rsyslog: it is disabled, never masked")
	}
	when := whenText(mappingValue(task, "when"))
	if !strings.Contains(when, "rsyslog.service") || !strings.Contains(when, "ansible_facts.services") {
		t.Errorf("the rsyslog task runs on a host that may lack the unit: when is %q, "+
			"want a check of rsyslog.service in ansible_facts.services", when)
	}
}
