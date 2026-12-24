package toolrange_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/releasever"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

func TestTheCaretRange(t *testing.T) {
	for _, tc := range []struct {
		text    string
		in, out []string
	}{
		{"^0.1.72", []string{"0.1.72", "0.1.100"}, []string{"0.1.71", "0.2.0", "1.0.0"}},
		{"^1.2.3", []string{"1.2.3", "1.9.0"}, []string{"1.2.2", "2.0.0", "0.9.9"}},
		{"^0.0.3", []string{"0.0.3"}, []string{"0.0.2", "0.0.4", "0.1.0"}},
	} {
		r, err := toolrange.ParseRange(tc.text)
		if err != nil {
			t.Fatal(err)
		}
		for want, list := range map[bool][]string{true: tc.in, false: tc.out} {
			for _, s := range list {
				v, err := releasever.ParseVersion(s)
				if err != nil {
					t.Fatal(err)
				}
				if r.Holds(v) != want {
					t.Errorf("%s holds %s: %v", tc.text, s, !want)
				}
			}
		}
	}
	for _, bad := range []string{"", "0.1.72", "~0.1.72", ">=0.1", "^0.1", "^v0.1.72", "*", "^0.0.0"} {
		if _, err := toolrange.ParseRange(bad); !errors.Is(err, toolrange.ErrRow) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

const goodRow = `tools:
  - tool: ccy
    repo: example/ccy
    range: "^0.1.73"
    except: ["0.1.75"]
    identity: ccy-manifest.json
    release_keys: ["ssh-ed25519 AAAArelease"]
    tag_keys: ["ssh-ed25519 AAAAtag"]
`

func TestTheRangeFileIsReadWhole(t *testing.T) {
	rows, err := toolrange.Parse([]byte(goodRow))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Tool != "ccy" || len(rows[0].Except) != 1 || rows[0].Range.String() != ">=0.1.73 <0.2.0" {
		t.Fatalf("%+v", rows)
	}
}

func TestARowThatIsNotWholeIsRefused(t *testing.T) {
	for name, change := range map[string][2]string{
		"unknown key":              {"    except:", "    excpet:"},
		"no release key":           {`["ssh-ed25519 AAAArelease"]`, "[]"},
		"no tag key":               {`["ssh-ed25519 AAAAtag"]`, "[]"},
		"one key for both roles":   {"AAAAtag", "AAAArelease"},
		"a key with an option":     {`"ssh-ed25519 AAAAtag"`, `"cert-authority ssh-ed25519 AAAAtag"`},
		"a key with a second line": {`"ssh-ed25519 AAAAtag"`, `"ssh-ed25519 AAAAtag\nsigner ssh-ed25519 AAAAx"`},
		"a repo that is a path":    {"example/ccy", "example/ccy/../x"},
		"an identity in a folder":  {"ccy-manifest.json", "a/ccy-manifest.json"},
		"an except of no version":  {`"0.1.75"`, `"0.1"`},
		"no range":                 {`"^0.1.73"`, `""`},
		"no tool":                  {"tool: ccy", `tool: ""`},
	} {
		t.Run(name, func(t *testing.T) {
			text := strings.Replace(goodRow, change[0], change[1], 1)
			if text == goodRow {
				t.Fatal("the change did not apply")
			}
			if _, err := toolrange.Parse([]byte(text)); !errors.Is(err, toolrange.ErrRow) {
				t.Fatalf("%v", err)
			}
		})
	}
	twice := goodRow + strings.TrimPrefix(goodRow, "tools:\n")
	for name, text := range map[string]string{"empty": "", "no tools": "tools: []\n", "two rows": twice} {
		if _, err := toolrange.Parse([]byte(text)); !errors.Is(err, toolrange.ErrRow) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// keygen makes a throwaway key and returns its private file and its public half.
func keygen(t *testing.T, name string) (string, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	run(t, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", file)
	pub, err := os.ReadFile(file + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	return file, strings.TrimSpace(string(pub))
}

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{Name: name, Args: args})
	if err != nil {
		t.Fatal(err)
	}
	return string(res.Stdout)
}

// sign is the signature of "the sums" by the key in file, made for one namespace.
func sign(t *testing.T, file, namespace string) []byte {
	t.Helper()
	message := filepath.Join(t.TempDir(), "message")
	if err := os.WriteFile(message, []byte("the sums\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, "ssh-keygen", "-q", "-Y", "sign", "-f", file, "-n", namespace, message)
	signature, err := os.ReadFile(message + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	return signature
}

// The real ssh-keygen: only the listed key, for its own namespace, over these bytes, verifies.
func TestTheRealProgramJudgesKeyNamespaceAndBytes(t *testing.T) {
	private, public := keygen(t, "release")
	_, other := keygen(t, "tag")
	signature, asTag := sign(t, private, "file"), sign(t, private, "git")
	v := toolrange.SSHVerifier{Runner: execx.OS{}}
	for name, tc := range map[string]struct {
		key, namespace, message string
		signature               []byte
		want                    bool
	}{
		"as signed":         {public, "file", "the sums\n", signature, true},
		"as signed, a tag":  {public, "git", "the sums\n", asTag, true},
		"a tag's, as sums":  {public, "file", "the sums\n", asTag, false},
		"another key":       {other, "file", "the sums\n", signature, false},
		"another namespace": {public, "git", "the sums\n", signature, false},
		"other bytes":       {public, "file", "the sums", signature, false},
		"no signature":      {public, "file", "the sums\n", nil, false},
	} {
		got, err := v.Verify(context.Background(), tc.key, tc.namespace, []byte(tc.message), tc.signature)
		if err != nil || got != tc.want {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	id, err := v.ID(public)
	if err != nil || !strings.Contains(run(t, "ssh-keygen", "-l", "-f", private+".pub"), " "+id+" ") {
		t.Errorf("%s %v", id, err)
	}
}

// A key ssh-keygen cannot read, and an ssh-keygen that does not know the request, say nothing
// about the signature.
func TestAnotherFailureOfTheProgramIsAnError(t *testing.T) {
	private, public := keygen(t, "release")
	signature := sign(t, private, "file")
	v := toolrange.SSHVerifier{Runner: execx.OS{}}
	if ok, err := v.Verify(context.Background(), "ssh-ed25519 AAAA", "file", []byte("the sums\n"), signature); ok || err == nil {
		t.Errorf("an unreadable key: %v %v", ok, err)
	}
	v.Runner = oldProgram{}
	if ok, err := v.Verify(context.Background(), public, "file", []byte("the sums\n"), signature); ok || err == nil {
		t.Errorf("an old ssh-keygen: %v %v", ok, err)
	}
}

// oldProgram is an ssh-keygen that refuses its arguments.
type oldProgram struct{}

func (oldProgram) Run(ctx context.Context, _ execx.Cmd) (execx.Result, error) {
	return execx.OS{}.Run(ctx, execx.Cmd{Name: "ssh-keygen", Args: []string{"-Y", "nonsense"}})
}

type noProgram struct{}

var errNoProgram = errors.New("no such program")

func (noProgram) Run(context.Context, execx.Cmd) (execx.Result, error) {
	return execx.Result{}, errNoProgram
}

func TestACheckThatCouldNotRunIsAnErrorNotARefusal(t *testing.T) {
	v := toolrange.SSHVerifier{Runner: noProgram{}}
	if _, err := v.Verify(context.Background(), releaseKey, "file", nil, nil); !errors.Is(err, errNoProgram) {
		t.Fatalf("%v", err)
	}
	if _, err := v.ID("not a key"); !errors.Is(err, toolrange.ErrRow) {
		t.Fatalf("%v", err)
	}
	twoLines := releaseKey + "\n* " + otherKey
	if _, err := v.Verify(context.Background(), twoLines, "file", nil, nil); !errors.Is(err, toolrange.ErrRow) {
		t.Fatalf("%v", err)
	}
}
