package lightning

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// mainLook is a long-used team's settings file as Lightning writes it: its look, the account
// signed in to it, the window's place and other settings that are not its look.
const mainLook = "[General]\nlastVersion=0.10.7\n\n" +
	"[accounts]\nactive=@owner:main.example.com\nowner_main.example.com\\deviceId=DEVICEID\n" +
	"owner_main.example.com\\ui\\theme=7\nowner_main.example.com\\userId=@owner:main.example.com\n\n" +
	"[composer]\nenterInsertsNewline=true\n\n" +
	"[downloads]\nfolder=/home/<user>/Downloads\n\n" +
	"[homeserver]\nurl=https://main.example.com\n\n" +
	"[nhekoCompactWidths]\nshell\\roomListWidth=280\n\n" +
	"[session]\nuserId=@owner:main.example.com\n\n" +
	"[shell]\nlastAttachFolder=/home/<user>/Pictures\nroomListWidth=360\nspacesRailVisible=false\n" +
	"windowGeometry\\height=900\nwindowGeometry\\width=1400\nwindowMaximized=true\n\n" +
	"[timeline]\navatars=1\nshowMembershipEvents=false\n\n" +
	"[ui]\nimportedFonts=/home/<user>/.fonts/a.ttf\ninterfaceZoom=110\nlanguage=de\n" +
	"nhekoCompact\\messageLayout=2\ntheme=7\nuiFont=Inter\n"

// mainLookKeys is the look mainLook carries, as Lightning names each key.
var mainLookKeys = map[string]string{
	"composer/enterInsertsNewline":           "true",
	"nhekoCompactWidths/shell/roomListWidth": "280",
	"shell/roomListWidth":                    "360",
	"shell/spacesRailVisible":                "false",
	"timeline/avatars":                       "1",
	"ui/interfaceZoom":                       "110",
	"ui/nhekoCompact/messageLayout":          "2",
	"ui/theme":                               "7",
	"ui/uiFont":                              "Inter",
}

func lookTeam(team, from string) string {
	return `{"team": "` + team + `", "base_url": "` + baseURL + `", "client": "lightning", "lightning_look_from": "` + from + `"}`
}

func (w *world) settingsOf(team string) string {
	return filepath.Join(w.team(team), "config/MatrixClient/matrix-client.conf")
}

// lockOf is the file Lightning holds a lock on while team's instance runs.
func (w *world) lockOf(team string) string {
	return filepath.Join(w.team(team), "data/MatrixClient/matrix-client/instance-matrix-client.lock")
}

func (w *world) copyLook(from, to string) result {
	w.t.Helper()
	return w.run([]string{"copy-look", "--from", from, "--to", to}, "")
}

// TestL18TheLookIsOnlyAppearance holds the allow-list to Lightning's appearance keys: never an
// account, session, homeserver, secret, window place, folder or file path.
func TestL18TheLookIsOnlyAppearance(t *testing.T) {
	if got := lookOf(mainLook); !mapsEqual(got, mainLookKeys) {
		t.Fatalf("lookOf = %v, want %v", got, mainLookKeys)
	}
	for _, key := range lookKeys {
		lower := strings.ToLower(key)
		for _, banned := range []string{
			"accounts/", "session/", "homeserver", "secret", "keyring", "pendingsign",
			"geometry", "folder", "importedfonts", "language", "token", "device",
		} {
			if strings.Contains(lower, banned) {
				t.Errorf("look key %q is not appearance (%q)", key, banned)
			}
		}
	}
	if !slices.IsSorted(lookKeys) || len(slices.Compact(slices.Clone(lookKeys))) != len(lookKeys) {
		t.Error("lookKeys is not sorted and unique")
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

// TestL18ApplySeedsANewTeamWithTheNamedTeamsLook holds that an absent settings file is seeded
// with its homeserver and the allow-listed keys of the named team's file, nothing else of it.
func TestL18ApplySeedsANewTeamWithTheNamedTeamsLook(t *testing.T) {
	w := newWorld(t)
	w.write(w.settingsOf("team-a"), mainLook)
	r := w.apply(list(lightningTeam("team-a"), lookTeam("team-b", "team-a")))
	if r.code != term.ExitOK || !strings.Contains(r.out, "CHANGED\t"+w.settingsOf("team-b")+"\n") {
		t.Fatalf("%+v", r)
	}
	got := w.read(w.settingsOf("team-b"))
	if !strings.HasPrefix(got, "[homeserver]\nurl="+baseURL+"\n") {
		t.Fatalf("seeded %q", got)
	}
	if look := lookOf(got); !mapsEqual(look, mainLookKeys) {
		t.Errorf("seeded look %v", look)
	}
	for _, leak := range []string{
		"main.example.com", "owner", "DEVICEID", "Downloads", "Pictures", "windowGeometry",
		"windowMaximized", "importedFonts", "language", "lastVersion", "showMembershipEvents",
	} {
		if strings.Contains(got, leak) {
			t.Errorf("seeded file holds %q: %q", leak, got)
		}
	}
	if w.mode(w.settingsOf("team-b")) != 0o600 {
		t.Error("seeded mode")
	}
	if w.read(w.settingsOf("team-a")) != mainLook {
		t.Error("the named team's file was changed")
	}
}

// railPreset is a new instance's seed with the spaces rail hidden, as the seed of a team with
// no look source may be (Plan 00265 R20).
const railPreset = "[homeserver]\nurl=" + baseURL + "\n\n[shell]\nspacesRailVisible=false\n"

// TestL18TheSourcesSpacesRailWinsOverThePreset holds that a team seeded from, or given, another
// team's look shows the spaces rail as that team does: its value, or Lightning's default (shown)
// when its file has none, over a hidden-rail preset.
func TestL18TheSourcesSpacesRailWinsOverThePreset(t *testing.T) {
	shown := "[homeserver]\nurl=https://main.example.com\n\n[ui]\ntheme=7\n"
	if got := withLook(railPreset, lookFrom(shown)); !strings.Contains(got, "spacesRailVisible=true\n") ||
		strings.Contains(got, "spacesRailVisible=false") {
		t.Fatalf("a source with the rail shown by default: %q", got)
	}
	hidden := shown + "\n[shell]\nspacesRailVisible=false\n"
	if got := withLook(railPreset, lookFrom(hidden)); !strings.Contains(got, "spacesRailVisible=false\n") {
		t.Fatalf("a source with the rail hidden: %q", got)
	}
	w := newWorld(t)
	w.write(w.settingsOf("team-a"), shown)
	if r := w.apply(list(lightningTeam("team-a"), lookTeam("team-b", "team-a"))); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	if got := w.read(w.settingsOf("team-b")); !strings.Contains(got, "[shell]\nspacesRailVisible=true\n") {
		t.Fatalf("seeded %q", got)
	}
	w.write(w.settingsOf("team-c"), railPreset)
	if r := w.copyLook("team-a", "team-c"); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	if got := w.read(w.settingsOf("team-c")); !strings.Contains(got, "spacesRailVisible=true\n") ||
		strings.Contains(got, "spacesRailVisible=false") {
		t.Fatalf("copied %q", got)
	}
}

// newSeed is a new instance's settings file with no look source: its homeserver, Enter
// inserting a newline in the composer (the owner's choice), the spaces rail hidden and the window
// closing to the system tray (R20).
const newSeed = "[homeserver]\nurl=" + baseURL + "\n\n[composer]\nenterInsertsNewline=true\n\n[shell]\nspacesRailVisible=false\ncloseToTray=true\n"

// TestL18EnterInsertsANewlineUnlessTheSourceSaysOtherwise holds the composer's Enter key: a new
// team's seed makes it insert a newline; a look source's own value, when its file has one, wins,
// and copy-look carries it.
func TestL18EnterInsertsANewlineUnlessTheSourceSaysOtherwise(t *testing.T) {
	w := newWorld(t)
	w.write(w.settingsOf("team-a"), "[homeserver]\nurl=https://main.example.com\n\n[ui]\ntheme=7\n")
	w.write(w.settingsOf("team-c"), "[composer]\nenterInsertsNewline=false\n\n[homeserver]\nurl=https://c.example.com\n")
	r := w.apply(list(lightningTeam("team-a"), lookTeam("team-b", "team-a"), lightningTeam("team-c"),
		lookTeam("team-d", "team-c"), lightningTeam("team-e")))
	if r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	for team, want := range map[string]string{"team-b": "true", "team-d": "false", "team-e": "true"} {
		if got := lookOf(w.read(w.settingsOf(team)))["composer/enterInsertsNewline"]; got != want {
			t.Errorf("%s: enterInsertsNewline %q, want %q", team, got, want)
		}
	}
	if got := w.read(w.settingsOf("team-e")); got != newSeed {
		t.Errorf("no look source: %q", got)
	}
	r = w.copyLook("team-c", "team-b")
	if r.code != term.ExitOK || !strings.Contains(w.read(w.settingsOf("team-b")), "enterInsertsNewline=false\n") {
		t.Errorf("copy-look: %+v", r)
	}
}

// TestL18EveryNewTeamKeepsRunningInTheTray holds the tray preset (R20): every new team, with a
// look source or none, is seeded to keep running in the system tray when its window is closed,
// whatever the source holds, and copy-look never carries the setting, which is not a look.
func TestL18EveryNewTeamKeepsRunningInTheTray(t *testing.T) {
	w := newWorld(t)
	w.write(w.settingsOf("team-a"), "[homeserver]\nurl=https://main.example.com\n\n[shell]\ncloseToTray=false\n")
	if r := w.apply(list(lightningTeam("team-a"), lookTeam("team-b", "team-a"), lightningTeam("team-c"))); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	for _, team := range []string{"team-b", "team-c"} {
		if got := w.read(w.settingsOf(team)); !strings.Contains(got, "closeToTray=true\n") || strings.Contains(got, "closeToTray=false") {
			t.Errorf("%s seeded %q", team, got)
		}
	}
	if r := w.copyLook("team-a", "team-c"); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	if got := w.read(w.settingsOf("team-c")); !strings.Contains(got, "closeToTray=true\n") {
		t.Errorf("copy-look carried the tray setting: %q", got)
	}
}

// TestL18AnExistingSettingsFileIsNeverTouched holds L7 with a look named: a file Lightning
// owns is never rewritten by apply.
func TestL18AnExistingSettingsFileIsNeverTouched(t *testing.T) {
	w := newWorld(t)
	w.write(w.settingsOf("team-a"), mainLook)
	own := "[homeserver]\nurl=" + baseURL + "\n\n[ui]\ntheme=2\n"
	w.write(w.settingsOf("team-b"), own)
	r := w.apply(list(lightningTeam("team-a"), lookTeam("team-b", "team-a")))
	if r.code != term.ExitOK || strings.Contains(r.out, w.settingsOf("team-b")) {
		t.Fatalf("%+v", r)
	}
	if got := w.read(w.settingsOf("team-b")); got != own {
		t.Fatalf("rewritten: %q", got)
	}
}

// TestL18NoNamedFileSeedsAsBeforeAndSaysSo holds that a named team with no settings file yet
// leaves the seed as it was without a look, with a NOLOOK line naming the file looked for.
func TestL18NoNamedFileSeedsAsBeforeAndSaysSo(t *testing.T) {
	w := newWorld(t)
	r := w.apply(list(lookTeam("team-b", "team-a"), lightningTeam("team-a")))
	if r.code != term.ExitOK || !strings.Contains(r.out, "NOLOOK\t"+w.settingsOf("team-a")+"\n") {
		t.Fatalf("%+v", r)
	}
	if got := w.read(w.settingsOf("team-b")); got != newSeed {
		t.Fatalf("seeded %q", got)
	}
	linked := newWorld(t)
	symlink(t, filepath.Join(linked.home, "target"), linked.settingsOf("team-a"))
	if r := linked.apply(list(lookTeam("team-b", "team-a"), lightningTeam("team-a"))); r.code != term.ExitConfig ||
		!strings.Contains(r.errOut, "is not a regular file") {
		t.Fatalf("a linked named file: %+v", r)
	}
}

// TestL18TheLookKeyIsChecked holds lightning_look_from to L3's rules: a team listed for
// Lightning, not the entry's own, on a Lightning team; the refusal never quotes the value.
func TestL18TheLookKeyIsChecked(t *testing.T) {
	entry := func(team, extra string) string {
		return `{"team": "` + team + `", "base_url": "` + baseURL + `"` + extra + `}`
	}
	cases := map[string]struct{ stdin, want string }{
		"not a string":    {list(lightningTeam("team-a"), entry("team-b", `, "client": "lightning", "lightning_look_from": 1`)), "team team-b: lightning_look_from must name a team"},
		"null":            {list(lightningTeam("team-a"), entry("team-b", `, "client": "lightning", "lightning_look_from": null`)), "team team-b: lightning_look_from must name a team"},
		"a bad name":      {list(entry("team-b", `, "client": "lightning", "lightning_look_from": "Secret_Name"`)), "team team-b: lightning_look_from must name a team"},
		"on element":      {list(lightningTeam("team-a"), entry("team-b", `, "lightning_look_from": "team-a"`)), "team team-b: lightning_look_from is only for a team whose client is lightning"},
		"itself":          {list(lookTeam("team-b", "team-b")), "team team-b: lightning_look_from must name another team"},
		"not listed":      {list(lookTeam("team-b", "secret-team")), "team team-b: lightning_look_from must name a team listed for lightning"},
		"an element team": {list(elementTeam("team-a"), lookTeam("team-b", "team-a")), "team team-b: lightning_look_from must name a team listed for lightning"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			r := w.run([]string{"check"}, c.stdin)
			if r.code != term.ExitConfig || !strings.Contains(r.errOut, c.want) {
				t.Fatalf("%+v, want %q", r, c.want)
			}
			if strings.Contains(r.errOut, "Secret_Name") || strings.Contains(r.errOut, "secret-team") {
				t.Fatalf("the refusal quotes a value: %q", r.errOut)
			}
		})
	}
	w := newWorld(t)
	if r := w.run([]string{"check"}, list(lookTeam("team-c", "team-a"), lightningTeam("team-a"))); r.code != term.ExitOK {
		t.Fatalf("a valid look: %+v", r)
	}
}

// teamB is a team in use: signed in, with a look of its own in two places (the global key and
// the account's own copy Lightning keeps beside it) and settings that are not its look.
const teamB = "[accounts]\nactive=@me:b.example.com\nme_b.example.com\\deviceId=BDEVICE\n" +
	"me_b.example.com\\ui\\theme=1\n\n" +
	"[homeserver]\nurl=http://192.0.2.20:8448\n\n" +
	"[shell]\nroomListWidth=300\nwindowGeometry\\width=800\n\n" +
	"[ui]\nlanguage=en\ntheme=1\n"

// TestL19CopyLookCopiesOnlyTheLook holds copy-look: the allow-listed keys of the first team's
// file land in the second's, its own copy for its account too, every other key of it kept, its
// homeserver above all; the mode is kept and a second run changes nothing.
func TestL19CopyLookCopiesOnlyTheLook(t *testing.T) {
	w := newWorld(t)
	w.write(w.settingsOf("team-a"), mainLook)
	w.write(w.settingsOf("team-b"), teamB)
	chmod(t, w.settingsOf("team-b"), 0o644)
	r := w.copyLook("team-a", "team-b")
	if r.code != term.ExitOK || r.out != "CHANGED\t"+w.settingsOf("team-b")+"\n" || r.errOut != "" {
		t.Fatalf("%+v", r)
	}
	got := w.read(w.settingsOf("team-b"))
	if look := lookOf(got); !mapsEqual(look, mainLookKeys) {
		t.Errorf("look %v", look)
	}
	for _, kept := range []string{
		"url=http://192.0.2.20:8448\n", "active=@me:b.example.com\n",
		"me_b.example.com\\deviceId=BDEVICE\n", "me_b.example.com\\ui\\theme=7\n", "windowGeometry\\width=800\n", "language=en\n",
	} {
		if !strings.Contains(got, kept) {
			t.Errorf("lost %q: %q", kept, got)
		}
	}
	for _, leak := range []string{"main.example.com", "Downloads", "windowMaximized", "importedFonts", "language=de"} {
		if strings.Contains(got, leak) {
			t.Errorf("copied %q: %q", leak, got)
		}
	}
	if w.mode(w.settingsOf("team-b")) != 0o644 {
		t.Error("the mode changed")
	}
	if again := w.copyLook("team-a", "team-b"); again != (result{term.ExitOK, "", ""}) {
		t.Fatalf("a second run: %+v", again)
	}
}

// TestL19CopyLookSkipsAnOpenInstance holds that a running instance (Lightning's own lock held)
// is left alone, said on stdout, exit 0.
func TestL19CopyLookSkipsAnOpenInstance(t *testing.T) {
	w := newWorld(t)
	w.write(w.settingsOf("team-a"), mainLook)
	w.write(w.settingsOf("team-b"), teamB)
	w.write(w.lockOf("team-b"), "")
	held, err := os.OpenFile(w.lockOf("team-b"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := held.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	r := w.copyLook("team-a", "team-b")
	if r.code != term.ExitOK || r.out != "skipped: team-b is open\n" {
		t.Fatalf("%+v", r)
	}
	if w.read(w.settingsOf("team-b")) != teamB {
		t.Fatal("an open instance's file was changed")
	}
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if r := w.copyLook("team-a", "team-b"); r.code != term.ExitOK || !strings.HasPrefix(r.out, "CHANGED\t") {
		t.Fatalf("closed: %+v", r)
	}
}

// TestL19CopyLookRefusals holds the verb's arguments and the files it may touch.
func TestL19CopyLookRefusals(t *testing.T) {
	w := newWorld(t)
	for _, args := range [][]string{
		{"copy-look"},
		{"copy-look", "--from", "team-a"},
		{"copy-look", "--from", "team-a", "--to"},
		{"copy-look", "--from", "team-a", "--from", "team-b"},
		{"copy-look", "--to", "team-a", "--to", "team-b"},
		{"copy-look", "team-a", "team-b"},
		{"copy-look", "--from", "team-a", "--to", "team-b", "x"},
	} {
		if r := w.run(args, ""); r.code != term.ExitUsage || r.out != "" {
			t.Errorf("%q: %+v", args, r)
		}
	}
	refusals := map[string]struct {
		from, to, want string
	}{
		"a bad name": {"Team_A", "team-b", "--from must match"},
		"the same":   {"team-a", "team-a", "two different teams"},
		"no target":  {"team-a", "team-c", "has no Lightning settings file"},
	}
	w.write(w.settingsOf("team-a"), mainLook)
	for name, c := range refusals {
		if r := w.copyLook(c.from, c.to); r.code != term.ExitConfig || !strings.Contains(r.errOut, c.want) {
			t.Errorf("%s: %+v", name, r)
		}
	}
	symlink(t, filepath.Join(w.home, "target"), w.settingsOf("team-d"))
	if r := w.copyLook("team-a", "team-d"); r.code != term.ExitConfig || !strings.Contains(r.errOut, "is not a regular file") {
		t.Errorf("a linked target: %+v", r)
	}
	w.write(w.settingsOf("team-b"), teamB)
	if r := w.copyLook("team-e", "team-b"); r.code != term.ExitOK || r.out != "skipped: team-e has no Lightning settings file yet\n" {
		t.Errorf("no source: %+v", r)
	}
	if w.read(w.settingsOf("team-b")) != teamB {
		t.Error("changed with no source")
	}
	var out, errOut bytes.Buffer
	app := w.app([]string{"copy-look", "--from", "team-a", "--to", "team-b"}, "", &out, &errOut)
	app.Euid = 0
	if code := app.Run(); code != term.ExitConfig || out.Len() != 0 || w.read(w.settingsOf("team-b")) != teamB {
		t.Errorf("as root: %d %q %q", code, out.String(), errOut.String())
	}
}
