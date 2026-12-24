package ansible

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// ccc is installed from the pinned ccy release, never built here (issue #736): ccy's ccc binds a
// session folder's .git read-only and refuses a .git that is not a real folder, and the copy this
// checkout used to build had neither. The release's ccc has that release's
// REQUIRED_CONTAINER_VERSION linked in, so the image the play builds must come from the same pin.
var (
	consumerPlay  = filepath.Join("..", "..", "..", "playbooks", "imports", "play-claude-code-consumer.yml")
	ccyReleasePin = filepath.Join("..", "..", "..", "files", "usr", "local", "share", "ccy", "ccy-release.pin")
	pinnedSum     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func TestCccIsInstalledFromThePinnedCcyRelease(t *testing.T) {
	var install *yaml.Node
	for _, task := range playbookTaskNodes(t, consumerPlay) {
		imported := mappingValue(task, "ansible.builtin.import_tasks")
		if imported == nil {
			continue
		}
		if strings.HasSuffix(imported.Value, "/tasks/build-go-command.yml") {
			t.Errorf("%s builds a Go command from this checkout (%q): ccc comes from the pinned ccy release",
				consumerPlay, mappingValue(task, "name").Value)
		}
		vars := mappingValue(task, "vars")
		if imported.Value == "{{ root_dir }}/tasks/ccy-release-command.yml" &&
			mappingValue(vars, "ccy_command_name") != nil && mappingValue(vars, "ccy_command_name").Value == "ccc" {
			install = vars
		}
	}
	if install == nil {
		t.Fatalf("%s does not install ccc through tasks/ccy-release-command.yml", consumerPlay)
	}
	for key, want := range map[string]string{"ccy_command_dest": "{{ ccc_bin }}", "ccy_command_mode": "0755"} {
		if got := mappingValue(install, key); got == nil || got.Value != want {
			t.Errorf("ccc's release install sets %s to %v, want %q", key, got, want)
		}
	}
	if mappingValue(install, "ccy_command_owner") != nil {
		t.Error("ccc is the login user's command in ~/.local/bin, so its install names no other owner")
	}
}

func TestThePinNamesCccForEveryArchitecture(t *testing.T) {
	data, err := os.ReadFile(ccyReleasePin)
	if err != nil {
		t.Fatal(err)
	}
	var pin struct {
		SHA256 map[string]string `yaml:"ccy_sha256"`
	}
	if err := yaml.Unmarshal(data, &pin); err != nil {
		t.Fatalf("%s: %v", ccyReleasePin, err)
	}
	for _, asset := range []string{"ccc-linux-amd64", "ccc-linux-arm64"} {
		if !pinnedSum.MatchString(pin.SHA256[asset]) {
			t.Errorf("%s pins no sha256 for %s (%q)", ccyReleasePin, asset, pin.SHA256[asset])
		}
	}
}

// The release's ccc requires the container its own launcher requires; the image built above is
// held to the pin's ccy_container_version (tasks/ccy-release-tree.yml), so the play refuses a
// release whose launcher requires another, which would leave ccc and the image apart.
func TestThePlayHoldsCccsRequiredContainerToThePinnedImage(t *testing.T) {
	for _, task := range playbookTaskNodes(t, consumerPlay) {
		args := mappingValue(task, "ansible.builtin.assert")
		if args == nil {
			continue
		}
		that := mappingValue(args, "that")
		if that == nil || that.Kind != yaml.SequenceNode {
			continue
		}
		for _, c := range that.Content {
			if c.Value == "ccc_required_version == (ccy_release.ccy_container_version | string)" {
				return
			}
		}
	}
	t.Fatalf("%s has no assert that the release launcher's REQUIRED_CONTAINER_VERSION is the pin's ccy_container_version", consumerPlay)
}
