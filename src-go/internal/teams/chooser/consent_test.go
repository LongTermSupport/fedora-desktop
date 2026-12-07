package chooser

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/matrixclients"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// S-E4: the Element consent sits inside the flow, for a host seat only, after the seats are
// chosen and before the list is printed, and the record is written as pingbus reads it.

const (
	hostChoose = "CHOICE\t1\tfree\tproj.1+local.host\tdesktop (host)\nDEFAULT\t1\n"
	acceptedAt = "2026-10-15T12:30:00Z"
)

// accepted is where the owner's acceptance lives under the test's home.
type accepted struct{ dir, record string }

func (r *rig) consentRig() accepted {
	r.c.Now = func() time.Time { return time.Date(2026, 10, 15, 12, 30, 0, 0, time.UTC) }
	dir := filepath.Join(r.Env["HOME"], ".config", "pingbus")
	return accepted{dir: dir, record: filepath.Join(dir, "element-accepted")}
}

func (a accepted) exists() bool {
	_, err := os.Lstat(a.record)
	return err == nil
}

func (r *rig) hostSeat() {
	r.On("agent-bus seat choose alpha --type=host", hostChoose, 0)
}

func TestAHostSeatAsksForTheElementConsentAndRecordsIt(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	r.Script.Gum = []string{"YES"}
	exit(t, r.run("--type=host", "1@alpha"), term.ExitOK, r)
	if r.payload.String() != "1@alpha\n" {
		t.Fatalf("payload %q", r.payload.String())
	}
	contains(t, "stderr", r.stderr(), "proj.1+local.host", "runs as you", "Element")
	if !strings.Contains(strings.Join(r.Script.Headings, "\n"), "Matrix consent") {
		t.Fatalf("the heading must say Matrix consent: %q", r.Script.Headings)
	}
	// Security audit H2 and L1: the owner is told plainly that the rules are not a wall, that
	// ccy is the safe choice, and who can direct the agent.
	contains(t, "stderr", r.stderr(), "other routes", "ccy --teams is the safe choice",
		"cannot reach your Matrix sign-in", "signed in to in Element, Nheko or Lightning",
		"No Matrix client is signed in under your home now",
		"Any human listed in a team can direct its agents as you can.")
	if len(r.Script.GumLog) != 1 || !strings.Contains(r.Script.GumLog[0], "--default=false") {
		t.Fatalf("the question must default to No: %v", r.Script.GumLog)
	}
	body, err := os.ReadFile(a.record)
	if err != nil || string(body) != "accepted "+acceptedAt+"\nclients\n" {
		t.Fatalf("record %q, %v", body, err)
	}
	for path, want := range map[string]os.FileMode{a.dir: 0o700, a.record: 0o600} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != want {
			t.Fatalf("%s mode %v (%v), want %v", path, info.Mode().Perm(), err, want)
		}
	}
	if r.Out.Len() != 0 {
		t.Fatalf("stdout %q", r.Out.String())
	}
}

func TestDecliningTheConsentStartsNothingAndRecordsNothing(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	r.Script.Gum = []string{"NO"}
	exit(t, r.run("--type=host", "1@alpha"), term.ExitFailure, r)
	contains(t, "stderr", r.stderr(), "Not started. Nothing was recorded; cc --teams asks again next time.")
	r.lacksOutput(t)
	if a.exists() {
		t.Fatal("a declined consent was recorded")
	}
}

func TestACancelledConsentIsADeclinedOne(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	r.Script.Gum = []string{"CANCEL"}
	exit(t, r.run("--type=host", "1@alpha"), term.ExitFailure, r)
	r.lacksOutput(t)
	if a.exists() {
		t.Fatal("a cancelled consent was recorded")
	}
}

func TestAnAcceptedConsentIsNotAskedAgainForAnySeat(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	teamtest.MustWrite(t, a.record, "accepted earlier\n")
	exit(t, r.run("--type=host", "1@alpha"), term.ExitOK, r)
	if len(r.Script.GumLog) != 0 {
		t.Fatalf("asked again: %v", r.Script.GumLog)
	}
	if r.payload.String() != "1@alpha\n" {
		t.Fatalf("payload %q", r.payload.String())
	}
}

func TestAPodmanSeatNeverAsksForTheElementConsent(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	exit(t, r.run("--type=podman", "1@alpha"), term.ExitOK, r)
	if len(r.Script.GumLog) != 0 {
		t.Fatalf("asked: %v", r.Script.GumLog)
	}
	if a.exists() {
		t.Fatal("a podman launch wrote the host record")
	}
}

func TestTheConsentNamesEveryHandleOfSeveralTeams(t *testing.T) {
	r := newRig(t, alphaCovers+betaWiden)
	r.consentRig()
	r.hostSeat()
	r.On("agent-bus seat choose beta --type=host", "CHOICE\t2\tfree\tproj.2+local.host\tdesktop (host)\nDEFAULT\t2\n", 0)
	r.Script.Gum = []string{"YES"}
	exit(t, r.run("--type=host", "1@alpha,2@beta"), term.ExitOK, r)
	contains(t, "stderr", r.stderr(), "proj.1+local.host", "proj.2+local.host")
	contains(t, "question", r.Script.GumLog[0], "proj.1+local.host", "proj.2+local.host")
	if r.payload.String() != "1@alpha,2@beta\n" {
		t.Fatalf("payload %q", r.payload.String())
	}
}

func TestTheConsentIsAskedAfterTheListIsChosen(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	r.Script.Gum = []string{"YES"}
	exit(t, r.run("--type=host"), term.ExitOK, r)
	if len(r.seatsAsked) != 1 || r.seatsAsked[0] != "alpha/host" {
		t.Fatalf("seats %v", r.seatsAsked)
	}
	if !a.exists() {
		t.Fatal("no record")
	}
	if r.payload.String() != "1@alpha\n" {
		t.Fatalf("payload %q", r.payload.String())
	}
}

func TestASeatThatAgentBusDoesNotOfferCannotBeNamedInTheConsent(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	exit(t, r.run("--type=host", "9@alpha"), 78, r)
	contains(t, "stderr", r.stderr(), "9@alpha", "not one of the seats")
	r.lacksOutput(t)
	if a.exists() {
		t.Fatal("recorded")
	}
}

func TestARecordThatIsASymlinkIsRefusedAndNothingIsWrittenThroughIt(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, a.record); err != nil {
		t.Fatal(err)
	}
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	contains(t, "stderr", r.stderr(), a.record)
	if _, err := os.Lstat(elsewhere); err == nil {
		t.Fatal("written through the symlink")
	}
	r.lacksOutput(t)
}

func TestAFolderThatIsASymlinkIsRefused(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	target := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(a.dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, a.dir); err != nil {
		t.Fatal(err)
	}
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
		t.Fatalf("written through the folder link: %v %v", entries, err)
	}
}

// recorded makes an accepted record with the given modes, as pingbus would find it.
func (a accepted) recorded(t *testing.T, dirMode, fileMode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(a.dir, dirMode); err != nil {
		t.Fatal(err)
	}
	teamtest.MustWrite(t, a.record, "accepted earlier\n")
	for path, mode := range map[string]os.FileMode{a.dir: dirMode, a.record: fileMode} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
}

// pingbus (config.accepted_clients) counts a record only if it is the owner's, owner-only, in a
// folder the owner has; the Go reader holds the same rule so no seat is made for a record
// pingbus would refuse.
func TestARecordOpenToOthersIsRefusedWithHowToFixIt(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	a.recorded(t, 0o700, 0o644)
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	contains(t, "stderr", r.stderr(), a.record, "chmod 600", "remove it")
	r.lacksOutput(t)
	if len(r.Script.GumLog) != 0 {
		t.Fatalf("asked: %v", r.Script.GumLog)
	}
}

func TestARecordOfAnotherOwnerIsRefused(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	a.recorded(t, 0o700, 0o600)
	r.c.UID = func() int { return os.Getuid() + 1 }
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	contains(t, "stderr", r.stderr(), a.dir, "owner")
	r.lacksOutput(t)
}

func TestAFolderOpenToOthersIsRefusedEvenWithAGoodRecord(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	a.recorded(t, 0o755, 0o600)
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	contains(t, "stderr", r.stderr(), a.dir, "chmod 700")
	r.lacksOutput(t)
}

// With no terminal nobody can be asked: Go refuses before any seat is made, whatever the list.
func TestNoRecordAndNoTerminalRefusesBeforeAnySeatIsTaken(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	r.Host.IsTerminal = func(any) bool { return false }
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	contains(t, "stderr", r.stderr(), "terminal", "cc --teams")
	r.lacksOutput(t)
	if a.exists() {
		t.Fatal("recorded")
	}
}

func TestARecordAnswersWithoutATerminalForAFullList(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	a.recorded(t, 0o700, 0o600)
	r.Host.IsTerminal = func(any) bool { return false }
	exit(t, r.run("--type=host", "1@alpha"), term.ExitOK, r)
	if r.payload.String() != "1@alpha\n" {
		t.Fatalf("payload %q", r.payload.String())
	}
}

// Plan 00203 M6, H32: `cc --bus` starts on no team after the same consent. It names no handle,
// prints no list, and says how the session joins a team later.
func TestBusAsksTheConsentAloneAndPrintsNothing(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.Script.Gum = []string{"YES"}
	exit(t, r.run("--type=host", "--bus", ""), term.ExitOK, r)
	r.lacksOutput(t)
	contains(t, "stderr", r.stderr(), "This session joins the teams you add it to later", "ccy-teams session add",
		"runs as you", "ccy --teams is the safe choice")
	if !a.exists() || len(r.Script.GumLog) != 1 || !strings.Contains(r.Script.GumLog[0], "Accept, and start this session on the bus?") {
		t.Fatalf("recorded %v, asked %v", a.exists(), r.Script.GumLog)
	}
	r.Script.GumLog = nil
	exit(t, r.run("--type=host", "--bus"), term.ExitOK, r)
	if len(r.Script.GumLog) != 0 {
		t.Fatalf("an accepted consent is not asked again: %v", r.Script.GumLog)
	}
}

// Plan 00282, the v1 deactivation (V1Deactivated, which teams.Wire sets): `cc --bus` carried the
// agent-bus kit on no team, so it is refused with 78 before the consent is asked or recorded.
func TestBusIsRefusedOnceV1IsDeactivated(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.c.V1Deactivated = true
	exit(t, r.run("--type=host", "--bus"), exitConfig, r)
	r.lacksOutput(t)
	contains(t, "stderr", r.stderr(), "agent-bus (v1) teams are deactivated", "which ccy-teams create makes")
	if a.exists() || len(r.Script.GumLog) != 0 {
		t.Fatalf("recorded %v, asked %v", a.exists(), r.Script.GumLog)
	}
}

// And adding this repository to an agent-bus team's scope, which runs play-agent-bus.yml, is
// refused before its question, with no play run.
func TestWideningAV1TeamIsRefusedOnceV1IsDeactivated(t *testing.T) {
	r := newRig(t, alphaCovers+betaWiden)
	r.c.V1Deactivated = true
	r.Script.Fzf = []string{"|beta"}
	exit(t, r.run("--type=podman"), exitConfig, r)
	r.lacksOutput(t)
	contains(t, "stderr", r.stderr(), "agent-bus (v1) teams are deactivated")
	if len(r.Script.GumLog) != 0 || r.Fake.Called(r.Host.Play) {
		t.Fatalf("asked %v, or the play ran", r.Script.GumLog)
	}
}

func TestBusIsAHostSessionOnNoTeam(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	exit(t, r.run("--type=host", "--bus", "1@alpha"), term.ExitUsage, r)
	exit(t, r.run("--type=podman", "--bus"), term.ExitUsage, r)
	r.Script.Gum = []string{"NO"}
	exit(t, r.run("--type=host", "--bus"), term.ExitFailure, r)
	contains(t, "stderr", r.stderr(), "Not started. Nothing was recorded")
	r.lacksOutput(t)
	if a.exists() {
		t.Fatal("a declined consent was recorded")
	}
}

func TestATeamAloneStillNeedsATerminal(t *testing.T) {
	r := newRig(t, alphaCovers)
	r.Host.IsTerminal = func(any) bool { return false }
	exit(t, r.run("--type=host", "alpha"), term.ExitUsage, r)
	r.lacksOutput(t)
}

// pingbus looks for the record under the owner's passwd home (config._home_of), never under
// HOME, PINGBUS_HOME or XDG_CONFIG_HOME: the chooser reads and writes it there too, so the two
// never disagree about whether the owner accepted.
func TestTheRecordIsUnderThePasswdHomeWhateverTheEnvironmentSays(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	passwd := t.TempDir()
	var asked []int
	r.Host.UserHome = func(uid int) (string, error) {
		asked = append(asked, uid)
		return passwd, nil
	}
	r.Env["PINGBUS_HOME"] = filepath.Join(t.TempDir(), "pingbus-home")
	r.Env["XDG_CONFIG_HOME"] = filepath.Join(t.TempDir(), "xdg")
	r.Script.Gum = []string{"YES"}
	exit(t, r.run("--type=host", "1@alpha"), term.ExitOK, r)
	if len(asked) == 0 || asked[0] != os.Getuid() {
		t.Fatalf("the passwd home was looked up for %v, want this user %d", asked, os.Getuid())
	}
	body, err := os.ReadFile(filepath.Clean(filepath.Join(passwd, ".config", "pingbus", "element-accepted")))
	if err != nil || string(body) != "accepted "+acceptedAt+"\nclients\n" {
		t.Fatalf("record under the passwd home %q, %v", body, err)
	}
	for _, elsewhere := range []string{a.record, r.Env["PINGBUS_HOME"], r.Env["XDG_CONFIG_HOME"]} {
		if _, err := os.Lstat(elsewhere); err == nil {
			t.Fatalf("%s was written", elsewhere)
		}
	}
}

func TestARecordUnderThePasswdHomeAnswersWhenHOMEHasNone(t *testing.T) {
	r := newRig(t, alphaCovers)
	r.consentRig()
	r.hostSeat()
	passwd := t.TempDir()
	r.Host.UserHome = func(int) (string, error) { return passwd, nil }
	dir := filepath.Join(passwd, ".config", "pingbus")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	teamtest.MustWrite(t, filepath.Join(dir, "element-accepted"), "accepted earlier\n")
	exit(t, r.run("--type=host", "1@alpha"), term.ExitOK, r)
	if len(r.Script.GumLog) != 0 {
		t.Fatalf("asked again: %v", r.Script.GumLog)
	}
}

func TestAUserWithNoPasswdHomeCannotBeAsked(t *testing.T) {
	r := newRig(t, alphaCovers)
	r.consentRig()
	r.hostSeat()
	r.Host.UserHome = func(int) (string, error) { return "", errors.New("unknown userid") }
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	contains(t, "stderr", r.stderr(), "passwd", "unknown userid")
	r.lacksOutput(t)
	if len(r.Script.GumLog) != 0 {
		t.Fatalf("asked: %v", r.Script.GumLog)
	}
}

func TestWithoutGumTheConsentCannotBeAsked(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	lookPath := r.Host.LookPath
	r.Host.LookPath = func(name string) (string, error) {
		if name == "gum" {
			return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
		}
		return lookPath(name)
	}
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	contains(t, "stderr", r.stderr(), "gum", "play-claude-yolo.yml")
	if a.exists() {
		t.Fatal("recorded")
	}
}

// clientDir makes listed client name's Flatpak data folder under home, and returns the client.
func clientDir(t *testing.T, home, name string) matrixclients.Client {
	t.Helper()
	list, err := matrixclients.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list.Clients {
		if c.Name == name {
			if err := os.MkdirAll(filepath.Join(home, c.FlatpakDir()), 0o700); err != nil {
				t.Fatal(err)
			}
			return c
		}
	}
	t.Fatalf("the Matrix client list names no %s", name)
	return matrixclients.Client{}
}

// Issue #251: the first answer names the clients found and records them.
func TestTheConsentNamesTheClientsFoundAndRecordsThem(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	element := clientDir(t, r.Env["HOME"], "Element")
	lightning := clientDir(t, r.Env["HOME"], "Lightning")
	r.Script.Gum = []string{"YES"}
	exit(t, r.run("--type=host", "1@alpha"), term.ExitOK, r)
	contains(t, "stderr", r.stderr(), "(found under your home: Element and Lightning)")
	body, err := os.ReadFile(a.record)
	if want := "accepted " + acceptedAt + "\nclients " + element.AppID + " " + lightning.AppID + "\n"; err != nil || string(body) != want {
		t.Fatalf("record %q, %v, want %q", body, err, want)
	}
}

// Issue #251: a record from before records named their clients counts for Element alone, so a
// Nheko profile is asked about again, naming it; yes adds it to the record.
func TestAnOlderRecordIsAskedAgainForANewClient(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	a.recorded(t, 0o700, 0o600)
	nheko := clientDir(t, r.Env["HOME"], "Nheko")
	r.Script.Gum = []string{"YES"}
	exit(t, r.run("--type=host", "1@alpha"), term.ExitOK, r)
	contains(t, "stderr", r.stderr(),
		"You accepted cc --teams seats beside Element. Nheko is now under your home too",
		"so you are asked again, for it.", "(found under your home: Nheko)")
	body, err := os.ReadFile(a.record)
	if want := "accepted " + acceptedAt + "\nclients im.riot.Riot " + nheko.AppID + "\n"; err != nil || string(body) != want {
		t.Fatalf("record %q, %v, want %q", body, err, want)
	}
	if info, err := os.Stat(a.record); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("record mode %v", err)
	}
	r.Script.GumLog = nil
	exit(t, r.run("--type=host", "1@alpha"), term.ExitOK, r)
	if len(r.Script.GumLog) != 0 {
		t.Fatalf("asked a third time: %v", r.Script.GumLog)
	}
}

func TestDecliningANewClientKeepsTheOlderRecord(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	a.recorded(t, 0o700, 0o600)
	clientDir(t, r.Env["HOME"], "Lightning")
	r.Script.Gum = []string{"NO"}
	exit(t, r.run("--type=host", "1@alpha"), term.ExitFailure, r)
	r.lacksOutput(t)
	if body, err := os.ReadFile(a.record); err != nil || string(body) != "accepted earlier\n" {
		t.Fatalf("record %q, %v", body, err)
	}
}

func TestARecordNamingEveryClientFoundIsNotAskedAgain(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	nheko := clientDir(t, r.Env["HOME"], "Nheko")
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	teamtest.MustWrite(t, a.record, "accepted x\nclients "+nheko.AppID+"\n")
	exit(t, r.run("--type=host", "1@alpha"), term.ExitOK, r)
	if len(r.Script.GumLog) != 0 {
		t.Fatalf("asked again: %v", r.Script.GumLog)
	}
}

func TestARecordPingbusCannotReadIsRefused(t *testing.T) {
	r := newRig(t, alphaCovers)
	a := r.consentRig()
	r.hostSeat()
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	teamtest.MustWrite(t, a.record, "clients not-an-app-id\n")
	exit(t, r.run("--type=host", "1@alpha"), 78, r)
	contains(t, "stderr", r.stderr(), a.record, "is not a consent record pingbus can read", "remove it and answer again")
	r.lacksOutput(t)
}
