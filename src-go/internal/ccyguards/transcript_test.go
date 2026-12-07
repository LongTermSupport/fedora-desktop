package ccyguards

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/transcript"
)

// fixedMtime is the modification time the fixture is written with: a fixed instant, so no test
// depends on the hour it runs in.
var fixedMtime = time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)

const sample = `{"type":"user","timestamp":"2026-10-08T10:00:00.000Z","message":{"content":"hi"}}
{"type":"assistant","message":{"model":"claude-opus-5-5","usage":{"input_tokens":2,"cache_creation_input_tokens":4543,"cache_read_input_tokens":203980,"output_tokens":866}}}
{"type":"assistant","isSidechain":true,"message":{"model":"claude-opus-5-5","usage":{"input_tokens":9,"cache_creation_input_tokens":0,"cache_read_input_tokens":40000}}}
{"type":"assistant","message":{"model":"<synthetic>","usage":{"input_tokens":0,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}
{"type":"assistant","message":{"usa`

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, fixedMtime, fixedMtime); err != nil {
		t.Fatal(err)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for dir := wd; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, statErr := os.Stat(filepath.Join(dir, "files/var/local/claude-yolo/lib/session-registry.bash")); statErr == nil {
			return dir
		}
	}
	t.Fatalf("repo root not found above %s", wd)
	return ""
}

// The transcript package's functions answer what ccy's bash library (with jq) answers on the same
// files.
func TestTranscriptAgreesWithTheBashLibrary(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed, so there is no bash answer to compare with")
	}
	root := repoRoot(t)
	f := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, f, sample+"\n"+
		`{"type":"user","timestamp":"2026-10-08T10:05:00.120Z","message":{"content":"continue"}}`+"\n"+
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-10-08T10:06:30.500Z","compactMetadata":{"postTokens":9000}}`+"\n")
	lib := filepath.Join(root, "files/var/local/claude-yolo/lib/session-registry.bash")
	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "bash",
		Args: []string{"-c", `set -euo pipefail; print_error() { printf 'ERROR: %s\n' "$*" >&2; }; source "$1"
ccy_transcript_context_tokens "$2"; ccy_transcript_took_input_since "$2" 1791453900; ccy_transcript_compacted_since "$2" 1791453990
ccy_transcript_took_input_since "$2" 1791453901; ccy_transcript_compacted_since "$2" 1791453991
ccy_transcript_dir cc "/p/my proj/v1.2" /h`, "bash", lib, f},
	})
	if err != nil {
		t.Fatalf("bash: %v\n%s", err, res.Stderr)
	}
	want := "9000\nyes\nyes\nno\nno\n/h/projects/-p-my-proj-v1-2\n"
	if string(res.Stdout) != want {
		t.Fatalf("bash said %q", res.Stdout)
	}
	if got, err := transcript.ContextTokens(f); err != nil || got != 9000 {
		t.Fatalf("got %d, %v", got, err)
	}
	for _, c := range []struct {
		fn    func(string, int64) (bool, error)
		since int64
		want  bool
	}{{transcript.TookInputSince, 1791453900, true}, {transcript.CompactedSince, 1791453990, true}, {transcript.TookInputSince, 1791453901, false}, {transcript.CompactedSince, 1791453991, false}} {
		if got, err := c.fn(f, c.since); err != nil || got != c.want {
			t.Fatalf("since %d: got %v, %v", c.since, got, err)
		}
	}
	if got, err := transcript.Dir("cc", "/p/my proj/v1.2", "/h"); err != nil || got != "/h/projects/-p-my-proj-v1-2" {
		t.Fatalf("Dir: got %q, %v", got, err)
	}
}
