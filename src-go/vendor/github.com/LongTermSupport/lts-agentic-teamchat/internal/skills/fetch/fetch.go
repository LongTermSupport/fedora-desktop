// Package fetch takes the newest stable tag of a skill repository whose signature verifies
// against the host's pinned signer (Plan 00014 Task 2.1). Every git operation is behind Git, so
// the policy here is tested with fakes. Nothing unverified is returned: a tag that fails is a
// refusal that names the tag, never a fall back to an older one (the caller keeps its last good
// version).
package fetch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
)

// The refusals, each wrapped with the ref it names.
var (
	ErrUnsigned     = errors.New("the tag is not signed")
	ErrWrongSigner  = errors.New("the tag is signed by a key that is not the pinned signer")
	ErrLightweight  = errors.New("the tag is lightweight, not an annotated tag")
	ErrTagMoved     = errors.New("the tag names a different object than when it was accepted")
	ErrNotATag      = errors.New("the ref is not a refs/tags/ tag")
	ErrNotStable    = errors.New("the tag is a pre-release, not a stable version")
	ErrMalformedTag = errors.New("the tag name is not vMAJOR.MINOR.PATCH")
	ErrNoStableTag  = errors.New("the repository has no stable tag")
	ErrUnverified   = errors.New("the tag's signature could not be judged")
)

// Type is a ref's object type.
type Type string

// The object types a ref can point at.
const (
	Annotated   Type = "tag"
	Lightweight Type = "lightweight"
	Commit      Type = "commit"
)

// Ref is one ref of the repository.
type Ref struct {
	// Name is the full ref name, such as refs/tags/v1.2.3.
	Name string
	Type Type
	// Object is the id of the object the ref points at: for an annotated tag, the tag object.
	Object string
}

// Verdict is a tag's signature judged against the allowed signers.
type Verdict int

// The verdicts. Good is the only one that passes.
const (
	Good Verdict = iota
	Unsigned
	WrongSigner
)

// Git is the repository.
type Git interface {
	// Fetch brings the remote's tags in.
	Fetch(ctx context.Context) error
	// Refs lists the refs that are candidates: every tag, with its type and object.
	Refs(ctx context.Context) ([]Ref, error)
	// Verify judges ref's signature against the pinned signer. An error is a check that could
	// not reach a verdict.
	Verify(ctx context.Context, ref string) (Verdict, error)
	// ReadFiles returns the named files of the commit the tag object names.
	ReadFiles(ctx context.Context, object string, names []string) (map[string][]byte, error)
}

// Result is a verified skill set and the tag it came from.
type Result struct {
	Skills skills.Skills
	Tag    string
	Object string
}

// Fetcher takes verified skills from Git.
type Fetcher struct {
	Git Git
}

var versionRE = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$`)

const tagPrefix = "refs/tags/"

// version is a parsed tag name.
type version struct {
	nums [3]int
	pre  bool
}

func parseTag(ref string) (version, error) {
	name, ok := strings.CutPrefix(ref, tagPrefix)
	if !ok {
		return version{}, fmt.Errorf("%w: %s", ErrNotATag, ref)
	}
	m := versionRE.FindStringSubmatch(name)
	if m == nil {
		return version{}, fmt.Errorf("%w: %s", ErrMalformedTag, ref)
	}
	v := version{pre: m[4] != ""}
	for i := range v.nums {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return version{}, fmt.Errorf("%w: %s: %w", ErrMalformedTag, ref, err)
		}
		v.nums[i] = n
	}
	return v, nil
}

type candidate struct {
	ref Ref
	ver version
}

// Latest fetches, then verifies and reads the newest stable tag. accepted maps a tag ref to the
// object it named when last accepted; a listed tag now naming another object is ErrTagMoved.
func (f Fetcher) Latest(ctx context.Context, accepted map[string]string) (Result, error) {
	if err := f.Git.Fetch(ctx); err != nil {
		return Result{}, fmt.Errorf("fetching the skill repository: %w", err)
	}
	refs, err := f.Git.Refs(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("listing the skill repository's tags: %w", err)
	}
	stable, err := stableTags(refs, accepted)
	if err != nil {
		return Result{}, err
	}
	if len(stable) == 0 {
		return Result{}, ErrNoStableTag
	}
	newest := slices.MaxFunc(stable, func(a, b candidate) int { return slices.Compare(a.ver.nums[:], b.ver.nums[:]) })
	return f.take(ctx, newest.ref)
}

// stableTags checks every ref and returns the stable ones; a ref that is not a well-formed tag,
// or that moved, fails the whole listing. A pre-release is not a candidate and is left out.
func stableTags(refs []Ref, accepted map[string]string) ([]candidate, error) {
	var out []candidate
	for _, r := range refs {
		v, err := parseTag(r.Name)
		if err != nil {
			return nil, err
		}
		if was, ok := accepted[r.Name]; ok && was != r.Object {
			return nil, fmt.Errorf("%w: %s was %s, is %s", ErrTagMoved, r.Name, was, r.Object)
		}
		if !v.pre {
			out = append(out, candidate{r, v})
		}
	}
	return out, nil
}

// Resolve verifies and reads the one tag ref names (a pin, to roll back): a ref that is not a
// refs/tags/ stable tag is refused.
func (f Fetcher) Resolve(ctx context.Context, ref string, accepted map[string]string) (Result, error) {
	v, err := parseTag(ref)
	if err != nil {
		return Result{}, err
	}
	if v.pre {
		return Result{}, fmt.Errorf("%w: %s", ErrNotStable, ref)
	}
	if err := f.Git.Fetch(ctx); err != nil {
		return Result{}, fmt.Errorf("fetching the skill repository: %w", err)
	}
	refs, err := f.Git.Refs(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("listing the skill repository's tags: %w", err)
	}
	if _, err := stableTags(refs, accepted); err != nil {
		return Result{}, err
	}
	i := slices.IndexFunc(refs, func(r Ref) bool { return r.Name == ref })
	if i < 0 {
		return Result{}, fmt.Errorf("%w: %s is not in the repository", ErrNotATag, ref)
	}
	return f.take(ctx, refs[i])
}

// take verifies r and reads its skill set.
func (f Fetcher) take(ctx context.Context, r Ref) (Result, error) {
	if r.Type != Annotated {
		return Result{}, fmt.Errorf("%w: %s", ErrLightweight, r.Name)
	}
	verdict, err := f.Git.Verify(ctx, r.Name)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %s: %w", ErrUnverified, r.Name, err)
	}
	if err := verdictError(verdict, r.Name); err != nil {
		return Result{}, err
	}
	files, err := f.Git.ReadFiles(ctx, r.Object, skills.Required)
	if err != nil {
		return Result{}, fmt.Errorf("reading the skills of %s: %w", r.Name, err)
	}
	set := skills.Skills{Version: r.Name[len(tagPrefix):], Files: files}
	if err := set.Validate(); err != nil {
		return Result{}, fmt.Errorf("%s: %w", r.Name, err)
	}
	return Result{Skills: set, Tag: r.Name, Object: r.Object}, nil
}

func verdictError(v Verdict, ref string) error {
	switch v {
	case Good:
		return nil
	case Unsigned:
		return fmt.Errorf("%w: %s", ErrUnsigned, ref)
	case WrongSigner:
		return fmt.Errorf("%w: %s", ErrWrongSigner, ref)
	}
	return fmt.Errorf("%w: %s: verdict %d", ErrUnverified, ref, int(v))
}
