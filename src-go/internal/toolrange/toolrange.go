// Package toolrange picks the release of one of our own tools that a host may install (Plan
// 00299 Task 2.1, issue 666): the newest one in a supported range whose signatures verify. It
// installs nothing and writes nothing; the caller holds the lock and runs the plays.
//
// The rules, each pinned by a test:
//
//   - T1: a candidate is a published release, neither a draft nor a pre-release, whose tag is
//     v<major>.<minor>.<patch>, inside the row's range and not on its except list.
//   - T2: the signed sums carry the trust. The release key signs them; the tag key signs the tag.
//     Each key is good for its own part and its own namespace only.
//   - T3: a file the sums list names the version and the source commit. Both must agree with the
//     tag, and the commit with the one the signed tag points at.
//   - T4: a release that fails T2 or T3 is refused by name and the next older one is tried. A
//     fetch that failed is no verdict on a release: it ends the run.
//   - T5: nothing older than the locked version is taken, unless that version is on the except
//     list. The locked version published again with other sums ends the run.
//   - T6: a tool that follows another takes the version the other's verified manifest names, and
//     no other. That version is held to the tool's own range, keys and holds; when it fails, the
//     run ends and neither tool changes. T5 holds for it too, except when the other tool itself
//     steps down from a version on its except list. It never changes without the other tool on a
//     host that has both.
package toolrange

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/releasever"
)

// SumsName is the file a release's sums are in; its signature is the same name with .sig.
const SumsName = "sha256sums.txt"

// The namespaces a signature is made for: ssh-keygen's for a file, and git's for a tag.
const (
	sumsNamespace = "file"
	tagNamespace  = "git"
)

var (
	// ErrNone is a range in which no release verifies.
	ErrNone = errors.New("no release in the range verifies")
	// ErrResummed is the locked version published again with other files.
	ErrResummed = errors.New("the locked version was published again with other sums")
	// ErrSignature is a signature no listed key of that role made.
	ErrSignature = errors.New("not signed by a listed key")
	// ErrIdentity is a release whose signed files do not name its version and commit.
	ErrIdentity = errors.New("the signed files do not name this release")
	// ErrSum is a file that is not the one the signed sums list, or sums that cannot be read.
	ErrSum = errors.New("not what the signed sums list")
	// ErrNoAsset is a file the release does not have; a Source returns it for exactly that.
	ErrNoAsset = errors.New("the release has no such file")
)

// verdicts are the errors that judge a release. Any other error is a fault of the run.
var verdicts = []error{ErrSignature, ErrIdentity, ErrSum, ErrNoAsset}

// Release is one published release, as its repository lists it.
type Release struct {
	Tag               string
	Draft, Prerelease bool
}

// Tag is a signed tag object: the bytes that were signed, and the signature.
type Tag struct{ Payload, Signature []byte }

// Source reads a repository's releases.
type Source interface {
	Releases(ctx context.Context, repo string) ([]Release, error)
	Asset(ctx context.Context, repo, tag, name string) ([]byte, error)
	Tag(ctx context.Context, repo, tag string) (Tag, error)
}

// readOnce answers a second read of a file, or of its absence, with the first one's result: the
// sums compared with the lock are then the sums that are returned.
type readOnce struct {
	Source
	files map[string]func() ([]byte, error)
}

func (s readOnce) Asset(ctx context.Context, repo, tag, name string) ([]byte, error) {
	at := tag + "/" + name
	if s.files[at] == nil {
		s.files[at] = sync.OnceValues(func() ([]byte, error) { return s.Source.Asset(ctx, repo, tag, name) })
	}
	return s.files[at]()
}

// Verifier checks a signature against one public key. A signature that does not verify is false
// and no error; an error is a check that could not be made.
type Verifier interface {
	Verify(ctx context.Context, key, namespace string, message, signature []byte) (bool, error)
	// ID is the key's fingerprint, which the lock records.
	ID(key string) (string, error)
}

// Locked is what the host has; the zero Version is nothing.
type Locked struct {
	Version releasever.Version
	Sums    map[string]string
	// Held are versions this host does not take. Unlike the row's except list, a held version
	// is never a reason to step down from the locked one.
	Held []releasever.Version
	// SomeFiles is an entry made from a pin, which names only the files a host installs.
	SomeFiles bool
}

func (l *Locked) matches(sums map[string]string) bool {
	if !l.SomeFiles {
		return maps.Equal(sums, l.Sums)
	}
	for name, sum := range l.Sums {
		if sums[name] != sum {
			return false
		}
	}
	return true
}

func (l *Locked) bars(v releasever.Version) bool {
	return l != nil && (v.Compare(l.Version) < 0 || (v != l.Version && slices.Contains(l.Held, v)))
}

// Candidate is a release that verified.
type Candidate struct {
	Version releasever.Version
	Tag     string
	Commit  string
	KeyID   string            // the release key that signed the sums
	Sums    map[string]string // sha256 by file name
	// Identity is the signed file that names the release, already checked: ccy's manifest.
	Identity []byte
	Facts    map[string]any // what Identity says of the release, for the plays
}

// Entry is what the lock records of c.
func (c Candidate) Entry() Entry {
	return Entry{Version: c.Version, Commit: c.Commit, KeyID: c.KeyID, Sums: c.Sums, Facts: c.Facts}
}

// CheckAsset reports whether data is the file the signed sums list under name.
func (c Candidate) CheckAsset(name string, data []byte) error {
	want, ok := c.Sums[name]
	if !ok {
		return fmt.Errorf("%w: %s %s is not listed", ErrSum, c.Tag, name)
	}
	got := sha256.Sum256(data)
	if hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("%w: %s %s has another sha256", ErrSum, c.Tag, name)
	}
	return nil
}

// Refusal is a release that was not taken, and why.
type Refusal struct {
	Version releasever.Version
	Err     error
}

// Result is the release to install, and those refused on the way to it.
type Result struct {
	Chosen  Candidate
	Refused []Refusal
}

// Resolver picks a release.
type Resolver struct {
	Source   Source
	Verifier Verifier
}

// Resolve picks the release row allows on a host that has lock (nil: nothing yet). The locked
// version itself is the answer when nothing newer verifies.
func (r Resolver) Resolve(ctx context.Context, row Row, lock *Locked) (Result, error) {
	r.Source = readOnce{Source: r.Source, files: map[string]func() ([]byte, error){}}
	list, err := r.Source.Releases(ctx, row.Repo)
	if err != nil {
		return Result{}, fmt.Errorf("%s: its releases could not be listed: %w", row.Tool, err)
	}
	if lock != nil && row.excepts(lock.Version) {
		lock = &Locked{Held: lock.Held} // T5: the locked version is a bad one, so the host may step down
	}
	versions := candidates(row, list, lock)
	if err = r.lockedUnchanged(ctx, row, versions, lock); err != nil {
		return Result{}, err
	}
	var out Result
	for _, v := range versions {
		c, err := r.inspect(ctx, row, v)
		if err == nil {
			out.Chosen = c
			return out, nil
		}
		if !isVerdict(err) {
			return Result{}, fmt.Errorf("%s v%s could not be checked: %w", row.Tool, v, err)
		}
		out.Refused = append(out.Refused, Refusal{Version: v, Err: err})
	}
	return out, fmt.Errorf("%w: %s %s", ErrNone, row.Tool, row.Range)
}

// Exact is release v of row, for a tool whose version another tool's release names (T6). Whether v
// may be older than the locked one is the caller's to judge.
func (r Resolver) Exact(ctx context.Context, row Row, v releasever.Version, lock *Locked) (Candidate, error) {
	if lock == nil {
		lock = &Locked{}
	}
	r.Source = readOnce{Source: r.Source, files: map[string]func() ([]byte, error){}}
	wrong := outside(row, v)
	if v != lock.Version && slices.Contains(lock.Held, v) {
		wrong = "held back on this host"
	}
	if wrong != "" {
		return Candidate{}, fmt.Errorf("%w: %s", ErrNotAllowed, wrong)
	}
	if err := r.lockedUnchanged(ctx, row, []releasever.Version{v}, lock); err != nil {
		return Candidate{}, err
	}
	return r.inspect(ctx, row, v)
}

// outside is why the range row holds v out, or "".
func outside(row Row, v releasever.Version) string {
	switch {
	case v.Compare(row.Range.Low) < 0:
		return "below the range " + row.Range.String()
	case !row.Range.Holds(v):
		return "above the range " + row.Range.String()
	case row.excepts(v):
		return "on the except list"
	default:
		return ""
	}
}

// names is the version of tool that c's manifest says it goes with, written with or without a v.
func (c Candidate) names(tool string) (releasever.Version, error) {
	var manifest map[string]any
	if err := json.Unmarshal(c.Identity, &manifest); err != nil {
		return releasever.Version{}, fmt.Errorf("%w: its manifest is not JSON: %w", ErrIdentity, err)
	}
	text, ok := manifest[tool].(string)
	if !ok {
		return releasever.Version{}, fmt.Errorf("%w: its manifest names no %s version", ErrIdentity, tool)
	}
	v, err := releasever.ParseVersion(strings.TrimPrefix(text, "v"))
	if err != nil {
		return releasever.Version{}, fmt.Errorf("%w: its manifest names %s %q: %w", ErrIdentity, tool, text, err)
	}
	return v, nil
}

// lockedUnchanged is T5's second half, asked before anything newer is looked at.
func (r Resolver) lockedUnchanged(ctx context.Context, row Row, versions []releasever.Version, lock *Locked) error {
	if lock == nil || !slices.Contains(versions, lock.Version) {
		return nil
	}
	sums, _, err := r.sums(ctx, row, "v"+lock.Version.String())
	switch {
	case isVerdict(err):
		return nil // refused by name if the run comes down to it
	case err != nil:
		return fmt.Errorf("%s v%s could not be checked: %w", row.Tool, lock.Version, err)
	case !lock.matches(sums):
		return fmt.Errorf("%w: %s v%s", ErrResummed, row.Tool, lock.Version)
	default:
		return nil
	}
}

func isVerdict(err error) bool {
	return slices.ContainsFunc(verdicts, func(v error) bool { return errors.Is(err, v) })
}

// candidates is T1, newest first, with nothing older than lock.
func candidates(row Row, list []Release, lock *Locked) []releasever.Version {
	var out []releasever.Version
	for _, rel := range list {
		number, ok := strings.CutPrefix(rel.Tag, "v")
		if !ok || rel.Draft || rel.Prerelease {
			continue
		}
		v, err := releasever.ParseVersion(number)
		if err != nil {
			continue // another kind of tag, not a release of this tool's numbering
		}
		if !row.Range.Holds(v) || row.excepts(v) || lock.bars(v) {
			continue
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b releasever.Version) int { return b.Compare(a) })
	return out
}

// inspect is T2 and T3 for one release.
func (r Resolver) inspect(ctx context.Context, row Row, v releasever.Version) (Candidate, error) {
	tag := "v" + v.String()
	sums, keyID, err := r.sums(ctx, row, tag)
	if err != nil {
		return Candidate{}, err
	}
	c := Candidate{Version: v, Tag: tag, KeyID: keyID, Sums: sums}
	name := strings.ReplaceAll(row.Identity, "{tag}", tag)
	if _, listed := sums[name]; !listed {
		return Candidate{}, fmt.Errorf("%w: %s does not list %s", ErrIdentity, SumsName, name)
	}
	if c.Identity, err = r.Source.Asset(ctx, row.Repo, tag, name); err != nil {
		return Candidate{}, err
	}
	if err = c.CheckAsset(name, c.Identity); err != nil {
		return Candidate{}, err
	}
	if c.Commit, c.Facts, err = identity(name, tag, c.Identity); err != nil {
		return Candidate{}, err
	}
	return c, r.checkTag(ctx, row, c)
}

// sums reads a release's sums once the release key's signature on them verifies.
func (r Resolver) sums(ctx context.Context, row Row, tag string) (map[string]string, string, error) {
	text, err := r.Source.Asset(ctx, row.Repo, tag, SumsName)
	if err != nil {
		return nil, "", err
	}
	signature, err := r.Source.Asset(ctx, row.Repo, tag, SumsName+".sig")
	if err != nil {
		return nil, "", err
	}
	key, err := r.signer(ctx, row.ReleaseKeys, sumsNamespace, text, signature)
	if err != nil {
		return nil, "", fmt.Errorf("%s %s: %w", tag, SumsName, err)
	}
	id, err := r.Verifier.ID(key)
	if err != nil {
		return nil, "", err
	}
	parsed, err := parseSums(string(text))
	return parsed, id, err
}

// checkTag holds the tag to the commit and the tag name the signed files gave.
func (r Resolver) checkTag(ctx context.Context, row Row, c Candidate) error {
	t, err := r.Source.Tag(ctx, row.Repo, c.Tag)
	if err != nil {
		return err
	}
	if _, err = r.signer(ctx, row.TagKeys, tagNamespace, t.Payload, t.Signature); err != nil {
		return fmt.Errorf("the tag %s: %w", c.Tag, err)
	}
	// git writes these three first and in this order.
	want := "object " + c.Commit + "\ntype commit\ntag " + c.Tag + "\n"
	if !strings.HasPrefix(string(t.Payload), want) {
		return fmt.Errorf("%w: the signed tag does not start with %q", ErrIdentity, want)
	}
	return nil
}

// signer is the one of keys that made the signature.
func (r Resolver) signer(ctx context.Context, keys []string, namespace string, message, signature []byte) (string, error) {
	for _, key := range keys {
		ok, err := r.Verifier.Verify(ctx, key, namespace, message, signature)
		if err != nil {
			return "", err
		}
		if ok {
			return key, nil
		}
	}
	return "", ErrSignature
}

// sumLine is one line of sha256sum's output: a plain file name, never a path.
var sumLine = regexp.MustCompile(`^([0-9a-f]{64})  ([A-Za-z0-9][A-Za-z0-9._-]*)$`)

func parseSums(text string) (map[string]string, error) {
	out := map[string]string{}
	for line := range strings.Lines(text) {
		m := sumLine.FindStringSubmatch(strings.TrimSuffix(line, "\n"))
		if m == nil {
			return nil, fmt.Errorf("%w: %s has a line that is not a sum: %q", ErrSum, SumsName, line)
		}
		if _, twice := out[m[2]]; twice {
			return nil, fmt.Errorf("%w: %s lists %s twice", ErrSum, SumsName, m[2])
		}
		out[m[2]] = m[1]
	}
	return out, nil
}

// fullCommit is a whole commit id, SHA-1 or SHA-256.
var fullCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// identity reads the commit from the file that names the release, once that file names tag: a
// JSON manifest (version without its v, and commit), or lines: the tag, the commit and, from the
// first release that has it, the source tree's id.
func identity(name, tag string, data []byte) (string, map[string]any, error) {
	version, commit := "", ""
	var facts map[string]any
	if strings.HasSuffix(name, ".json") {
		var m struct{ Version, Commit string }
		if err := json.Unmarshal(data, &m); err != nil {
			return "", nil, fmt.Errorf("%w: %s is not JSON: %w", ErrIdentity, name, err)
		}
		manifest, err := ReadManifest(data)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", name, err)
		}
		version, commit, facts = "v"+m.Version, m.Commit, manifest.Facts()
	} else {
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		if len(lines) != 2 && len(lines) != 3 {
			return "", nil, fmt.Errorf("%w: %s has %d lines, not 2 or 3", ErrIdentity, name, len(lines))
		}
		version, commit = lines[0], lines[1]
		if len(lines) == 3 {
			if !fullCommit.MatchString(lines[2]) {
				return "", nil, fmt.Errorf("%w: %s says %q, which is no full tree id", ErrIdentity, name, lines[2])
			}
			facts = map[string]any{sourceTree: lines[2]}
		}
	}
	if version != tag {
		return "", nil, fmt.Errorf("%w: %s says %q, the tag is %s", ErrIdentity, name, version, tag)
	}
	if !fullCommit.MatchString(commit) {
		return "", nil, fmt.Errorf("%w: %s says %q, which is no full commit id", ErrIdentity, name, commit)
	}
	return commit, facts, nil
}
