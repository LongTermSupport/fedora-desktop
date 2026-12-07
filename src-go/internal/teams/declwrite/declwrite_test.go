package declwrite

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare/hostvars"
)

// fixture is a host_vars with other keys the writer must leave alone: a vault value, a comment,
// an anchor, and the two blocks it owns.
const fixture = `---
# the machine's host_vars
user_login: someone
some_secret: !vault |
  $ANSIBLE_VAULT;1.1;AES256
  6162636465
base: &base {a: 1}
derived: *base
teamchat_address: 192.0.2.10
# the teams
teamchat_teams:
  - team: alpha
    state: present
    port: 8448
    description: "The team that builds the thing."
    networks: ["192.0.2.0/24"]
    humans: [alice, bob]
    trust:
      org: example-org
      kind: github
teamchat_lxc_members:
  - team: alpha
    container: box-1
    user: agent
    checkout: /srv/checkouts/thing
    seat: 1
# after the blocks
tail_key: kept
`

func writeFixture(t *testing.T, text string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host.yml")
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func writer(path string) Writer {
	return Writer{Path: path, Hostname: func() (string, error) { return "machine", nil }}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newTeam(id string, port int) Entry {
	e := NewEntry()
	e.SetString("team", id)
	e.SetString("state", "present")
	e.SetInt("port", port)
	e.SetString("description", "Another team.")
	e.SetStrings("networks", []string{"192.0.2.0/24"})
	e.SetStrings("humans", []string{"carol"})
	tr := e.Sub("trust")
	tr.SetString("org", "example-org")
	tr.SetString("kind", "github")
	return e
}

func mustAlpha(t *testing.T, d *Doc) Entry {
	t.Helper()
	e, ok := d.Team("alpha")
	if !ok {
		t.Fatal("team alpha not found")
	}
	return e
}

func mustLXC(t *testing.T, d *Doc) Entry {
	t.Helper()
	e, ok := d.LXCEntry("alpha", "box-1", "/srv/checkouts/thing", 1)
	if !ok {
		t.Fatal("the lxc entry was not found")
	}
	return e
}

func TestAddTeamKeepsEveryOtherLineAndTheMode(t *testing.T) {
	path := writeFixture(t, fixture, 0o640)
	changed, err := writer(path).Edit(func(d *Doc) error { return d.AddTeam(newTeam("beta", 8449)) })
	if err != nil || !changed {
		t.Fatalf("Edit = %v, %v; want a change", changed, err)
	}
	got := read(t, path)
	for _, kept := range []string{
		"# the machine's host_vars\n", "some_secret: !vault |\n  $ANSIBLE_VAULT;1.1;AES256\n  6162636465\n",
		"base: &base {a: 1}\nderived: *base\n", "# the teams\n", "# after the blocks\ntail_key: kept\n",
	} {
		if !strings.Contains(got, kept) {
			t.Errorf("the edit lost %q:\n%s", kept, got)
		}
	}
	if !strings.Contains(got, "\n  - team: \"beta\"\n    state: \"present\"\n    port: 8449\n") {
		t.Errorf("the new entry is not laid out as the file's own:\n%s", got)
	}
	d, err := hostvars.Read([]byte(got))
	if err != nil || len(d.Teams) != 2 || d.Teams[1].ID.String() != "beta" || d.Teams[0].Port != 8448 {
		t.Fatalf("read back %+v, %v", d.Teams, err)
	}
	if len(d.LXC) != 1 {
		t.Errorf("the lxc block changed: %+v", d.LXC)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, %v; want 0640", info, err)
	}
}

func TestChangeAnEntryInPlace(t *testing.T) {
	path := writeFixture(t, fixture, 0o600)
	_, err := writer(path).Edit(func(d *Doc) error {
		e := mustAlpha(t, d)
		e.SetString("description", "Renamed text.")
		e.SetStrings("humans", []string{"alice"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := hostvars.Read([]byte(read(t, path)))
	if err != nil || d.Teams[0].Description != "Renamed text." || len(d.Teams[0].Humans) != 1 || d.Teams[0].Port != 8448 {
		t.Fatalf("read back %+v, %v", d.Teams, err)
	}
}

func TestRemoveAnEntry(t *testing.T) {
	path := writeFixture(t, fixture, 0o600)
	_, err := writer(path).Edit(func(d *Doc) error {
		if !d.DropLXC(mustLXC(t, d)) {
			t.Fatal("the lxc entry was not dropped")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := read(t, path)
	d, err := hostvars.Read([]byte(got))
	if err != nil || len(d.LXC) != 0 || !strings.Contains(got, "tail_key: kept") {
		t.Fatalf("read back %+v, %v:\n%s", d.LXC, err, got)
	}
}

func TestAddTheFirstEntryOfAnAbsentBlock(t *testing.T) {
	path := writeFixture(t, "user_login: someone\nteamchat_address: 192.0.2.10\n", 0o600)
	_, err := writer(path).Edit(func(d *Doc) error { return d.AddTeam(newTeam("beta", 8449)) })
	if err != nil {
		t.Fatal(err)
	}
	got := read(t, path)
	d, err := hostvars.Read([]byte(got))
	if err != nil || len(d.Teams) != 1 || !strings.HasPrefix(got, "user_login: someone\nteamchat_address: 192.0.2.10\n") {
		t.Fatalf("read back %+v, %v:\n%s", d.Teams, err, got)
	}
}

func TestCheckJudgesAnEditAndWritesNothing(t *testing.T) {
	path := writeFixture(t, fixture, 0o600)
	if err := writer(path).Check(func(d *Doc) error { return d.AddTeam(newTeam("beta", 8449)) }); err != nil {
		t.Fatalf("Check of a valid edit = %v", err)
	}
	if err := writer(path).Check(func(d *Doc) error { return d.AddTeam(newTeam("beta", 8448)) }); err == nil {
		t.Fatal("Check of a port taken twice passed")
	}
	if read(t, path) != fixture {
		t.Fatal("Check wrote the file")
	}
}

func TestAListOfMappingsIsEditedAsItems(t *testing.T) {
	text := strings.Replace(fixture, "      kind: github\n",
		"      kind: github\n      repos:\n        - repo: example-org/thing\n          branches: [main]\n", 1)
	path := writeFixture(t, text, 0o600)
	_, err := writer(path).Edit(func(d *Doc) error {
		trust := mustAlpha(t, d).Sub("trust")
		items := trust.Items("repos")
		if len(items) != 1 || items[0].Text("repo") != "example-org/thing" || items[0].Strings("branches")[0] != "main" {
			t.Fatalf("items = %+v", items)
		}
		added := NewEntry()
		added.SetString("repo", "example-org/other")
		trust.SetItems("repos", append(items, added))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := hostvars.Read([]byte(read(t, path)))
	if err != nil || len(d.Teams[0].Trust.Repos) != 2 || d.Teams[0].Trust.Repos[0].Branches[0] != "main" {
		t.Fatalf("read back %+v, %v", d.Teams[0].Trust, err)
	}
}

func TestTakingATeamDownDropsItsLXCAndElementEntriesToo(t *testing.T) {
	withElement := strings.Replace(fixture, "# after the blocks\n", "teamchat_element_teams:\n  - team: alpha\n# after the blocks\n", 1)
	path := writeFixture(t, withElement, 0o600)
	absent := func(d *Doc, dropElement bool) {
		e := mustAlpha(t, d)
		e.SetString("state", "absent")
		for _, k := range []string{"port", "description", "networks", "humans", "trust"} {
			e.Unset(k)
		}
		if !d.DropLXC(mustLXC(t, d)) {
			t.Fatal("the lxc entry was not dropped")
		}
		if dropElement {
			for _, el := range d.Element() {
				d.DropElement(el)
			}
		}
	}
	if _, err := writer(path).Edit(func(d *Doc) error { absent(d, false); return nil }); err == nil {
		t.Fatal("an element entry of an absent team was accepted")
	}
	if _, err := writer(path).Edit(func(d *Doc) error { absent(d, true); return nil }); err != nil {
		t.Fatal(err)
	}
	got := read(t, path)
	d, err := hostvars.Read([]byte(got))
	if err != nil || len(d.Element) != 0 || len(d.LXC) != 0 || d.Teams[0].State != "absent" || !strings.Contains(got, "tail_key: kept") {
		t.Fatalf("read back %+v, %v:\n%s", d, err, got)
	}
}

// A team's client and Lightning keys stay on its Element entry when the block is edited.
func TestEditingATeamKeepsItsElementClientKeys(t *testing.T) {
	entry := "teamchat_element_teams:\n  - team: alpha\n    client: lightning\n    lightning_diagnostics: true\n" +
		"    lightning_tripwire:\n      trip: 2G\n      max: 4G\n"
	path := writeFixture(t, strings.Replace(fixture, "# after the blocks\n", entry+"# after the blocks\n", 1), 0o600)
	if _, err := writer(path).Edit(func(d *Doc) error {
		mustAlpha(t, d).SetString("description", "Edited description.")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got := read(t, path)
	d, err := hostvars.Read([]byte(got))
	if err != nil || len(d.Element) != 1 || d.Element[0].Client != "lightning" || !d.Element[0].LightningDiagnostics {
		t.Fatalf("read back %+v, %v:\n%s", d.Element, err, got)
	}
	if tw := d.Element[0].LightningTripwire; tw == nil || tw.Trip != "2G" || tw.Max != "4G" {
		t.Fatalf("the tripwire was not kept: %+v:\n%s", tw, got)
	}
}

func TestNoChangeWritesNothing(t *testing.T) {
	path := writeFixture(t, fixture, 0o600)
	changed, err := writer(path).Edit(func(*Doc) error { return nil })
	if err != nil || changed || read(t, path) != fixture {
		t.Fatalf("Edit = %v, %v; the file must stay as written", changed, err)
	}
}

func TestAnInvalidDeclarationIsRefusedAndNothingIsWritten(t *testing.T) {
	path := writeFixture(t, fixture, 0o600)
	for name, edit := range map[string]func(*Doc) error{
		"a port twice": func(d *Doc) error { return d.AddTeam(newTeam("beta", 8448)) },
		"a team twice": func(d *Doc) error { return d.AddTeam(newTeam("alpha", 8450)) },
		"a bad id":     func(d *Doc) error { return d.AddTeam(newTeam("Bad Id", 8450)) },
		"no humans": func(d *Doc) error {
			e := newTeam("beta", 8450)
			e.Unset("humans")
			return d.AddTeam(e)
		},
		"an lxc member of an absent team": func(d *Doc) error {
			mustAlpha(t, d).SetString("state", "absent")
			return nil
		},
	} {
		changed, err := writer(path).Edit(edit)
		if err == nil || changed {
			t.Errorf("%s: Edit = %v, %v; want a refusal", name, changed, err)
		}
		if read(t, path) != fixture {
			t.Fatalf("%s: the file changed", name)
		}
	}
}

func TestASiteThatIsTheHostnameIsRefused(t *testing.T) {
	path := writeFixture(t, fixture, 0o600)
	_, err := writer(path).Edit(func(d *Doc) error {
		mustLXC(t, d).SetString("site", "machine")
		return nil
	})
	if err == nil || read(t, path) != fixture {
		t.Fatalf("Edit = %v; want the hostname site refused and the file kept", err)
	}
}

func TestAFailingEditStopsBeforeTheWrite(t *testing.T) {
	path := writeFixture(t, fixture, 0o600)
	boom := errors.New("boom")
	if _, err := writer(path).Edit(func(*Doc) error { return boom }); !errors.Is(err, boom) || read(t, path) != fixture {
		t.Fatalf("Edit = %v", err)
	}
}

func TestAFileThatIsNotAValidDeclarationIsNotEdited(t *testing.T) {
	bad := strings.Replace(fixture, "port: 8448", "port: yes", 1)
	path := writeFixture(t, bad, 0o600)
	if _, err := writer(path).Edit(func(d *Doc) error { return d.AddTeam(newTeam("beta", 8449)) }); err == nil || read(t, path) != bad {
		t.Fatalf("Edit = %v; an invalid file is refused unchanged", err)
	}
	if _, err := writer(filepath.Join(t.TempDir(), "missing.yml")).Edit(func(*Doc) error { return nil }); err == nil {
		t.Error("a missing file was created or accepted")
	}
}

func TestAFileChangedWhileEditingIsRefused(t *testing.T) {
	path := writeFixture(t, fixture, 0o600)
	other := fixture + "late_key: 1\n"
	_, err := writer(path).Edit(func(d *Doc) error {
		if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
			t.Fatal(err)
		}
		return d.AddTeam(newTeam("beta", 8449))
	})
	if err == nil || read(t, path) != other {
		t.Fatalf("Edit = %v; the other writer's file must stay", err)
	}
}

func TestACommentOnTheBlocksKeyLineIsReportedAsDropped(t *testing.T) {
	text := strings.Replace(fixture, "teamchat_teams:\n", "teamchat_teams: # about the teams\n", 1)
	path := writeFixture(t, text, 0o600)
	var dropped []string
	w := writer(path)
	w.Dropped = func(c []string) { dropped = c }
	if _, err := w.Edit(func(d *Doc) error { return d.AddTeam(newTeam("beta", 8449)) }); err != nil {
		t.Fatal(err)
	}
	if len(dropped) != 1 || !strings.Contains(dropped[0], "about the teams") {
		t.Fatalf("dropped = %q; want the key-line comment named", dropped)
	}
	dropped = nil
	if _, err := w.Edit(func(d *Doc) error { return d.AddTeam(newTeam("gamma", 8450)) }); err != nil || len(dropped) != 0 {
		t.Fatalf("a second edit: %v, dropped %q; nothing was left to drop", err, dropped)
	}
}

func TestAnAnchorAnAliasOrASecretValueInsideARewrittenBlockIsRefused(t *testing.T) {
	anchored := strings.Replace(fixture, "humans: [alice, bob]", "humans: &people [alice, bob]", 1)
	for name, bad := range map[string]string{
		"an anchor": anchored,
		"an alias":  strings.Replace(anchored, "teamchat_address: 192.0.2.10\n", "teamchat_address: 192.0.2.10\nspare: *people\n", 1),
		"an encrypted value": strings.Replace(fixture, "description: \"The team that builds the thing.\"",
			"description: !vault |\n      $ANSIBLE_VAULT;1.1;AES256\n      6162", 1),
	} {
		path := writeFixture(t, bad, 0o600)
		_, err := writer(path).Edit(func(d *Doc) error { return d.AddTeam(newTeam("beta", 8449)) })
		if err == nil || read(t, path) != bad {
			t.Errorf("%s: Edit = %v; want a refusal and the file kept", name, err)
		}
	}
}
