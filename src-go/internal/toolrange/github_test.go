package toolrange_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

// github serves answers by path and query, and 404 for anything else, as GitHub does.
func github(t *testing.T, answers map[string]string) toolrange.GitHub {
	t.Helper()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := answers[r.URL.RequestURI()]
		switch {
		case !ok:
			http.NotFound(w, r)
		case body == "limited":
			http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
		default:
			if next, more := answers["next of "+r.URL.RequestURI()]; more {
				w.Header().Set("Link", fmt.Sprintf(`<%s%s>; rel="next", <%s/last>; rel="last"`, server.URL, next, server.URL))
			}
			if _, err := w.Write([]byte(body)); err != nil {
				t.Error(err)
			}
		}
	}))
	t.Cleanup(server.Close)
	return toolrange.GitHub{API: server.URL, Downloads: server.URL + "/get", Client: server.Client()}
}

func TestEveryPageOfTheReleaseListIsRead(t *testing.T) {
	first, second := "/repos/example/ccy/releases?per_page=100&page=1", "/repos/example/ccy/releases?per_page=100&page=2"
	g := github(t, map[string]string{
		first:              `[{"tag_name":"v0.1.2","draft":false,"prerelease":true},{"tag_name":"v0.1.1","draft":true,"prerelease":false}]`,
		"next of " + first: second,
		second:             `[{"tag_name":"v0.1.0","draft":false,"prerelease":false}]`,
	})
	got, err := g.Releases(context.Background(), "example/ccy")
	want := []toolrange.Release{{Tag: "v0.1.2", Prerelease: true}, {Tag: "v0.1.1", Draft: true}, {Tag: "v0.1.0"}}
	if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%v %v", got, err)
	}
}

func TestAListThatCannotBeReadIsAFault(t *testing.T) {
	first := "/repos/example/ccy/releases?per_page=100&page=1"
	for name, answers := range map[string]map[string]string{
		"no such repository": {},
		"rate limited":       {first: "limited"},
		"not a list":         {first: `{"message":"moved"}`},
		"second page fails":  {first: `[]`, "next of " + first: "/x", "/repos/example/ccy/releases?per_page=100&page=2": "limited"},
	} {
		if got, err := github(t, answers).Releases(context.Background(), "example/ccy"); err == nil {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestAnAssetIsReadWholeAndOnlyAMissingOneIsAVerdict(t *testing.T) {
	at := "/get/example/ccy/releases/download/v0.1.0/"
	g := github(t, map[string]string{at + "sums": "the bytes\n", at + "busy": "limited"})
	if b, err := g.Asset(context.Background(), "example/ccy", "v0.1.0", "sums"); err != nil || string(b) != "the bytes\n" {
		t.Errorf("%q %v", b, err)
	}
	if _, err := g.Asset(context.Background(), "example/ccy", "v0.1.0", "gone"); !errors.Is(err, toolrange.ErrNoAsset) {
		t.Errorf("a missing file: %v", err)
	}
	if _, err := g.Asset(context.Background(), "example/ccy", "v0.1.0", "busy"); err == nil || errors.Is(err, toolrange.ErrNoAsset) {
		t.Errorf("a refused request: %v", err)
	}
}

func TestTheRateLimitIsNamedAndOnlyHTTPSIsFollowed(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
	})
	mux.HandleFunc("/get/", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/plain", http.StatusFound) })
	mux.HandleFunc("/plain", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/big/", func(w http.ResponseWriter, _ *http.Request) {
		// The reader stops at its bound and hangs up, so a failed write here is what is wanted.
		if _, err := w.Write(make([]byte, 40<<20)); err != nil {
			return
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	g := toolrange.NewGitHub()
	g.API, g.Downloads = server.URL, server.URL+"/get"
	if _, err := g.Releases(context.Background(), "example/ccy"); err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Errorf("rate limit: %v", err)
	}
	if _, err := g.Asset(context.Background(), "example/ccy", "v0.1.0", "x"); err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("a hop to plain http: %v", err)
	}
	g.Downloads = server.URL + "/big"
	if _, err := g.Asset(context.Background(), "example/ccy", "v0.1.0", "x"); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("an endless file: %v", err)
	}
}

const (
	refAt = "/repos/example/ccy/git/ref/tags/v0.1.0"
	tagAt = "/repos/example/ccy/git/tags/" + commitB
)

func TestATagThatIsNotASignedOneIsAVerdict(t *testing.T) {
	ref := func(kind string) string { return `{"object":{"type":"` + kind + `","sha":"` + commitB + `"}}` }
	for name, tc := range map[string]struct {
		answers map[string]string
		want    error
	}{
		"no tag":            {nil, toolrange.ErrIdentity},
		"a lightweight tag": {map[string]string{refAt: ref("commit")}, toolrange.ErrSignature},
		"an unsigned tag":   {map[string]string{refAt: ref("tag"), tagAt: `{"verification":{"payload":null,"signature":null}}`}, toolrange.ErrSignature},
	} {
		if _, err := github(t, tc.answers).Tag(context.Background(), "example/ccy", "v0.1.0"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, answers := range map[string]map[string]string{
		"the ref is refused":    {refAt: "limited"},
		"the object is refused": {refAt: ref("tag"), tagAt: "limited"},
		"the object is gone":    {refAt: ref("tag")},
	} {
		_, err := github(t, answers).Tag(context.Background(), "example/ccy", "v0.1.0")
		if err == nil || errors.Is(err, toolrange.ErrIdentity) || errors.Is(err, toolrange.ErrSignature) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A tag git itself signed, served in GitHub's shape, verifies with the real ssh-keygen.
func TestATagSignedByGitVerifies(t *testing.T) {
	private, public := keygen(t, "tag")
	repo, config := t.TempDir(), filepath.Join(t.TempDir(), "gitconfig")
	settings := "[user]\n\tname = t\n\temail = t@example.com\n\tsigningkey = " + private + "\n[gpg]\n\tformat = ssh\n"
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		env := append(os.Environ(), "GIT_CONFIG_GLOBAL="+config, "GIT_CONFIG_NOSYSTEM=1")
		res, err := execx.OS{}.Run(context.Background(), execx.Cmd{Name: "git", Args: append([]string{"-C", repo}, args...), Env: env})
		if err != nil {
			t.Fatal(err)
		}
		return string(res.Stdout)
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "--no-gpg-sign", "-m", "x")
	git("tag", "-s", "-m", "ccy 0.1.0", "v0.1.0")
	payload, signature, found := strings.Cut(git("cat-file", "tag", "v0.1.0"), "-----BEGIN")
	if !found {
		t.Fatal("git did not sign the tag")
	}
	object, err := json.Marshal(map[string]any{"verification": map[string]string{"payload": payload, "signature": "-----BEGIN" + signature}})
	if err != nil {
		t.Fatal(err)
	}
	g := github(t, map[string]string{refAt: `{"object":{"type":"tag","sha":"` + commitB + `"}}`, tagAt: string(object)})
	tag, err := g.Tag(context.Background(), "example/ccy", "v0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	v := toolrange.SSHVerifier{Runner: execx.OS{}}
	for want, message := range map[bool][]byte{true: tag.Payload, false: append([]byte("x"), tag.Payload...)} {
		if ok, err := v.Verify(context.Background(), public, "git", message, tag.Signature); err != nil || ok != want {
			t.Errorf("%q: %v %v", message, ok, err)
		}
	}
	if !strings.HasPrefix(string(tag.Payload), "object "+strings.TrimSpace(git("rev-parse", "HEAD"))+"\ntype commit\ntag v0.1.0\n") {
		t.Errorf("git writes other headers than checkTag reads: %q", tag.Payload)
	}
}
