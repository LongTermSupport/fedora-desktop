package lightning

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning/watch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/matrixclients"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	appID   = "org.lightning_matrix.Lightning"
	baseURL = "http://192.0.2.10:8448"
	euid    = 1000
)

// world is one run's home.
type world struct {
	t    *testing.T
	home string
}

// result is what one run did: its exit code and what it printed.
type result struct {
	code        term.ExitCode
	out, errOut string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	return &world{t: t, home: t.TempDir()}
}

func (w *world) app(args []string, stdin string, stdout *bytes.Buffer, stderr *bytes.Buffer) App {
	return App{
		Args: args, Stdin: strings.NewReader(stdin), Stdout: stdout, Stderr: stderr,
		Euid: euid, UID: os.Getuid(),
		Home: func(int) (string, error) { return w.home, nil },
	}
}

func (w *world) run(args []string, stdin string) result {
	w.t.Helper()
	var out, errOut bytes.Buffer
	code := w.app(args, stdin, &out, &errOut).Run()
	return result{code, out.String(), errOut.String()}
}

func (w *world) apply(stdin string) result {
	w.t.Helper()
	return w.run([]string{"apply"}, stdin)
}

func (w *world) root() string { return filepath.Join(w.home, ".var/app", appID) }

func (w *world) team(team string) string { return filepath.Join(w.root(), "teams", team) }

func (w *world) launcher(team string) string {
	return filepath.Join(w.home, ".local/share/applications", "agent-bus-"+team+"-lightning.desktop")
}

// settings is team-a's settings file.
func (w *world) settings() string {
	return filepath.Join(w.team("team-a"), "config/MatrixClient/matrix-client.conf")
}

func (w *world) mode(path string) fs.FileMode {
	w.t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		w.t.Fatal(err)
	}
	return info.Mode().Perm()
}

func (w *world) read(path string) string {
	w.t.Helper()
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		w.t.Fatal(err)
	}
	return string(data)
}

func (w *world) write(path, text string) {
	w.t.Helper()
	mkdir(w.t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func exists(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info != nil
}

func lightningTeam(team string) string {
	return `{"team": "` + team + `", "base_url": "` + baseURL + `", "client": "lightning", "lightning_diagnostics": false}`
}

func elementTeam(team string) string {
	return `{"team": "` + team + `", "base_url": "` + baseURL + `", "client": "element"}`
}

func list(entries ...string) string { return "[" + strings.Join(entries, ", ") + "]" }

// TestL1TheArgumentsAreOneVerb holds that the command is check or apply and nothing else.
func TestL1TheArgumentsAreOneVerb(t *testing.T) {
	w := newWorld(t)
	for _, args := range [][]string{nil, {"verify"}, {"apply", "check"}, {"--apply"}, {"watch", "now"}} {
		r := w.run(args, "[]")
		if r.code != term.ExitUsage || r.out != "" || !strings.Contains(r.errOut, "usage: agent-bus-lightning check|apply|watch") {
			t.Errorf("%q: %+v", args, r)
		}
	}
}

// TestHelpIsAnsweredFirst holds that --help or -h, alone or after any verb, prints the usage on
// stdout and exits 0 before anything is checked or read: not as root, with no home, no stdin.
func TestHelpIsAnsweredFirst(t *testing.T) {
	asks := [][]string{{"--help"}, {"-h"}}
	for _, verb := range HelpVerbs() {
		asks = append(asks, append(slices.Clone(verb), "--help"))
	}
	for _, args := range asks {
		var out, errOut bytes.Buffer
		app := App{
			Args: args, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Euid: 0,
			Home: func(int) (string, error) { t.Fatal("asking for help looked up a home"); return "", nil },
		}
		if code := app.Run(); code != term.ExitOK || errOut.Len() != 0 ||
			!strings.Contains(out.String(), "usage: agent-bus-lightning check|apply|watch|copy-look") {
			t.Errorf("%q: exit %d stdout %q stderr %q", args, code, out.String(), errOut.String())
		}
	}
}

// TestHelpVerbsAreTheDispatchedVerbs holds that HelpVerbs names every verb Run takes, so the help
// detector asks each one.
func TestHelpVerbsAreTheDispatchedVerbs(t *testing.T) {
	var got []string
	for _, v := range HelpVerbs() {
		got = append(got, strings.Join(v, " "))
	}
	if want := []string{"check", "apply", "watch", "copy-look"}; !slices.Equal(got, want) {
		t.Fatalf("HelpVerbs %q, want %q", got, want)
	}
}

// TestL2RootIsRefused holds that the command never runs as root, before reading anything.
func TestL2RootIsRefused(t *testing.T) {
	w := newWorld(t)
	var out, errOut bytes.Buffer
	app := w.app([]string{"apply"}, list(lightningTeam("team-a")), &out, &errOut)
	app.Euid = 0
	if code := app.Run(); code != term.ExitConfig || out.Len() != 0 || !strings.Contains(errOut.String(), "not root") {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
	if exists(w.root()) {
		t.Fatal("root wrote the Lightning tree")
	}
	out.Reset()
	errOut.Reset()
	app = w.watchApp(&out, &errOut, newFakeWatch(t, fstest.MapFS{}, nil).env)
	app.Euid = 0
	if code := app.Run(); code != term.ExitConfig || out.Len() != 0 || !strings.Contains(errOut.String(), "not root") {
		t.Fatalf("watch as root: exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

// TestL3AnInvalidListIsRefused holds each entry to element.py's rules, naming the team and key
// at fault and never the value.
func TestL3AnInvalidListIsRefused(t *testing.T) {
	https := "https://bus.example.com:8448"
	entry := func(extra string) string {
		return `[{"team": "team-a", "base_url": "` + baseURL + `"` + extra + `}]`
	}
	traced := func(tripwire string) string {
		return entry(`, "client": "lightning", "lightning_diagnostics": true, "lightning_tripwire": ` + tripwire)
	}
	httpsEntry := func(caFile string) string {
		return `[{"team": "team-a", "base_url": "` + https + `", "ca_file": ` + caFile + `}]`
	}
	cases := map[string]struct{ stdin, want string }{
		"not JSON":               {"[", "not valid JSON"},
		"a duplicate key":        {`[{"team": "a", "team": "b"}]`, "not valid JSON"},
		"not a list":             {lightningTeam("team-a"), "must be a JSON array"},
		"an entry not object":    {`["team-a"]`, "entry 1: must be an object"},
		"an unknown key":         {entry(`, "port": 1`), "entry 1: the only keys are base_url, ca_file, client, lightning_diagnostics, lightning_look_from, lightning_tripwire, server_name, team"},
		"diagnostics a string":   {entry(`, "client": "lightning", "lightning_diagnostics": "yes"`), "team team-a: lightning_diagnostics must be true or false"},
		"diagnostics null":       {entry(`, "client": "lightning", "lightning_diagnostics": null`), "team team-a: lightning_diagnostics must be true or false"},
		"diagnostics a number":   {entry(`, "client": "lightning", "lightning_diagnostics": 1`), "team team-a: lightning_diagnostics must be true or false"},
		"diagnostics on element": {entry(`, "lightning_diagnostics": true`), "team team-a: lightning_diagnostics is only for a team whose client is lightning"},
		"tripwire on element":    {entry(`, "lightning_tripwire": {"trip": "3G", "max": "4G"}`), "team team-a: lightning_tripwire is only for a team whose lightning_diagnostics is true"},
		"tripwire untraced":      {entry(`, "client": "lightning", "lightning_diagnostics": false, "lightning_tripwire": {"trip": "3G", "max": "4G"}`), "team team-a: lightning_tripwire is only for a team whose lightning_diagnostics is true"},
		"tripwire a string":      {traced(`"3G"`), "team team-a: lightning_tripwire must be an object of exactly trip and max"},
		"tripwire no max":        {traced(`{"trip": "3G"}`), "team team-a: lightning_tripwire must be an object of exactly trip and max"},
		"tripwire another key":   {traced(`{"trip": "3G", "max": "4G", "kill": "now"}`), "team team-a: lightning_tripwire must be an object of exactly trip and max"},
		"tripwire a number":      {traced(`{"trip": 3, "max": "4G"}`), "team team-a: lightning_tripwire trip must be a whole number of M or G"},
		"tripwire in K":          {traced(`{"trip": "3G", "max": "4000000K"}`), "team team-a: lightning_tripwire max must be a whole number of M or G"},
		"tripwire thin margin":   {traced(`{"trip": "3G", "max": "3584M"}`), "team team-a: lightning_tripwire max must be at least 1G above trip"},
		"no team":                {`[{"base_url": "` + baseURL + `"}]`, "entry 1: team is required"},
		"no base_url":            {`[{"team": "team-a"}]`, "entry 1: base_url is required"},
		"a bad team":             {`[{"team": "Team_A", "base_url": "` + baseURL + `"}]`, "entry 1: team must match"},
		"a team not a string":    {`[{"team": 1, "base_url": "` + baseURL + `"}]`, "entry 1: team must match"},
		"http to a name":         {`[{"team": "team-a", "base_url": "http://bus.example.com"}]`, "team team-a: base_url may use http://"},
		"a path":                 {`[{"team": "team-a", "base_url": "` + baseURL + `/_matrix"}]`, "team team-a: base_url must have no path"},
		"a url not a string":     {`[{"team": "team-a", "base_url": 1}]`, "team team-a: base_url must be a URL of printable ASCII"},
		"bad brackets":           {`[{"team": "team-a", "base_url": "https://[bus"}]`, "team team-a: base_url is not a URL"},
		"server_name public":     {entry(`, "server_name": "a.example.com"`), "team team-a: server_name must end in .internal"},
		"server_name one label":  {entry(`, "server_name": "internal"`), "team team-a: server_name must be a lower-case DNS name"},
		"server_name a number":   {entry(`, "server_name": 1`), "team team-a: server_name must be a DNS name"},
		"ca_file on http":        {entry(`, "ca_file": "/etc/a.pem"`), "team team-a: ca_file is only for"},
		"ca_file relative":       {httpsEntry(`"a.pem"`), "team team-a: ca_file must be an absolute path"},
		"ca_file a directory":    {httpsEntry(`"/etc/"`), "team team-a: ca_file must be an absolute path"},
		"ca_file not a string":   {httpsEntry(`["/etc/a.pem"]`), "team team-a: ca_file must be an absolute path"},
		"ca_file a parent step":  {httpsEntry(`"/etc/../a.pem"`), "team team-a: ca_file must be a plain path"},
		"ca_file a newline":      {httpsEntry(`"/etc/a\npem"`), "team team-a: ca_file must be a plain path"},
		"another client":         {entry(`, "client": "nheko"`), "team team-a: client must be one of element, lightning"},
		"a client not a string":  {entry(`, "client": null`), "team team-a: client must be one of"},
		"a team listed twice":    {list(lightningTeam("team-a"), elementTeam("team-a")), "a team is listed more than once"},
		"a secret in the url":    {`[{"team": "team-a", "base_url": "http://u:hunter2@192.0.2.10"}]`, "team team-a: base_url must carry no credentials"},
		"a secret in ca_file":    {entry(`, "ca_file": "/srv/secret-place/a.pem"`), "team team-a: ca_file"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			r := w.apply(c.stdin)
			if r.code != term.ExitConfig || r.out != "" || !strings.Contains(r.errOut, c.want) {
				t.Fatalf("%+v, want %q", r, c.want)
			}
			if strings.Contains(r.errOut, "hunter2") || strings.Contains(r.errOut, "secret-place") {
				t.Fatalf("the refusal quotes a value: %q", r.errOut)
			}
			if exists(filepath.Join(w.home, ".var")) || exists(filepath.Join(w.home, ".local")) {
				t.Fatal("a refused list wrote something")
			}
		})
	}
}

// TestL3AValidListIsAccepted holds the shapes element.py accepts: a default server_name and
// client, an IPv6 literal, https to a name with its CA file.
func TestL3AValidListIsAccepted(t *testing.T) {
	w := newWorld(t)
	stdin := list(
		`{"team": "team-a", "base_url": "`+baseURL+`"}`,
		`{"team": "team-b", "base_url": "http://[2001:db8::1]:8448", "server_name": "b.agent-bus.internal", "client": "element"}`,
		`{"team": "team-c", "base_url": "HTTPS://bus.example.com", "ca_file": "/etc/teamchat/c.pem", "client": "lightning"}`,
		`{"team": "team-d", "base_url": "`+baseURL+`", "client": "lightning", "lightning_diagnostics": true}`,
		`{"team": "team-e", "base_url": "`+baseURL+`", "lightning_diagnostics": false}`,
		trippedTeam("team-f", "3G", "4G"),
	)
	if r := w.run([]string{"check"}, stdin); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
}

// TestL4AUserHoldingPingbusBundlesIsRefused is element.py's check_user, case by case: the user
// holds pingbus bundles when ~/.config/pingbus is there in any form, except when it is a
// directory holding only a consent record pingbus would count.
func TestL4AUserHoldingPingbusBundlesIsRefused(t *testing.T) {
	const record = "accepted 2026-01-01T00:00:00Z\n"
	accepted := func(dir string) string { return filepath.Join(dir, matrixclients.AcceptedFile) }
	cases := map[string]struct {
		make func(w *world, dir string)
		want string
	}{
		"a bundle directory": {func(w *world, dir string) { mkdir(w.t, filepath.Join(dir, "team-a")) }, "holds pingbus bundles"},
		"a file":             {func(w *world, dir string) { w.write(dir, "") }, "holds pingbus bundles"},
		"a dangling symlink": {func(w *world, dir string) {
			mkdir(w.t, filepath.Dir(dir))
			symlink(w.t, filepath.Join(w.home, "nowhere"), dir)
		}, "holds pingbus bundles"},
		"the record beside a bundle": {func(w *world, dir string) {
			w.write(accepted(dir), record)
			mkdir(w.t, filepath.Join(dir, "team-a"))
		}, "holds pingbus bundles"},
		"the record beside a dotfile": {func(w *world, dir string) {
			w.write(accepted(dir), record)
			w.write(filepath.Join(dir, ".env"), "")
		}, "holds pingbus bundles"},
		"a record others can read": {func(w *world, dir string) {
			w.write(accepted(dir), record)
			chmod(w.t, accepted(dir), 0o644)
		}, "acceptance record is not valid"},
		"a record pingbus cannot read": {func(w *world, dir string) {
			w.write(accepted(dir), "clients not-an-app-id\n")
		}, "consent record pingbus can read"},
		"the record a directory": {func(w *world, dir string) { mkdir(w.t, accepted(dir)) }, "acceptance record is not valid"},
		"the record a symlink": {func(w *world, dir string) {
			w.write(filepath.Join(w.home, "real-record"), record)
			mkdir(w.t, dir)
			symlink(w.t, filepath.Join(w.home, "real-record"), accepted(dir))
		}, "acceptance record is not valid"},
		"a linked directory holding the record": {func(w *world, dir string) {
			w.write(accepted(filepath.Join(w.home, "elsewhere")), record)
			mkdir(w.t, filepath.Dir(dir))
			symlink(w.t, filepath.Join(w.home, "elsewhere"), dir)
		}, "holds pingbus bundles"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			c.make(w, filepath.Join(w.home, ".config/pingbus"))
			for _, verb := range []string{"check", "apply"} {
				r := w.run([]string{verb}, list(lightningTeam("team-a")))
				if r.code != term.ExitConfig || r.out != "" || !strings.Contains(r.errOut, c.want) {
					t.Fatalf("%s: %+v, want %q", verb, r, c.want)
				}
			}
			if exists(w.root()) {
				t.Fatal("a refused user got a Lightning tree")
			}
		})
	}
}

// TestL4TheOwnersAcceptanceAlonePasses is check_user's one exception: what cc --teams leaves,
// the owner's consent record alone, in its older form or one naming its clients; and a user with
// no pingbus directory at all.
func TestL4TheOwnersAcceptanceAlonePasses(t *testing.T) {
	for name, record := range map[string]string{
		"an older record":          "accepted 2026-01-01T00:00:00Z\n",
		"a record naming a client": "accepted 2026-01-01T00:00:00Z\nclients " + appID + "\n",
		"no pingbus directory":     "",
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if record == "" {
				mkdir(t, filepath.Join(w.home, ".config"))
			} else {
				w.write(filepath.Join(w.home, ".config/pingbus", matrixclients.AcceptedFile), record)
			}
			if r := w.run([]string{"check"}, "[]"); r.code != term.ExitOK {
				t.Fatalf("%+v", r)
			}
		})
	}
}

// TestL4ARecordOfAnotherUserDoesNotCount judges the record's owner by the uid the run is given,
// so no test gives a file away.
func TestL4ARecordOfAnotherUserDoesNotCount(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.home, ".config/pingbus", matrixclients.AcceptedFile), "accepted 2026-01-01T00:00:00Z\n")
	var out, errOut bytes.Buffer
	app := w.app([]string{"check"}, "[]", &out, &errOut)
	app.UID = os.Getuid() + 1
	if code := app.Run(); code != term.ExitConfig || !strings.Contains(errOut.String(), "acceptance record is not valid") {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
}

// TestL4AnUncheckablePingbusDirIsRefused holds that a path that cannot be looked at is a
// refusal, not a pass.
func TestL4AnUncheckablePingbusDirIsRefused(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.home, ".config"), "a file where a directory goes")
	if r := w.run([]string{"check"}, "[]"); r.code != term.ExitConfig || !strings.Contains(r.errOut, "cannot be checked for pingbus bundles") {
		t.Fatalf("%+v", r)
	}
}

// TestL5CheckWritesNothing holds that check validates and refuses only.
func TestL5CheckWritesNothing(t *testing.T) {
	w := newWorld(t)
	if r := w.run([]string{"check"}, list(lightningTeam("team-a"))); r != (result{term.ExitOK, "", ""}) {
		t.Fatalf("%+v", r)
	}
	entries, err := os.ReadDir(w.home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("check wrote %v (%v)", entries, err)
	}
}

// TestL6ToL8ApplyWritesEachLightningTeam holds the directories, the settings file and the
// launcher, their modes, and the CHANGED lines naming each.
func TestL6ToL8ApplyWritesEachLightningTeam(t *testing.T) {
	w := newWorld(t)
	stdin := list(lightningTeam("team-a"), elementTeam("team-b"))
	r := w.apply(stdin)
	if r.code != term.ExitOK || r.errOut != "" {
		t.Fatalf("%+v", r)
	}
	team := w.team("team-a")
	for _, dir := range []string{filepath.Dir(team), team, team + "/data", team + "/config", team + "/cache"} {
		if got := w.mode(dir); got != 0o700 {
			t.Errorf("%s: mode %o, want 700", dir, got)
		}
	}
	if got := w.read(w.settings()); got != newSeed {
		t.Errorf("settings %q", got)
	}
	if got := w.mode(w.settings()); got != 0o600 {
		t.Errorf("settings mode %o", got)
	}
	w.checkLauncher()
	if exists(w.team("team-b")) || exists(w.launcher("team-b")) {
		t.Error("an Element team got a Lightning instance")
	}
	lines := strings.Split(strings.TrimSuffix(r.out, "\n"), "\n")
	for _, path := range []string{team + "/data", w.settings(), w.launcher("team-a")} {
		if !slices.Contains(lines, "CHANGED\t"+path) {
			t.Errorf("no CHANGED line for %s in %q", path, r.out)
		}
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "CHANGED\t") {
			t.Errorf("stdout line %q", line)
		}
	}
	if again := w.apply(stdin); again != (result{term.ExitOK, "", ""}) {
		t.Fatalf("a second run: %+v", again)
	}
}

// checkLauncher holds team-a's launcher to the design's text, every path absolute, mode 0644.
func (w *world) checkLauncher() {
	w.t.Helper()
	root := w.root()
	want := "[Desktop Entry]\nType=Application\nName=team-a team (Lightning)\n" +
		"Comment=Watch and command the team-a agent team\n" +
		"Exec=flatpak run --command=env " + appID +
		" XDG_DATA_HOME=" + root + "/teams/team-a/data XDG_CONFIG_HOME=" + root + "/teams/team-a/config" +
		" XDG_CACHE_HOME=" + root + "/teams/team-a/cache" +
		" SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt SSL_CERT_DIR=" + root + "/teamchat-ca" +
		" LIGHTNING_NOTIFICATION_DESKTOP_ENTRY=agent-bus-team-a-lightning LIGHTNING_NOTIFICATION_APP_NAME=team-a" +
		" LIGHTNING_SETTINGS_PRESET=" + root + "/lightning-team-preset.ini lightning-matrix\n" +
		"Icon=" + appID + "\nTerminal=false\nCategories=Network;InstantMessaging;\n"
	if got := w.read(w.launcher("team-a")); got != want {
		w.t.Errorf("launcher\n%s\nwant\n%s", got, want)
	}
	if got := w.mode(w.launcher("team-a")); got != 0o644 {
		w.t.Errorf("launcher mode %o", got)
	}
}

// diagnosticTeam is a lightning team with diagnostics on (Plan 00268 Task 1.4).
func diagnosticTeam(team string) string {
	return `{"team": "` + team + `", "base_url": "` + baseURL + `", "client": "lightning", "lightning_diagnostics": true}`
}

// TestL16DiagnosticsAddTheTracesAndALogFile holds that a team with lightning_diagnostics true
// launches with the memory, sync and GUI-stall traces and a log file in its own cache folder,
// never the stall dump (it interrupts the app's JavaScript), that false is
// the plain launcher, and that turning it on or off rewrites the launcher.
func TestL16DiagnosticsAddTheTracesAndALogFile(t *testing.T) {
	w := newWorld(t)
	root := w.root()
	preset := " LIGHTNING_SETTINGS_PRESET=" + root + "/lightning-team-preset.ini"
	plain := preset + " lightning-matrix\n"
	traced := preset +
		" LIGHTNING_SCROLL_MEMORY_TRACE=1 LIGHTNING_SYNC_TRACE=100" +
		" LIGHTNING_GUI_STALL_TRACE=1000" +
		" lightning-matrix --log-file " + root + "/teams/team-a/cache/lightning-diagnostic.log\n"
	if r := w.apply(list(diagnosticTeam("team-a"))); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	got := w.read(w.launcher("team-a"))
	if !strings.Contains(got, traced) {
		t.Fatalf("diagnostics on, launcher\n%s\nwant a line ending\n%s", got, traced)
	}
	if strings.Contains(got, "LIGHTNING_GUI_STALL_DUMP") {
		t.Fatalf("diagnostics on, launcher sets the stall dump\n%s", got)
	}
	off := `{"team": "team-a", "base_url": "` + baseURL + `", "client": "lightning", "lightning_diagnostics": false}`
	if r := w.apply(list(off)); r.code != term.ExitOK || r.out != "CHANGED\t"+w.launcher("team-a")+"\n" {
		t.Fatalf("turning diagnostics off: %+v", r)
	}
	w.checkLauncher()
	if got := w.read(w.launcher("team-a")); !strings.Contains(got, plain) {
		t.Fatalf("diagnostics off, launcher\n%s", got)
	}
	if r := w.apply(list(diagnosticTeam("team-a"))); r.code != term.ExitOK || r.out != "CHANGED\t"+w.launcher("team-a")+"\n" {
		t.Fatalf("turning diagnostics on: %+v", r)
	}
	if exists(filepath.Join(w.team("team-a"), "cache/lightning-diagnostic.log")) {
		t.Fatal("apply wrote the log file; only Lightning writes it")
	}
}

// execLines is testdata/exec-lines.json, the launchers Plan 00254's acceptance Python is tested
// on too: its exec_line must give each one, so it cannot drift from what apply writes.
type execLines struct {
	Teams []struct {
		Team        string `json:"team"`
		Diagnostics bool   `json:"diagnostics"`
		Launcher    string `json:"launcher"`
		Exec        string `json:"exec"`
	} `json:"teams"`
}

// TestL16TheLaunchersAreTheSharedTable holds that apply writes, for each team of the shared
// table, diagnostics off and on, the launcher the table names with the Exec line it gives.
func TestL16TheLaunchersAreTheSharedTable(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "exec-lines.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table execLines
	if err = json.Unmarshal(data, &table); err != nil {
		t.Fatal(err)
	}
	seen := map[bool]bool{}
	entries := make([]string, 0, len(table.Teams))
	for _, c := range table.Teams {
		seen[c.Diagnostics] = true
		entries = append(entries, fmt.Sprintf(`{"team": %q, "base_url": %q, "client": "lightning", "lightning_diagnostics": %t}`,
			c.Team, baseURL, c.Diagnostics))
	}
	if !seen[false] || !seen[true] {
		t.Fatal("testdata/exec-lines.json needs a team with diagnostics off and one with them on")
	}
	w := newWorld(t)
	if r := w.apply(list(entries...)); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	for _, c := range table.Teams {
		text := w.read(filepath.Join(w.home, c.Launcher))
		var got []string
		for line := range strings.Lines(text) {
			if strings.HasPrefix(line, "Exec=") {
				got = append(got, strings.ReplaceAll(strings.TrimSuffix(line, "\n"), w.home, "{home}"))
			}
		}
		if len(got) != 1 || got[0] != c.Exec {
			t.Errorf("%s (diagnostics %t): Exec lines\n%q\nwant\n%q", c.Team, c.Diagnostics, got, c.Exec)
		}
	}
}

// TestL20TheSharedDefaultsAreWhatApplyTakes holds team-defaults.json, the one home of the
// defaults both plays merge into a Lightning team that names neither key (and Plan 00254's
// acceptance re-applies): apply takes a bare team with them merged in as a traced team with
// that tripwire armed, so a default the writer would refuse cannot ship.
func TestL20TheSharedDefaultsAreWhatApplyTakes(t *testing.T) {
	data, err := os.ReadFile("team-defaults.json")
	if err != nil {
		t.Fatal(err)
	}
	var defaults struct {
		Diagnostics bool `json:"lightning_diagnostics"`
		Tripwire    struct {
			Trip string `json:"trip"`
			Max  string `json:"max"`
		} `json:"lightning_tripwire"`
	}
	if err = json.Unmarshal(data, &defaults); err != nil {
		t.Fatal(err)
	}
	if !defaults.Diagnostics {
		t.Fatal("team-defaults.json: diagnostics are on by default (Plan 00268, issue 541)")
	}
	w := newWorld(t)
	file := filepath.Join(w.team("team-a"), watch.TripwireName)
	if r := w.apply(list(trippedTeam("team-a", defaults.Tripwire.Trip, defaults.Tripwire.Max))); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	if !exists(file) {
		t.Fatalf("no tripwire armed at %s", file)
	}
}

// A lightning team that names no lightning_diagnostics reads as the shared default's value, true
// (issue 604): the meaning the plays and the declaration reader give it. An explicit false stays
// false, and an element team has none.
func TestAnAbsentDiagnosticsKeyReadsAsTheSharedDefault(t *testing.T) {
	bare := `{"team": "team-a", "base_url": "` + baseURL + `", "client": "lightning"}`
	entries, err := parseEntries(list(bare))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !entries[0].diagnostics {
		t.Fatalf("a lightning team with no lightning_diagnostics must read as on: %+v", entries)
	}
	off := `{"team": "team-a", "base_url": "` + baseURL + `", "client": "lightning", "lightning_diagnostics": false}`
	if entries, err = parseEntries(list(off)); err != nil || entries[0].diagnostics {
		t.Fatalf("an explicit false must stay false: %+v %v", entries, err)
	}
	element := `{"team": "team-a", "base_url": "` + baseURL + `"}`
	if entries, err = parseEntries(list(element)); err != nil || entries[0].diagnostics {
		t.Fatalf("an element team has no diagnostics: %+v %v", entries, err)
	}
}

// A tripwire on a bare lightning team (which needs diagnostics on) is accepted exactly because
// the shared default is true.
func TestABareLightningTeamMayNameATripwire(t *testing.T) {
	bare := `{"team": "team-a", "base_url": "` + baseURL + `", "client": "lightning", "lightning_tripwire": {"trip": "3G", "max": "4G"}}`
	if _, err := parseEntries(list(bare)); err != nil {
		t.Fatalf("a bare lightning team with a tripwire: %v", err)
	}
}

// trippedTeam is a traced lightning team with a memory tripwire (Plan 00268 Task 1.8).
func trippedTeam(team, trip, maxSize string) string {
	return `{"team": "` + team + `", "base_url": "` + baseURL + `", "client": "lightning", "lightning_diagnostics": true, ` +
		`"lightning_tripwire": {"trip": "` + trip + `", "max": "` + maxSize + `"}}`
}

// TestL20ATripwireIsWrittenForTheWatch holds the tripwire file in the team's instance folder:
// written from the key, mode 0600, rewritten when the key changes, removed with the key or when
// the team leaves Lightning, and never written or removed through a link.
func TestL20ATripwireIsWrittenForTheWatch(t *testing.T) {
	w := newWorld(t)
	file := filepath.Join(w.team("team-a"), watch.TripwireName)
	if r := w.apply(list(trippedTeam("team-a", "3G", "4G"))); r.code != term.ExitOK || !strings.Contains(r.out, "CHANGED\t"+file+"\n") {
		t.Fatalf("%+v", r)
	}
	if got := w.read(file); got != "trip=3221225472\nmax=4294967296\n" || w.mode(file) != 0o600 {
		t.Fatalf("%q mode %o", got, w.mode(file))
	}
	if r := w.apply(list(trippedTeam("team-a", "3G", "4G"))); r.code != term.ExitOK || r.out != "" {
		t.Fatalf("unchanged: %+v", r)
	}
	if r := w.apply(list(trippedTeam("team-a", "2G", "5G"))); r.out != "CHANGED\t"+file+"\n" || !strings.HasPrefix(w.read(file), "trip=2147483648\n") {
		t.Fatalf("changed: %+v", r)
	}
	if r := w.apply(list(diagnosticTeam("team-a"))); r.out != "CHANGED\t"+file+"\n" || exists(file) {
		t.Fatalf("key dropped: %+v", r)
	}
	w.apply(list(trippedTeam("team-a", "3G", "4G")))
	if r := w.apply(list(elementTeam("team-a"))); !strings.Contains(r.out, "CHANGED\t"+file+"\n") || exists(file) {
		t.Fatalf("moved to Element: %+v", r)
	}
	w.apply(list(trippedTeam("team-a", "3G", "4G")))
	if r := w.apply(list(lightningTeam("team-b"))); !strings.Contains(r.out, "CHANGED\t"+file+"\n") || exists(file) {
		t.Fatalf("no longer declared, its launcher still this path's: %+v", r)
	}

	linked := newWorld(t)
	linked.apply(list(diagnosticTeam("team-b")))
	target := filepath.Join(t.TempDir(), "elsewhere")
	linked.write(target, "x")
	link := filepath.Join(linked.team("team-b"), watch.TripwireName)
	symlink(t, target, link)
	if r := linked.apply(list(trippedTeam("team-b", "3G", "4G"))); r.code != term.ExitConfig || !strings.Contains(r.errOut, "not a regular file") {
		t.Fatalf("a link written through: %+v", r)
	}
	if r := linked.apply(list(diagnosticTeam("team-b"))); r.code != term.ExitConfig || !strings.Contains(r.errOut, "not a regular file") {
		t.Fatalf("a link removed: %+v", r)
	}
	if got := linked.read(target); got != "x" {
		t.Fatalf("the link's target changed: %q", got)
	}
}

// TestL20EachPathDisarmsOnlyTheTeamsItsListNames holds that the v1 and v2 paths, which share the
// teams folder, never disarm each other's teams: a team neither list names keeps its file.
func TestL20EachPathDisarmsOnlyTheTeamsItsListNames(t *testing.T) {
	w := newWorld(t)
	v1File := filepath.Join(w.team("team-a"), watch.TripwireName)
	if r := w.apply(list(trippedTeam("team-a", "3G", "4G"))); r.code != term.ExitOK || !exists(v1File) {
		t.Fatalf("v1 arms: %+v", r)
	}
	urls := map[string]string{"team-b": approvedURL}
	if r := w.v2Apply(list(v2Team("team-b", `, "lightning_diagnostics": true`)), urls, nil); r.code != term.ExitOK {
		t.Fatalf("v2 apply: %+v", r)
	}
	if !exists(v1File) {
		t.Fatal("a v2 apply disarmed a team only the v1 list names")
	}
	if r := w.apply(list(diagnosticTeam("team-a"))); !strings.Contains(r.out, "CHANGED\t"+v1File+"\n") || exists(v1File) {
		t.Fatalf("v1 still disarms its own team: %+v", r)
	}
}

// TestL20ADroppedTeamWhoseLauncherStaysIsDisarmed holds that a team dropped from the path's
// list, whose launcher prune leaves in place (its Exec line edited), loses its tripwire file:
// the path still owns it by that launcher, so no watch goes on applying a stale tripwire.
func TestL20ADroppedTeamWhoseLauncherStaysIsDisarmed(t *testing.T) {
	w := newWorld(t)
	file := filepath.Join(w.team("team-a"), watch.TripwireName)
	w.apply(list(trippedTeam("team-a", "3G", "4G")))
	w.write(w.launcher("team-a"), "[Desktop Entry]\nExec=edited by hand\n")
	r := w.apply(list(lightningTeam("team-b")))
	if r.code != term.ExitOK || !strings.Contains(r.out, "CHANGED\t"+file+"\n") || exists(file) {
		t.Fatalf("a dropped team kept its tripwire: %+v", r)
	}
	if !exists(w.launcher("team-a")) {
		t.Fatal("an edited launcher was removed")
	}

	v2 := newWorld(t)
	v2File := filepath.Join(v2.team("team-a"), watch.TripwireName)
	urls := map[string]string{"team-a": approvedURL, "team-b": approvedURL}
	v2.v2Apply(list(v2Team("team-a", `, "lightning_diagnostics": true, "lightning_tripwire": {"trip": "3G", "max": "4G"}`)), urls, nil)
	v2.write(v2.v2Launcher("team-a"), "[Desktop Entry]\nExec=edited by hand\n")
	if r := v2.v2Apply(list(v2Team("team-b", "")), urls, nil); r.code != term.ExitOK || exists(v2File) {
		t.Fatalf("v2: a dropped team kept its tripwire: %+v", r)
	}
}

// bothListsTeam is team-a as the v1 list gives it, on the v2 path's homeserver, with extra keys.
func bothListsTeam(extra string) string {
	return `{"team": "team-a", "base_url": "` + approvedURL + `", "client": "lightning"` + extra + `}`
}

// TestL20OneTeamOnBothListsIsTheV2Paths holds that a team on the v1 and the v2 list is the v2
// path's alone: while its v2 launcher is in place, the v1 path never writes or removes its
// tripwire file, so the two plays do not fight over it.
func TestL20OneTeamOnBothListsIsTheV2Paths(t *testing.T) {
	w := newWorld(t)
	file := filepath.Join(w.team("team-a"), watch.TripwireName)
	urls := map[string]string{"team-a": approvedURL}
	tripped := `, "lightning_diagnostics": true, "lightning_tripwire": {"trip": "3G", "max": "4G"}`
	if r := w.v2Apply(list(v2Team("team-a", tripped)), urls, nil); r.code != term.ExitOK || !exists(file) {
		t.Fatalf("v2 arms: %+v", r)
	}
	const v2Text = "trip=3221225472\nmax=4294967296\n"
	for _, extra := range []string{
		`, "lightning_diagnostics": true, "lightning_tripwire": {"trip": "2G", "max": "5G"}`,
		`, "lightning_diagnostics": true`,
		``,
	} {
		r := w.apply(list(bothListsTeam(extra)))
		if r.code != term.ExitOK || strings.Contains(r.out, file) || w.read(file) != v2Text {
			t.Fatalf("v1 with %q touched the v2 path's tripwire: %+v", extra, r)
		}
	}
	if r := w.apply(list(elementTeam("team-a"))); r.code != term.ExitOK || strings.Contains(r.out, file) || !exists(file) {
		t.Fatalf("v1 moving it to Element disarmed the v2 path's team: %+v", r)
	}
	if r := w.v2Apply(list(v2Team("team-a", `, "lightning_diagnostics": true`)), urls, nil); !strings.Contains(r.out, "CHANGED\t"+file+"\n") || exists(file) {
		t.Fatalf("v2 still disarms its own team: %+v", r)
	}
}

// TestL9AStaleDiagnosticLauncherIsRemoved holds that a launcher written with diagnostics on is
// still known as this command's when its team moves to Element.
func TestL9AStaleDiagnosticLauncherIsRemoved(t *testing.T) {
	w := newWorld(t)
	w.apply(list(diagnosticTeam("team-a")))
	r := w.apply(list(elementTeam("team-a")))
	if r.code != term.ExitOK || !strings.Contains(r.out, "CHANGED\t"+w.launcher("team-a")+"\n") || exists(w.launcher("team-a")) {
		t.Fatalf("%+v", r)
	}
}

// TestL9ALauncherFromBeforeThePresetIsRemoved holds that a launcher written before the
// notification group and the preset were added (its Exec line without them) is still known as
// this command's when its team moves to Element, with diagnostics off or on.
func TestL9ALauncherFromBeforeThePresetIsRemoved(t *testing.T) {
	for _, diagnostics := range []bool{false, true} {
		w := newWorld(t)
		root := w.root()
		exec := "Exec=flatpak run --command=env " + appID +
			" XDG_DATA_HOME=" + root + "/teams/team-a/data XDG_CONFIG_HOME=" + root + "/teams/team-a/config" +
			" XDG_CACHE_HOME=" + root + "/teams/team-a/cache" +
			" SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt SSL_CERT_DIR=" + root + "/teamchat-ca"
		if diagnostics {
			exec += " LIGHTNING_SCROLL_MEMORY_TRACE=1 LIGHTNING_SYNC_TRACE=100 LIGHTNING_GUI_STALL_TRACE=1000" +
				" lightning-matrix --log-file " + root + "/teams/team-a/cache/lightning-diagnostic.log\n"
		} else {
			exec += " lightning-matrix\n"
		}
		w.write(w.launcher("team-a"), "[Desktop Entry]\n"+exec)
		r := w.apply(list(elementTeam("team-a")))
		if r.code != term.ExitOK || !strings.Contains(r.out, "CHANGED\t"+w.launcher("team-a")+"\n") || exists(w.launcher("team-a")) {
			t.Fatalf("diagnostics %v: %+v", diagnostics, r)
		}
	}
}

// TestL6AWrongModeIsPutRight holds that a directory with a wider mode is narrowed and named.
func TestL6AWrongModeIsPutRight(t *testing.T) {
	w := newWorld(t)
	w.apply(list(lightningTeam("team-a")))
	data := w.team("team-a") + "/data"
	chmod(t, data, 0o755)
	if r := w.apply(list(lightningTeam("team-a"))); r.code != term.ExitOK || r.out != "CHANGED\t"+data+"\n" || w.mode(data) != 0o700 {
		t.Fatalf("%+v", r)
	}
}

// TestL6ANonDirectoryIsRefused holds that a link where a directory goes is refused, never
// followed.
func TestL6ANonDirectoryIsRefused(t *testing.T) {
	w := newWorld(t)
	mkdir(t, filepath.Join(w.home, "elsewhere"))
	mkdir(t, filepath.Join(w.root(), "teams"))
	symlink(t, filepath.Join(w.home, "elsewhere"), w.team("team-a"))
	if r := w.apply(list(lightningTeam("team-a"))); r.code != term.ExitConfig || !strings.Contains(r.errOut, "is not a directory") {
		t.Fatalf("%+v", r)
	}
	if entries, err := os.ReadDir(filepath.Join(w.home, "elsewhere")); err != nil || len(entries) != 0 {
		t.Fatalf("the link was followed: %v %v", entries, err)
	}
}

// TestL7TheSettingsFileIsLightningsOnceWritten holds that a settings file already there is never
// rewritten, whatever it holds (a person's rail ticked back on, or no [shell] at all, included),
// and that a link there is refused.
func TestL7TheSettingsFileIsLightningsOnceWritten(t *testing.T) {
	for _, held := range []string{
		"[homeserver]\nurl=https://canonical.example.com\n[other]\nkey=1\n",
		"[homeserver]\nurl=" + baseURL + "\n\n[shell]\nspacesRailVisible=true\n",
	} {
		w := newWorld(t)
		w.write(w.settings(), held)
		if r := w.apply(list(lightningTeam("team-a"))); r.code != term.ExitOK || strings.Contains(r.out, w.settings()) {
			t.Fatalf("%+v", r)
		}
		if got := w.read(w.settings()); got != held {
			t.Fatalf("rewritten: %q, want %q", got, held)
		}
	}
	linked := newWorld(t)
	mkdir(t, filepath.Dir(linked.settings()))
	symlink(t, filepath.Join(linked.home, "target"), linked.settings())
	if r := linked.apply(list(lightningTeam("team-a"))); r.code != term.ExitConfig || !strings.Contains(r.errOut, "is not a regular file") {
		t.Fatalf("a linked settings file: %+v", r)
	}
	if exists(filepath.Join(linked.home, "target")) {
		t.Fatal("the link was followed")
	}
}

// TestL8TheLauncherIsRewrittenWhenItDiffers holds that a changed or wider launcher is put back,
// and a link there refused.
func TestL8TheLauncherIsRewrittenWhenItDiffers(t *testing.T) {
	w := newWorld(t)
	stdin := list(lightningTeam("team-a"))
	w.apply(stdin)
	launcher := w.launcher("team-a")
	want := w.read(launcher)
	w.write(launcher, "[Desktop Entry]\nExec=edited\n")
	if r := w.apply(stdin); r.code != term.ExitOK || r.out != "CHANGED\t"+launcher+"\n" || w.read(launcher) != want {
		t.Fatalf("content: %+v", r)
	}
	chmod(t, launcher, 0o664)
	if r := w.apply(stdin); r.code != term.ExitOK || r.out != "CHANGED\t"+launcher+"\n" || w.mode(launcher) != 0o644 {
		t.Fatalf("mode: %+v", r)
	}
	if err := os.Remove(launcher); err != nil {
		t.Fatal(err)
	}
	symlink(t, filepath.Join(w.home, "target"), launcher)
	if r := w.apply(stdin); r.code != term.ExitConfig || !strings.Contains(r.errOut, "is not a regular file") {
		t.Fatalf("a linked launcher: %+v", r)
	}
}

// TestL8TheLauncherPathIsTheOneCcyTeamsOpens holds that Launcher, which ccy-teams opens a
// Lightning team by, is where apply writes the launcher.
func TestL8TheLauncherPathIsTheOneCcyTeamsOpens(t *testing.T) {
	w := newWorld(t)
	w.apply(list(lightningTeam("team-a")))
	if got := Launcher(w.home, "team-a"); got != w.launcher("team-a") || !exists(got) {
		t.Fatalf("Launcher is %q, apply wrote %q", got, w.launcher("team-a"))
	}
}

// TestL9AStaleLauncherOfOursIsRemoved holds the launcher of a team declared for Element, or not
// declared at all, removed when it is recognisably this command's, and every other file kept.
func TestL9AStaleLauncherOfOursIsRemoved(t *testing.T) {
	w := newWorld(t)
	w.apply(list(lightningTeam("team-a"), lightningTeam("team-b"), lightningTeam("team-c")))
	apps := filepath.Dir(w.launcher("team-a"))
	human := filepath.Join(apps, "agent-bus-notes-lightning.desktop")
	w.write(human, "[Desktop Entry]\nExec=flatpak run "+appID+"\n")
	other := filepath.Join(apps, "other.desktop")
	w.write(other, "[Desktop Entry]\n")
	badName := filepath.Join(apps, "agent-bus-Bad_Name-lightning.desktop")
	w.write(badName, w.read(w.launcher("team-c")))
	// team-a moves to Element, team-b is not declared, team-c stays.
	r := w.apply(list(elementTeam("team-a"), lightningTeam("team-c")))
	if r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	if exists(w.launcher("team-a")) || exists(w.launcher("team-b")) {
		t.Fatal("a stale launcher of ours is still there")
	}
	for _, kept := range []string{w.launcher("team-c"), human, other, badName} {
		if !exists(kept) {
			t.Errorf("%s was removed", kept)
		}
	}
	for _, line := range []string{"CHANGED\t" + w.launcher("team-a"), "CHANGED\t" + w.launcher("team-b")} {
		if !strings.Contains(r.out, line+"\n") {
			t.Errorf("no %q in %q", line, r.out)
		}
	}
}

// TestL9ALinkOrPipeIsNeverOurs holds that a link with our name, even to a launcher of ours, and
// a named pipe are left alone, and the pipe is never opened.
func TestL9ALinkOrPipeIsNeverOurs(t *testing.T) {
	w := newWorld(t)
	w.apply(list(lightningTeam("team-a")))
	target := filepath.Join(w.home, "kept.desktop")
	if err := os.Rename(w.launcher("team-a"), target); err != nil {
		t.Fatal(err)
	}
	symlink(t, target, w.launcher("team-a"))
	if err := syscall.Mkfifo(w.launcher("team-b"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := w.apply("[]"); r.code != term.ExitOK || strings.Contains(r.out, "CHANGED") {
		t.Fatalf("%+v", r)
	}
	if !exists(w.launcher("team-a")) || !exists(target) || !exists(w.launcher("team-b")) {
		t.Fatal("a link, its target or a pipe was removed")
	}
}

// TestL10ASignedInRootIsNeverRemoved holds that a team no longer declared keeps its whole
// instance, named on a KEPT line each run, and that a team moved to Element keeps it unnamed.
func TestL10ASignedInRootIsNeverRemoved(t *testing.T) {
	w := newWorld(t)
	w.apply(list(lightningTeam("team-a"), lightningTeam("team-b")))
	session := filepath.Join(w.team("team-a"), "data/MatrixClient/matrix-client/session")
	w.write(session, "signed in")
	w.write(filepath.Join(w.root(), "teams", "Not_A_Team"), "")
	for range 2 {
		r := w.apply(list(elementTeam("team-b")))
		if r.code != term.ExitOK || !strings.HasSuffix(r.out, "KEPT\t"+w.team("team-a")+"\n") ||
			strings.Contains(r.out, "KEPT\t"+w.team("team-b")) || strings.Contains(r.out, "Not_A_Team") {
			t.Fatalf("%+v", r)
		}
	}
	if !exists(session) || !exists(w.team("team-b")) {
		t.Fatal("a signed-in root was removed")
	}
}

// TestL11AFailurePrintsWhatWasDone holds that a refusal part way through still names each change
// made before it.
func TestL11AFailurePrintsWhatWasDone(t *testing.T) {
	w := newWorld(t)
	mkdir(t, filepath.Join(w.home, "elsewhere"))
	mkdir(t, filepath.Join(w.root(), "teams"))
	symlink(t, filepath.Join(w.home, "elsewhere"), w.team("team-b"))
	r := w.apply(list(lightningTeam("team-a"), lightningTeam("team-b")))
	if r.code != term.ExitConfig || !strings.Contains(r.out, "CHANGED\t"+w.launcher("team-a")+"\n") ||
		!strings.HasPrefix(r.errOut, "agent-bus-lightning: ") {
		t.Fatalf("%+v", r)
	}
}

// TestL12AHomeAnExecLineCannotHoldIsRefused holds that a home a desktop entry's Exec line would
// need to quote is refused, not guessed at, before anything is written.
func TestL12AHomeAnExecLineCannotHoldIsRefused(t *testing.T) {
	w := newWorld(t)
	w.home = filepath.Join(w.home, "a home")
	mkdir(t, w.home)
	if r := w.apply(list(lightningTeam("team-a"))); r.code != term.ExitConfig || !strings.Contains(r.errOut, "Exec line") {
		t.Fatalf("%+v", r)
	}
	if exists(filepath.Join(w.home, ".var")) {
		t.Fatal("wrote under a refused home")
	}
}

// TestL12AHomeThatCannotBeFoundFails holds the passwd lookup's failure as the run's.
func TestL12AHomeThatCannotBeFoundFails(t *testing.T) {
	w := newWorld(t)
	var out, errOut bytes.Buffer
	app := w.app([]string{"check"}, "[]", &out, &errOut)
	app.Home = func(int) (string, error) { return "", errors.New("no such user") }
	if code := app.Run(); code != term.ExitFailure || !strings.Contains(errOut.String(), "no such user") {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
}

// TestL13AVerdictThatCannotBeWrittenFails holds a closed stdout as exit 1.
func TestL13AVerdictThatCannotBeWrittenFails(t *testing.T) {
	w := newWorld(t)
	var errOut bytes.Buffer
	app := w.app([]string{"apply"}, list(lightningTeam("team-a")), nil, &errOut)
	app.Stdout = failingWriter{}
	if code := app.Run(); code != term.ExitFailure || !strings.Contains(errOut.String(), "writing") {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
}

// TestL14TheListCoversTheTeamRoots is Plan 00254 Task 5.4: the one Matrix client list names the
// folder every team's instance lives in, so the issue #251 guards see a session there.
func TestL14TheListCoversTheTeamRoots(t *testing.T) {
	l, err := matrixclients.Load()
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t)
	w.apply(list(lightningTeam("team-a")))
	teams := filepath.Dir(w.team("team-a"))
	rel, err := filepath.Rel(w.home, teams)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(l.ProfilePaths(), rel) {
		t.Fatalf("the Matrix client list's profile paths %v do not name %s", l.ProfilePaths(), rel)
	}
	found, err := l.Present(w.home)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(found, func(f matrixclients.Found) bool { return f.Path == teams }) {
		t.Fatalf("Present does not find the team roots: %v", found)
	}
}

// account is where Lightning keeps userSlug's account in team-a's instance.
func (w *world) account(userSlug string) string {
	return filepath.Join(w.team("team-a"), "data/MatrixClient/matrix-client", userSlug)
}

// TestL15AnInstanceSaysWhetherItHoldsAnAccount holds HoldsAccount to the folder Lightning keeps
// an account in: none in a missing or fresh instance, the person's own folder (the user ID's
// colons and slashes made underscores) and no other's, and an error where it cannot tell.
func TestL15AnInstanceSaysWhetherItHoldsAnAccount(t *testing.T) {
	w := newWorld(t)
	holds := func(team, userID string) bool {
		t.Helper()
		got, err := HoldsAccount(w.home, team, userID)
		if err != nil {
			t.Fatalf("%s %s: %v", team, userID, err)
		}
		return got
	}
	if holds("team-a", "@owner:team-a.agent-bus.internal") {
		t.Fatal("no instance holds an account")
	}
	w.apply(list(lightningTeam("team-a")))
	if holds("team-a", "@owner:team-a.agent-bus.internal") {
		t.Fatal("a fresh instance holds an account")
	}
	mkdir(t, w.account("other_team-a.agent-bus.internal"))
	if holds("team-a", "@owner:team-a.agent-bus.internal") {
		t.Fatal("another person's account counted")
	}
	mkdir(t, w.account("owner_team-a.agent-bus.internal"))
	if !holds("team-a", "@owner:team-a.agent-bus.internal") || holds("team-b", "@owner:team-a.agent-bus.internal") {
		t.Fatal("the account is the person's in this team's instance only")
	}
	mkdir(t, w.account("owner_192.0.2.10_8448"))
	if !holds("team-a", "@owner:192.0.2.10:8448") {
		t.Fatal("a server with a port: every colon is an underscore")
	}
	for _, bad := range []string{"owner:team-a.agent-bus.internal", "@owner", "@:team-a.agent-bus.internal", "@owner:", ""} {
		if _, err := HoldsAccount(w.home, "team-a", bad); err == nil {
			t.Fatalf("user ID %q accepted", bad)
		}
	}
	w.write(w.account("file_team-a.agent-bus.internal"), "")
	if _, err := HoldsAccount(w.home, "team-a", "@file:team-a.agent-bus.internal"); err == nil {
		t.Fatal("a file where the account folder goes is not an answer")
	}
}

// watchStart is the fake clock's first reading in the watch tests.
var watchStart = time.Date(2026, 11, 25, 17, 0, 0, 0, time.UTC)

// fakeWatch is a watch run's world: a clock that moves only when the loop waits, and a step run
// at each wait. After the last step the next wait stops the run.
type fakeWatch struct {
	env    *WatchEnv
	now    time.Time
	steps  []func()
	waits  int
	cancel context.CancelFunc
	// step is how far the clock moves at each wait: watch.Interval unless a test sets it.
	step time.Duration
}

func newFakeWatch(t *testing.T, proc fs.FS, steps []func()) *fakeWatch {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	f := &fakeWatch{now: watchStart, steps: steps, cancel: cancel, step: watch.Interval}
	f.env = &WatchEnv{
		Ctx: ctx, Proc: proc, Run: &execx.Fake{},
		Now:  func() time.Time { return f.now },
		Wait: f.wait,
	}
	return f
}

// wait is one watch.Interval on the fake clock.
func (f *fakeWatch) wait() <-chan time.Time {
	f.waits++
	if len(f.steps) == 0 {
		f.cancel()
		return nil
	}
	f.now = f.now.Add(f.step)
	step := f.steps[0]
	f.steps = f.steps[1:]
	step()
	ready := make(chan time.Time, 1)
	ready <- f.now
	return ready
}

// TestL17GuardWaitIsOneGuardInterval holds that the real wait between looks is
// watch.GuardInterval, on synctest's clock (a bubble starts at midnight UTC, 2000-01-01).
func TestL17GuardWaitIsOneGuardInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		if got := <-GuardWait(); !got.Equal(start.Add(watch.GuardInterval)) {
			t.Fatalf("the wait ended at %v, want %v", got, start.Add(watch.GuardInterval))
		}
	})
}

func (w *world) watchApp(stdout, stderr *bytes.Buffer, env *WatchEnv) App {
	app := w.app([]string{"watch"}, "", stdout, stderr)
	app.Stdin = unreadable{w.t}
	app.Watch = env
	return app
}

// unreadable is a stdin the watch verb must never read.
type unreadable struct{ t *testing.T }

func (u unreadable) Read([]byte) (int, error) {
	u.t.Error("watch read stdin")
	return 0, io.EOF
}

// brokenProc is a /proc that cannot be listed.
type brokenProc struct{}

func (brokenProc) Open(string) (fs.File, error) { return nil, syscall.EACCES }

// lightningProcess puts a Lightning process of uid's into proc, with RSS rssKiB, logging to log.
func lightningProcess(proc fstest.MapFS, uid int, log string, rssKiB int) {
	lightningProcessAt(proc, "4242", uid, log, rssKiB)
}

// lightningProcessAt is lightningProcess with its own pid.
func lightningProcessAt(proc fstest.MapFS, pid string, uid int, log string, rssKiB int) {
	proc[pid+"/comm"] = &fstest.MapFile{Data: []byte("lightning-matri\n")}
	proc[pid+"/cmdline"] = &fstest.MapFile{Data: []byte("lightning-matrix\x00--log-file\x00" + log + "\x00")}
	// Fields 3 to 22 after the name: the state, then utime (14), stime (15) and starttime (22).
	stat := pid + " (lightning-matri) R 0 0 0 0 0 0 0 0 0 0 7 3 0 0 0 0 0 0 555\n"
	proc[pid+"/stat"] = &fstest.MapFile{Data: []byte(stat)}
	proc[pid+"/task/"+pid+"/stat"] = &fstest.MapFile{Data: []byte(stat)}
	proc[pid+"/task/"+pid+"/wchan"] = &fstest.MapFile{Data: []byte("0")}
	proc[pid+"/status"] = &fstest.MapFile{Data: []byte(fmt.Sprintf(
		"Name:\tlightning-matri\nUid:\t%d\t%d\t%d\t%d\nVmRSS:\t%d kB\n", uid, uid, uid, uid, rssKiB))}
}

// silentLog is team-a's diagnostic log, last written at watchStart, team-a applied as a traced
// Lightning team (so its launcher makes it the v1 watch's).
func (w *world) silentLog() string {
	w.t.Helper()
	if r := w.apply(list(diagnosticTeam("team-a"))); r.code != term.ExitOK {
		w.t.Fatalf("apply: %+v", r)
	}
	log := filepath.Join(w.team("team-a"), "cache", "lightning-diagnostic.log")
	w.write(log, "scroll-memory rssKiB=1\n")
	if err := os.Chtimes(log, watchStart, watchStart); err != nil {
		w.t.Fatal(err)
	}
	return log
}

// growingWatch is a watch over one Lightning process of uid's that grows by watch.GrowthKiB at
// the first wait, its log silent throughout, run for six ticks.
func growingWatch(t *testing.T, uid int, log string) *fakeWatch {
	t.Helper()
	proc := fstest.MapFS{}
	lightningProcess(proc, uid, log, 100_000)
	grow := func() { lightningProcess(proc, uid, log, 100_000+watch.GrowthKiB) }
	idle := func() {}
	return newFakeWatch(t, proc, []func(){grow, idle, idle, idle, idle})
}

// TestL17WatchLooksEachIntervalUntilStopped holds that watch reads no stdin, writes nothing to
// stdout, waits watch.Interval between ticks and ends with 0 when stopped.
func TestL17WatchLooksEachIntervalUntilStopped(t *testing.T) {
	w := newWorld(t)
	var out, errOut bytes.Buffer
	f := newFakeWatch(t, fstest.MapFS{}, []func(){func() {}, func() {}})
	if code := w.watchApp(&out, &errOut, f.env).Run(); code != term.ExitOK || out.Len() != 0 {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
	if f.waits != 3 {
		t.Fatalf("%d waits, want three", f.waits)
	}
	if !strings.Contains(errOut.String(), filepath.Join(w.root(), "teams")) {
		t.Fatalf("stderr %q names no folder watched", errOut.String())
	}
	if exists(w.root()) {
		t.Fatal("watch wrote the Lightning tree")
	}
}

// TestL17WatchRecordsAnInstanceUnderTheTeamsFolder holds that watch watches the instances of
// this user's teams folder: a process whose log there fell silent while it grew is recorded
// beside the log, and the log is never written.
func TestL17WatchRecordsAnInstanceUnderTheTeamsFolder(t *testing.T) {
	w := newWorld(t)
	log := w.silentLog()
	var out, errOut bytes.Buffer
	if code := w.watchApp(&out, &errOut, growingWatch(t, euid, log).env).Run(); code != term.ExitOK {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
	record := filepath.Join(w.team("team-a"), "cache", watch.RecordName)
	if got := w.read(record); !strings.Contains(got, "pid=4242 start=555") {
		t.Fatalf("record %q", got)
	}
	if !strings.Contains(errOut.String(), "recorded pid 4242") {
		t.Fatalf("stderr %q", errOut.String())
	}
	if got := w.read(log); got != "scroll-memory rssKiB=1\n" {
		t.Fatalf("Lightning's log was written: %q", got)
	}
}

// TestL17WatchIgnoresAnotherUsersInstance holds that a process of another uid is not watched.
func TestL17WatchIgnoresAnotherUsersInstance(t *testing.T) {
	w := newWorld(t)
	log := w.silentLog()
	var out, errOut bytes.Buffer
	if code := w.watchApp(&out, &errOut, growingWatch(t, euid+1, log).env).Run(); code != term.ExitOK {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
	if exists(filepath.Join(w.team("team-a"), "cache", watch.RecordName)) {
		t.Fatal("another user's instance was recorded")
	}
}

// TestL17WatchArmsATeamsTripwire holds the tripwire's world reaching the watch: a team with a
// tripwire file has MemoryHigh and MemoryMax set on its instance's own Lightning scope, through
// systemctl on the watch's runner.
func TestL17WatchArmsATeamsTripwire(t *testing.T) {
	w := newWorld(t)
	log := w.silentLog()
	w.write(filepath.Join(w.team("team-a"), watch.TripwireName), "trip=3221225472\nmax=4294967296\n")
	scopeDir := "user.slice/app.slice/app-flatpak-" + appID + "-9.scope"
	proc := fstest.MapFS{}
	lightningProcess(proc, euid, log, 100_000)
	proc["4242/cgroup"] = &fstest.MapFile{Data: []byte("0::/" + scopeDir + "\n")}
	cgroup := fstest.MapFS{
		scopeDir + "/memory.current": {Data: []byte("1073741824\n")},
		scopeDir + "/memory.events":  {Data: []byte("high 0\n")},
		scopeDir + "/memory.stat":    {Data: []byte("anon 1073741824\nshmem 0\n")},
		scopeDir + "/memory.high":    {Data: []byte("max\n")},
		scopeDir + "/memory.max":     {Data: []byte("5368709120\n")},
	}
	f := newFakeWatch(t, proc, []func(){func() {}})
	f.env.Cgroup = cgroup
	run := &execx.Fake{}
	run.OnFunc([]string{"systemctl", "--user", "set-property", "--runtime", "app-flatpak-" + appID + "-9.scope"}, func(execx.Cmd) (execx.Result, error) {
		cgroup[scopeDir+"/memory.high"] = &fstest.MapFile{Data: []byte("3758096384\n")}
		cgroup[scopeDir+"/memory.max"] = &fstest.MapFile{Data: []byte("4294967296\n")}
		return execx.Result{}, nil
	})
	f.env.Run = run
	var out, errOut bytes.Buffer
	if code := w.watchApp(&out, &errOut, f.env).Run(); code != term.ExitOK {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
	if !run.Called("systemctl --user set-property --runtime app-flatpak-" + appID + "-9.scope MemoryHigh=3758096384 MemoryMax=4294967296") {
		t.Fatalf("ran %v", run.Calls())
	}
}

// countingProc is a /proc that counts how often it is listed: each full look lists it once.
type countingProc struct {
	fstest.MapFS
	lists int
}

func (c *countingProc) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == "." {
		c.lists++
	}
	return c.MapFS.ReadDir(name)
}

// abortSignals records each signal sent to the instance and runs onSignal, what the signal does to
// the process.
type abortSignals struct {
	sent     []syscall.Signal
	onSignal func()
}

func (s *abortSignals) Signal(_, _ string, sig syscall.Signal) error {
	s.sent = append(s.sent, sig)
	if s.onSignal != nil {
		s.onSignal()
	}
	return nil
}

// TestL23TheWatchGuardsAnArmedInstanceBetweenFullLooks is issue 541: an instance climbed from
// 0.6 GB to the 5 GiB cap in under four minutes and the tripwire captured nothing. A full look,
// which lists /proc and reads every process, is every watch.Interval; the loop waits one
// watch.GuardInterval, looks fully only when an Interval has passed since its last full look,
// and between two of them guards the armed instance's scope. The climb here crosses the line at
// the second second, and is captured at once, ahead of the next full look at 15 s.
func TestL23TheWatchGuardsAnArmedInstanceBetweenFullLooks(t *testing.T) {
	w := newWorld(t)
	log := w.silentLog()
	w.write(filepath.Join(w.team("team-a"), watch.TripwireName), "trip=3221225472\nmax=4294967296\n")
	scopeDir := "user.slice/app.slice/app-flatpak-" + appID + "-9.scope"
	proc := &countingProc{MapFS: fstest.MapFS{}}
	lightningProcess(proc.MapFS, euid, log, 100_000)
	proc.MapFS["4242/cgroup"] = &fstest.MapFile{Data: []byte("0::/" + scopeDir + "\n")}
	// The files a capture reads (watch W17).
	proc.MapFS["4242/smaps_rollup"] = &fstest.MapFile{Data: []byte("Rss: 3145728 kB\n")}
	proc.MapFS["4242/maps"] = &fstest.MapFile{Data: []byte("7f00-7f01 rw-p 00000000 00:00 0 [heap]\n")}
	proc.MapFS["4242/fd/0"] = &fstest.MapFile{Data: []byte("/dev/null"), Mode: fs.ModeSymlink}
	cgroup := fstest.MapFS{
		scopeDir + "/memory.current": {Data: []byte("1073741824\n")},
		scopeDir + "/memory.events":  {Data: []byte("high 0\n")},
		scopeDir + "/memory.stat":    {Data: []byte("anon 1073741824\nshmem 0\n")},
		scopeDir + "/memory.high":    {Data: []byte("3758096384\n")},
		scopeDir + "/memory.max":     {Data: []byte("4294967296\n")},
	}
	climb := func() {
		cgroup[scopeDir+"/memory.stat"] = &fstest.MapFile{Data: []byte("anon 3500000000\nshmem 0\n")}
		cgroup[scopeDir+"/memory.current"] = &fstest.MapFile{Data: []byte("3500000000\n")}
	}
	steps := []func(){func() {}, climb}
	for len(steps) < 20 {
		steps = append(steps, func() {})
	}
	f := newFakeWatch(t, proc, steps)
	f.step = watch.GuardInterval
	f.env.Cgroup = cgroup
	signals := &abortSignals{}
	f.env.Signal = signals
	f.env.Pause = func() <-chan time.Time {
		ch := make(chan time.Time, 1)
		ch <- f.now
		return ch
	}
	run := &execx.Fake{}
	run.OnFunc([]string{"coredumpctl"}, func(execx.Cmd) (execx.Result, error) { return execx.Result{}, nil })
	run.On([]string{"flatpak", "info", appID + ".Debug"}, execx.Result{ExitCode: 1})
	run.On([]string{"notify-send"}, execx.Result{})
	f.env.Run = run
	// SIGABRT ends the process: it leaves /proc, and the pause that follows sees it gone.
	signals.onSignal = func() { clear(proc.MapFS) }
	var out, errOut bytes.Buffer
	if code := w.watchApp(&out, &errOut, f.env).Run(); code != term.ExitOK {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
	folders, err := filepath.Glob(filepath.Join(filepath.Dir(log), "lightning-tripwire-*"))
	if err != nil || len(folders) != 1 {
		t.Fatalf("capture folders %v (%v); stderr %q", folders, err, errOut.String())
	}
	if len(signals.sent) == 0 || signals.sent[0] != syscall.SIGABRT {
		t.Fatalf("signals %v, want SIGABRT after the capture", signals.sent)
	}
	if proc.lists > 2 {
		t.Fatalf("%d full looks over 20 s of guard waits, want two (at the start and after %v)", proc.lists, watch.Interval)
	}
}

// armedInstance is team's instance armed and running as pid in scope app-flatpak-<id>-<n>.scope,
// at 1G, its cgroup in cgroup.
func (w *world) armedInstance(proc, cgroup fstest.MapFS, team, pid, n string) {
	w.t.Helper()
	log := filepath.Join(w.team(team), "cache", "lightning-diagnostic.log")
	w.write(log, "scroll-memory rssKiB=1\n")
	w.write(filepath.Join(w.team(team), watch.TripwireName), "trip=3221225472\nmax=4294967296\n")
	unit := "app-flatpak-" + appID + "-" + n + ".scope"
	scopeDir := "user.slice/app.slice/" + unit
	lightningProcessAt(proc, pid, euid, log, 100_000)
	proc[pid+"/cgroup"] = &fstest.MapFile{Data: []byte("0::/" + scopeDir + "\n")}
	cgroup[scopeDir+"/memory.current"] = &fstest.MapFile{Data: []byte("1073741824\n")}
	cgroup[scopeDir+"/memory.events"] = &fstest.MapFile{Data: []byte("high 0\n")}
	cgroup[scopeDir+"/memory.stat"] = &fstest.MapFile{Data: []byte("anon 1073741824\nshmem 0\n")}
	cgroup[scopeDir+"/memory.high"] = &fstest.MapFile{Data: []byte("3758096384\n")}
	cgroup[scopeDir+"/memory.max"] = &fstest.MapFile{Data: []byte("5368709120\n")}
}

// TestL17EachPathWatchesOnlyItsOwnTeams holds that the v1 and v2 watches, over the one teams
// folder the two paths share, each act only on the instances of the teams its own list put
// there (a launcher of its own family in place), so no instance has two watches.
func TestL17EachPathWatchesOnlyItsOwnTeams(t *testing.T) {
	w := newWorld(t)
	if r := w.apply(list(diagnosticTeam("team-a"))); r.code != term.ExitOK {
		t.Fatalf("v1 apply: %+v", r)
	}
	urls := map[string]string{"team-b": approvedURL}
	if r := w.v2Apply(list(v2Team("team-b", `, "lightning_diagnostics": true`)), urls, nil); r.code != term.ExitOK {
		t.Fatalf("v2 apply: %+v", r)
	}
	unitA := "app-flatpak-" + appID + "-9.scope"
	unitB := "app-flatpak-" + appID + "-10.scope"
	for _, path := range []struct {
		name       string
		v2         bool
		own, other string
	}{{"v1", false, unitA, unitB}, {"v2", true, unitB, unitA}} {
		proc, cgroup := fstest.MapFS{}, fstest.MapFS{}
		w.armedInstance(proc, cgroup, "team-a", "4242", "9")
		w.armedInstance(proc, cgroup, "team-b", "4343", "10")
		f := newFakeWatch(t, proc, []func(){func() {}})
		f.env.Cgroup = cgroup
		run := &execx.Fake{}
		for _, unit := range []string{unitA, unitB} {
			run.OnFunc([]string{"systemctl", "--user", "set-property", "--runtime", unit}, func(execx.Cmd) (execx.Result, error) {
				cgroup["user.slice/app.slice/"+unit+"/memory.max"] = &fstest.MapFile{Data: []byte("4294967296\n")}
				return execx.Result{}, nil
			})
		}
		f.env.Run = run
		var out, errOut bytes.Buffer
		app := w.watchApp(&out, &errOut, f.env)
		if path.v2 {
			app.V2 = &V2Env{}
		}
		app.Run()
		calls := fmt.Sprint(run.Calls())
		if !strings.Contains(calls, path.own) {
			t.Errorf("%s: its own team's scope was not limited: %s %q", path.name, calls, errOut.String())
		}
		if strings.Contains(calls, path.other) {
			t.Errorf("%s: the other path's team's scope was limited: %s", path.name, calls)
		}
	}
}

// TestL17OneTeamOnBothListsHasOnlyTheV2Watch holds that a team on the v1 and the v2 list, both
// launchers in place, is watched by the v2 path alone: the v1 watch steps aside.
func TestL17OneTeamOnBothListsHasOnlyTheV2Watch(t *testing.T) {
	w := newWorld(t)
	urls := map[string]string{"team-a": approvedURL}
	if r := w.v2Apply(list(v2Team("team-a", `, "lightning_diagnostics": true`)), urls, nil); r.code != term.ExitOK {
		t.Fatalf("v2 apply: %+v", r)
	}
	if r := w.apply(list(bothListsTeam(`, "lightning_diagnostics": true`))); r.code != term.ExitOK || !exists(w.launcher("team-a")) {
		t.Fatalf("v1 apply: %+v", r)
	}
	unit := "app-flatpak-" + appID + "-9.scope"
	for _, path := range []struct {
		name    string
		v2, act bool
	}{{"v1", false, false}, {"v2", true, true}} {
		proc, cgroup := fstest.MapFS{}, fstest.MapFS{}
		w.armedInstance(proc, cgroup, "team-a", "4242", "9")
		f := newFakeWatch(t, proc, []func(){func() {}})
		f.env.Cgroup = cgroup
		run := &execx.Fake{}
		run.OnFunc([]string{"systemctl", "--user", "set-property", "--runtime", unit}, func(execx.Cmd) (execx.Result, error) {
			cgroup["user.slice/app.slice/"+unit+"/memory.max"] = &fstest.MapFile{Data: []byte("4294967296\n")}
			return execx.Result{}, nil
		})
		f.env.Run = run
		var out, errOut bytes.Buffer
		app := w.watchApp(&out, &errOut, f.env)
		if path.v2 {
			app.V2 = &V2Env{}
		}
		app.Run()
		if acted := strings.Contains(fmt.Sprint(run.Calls()), unit); acted != path.act {
			t.Errorf("%s watch acted %v, want %v: %v %q", path.name, acted, path.act, run.Calls(), errOut.String())
		}
	}
}

// TestL17AFailedLookFails holds that a /proc that cannot be read ends watch with 1, for systemd
// to restart it, and that watch without its environment fails.
func TestL17AFailedLookFails(t *testing.T) {
	w := newWorld(t)
	var out, errOut bytes.Buffer
	f := newFakeWatch(t, brokenProc{}, nil)
	if code := w.watchApp(&out, &errOut, f.env).Run(); code != term.ExitFailure ||
		!strings.Contains(errOut.String(), "agent-bus-lightning: watch: listing /proc") {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
	errOut.Reset()
	if code := w.watchApp(&out, &errOut, nil).Run(); code != term.ExitFailure {
		t.Fatalf("no environment: exit %d stderr %q", code, errOut.String())
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	mkdir(t, filepath.Dir(link))
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func chmod(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}
