package picker

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/lxcstate"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/lxcsession"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// noLxc is a host whose LXC cannot be listed, so the flow ends at once and says why.
type noLxc struct{}

func (noLxc) Containers(context.Context) ([]string, []string, error) {
	return nil, nil, errors.New("LXC is not installed on this host (missing: lxc-ls)")
}

func (noLxc) LxcPath(context.Context) (string, error) { return "", errors.New("not asked") }

func (noLxc) Users(context.Context, string) ([]string, error) { return nil, errors.New("not asked") }

func (noLxc) ReadCheckout(context.Context, string, string, string, string, string) (string, error) {
	return "", errors.New("not asked")
}

func TestEveryRowsMenuOffersAddingAnLxcContainer(t *testing.T) {
	h := newRig(t)
	r := h.run1(t)
	for _, row := range r.snap.Rows {
		labels := h.labels(r, row)
		if !slices.Contains(labels, "Add an LXC container's agent to alpha") {
			t.Fatalf("%s: menu %q lacks the LXC action", row.Member, labels)
		}
		if footer := r.footerFor(row); !strings.Contains(footer, "add an LXC container to alpha") {
			t.Fatalf("%s: footer %q", row.Member, footer)
		}
	}
}

// Plan 00282, the v1 deactivation: on an agent-bus (v1) team's row, every action that would start
// a session, add an agent, apply or change the team is refused by name, and runs nothing; the
// v1 flow (lxc-add's, here) is never reached.
func TestAV1RowsStartJoinAndApplyActionsAreRefused(t *testing.T) {
	for _, id := range []string{actLxc, actNew, actUpdate, actRestart, actStartLxc} {
		h := newRig(t)
		h.p.Lxc.Lister = noLxc{}
		h.p.Lxc.SudoReady = func(context.Context, string) bool { return true }
		r := h.run1(t)
		res, err := r.do(context.Background(), id, h.row(t, r.snap, board.NoDescription))
		if err != nil || res != flow.Refused {
			t.Fatalf("%s: %v, %v", id, res, err)
		}
		said := h.ErrOut.String()
		for _, want := range []string{"agent-bus (v1) teams are deactivated", "which ccy-teams create makes"} {
			if !strings.Contains(said, want) {
				t.Errorf("%s: stderr lacks %q:\n%s", id, want, said)
			}
		}
		if strings.Contains(said, "LXC is not installed") || len(h.Execs) != 0 {
			t.Errorf("%s: a v1 flow ran: %+v\n%s", id, h.Execs, said)
		}
	}
}

func TestTheHelpListsTheLxcAction(t *testing.T) {
	h := newRig(t)
	h.p.showHelp(context.Background())
	for _, want := range []string{"Add an LXC container's agent", "Start its session in its LXC container"} {
		if !strings.Contains(h.ErrOut.String(), want) {
			t.Fatalf("help lacks %q:\n%s", want, h.ErrOut.String())
		}
	}
}

// startable makes proj.box+role.lxc, agent in container box, a member of alpha this host's
// record holds with status, declared with service; "" writes no record.
func (h rig) startable(t *testing.T, status string, service bool) {
	t.Helper()
	if status != "" {
		teamtest.MustWrite(t, filepath.Join(h.Host.AppliedDir, "lxc", "alpha.json"),
			`{"version": 1, "team": "alpha", "members": [{"container": "box", "user": "agent", "state": "present", `+
				`"status": "`+status+`", "handle": "proj.box+role.lxc", "checkout": "/srv/proj", "why": "", "since": 1}]}`)
	}
	h.WriteHostVars(t, teamtest.HostVarsWithLxc(declare.LxcMember{
		Team: "alpha", Container: "box", User: "agent", Checkout: "/srv/proj", Service: service,
	}))
}

// Plan 00257 (owner): an LXC member's session never starts with its container; its row offers
// the one start, a named line, and only where it can work: a member of this host (its record
// holds it as joined or stopped) declared with service: true, the one kind with a unit.
func TestOnlyAServiceLxcMemberOfThisHostOffersStartingItsSession(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		service      bool
		want         bool
	}{
		{"no record (another host's member)", "", true, false},
		{"joined with service", "joined", true, true},
		{"stopped with service", "stopped", true, true},
		{"joined without service", "joined", false, false},
		{"deferred", "deferred", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRig(t)
			h.startable(t, tc.status, tc.service)
			r := h.run1(t)
			for _, row := range r.snap.Rows {
				offers := slices.Contains(h.labels(r, row), "Start its session in its LXC container")
				if want := tc.want && row.Member == "proj.box+role.lxc"; offers != want {
					t.Fatalf("%s (%s): offers %v, menu %q", row.Member, row.Kind, offers, h.labels(r, row))
				}
			}
			footer := r.footerFor(h.row(t, r.snap, "proj.box+role.lxc"))
			if strings.Contains(footer, "start its session") != tc.want {
				t.Fatalf("footer %q", footer)
			}
		})
	}
}

// The v1 start (dormant: a v1 row's menu line is refused) starts the member's unit inside its
// container, read from the play's record.
func TestChoosingStartItsSessionStartsTheUnitInItsContainer(t *testing.T) {
	h := newRig(t)
	teamtest.MustWrite(t, filepath.Join(h.Host.AppliedDir, "lxc", "alpha.json"),
		`{"version": 1, "team": "alpha", "members": [{"container": "box", "user": "agent", "state": "present", `+
			`"status": "joined", "handle": "proj.box+role.lxc", "checkout": "/srv/proj", "why": "", "since": 1}]}`)
	h.On("sudo -n -v", "", 0)
	h.On("sudo -n lxc-config lxc.lxcpath", "/var/lib/lxc\n", 0)
	h.On("sudo -n lxc-ls -1 --running", "box\n", 0)
	h.On("sudo -n lxc-ls -1", "box\n", 0)
	h.On("sudo -n lxc-attach", "", 0)
	h.Host.LookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	h.p.LxcSession = lxcsession.New(h.Host, h.p.Kit)
	r := h.run1(t)
	if _, err := r.p.LxcSession.Start(context.Background(), h.row(t, r.snap, "proj.box+role.lxc")); err != nil {
		t.Fatal(err)
	}
	if !h.Fake.Called("sudo -n lxc-attach -P /var/lib/lxc -n box --clear-env -- env -i") ||
		!h.Fake.Called("sudo -n lxc-attach -P /var/lib/lxc -n box --clear-env -- env -i PATH=/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin systemctl start -- agent-bus-claude-agent.service") {
		t.Fatalf("calls %v", h.Fake.Calls())
	}
	if !strings.Contains(h.ErrOut.String(), "Started agent-bus-claude-agent.service in container box") {
		t.Fatalf("stderr:\n%s", h.ErrOut.String())
	}
}

// The B.13 review's nit: the start line of v2 LXC seats is asked once a refresh, not once a row:
// one lxc-ls pass (its running and full listings), one LXC path, and one lxc-attach systemctl
// show per container for all its seats' units.
func TestAV2TeamsStartLinesAreAskedOnceARefresh(t *testing.T) {
	h := newRig(t)
	h.WriteV2Status(t, teamtest.V2Team, true,
		teamtest.V2Member("proj.1+desk.lxc", status.KindLXC, false), teamtest.V2Member("proj.2+desk.lxc", status.KindLXC, false))
	h.WriteV2Lxc(t, teamtest.V2Team,
		teamtest.V2Seat(t, "box", "agent", "/srv/proj", 1, "proj.1+desk.lxc", lxcstate.StatusJoined, ""),
		teamtest.V2Seat(t, "box", "agent", "/srv/proj", 2, "proj.2+desk.lxc", lxcstate.StatusJoined, ""))
	h.On("systemctl is-active teamchat-server@"+teamtest.V2Team+".service", "active\n", 0)
	h.On("sudo -n lxc-config lxc.lxcpath", "/var/lib/lxc\n", 0)
	h.On("sudo -n lxc-ls -1 --running", "box\n", 0)
	h.On("sudo -n lxc-ls -1", "box\n", 0)
	h.Fake.OnFunc([]string{"sudo", "-n", "lxc-attach"}, func(c execx.Cmd) (execx.Result, error) {
		units := c.Args[len(c.Args)-2:]
		return execx.Result{Stdout: []byte("Id=" + units[1] + "\nLoadState=loaded\nActiveState=active\n\n" +
			"Id=" + units[0] + "\nLoadState=loaded\nActiveState=inactive\n")}, nil
	})
	h.Host.LookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	h.p.LxcSession = lxcsession.New(h.Host, h.p.Kit)
	r := h.run1(t)
	if !r.lxcStarts[lxcStartKey(h.row(t, r.snap, "proj.1+desk.lxc"))] || r.lxcStarts[lxcStartKey(h.row(t, r.snap, "proj.2+desk.lxc"))] {
		t.Fatalf("offers %v", r.lxcStarts)
	}
	count := func(prefix string) int {
		n := 0
		for _, c := range h.Fake.Calls() {
			if strings.HasPrefix(strings.Join(append([]string{c.Name}, c.Args...), " "), prefix) {
				n++
			}
		}
		return n
	}
	if a, ls, path := count("sudo -n lxc-attach"), count("sudo -n lxc-ls"), count("sudo -n lxc-config"); a != 1 || ls != 4 || path != 1 {
		t.Fatalf("lxc-attach %d, lxc-ls %d, lxc-config %d times; want 1, 4, 1 (two lxc-ls for the board's live container read, two for the start lines): %v", a, ls, path, h.Fake.Calls())
	}
}

// Plan 00282, the v1 deactivation, as a class: no action a v1 row offers may start the agent-bus
// play, whatever the action. Each action the row's menu lists is run on its own machine; any
// that starts the play is a v1 path missing from v1Refused.
// safeOnAV1Row are the actions a v1 row may still offer because none of them can reach the
// agent-bus play (they read, attach, park, restore or take down). Every other action is refused.
var safeOnAV1Row = map[string]bool{
	actHelp: true, actAttach: true, actRestore: true, actRemove: true, actPark: true,
	actElement: true, actPassword: true, actCoordinator: true, actDemote: true,
	actShutdown: true, actWindDown: true, actDevices: true, actSessions: true,
	actAskDescription: true, actAskLimit: true, actElementAll: true,
	actAddRunning: true, actAddThis: true, actAddToSeat: true,
}

// agentBusPlays counts the commands run that name any agent-bus play (play-agent-bus.yml or
// play-agent-bus-element.yml), whatever program started them.
func agentBusPlays(h rig) int {
	n := 0
	for _, c := range h.Fake.Calls() {
		if strings.Contains(strings.Join(append([]string{c.Name}, c.Args...), " "), "play-agent-bus") {
			n++
		}
	}
	return n
}

// TestEveryActionOfAV1RowIsRefusedOrNamedSafeAndStartsNoPlayWhenCancelled walks each action with
// every question it asks answered by leaving: a refused action must return to the list at once,
// an action left out of both maps fails, and no agent-bus play may start. It does not claim what a
// "yes" would do: take-down (actRemove) is deliberately kept and runs the play after one.
func TestEveryActionOfAV1RowIsRefusedOrNamedSafeAndStartsNoPlayWhenCancelled(t *testing.T) {
	probe := newRig(t)
	pr := probe.run1(t)
	var ids []string
	for _, row := range pr.snap.Rows {
		if row.V2 {
			continue
		}
		for _, a := range pr.actionsFor(row) {
			ids = append(ids, row.Member+"\x00"+a.id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("no v1 row offers any action")
	}
	for _, key := range ids {
		member, id, _ := strings.Cut(key, "\x00")
		h := newRig(t)
		h.p.Lxc.Lister = noLxc{}
		h.p.Lxc.SudoReady = func(context.Context, string) bool { return true }
		// Anything an action asks is answered by leaving, so only what it runs is judged.
		h.Script.Gum = slices.Repeat([]string{"CANCEL"}, 20)
		h.Script.Fzf = slices.Repeat([]string{"|ABORT"}, 20)
		r := h.run1(t)
		if _, err := r.do(context.Background(), id, h.row(t, r.snap, member)); err != nil && !errors.As(err, new(*flow.LeaveError)) {
			t.Errorf("%s on %q failed instead of being refused or cancelled: %v", id, member, err)
		}
		if h.plays() != 0 || agentBusPlays(h) != 0 {
			t.Errorf("%s on the v1 row %q started the agent-bus play", id, member)
		}
		if _, refused := v1Refused[id]; !refused && !safeOnAV1Row[id] {
			t.Errorf("%s on the v1 row %q is neither refused (v1Refused) nor named safe (safeOnAV1Row): classify it", id, member)
		}
	}
}
