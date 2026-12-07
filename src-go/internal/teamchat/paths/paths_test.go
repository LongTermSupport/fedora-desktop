package paths

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// The expected values are D 3.2-3.8 and B's header, written out in full: this table is the spec
// the package is held to.
func TestTeamDerivedNames(t *testing.T) {
	team := mustTeam(t, "ops")
	for _, c := range []struct{ got, want string }{
		{HomeserverUser(team), "teamchat-ops"},
		{ServerName(team), "ops.teamchat.internal"},
		{ServerUnit(team), "teamchat-server@ops.service"},
		{ServerUnitDropIn(team), "teamchat-server@ops.service.d"},
		{ServerRuntimeDirectory(team), "teamchat/ops"},
		{FenceUnit(team), "teamchat-fence@ops.service"},
		{TLSUnit(team), "teamchat-tls@ops.service"},
		{TLSUnitDropIn(team), "teamchat-tls@ops.service.d"},
		{FenceTable(team), "teamchat_fence_ops"},
		{HomeserverState(team), "/var/lib/teamchat/ops"},
		{HomeserverPrivateState(team), "/var/lib/private/teamchat/ops"},
		{AdminState(team), "/var/lib/teamchat-admin/ops"},
		{ServerConfig(team), "/var/lib/teamchat-admin/ops/config.toml"},
		{TeamDeclaration(team), "/var/lib/teamchat-admin/ops/team.json"},
		{RestoreBlock(team), "/var/lib/teamchat-admin/ops/restore.block"},
		{MigrationDir(team), "/var/lib/teamchat-admin/ops/migration"},
		{FenceFile(team), "/var/lib/teamchat-admin/ops/migration/fence.nft"},
		{FirewallRecord(team), "/var/lib/teamchat-admin/ops/firewall.json"},
		{CADir(team), "/var/lib/teamchat-admin/ops/tls"},
		{CACertFile(team), "/var/lib/teamchat-admin/ops/tls/ca.crt"},
		{CAKeyFile(team), "/var/lib/teamchat-admin/ops/tls/ca.key"},
		{TLSDir(team), "/var/lib/teamchat-tls/ops"},
		{LeafCertFile(team), "/var/lib/teamchat-tls/ops/leaf.crt"},
		{LeafKeyFile(team), "/var/lib/teamchat-tls/ops/leaf.key"},
		{CtlState(team), "/var/lib/teamchat-ctl/ops"},
		{RosterFile(team), "/var/lib/teamchat-ctl/ops/roster.json"},
		{RoomsFile(team), "/var/lib/teamchat-ctl/ops/rooms.json"},
		{GuestTokenDir(team), "/var/lib/teamchat-ctl/ops/guest"},
		{TeamLock(team), "/run/teamchat-admin/team-ops.lock"},
		{StatusTeamDir(team), "/var/lib/teamchat-status/teams/ops"},
		{StampFile(team), "/var/lib/teamchat-status/teams/ops/stamp.json"},
		{StatusFile(team), "/var/lib/teamchat-status/teams/ops/status.json"},
		{ApprovedFile(team), "/var/lib/teamchat-status/teams/ops/approved.json"},
		{LXCOnlineFile(team), "/var/lib/teamchat-status/teams/ops/lxc-online.json"},
		{LXCRecord(team), "/var/lib/teamchat-status/lxc/ops.json"},
		{LXCRecordDir, "/var/lib/teamchat-status/lxc"},
		{ElementProfile(team), "teamchat-ops"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestOtherIDDerivedNames(t *testing.T) {
	set, err := ParseSetID("s1")
	if err != nil {
		t.Fatal(err)
	}
	version, err := ParseServerVersion("1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	digest, err := ParseDigest("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ got, want string }{
		{SetRecord(set), "/var/lib/teamchat-status/sets/s1.json"},
		{SetLock(set), "/var/lib/teamchat-admin/_sets/s1.lock"},
		{SessionUnit(mustTeam(t, "ops"), sampleCheckout, 1), "teamchat-session-ops-thing-1-" + sampleKeyText + ".service"},
		{GuestRuntimeDir(sampleSeatKey(t)), "/run/teamchat-session-" + sampleKeyText},
		{GuestSessionEnvFile(sampleSeatKey(t)), "/run/teamchat-session-" + sampleKeyText + ".env"},
		{ServerBinary(version), "/usr/local/lib/teamchat/server/tuwunel-1.2.3"},
		{AdminBinaryCopy(digest), "/usr/local/lib/teamchat/teamchat-admin-0123456789abcdef"},
		{HostKitDir(digest).String(), "/usr/local/lib/teamchat/kit/0123456789abcdef"},
		{HostKitCurrent().Binary(), "/usr/local/lib/teamchat/kit/current/bin/teamchat"},
		{CCYKitDir().PluginDir(), "/opt/claude-yolo/optional/teamchat/plugin/teamchat"},
		{CCYKitDir().PluginHooks(), "/opt/claude-yolo/optional/teamchat/plugin/teamchat/hooks/hooks.json"},
		{CCYKitDir().Settings(), "/opt/claude-yolo/optional/teamchat/settings.json"},
		{ElementLauncherName(mustDisplay(t, "Ops")), "Ops team (teamchat)"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// R8 U6: the skill a promotion's notice names (proto, which cannot import paths) is the skill the
// kit ships under this name.
func TestTheNoticesCoordinatorSkillIsTheKits(t *testing.T) {
	if proto.CoordinatorSkill != CoordinatorSkillName {
		t.Errorf("proto names the skill %q, the kit ships %q", proto.CoordinatorSkill, CoordinatorSkillName)
	}
}

func TestFixedNames(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{MemberBinaryPath, "/usr/local/bin/teamchat"},
		{AdminBinaryPath, "/usr/local/sbin/teamchat-admin"},
		{InstallBinary, "teamchat-install"},
		{SkillName, "teamchat:teamchat"},
		{CoordinatorSkillName, "teamchat:coordinator"},
		{CtlUser, "teamchat-ctl"},
		{Interface, "teamchat0"},
		{ServerUnitTemplate, "teamchat-server@.service"},
		{FenceUnitTemplate, "teamchat-fence@.service"},
		{TLSUnitTemplate, "teamchat-tls@.service"},
		{ServerStateDirectory, "teamchat/%i"},
		{HealthService, "teamchat-health.service"},
		{HealthTimer, "teamchat-health.timer"},
		{BackupService, "teamchat-backup.service"},
		{BackupTimer, "teamchat-backup.timer"},
		{SeatsService, "teamchat-seats.service"},
		{SeatsTimer, "teamchat-seats.timer"},
		{LXCBootService, "teamchat-lxc-boot.service"},
		{LXCRecordService, "teamchat-lxc-record.service"},
		{SyslogServer, "teamchat-server"},
		{SyslogHealth, "teamchat-health"},
		{SyslogBackup, "teamchat-backup"},
		{ServerPinFile, "/usr/local/lib/teamchat/server/tuwunel.pin"},
		{ShareDir, "/usr/local/share/teamchat"},
		{ResolverDir, "/usr/local/share/teamchat/resolve"},
		{ResolverStubFile, "/usr/local/share/teamchat/resolve/stub-resolv.conf"},
		{ResolverFile, "/usr/local/share/teamchat/resolve/resolv.conf"},
		{AdminLXCDir, "/var/lib/teamchat-admin/_lxc"},
		{LXCStartedFile, "/var/lib/teamchat-admin/_lxc-started.json"},
		{LXCRunningFile, "/var/lib/teamchat-admin/_lxc-running.json"},
		{RestoreProofFile, "/var/lib/teamchat-admin/restore-proof.json"},
		{OwnerGroupFile, "/etc/teamchat/owner-group"},
		{StatusInstalledFile, "/var/lib/teamchat-status/installed.json"},
		{LXCSetStatusFile, "/var/lib/teamchat-status/lxc-set.json"},
		{AdminRunDir, "/run/teamchat-admin"},
		{HostKitCurrent().String(), "/usr/local/lib/teamchat/kit/current"},
		{SessionSeatMount, "/run/teamchat/seats"},
		{SessionMembershipMount, "/run/teamchat/membership"},
		{MatrixPrefix, "teamchat."},
		{EnvPrefix, "TEAMCHAT_"},
		{EnvRuntime, "TEAMCHAT_RUNTIME"},
		{EnvKit, "TEAMCHAT_KIT"},
		{EnvStatusLineInner, "TEAMCHAT_STATUS_LINE_INNER"},
		{EnvCredentials, "CREDENTIALS_DIRECTORY"},
		{LeafCertCredential, "leaf.crt"},
		{LeafKeyCredential, "leaf.key"},
		{HostVarTeams, "teamchat_teams"},
		{HostVarAddress, "teamchat_address"},
		{HostVarLXCMembers, "teamchat_lxc_members"},
		{HostVarElementTeams, "teamchat_element_teams"},
		{HostVarMigrations, "teamchat_migrations"},
		{HostVarLXCStartsContainers, "teamchat_lxc_seat_restore_starts_containers"},
		{OnlyTeamsVar, "teamchat_only_teams"},
		{PlayFile, "playbooks/imports/play-teamchat.yml"},
		// Optional, like v1's Element play, so in a category under optional/.
		{ElementPlayFile, "playbooks/imports/optional/common/play-teamchat-element.yml"},
		{AnsibleTag, "teamchat"},
		{TeamPortField, "port"},
		{TmuxSocket, "teamchat"},
		{TmuxSession, "teamchat"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestCCYLayout(t *testing.T) {
	l := CCYLayout()
	team := mustTeam(t, "ops")
	run := mustRun(t)
	for _, c := range []struct{ got, want string }{
		{l.KitRoot(), "/opt/claude-yolo/optional/teamchat"},
		{l.CurrentKit().String(), "/opt/claude-yolo/optional/teamchat"},
		{l.State(), "/run/teamchat/seats"},
		{l.Desired(), "/run/teamchat/membership"},
		{l.RunRoot(), "/tmp/teamchat"},
		{l.DesiredFile(), "/run/teamchat/membership/desired.json"},
		{l.OperatorSignalFile(), "/run/teamchat/membership/operator-signal.json"},
		{l.ConversationFile(), "/run/teamchat/seats/conversation.json"},
		{l.Seat(team).Dir(), "/run/teamchat/seats/ops"},
		{l.Run(run).Dir(), "/tmp/teamchat/0123456789abcdef"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// T8: a run is built under a staging name no run id parses, which names the building keeper.
func TestStaging(t *testing.T) {
	s := CCYLayout().Staging(4242, 9876)
	if s.Dir() != "/tmp/teamchat/.building-4242-9876" || s.PID() != s.Dir()+"/session.pid" {
		t.Fatalf("staging %q", s.Dir())
	}
	if _, err := ParseRunID(".building-4242-9876"); err == nil {
		t.Fatal("a staging name parses as a run id")
	}
	if pid, ticks, ok := ParseStaging(".building-4242-9876"); !ok || pid != 4242 || ticks != 9876 {
		t.Fatalf("parse %d %d %v", pid, ticks, ok)
	}
	for _, name := range []string{
		".building-4242", ".building-0-1", ".building-1-0", ".building--1-2", ".building-1-+2", ".building-01-2",
		"building-1-2", ".building-1-2-3", ".building-x-2", "0123456789abcdef", ".building-99999999999999999999-1",
	} {
		if _, _, ok := ParseStaging(name); ok {
			t.Errorf("%q parsed as a staging name", name)
		}
	}
}

func TestHomeLayout(t *testing.T) {
	l, err := HomeLayout("/home/u", "/run/user/1000")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ got, want string }{
		{l.KitRoot(), "/usr/local/lib/teamchat/kit"},
		{l.CurrentKit().String(), "/usr/local/lib/teamchat/kit/current"},
		{l.State(), "/home/u/.config/teamchat/seats"},
		{l.Desired(), "/home/u/.config/teamchat/membership"},
		{l.RunRoot(), "/run/user/1000/teamchat/run"},
		{l.Run(mustRun(t)).Dir(), "/run/user/1000/teamchat/run/0123456789abcdef"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// RN1's --state DIR replaces the state root, and with it every seat (so <v2-bundle>), and
// nothing else.
func TestWithDesiredAndKitRootReplaceTheirsAlone(t *testing.T) {
	home, err := HomeLayout("/home/u", "/run/user/1000")
	if err != nil {
		t.Fatal(err)
	}
	moved, err := home.WithDesired("/srv/probe/desired")
	if err != nil {
		t.Fatal(err)
	}
	if moved, err = moved.WithKitRoot("/srv/kits"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ got, want string }{
		{moved.Desired(), "/srv/probe/desired"},
		{moved.DesiredFile(), "/srv/probe/desired/desired.json"},
		{moved.KitRoot(), "/srv/kits"},
		{moved.CurrentKit().String(), "/srv/kits/current"},
		{moved.State(), home.State()},
		{moved.RunRoot(), home.RunRoot()},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	for _, bad := range []string{"rel", "/a/../b", "/"} {
		if _, derr := home.WithDesired(bad); !errors.Is(derr, ErrInvalid) {
			t.Errorf("WithDesired(%q) = %v", bad, derr)
		}
		if _, kerr := home.WithKitRoot(bad); !errors.Is(kerr, ErrInvalid) {
			t.Errorf("WithKitRoot(%q) = %v", bad, kerr)
		}
		if _, aerr := KitAt(bad); !errors.Is(aerr, ErrInvalid) {
			t.Errorf("KitAt(%q) = %v", bad, aerr)
		}
	}
	k, err := KitAt("/srv/kits/abc")
	if err != nil || k.Binary() != "/srv/kits/abc/bin/teamchat" || k.String() != "/srv/kits/abc" {
		t.Errorf("KitAt = %v, %v", k, err)
	}
}

func TestWithStateReplacesTheStateRootAlone(t *testing.T) {
	home, err := HomeLayout("/home/u", "/run/user/1000")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []Layout{CCYLayout(), home} {
		moved, err := l.WithState("/srv/probe/state")
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct{ got, want string }{
			{moved.State(), "/srv/probe/state"},
			{moved.Seat(mustTeam(t, "ops")).Bundle(), "/srv/probe/state/ops/seat.json"},
			{moved.ConversationFile(), "/srv/probe/state/conversation.json"},
			{moved.KitRoot(), l.KitRoot()},
			{moved.CurrentKit().String(), l.CurrentKit().String()},
			{moved.Desired(), l.Desired()},
			{moved.RunRoot(), l.RunRoot()},
		} {
			if c.got != c.want {
				t.Errorf("got %q, want %q", c.got, c.want)
			}
		}
	}
}

// EN5's --bundle DIR is a seat directory outside any layout, named for no team.
func TestSeatAtIsASeatDirectoryOfItsOwn(t *testing.T) {
	s, err := SeatAt("/srv/host-held/bundle")
	if err != nil {
		t.Fatal(err)
	}
	if s.Dir() != "/srv/host-held/bundle" || s.Bundle() != "/srv/host-held/bundle/seat.json" || s.Token() != "/srv/host-held/bundle/token" {
		t.Errorf("seat %q, bundle %q, token %q", s.Dir(), s.Bundle(), s.Token())
	}
}

func TestSessionRuntimeFiles(t *testing.T) {
	r := CCYLayout().Run(mustRun(t))
	for _, c := range []struct{ got, want string }{
		{r.KeeperLock(), "keeper.lock"},
		{r.KeeperJSON(), "keeper.json"},
		{r.KeeperLog(), "keeper.log"},
		{r.LinkSock(), "link.sock"},
		{r.LinkLock(), "link.lock"},
		{r.LinkLog(), "link.log"},
		{r.Settings(), "settings.json"},
		{r.Session(), "session.json"},
		{r.PID(), "session.pid"},
		{r.Status(), "status.json"},
		{r.StateRoot(), "state-root"},
	} {
		if want := r.Dir() + "/" + c.want; c.got != want {
			t.Errorf("got %q, want %q", c.got, want)
		}
	}
}

func TestSeatFiles(t *testing.T) {
	s := CCYLayout().Seat(mustTeam(t, "ops"))
	for _, c := range []struct{ got, want string }{
		{s.Bundle(), "seat.json"},
		{s.Token(), "token"},
		{s.Lock(), "seat.lock"},
		{s.Store(), "store.json"},
		{s.Report(), "report.json"},
		{s.LastLog(), "last.log"},
		{s.RosterCache(), "roster.json"},
		{s.Work(), "work.json"},
		{s.WorkLock(), "work.lock"},
	} {
		if want := "/run/teamchat/seats/ops/" + c.want; c.got != want {
			t.Errorf("got %q, want %q", c.got, want)
		}
	}
}

func TestOwnerSeatStore(t *testing.T) {
	stateHome, err := StateHome("/home/u", "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := SeatStore(stateHome)
	if err != nil {
		t.Fatal(err)
	}
	session, err := ParseSessionName("sess-1")
	if err != nil {
		t.Fatal(err)
	}
	key, err := ParseCheckoutKey(strings.Repeat("ab", 16))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := AllocLock("/run/user/1000", key)
	if err != nil {
		t.Fatal(err)
	}
	probe, err := ProbeState(stateHome, mustTeam(t, "ops"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ got, want string }{
		{stateHome, "/home/u/.local/state"},
		{probe, "/home/u/.local/state/teamchat/probe/ops"},
		{store.PoolCheckoutRecord(key), "/home/u/.local/state/teamchat/seats/pool/" + strings.Repeat("ab", 16) + "/checkout.json"},
		{store.Root(), "/home/u/.local/state/teamchat/seats"},
		{store.Pool(), "/home/u/.local/state/teamchat/seats/pool"},
		{store.PoolCheckout(key), "/home/u/.local/state/teamchat/seats/pool/" + strings.Repeat("ab", 16)},
		{store.Session(session), "/home/u/.local/state/teamchat/seats/sessions/sess-1"},
		{store.Control(session), "/home/u/.local/state/teamchat/seats/control/sess-1"},
		{store.DesiredFile(session), "/home/u/.local/state/teamchat/seats/control/sess-1/desired.json"},
		{store.OperatorSignalFile(session), "/home/u/.local/state/teamchat/seats/control/sess-1/operator-signal.json"},
		{store.Released(), "/home/u/.local/state/teamchat/seats/released"},
		{lock, "/run/user/1000/teamchat/alloc/" + strings.Repeat("ab", 16) + ".lock"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// The pool seat's records, its claim, the session's seat and the two quarantines (C 3.7.1-3.7.3).
func TestPoolSeatNames(t *testing.T) {
	store, err := SeatStore("/home/u/.local/state")
	if err != nil {
		t.Fatal(err)
	}
	key, team, seat, claim := sampleCheckoutKey(t), mustTeam(t, "ops"), sampleSeatName(t), sampleClaimID(t)
	session := sampleSessionName(t)
	root := "/home/u/.local/state/teamchat/seats/"
	pool := root + "pool/" + key.String() + "/ops/r.1+s.host"
	p := store.PoolSeat(key, team, seat)
	home, err := HomeLayout("/home/u", "/run/user/1000")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ got, want string }{
		{store.PoolTeam(key, team), root + "pool/" + key.String() + "/ops"},
		{p.Dir(), pool},
		{p.Password(), pool + "/password"},
		{p.Token(), pool + "/token"},
		{p.Bundle(), pool + "/seat.json"},
		{p.ReleasedRecord(), pool + "/released.json"},
		{p.Held(), pool + "/held"},
		{p.HeldRecord(), pool + "/held/held.json"},
		{p.HeldToken(), pool + "/held/token"},
		{p.HeldBundle(), pool + "/held/seat.json"},
		{p.HeldNotice(), pool + "/held/notice.json"},
		{store.PoolClaim(key, team, seat, claim).Dir(), pool + ".new-" + claim.String()},
		{store.SessionSeat(session, team).Dir(), root + "sessions/sess-1/ops"},
		{store.ReleasedSession(session, team, claim).Dir(), root + "released/sessions/sess-1/ops-" + claim.String()},
		{store.ReleasedPool(key, team, seat, claim), root + "released/pool/" + key.String() + "/ops/r.1+s.host-" + claim.String()},
		{home.SeatClaim(team, claim).Dir(), "/home/u/.config/teamchat/seats/ops.new-" + claim.String()},
		{GuestTokenCopy(team, seat), "/var/lib/teamchat-ctl/ops/guest/r.1+s.host.token"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	if SeatDevice != "TCSEAT" {
		t.Errorf("SeatDevice = %q", SeatDevice)
	}
}

// $XDG_STATE_HOME is honoured when it is an absolute path, as the XDG spec says; a relative one
// is ignored.
func TestStateHomeHonoursAnAbsoluteXDGStateHome(t *testing.T) {
	for _, c := range []struct{ xdg, want string }{
		{"/srv/state", "/srv/state"},
		{"relative/state", "/home/u/.local/state"},
	} {
		got, err := StateHome("/home/u", c.xdg)
		if err != nil || got != c.want {
			t.Errorf("StateHome(%q) = %q, %v; want %q", c.xdg, got, err, c.want)
		}
	}
	for _, root := range []string{"/", "//", "/.."} {
		if got, err := StateHome("/home/u", root); !errors.Is(err, ErrInvalid) {
			t.Errorf("StateHome(%q) = %q, %v; want ErrInvalid", root, got, err)
		}
	}
}

func TestElementPaths(t *testing.T) {
	team := mustTeam(t, "ops")
	dir, err := ElementConfigDir("/home/u", team)
	if err != nil {
		t.Fatal(err)
	}
	launcher, err := ElementLauncher("/home/u", team)
	if err != nil {
		t.Fatal(err)
	}
	consent, err := ElementConsentFile("/home/u")
	if err != nil {
		t.Fatal(err)
	}
	placed, err := ElementCAPlaced("/home/u", team)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ got, want string }{
		{dir, "/home/u/.var/app/im.riot.Riot/config/Element-teamchat-ops"},
		{placed, "/home/u/.var/app/im.riot.Riot/config/teamchat-ca/ops.pem"},
		{launcher, "/home/u/.local/share/applications/teamchat-ops-element.desktop"},
		{consent, "/home/u/.config/teamchat/element-consent"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// Every function that takes a base directory refuses one that is relative or not clean, so a
// path built here never lands somewhere its caller did not mean.
func TestBaseDirectoriesMustBeAbsoluteAndClean(t *testing.T) {
	team := mustTeam(t, "ops")
	key, err := ParseCheckoutKey(strings.Repeat("ab", 16))
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]func(string) error{
		"HomeLayout home":    func(d string) error { _, err := HomeLayout(d, "/run/user/1"); return err },
		"HomeLayout runtime": func(d string) error { _, err := HomeLayout("/home/u", d); return err },
		"StateHome":          func(d string) error { _, err := StateHome(d, ""); return err },
		"SeatStore":          func(d string) error { _, err := SeatStore(d); return err },
		"AllocLock":          func(d string) error { _, err := AllocLock(d, key); return err },
		"ElementConfigDir":   func(d string) error { _, err := ElementConfigDir(d, team); return err },
		"ElementLauncher":    func(d string) error { _, err := ElementLauncher(d, team); return err },
		"ElementConsentFile": func(d string) error { _, err := ElementConsentFile(d); return err },
		"ElementCAPlaced":    func(d string) error { _, err := ElementCAPlaced(d, team); return err },
		"ProbeState":         func(d string) error { _, err := ProbeState(d, team); return err },
		"Layout.WithState":   func(d string) error { _, err := CCYLayout().WithState(d); return err },
		"SeatAt":             func(d string) error { _, err := SeatAt(d); return err },
	}
	for name, call := range calls {
		// The root is refused too: joined to it, a name would begin with two slashes.
		for _, bad := range []string{"", "home/u", "/home/u/", "/home/../u", "/home//u", "/"} {
			if err := call(bad); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s(%q) = %v, want ErrInvalid", name, bad, err)
			}
		}
	}
}

func mustRun(t *testing.T) RunID {
	t.Helper()
	r, err := ParseRunID("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	return r
}
