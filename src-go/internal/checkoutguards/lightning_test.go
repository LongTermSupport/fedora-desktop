package checkoutguards

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/unitfiles"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/v1names"
)

// readRepoFile is a file of this repository's checkout, by its path from the root.
func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// v1's removal (Plan 00282 Task 1.3) deletes by its family prefix, read here from the removal
// play itself. Every name the v2 path makes must stay outside that prefix.
func TestLightningV2NamesEscapeTheV1RemovalFamily(t *testing.T) {
	play := readRepoFile(t, "playbooks/imports/play-agent-bus-v1-removal.yml")
	m := regexp.MustCompile(`(?m)^\s*agent_bus_removal_family:\s*(\S+)\s*$`).FindStringSubmatch(play)
	if m == nil {
		t.Fatal("the removal play names no family")
	}
	family := m[1]
	names := []string{
		filepath.Base(lightning.LauncherV2("/h", "team-a")), filepath.Base(lightning.LauncherV2("/h", "agent-bus")),
		lightning.UnitWatch, lightning.UnitCapped, lightning.CapDropIn, lightning.CommandName,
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
	watch, found := unitfiles.LookupUserUnit(lightning.UnitWatch)
	if !found {
		t.Fatalf("no user unit named %s", lightning.UnitWatch)
	}
	if !strings.Contains(watch.Text, "/"+lightning.CommandName+" watch") {
		t.Errorf("the watch unit does not run %s", lightning.CommandName)
	}
}

// The play fails with a message, rather than the command exiting 78, on a look source that is
// declared absent.
func TestTheElementPlayRefusesALookSourceThatIsTakenDown(t *testing.T) {
	play := readRepoFile(t, "playbooks/imports/optional/common/play-teamchat-element.yml")
	for _, want := range []string{"item.lightning_look_from not in teamchat_element_absent", "takes its Lightning look from"} {
		if !strings.Contains(play, want) {
			t.Errorf("the play lacks %q", want)
		}
	}
}
