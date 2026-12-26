package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/fetchfail"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// The hazard itself, with the real curl and bash: a server answers 404 with a page that is a
// script. The page must run exactly where the rule reports the command, so the rule and the
// behaviour it stands for cannot part.
func TestRealAnErrorPageRunsOnlyWhereTheRuleReports(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		if _, err := w.Write([]byte("touch ran\n")); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	for name, c := range map[string]struct {
		script string
		runs   bool
	}{
		"piped, no option":       {"curl -sS URL | bash", true},
		"piped, --fail":          {"curl -fsS URL | bash", false},
		"piped, with body":       {"curl -sS --fail-with-body URL | bash", true},
		"substituted, no option": {"bash <(curl -sS URL)", true},
		"substituted, --fail":    {"bash <(curl -fsS URL)", false},
		"here-string, no option": {`bash <<<"$(curl -sS URL)"`, true},
		"saved, no option":       {"set -e\ncurl -sS -o page URL\nbash page", true},
		"saved, --fail":          {"set -e\ncurl -fsS -o page URL\nbash page", false},
		"saved, with body":       {"curl -sS --fail-with-body -o page URL\nbash page", true},
		"saved, then printed":    {"curl -sS -o page URL\ncat page | bash", true},
		"through a filter":       {"curl -sS URL | grep -v '^#' | bash", true},
		"held, with body":        {"text=$(curl -sS --fail-with-body URL)\nbash -c \"$text\"", true},
	} {
		t.Run(name, func(t *testing.T) {
			script := strings.ReplaceAll(c.script, "URL", server.URL)
			dir := t.TempDir()
			env := []string{"no_proxy=*", "CURL_HOME=" + dir}
			res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"bash", "-c", script}, Dir: dir, Env: env})
			if err != nil || res.CutShort() != nil {
				t.Fatalf("%v %+v", err, res)
			}
			_, err = os.Stat(filepath.Join(dir, "ran"))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
			if ran := err == nil; ran != c.runs {
				t.Errorf("the page ran: %v, want %v (stderr %s)", ran, c.runs, res.Stderr)
			}
			found, err := fetchfail.Findings(script)
			if err != nil {
				t.Fatal(err)
			}
			if (len(found) > 0) != c.runs {
				t.Errorf("the rule reports %v, and the page ran: %v", found, c.runs)
			}
		})
	}
}
