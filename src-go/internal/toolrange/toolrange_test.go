package toolrange_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

const (
	releaseKey = "ssh-ed25519 AAAArelease"
	tagKey     = "ssh-ed25519 AAAAtag"
	otherKey   = "ssh-ed25519 AAAAother"
	commitA    = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB    = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

var errNetwork = errors.New("network down")

// signed is the fake's signature: the key, the namespace and the message, so a check that asks
// for another key, another namespace or other bytes fails as ssh-keygen's would.
func signed(key, namespace string, message []byte) []byte {
	return []byte(key + "|" + namespace + "|" + string(message))
}

type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, key, namespace string, message, signature []byte) (bool, error) {
	return string(signed(key, namespace, message)) == string(signature), nil
}

func (fakeVerifier) ID(key string) (string, error) { return "id:" + key, nil }

// world is a repository's releases as the resolver sees them.
type world struct {
	list    []toolrange.Release
	files   map[string][]byte // "tag/asset"
	tags    map[string]toolrange.Tag
	listErr error
	getErr  map[string]error
	got     []string
}

func newWorld() *world {
	return &world{files: map[string][]byte{}, tags: map[string]toolrange.Tag{}, getErr: map[string]error{}}
}

func (w *world) Releases(context.Context, string) ([]toolrange.Release, error) {
	return w.list, w.listErr
}

func (w *world) Asset(_ context.Context, _, tag, name string) ([]byte, error) {
	at := tag + "/" + name
	w.got = append(w.got, at)
	if err := w.getErr[at]; err != nil {
		return nil, err
	}
	b, ok := w.files[at]
	if !ok {
		return nil, fmt.Errorf("%w: %s", toolrange.ErrNoAsset, at)
	}
	return b, nil
}

func (w *world) Tag(_ context.Context, _, tag string) (toolrange.Tag, error) {
	return w.tags[tag], nil
}

// spec is one release to publish; the zero value of a field is the right one.
type spec struct {
	version              string
	commit               string
	sumsKey, sumsSpace   string
	tagKey, tagSpace     string
	saysVersion, saysTag string
	saysCommit           string
	tagHead              string // put before the tag object's own headers
	noIdentity           bool
	draft, pre           bool
	content              string
	goesWith             string // the teamchat version the JSON manifest names
	tree                 string // the .version file's third line
}

func or(s, otherwise string) string {
	if s == "" {
		return otherwise
	}
	return s
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// publish adds a release with an identity file of each shape: teamchat's two lines, ccy's JSON.
func (w *world) publish(s spec) {
	tag := "v" + s.version
	commit := or(s.commit, commitA)
	files := map[string][]byte{"teamchat-linux-amd64": []byte(or(s.content, "binary "+s.version))}
	if !s.noIdentity {
		says := "v" + or(s.saysVersion, s.version)
		files["teamchat-"+tag+".version"] = []byte(says + "\n" + or(s.saysCommit, commit) + "\n" + s.tree)
	}
	with := ""
	if s.goesWith != "" {
		with = `,"teamchat":"v` + s.goesWith + `"`
	}
	files["ccy-manifest.json"] = []byte(`{"schema":1,"version":"` + s.version + `","commit":"` + commit + `"` + with + `,"container":"2.84.744","go":"1.27.5",` +
		`"libs":["lib/common.bash"],"commands":[{"asset":"ccc","name":"ccc","class":"user-bin","optional":true}]}`)
	var sums strings.Builder
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(&sums, "%s  %s\n", sum(files[name]), name)
	}
	files[toolrange.SumsName] = []byte(sums.String())
	files[toolrange.SumsName+".sig"] = signed(or(s.sumsKey, releaseKey), or(s.sumsSpace, "file"), []byte(sums.String()))
	for name, b := range files {
		w.files[tag+"/"+name] = b
	}
	payload := []byte(s.tagHead + "object " + commit + "\ntype commit\ntag " + or(s.saysTag, tag) + "\ntagger t <t@example.com> 1 +0000\n\nx\n")
	w.tags[tag] = toolrange.Tag{Payload: payload, Signature: signed(or(s.tagKey, tagKey), or(s.tagSpace, "git"), payload)}
	w.list = append(w.list, toolrange.Release{Tag: tag, Draft: s.draft, Prerelease: s.pre})
}

func row(t *testing.T, constraint string, except ...string) toolrange.Row {
	t.Helper()
	text := "tools:\n  - tool: teamchat\n    repo: example/teamchat\n    range: \"" + constraint + "\"\n" +
		"    identity: \"teamchat-{tag}.version\"\n    release_keys: [\"" + releaseKey + "\"]\n    tag_keys: [\"" + tagKey + "\"]\n"
	if len(except) > 0 {
		text += "    except: [\"" + strings.Join(except, "\", \"") + "\"]\n"
	}
	rows, err := toolrange.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return rows[0]
}

func resolve(w *world, r toolrange.Row, lock *toolrange.Locked) (toolrange.Result, error) {
	return toolrange.Resolver{Source: w, Verifier: fakeVerifier{}}.Resolve(context.Background(), r, lock)
}

func wantChosen(t *testing.T, got toolrange.Result, err error, version string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if got.Chosen.Version.String() != version {
		t.Fatalf("chose %s, want %s; refused %v", got.Chosen.Version, version, got.Refused)
	}
}

func TestTheNewestReleaseInTheRangeIsChosen(t *testing.T) {
	w := newWorld()
	for _, v := range []string{"0.1.71", "0.1.9", "0.1.80", "0.1.79", "0.2.0", "1.0.0"} {
		w.publish(spec{version: v})
	}
	got, err := resolve(w, row(t, "^0.1.72"), nil)
	wantChosen(t, got, err, "0.1.80")
	if got.Chosen.Commit != commitA || got.Chosen.KeyID != "id:"+releaseKey {
		t.Fatalf("%+v", got.Chosen)
	}
}

func TestDraftAndPreReleasesAndOtherTagsAreNotCandidates(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.80"})
	w.publish(spec{version: "0.1.81", draft: true})
	w.publish(spec{version: "0.1.82", pre: true})
	w.list = append(w.list, toolrange.Release{Tag: "v0.1.83-rc1"}, toolrange.Release{Tag: "nightly"}, toolrange.Release{Tag: "0.1.84"})
	got, err := resolve(w, row(t, "^0.1.72"), nil)
	wantChosen(t, got, err, "0.1.80")
}

// Each of these is a newest release that must not be installed; the one before it is good.
func TestAReleaseThatDoesNotVerifyIsRefusedByName(t *testing.T) {
	for name, tc := range map[string]struct {
		bad  spec
		want error
	}{
		"sums signed by an unknown key":      {spec{sumsKey: otherKey}, toolrange.ErrSignature},
		"sums signed by the tag key":         {spec{sumsKey: tagKey}, toolrange.ErrSignature},
		"sums signed for another use":        {spec{sumsSpace: "git"}, toolrange.ErrSignature},
		"tag signed by an unknown key":       {spec{tagKey: otherKey}, toolrange.ErrSignature},
		"tag signed by the release key":      {spec{tagKey: releaseKey}, toolrange.ErrSignature},
		"tag signed for another use":         {spec{tagSpace: "file"}, toolrange.ErrSignature},
		"signed files name an older one":     {spec{saysVersion: "0.1.79"}, toolrange.ErrIdentity},
		"signed files name no version":       {spec{noIdentity: true}, toolrange.ErrIdentity},
		"signed files name another commit":   {spec{saysCommit: commitB}, toolrange.ErrIdentity},
		"the tag object names another tag":   {spec{saysTag: "v0.1.79"}, toolrange.ErrIdentity},
		"the commit is not a full commit id": {spec{commit: "aaaa"}, toolrange.ErrIdentity},
		"the tag object names two commits":   {spec{tagHead: "object " + commitB + "\n"}, toolrange.ErrIdentity},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.publish(spec{version: "0.1.79"})
			tc.bad.version = "0.1.80"
			w.publish(tc.bad)
			got, err := resolve(w, row(t, "^0.1.72"), nil)
			wantChosen(t, got, err, "0.1.79")
			if len(got.Refused) != 1 || got.Refused[0].Version.String() != "0.1.80" || !errors.Is(got.Refused[0].Err, tc.want) {
				t.Fatalf("refused %v", got.Refused)
			}
		})
	}
}

func TestAMissingSignatureIsRefused(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.79"})
	w.publish(spec{version: "0.1.80"})
	delete(w.files, "v0.1.80/"+toolrange.SumsName+".sig")
	got, err := resolve(w, row(t, "^0.1.72"), nil)
	wantChosen(t, got, err, "0.1.79")
	if len(got.Refused) != 1 || !errors.Is(got.Refused[0].Err, toolrange.ErrNoAsset) {
		t.Fatalf("refused %v", got.Refused)
	}
}

// A fetch that failed says nothing about the release, so an older one is not taken instead.
func TestAFailedFetchStopsTheRunAndNeverPicksAnOlderRelease(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.79"})
	w.publish(spec{version: "0.1.80"})
	w.getErr["v0.1.80/"+toolrange.SumsName] = errNetwork
	if _, err := resolve(w, row(t, "^0.1.72"), nil); !errors.Is(err, errNetwork) {
		t.Fatalf("%v", err)
	}
	w.listErr = errNetwork
	if _, err := resolve(w, row(t, "^0.1.72"), nil); !errors.Is(err, errNetwork) {
		t.Fatalf("%v", err)
	}
}

func TestNoReleaseThatVerifiesIsAnErrorThatStillNamesTheRefused(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.80", sumsKey: otherKey})
	got, err := resolve(w, row(t, "^0.1.72"), nil)
	if !errors.Is(err, toolrange.ErrNone) || len(got.Refused) != 1 {
		t.Fatalf("%v %v", err, got.Refused)
	}
}

// locked is a host's lock on 0.1.80, taken from w.
func locked(t *testing.T, w *world) *toolrange.Locked {
	t.Helper()
	got, err := resolve(w, row(t, "^0.1.80"), nil)
	if err != nil {
		t.Fatal(err)
	}
	return &toolrange.Locked{Version: got.Chosen.Version, Sums: got.Chosen.Sums}
}

func TestNothingOlderThanTheLockIsTaken(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.80"})
	lock := locked(t, w)
	w.publish(spec{version: "0.1.79"})
	w.publish(spec{version: "0.1.81", sumsKey: otherKey})
	got, err := resolve(w, row(t, "^0.1.72"), lock)
	wantChosen(t, got, err, "0.1.80")
	if len(got.Refused) != 1 {
		t.Fatalf("refused %v", got.Refused)
	}
}

// A key that was removed takes the locked release with it; the host then stays as it is.
func TestALockedVersionThatNoLongerVerifiesDoesNotStepDown(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.80"})
	lock := locked(t, w)
	revoked := newWorld()
	revoked.publish(spec{version: "0.1.79"})
	revoked.publish(spec{version: "0.1.80", sumsKey: otherKey})
	got, err := resolve(revoked, row(t, "^0.1.72"), lock)
	if !errors.Is(err, toolrange.ErrNone) || len(got.Refused) != 1 || got.Refused[0].Version != lock.Version {
		t.Fatalf("%v %v", err, got.Refused)
	}
}

func TestALockedVersionOnTheExceptListStepsDown(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.80"})
	lock := locked(t, w)
	w.publish(spec{version: "0.1.79"})
	got, err := resolve(w, row(t, "^0.1.72", "0.1.80"), lock)
	wantChosen(t, got, err, "0.1.79")
}

func TestAnExceptedVersionIsNeverChosen(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.79"})
	w.publish(spec{version: "0.1.80"})
	got, err := resolve(w, row(t, "^0.1.72", "0.1.80"), nil)
	wantChosen(t, got, err, "0.1.79")
}

// The locked version published again with other files, validly signed, is refused outright, and
// a newer release does not hide it.
func TestTheLockedVersionWithOtherSumsStopsTheRun(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.80"})
	lock := locked(t, w)
	again := newWorld()
	again.publish(spec{version: "0.1.80", content: "other bytes"})
	again.publish(spec{version: "0.1.81"})
	if _, err := resolve(again, row(t, "^0.1.72"), lock); !errors.Is(err, toolrange.ErrResummed) {
		t.Fatalf("%v", err)
	}
}

func TestAnAssetIsCheckedAgainstTheSignedSums(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.80"})
	got, err := resolve(w, row(t, "^0.1.72"), nil)
	wantChosen(t, got, err, "0.1.80")
	if err = got.Chosen.CheckAsset("teamchat-linux-amd64", []byte("binary 0.1.80")); err != nil {
		t.Fatal(err)
	}
	if err = got.Chosen.CheckAsset("teamchat-linux-amd64", []byte("replaced")); !errors.Is(err, toolrange.ErrSum) {
		t.Fatalf("%v", err)
	}
	if err = got.Chosen.CheckAsset("not-listed", nil); !errors.Is(err, toolrange.ErrSum) {
		t.Fatalf("%v", err)
	}
}

func TestTheIdentityFileIsCheckedAgainstTheSums(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.79"})
	w.publish(spec{version: "0.1.80"})
	w.files["v0.1.80/teamchat-v0.1.80.version"] = []byte("v0.1.80\n" + commitB + "\n")
	got, err := resolve(w, row(t, "^0.1.72"), nil)
	wantChosen(t, got, err, "0.1.79")
	if len(got.Refused) != 1 || !errors.Is(got.Refused[0].Err, toolrange.ErrSum) {
		t.Fatalf("refused %v", got.Refused)
	}
}

// Two reads could differ: the first match the lock, the second be what is installed. A file that
// was missing is not asked for again either.
func TestNoFileIsFetchedTwice(t *testing.T) {
	for name, tc := range map[string]struct{ lock, unsigned bool }{
		"no lock":                     {},
		"the locked version":          {lock: true},
		"the locked version unsigned": {lock: true, unsigned: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.publish(spec{version: "0.1.80"})
			var lock *toolrange.Locked
			if tc.lock {
				lock = locked(t, w)
			}
			want := error(nil)
			if tc.unsigned {
				delete(w.files, "v0.1.80/"+toolrange.SumsName+".sig")
				want = toolrange.ErrNone
			}
			w.got = nil
			if _, err := resolve(w, row(t, "^0.1.72"), lock); !errors.Is(err, want) {
				t.Fatal(err)
			}
			seen := map[string]bool{}
			for _, at := range w.got {
				if seen[at] {
					t.Fatalf("%s fetched twice", at)
				}
				seen[at] = true
			}
		})
	}
}
