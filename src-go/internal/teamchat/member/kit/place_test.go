package kit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

// tempKit is a kit path in a fresh directory whose kit directory does not exist yet.
func tempKit(t *testing.T) paths.Kit {
	t.Helper()
	k, err := paths.KitAt(filepath.Join(t.TempDir(), "digest"))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// requireWhole fails unless every part of the kit is at k, of its kind.
func requireWhole(t *testing.T, k paths.Kit) {
	t.Helper()
	if missing, err := Missing(k); err != nil || len(missing) > 0 {
		t.Fatalf("the kit at %s lacks %v (%v)", k, missing, err)
	}
}

// requireNotWhole fails unless Missing names a part of the kit at k, cut at half.
func requireNotWhole(t *testing.T, k paths.Kit, half string) {
	t.Helper()
	if missing, err := Missing(k); err != nil || len(missing) == 0 {
		t.Fatalf("%q: a kit with a part cut is reported whole (%v)", half, err)
	}
}

func requireAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s exists (%v)", path, err)
	}
}

// Parts names every file and directory of the kit, the plugin's manifest among them.
func TestPartsNamesEveryEntryOfTheKit(t *testing.T) {
	k := hostKit(t)
	parts := Parts(k)
	wanted := []string{
		"bin/teamchat", "settings.json", "plugin/teamchat/.claude-plugin/plugin.json",
		"plugin/teamchat/hooks/hooks.json", "plugin/teamchat/skills/teamchat/SKILL.md",
		"plugin/teamchat/skills/coordinator/SKILL.md",
	}
	for _, want := range wanted {
		if !slices.Contains(parts, want) {
			t.Errorf("parts %v lack %s", parts, want)
		}
	}
	if len(parts) != len(entries(k, strings.NewReader(""))) {
		t.Errorf("parts %v are not every entry", parts)
	}
}

// Dirs is the parts made as directories, every skill's directory among them, and no file.
func TestDirsAreThePartsMadeAsDirectories(t *testing.T) {
	k := hostKit(t)
	dirs := Dirs(k)
	for _, want := range []string{"bin", "plugin/teamchat/skills/teamchat", "plugin/teamchat/skills/coordinator"} {
		if !slices.Contains(dirs, want) {
			t.Errorf("dirs %v lack %s", dirs, want)
		}
	}
	for _, file := range []string{"bin/teamchat", "plugin/teamchat/skills/coordinator/SKILL.md"} {
		if slices.Contains(dirs, file) {
			t.Errorf("dirs %v hold the file %s", dirs, file)
		}
	}
	for _, d := range dirs {
		if !slices.Contains(Parts(k), d) {
			t.Errorf("dir %s is not a part", d)
		}
	}
}

// A kit is assembled beside its directory and renamed into place whole: no staging is left.
func TestPlaceAssemblesTheWholeKitAndLeavesNoStaging(t *testing.T) {
	k := tempKit(t)
	placed, err := Place(k, strings.NewReader("bin"))
	if err != nil || !placed {
		t.Fatalf("placed %v, %v", placed, err)
	}
	requireWhole(t, k)
	requireAbsent(t, Staging(k))
}

// A whole kit already in place is left as it is, and said so.
func TestPlaceLeavesAWholeKitAlone(t *testing.T) {
	k := tempKit(t)
	if _, err := Place(k, strings.NewReader("first")); err != nil {
		t.Fatal(err)
	}
	placed, err := Place(k, strings.NewReader("first"))
	if err != nil || placed {
		t.Fatalf("placed %v, %v; want a whole kit left alone", placed, err)
	}
	if data, err := os.ReadFile(k.Binary()); err != nil || string(data) != "first" {
		t.Errorf("the kit's binary is %q (%v), want the first kit's", data, err)
	}
}

// A kit whose parts are all there but whose binary is not the running program's bytes (the
// same source built by another Go toolchain) is not whole: it is assembled again.
func TestPlaceReplacesAKitWhoseBinaryDiffers(t *testing.T) {
	k := tempKit(t)
	if _, err := Place(k, strings.NewReader("first")); err != nil {
		t.Fatal(err)
	}
	placed, err := Place(k, strings.NewReader("second"))
	if err != nil || !placed {
		t.Fatalf("placed %v, %v; want a kit with another binary assembled again", placed, err)
	}
	if data, err := os.ReadFile(k.Binary()); err != nil || string(data) != "second" {
		t.Errorf("the kit's binary is %q (%v), want the running program's", data, err)
	}
	requireAbsent(t, Staging(k))
}

// A kit whose document differs from what this build writes (edited by hand) is assembled again.
func TestPlaceReplacesAKitWhoseDocumentDiffers(t *testing.T) {
	k := tempKit(t)
	if _, err := Place(k, strings.NewReader("bin")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(k.String(), "settings.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if placed, err := Place(k, strings.NewReader("bin")); err != nil || !placed {
		t.Fatalf("placed %v, %v; want a kit with another document assembled again", placed, err)
	}
}

// Failure point: the assembly fails part way. Nothing is at the kit's path, so the next run
// assembles it again and is not skipped; the staging it left is cleared by that run.
func TestPlaceAfterAFailedAssemblyLeavesNoKitAndTheNextRunRepairs(t *testing.T) {
	k := tempKit(t)
	if placed, err := Place(k, failReader{}); err == nil || placed {
		t.Fatalf("a failed assembly placed %v, %v", placed, err)
	}
	requireAbsent(t, k.String())
	placed, err := Place(k, strings.NewReader("bin"))
	if err != nil || !placed {
		t.Fatalf("the next run placed %v, %v", placed, err)
	}
	requireWhole(t, k)
	requireAbsent(t, Staging(k))
}

// Failure point: the rename into place fails. The kit's path stays empty and the next run
// clears the whole staging it left and places the kit.
func TestPlaceAfterAFailedRenameLeavesNoKitAndTheNextRunRepairs(t *testing.T) {
	k := tempKit(t)
	was := rename
	t.Cleanup(func() { rename = was })
	rename = func(string, string) error { return errors.New("rename refused") }
	if placed, err := Place(k, strings.NewReader("bin")); err == nil || placed {
		t.Fatalf("a failed rename placed %v, %v", placed, err)
	}
	requireAbsent(t, k.String())
	rename = was
	if placed, err := Place(k, strings.NewReader("bin")); err != nil || !placed {
		t.Fatalf("the next run placed %v, %v", placed, err)
	}
	requireWhole(t, k)
	requireAbsent(t, Staging(k))
}

// Failure point: a staging directory left by a run that was killed, with anything in it, is
// cleared by the next run, never by hand.
func TestPlaceClearsALeftoverStaging(t *testing.T) {
	k := tempKit(t)
	junk := filepath.Join(Staging(k), "bin")
	if err := os.MkdirAll(junk, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(junk, "teamchat"), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if placed, err := Place(k, strings.NewReader("bin")); err != nil || !placed {
		t.Fatalf("placed %v, %v", placed, err)
	}
	requireWhole(t, k)
	requireAbsent(t, Staging(k))
}

// Failure point: a kit directory that is not whole (an assembly made in place before the kit
// was placed atomically, or a part removed) is never taken as done: it is replaced whole.
func TestPlaceReplacesAKitThatIsNotWhole(t *testing.T) {
	for _, half := range []string{"", "settings.json", "plugin/teamchat/.claude-plugin/plugin.json"} {
		k := tempKit(t)
		if _, err := Place(k, strings.NewReader("old")); err != nil {
			t.Fatal(err)
		}
		cut := k.String()
		if half != "" {
			cut = filepath.Join(k.String(), half)
		}
		if err := os.RemoveAll(cut); err != nil {
			t.Fatal(err)
		}
		if half == "" {
			if err := os.Mkdir(k.String(), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		requireNotWhole(t, k, half)
		placed, err := Place(k, strings.NewReader("new"))
		if err != nil || !placed {
			t.Fatalf("%q: placed %v, %v", half, placed, err)
		}
		requireWhole(t, k)
		if data, err := os.ReadFile(k.Binary()); err != nil || string(data) != "new" {
			t.Errorf("%q: the binary is %q (%v), want the new kit's", half, data, err)
		}
	}
}

// A part of the wrong kind (a link, or a file where a directory belongs) is not whole.
func TestMissingNamesAPartOfTheWrongKind(t *testing.T) {
	k := tempKit(t)
	if _, err := Place(k, strings.NewReader("bin")); err != nil {
		t.Fatal(err)
	}
	settings := k.Settings()
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/null", settings); err != nil {
		t.Fatal(err)
	}
	if missing, err := Missing(k); err != nil || !slices.Equal(missing, []string{"settings.json"}) {
		t.Errorf("missing %v (%v), want the linked settings", missing, err)
	}
}

// A kit whose parts cannot be looked at is an error, never a kit with every part missing, and
// Place leaves it as it is.
func TestMissingSaysAKitItCannotLookAt(t *testing.T) {
	k := tempKit(t)
	if err := os.Symlink(k.String(), k.String()); err != nil {
		t.Fatal(err)
	}
	missing, err := Missing(k)
	if err == nil || !strings.Contains(err.Error(), "too many levels of symbolic links") {
		t.Fatalf("missing %v, err %v: the failure to look was not said", missing, err)
	}
	if _, err := Place(k, strings.NewReader("bin")); err == nil {
		t.Fatal("Place went on over a kit it could not look at")
	}
}

// A kit whose bin is a regular file where a directory belongs is not whole, and the next run
// replaces it: a path below a file cannot be there, which is absence, not a part that could not
// be looked at.
func TestPlaceReplacesAKitWhoseBinIsAFile(t *testing.T) {
	k := tempKit(t)
	if _, err := Place(k, strings.NewReader("first")); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Dir(k.Binary())
	if err := os.RemoveAll(bin); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	placed, err := Place(k, strings.NewReader("first"))
	if err != nil || !placed {
		t.Fatalf("placed %v, %v; want the kit assembled again", placed, err)
	}
	requireWhole(t, k)
}

// A kit directory that cannot be looked at (a loop in a parent component) is not an absent kit
// to assemble: Place refuses and says it could not look, before it clears or assembles anything.
func TestPlaceRefusesAKitDirectoryItCannotLookAt(t *testing.T) {
	loop := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}
	k, err := paths.KitAt(filepath.Join(loop, "digest"))
	if err != nil {
		t.Fatal(err)
	}
	placed, err := Place(k, strings.NewReader("bin"))
	if placed || err == nil || !strings.Contains(err.Error(), "looking at the kit") {
		t.Fatalf("placed %v, err %v: the failure to look at the kit directory was not said", placed, err)
	}
}
