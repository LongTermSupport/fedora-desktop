// Package paths is the one source of the names and paths v2 of the agent-team bus (product name
// teamchat) uses: binaries, units, users, host and member directories, the session runtime's
// files, environment variables, the Matrix namespace and the Ansible names (Plan 00209
// DESIGN-v2-D-migration.md section 3, and the five member path variables of area B's header).
// It holds every name that crosses an area or process boundary and every directory v2 owns; the
// task that first reads or writes a file inside one of those directories adds the file's name
// here, so no other v2 package writes a name of its own.
//
// A name derived from a team, run, session, kit or other identifier takes that identifier's
// type, which only its Parse function (for a kit, a layout, a seat, a run or a store, this
// package) makes, so a derived name never holds an unchecked string; a name derived from a zero
// value panics. A decoded struct's missing or null id field reaches that panic unless its
// decoder requires the field. A function that takes a base directory (a home, an XDG directory)
// refuses one that is not absolute and clean, or is the root.
//
// Every v2 name starts with teamchat (paths, binaries, units, users), teamchat_ (host_vars
// keys), TEAMCHAT_ (environment) or teamchat. (Matrix), or is a file name inside a directory
// that does (D 3.1). The package's tests hold every exported name to that, and to the v1 name
// list of the static gate teamchat-keeps-off-v1 (D 4.1 part 3).
//
// This package is teamchat's published API (Plan 00270 Task 1.3): another repository's code
// imports it, so a change to its exported names is a change to teamchat's API, made with its
// callers.
package paths

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Product is the product name every v2 name is formed from.
const Product = "teamchat"

// The Matrix namespace for custom event types and keys (A).
const (
	MatrixNamespace = Product
	MatrixPrefix    = Product + "."
)

// Environment variables (B 2.4.1). Every variable the member reads starts with EnvPrefix.
const (
	EnvPrefix          = "TEAMCHAT_"
	EnvRuntime         = EnvPrefix + "RUNTIME"
	EnvKit             = EnvPrefix + "KIT"
	EnvStatusLineInner = EnvPrefix + "STATUS_LINE_INNER"
)

// A unit's credentials (systemd.exec LoadCredential): EnvCredentials is the variable systemd sets
// to the directory that holds them, which is systemd's and so is not under EnvPrefix, and the two
// files the team's TLS terminator is given, the leaf certificate and its key (Plan 00246
// SPEC-cross-network X18).
const (
	EnvCredentials     = "CREDENTIALS_DIRECTORY"
	LeafCertCredential = "leaf.crt"
	LeafKeyCredential  = "leaf.key"
)

// Binaries (D 3.3). InstallBinary is reserved for area C, should it split the installer out.
const (
	MemberBinary     = Product
	AdminBinary      = Product + "-admin"
	InstallBinary    = Product + "-install"
	MemberBinaryPath = "/usr/local/bin/" + MemberBinary
	AdminBinaryPath  = "/usr/local/sbin/" + AdminBinary
)

// The Claude Code plugin, its skills (every member's, and a coordinator's procedure: register
// R44), and the LXC session's tmux socket and session (D 3.4, 3.6).
const (
	PluginName           = Product
	SkillName            = PluginName + ":" + Product
	CoordinatorSkillName = PluginName + ":coordinator"
	LiaisonSkillName     = PluginName + ":liaison"
	OutputStyleName      = PluginName + ":seat"
	TmuxSocket           = Product
	TmuxSession          = Product
)

// Users and the network interface (D 3.5).
const (
	CtlUser   = Product + "-ctl"
	Interface = Product + "0"
)

// Host directories and files (D 3.5).
const (
	LibDir   = "/usr/local/lib/" + Product
	ShareDir = "/usr/local/share/" + Product
	// ResolverDir is bound over the whole of the homeserver's /run/systemd/resolve and holds both
	// files a lookup could read there: a directory, because a file cannot be bound into a read-only
	// tmpfs (systemd cannot make its mount point there; tmpfs-file-bind, CLAUDE/QA.md).
	ResolverDir                = ShareDir + "/resolve"
	ResolverStubFile           = ResolverDir + "/stub-resolv.conf"
	ResolverFile               = ResolverDir + "/resolv.conf"
	EtcDir                     = "/etc/" + Product
	OwnerGroupFile             = EtcDir + "/owner-group"
	ServerDir                  = LibDir + "/server"
	ServerPinFile              = ServerDir + "/tuwunel.pin"
	HostKitRoot                = LibDir + "/kit"
	HomeserverStateRoot        = "/var/lib/" + Product
	HomeserverPrivateStateRoot = "/var/lib/private/" + Product
	AdminStateRoot             = "/var/lib/" + AdminBinary
	// AdminLXCDir holds C's LXC guest records. It starts with an underscore, which no team id
	// can, so it never meets a team's AdminState (C 3.9).
	AdminLXCDir = AdminStateRoot + "/_lxc"
	// LXCStartedFile is every seat `lxc start` started and `lxc stop` has not stopped, which
	// `lxc reconcile` starts again (Plan 00266 C.2); LXCRunningFile is the containers that ran
	// when the host last shut down, which `lxc start-recorded` starts at boot. Each starts with an
	// underscore, as AdminLXCDir does.
	LXCStartedFile = AdminStateRoot + "/_lxc-started.json"
	LXCRunningFile = AdminStateRoot + "/_lxc-running.json"
	CtlStateRoot   = "/var/lib/" + CtlUser
	// TLSStateRoot holds each team's leaf certificate and key, the one place under /var/lib besides
	// the status records that the health tick writes: it renews a leaf there while it can only read
	// the admin state root, which holds the CA key and the approvals (SPEC-cross-network X31).
	TLSStateRoot        = "/var/lib/" + Product + "-tls"
	StatusRoot          = "/var/lib/" + Product + "-status"
	StatusInstalledFile = StatusRoot + "/installed.json"
	// LXCRecordDir holds every team's LXC record, which `lxc restart` searches by seat key.
	LXCRecordDir = StatusRoot + "/lxc"
	// LXCSetStatusFile is the LXC set as the boot unit last found it (Plan 00266 C.3): the
	// containers the last shutdown recorded beside those running, for verify-restore to read
	// without root.
	LXCSetStatusFile = StatusRoot + "/lxc-set.json"
	AdminRunDir      = "/run/" + AdminBinary
)

// Units and the names inside them (D 3.5). The health, backup and seats units are one each per
// host; the server and fence units are templates instanced by team id.
const (
	ServerUnitTemplate   = Product + "-server@.service"
	FenceUnitTemplate    = Product + "-fence@.service"
	TLSUnitTemplate      = Product + "-tls@.service"
	ServerStateDirectory = Product + "/%i"
	HealthService        = Product + "-health.service"
	HealthTimer          = Product + "-health.timer"
	BackupService        = Product + "-backup.service"
	BackupTimer          = Product + "-backup.timer"
	SeatsService         = Product + "-seats.service"
	SeatsTimer           = Product + "-seats.timer"
	SyslogServer         = Product + "-server"
	SyslogHealth         = Product + "-health"
	SyslogBackup         = Product + "-backup"
)

// LXCBootService starts the LXC seats again after a boot, and LXCRecordService records the
// containers running at shutdown for it (Plan 00266 C.2).
const (
	LXCBootService   = Product + "-lxc-boot.service"
	LXCRecordService = Product + "-lxc-record.service"
)

// Ansible names (D 3.7, 3.8). TeamPortField is the port's key in a HostVarTeams entry.
const (
	HostVarTeams        = "teamchat_teams"
	HostVarAddress      = "teamchat_address"
	HostVarLXCMembers   = "teamchat_lxc_members"
	HostVarElementTeams = "teamchat_element_teams"
	HostVarMigrations   = "teamchat_migrations"
	// HostVarLXCStartsContainers is whether the boot unit starts the containers that ran at the
	// last shutdown (Plan 00266 C.2); false where the host's own IaC starts them.
	HostVarLXCStartsContainers = "teamchat_lxc_seat_restore_starts_containers"
	OnlyTeamsVar               = "teamchat_only_teams"
	PlayFile                   = "playbooks/imports/play-teamchat.yml"
	ElementPlayFile            = "playbooks/imports/optional/common/play-teamchat-element.yml"
	AnsibleTag                 = Product
	TeamPortField              = "port"
)

// The ccy session's fixed paths (D 3.6): the seat and membership mounts, and the root of its
// runtime directories in the container-private /tmp. Its one kit in the image is CCYKitDir.
const (
	SessionSeatMount       = "/run/" + Product + "/seats"
	SessionMembershipMount = "/run/" + Product + "/membership"
	CCYRunRoot             = "/tmp/" + Product
)

// HomeserverUser is the team's homeserver DynamicUser.
func HomeserverUser(t TeamID) string { return Product + "-" + t.text() }

// ServerName is the team's Matrix server name.
func ServerName(t TeamID) string { return t.text() + "." + Product + ".internal" }

// ServerUnit is the team's homeserver unit.
func ServerUnit(t TeamID) string { return Product + "-server@" + t.text() + ".service" }

// ServerUnitDropIn is the drop-in directory of the team's homeserver unit.
func ServerUnitDropIn(t TeamID) string { return ServerUnit(t) + ".d" }

// ServerRuntimeDirectory is the RuntimeDirectory= value of the team's homeserver unit.
func ServerRuntimeDirectory(t TeamID) string { return Product + "/" + t.text() }

// FenceUnit is the team's migration fence unit (D 3.5).
func FenceUnit(t TeamID) string { return Product + "-fence@" + t.text() + ".service" }

// TLSUnit is the team's TLS terminator unit, which accepts TLS on the team's listen addresses and
// relays to the homeserver on loopback (Plan 00246 SPEC-cross-network X18).
func TLSUnit(t TeamID) string { return Product + "-tls@" + t.text() + ".service" }

// TLSUnitDropIn is the drop-in directory of the team's terminator unit.
func TLSUnitDropIn(t TeamID) string { return TLSUnit(t) + ".d" }

// FenceTable is the name of the team's nftables fence table, in family inet.
func FenceTable(t TeamID) string { return Product + "_fence_" + t.text() }

// guestSessionPrefix starts an LXC seat's unit and runtime directory names (C 3.9.1).
const guestSessionPrefix = Product + "-session-"

// SessionUnit is an LXC seat's supervised session unit,
// `teamchat-session-<team>-<repo>-<seat>-<key>.service`, at most 94 bytes (C 3.9.1); checkout
// and seat are declare's values, as LXCSeatKey takes them.
func SessionUnit(team TeamID, checkout string, seat int) string {
	key := LXCSeatKey(team, checkout, seat)
	return guestSessionPrefix + team.text() + "-" + LXCRepoLabel(checkout) + "-" + strconv.Itoa(seat) + "-" +
		key.text() + ".service"
}

// maxSessionUnit is the longest SessionUnit (C 3.9.1).
const maxSessionUnit = 94

// sessionUnitGrammar is SessionUnit's form, read from its end: the team and repo label (both
// [a-z0-9_-], the team starting with a letter), the seat 1-9999 and the key.
var sessionUnitGrammar = regexp.MustCompile(`^` + regexp.QuoteMeta(guestSessionPrefix) +
	`[a-z][a-z0-9_-]*-[1-9][0-9]{0,3}-([0-9a-f]{16})\.service$`)

// ParseSessionUnit reads the seat key of a name in SessionUnit's form, so a caller that names a
// guest unit can name no other kind.
func ParseSessionUnit(name string) (SeatKey, error) {
	m := sessionUnitGrammar.FindStringSubmatch(name)
	if m == nil || len(name) > maxSessionUnit {
		return SeatKey{}, fmt.Errorf("%w session unit: not %s<team>-<repo>-<seat>-<key>.service", ErrInvalid, guestSessionPrefix)
	}
	return SeatKey{m[1]}, nil
}

// GuestRuntimeDir is the XDG_RUNTIME_DIR a seat's session unit gives the session, its
// RuntimeDirectory= under /run: the key alone, so B's sockets below it stay short (C 3.9.1).
func GuestRuntimeDir(k SeatKey) string { return "/run/" + guestSessionPrefix + k.text() }

// GuestSessionEnvFile is the environment file a seat's session unit names (EnvironmentFile=):
// the PATH each start finds through the seat user's login shell, written by that start, never
// kept in the unit (Plan 00265 R77). /run is emptied at every boot.
func GuestSessionEnvFile(k SeatKey) string { return GuestRuntimeDir(k) + ".env" }

// ServerBinary is the pinned homeserver binary of a version.
func ServerBinary(v ServerVersion) string { return ServerDir + "/tuwunel-" + v.text() }

// AdminBinaryCopy is root's immutable copy of one teamchat-admin build, which the units run
// (C 3.5).
func AdminBinaryCopy(d Digest) string { return LibDir + "/" + AdminBinary + "-" + d.text() }

// Kit is a kit directory, opaque like the ids: one in the host kit root (HostKitDir,
// HostKitCurrent) or the ccy image's one kit (CCYKitDir).
type Kit struct{ s string }

// HostKitDir is one kit digest's directory on a host or LXC guest.
func HostKitDir(d Digest) Kit { return Kit{HostKitRoot + "/" + d.text()} }

// HostKitCurrent is the link, in the host kit root of digests, to the newest kit (D 3.5).
func HostKitCurrent() Kit { return Kit{HostKitRoot + "/current"} }

// CCYKitDir is the ccy image's one kit (D 3.6).
func CCYKitDir() Kit { return Kit{"/opt/claude-yolo/optional/" + Product} }

// String is the kit directory.
func (k Kit) String() string { return k.s }

// Binary is the member binary inside the kit.
func (k Kit) Binary() string { return k.text() + "/bin/" + MemberBinary }

// PluginDir is the plugin directory inside the kit.
func (k Kit) PluginDir() string { return k.text() + "/plugin/" + PluginName }

// PluginHooks is the plugin's hooks file, which names the kit's binary by absolute path (B 2.12).
func (k Kit) PluginHooks() string { return k.PluginDir() + "/hooks/hooks.json" }

// Settings is the session settings file inside the kit.
func (k Kit) Settings() string { return k.text() + "/" + settingsFile }

func (k Kit) text() string { return must("kit", k.s) }

// HomeserverState is the team's homeserver state (StateDirectory=, kept by systemd in
// HomeserverPrivateState).
func HomeserverState(t TeamID) string { return HomeserverStateRoot + "/" + t.text() }

// HomeserverPrivateState is where systemd keeps HomeserverState for a DynamicUser.
func HomeserverPrivateState(t TeamID) string {
	return HomeserverPrivateStateRoot + "/" + t.text()
}

// AdminState is the team's root-only records.
func AdminState(t TeamID) string { return AdminStateRoot + "/" + t.text() }

// ServerConfig is the team's rendered homeserver config, which its unit loads as a credential.
func ServerConfig(t TeamID) string { return AdminState(t) + "/config.toml" }

// TeamDeclaration is the team declaration last applied.
func TeamDeclaration(t TeamID) string { return AdminState(t) + "/team.json" }

// RestoreBlock stops every start of the team's homeserver while it exists: a restore is under
// way.
func RestoreBlock(t TeamID) string { return AdminState(t) + "/restore.block" }

// MigrationDir is the team's migration state.
func MigrationDir(t TeamID) string { return AdminState(t) + "/migration" }

// FenceFile is the nftables file the fence unit loads.
func FenceFile(t TeamID) string { return MigrationDir(t) + "/fence.nft" }

// FirewallRecord is the record of the firewalld rules v2 added for the team.
func FirewallRecord(t TeamID) string { return AdminState(t) + "/firewall.json" }

// CADir is the team's CA, a root-only directory of the admin state: nothing but `team apply` writes
// it, and the health tick, which has CAP_DAC_READ_SEARCH and a read-only view of the admin state,
// reads the key to sign a renewed leaf (Plan 00246 SPEC-cross-network X13, X31).
func CADir(t TeamID) string { return AdminState(t) + "/tls" }

// CACertFile is the team's CA certificate. It is not secret (every member bundle carries it) and
// is mode 0644 in the root-only CADir, so the admin issuing a bundle reads it as root.
func CACertFile(t TeamID) string { return CADir(t) + "/ca.crt" }

// CAKeyFile is the team's CA key, mode 0600: the one secret that signs the leaf. Every team
// backup carries it with CACertFile (backup.Take, through host.CABackupFiles), and a restore puts
// both back where the team has no CA (host.RestoreCA).
func CAKeyFile(t TeamID) string { return CADir(t) + "/ca.key" }

// TLSDir is the team's leaf, the certificate its homeserver is reached by (X14): a root-only
// directory in its own state root, which `team apply` and the health tick both write and the
// admin state, with the CA key and the approvals, is not.
func TLSDir(t TeamID) string { return TLSStateRoot + "/" + t.text() }

// LeafCertFile is the certificate the team's homeserver is reached by, signed by the CA. It is made
// again at every apply that needs it, so no backup carries it.
func LeafCertFile(t TeamID) string { return TLSDir(t) + "/leaf.crt" }

// LeafKeyFile is the leaf's key, mode 0600.
func LeafKeyFile(t TeamID) string { return TLSDir(t) + "/leaf.key" }

// CtlState is the team's admin token, roster and rooms, owned by CtlUser.
func CtlState(t TeamID) string { return CtlStateRoot + "/" + t.text() }

// RosterFile is the team's roster file (C 3.6.1).
func RosterFile(t TeamID) string { return CtlState(t) + "/roster.json" }

// RoomsFile is the team's room IDs (C 3.6.1).
func RoomsFile(t TeamID) string { return CtlState(t) + "/rooms.json" }

// GuestTokenDir holds the child's copy of each guest seat's token, `<handle>.token` (C 3.6.3).
func GuestTokenDir(t TeamID) string { return CtlState(t) + "/guest" }

// TeamLock is root's lock for the team.
func TeamLock(t TeamID) string { return AdminRunDir + "/team-" + t.text() + ".lock" }

// SetLock is the lock all the steps of one migration set run under. Its directory starts with
// an underscore, which no team id can, so it never meets a team's AdminState.
func SetLock(s SetID) string { return AdminStateRoot + "/_sets/" + s.text() + ".lock" }

// StatusTeamDir is the team's status records, readable without sudo.
func StatusTeamDir(t TeamID) string { return StatusRoot + "/teams/" + t.text() }

// StampFile is the team's install stamp.
func StampFile(t TeamID) string { return StatusTeamDir(t) + "/stamp.json" }

// StatusFile is the team's status record (health included).
func StatusFile(t TeamID) string { return StatusTeamDir(t) + "/status.json" }

// ApprovedFile is the team's approved security fields, readable by the owner group (C DC18).
func ApprovedFile(t TeamID) string { return StatusTeamDir(t) + "/approved.json" }

// LXCOnlineFile is the team's record of its LXC members online.
func LXCOnlineFile(t TeamID) string { return StatusTeamDir(t) + "/lxc-online.json" }

// FailoverArmedFile is the host's coordinator-failover switch as the admin parent last recorded it,
// where every roster derivation, the child verbs' included, reads it: the verbs run with a bare
// environment and cannot read the switch themselves. It is host-wide and is not carried, backed up or
// restored.
const FailoverArmedFile = StatusRoot + "/failover-armed.json"

// FailoverFile is the health tick's own record of the presence runs it judges a coordinator's
// standby from. It is the tick's and is not carried, backed up or restored.
func FailoverFile(t TeamID) string { return StatusTeamDir(t) + "/failover.json" }

// LXCRecord is the team's LXC record.
func LXCRecord(t TeamID) string { return LXCRecordDir + "/" + t.text() + ".json" }

// SetRecord is a migration set's record, the one source of which system a migrating team is
// live on (D 5.3).
func SetRecord(s SetID) string { return StatusRoot + "/sets/" + s.text() + ".json" }

// ElementProfile is the --profile of the team's Element.
func ElementProfile(t TeamID) string { return Product + "-" + t.text() }

// ElementLauncherName is the Name= of the team's Element launcher, by its display name.
func ElementLauncherName(d DisplayName) string { return d.text() + " team (" + Product + ")" }

// ElementConfigDir is the team's Element profile directory under a home.
func ElementConfigDir(home string, t TeamID) (string, error) {
	if err := checkBase("home", home); err != nil {
		return "", err
	}
	return home + "/.var/app/im.riot.Riot/config/Element-teamchat-" + t.text(), nil
}

// ElementCAPlaced is the team's CA certificate as the Element play's check left it, inside
// Element's own Flatpak config directory, once a handshake from Element's sandbox to the team's
// url succeeded with the CA it placed (SPEC-cross-network X34).
func ElementCAPlaced(home string, t TeamID) (string, error) {
	if err := checkBase("home", home); err != nil {
		return "", err
	}
	return home + "/.var/app/im.riot.Riot/config/" + Product + "-ca/" + t.text() + ".pem", nil
}

// ElementLauncher is the team's Element desktop launcher under a home.
func ElementLauncher(home string, t TeamID) (string, error) {
	if err := checkBase("home", home); err != nil {
		return "", err
	}
	return home + "/.local/share/applications/" + Product + "-" + t.text() + "-element.desktop", nil
}

// ElementConsentFile is the owner's consent to an Element profile beside host members.
func ElementConsentFile(home string) (string, error) {
	if err := checkBase("home", home); err != nil {
		return "", err
	}
	return home + "/.config/" + Product + "/element-consent", nil
}

// checkBase refuses a base directory that is not absolute and clean, or is the root, under
// which a joined name would begin with two slashes.
func checkBase(kind, dir string) error {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || dir == "/" {
		return fmt.Errorf("%w %s directory: must be absolute, clean and not the root", ErrInvalid, kind)
	}
	return nil
}

// File names inside a member's directories (B 2.4, 2.6).
const (
	settingsFile     = "settings.json"
	desiredFile      = "desired.json"
	signalFile       = "operator-signal.json"
	conversationFile = "conversation.json"
)

// Layout is a member's five path variables of area B's header, whose values differ by member
// kind: the kit root and the kit in use, the persistent state root, the read-only desired
// membership directory, and the root of the per-session runtime directories.
type Layout struct {
	kitRoot    string
	currentKit Kit
	state      string
	desired    string
	runRoot    string
}

// KitRoot is the directory the member's kits are under.
func (l Layout) KitRoot() string { return must("layout", l.kitRoot) }

// CurrentKit is the kit the member runs.
func (l Layout) CurrentKit() Kit {
	must("layout", l.kitRoot)
	return l.currentKit
}

// State is the member's persistent state root, where its seats are.
func (l Layout) State() string { return must("layout", l.state) }

// Desired is the read-only directory of the session's desired membership.
func (l Layout) Desired() string { return must("layout", l.desired) }

// RunRoot is the root of the per-session runtime directories.
func (l Layout) RunRoot() string { return must("layout", l.runRoot) }

// CCYLayout is a ccy session's layout: one kit in the image, the session's seat and membership
// mounts, and runtime directories in the container-private /tmp.
func CCYLayout() Layout {
	return Layout{
		kitRoot:    CCYKitDir().s,
		currentKit: CCYKitDir(),
		state:      SessionSeatMount,
		desired:    SessionMembershipMount,
		runRoot:    CCYRunRoot,
	}
}

// HomeLayout is a host member's layout, under the home and $XDG_RUNTIME_DIR the process
// received; an LXC seat's is LXCLayout.
func HomeLayout(home, runtimeDir string) (Layout, error) {
	if err := checkBase("home", home); err != nil {
		return Layout{}, err
	}
	if err := checkBase("runtime", runtimeDir); err != nil {
		return Layout{}, err
	}
	config := home + "/.config/" + Product
	return Layout{
		kitRoot:    HostKitRoot,
		currentKit: HostKitCurrent(),
		state:      config + "/seats",
		desired:    config + "/membership",
		runRoot:    runRootUnder(runtimeDir),
	}, nil
}

// WithDesired is the layout with dir as its desired membership directory (run's --desired DIR),
// nothing else changed. dir must be absolute and clean.
func (l Layout) WithDesired(dir string) (Layout, error) {
	must("layout", l.desired)
	if err := checkBase("desired", dir); err != nil {
		return Layout{}, err
	}
	l.desired = dir
	return l, nil
}

// WithKitRoot is the layout with its kits under dir, a root of digest directories and its
// current link (a relocated kit root, a test's), nothing else changed. dir must be absolute and
// clean.
func (l Layout) WithKitRoot(dir string) (Layout, error) {
	must("layout", l.kitRoot)
	if err := checkBase("kit", dir); err != nil {
		return Layout{}, err
	}
	l.kitRoot, l.currentKit = dir, Kit{dir + "/current"}
	return l, nil
}

// KitAt is the kit directory dir given whole: run's --kit DIR, which names the kit run resolved
// before its re-exec (B 2.4.1 step 2). dir must be absolute and clean.
func KitAt(dir string) (Kit, error) {
	if err := checkBase("kit", dir); err != nil {
		return Kit{}, err
	}
	return Kit{dir}, nil
}

// WithState is the layout with dir as its state root, and so every seat and bundle below it,
// and nothing else changed (RN1's --state DIR). dir must be absolute and clean; its owner and
// 0700 mode are checked where it is opened (homefs Private).
func (l Layout) WithState(dir string) (Layout, error) {
	must("layout", l.state)
	if err := checkBase("state", dir); err != nil {
		return Layout{}, err
	}
	l.state = dir
	return l, nil
}

// SeatAt is a seat directory of its own, outside any layout: EN5's host-held --bundle DIR,
// read as a seat's bundle is. dir must be absolute and clean.
func SeatAt(dir string) (Seat, error) {
	if err := checkBase("seat", dir); err != nil {
		return Seat{}, err
	}
	return Seat{dir: dir}, nil
}

// runRootUnder is the root of a member's per-session runtime directories under the
// $XDG_RUNTIME_DIR it received.
func runRootUnder(runtimeDir string) string { return runtimeDir + "/" + Product + "/run" }

// DesiredFile is the session's desired membership.
func (l Layout) DesiredFile() string { return l.Desired() + "/" + desiredFile }

// OperatorSignalFile is the operator's latest signal to the session, beside its desired
// membership (Plan 00265 R87).
func (l Layout) OperatorSignalFile() string { return l.Desired() + "/" + signalFile }

// ConversationFile is the member's persistent conversation record (B43).
func (l Layout) ConversationFile() string { return l.State() + "/" + conversationFile }

// Seat is the member's directory for one team: its state, seat lock and bundle together.
func (l Layout) Seat(t TeamID) Seat { return Seat{dir: l.State() + "/" + t.text()} }

// Run is one session's runtime directory.
func (l Layout) Run(r RunID) Run { return Run{dir: l.RunRoot() + "/" + r.text()} }

// stagingPrefix starts the name a run is built under, which no run id parses as (T8).
const stagingPrefix = ".building-"

// Staging is where the keeper of pid, started at ticks, builds its run before renaming it to
// its run id: a sweep sees no run without its keeper.lock held and its session.pid written,
// and can tell from the name whether the keeper building it still lives. A pid or start time
// that is not positive panics, as a zero id does.
func (l Layout) Staging(pid int, ticks int64) Run {
	if pid <= 0 || ticks <= 0 {
		panic("paths: a staging name for no process")
	}
	return Run{dir: l.RunRoot() + "/" + stagingPrefix + strconv.Itoa(pid) + "-" + strconv.FormatInt(ticks, 10)}
}

// ParseStaging is the building keeper's pid and start ticks in a staging name, ok when name is
// one: both positive decimals with no sign or leading zero.
func ParseStaging(name string) (int, int64, bool) {
	rest, found := strings.CutPrefix(name, stagingPrefix)
	if !found {
		return 0, 0, false
	}
	p, t, found := strings.Cut(rest, "-")
	if !found || !positive(p) || !positive(t) {
		return 0, 0, false
	}
	pid, perr := strconv.Atoi(p)
	ticks, terr := strconv.ParseInt(t, 10, 64)
	if perr != nil || terr != nil {
		return 0, 0, false
	}
	return pid, ticks, true
}

// positive is whether s is a decimal above zero with no sign or leading zero.
func positive(s string) bool {
	if s == "" || s[0] == '0' {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

// Seat is a member's directory for one team.
type Seat struct{ dir string }

// Dir is the seat's directory.
func (s Seat) Dir() string { return must("seat", s.dir) }

// Bundle is the seat's bundle record, placed by area C.
func (s Seat) Bundle() string { return s.Dir() + "/seat.json" }

// Token is the seat's login token, placed by area C.
func (s Seat) Token() string { return s.Dir() + "/token" }

// Lock is the seat lock.
func (s Seat) Lock() string { return s.Dir() + "/seat.lock" }

// Store is the member's state for the team.
func (s Seat) Store() string { return s.Dir() + "/" + storeFile }

// Report is the seat's report, which carries the run id of the session that wrote it.
func (s Seat) Report() string { return s.Dir() + "/report.json" }

// LastLog is the last session's log, kept with the seat.
func (s Seat) LastLog() string { return s.Dir() + "/last.log" }

// RosterCache is the team's last verified roster, which composes sends before the first
// verification of a link (n3d-D3).
func (s Seat) RosterCache() string { return s.Dir() + "/roster.json" }

// Work is the seat's work ledger, the open items `teamchat work` keeps (issue 74).
func (s Seat) Work() string { return s.Dir() + "/work.json" }

// WorkLock is held by `teamchat work` while it reads and replaces the ledger, so two runs of it
// never lose each other's row; the seat lock is the link's for the session's life.
func (s Seat) WorkLock() string { return s.Dir() + "/work.lock" }

// Run is one session's runtime directory: the keeper (teamchat run) and the link
// (teamchat link) and what each holds (B 2.4).
type Run struct{ dir string }

// Dir is the session's runtime directory.
func (r Run) Dir() string { return must("run", r.dir) }

// KeeperLock is held by the keeper for the session's life.
func (r Run) KeeperLock() string { return r.Dir() + "/keeper.lock" }

// KeeperJSON is the keeper's record.
func (r Run) KeeperJSON() string { return r.Dir() + "/keeper.json" }

// KeeperLog is the keeper's log.
func (r Run) KeeperLog() string { return r.Dir() + "/keeper.log" }

// LinkSock is the link's socket.
func (r Run) LinkSock() string { return r.Dir() + "/link.sock" }

// LinkLock is held by the link while it runs.
func (r Run) LinkLock() string { return r.Dir() + "/link.lock" }

// LinkLog is the link's log.
func (r Run) LinkLog() string { return r.Dir() + "/link.log" }

// Settings is the per-launch copy of the kit's session settings.
func (r Run) Settings() string { return r.Dir() + "/" + settingsFile }

// Session is the session's record.
func (r Run) Session() string { return r.Dir() + "/session.json" }

// PID is the keeper's and the session's pids with their start times (B 2.4.1), which the
// leftover sweep and the host's kit pruning read.
func (r Run) PID() string { return r.Dir() + "/session.pid" }

// Status is the status line's record for the session.
func (r Run) Status() string { return r.Dir() + "/status.json" }

// StateRoot records the run's --state root, one absolute path and a newline, so a verb its
// session runs (reach) reads the seats the keeper holds; absent for a run with none.
func (r Run) StateRoot() string { return r.Dir() + "/state-root" }

// Observed is the model and effort the session's status line input reported last.
func (r Run) Observed() string { return r.Dir() + "/observed.json" }

// Verdict is the keeper's judgement of the session against the floor of its launch.
func (r Run) Verdict() string { return r.Dir() + "/verdict.json" }

// Holds records the signals and membership notices the link could not tell the session, by their
// identity, so a restart of the link still shows the seat held for them.
func (r Run) Holds() string { return r.Dir() + "/holds.json" }

// Floor records the launch frame's floor for the session: one line, the wire role, the floor's
// model and its effort, which the session's frame states; absent for a launch with no floor.
func (r Run) Floor() string { return r.Dir() + "/floor" }

// LiaisonMark is present while the link has found the seat to be a team's liaison or room seat. The tool-guard
// hook reads it when the link gives no verdict, and then denies every call: a liaison is guarded
// even when the link is down. Written by the link, never by a session.
func (r Run) LiaisonMark() string { return r.Dir() + "/liaison" }

// StateHome is the XDG state home: $XDG_STATE_HOME when it is absolute (the XDG spec ignores a
// relative one), else <home>/.local/state.
func StateHome(home, xdgStateHome string) (string, error) {
	if err := checkBase("home", home); err != nil {
		return "", err
	}
	if !filepath.IsAbs(xdgStateHome) {
		return home + "/.local/state", nil
	}
	dir := filepath.Clean(xdgStateHome)
	if err := checkBase("XDG state", dir); err != nil {
		return "", err
	}
	return dir, nil
}

// ProbeState is the fresh state directory of the owner's probe of a team (C 3.3).
func ProbeState(stateHome string, t TeamID) (string, error) {
	if err := checkBase("state", stateHome); err != nil {
		return "", err
	}
	return stateHome + "/" + Product + "/probe/" + t.text(), nil
}

// SeatStore is the owner's seat store under an XDG state home (C 3.7), outside every checkout
// and on no ccy mount.
func SeatStore(stateHome string) (Store, error) {
	if err := checkBase("state", stateHome); err != nil {
		return Store{}, err
	}
	return Store{root: stateHome + "/" + Product + "/seats"}, nil
}

// Store is the owner's seat store.
type Store struct{ root string }

// Root is the seat store's directory.
func (s Store) Root() string { return must("seat store", s.root) }

// Pool is the seats' authoritative records, never mounted into a container.
func (s Store) Pool() string { return s.Root() + "/pool" }

// PoolCheckout is one checkout's seats in the pool.
func (s Store) PoolCheckout(k CheckoutKey) string { return s.Pool() + "/" + k.text() }

// PoolCheckoutRecord is the checkout's real path, so the pool can be listed per checkout.
func (s Store) PoolCheckoutRecord(k CheckoutKey) string {
	return s.PoolCheckout(k) + "/checkout.json"
}

// Session is the seats a ccy session holds, mounted read-write at SessionSeatMount.
func (s Store) Session(n SessionName) string { return s.Root() + "/sessions/" + n.text() }

// Control is the session's control directory, mounted read-only at SessionMembershipMount.
func (s Store) Control(n SessionName) string { return s.Root() + "/control/" + n.text() }

// DesiredFile is the session's desired membership in its control directory.
func (s Store) DesiredFile(n SessionName) string { return s.Control(n) + "/" + desiredFile }

// OperatorSignalFile is the operator's latest signal to the session in its control directory,
// which ccy-sessions notify writes for a host seat (Plan 00265 R87).
func (s Store) OperatorSignalFile(n SessionName) string { return s.Control(n) + "/" + signalFile }

// Released is the quarantine of released seat directories.
func (s Store) Released() string { return s.Root() + "/released" }

// SeatDevice is a seat's one fixed Matrix device id: every take logs in as it (C 3.7.2).
const SeatDevice = "TCSEAT"

// claimSuffix joins a seat or team to the claim of a new directory being placed (C 3.7.3).
const claimSuffix = ".new-"

// PoolTeam is one checkout's pool seats of a team.
func (s Store) PoolTeam(k CheckoutKey, t TeamID) string { return s.PoolCheckout(k) + "/" + t.text() }

// PoolSeat is a pool seat's authoritative record, never mounted into a container.
func (s Store) PoolSeat(k CheckoutKey, t TeamID, n SeatName) PoolSeat {
	return PoolSeat{dir: s.PoolTeam(k, t) + "/" + n.text()}
}

// PoolClaim is the new directory a placement fills before it is swapped in as the pool seat.
func (s Store) PoolClaim(k CheckoutKey, t TeamID, n SeatName, c ClaimID) PoolSeat {
	return PoolSeat{dir: s.PoolSeat(k, t, n).Dir() + claimSuffix + c.text()}
}

// SessionSeat is the copy of a seat's bundle a session holds, with area B's state beside it.
func (s Store) SessionSeat(n SessionName, t TeamID) Seat {
	return Seat{dir: s.Session(n) + "/" + t.text()}
}

// ReleasedSessions is the directory a session's released seat directories are moved into, one
// per team and claim, named as ReleasedSession names them.
func (s Store) ReleasedSessions(n SessionName) string {
	return s.Released() + "/sessions/" + n.text()
}

// ReleasedSession is where a released session seat directory is moved. A release never reads it
// again; the next take of the same session and team reads its work.json alone (issue 178).
func (s Store) ReleasedSession(n SessionName, t TeamID, c ClaimID) Seat {
	return Seat{dir: s.ReleasedSessions(n) + "/" + t.text() + "-" + c.text()}
}

// ReleasedPool is where a released held/ or a replaced pool record is moved, never read again.
func (s Store) ReleasedPool(k CheckoutKey, t TeamID, n SeatName, c ClaimID) string {
	return s.Released() + "/pool/" + k.text() + "/" + t.text() + "/" + n.text() + "-" + c.text()
}

// PoolSeat is a pool seat's directory.
type PoolSeat struct{ dir string }

// Dir is the pool seat's directory.
func (p PoolSeat) Dir() string { return must("pool seat", p.dir) }

// Password is the seat account's password (DC16 (c')), never copied out of the pool.
func (p PoolSeat) Password() string { return p.Dir() + "/" + passwordFile }

// Token is the pool's token in place of the password, should the owner choose DESIGN-v2.md 7.1.
func (p PoolSeat) Token() string { return p.Dir() + "/token" }

// Bundle is the pool's seat.json, which has no claim and no release time.
func (p PoolSeat) Bundle() string { return p.Dir() + "/seat.json" }

// ReleasedRecord is the seat's last release.
func (p PoolSeat) ReleasedRecord() string { return p.Dir() + "/released.json" }

// Held is the holding session's bundle as the pool keeps it, present while a session holds it.
func (p PoolSeat) Held() string { return p.Dir() + "/held" }

// HeldRecord names the holding session and its claim.
func (p PoolSeat) HeldRecord() string { return p.Held() + "/held.json" }

// HeldToken is the holding session's token, kept for the release.
func (p PoolSeat) HeldToken() string { return p.Held() + "/token" }

// HeldBundle is the session copy's seat.json text.
func (p PoolSeat) HeldBundle() string { return p.Held() + "/seat.json" }

// HeldNotice records the disconnected notice judged for a run.
func (p PoolSeat) HeldNotice() string { return p.Held() + "/notice.json" }

// SeatClaim is the new directory a guest placement fills before it is swapped in as the seat.
func (l Layout) SeatClaim(t TeamID, c ClaimID) Seat {
	return Seat{dir: l.State() + "/" + t.text() + claimSuffix + c.text()}
}

// GuestTokenCopy is the teamchat-ctl user's copy of an LXC guest seat's token, which the health
// tick posts the member's disconnected notice with (C 3.6.3).
func GuestTokenCopy(t TeamID, n SeatName) string {
	return CtlState(t) + "/guest/" + n.text() + ".token"
}

// AllocLock is the owner's allocation lock for one checkout, under $XDG_RUNTIME_DIR.
func AllocLock(runtimeDir string, k CheckoutKey) (string, error) {
	if err := checkBase("runtime", runtimeDir); err != nil {
		return "", err
	}
	return runtimeDir + "/" + Product + "/alloc/" + k.text() + ".lock", nil
}
