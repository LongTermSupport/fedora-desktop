package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// probeFailureFixtureDir is the repository's fixtures for probe-failure-permits.
var probeFailureFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-probe-failure-permits")

func readProbeFailureFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(probeFailureFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestProbeFailurePermitsProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readProbeFailureFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 8 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := probeFailurePermits("flagged.yml", body, nil)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestProbeFailurePermitsIsSilentOnTheCleanFixture(t *testing.T) {
	findings := probeFailurePermits("clean.yml", readProbeFailureFixture(t, "clean.yml"), nil)
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestProbeFailurePermitsReadsATaskListOutsideAPlay(t *testing.T) {
	list := "- name: Probe\n  ansible.builtin.command: podman ps -q\n  register: p\n  failed_when: false\n" +
		"- name: Act\n  ansible.builtin.command: podman system reset --force\n  when: p.rc != 0 or p.stdout == ''\n"
	got := probeFailurePermits("tasks/x.yml", []byte(list), nil)
	if len(got) != 1 || !strings.HasPrefix(got[0], "tasks/x.yml:6: "+ruleProbeFailurePermits+": ") ||
		!strings.Contains(got[0], "probe p failed") {
		t.Fatalf("got %q", got)
	}
}

func TestProbeFailurePermitsFollowsAFactDerivedFromTheFailure(t *testing.T) {
	list := "- ansible.builtin.command: podman ps -q\n  register: p\n  changed_when: false\n  failed_when: false\n" +
		"- ansible.builtin.set_fact:\n    unknown_or_empty: \"{{ p.rc != 0 or p.stdout == '' }}\"\n" +
		"- ansible.builtin.command: podman stop web\n  changed_when: true\n  when: unknown_or_empty | bool\n" +
		"- ansible.builtin.set_fact:\n    empty: \"{{ p.stdout == '' }}\"\n" +
		"- ansible.builtin.command: podman stop db\n  changed_when: true\n  when: empty | bool\n"
	got := probeFailurePermits("tasks/x.yml", []byte(list), nil)
	if len(got) != 1 || !strings.HasPrefix(got[0], "tasks/x.yml:7: ") || !strings.Contains(got[0], "probe p failed") {
		t.Fatalf("got %q", got)
	}
}

func TestProbeFailurePermitsKnowsAProbeRegisteredInAnotherFile(t *testing.T) {
	list := "- ansible.builtin.command: podman stop web\n  changed_when: true\n  when: elsewhere.rc != 0 or elsewhere.stdout == ''\n"
	if got := probeFailurePermits("tasks/x.yml", []byte(list), map[string]bool{"elsewhere": true}); len(got) != 1 {
		t.Fatalf("a probe registered in another file: got %q", got)
	}
	if got := probeFailurePermits("tasks/x.yml", []byte(list), nil); len(got) != 0 {
		t.Fatalf("a register no file probes: got %q", got)
	}
	local := "- ansible.builtin.command: podman image ls -q\n  register: elsewhere\n  changed_when: false\n" + list
	if got := probeFailurePermits("tasks/x.yml", []byte(local), map[string]bool{"elsewhere": true}); len(got) != 0 {
		t.Fatalf("this file's own non-probe register wins: got %q", got)
	}
}

func TestTheScanFindsAProbeRegisteredInAnotherFile(t *testing.T) {
	fsys := fstest.MapFS{
		"tasks/probe.yml": {Data: []byte("- ansible.builtin.command: podman ps -q\n  register: p\n  changed_when: false\n" +
			"  failed_when: false  # FAIL-FAST-OK: probe\n")},
		"tasks/stop.yml": {Data: []byte("- ansible.builtin.systemd:\n    name: web.service\n    state: stopped\n" +
			"  when: p is failed or p.stdout == ''\n")},
	}
	var f Findings
	if err := scanPlayUX(fsys, []string{"tasks"}, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.PlayUX) != 1 || !strings.Contains(f.PlayUX[0], "tasks/stop.yml:1: "+ruleProbeFailurePermits+": ") {
		t.Fatalf("got %q", f.PlayUX)
	}
}

func TestTheScanReportsProbeFailurePermitsWithItsPointer(t *testing.T) {
	fsys := fstest.MapFS{
		"tasks/a.yml": {Data: []byte("- ansible.builtin.command: podman ps -q\n  register: p\n  changed_when: false\n  check_mode: false\n" +
			"  failed_when: false  # FAIL-FAST-OK: probe\n" +
			"- ansible.builtin.systemd:\n    name: web.service\n    state: stopped\n  when: p is failed or p.stdout == ''\n")},
	}
	var f Findings
	if err := scanPlayUX(fsys, []string{"tasks"}, &f); err != nil {
		t.Fatal(err)
	}
	// The probe itself is also probe-exit-read-as-answer's finding: its failure is read as an answer.
	own := slices.DeleteFunc(slices.Clone(f.PlayUX), func(v string) bool { return strings.Contains(v, ruleProbeExitAnswer) })
	if len(own) != 1 || !strings.Contains(own[0], "tasks/a.yml:6: "+ruleProbeFailurePermits+": ") {
		t.Fatalf("got %q", f.PlayUX)
	}
	if !slices.Contains(f.Out, "    Why and how to fix: CLAUDE/QA.md#"+ruleProbeFailurePermits) {
		t.Fatalf("no pointer to the rule's documentation: %q", f.Out)
	}
}

func TestProbeFailurePermitsKnowsAFailureTestFromOtherSides(t *testing.T) {
	for _, tc := range []struct {
		side string
		want bool
	}{
		{"p.rc != 0", true},
		{"p.rc>0", true},
		{"p['rc'] != 0", true},
		{"p is failed", true},
		{"p.failed", true},
		{"p is not succeeded", true},
		{"not p is succeeded", true},
		{"(p.rc != 0)", true},
		{"p.rc == 0", false},
		{"p.stdout == ''", false},
		{"q.rc != 0", false},
		{"p.rc != 0 and p.stderr != ''", false},
		{"p is failure", true},
		{"p is not success", true},
		{"not p is success", true},
		{"p.rc >= 1", true},
		{"p.rc | int != 0", true},
		{"(p.rc | int) > 0", true},
		{"p.rc | int == 0", false},
		{"p.rc == 1", true},
		{"p.rc == 125", true},
		{"(p.rc | default(1)) != 0", true},
		{"p.rc | default(0) | int > 0", true},
		{"p.rc not in [0]", true},
		{"0 != p.rc", true},
		{"0 < p.rc", true},
		{"1 == p.rc", true},
		{"not p.rc == 0", true},
		{"not (p.rc == 0)", true},
		{"p.failed | bool", true},
		{"p.failed == true", true},
		{"p is not successful", true},
		{"0 == p.rc", false},
		{"p.rc in [0]", false},
		{"p.rc == 0 | int", false},
		{"not p.rc != 0", false},
	} {
		if got := failureTestOn(normaliseCondition(tc.side), "p"); got != tc.want {
			t.Errorf("failureTestOn(%q) = %v, want %v", tc.side, got, tc.want)
		}
	}
}

func TestProbeFailurePermitsJudgesWhatTheGatedTaskDoes(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"podman system migrate", true},
		{"podman system reset --force", true},
		{"podman stop unifi-mongodb", true},
		{"podman compose down", true},
		{"docker rm -f web", true},
		{"systemctl --user stop wsi.service", true},
		{"rm -rf /var/lib/thing", true},
		{"podman compose up -d mongodb", false},
		{"podman ps --quiet", false},
		{"systemctl --user start wsi.service", false},
		{"rm /var/lib/web/state.db", true},
		{"rm -f /var/lib/web/state.db", true},
		{"podman restart web", true},
		{"systemctl --user restart wsi.service", true},
		{"docker container restart web", true},
		{"podman image rm web:latest", true},
		{"podman network rm web-net", true},
		{"docker image prune -af", true},
		{"podman machine stop", true},
		{"podman-compose down", true},
		{"docker-compose stop web", true},
		{"nerdctl stop web", true},
		{"pkill -f web-server", true},
		{"killall web-server", true},
		{"kill -TERM \"$pid\"", true},
		{"kill 1234", true},
		{"podman --remote stop web", true},
		{"podman -r stop web", true},
		{"sudo podman -r stop web", true},
		{"podman --connection web-host rm -f web", true},
		{"podman -c web-host rm -f web", true},
		{"podman --log-level=debug rm web", true},
		{"podman --root /var/lib/web-store system reset --force", true},
		{"docker -H tcp://web-host:2375 stop web", true},
		{"docker --host=tcp://web-host:2375 stop web", true},
		{"docker --context web-ctx container rm web", true},
		{"nerdctl --namespace k8s.io stop web", true},
		{"nerdctl -n k8s.io rm -f web", true},
		{"docker compose -f /srv/web/compose.yml down", true},
		{"podman compose --file /srv/web/compose.yml stop", true},
		{"docker compose -p web --env-file /srv/web/.env down", true},
		{"podman-compose -f /srv/web/compose.yml down", true},
		{"docker-compose --project-name web stop", true},
		{"systemctl -H web-host stop web.service", true},
		{"systemctl --user -M web@ stop web.service", true},
		{"virsh -c qemu:///system destroy web-vm", true},
		{"virsh --connect qemu:///system shutdown web-vm", true},
		{"lxc --project web stop web", true},
		{"toolbox --log-level debug rm -f web", true},
		{"kill -- 1234", true},
		{"kill -9 -- \"$pid\"", true},
		{"kill -s TERM -- 1234", true},
		{"podman --remote ps", false},
		{"podman -c web-host ps", false},
		{"docker -H tcp://web-host:2375 inspect web", false},
		{"podman --version", false},
		{"docker compose -f /srv/web/compose.yml up -d", false},
		{"systemctl -H web-host status web.service", false},
		{"virsh -c qemu:///system list --all", false},
		{"lxc --project web list", false},
		{"kill -0 -- 1234", false},
		{"kill -- -1234", true},
		{"kill -TERM -1234", true},
		{"kill -s TERM -- -\"$pgid\"", true},
		{"kill -0 -1234", false},
		{"kill -0 -- -1234", false},
		{"kill -s 0 1234", false},
		{"kill -s 0 -1234", false},
		{"kill -l 9", false},
		{"kill -l -9", false},
		{"kill -L", false},
		{"kill -s KILL 1234", true},
		{"kill -sKILL 1234", true},
		{"kill -s0 1234", false},
		{"kill -SIGTERM 1234", true},
		{"nsenter -n/proc/1/ns/net systemctl stop web.service", true},
		{"nsenter -t 1 -m systemctl stop web.service", true},
		{"nsenter -m/proc/1/ns/mnt -t1 rm -rf /var/lib/web", true},
		{"systemctl -Hweb-host stop web.service", true},
		{"sudo -uroot reboot", true},
		{"sudo -nuroot reboot", true},
		{"podman --db-backend sqlite stop web", true},
		{"podman --config /etc/web.conf rm -f web", true},
		{"podman-compose --podman-run-args '--log-level debug' down", true},
		{"podman-compose --podman-stop-args '-t 5' stop", true},
		{"podman-compose --podman-rm-args web-rm-flags down", true},
		{"distrobox-stop -Y web", true},
		{"distrobox-rm -f web", true},
		{"distrobox-list", false},
		{"incus --project web stop web", true},
		{"incus delete web", true},
		{"incus list", false},
		{"systemctl mask web.service", true},
		{"systemctl --user --no-block stop web.service", true},
		{"systemctl try-restart web.service", true},
		{"systemctl isolate rescue.target", true},
		{"systemctl reboot", true},
		{"virsh destroy web-vm", true},
		{"virsh undefine web-vm", true},
		{"lxc stop web", true},
		{"lxc delete web", true},
		{"lxc-stop -n web", true},
		{"lxc-destroy -n web", true},
		{"sudo reboot", true},
		{"sync; shutdown -h now", true},
		{"kill -0 \"$pid\"", false},
		{"podman image ls", false},
		{"podman network ls", false},
		{"systemctl --user daemon-reload", false},
		{"systemctl unmask web.service", false},
		{"systemctl status web.service", false},
		{"virsh list --all", false},
		{"lxc list", false},
		{"rmdir /tmp/empty", false},
		{"grep -q no-reboot /etc/flags", false},
		{"dnf remove -y web", false},
		{"set -euo pipefail\nsync\nreboot", true},
		{"echo done\nshutdown -r +1", true},
		{"sudo -n reboot", true},
		{"sudo -u root poweroff", true},
		{"find /var/lib/web -name '*.db' -delete", true},
		{"find /var/lib/web -type f -exec rm {} +", true},
		{"ls /var/lib/web | xargs -r rm -f", true},
		{"rm -f \"$tmp/key\"", false},
		{"rm -rf \"${tmpdir}\"", false},
		{"rm -f /tmp/web.lock /var/tmp/web.out", false},
		{"rm -rf {{ tmp_dir.path }}/build", false},
		{"rm -f /tmp/web.lock /var/lib/web/state.db", true},
		{"git rm --cached secrets.yml", false},
		{"dnf rm -y web", false},
		{"printf 'run rm -rf to clear it\\n'", false},
		{"echo please reboot later", false},
		{"find /tmp/web-build -delete", false},
		{"distrobox rm web --force", true},
		{"distrobox stop web", true},
		{"toolbox rm web", true},
		{"bash -c 'rm -rf /var/lib/web'", true},
		{"bash -lc 'rm -rf /var/lib/web'", true},
		{"sh -c \"reboot\"", true},
		{"trap 'rm -rf /var/lib/web' EXIT", true},
		{"eval rm -rf /var/lib/web", true},
		{"/usr/bin/rm -rf /var/lib/web", true},
		{"\\rm -rf /var/lib/web", true},
		{"/sbin/reboot", true},
		{"env FOO=1 rm -rf /var/lib/web", true},
		{"nice -n 10 rm -rf /var/lib/web", true},
		{"timeout 5 reboot", true},
		{"sudo env rm -rf /var/lib/web", true},
		{"doas reboot", true},
		{"flock -n /run/web.lock rm -rf /var/lib/web", true},
		{"rm -rf /tmp/../etc", true},
		{"rm -rf \"$tmp/../..\"", true},
		{"rm -f \"$tmp\" 2>/dev/null", false},
		{"rm -f \"$tmp\" > /dev/null", false},
		{"rm -f \"$tmp\" 2>&1", false},
		{"find -L /tmp/web-build -delete", false},
		{"rm -f \\\n  \"$tmp/key\"", false},
		{"bash -c 'echo rm -rf later'", false},
		{"sh -c 'rm -f /tmp/web.lock'", false},
		{"rm -rf \"{{ tmp_dir.path }}\"", false},
		{"ssh web.example 'rm -rf /var/lib/web'", true},
		{"ssh -p 2222 -o BatchMode=yes root@web.example reboot", true},
		{"ssh web.example 'ls /var/lib/web'", false},
		{"echo \"done: $(rm -rf /var/lib/web)\"", true},
		{"echo \"now: $(date)\"", false},
		{"rm -f /tmp/web.lock # it's stale\nrm -rf /var/lib/web", true},
		{"cat > /etc/web-clean.sh <<'EOF'\nrm -rf /var/lib/web\nEOF", false},
		{"bash <<'EOF'\nrm -rf /var/lib/web\nEOF", true},
		{"PATH=/usr/sbin:$PATH reboot", true},
		{"DIR=/var/lib rm -rf /var/lib/web", true},
		{"su - root -c 'rm -rf /var/lib/web'", true},
		{"systemd-run --unit web-clean rm -rf /var/lib/web", true},
		{"taskset -c 0 rm -rf /var/lib/web", true},
		{"nsenter -t 1 -m reboot", true},
		{"watch -n 5 rm -rf /var/lib/web", true},
		{"flock /run/web.lock -c 'rm -rf /var/lib/web'", true},
		{"find /var/lib/web -exec /bin/rm {} +", true},
		{"rm -rf $(ls /var/lib/web)", true},
		{"rm -rf `cat /etc/web.list`", true},
		{"{% if clean %}rm -rf /var/lib/web{% endif %}", true},
		{"rm -rf {{ tmp_dir.path }}/build", false},
		{"rm -rf {{ web_dir }}/build", true},
		{"command -v reboot", false},
		{"command -V shutdown", false},
		{"echo 'unterminated", true},
		{"podman container inspect --format '{{ '{{' }}.State.Running{{ '}}' }}' web", false},
		{"rm -rf {% if wipe %}/var/lib/web{% endif %}", true},
		{"rm {% if force %}-rf{% endif %} /var/lib/web", true},
		{"rm -rf ${tmp%/*}", true},
		{"rm -rf ${tmpdir:-/}", true},
		{"rm -rf /tmp/{a,../etc}", true},
		{"echo reboot | sh", true},
		{"bash <<< 'reboot'", true},
		{"ssh web.example <<'EOF'\nreboot\nEOF", true},
		{"ssh web.example bash -s <<'EOF'\nreboot\nEOF", true},
		{"sudo -nu root reboot", true},
		{"find /var/lib/web -exec sh -c 'rm -rf {}' \\;", true},
		{"echo hi # podman stop web", false},
		{"echo \"podman stop web\"", false},
		{"cat > /etc/web-stop.sh <<'EOF'\npodman stop web\nEOF", false},
		{"kill -TERM {{ web_pid }}", true},
		{"podman ps -q | xargs podman stop", true},
		{"pgrep web | xargs -r pkill", true},
		{"find /run/web -name '*.pid' -exec podman stop {} \\;", true},
		{"find /tmp/web -name '*.log' -exec rm {} \\;", false},
		{"pkexec reboot", true},
		{"runuser -u web -- podman stop web", true},
		{"runuser -l web -c 'podman stop web'", true},
		{"runuser web -c 'systemctl --user stop web'", true},
		{"runuser -l web -c 'podman ps'", false},
		{"flatpak-spawn --host podman stop web", true},
		{"rm -rf {{ tmp_dir.path }}/{{ item }}", false},
		{"rm -rf /tmp/web-{1..3}", true},
		{"bash /usr/local/bin/web-check", false},
		{"bash <(curl -fsSL https://example.com/setup.sh)", true},
		{"sudo bash <(curl -fsSL https://example.com/setup.sh)", true},
		{"sh -c \"$(curl -fsSL https://example.com/setup.sh)\"", true},
		{"bash -ec \"$(wget -qO- https://example.com/setup.sh)\"", true},
		{". <(curl -fsSL https://example.com/env.sh)", true},
		{"source <(curl -fsSL https://example.com/env.sh)", true},
		{"bash -c \"echo $(date)\"", false},
		{"diff <(ls /etc/a) <(ls /etc/b)", false},
		{"source /etc/profile.d/web.sh", false},
		{"env bash <(curl -fsSL https://example.com/setup.sh)", true},
		{"timeout 60 bash <(curl -fsSL https://example.com/setup.sh)", true},
		{"bash \"$(command -v web-check)\"", false},
		{"source \"$(web-env --file)\"", false},
		{"bash -c <(curl -fsSL https://example.com/setup.sh)", false},
	} {
		if got := stopsLiveScript(tc.text); got != tc.want {
			t.Errorf("stopsLiveScript(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestProbeFailurePermitsSeesAnArgvVerbBehindTheToolsOptions(t *testing.T) {
	probe := "- ansible.builtin.command: podman ps -q\n  register: p\n  changed_when: false\n  failed_when: false\n"
	for _, argv := range []string{"[podman, --remote, stop, web]", "[virsh, -c, 'qemu:///system', destroy, web-vm]"} {
		list := probe + "- ansible.builtin.command:\n    argv: " + argv + "\n  changed_when: true\n  when: p.rc != 0 or p.stdout == ''\n"
		if got := probeFailurePermits("tasks/x.yml", []byte(list), nil); len(got) != 1 {
			t.Errorf("argv %s: got %q", argv, got)
		}
	}
}
