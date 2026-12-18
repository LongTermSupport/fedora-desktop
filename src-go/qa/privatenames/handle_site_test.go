package privatenames

import (
	"fmt"
	"strings"
	"testing"
)

// Every name below is invented: this file is committed to a public repository.

// A seat handle is project.seat+site.engine. The bus teaches the whole handle, project.seat and
// the project; the site is a machine's name, and it must be a term of its own, or a document that
// names the machine without the whole handle passes the scan (issue 645).
func TestTheSiteOfALiveSeatHandleIsATermOfItsOwn(t *testing.T) {
	st := "TEAM\tquillworks\tinkwell-press.7+riverbank-lab.podman\ttrust=trusted\n" +
		"MEMBER\tquillworks\tmarblehead-yard.2+tidewater-box.lxc\tworker\tlistening\n" +
		"MEMBER\tquillworks\tcloverfield.3+local.host\tworker\tlistening\n"
	got := termTexts(Derive(Inputs{Status: st}))
	for _, want := range []string{"riverbank-lab", "tidewater-box"} {
		if !strings.Contains(got, "|"+want+"|") {
			t.Errorf("the site %q of a live handle is not a term: %s", want, got)
		}
	}
	for _, unwanted := range []string{"local", "podman", "lxc", "host"} {
		if strings.Contains(got, "|"+unwanted+"|") {
			t.Errorf("%q is a generic word, never a term: %s", unwanted, got)
		}
	}
}

// The site of a handle built on a public name is just as much an install's machine name.
func TestTheSiteOfAHandleOfAPublicNameIsStillATerm(t *testing.T) {
	st := "MEMBER\tquillworks\tfedora-desktop.4+riverbank-lab.podman\tworker\tlistening\n"
	got := termTexts(Derive(Inputs{Status: st, Public: []string{"fedora-desktop"}}))
	if !strings.Contains(got, "|riverbank-lab|") {
		t.Errorf("the site of a public-name handle is not a term: %s", got)
	}
}

// A whole handle taken from the live roster is a seat's real name, whatever its parts are: it stays
// a term when its project is a public name and its site an everyday word, while the bare word is
// no term. The "public project, generic site means public" rule is for invented placeholders.
func TestAWholeLiveHandleWithAnEverydaySiteStaysATerm(t *testing.T) {
	st := "MEMBER\tquillworks\tcloverfield.3+laptop.podman\tworker\tlistening\n" +
		"MEMBER\tquillworks\tcloverfield.4+laptop.host\tworker\tlistening\n"
	got := termTexts(Derive(Inputs{Status: st, Public: []string{"cloverfield"}}))
	for _, want := range []string{"cloverfield.3+laptop.podman", "cloverfield.4+laptop.host"} {
		if !strings.Contains(got, "|"+want+"|") {
			t.Errorf("the whole live handle %q is no term: %s", want, got)
		}
	}
	if strings.Contains(got, "|laptop|") {
		t.Errorf("the bare everyday word is a term: %s", got)
	}
}

// A term of a live site stops a document that names the machine without the whole handle.
func TestADocumentNamingALiveSeatsMachineIsAFinding(t *testing.T) {
	st := "MEMBER\tquillworks\tinkwell-press.7+riverbank-lab.podman\tworker\tlistening\n"
	m, err := NewMatcher(Derive(Inputs{Status: st}))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Find("the seat on riverbank-lab ran the check"); !ok {
		t.Error("a machine of a live seat passed the scan")
	}
}

// A site that is a plain word for a kind of machine is no name of one: a roster that names its
// seats' sites laptop or workstation must not make those everyday words block every commit that
// uses them (issue 645, found on the first live roster).
func TestASiteThatNamesAKindOfMachineIsNeverATerm(t *testing.T) {
	words := []string{"laptop", "workstation", "notebook", "machine", "computer", "tablet", "mobile", "netbook", "desktop", "server"}
	var st strings.Builder
	for i, word := range words {
		fmt.Fprintf(&st, "MEMBER\tquillworks\tproject%c.%d+%s.podman\tworker\tlistening\n", 'a'+rune(i), i+1, word)
	}
	got := termTexts(Derive(Inputs{Status: st.String()}))
	for _, word := range words {
		if strings.Contains(got, "|"+word+"|") {
			t.Errorf("%q names a kind of machine, never a term: %s", word, got)
		}
	}
}
