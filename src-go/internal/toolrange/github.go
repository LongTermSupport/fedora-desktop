package toolrange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// GitHub is the Source for a public repository. It sends no token, so a host needs no sign-in.
type GitHub struct {
	API       string // https://api.github.com
	Downloads string // https://github.com
	Client    *http.Client
}

// NewGitHub is the real GitHub. A redirect off https is refused.
func NewGitHub() GitHub {
	return GitHub{API: "https://api.github.com", Downloads: "https://github.com", Client: &http.Client{
		Timeout: time.Minute,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if next.URL.Scheme != "https" || len(via) >= 10 {
				return fmt.Errorf("%s: not followed: not https, or too many redirects", next.URL)
			}
			return nil
		},
	}}
}

// maxFile bounds one answer. Only lists, sums, signatures and manifests are read here: a page of
// a hundred releases with all their files is the largest.
const maxFile = 32 << 20

// errNotFound is GitHub's 404. A request it refuses for another reason (its rate limit is a 403)
// says nothing about what is there.
var errNotFound = errors.New("not found")

// Releases implements Source. It follows every page: a release missing from the list would go
// unjudged.
func (g GitHub) Releases(ctx context.Context, repo string) ([]Release, error) {
	var out []Release
	for page := 1; ; page++ {
		body, header, err := g.get(ctx, fmt.Sprintf("%s/repos/%s/releases?per_page=100&page=%d", g.API, repo, page))
		if err != nil {
			return nil, err
		}
		var list []struct {
			TagName           string `json:"tag_name"`
			Draft, Prerelease bool
		}
		if err := json.Unmarshal(body, &list); err != nil {
			return nil, fmt.Errorf("%s: not a list of releases: %w", repo, err)
		}
		for _, r := range list {
			out = append(out, Release{Tag: r.TagName, Draft: r.Draft, Prerelease: r.Prerelease})
		}
		if !strings.Contains(header.Get("Link"), `rel="next"`) {
			return out, nil
		}
	}
}

// Asset implements Source.
func (g GitHub) Asset(ctx context.Context, repo, tag, name string) ([]byte, error) {
	body, _, err := g.get(ctx, g.Downloads+"/"+repo+"/releases/download/"+tag+"/"+name)
	if errors.Is(err, errNotFound) {
		return nil, fmt.Errorf("%w: %s %s", ErrNoAsset, tag, name)
	}
	return body, err
}

// Tag implements Source. GitHub gives the bytes git signed and the signature apart; its own word
// on whether they verify is not read.
func (g GitHub) Tag(ctx context.Context, repo, tag string) (Tag, error) {
	var ref struct{ Object struct{ Type, SHA string } }
	err := g.object(ctx, repo, "ref/tags/"+tag, &ref)
	switch {
	case errors.Is(err, errNotFound):
		return Tag{}, fmt.Errorf("%w: there is no tag %s", ErrIdentity, tag)
	case err != nil:
		return Tag{}, err
	case ref.Object.Type != "tag":
		return Tag{}, fmt.Errorf("%w: %s is a lightweight tag", ErrSignature, tag)
	}
	var object struct {
		Verification struct{ Payload, Signature string }
	}
	if err := g.object(ctx, repo, "tags/"+ref.Object.SHA, &object); err != nil {
		return Tag{}, err
	}
	v := object.Verification
	if v.Payload == "" || v.Signature == "" {
		return Tag{}, fmt.Errorf("%w: the tag %s has no signature", ErrSignature, tag)
	}
	return Tag{Payload: []byte(v.Payload), Signature: []byte(v.Signature)}, nil
}

func (g GitHub) object(ctx context.Context, repo, path string, into any) error {
	body, _, err := g.get(ctx, g.API+"/repos/"+repo+"/git/"+path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("%s git/%s: %w", repo, path, err)
	}
	return nil
}

func (g GitHub) get(ctx context.Context, url string) (body []byte, header http.Header, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, nil, err
	}
	res, err := g.Client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, res.Body.Close()) }()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, nil, fmt.Errorf("%s: %w", url, errNotFound)
	default:
		if res.Header.Get("X-RateLimit-Remaining") == "0" {
			return nil, nil, fmt.Errorf("%s: GitHub's rate limit for this address is used up; try again within the hour", url)
		}
		return nil, nil, fmt.Errorf("%s: GitHub answered %s", url, res.Status)
	}
	body, err = io.ReadAll(io.LimitReader(res.Body, maxFile+1))
	if err == nil && len(body) > maxFile {
		err = fmt.Errorf("%s: larger than %d bytes", url, maxFile)
	}
	return body, res.Header, err
}
