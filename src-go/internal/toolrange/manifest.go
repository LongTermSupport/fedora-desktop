package toolrange

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
)

// manifestSchema is the one shape of ccy's manifest this reader knows (ccy issue 282).
const manifestSchema = 1

// The classes of command the plays install; the rest reach a host in the image or not at all.
const (
	classUserBin     = "user-bin"
	classLauncherLib = "launcher-lib"
	classCCLib       = "cc-lib"
	classImage       = "image"
	classGate        = "gate"
	classNone        = "none"
)

var (
	plainName        = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	containerVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	goVersion        = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?$`)
	teamchatVersion  = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
)

// Manifest is what ccy's signed manifest says beyond the version and commit.
type Manifest struct {
	Schema    int       `json:"schema"`
	Teamchat  string    `json:"teamchat"`
	Container string    `json:"container"`
	Go        string    `json:"go"`
	Libs      []string  `json:"libs"`
	Commands  []Command `json:"commands"`
}

// Command is one released command: its asset's base name, the name it is installed under, and the
// class that says where.
type Command struct {
	Asset    string `json:"asset"`
	Name     string `json:"name"`
	Class    string `json:"class"`
	Optional bool   `json:"optional"`
}

// ReadManifest reads a release's signed manifest. Every name in it becomes a path on a host, so a
// name that is not a plain file name, a class or a schema not known here is ErrIdentity.
func ReadManifest(data []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: its manifest is not JSON: %w", ErrIdentity, err)
	}
	if m.Schema != manifestSchema {
		return Manifest{}, fmt.Errorf("%w: its manifest has schema %d, and this checkout reads %d", ErrIdentity, m.Schema, manifestSchema)
	}
	for _, v := range []struct {
		key, value string
		form       *regexp.Regexp
	}{{"teamchat", m.Teamchat, teamchatVersion}, {"container", m.Container, containerVersion}, {"go", m.Go, goVersion}} {
		if !v.form.MatchString(v.value) {
			return Manifest{}, fmt.Errorf("%w: its manifest's %s is %q", ErrIdentity, v.key, v.value)
		}
	}
	if len(m.Libs) == 0 || len(m.Commands) == 0 {
		return Manifest{}, fmt.Errorf("%w: its manifest lists no libs or no commands", ErrIdentity)
	}
	libs := map[string]bool{}
	for i, lib := range m.Libs {
		m.Libs[i] = path.Base(lib)
		if !plainName.MatchString(m.Libs[i]) || libs[m.Libs[i]] {
			return Manifest{}, fmt.Errorf("%w: its manifest's lib %q is no file name, or is listed twice", ErrIdentity, lib)
		}
		libs[m.Libs[i]] = true
	}
	return m, m.checkCommands()
}

func (m Manifest) checkCommands() error {
	assets, installed := map[string]bool{}, map[string]string{}
	for _, c := range m.Commands {
		if !plainName.MatchString(c.Asset) || !plainName.MatchString(c.Name) {
			return fmt.Errorf("%w: its manifest's command %q, installed as %q, is no file name", ErrIdentity, c.Asset, c.Name)
		}
		if assets[c.Asset] {
			return fmt.Errorf("%w: its manifest lists %s twice", ErrIdentity, c.Asset)
		}
		assets[c.Asset] = true
		switch c.Class {
		case classUserBin, classLauncherLib, classCCLib:
			at := c.Class + "/" + c.Name
			if other, taken := installed[at]; taken {
				return fmt.Errorf("%w: its manifest installs %s and %s as %s", ErrIdentity, other, c.Asset, c.Name)
			}
			installed[at] = c.Asset
		case classImage, classGate, classNone:
		default:
			return fmt.Errorf("%w: its manifest gives %s the class %q", ErrIdentity, c.Asset, c.Class)
		}
	}
	return nil
}

// Facts are the manifest's values under the names ccy's pin gives them, for the lock: the plays
// read either one. ccy_lib_commands is each command on the PATH under another name than its
// asset's, whose copy under the asset's name the play removes.
func (m Manifest) Facts() map[string]any {
	renamed := map[string]string{}
	for _, c := range m.Commands {
		if c.Class == classUserBin && c.Name != c.Asset {
			renamed[c.Asset] = c.Name
		}
	}
	return map[string]any{
		"ccy_lib_commands":      renamed,
		"ccy_teamchat_version":  m.Teamchat,
		"ccy_container_version": m.Container,
		"ccy_image_go":          m.Go,
		"ccy_libs":              m.Libs,
	}
}
