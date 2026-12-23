package privatenames

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Every name below is invented: this file is committed to a public repository.

// pinInventory is what play-git-hooks-security.yml hands `pin` on stdin: the machine's own team
// declarations, the teams its bus host serves, and the owner's vaulted names, decrypted.
const pinInventory = `{
  "teamchat_teams": [
    {"team": "quillworks", "name": "Quill Works Guild", "port": 8448,
     "coordinator": "inkwell-press.1+local.host",
     "duties": {"marblehead-yard.2+local.podman": "host"},
     "humans": ["someone"], "description": "a team",
     "trust": {"org": "copperfield-labs", "exclude": ["ledgerline"],
               "repos": [{"repo": "LongTermSupport/fedora-desktop"}, {"repo": "brightwater-co/tidepool-app"}]}},
    {"team": "dev", "state": "absent"}
  ],
  "teamchat_lxc_members": [{"team": "quillworks", "container": "otterbank-box", "user": "agent", "seat": 1, "checkout": "/home/<user>/x"}],
  "agent_bus_teams": [{"team": "harborlight", "port": 8008}],
  "agent_bus_lxc_members": [{"team": "harborlight", "container": "fernhollow-ct", "user": "lanternfish", "repo": "boathouse", "host": "seaglass"}],
  "teamchat_site": "driftwood-site",
  "agent_bus_element_teams": [{"team": "quillworks", "base_url": "http://192.0.2.1:8448"}, {"team": "saltmarsh"}],
  "served_teams": ["quillworks", "brambleton", "lost+found", "publicname"],
  "private_name_terms": ["Kestrel Analytics", "kiwi", "publicname"]
}`

// pinnedNames is the exact union pinInventory makes: a team id, display name, handle (in each
// form the guard learns a handle: whole, without its site, its project), container and served
// team, each specific and not public; and every owner item as written, whatever its length.
var pinnedNames = []string{
	"boathouse", "brambleton", "brightwater-co", "copperfield-labs", "driftwood-site",
	"fernhollow-ct", "harborlight", "inkwell-press", "inkwell-press.1",
	"inkwell-press.1+local.host", "Kestrel Analytics", "kiwi", "lanternfish", "ledgerline",
	"marblehead-yard", "marblehead-yard.2", "marblehead-yard.2+local.podman", "otterbank-box",
	"publicname", "Quill Works Guild", "quillworks", "saltmarsh", "seaglass", "tidepool-app",
}

// allPinNames are every invented name above, none of which may ever be printed.
var allPinNames = []string{
	"quillworks", "quill works", "inkwell", "marblehead", "otterbank", "harborlight",
	"fernhollow", "saltmarsh", "brambleton", "kestrel", "kiwi", "publicname", "copperfield",
	"ledgerline", "brightwater", "tidepool", "lanternfish", "boathouse", "seaglass", "driftwood",
}

const allowlistFile = "/repo/" + AllowlistPath

// pinWorld is one pin run's world: the rig and the paths ReplaceFile was called on.
type pinWorld struct {
	rig
	replaced *[]string
}

func pinRig(stdin string, fl files) pinWorld {
	w := pinWorld{rig: newRig(false, nil, fl, stdin), replaced: new([]string)}
	w.env.ReplaceFile = func(path string, data []byte) error {
		*w.replaced = append(*w.replaced, path)
		return fl.write(path, data)
	}
	return w
}

func pinnedBody(t *testing.T, text string) []string {
	t.Helper()
	if !strings.HasPrefix(text, PinnedHeader) {
		t.Fatalf("the pinned list does not start with the generated header: %q", text)
	}
	var out []string
	for line := range strings.SplitSeq(strings.TrimPrefix(text, PinnedHeader), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func assertNoNamePrinted(t *testing.T, r rig) {
	t.Helper()
	lower := strings.ToLower(r.text())
	for _, n := range allPinNames {
		if strings.Contains(lower, n) {
			t.Fatalf("a name was printed: %s", r.text())
		}
	}
}

func TestPinWritesTheExactUnionSortedWithTheHeader(t *testing.T) {
	fl := files{allowlistFile: "public_tokens:\n  - publicname\n  - LongTermSupport\n"}
	w := pinRig(pinInventory, fl)
	if code := w.run("pin"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, w.text())
	}
	if len(*w.replaced) != 1 || (*w.replaced)[0] != pinnedFile {
		t.Fatalf("the pinned list was not replaced whole at %s: %v", pinnedFile, *w.replaced)
	}
	got := pinnedBody(t, fl[pinnedFile])
	if strings.Join(got, "\n") != strings.Join(pinnedNames, "\n") {
		t.Fatalf("pinned names:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(pinnedNames, "\n"))
	}
	if !strings.Contains(w.out.String(), "24 names") {
		t.Fatalf("the count is not reported: %s", w.text())
	}
	assertNoNamePrinted(t, w.rig)
}

// The guard reads the file pin writes: every pinned name is read back as a pin.
func TestThePinnedListPinWritesIsTheOneTheGuardReads(t *testing.T) {
	fl := files{allowlistFile: "public_tokens:\n  - publicname\n  - LongTermSupport\n"}
	w := pinRig(pinInventory, fl)
	if code := w.run("pin"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, w.text())
	}
	pinned, err := app{env: w.env}.pinned(pinnedFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(pinned) != len(pinnedNames) {
		t.Fatalf("the guard read %d pinned names, want %d", len(pinned), len(pinnedNames))
	}
}

// Plan 00269 D2: a team served elsewhere names its route, an ssh host alias of the owner's
// configuration, which is private like the team's own name.
func TestAServedByRouteIsPinned(t *testing.T) {
	fl := files{}
	w := pinRig(`{"teamchat_teams": [{"team": "quillworks", "state": "present", "served_by": "otterbank-relay"}]}`, fl)
	if code := w.run("pin"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, w.text())
	}
	if got := pinnedBody(t, fl[pinnedFile]); strings.Join(got, ",") != "otterbank-relay,quillworks" {
		t.Fatalf("pinned names: %v", got)
	}
	assertNoNamePrinted(t, w.rig)
}

// Plan 00280: ccy's failover lists name the host's tokens and sessions, which are private like a
// team's name. Every token role is read, reserve included; a session's own name is pinned whole
// and without its ccy- prefix, and none of its other fields (a directory is a path) is read.
// A name too short or generic to block is dropped, by the rule every learned name is held to.
func TestFailoverTokenAndSessionNamesArePinned(t *testing.T) {
	fl := files{}
	w := pinRig(`{
  "ccy_failover_tokens": {"shared": ["meadowlark_pro"], "group": ["ravenstone", "dev"], "reserve": ["thistlecombe"]},
  "ccy_failover_sessions": [
    {"name": "ccy-tidewater", "in_group": true, "dir": "/srv/hollyhock-site", "running": true,
     "fresh_if_no_conversation": false, "args": ["--quarrystone"]},
    {"name": "ccy-dev", "in_group": false}
  ]}`, fl)
	if code := w.run("pin"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, w.text())
	}
	want := "ccy-tidewater,meadowlark_pro,ravenstone,thistlecombe,tidewater"
	if got := pinnedBody(t, fl[pinnedFile]); strings.Join(got, ",") != want {
		t.Fatalf("pinned names: %v, want %s", got, want)
	}
	lower := strings.ToLower(w.text())
	for _, n := range []string{"meadowlark", "ravenstone", "thistlecombe", "tidewater", "hollyhock", "quarrystone"} {
		if strings.Contains(lower, n) {
			t.Fatalf("a name was printed: %s", w.text())
		}
	}
}

// A failover list of the wrong shape is refused by its field, never quoting the value.
func TestAFailoverListOfTheWrongShapeIsRefused(t *testing.T) {
	for name, in := range map[string]string{
		"roles not a mapping":   `{"ccy_failover_tokens": ["meadowlark_pro"]}`,
		"sessions not a list":   `{"ccy_failover_sessions": {"name": "ccy-tidewater"}}`,
		"one role not a list":   `{"ccy_failover_tokens": {"group": "ravenstone"}}`,
		"a session name number": `{"ccy_failover_sessions": [{"name": 7}]}`,
		"an unknown role":       `{"ccy_failover_tokens": {"spare": ["ravenstone"]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			fl := files{}
			w := pinRig(in, fl)
			if code := w.run("pin"); code != ExitCannotRun {
				t.Fatalf("exit %d, want %d: %s", code, ExitCannotRun, w.text())
			}
			if _, ok := fl[pinnedFile]; ok {
				t.Fatal("a pinned list was written from input of the wrong shape")
			}
			if !strings.Contains(w.text(), "ccy_failover_") {
				t.Fatalf("the refusal does not name the failover field that is wrong: %s", w.text())
			}
			if strings.Contains(w.text(), "inventory variable pin does not read") {
				t.Fatalf("refused as an unknown variable, not for its shape: %s", w.text())
			}
			lower := strings.ToLower(w.text())
			if strings.Contains(lower, "meadowlark") || strings.Contains(lower, "ravenstone") || strings.Contains(lower, "tidewater") {
				t.Fatalf("a name was printed: %s", w.text())
			}
		})
	}
}

// A host whose failover lists name things but none specific enough to block would get a list
// that guards none of them: refused, never written, as for teams.
func TestFailoverListsWithNothingPinnableAreRefused(t *testing.T) {
	fl := files{}
	w := pinRig(`{"ccy_failover_tokens": {"group": ["kite", "wren"]}, "ccy_failover_sessions": [{"name": "ccy-dev"}]}`, fl)
	if code := w.run("pin"); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d: %s", code, ExitCannotRun, w.text())
	}
	if _, ok := fl[pinnedFile]; ok {
		t.Fatal("a pinned list guarding none of the failover names was written")
	}
	if !strings.Contains(w.text(), "3 failover name(s)") || strings.Contains(strings.ToLower(w.text()), "wren") {
		t.Fatalf("the refusal does not count the failover names, or prints one: %s", w.text())
	}
}

// A team removed from the inventory is gone from the list at the next run: the list is the
// inventory's, rewritten whole, never added to.
func TestATeamRemovedFromTheInventoryDropsOut(t *testing.T) {
	fl := files{pinnedFile: PinnedHeader + "oldteam-gone\nquillworks\n"}
	w := pinRig(`{"teamchat_teams": [{"team": "quillworks"}]}`, fl)
	if code := w.run("pin"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, w.text())
	}
	if got := pinnedBody(t, fl[pinnedFile]); strings.Join(got, ",") != "quillworks" {
		t.Fatalf("pinned names: %v", got)
	}
}

func TestAnUnchangedListIsNotRewritten(t *testing.T) {
	fl := files{pinnedFile: PinnedHeader + "quillworks\n"}
	w := pinRig(`{"teamchat_teams": [{"team": "quillworks"}]}`, fl)
	if code := w.run("pin"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, w.text())
	}
	if len(*w.replaced) != 0 || !strings.Contains(w.out.String(), "unchanged") {
		t.Fatalf("an unchanged list was rewritten (%v): %s", *w.replaced, w.text())
	}
}

// A machine with teams whose every name is too short or generic to block would get a list that
// guards none of them: refused, never written.
func TestAnEmptyResultOnAMachineWithTeamsIsRefused(t *testing.T) {
	for name, in := range map[string]string{
		"declared": `{"teamchat_teams": [{"team": "dev"}], "agent_bus_element_teams": [{"team": "infra"}]}`,
		"served":   `{"served_teams": ["test"]}`,
	} {
		w := pinRig(in, files{})
		if code := w.run("pin"); code != ExitCannotRun || !strings.Contains(w.text(), "private_name_terms") {
			t.Errorf("%s: exit %d: %s", name, code, w.text())
		}
		if len(*w.replaced) != 0 {
			t.Errorf("%s: an empty list was written", name)
		}
	}
}

func TestAMachineWithNoTeamsAndNoTermsGetsAnEmptyList(t *testing.T) {
	fl := files{}
	w := pinRig(`{}`, fl)
	if code := w.run("pin"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, w.text())
	}
	if fl[pinnedFile] != PinnedHeader {
		t.Fatalf("pinned list: %q", fl[pinnedFile])
	}
}

// A list written by hand (no generated header) holds names the owner chose; replacing it would
// lose them. It is refused, naming the route for them, never its content.
func TestAHandWrittenPinnedListIsRefusedNotOverwritten(t *testing.T) {
	hand := "# my neighbours\notterbank\n"
	fl := files{pinnedFile: hand}
	w := pinRig(`{"teamchat_teams": [{"team": "quillworks"}]}`, fl)
	if code := w.run("pin"); code != ExitCannotRun {
		t.Fatalf("exit %d: %s", code, w.text())
	}
	if len(*w.replaced) != 0 || fl[pinnedFile] != hand {
		t.Fatal("the hand-written list was replaced")
	}
	for _, want := range []string{PinnedName, "private_name_terms"} {
		if !strings.Contains(w.text(), want) {
			t.Errorf("the refusal does not name %s: %s", want, w.text())
		}
	}
	assertNoNamePrinted(t, w.rig)
}

// pinned-state answers what pin would make of the list, by the same header test, so a caller
// (the R79 owner script) never keeps a copy of the header: absent, generated or hand-written.
func TestPinnedStateNamesTheListsKindWithoutItsContent(t *testing.T) {
	for want, fl := range map[string]files{
		"absent":       {},
		"generated":    {pinnedFile: PinnedHeader + "quillworks\n"},
		"hand-written": {pinnedFile: "# my neighbours\notterbank\n"},
	} {
		w := pinRig("", fl)
		if code := w.run("pinned-state"); code != ExitOK {
			t.Fatalf("%s: exit %d: %s", want, code, w.text())
		}
		if w.out.String() != want+"\n" {
			t.Errorf("%s: stdout %q", want, w.out.String())
		}
		assertNoNamePrinted(t, w.rig)
	}
	if code := pinRig("", files{pinnedFile: "UNREADABLE"}).run("pinned-state"); code != ExitCannotRun {
		t.Errorf("an unreadable list: exit %d", code)
	}
	if code := pinRig("", files{}).run("pinned-state", "extra"); code != ExitCannotRun {
		t.Errorf("an argument: exit %d", code)
	}
}

func TestAnUnreadableExistingPinnedListIsRefused(t *testing.T) {
	w := pinRig(`{}`, files{pinnedFile: "UNREADABLE"})
	if code := w.run("pin"); code != ExitCannotRun || len(*w.replaced) != 0 {
		t.Fatalf("exit %d: %s", code, w.text())
	}
}

// An owner item the guard would misread (a # line is a comment, a newline two names, a blank
// nothing) is refused by its position in the list, never by its value.
func TestABadPrivateNameTermsItemIsRefusedByPositionOnly(t *testing.T) {
	for _, item := range []string{"", "   ", "#kiwi", "kiwi\nsaltmarsh"} {
		raw, err := json.Marshal(map[string][]string{"private_name_terms": {"brambleton", item}})
		if err != nil {
			t.Fatal(err)
		}
		w := pinRig(string(raw), files{})
		if code := w.run("pin"); code != ExitCannotRun || !strings.Contains(w.text(), "private_name_terms item 2") {
			t.Errorf("%q: exit %d: %s", item, code, w.text())
		}
		if len(*w.replaced) != 0 {
			t.Errorf("%q: the list was written", item)
		}
		assertNoNamePrinted(t, w.rig)
	}
}

func TestPinRefusesInputItCannotReadWithoutEchoingIt(t *testing.T) {
	for name, in := range map[string]string{
		"not json":      `{"teamchat_teams": [kiwi`,
		"unknown key":   `{"teamchat_team": [{"team": "quillworks"}]}`,
		"wrong type":    `{"served_teams": "quillworks"}`,
		"trailing data": `{} {"served_teams": ["saltmarsh"]}`,
		"no input":      ``,
	} {
		w := pinRig(in, files{})
		if in == "" {
			w.env.Stdin = strings.NewReader("")
		}
		if code := w.run("pin"); code != ExitCannotRun {
			t.Errorf("%s: exit %d: %s", name, code, w.text())
		}
		if len(*w.replaced) != 0 {
			t.Errorf("%s: the list was written", name)
		}
		assertNoNamePrinted(t, w.rig)
	}
}

func TestPinTakesNoArguments(t *testing.T) {
	w := pinRig(`{}`, files{})
	if code := w.run("pin", "extra"); code != ExitCannotRun {
		t.Fatalf("exit %d: %s", code, w.text())
	}
}

// pinInputKeys, the keys the input may hold, are exactly pinInput's fields.
func TestPinInputKeysAreThePinInputFields(t *testing.T) {
	var tags []string
	ty := reflect.TypeFor[pinInput]()
	for i := range ty.NumField() {
		tags = append(tags, ty.Field(i).Tag.Get("json"))
	}
	slices.Sort(tags)
	if !slices.Equal(tags, pinInputKeys) {
		t.Fatalf("pinInputKeys %v, fields %v", pinInputKeys, tags)
	}
}
