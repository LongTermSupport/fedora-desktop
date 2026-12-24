package toolrange

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/releasever"
)

// ErrRow is a range file that cannot be used as written.
var ErrRow = errors.New("bad tool range")

// Range is at least Low and below High.
type Range struct{ Low, High releasever.Version }

// ParseRange reads ^<version>, Composer's caret: up to the next version that may break, which is
// the next major, or below 1.0.0 the next minor, or below 0.1.0 the next patch.
func ParseRange(s string) (Range, error) {
	number, ok := strings.CutPrefix(s, "^")
	if !ok {
		return Range{}, fmt.Errorf("%w: %q is not ^<major>.<minor>.<patch>", ErrRow, s)
	}
	low, err := releasever.ParseVersion(number)
	if err != nil || low == (releasever.Version{}) { // the zero Version is "none" in a lock
		return Range{}, fmt.Errorf("%w: %q is not ^<major>.<minor>.<patch>", ErrRow, s)
	}
	high := releasever.Version{Major: low.Major + 1}
	switch {
	case low.Major > 0:
	case low.Minor > 0:
		high = releasever.Version{Minor: low.Minor + 1}
	default:
		high = releasever.Version{Patch: low.Patch + 1}
	}
	return Range{Low: low, High: high}, nil
}

// Holds reports whether v is in the range.
func (r Range) Holds(v releasever.Version) bool {
	return v.Compare(r.Low) >= 0 && v.Compare(r.High) < 0
}

// String names the range by its bounds.
func (r Range) String() string { return ">=" + r.Low.String() + " <" + r.High.String() }

// Row is one tool's range and the keys trusted for it.
type Row struct {
	Tool, Repo string
	Range      Range
	Except     []releasever.Version
	// Identity is the signed file that names the version and the commit; {tag} is the tag.
	Identity             string
	ReleaseKeys, TagKeys []string
	// Follows is the tool whose manifest names this one's version; "" is a tool of its own.
	Follows string
}

func (r Row) excepts(v releasever.Version) bool { return slices.Contains(r.Except, v) }

type rowText struct {
	Tool        string   `yaml:"tool"`
	Repo        string   `yaml:"repo"`
	Range       string   `yaml:"range"`
	Except      []string `yaml:"except"`
	Identity    string   `yaml:"identity"`
	ReleaseKeys []string `yaml:"release_keys"`
	TagKeys     []string `yaml:"tag_keys"`
	Follows     string   `yaml:"follows"`
}

var (
	repoName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	assetName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._{}-]*$`)
	// publicKey is a type and its base64 on one line, with no options and no comment: what
	// allowed_signers would read as an option is refused here.
	publicKey = regexp.MustCompile(`^(ssh-ed25519|sk-ssh-ed25519@openssh\.com) [A-Za-z0-9+/]+=*$`)
)

// Parse reads the range file. A key it does not know, or a row that is not whole, is refused.
func Parse(data []byte) ([]Row, error) {
	var text struct {
		Enabled bool      `yaml:"tool_ranges_enabled"` // SwitchedOn reads it
		Tools   []rowText `yaml:"tools"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&text); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRow, err)
	}
	if len(text.Tools) == 0 {
		return nil, fmt.Errorf("%w: it names no tool", ErrRow)
	}
	seen := map[string]bool{}
	out := make([]Row, 0, len(text.Tools))
	for _, t := range text.Tools {
		row, err := t.row()
		if err != nil {
			return nil, fmt.Errorf("tool %q: %w", t.Tool, err)
		}
		if seen[row.Tool] {
			return nil, fmt.Errorf("%w: tool %q has two rows", ErrRow, row.Tool)
		}
		seen[row.Tool] = true
		out = append(out, row)
	}
	for _, r := range out {
		leads := func(l Row) bool {
			return l.Tool == r.Follows && l.Follows == "" && strings.HasSuffix(l.Identity, ".json")
		}
		if r.Follows != "" && !slices.ContainsFunc(out, leads) {
			return nil, fmt.Errorf("%w: tool %q follows %q, which is no tool with a JSON manifest and a version of its own", ErrRow, r.Tool, r.Follows)
		}
	}
	return out, nil
}

// SwitchedOn is whether the range file lets a host change by ranges. A file that does not say is off.
func SwitchedOn(data []byte) (bool, error) {
	var text struct {
		Enabled bool `yaml:"tool_ranges_enabled"`
	}
	if err := yaml.Unmarshal(data, &text); err != nil {
		return false, fmt.Errorf("%w: %w", ErrRow, err)
	}
	return text.Enabled, nil
}

func (t rowText) row() (Row, error) {
	r := Row{Tool: t.Tool, Repo: t.Repo, Identity: t.Identity, ReleaseKeys: t.ReleaseKeys, TagKeys: t.TagKeys, Follows: t.Follows}
	switch {
	case t.Tool == "":
		return Row{}, fmt.Errorf("%w: no name", ErrRow)
	case !repoName.MatchString(t.Repo):
		return Row{}, fmt.Errorf("%w: repo %q is not owner/name", ErrRow, t.Repo)
	case !assetName.MatchString(t.Identity):
		return Row{}, fmt.Errorf("%w: identity %q is not a file name", ErrRow, t.Identity)
	case len(t.ReleaseKeys) == 0 || len(t.TagKeys) == 0:
		return Row{}, fmt.Errorf("%w: it needs a release key and a tag key", ErrRow)
	}
	for _, key := range slices.Concat(t.ReleaseKeys, t.TagKeys) {
		if !publicKey.MatchString(key) {
			return Row{}, fmt.Errorf("%w: %q is not a public key (type and base64)", ErrRow, key)
		}
	}
	for _, key := range t.ReleaseKeys {
		if slices.Contains(t.TagKeys, key) {
			return Row{}, fmt.Errorf("%w: one key is both a release key and a tag key", ErrRow)
		}
	}
	var err error
	if r.Range, err = ParseRange(t.Range); err != nil {
		return Row{}, err
	}
	for _, e := range t.Except {
		v, err := releasever.ParseVersion(e)
		if err != nil {
			return Row{}, fmt.Errorf("%w: except %q is not a version", ErrRow, e)
		}
		r.Except = append(r.Except, v)
	}
	return r, nil
}
