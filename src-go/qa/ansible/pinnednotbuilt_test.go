package ansible

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// releaseAsset is a pinned release command's asset name: <command>-linux-<goarch>.
var releaseAsset = regexp.MustCompile(`^(.+)-linux-(amd64|arm64)$`)

// pinnedCommands are the commands the pinned ccy release ships, by the assets its pin names.
func pinnedCommands(t *testing.T, pin []byte) map[string]bool {
	t.Helper()
	var release struct {
		SHA256 map[string]string `yaml:"ccy_sha256"`
	}
	if err := yaml.Unmarshal(pin, &release); err != nil {
		t.Fatal(err)
	}
	commands := map[string]bool{}
	for asset := range release.SHA256 {
		if m := releaseAsset.FindStringSubmatch(asset); m != nil {
			commands[m[1]] = true
		}
	}
	return commands
}

// builtHere is the command a task builds from this checkout, or "" for any other task.
func builtHere(task *yaml.Node) string {
	imported := mappingValue(task, "ansible.builtin.import_tasks")
	if imported == nil || !strings.HasSuffix(imported.Value, "/tasks/build-go-command.yml") {
		return ""
	}
	if name := mappingValue(mappingValue(task, "vars"), "go_command_name"); name != nil {
		return name.Value
	}
	return ""
}

// hereBuilt is one task that builds a command from this checkout.
type hereBuilt struct {
	path    string
	line    int
	command string
}

// buildsUnder is every task of the plays and task files under root that builds a command here.
func buildsUnder(t *testing.T, root string) []hereBuilt {
	t.Helper()
	var builds []hereBuilt
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || filepath.Ext(path) != ".yml" {
			return err
		}
		for _, task := range playbookTaskNodes(t, path) {
			if command := builtHere(task); command != "" {
				builds = append(builds, hereBuilt{path: path, line: task.Line, command: command})
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return builds
}

// A command the pinned ccy release ships has its source in ccy. Building it here as well installs a
// second copy that ccy's fixes never reach, and whichever play ran last decides which one a host has.
// Only what the pin names is seen: a command the release ships and the pin leaves out is not (issue #783).
func TestNoPlayBuildsACommandThePinnedCcyReleaseShips(t *testing.T) {
	pin, err := os.ReadFile(ccyReleasePin)
	if err != nil {
		t.Fatal(err)
	}
	shipped := pinnedCommands(t, pin)
	if !shipped["ccc"] {
		t.Fatalf("%s: ccc is not among the commands read from it (%v)", ccyReleasePin, shipped)
	}
	builds := buildsUnder(t, filepath.Join("..", "..", "..", "playbooks"))
	builds = append(builds, buildsUnder(t, filepath.Join("..", "..", "..", "tasks"))...)
	if len(builds) < 20 {
		t.Fatalf("only %d builds found under playbooks/ and tasks/: the search no longer sees them", len(builds))
	}
	for _, b := range builds {
		if shipped[b.command] {
			t.Errorf("%s:%d builds %s from this checkout, and the pinned ccy release ships it: "+
				"install it with tasks/ccy-release-command.yml", b.path, b.line, b.command)
		}
	}
}

func TestPinnedCommandsReadsOnlyTheCommandAssets(t *testing.T) {
	got := pinnedCommands(t, []byte("ccy_sha256:\n  a-b-linux-amd64: x\n  a-b-linux-arm64: x\n  ccy-0.1.0.tar.gz: x\n"))
	if len(got) != 1 || !got["a-b"] {
		t.Errorf("pinnedCommands = %v, want only a-b", got)
	}
}
