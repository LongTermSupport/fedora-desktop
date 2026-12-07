package ftpcamera

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// lookCause is what the failed lookup of a program says, as the run prints it.
func lookCause(name string) string {
	return "could not look for " + name + ": stat /opt/bin/" + name + ": permission denied"
}

// A PATH lookup that fails for any reason but "not installed" is not "not installed": each step
// that needs the program refuses with the cause, never with its absent-program words.
func TestFailedLookupRefusesSortPass(t *testing.T) {
	k := newKit(t)
	k.lookFails("exiftool")
	k.wantCode(k.run("--sort"), term.ExitFailure)
	k.wantErr("ERROR: " + lookCause("exiftool") + "\n")
	if strings.Contains(k.err.String(), "not found") {
		t.Errorf("a failed lookup said not found: %q", k.err.String())
	}
}

func TestFailedLookupRefusesRclone(t *testing.T) {
	k := newKit(t)
	k.writeConfig("RCLONE_REMOTE=" + testRemote + "\n")
	k.lookFails("rclone")
	k.wantCode(k.run("--copy-preflight"), term.ExitFailure)
	k.wantErr("ERROR: " + lookCause("rclone") + "\n")
}

func TestFailedLookupRefusesViewer(t *testing.T) {
	k := serverKit(t)
	k.lookFails("geeqie")
	k.wantCode(k.run("--async", "--view"), term.ExitFailure)
	k.wantErr("ERROR: " + lookCause("geeqie") + "\n")
}

func TestFailedLookupRefusesHotspot(t *testing.T) {
	k := serverKit(t)
	k.lookFails("nmcli")
	k.wantCode(k.run("--hotspot"), term.ExitFailure)
	k.wantErr("ERROR: " + lookCause("nmcli") + "\n")
}

func TestFailedLookupRefusesInhibit(t *testing.T) {
	k := newKit(t)
	k.writeConfig("RCLONE_REMOTE=" + testRemote + "\n")
	k.lookFails("systemd-inhibit")
	k.wantCode(k.run("--push"), term.ExitFailure)
	k.wantErr("ERROR: " + lookCause("systemd-inhibit") + "\n")
	if e := k.fake.Execs(); len(e) != 0 {
		t.Errorf("ran on without the inhibit lock: %v", e)
	}
}

// The launcher is not started in its no-picker default when a picker could not be looked for.
func TestFailedLookupRefusesLauncherPicker(t *testing.T) {
	for _, name := range []string{"gum", "fzf"} {
		k := newKit(t)
		k.lookFails(name)
		k.wantCode(k.run(), term.ExitFailure)
		k.wantErr("ERROR: " + lookCause(name) + "\n")
		if strings.Contains(k.err.String(), "TUI unavailable") {
			t.Errorf("%s: a failed lookup took the no-picker branch: %q", name, k.err.String())
		}
	}
}

// The optional probes say why they are skipped.
func TestFailedLookupSaidByOptionalProbes(t *testing.T) {
	k := newKit(t)
	k.lookFails("nmcli", "iw")
	c := newCLI(k.app().Env)
	if got := c.detectHotspot(t.Context()); got.active {
		t.Error("no hotspot without nmcli")
	}
	if got := c.detectWifi(t.Context()); got != (wifiInfo{}) {
		t.Errorf("wifi %+v without iw", got)
	}
	k.wantErr("WARNING: "+lookCause("nmcli")+", so no hotspot is used\n", "WARNING: "+lookCause("iw")+", so the WiFi band is unknown\n")
}
