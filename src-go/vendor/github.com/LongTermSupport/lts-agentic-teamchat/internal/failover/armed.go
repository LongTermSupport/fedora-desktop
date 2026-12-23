package failover

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/LongTermSupport/lts-agentic-teamchat/state"
)

// armedVersion is the version of the armed marker.
const armedVersion = 1

// armedMax caps the armed marker as it is read.
const armedMax = 1 << 10

// armedFile is the armed marker as it is written: the host's coordinator-failover switch, which
// only the admin parent reads from its environment, made readable to every roster derivation.
type armedFile struct {
	V     int   `json:"v"`
	Armed *bool `json:"armed"`
}

// Armed is whether the host's failover switch is on, as the admin parent last recorded it at path.
// A host that never recorded it is off. A marker that is not the parent's own, in a version it knows,
// is an error and never "off": a derivation that cannot tell must not guess.
func Armed(path string) (bool, error) {
	raw, found, err := state.ReadFile(path, armedMax)
	if err != nil || !found {
		return false, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var f armedFile
	if err := dec.Decode(&f); err != nil {
		return false, fmt.Errorf("failover: %s: %w", path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("failover: %s: data after the record", path)
	}
	if f.V != armedVersion || f.Armed == nil {
		return false, fmt.Errorf("failover: %s: not a version %d armed marker", path, armedVersion)
	}
	return *f.Armed, nil
}

// SetArmed records at path whether the host's switch is on, and writes nothing when the marker
// already says so. A marker it cannot read is an error, never overwritten: the owner removes it. The marker is mode 0644: it holds one boolean, and the child verbs, which run as
// another user, read it.
func SetArmed(path string, on bool) error {
	was, err := Armed(path)
	if err != nil {
		return err
	}
	if was == on {
		return nil
	}
	raw, err := json.Marshal(armedFile{V: armedVersion, Armed: &on})
	if err != nil {
		return fmt.Errorf("failover: %w", err)
	}
	return state.WriteFile(path, append(raw, '\n'), 0o644, -1)
}
