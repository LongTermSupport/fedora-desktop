package toolrange_test

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

const treeA = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// factsIn is the confirmed entry's facts as the lock file on disk holds them.
func factsIn(t *testing.T, path, tool string) string {
	t.Helper()
	l, err := toolrange.ReadLock(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(l[tool].Confirmed)
	if err != nil {
		t.Fatal(err)
	}
	var entry struct {
		Facts json.RawMessage `json:"facts"`
	}
	if err = json.Unmarshal(b, &entry); err != nil {
		t.Fatal(err)
	}
	return string(entry.Facts)
}

func TestTheLockHoldsTheFactsOfBothReleases(t *testing.T) {
	p := newPair(t)
	p.teamchat.publish(spec{version: "0.1.79", tree: treeA + "\n"})
	p.release("0.1.5", "0.1.79")
	p.mustUpdate()
	if got, want := factsIn(t, p.u.Path, "teamchat"), `{"teamchat_source_digest":"`+treeA+`"}`; got != want {
		t.Errorf("teamchat's facts are %s, want %s", got, want)
	}
	want := `{"ccy_container_version":"2.84.744","ccy_image_go":"1.27.5","ccy_lib_commands":{},` +
		`"ccy_libs":["common.bash"],"ccy_teamchat_version":"v0.1.79"}`
	if got := factsIn(t, p.u.Path, "ccy"); got != want {
		t.Errorf("ccy's facts are %s, want %s", got, want)
	}
}

// A manifest with a part missing is that release's fault alone: it is refused by name and the
// newest whole release is taken.
func TestAReleaseWhoseManifestNamesNoFollowerIsPassedOver(t *testing.T) {
	p := started(t) // 0.1.6 names teamchat 0.1.80
	p.release("0.1.7", "")
	got, err := p.update()
	if err != nil || got.Now.Version.String() != "0.1.6" {
		t.Fatalf("%+v %v, want 0.1.6", got, err)
	}
	if len(got.Refused) != 1 || got.Refused[0].Version.String() != "0.1.7" || !errors.Is(got.Refused[0].Err, toolrange.ErrIdentity) {
		t.Errorf("refused %+v, want 0.1.7 for its identity", got.Refused)
	}
}

func TestAReleaseWithoutATreeStillResolvesAndHasNoFacts(t *testing.T) {
	p := started(t)
	if got := factsIn(t, p.u.Path, "teamchat"); got != "" {
		t.Errorf("facts %s, want none", got)
	}
}

func TestAnEntryWrittenBeforeFactsGainsThemWithoutAPlay(t *testing.T) {
	p := newPair(t)
	p.teamchat.publish(spec{version: "0.1.79", tree: treeA + "\n"})
	p.release("0.1.5", "0.1.79")
	p.mustUpdate()
	l, err := toolrange.ReadLock(p.u.Path)
	if err != nil {
		t.Fatal(err)
	}
	for tool, s := range l {
		e := *s.Confirmed
		e.Facts = nil
		s.Confirmed = &e
		l[tool] = s
	}
	if err = writeLock(l, p.u.Path); err != nil {
		t.Fatal(err)
	}
	if _, err = p.update(); err != nil {
		t.Fatal(err)
	}
	if len(p.did) != 0 {
		t.Errorf("it did %v, want nothing on the host", p.did)
	}
	if got := factsIn(t, p.u.Path, "teamchat"); !strings.Contains(got, treeA) {
		t.Errorf("teamchat's facts are %s", got)
	}
}

func TestAVersionFileWithABadTreeOrMoreLinesIsRefused(t *testing.T) {
	for name, tree := range map[string]string{"not a tree id": "abc\n", "a fourth line": treeA + "\nmore\n", "an empty third line": "\n"} {
		p := newPair(t)
		p.teamchat.publish(spec{version: "0.1.79", tree: tree})
		p.release("0.1.5", "0.1.79")
		if _, err := p.update(); !errors.Is(err, toolrange.ErrIdentity) {
			t.Errorf("%s: got %v, want ErrIdentity", name, err)
		}
		if _, err := os.Stat(p.u.Path); err == nil {
			t.Errorf("%s: a lock was written", name)
		}
	}
}
