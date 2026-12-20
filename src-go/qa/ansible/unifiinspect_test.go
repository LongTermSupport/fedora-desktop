package ansible

import (
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// unifiInspectSite is a podman container inspect probe whose answer decides a live change.
type unifiInspectSite struct {
	play     string
	probe    string
	register string
}

var unifiPlays = filepath.Join("..", "..", "..", "playbooks", "imports", "optional", "common")

var unifiInspectSites = []unifiInspectSite{
	// Issue #640's fix, the shape the other two follow.
	{"play-unifi-controller.yml", "Probe Whether UniFi MongoDB Is Running", "unifi_mongo_running"},
	// Split from issue #711: a failed inspect passed the assert, and the reclaim changed the
	// owner of the data under a MongoDB that may be running.
	{"play-unifi-controller.yml", "Probe Whether UniFi MongoDB Is Running Before the Reclaim", "unifi_mongo_running_before_reclaim"},
	// Split from issue #711: a failed inspect made the play start the controller, and its
	// always: then ran podman compose down on a controller this play did not start.
	{"play-unifi-firmware.yml", "Probe whether the UniFi controller is running", "unifi_running_before"},
}

// A podman container inspect that fails for any reason but "no such container" has not said
// whether the container runs. Each probe is followed at once, before any task that reads its
// answer, by a fail that stops the play unless the inspect succeeded or found no container.
func TestEachUniFiInspectProbeIsFollowedByAFailUnlessNoSuchContainer(t *testing.T) {
	for _, site := range unifiInspectSites {
		t.Run(site.register, func(t *testing.T) {
			guard := taskAfterProbe(t, site)
			checkNoSuchContainerGuard(t, site, guard)
		})
	}
}

// taskAfterProbe is the task that follows site's probe, which must register site.register.
func taskAfterProbe(t *testing.T, site unifiInspectSite) *yaml.Node {
	t.Helper()
	tasks := playbookTaskNodes(t, filepath.Join(unifiPlays, site.play))
	at := -1
	for i, task := range tasks {
		if scalarValue(task, "name") == site.probe {
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("no task named %q in %s: the test lost the probe it guards", site.probe, site.play)
	}
	if got := scalarValue(tasks[at], "register"); got != site.register {
		t.Fatalf("%q registers %q, want %q", site.probe, got, site.register)
	}
	if at+1 >= len(tasks) {
		t.Fatalf("%q is the last task in %s: no guard follows it", site.probe, site.play)
	}
	return tasks[at+1]
}

// checkNoSuchContainerGuard holds guard to #640's shape: an ansible.builtin.fail saying the
// play changes nothing, when rc != 0 and stderr does not say "no such container".
func checkNoSuchContainerGuard(t *testing.T, site unifiInspectSite, guard *yaml.Node) {
	t.Helper()
	name := scalarValue(guard, "name")
	args := mappingValue(guard, "ansible.builtin.fail")
	if args == nil {
		t.Fatalf("the task after %q is %q, not an ansible.builtin.fail: "+
			"a failed inspect reaches the tasks that read %s", site.probe, name, site.register)
	}
	if msg := scalarValue(args, "msg"); !strings.Contains(msg, "changes nothing") {
		t.Errorf("%q's msg does not say the play changes nothing:\n%s", name, msg)
	}
	conds := whenConditions(mappingValue(guard, "when"))
	rc := site.register + ".rc != 0"
	if len(conds) != 2 || conds[0] != rc ||
		!strings.Contains(conds[1], "'no such container' not in") ||
		!strings.Contains(conds[1], site.register+".stderr") {
		t.Errorf("%q's when is %q, want exactly [%q, \"'no such container' not in (%s.stderr ...)\"]",
			name, conds, rc, site.register)
	}
}

// whenConditions is a when: as its list of trimmed conditions.
func whenConditions(n *yaml.Node) []string {
	text := whenText(n)
	if text == "" {
		return nil
	}
	var conds []string
	for _, c := range strings.Split(text, "\n") {
		conds = append(conds, strings.TrimSpace(c))
	}
	return conds
}
