package lightning

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/unitfiles"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/v1names"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const approvedURL = "https://192.0.2.10:8448"

// v2App is a run of the v2 path whose approved records are urls (a team not in it has none) and
// whose consent is consent.
func (w *world) v2App(stdin string, urls map[string]string, consent error, stdout, stderr *bytes.Buffer) App {
	app := w.app([]string{"apply"}, stdin, stdout, stderr)
	app.V2 = &V2Env{
		ApprovedURL: func(team string) (string, bool, error) {
			u, ok := urls[team]
			return u, ok, nil
		},
		Consented: func(string, int) error { return consent },
	}
	return app
}

func (w *world) v2Apply(stdin string, urls map[string]string, consent error) result {
	w.t.Helper()
	var out, errOut bytes.Buffer
	code := w.v2App(stdin, urls, consent, &out, &errOut).Run()
	return result{code, out.String(), errOut.String()}
}

func (w *world) v2Launcher(team string) string {
	return filepath.Join(w.home, ".local/share/applications", paths.Product+"-"+team+"-lightning.desktop")
}

func v2Team(team, extra string) string {
	return `{"team": "` + team + `", "client": "lightning"` + extra + `}`
}

// A v2 team's instance takes its homeserver from the approved record, and its launcher carries
// the v2 name.
func TestV2TheUrlComesFromTheApprovedRecord(t *testing.T) {
	w := newWorld(t)
	r := w.v2Apply(list(v2Team("team-a", "")), map[string]string{"team-a": approvedURL}, nil)
	if r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	if got := w.read(w.settings()); !strings.Contains(got, "url="+approvedURL+"\n") {
		t.Errorf("settings %q lack the approved url", got)
	}
	if !exists(w.v2Launcher("team-a")) || exists(w.launcher("team-a")) {
		t.Errorf("launchers: v2 %v, v1 %v", exists(w.v2Launcher("team-a")), exists(w.launcher("team-a")))
	}
	if got := w.read(w.v2Launcher("team-a")); !strings.Contains(got, "Exec=flatpak run --command=env "+appID) {
		t.Errorf("launcher %q", got)
	}
}

// Diagnostics are kept on the v2 launcher, and an Element entry needs no approved record.
func TestV2DiagnosticsAndElementTeams(t *testing.T) {
	w := newWorld(t)
	stdin := list(v2Team("team-a", `, "lightning_diagnostics": true`), `{"team": "team-b"}`)
	r := w.v2Apply(stdin, map[string]string{"team-a": approvedURL}, nil)
	if r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(w.read(w.v2Launcher("team-a")), "LIGHTNING_SYNC_TRACE=100") {
		t.Error("diagnostics are not on the launcher")
	}
	if exists(w.v2Launcher("team-b")) || exists(w.team("team-b")) {
		t.Error("an Element team got a Lightning instance")
	}
}

// A traced v2 team's lightning_tripwire is written for the watch as v1's is (L20), and dropped
// with the key.
func TestV2ATripwireIsWrittenForTheWatch(t *testing.T) {
	w := newWorld(t)
	urls := map[string]string{"team-a": approvedURL}
	file := filepath.Join(w.team("team-a"), "lightning-tripwire.conf")
	armed := v2Team("team-a", `, "lightning_diagnostics": true, "lightning_tripwire": {"trip": "3G", "max": "4G"}`)
	if r := w.v2Apply(list(armed), urls, nil); r.code != term.ExitOK || !strings.Contains(r.out, "CHANGED\t"+file+"\n") {
		t.Fatalf("%+v", r)
	}
	if got := w.read(file); got != "trip=3221225472\nmax=4294967296\n" || w.mode(file) != 0o600 {
		t.Fatalf("%q mode %o", got, w.mode(file))
	}
	if r := w.v2Apply(list(v2Team("team-a", `, "lightning_diagnostics": true`)), urls, nil); r.code != term.ExitOK || exists(file) {
		t.Fatalf("key dropped: %+v", r)
	}
}

// A Lightning team with no approved record is refused by name, before anything is written.
func TestV2ATeamWithNoApprovedRecordIsRefused(t *testing.T) {
	w := newWorld(t)
	r := w.v2Apply(list(v2Team("team-a", "")), nil, nil)
	if r.code != term.ExitConfig || !strings.Contains(r.errOut, "team team-a: it has no approved record") || exists(w.root()) {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.errOut, "teamchat-lightning: ") {
		t.Errorf("the diagnostic does not name the v2 command: %q", r.errOut)
	}
}

// The approved url is held to the rules a v1 base_url was: an http url to a name is refused.
func TestV2AnApprovedUrlIsChecked(t *testing.T) {
	w := newWorld(t)
	r := w.v2Apply(list(v2Team("team-a", "")), map[string]string{"team-a": "http://bus.example.com"}, nil)
	if r.code != term.ExitConfig || !strings.Contains(r.errOut, "team team-a: base_url may use http://") || exists(w.root()) {
		t.Fatalf("%+v", r)
	}
}

// v2 keeps its recorded consent: without it nothing is written, whatever a pingbus folder holds.
func TestV2NeedsTheRecordedConsent(t *testing.T) {
	w := newWorld(t)
	no := errors.New("no consent recorded")
	r := w.v2Apply(list(v2Team("team-a", "")), map[string]string{"team-a": approvedURL}, no)
	if r.code != term.ExitConfig || !strings.Contains(r.errOut, "no consent recorded") || exists(w.root()) {
		t.Fatalf("%+v", r)
	}
	w.write(filepath.Join(w.home, ".config/pingbus/bundle"), "x")
	if r := w.v2Apply(list(v2Team("team-a", "")), map[string]string{"team-a": approvedURL}, nil); r.code != term.ExitOK {
		t.Fatalf("a v2 run is judged by its consent, not by pingbus bundles: %+v", r)
	}
}

// The declaration's keys only: the url, the server name and the CA are never given.
func TestV2RefusesWhatTheDeclarationNeverHolds(t *testing.T) {
	for key, value := range map[string]string{"base_url": `"` + approvedURL + `"`, "server_name": `"a.internal"`, "ca_file": `"/etc/a.pem"`, "port": "1"} {
		w := newWorld(t)
		r := w.v2Apply(list(v2Team("team-a", `, "`+key+`": `+value)), map[string]string{"team-a": approvedURL}, nil)
		if r.code != term.ExitConfig || !strings.Contains(r.errOut, "entry 1: the only keys are client, lightning_diagnostics, lightning_look_from, lightning_tripwire, team") {
			t.Errorf("%s: %+v", key, r)
		}
	}
}

func TestV2EntriesAreHeldToTheDeclarationsRules(t *testing.T) {
	cases := map[string]struct{ stdin, want string }{
		"another client":      {`[{"team": "team-a", "client": "nheko"}]`, "team team-a: client must be one of element, lightning"},
		"diagnostics element": {`[{"team": "team-a", "lightning_diagnostics": true}]`, "team team-a: lightning_diagnostics is only for"},
		"look from itself":    {list(v2Team("team-a", `, "lightning_look_from": "team-a"`)), "team team-a: lightning_look_from must name another team"},
		"look from unlisted":  {list(v2Team("team-a", `, "lightning_look_from": "team-b"`)), "team team-a: lightning_look_from must name a team listed for lightning"},
		"twice":               {list(v2Team("team-a", ""), v2Team("team-a", "")), "a team is listed more than once"},
		"tripwire untraced": {
			list(v2Team("team-a", `, "lightning_tripwire": {"trip": "3G", "max": "4G"}`)),
			"team team-a: lightning_tripwire is only for a team whose lightning_diagnostics is true",
		},
		"tripwire margin": {
			list(v2Team("team-a", `, "lightning_diagnostics": true, "lightning_tripwire": {"trip": "3G", "max": "3G"}`)),
			"team team-a: lightning_tripwire max must be at least 1G above trip",
		},
	}
	for name, c := range cases {
		w := newWorld(t)
		r := w.v2Apply(c.stdin, map[string]string{"team-a": approvedURL}, nil)
		if r.code != term.ExitConfig || !strings.Contains(r.errOut, c.want) {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// The v2 prune removes only a stale launcher of its own name, and leaves v1's alone.
func TestV2PruneKeepsToItsOwnFamily(t *testing.T) {
	w := newWorld(t)
	urls := map[string]string{"team-a": approvedURL, "team-b": approvedURL}
	if r := w.v2Apply(list(v2Team("team-a", ""), v2Team("team-b", "")), urls, nil); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	v1 := w.launcher("team-c")
	w.write(v1, "[Desktop Entry]\n")
	if r := w.v2Apply(list(v2Team("team-a", "")), urls, nil); r.code != term.ExitOK {
		t.Fatalf("%+v", r)
	}
	if exists(w.v2Launcher("team-b")) || !exists(w.v2Launcher("team-a")) || !exists(v1) {
		t.Errorf("b %v a %v v1 %v", exists(w.v2Launcher("team-b")), exists(w.v2Launcher("team-a")), exists(v1))
	}
	if !exists(w.team("team-b")) {
		t.Error("an instance was removed")
	}
}

// V2 launchers are named for the lookup ccy-teams makes of one.
func TestV2LauncherIsNamedForTheTeamchatFamily(t *testing.T) {
	if got, want := LauncherV2("/h", "team-a"), "/h/.local/share/applications/teamchat-team-a-lightning.desktop"; got != want {
		t.Fatalf("LauncherV2 = %q, want %q", got, want)
	}
}

// The approved record is read from its file: the url, or none for a team never approved.
func TestV2ApprovedURLFromFiles(t *testing.T) {
	root := t.TempDir()
	files := declare.FileApprovals{Path: func(id paths.TeamID) string { return root + paths.ApprovedFile(id) }, GID: -1}
	id, err := paths.ParseTeamID("team-a")
	if err != nil {
		t.Fatal(err)
	}
	mkdir(t, filepath.Dir(files.Path(id)))
	if err := files.Save(id, declare.Gated{
		Humans: []string{"alice"}, Networks: []string{"192.0.2.0/24"}, URL: approvedURL,
		Trust: proto.Forge{Kind: "github", Org: "example-org", Repos: []proto.ForgeRepo{{Repo: "example-org/thing", Branches: []string{"main"}}}},
	}); err != nil {
		t.Fatal(err)
	}
	read := FileApprovedURL(func(id paths.TeamID) string { return files.Path(id) })
	if got, ok, err := read("team-a"); err != nil || !ok || got != approvedURL {
		t.Errorf("team-a: %q %v %v", got, ok, err)
	}
	if _, ok, err := read("team-b"); err != nil || ok {
		t.Errorf("team-b: %v %v", ok, err)
	}
	if _, _, err := read("Not A Team"); err == nil {
		t.Error("a bad team name was read")
	}
}

// v1's removal (Plan 00282 Task 1.3) deletes by its family prefix, read here from the removal
// play itself. Every name the v2 path makes must stay outside that prefix.
func TestV2NamesEscapeTheV1RemovalFamily(t *testing.T) {
	play := readRepoFile(t, "playbooks/imports/play-agent-bus-v1-removal.yml")
	m := regexp.MustCompile(`(?m)^\s*agent_bus_removal_family:\s*(\S+)\s*$`).FindStringSubmatch(play)
	if m == nil {
		t.Fatal("the removal play names no family")
	}
	family := m[1]
	names := []string{
		filepath.Base(LauncherV2("/h", "team-a")), filepath.Base(LauncherV2("/h", "agent-bus")),
		UnitWatch, UnitCapped, CapDropIn, CommandName,
	}
	for _, name := range names {
		if strings.HasPrefix(name, family) {
			t.Errorf("%q starts with the removal family %q", name, family)
		}
	}
	for _, f := range unitfiles.UserUnits() {
		// The six v1 paths every unit lists as inaccessible are v1's names by design (v1names).
		if strings.Contains(strings.ReplaceAll(f.Text, v1names.InaccessiblePaths, ""), family) {
			t.Errorf("%s names the removal family %q", f.Name, family)
		}
		if !strings.HasPrefix(f.Name, paths.Product+"-") {
			t.Errorf("%s does not start with %s-", f.Name, paths.Product)
		}
	}
	watch, _ := unitfiles.LookupUserUnit(UnitWatch)
	if !strings.Contains(watch.Text, "/"+CommandName+" watch") {
		t.Errorf("the watch unit does not run %s", CommandName)
	}
}

// The verb unit prints the text of a user unit, which the play places; an unknown name or a
// wrong argument count is a usage error that prints nothing.
func TestV2UnitVerbPrintsTheUnitText(t *testing.T) {
	for _, f := range unitfiles.UserUnits() {
		var out, errOut bytes.Buffer
		w := newWorld(t)
		code := w.v2App("", nil, nil, &out, &errOut)
		code.Args = []string{"unit", f.Name}
		if got := code.Run(); got != term.ExitOK || out.String() != f.Text {
			t.Errorf("%s: %v %q %q", f.Name, got, out.String(), errOut.String())
		}
	}
	for _, args := range [][]string{{"unit"}, {"unit", "nope.service"}, {"unit", UnitWatch, "x"}} {
		var out, errOut bytes.Buffer
		a := newWorld(t).v2App("", nil, nil, &out, &errOut)
		a.Args = args
		if got := a.Run(); got != term.ExitUsage || out.String() != "" || errOut.String() == "" {
			t.Errorf("%q: %v %q %q", args, got, out.String(), errOut.String())
		}
	}
	var out, errOut bytes.Buffer
	a := newWorld(t).app([]string{"unit", UnitWatch}, "", &out, &errOut)
	if got := a.Run(); got != term.ExitUsage {
		t.Errorf("the v1 path took the unit verb: %v", got)
	}
}

// A team carried over from v1 keeps v1's instance folder; its recorded homeserver must be the
// approved record's, or the run is refused naming both, and nothing is written or overwritten.
func TestV2AnExistingInstanceWithAnotherUrlIsRefused(t *testing.T) {
	w := newWorld(t)
	old := "[homeserver]\nurl=https://198.51.100.7:8448\n\n[accounts]\nsession=kept\n"
	w.write(w.settings(), old)
	r := w.v2Apply(list(v2Team("team-a", "")), map[string]string{"team-a": approvedURL}, nil)
	if r.code != term.ExitConfig {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"team team-a", "https://198.51.100.7:8448", approvedURL} {
		if !strings.Contains(r.errOut, want) {
			t.Errorf("the refusal %q does not name %q", r.errOut, want)
		}
	}
	if got := w.read(w.settings()); got != old {
		t.Errorf("the settings were changed: %q", got)
	}
	if exists(w.v2Launcher("team-a")) {
		t.Error("a launcher was written for a refused team")
	}
}

// An existing instance already on the approved url is kept as it is.
func TestV2AnExistingInstanceOnTheApprovedUrlIsKept(t *testing.T) {
	w := newWorld(t)
	own := "[homeserver]\nurl=" + approvedURL + "\n\n[accounts]\nsession=kept\n"
	w.write(w.settings(), own)
	r := w.v2Apply(list(v2Team("team-a", "")), map[string]string{"team-a": approvedURL}, nil)
	if r.code != term.ExitOK || w.read(w.settings()) != own {
		t.Fatalf("%+v %q", r, w.read(w.settings()))
	}
}

// The play fails with a message, rather than the command exiting 78, on a look source that is
// declared absent.
func TestV2PlanRefusesALookSourceThatIsTakenDown(t *testing.T) {
	play := readRepoFile(t, "playbooks/imports/optional/common/play-teamchat-element.yml")
	for _, want := range []string{"item.lightning_look_from not in teamchat_element_absent", "takes its Lightning look from"} {
		if !strings.Contains(play, want) {
			t.Errorf("the play lacks %q", want)
		}
	}
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Asking teamchat-lightning for help is its own usage, naming it and its unit verb, for every
// verb it takes: V2HelpVerbs, which the help detector asks.
func TestV2HelpNamesTeamchatLightning(t *testing.T) {
	if !slices.ContainsFunc(V2HelpVerbs(), func(v []string) bool { return len(v) == 1 && v[0] == "unit" }) {
		t.Fatalf("V2HelpVerbs() = %q leaves out unit", V2HelpVerbs())
	}
	for _, verb := range V2HelpVerbs() {
		w := newWorld(t)
		var out, errOut bytes.Buffer
		app := w.v2App("", nil, nil, &out, &errOut)
		app.Args = append(slices.Clone(verb), "--help")
		if code := app.Run(); code != term.ExitOK || !strings.Contains(out.String(), CommandName+" ") ||
			!strings.Contains(out.String(), "unit <name>") || strings.Contains(out.String(), "agent-bus") {
			t.Errorf("%q: exit %d stdout %q stderr %q", app.Args, code, out.String(), errOut.String())
		}
	}
}
