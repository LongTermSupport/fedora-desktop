package toolrange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/releasever"
)

// ErrPin is a pin file that does not give a whole entry.
var ErrPin = errors.New("bad pin file")

const (
	ccyPin      = "files/usr/local/share/ccy/ccy-release.pin"
	teamchatPin = "files/usr/local/share/teamchat/teamchat-release.pin"
	// sourceTree is the fact a teamchat release's tree id is, under its pin's key, as ccy's are.
	sourceTree = "teamchat_source_digest"
)

// ReadPins is the entry each of the checkout's two pins stands for. A pin was reviewed here, not
// verified on the host, so its key is LegacyPin; teamchat's names a source tree and no commit.
func ReadPins(root string) (map[string]Entry, error) {
	var ccy struct {
		Version   string            `yaml:"ccy_version"`
		Commit    string            `yaml:"ccy_source_commit"`
		Go        string            `yaml:"ccy_image_go"`
		Container string            `yaml:"ccy_container_version"`
		Teamchat  string            `yaml:"ccy_teamchat_version"`
		Sums      map[string]string `yaml:"ccy_sha256"`
		Commands  map[string]string `yaml:"ccy_lib_commands"`
		Libs      []string          `yaml:"ccy_libs"`
	}
	var teamchat struct {
		Version string            `yaml:"teamchat_version"`
		Tree    string            `yaml:"teamchat_source_digest"`
		Sums    map[string]string `yaml:"teamchat_sha256"`
	}
	if err := errors.Join(readPin(root, ccyPin, &ccy), readPin(root, teamchatPin, &teamchat)); err != nil {
		return nil, err
	}
	carried, err := ofTag(ccy.Teamchat)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: ccy_teamchat_version: %w", ErrPin, ccyPin, err)
	}
	if !fullCommit.MatchString(ccy.Commit) {
		return nil, fmt.Errorf("%w: %s: ccy_source_commit is %q", ErrPin, ccyPin, ccy.Commit)
	}
	if !fullCommit.MatchString(teamchat.Tree) {
		return nil, fmt.Errorf("%w: %s: teamchat_source_digest is %q", ErrPin, teamchatPin, teamchat.Tree)
	}
	m := Manifest{Teamchat: ccy.Teamchat, Container: ccy.Container, Go: ccy.Go, Libs: ccy.Libs}
	facts := m.Facts()
	facts["ccy_lib_commands"] = ccy.Commands
	out := map[string]Entry{
		"ccy":      {Commit: ccy.Commit, Sums: ccy.Sums, Facts: facts, With: map[string]releasever.Version{"teamchat": carried}},
		"teamchat": {Sums: teamchat.Sums, Facts: map[string]any{sourceTree: teamchat.Tree}},
	}
	for tool, version := range map[string]string{"ccy": ccy.Version, "teamchat": teamchat.Version} {
		e := out[tool]
		e.KeyID = LegacyPin
		if e.Version, err = ofTag(version); err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrPin, tool, err)
		}
		if err := e.check(); err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrPin, tool, err)
		}
		out[tool] = e
	}
	return out, nil
}

// ofTag is the version a pin writes as its release's tag.
func ofTag(tag string) (releasever.Version, error) {
	number, ok := strings.CutPrefix(tag, "v")
	if !ok {
		return releasever.Version{}, fmt.Errorf("%q is no release tag", tag)
	}
	return releasever.ParseVersion(number)
}

func readPin(root, name string, into any) error {
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrPin, name, err)
	}
	return nil
}

// read is the lock. A tool it does not have, but whose files here are the pinned release's, has
// the pin's entry, which the next write records; nothing is installed for it. Files that are
// neither absent nor the pinned ones are an error: what this host has is then not known.
func (u Updater) read(ctx context.Context) (Lock, error) {
	l, err := ReadLock(u.Path)
	if err != nil {
		return nil, err
	}
	for _, tool := range slices.Sorted(maps.Keys(u.Pins)) {
		if l[tool].here() {
			continue
		}
		pin := u.Pins[tool]
		err := u.Host.Probe(ctx, tool, pin)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s is on this host, not in its lock, and not the pinned %s: run its play first: %w", tool, pin.Version, err)
		}
		s := l[tool]
		s.Confirmed = &pin
		l[tool] = s
	}
	return l, nil
}
