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

const (
	// body saves a page and tells of the error by its exit status only.
	body = "curl -sS --fail-with-body -o page URL"
	// sum checks the page saved by the sum of an empty file.
	sum = "echo 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  page' | sha256sum -c -"
)

// errorPages answers 404 with a page that is a script, but for the one address that is there.
func errorPages(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/there" {
			return
		}
		w.WriteHeader(http.StatusNotFound)
		if _, err := w.Write([]byte("touch ran\n")); err != nil {
			t.Error(err)
		}
	}
}

// The hazard itself, with the real curl and bash: a server answers 404 with a page that is a
// script. The page must run exactly where the rule reports the command, so the rule and the
// behaviour it stands for cannot part.
func TestRealAnErrorPageRunsOnlyWhereTheRuleReports(t *testing.T) {
	server := httptest.NewServer(errorPages(t))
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

		"written by dd":              {"curl -sS URL | dd of=page status=none\nbash page", true},
		"written by a shell's text":  {"curl -sS URL | sh -c 'cat > page'\nbash page", true},
		"run by an earlier function": {"run() { bash page; }\ncurl -sS -o page URL\nrun", true},
		"moved elsewhere, run there": {"mkdir d\ncurl -sS -o page URL\nmv page d/page\nbash d/page", true},
		"option written over":        {"o=(-f)\no[0]=-sS\ncurl \"${o[@]}\" URL | bash", true},
		"another element written":    {"o=(-f)\no[1]=-sS\ncurl \"${o[@]}\" URL | bash", false},
		"another word in its place":  {"o=-f\ncurl ${o:+-sS} URL | bash", true},
		"option taken back":          {"curl -sS -f --no-fail URL | bash", true},
		"the second address without": {"curl -sS -f URL --next -sS URL | bash", true},
		"both addresses with it":     {"curl -sS -f URL --next -sS -f URL | bash", false},

		"with body, || exit":           {body + " || exit 1\nbash page", false},
		"with body, || say so":         {body + " || echo failed\nbash page", true},
		"with body, || say and exit":   {body + " || { echo failed; exit 1; }\nbash page", false},
		"with body, || a function":     {"die() { exit 1; }\n" + body + " || die\nbash page", false},
		"with body, || a weak one":     {"die() { echo no; }\n" + body + " || die\nbash page", true},
		"with body, && run":            {body + " && bash page", false},
		"with body, if":                {"if " + body + "; then bash page; fi", false},
		"with body, if not, exit":      {"if ! " + body + "; then exit 1; fi\nbash page", false},
		"with body, if not, say so":    {"if ! " + body + "; then echo no; fi\nbash page", true},
		"with body, strict":            {"set -e\n" + body + "\nbash page", false},
		"with body, strict, taken off": {"set -e\nset +e\n" + body + "\nbash page", true},
		"with body, strict, && more":   {"set -e\n" + body + " && echo got\nbash page", true},
		"with body, strict, list end":  {"set -e\ntrue && " + body + "\nbash page", false},
		"with body, strict, turned":    {"set -e\n! " + body + "\nbash page", true},
		"with body, strict, tried":     {"set -e\nget() { " + body + "; }\nget || echo no\nbash page", true},
		"with body, strict, called":    {"set -e\nget() { " + body + "; }\nget\nbash page", false},
		"with body, strict, a pipe":    {"set -e\ncurl -sS --fail-with-body URL | cat > page\nbash page", true},
		"with body, pipefail, strict":  {"set -euo pipefail\ncurl -sS --fail-with-body URL | cat > page\nbash page", false},
		"with body, pipefail alone":    {"set -o pipefail\ncurl -sS --fail-with-body URL | cat > page\nbash page", true},
		"with body, pipefail, inside":  {"set -euo pipefail\ncurl -sS --fail-with-body URL | { cat > page; bash page; }", true},
		"with body, a trap":            {"trap 'exit 1' ERR\n" + body + "\nbash page", false},
		"with body, a weak trap":       {"trap 'echo no' ERR\n" + body + "\nbash page", true},
		"with body, trap, function":    {"trap 'exit 1' ERR\nget() { " + body + "; true; }\nget\nbash page", true},
		"with body, trap handed on":    {"set -E\ntrap 'exit 1' ERR\nget() { " + body + "; true; }\nget\nbash page", false},
		"with body, trap, in shell":    {"trap 'exit 1' ERR\n(" + body + "; true)\nbash page", true},
		"with body, trap, its end":     {"trap 'exit 1' ERR\nget() { true; " + body + "; }\nget\nbash page", false},
		"with body, left the function": {"get() { " + body + " || return 1; }\nget\nbash page", true},
		"with body, its own subshell":  {"(" + body + " || exit 1)\nbash page", true},
		"with body, the loop's rest":   {"for a in 1; do " + body + " || continue; bash page; done", false},
		"with body, a second address":  {"set -e\n" + body + " -o other URL/there\nbash page", true},
		"with body, strict outside":    {"set -e\nout=$(" + body + "; bash page)", true},
		"with body, strict inside":     {"out=$(set -e; " + body + "; bash page)", false},
		"with body, strict, written":   {"set -e\necho a > >(" + body + "; bash page)\nwait $!", false},
		"with body, subshell, or stop": {"(" + body + ") || exit 1\nbash page", false},
		"with body, strict subshell":   {"(set -e; " + body + ")\nbash page", true},
		"with body, held, or stop":     {"code=$(" + body + ") || exit 1\nbash page", false},
		"with body, held, strict":      {"set -e\ncode=$(" + body + ")\nbash page", false},
		"with body, held with another": {"set -e\ncode=$(" + body + ")$(true)\nbash page", true},
		"with body, a command's word":  {"set -e\necho $(" + body + ")\nbash page", true},
		"with body, a coprocess":       {"set -e\ncoproc " + body + "\nwait $! || true\nbash page", true},
		"with body, || return":         {body + " || return 1\nbash page", true},
		"with body, || a subshell":     {"die() { (exit 1); }\n" + body + " || die\nbash page", true},
		"with body, || a return":       {"die() { return 0; exit 1; }\n" + body + " || die\nbash page", true},
		"with body, || an own exit":    {"exit() { echo no; }\n" + body + " || exit 1\nbash page", true},
		"with body, strict, shopt":     {"set -e\nshopt -uo errexit\n" + body + "\nbash page", true},
		"with body, a group, or stop":  {"{ true; " + body + "; } || exit 1\nbash page", false},
		"with body, called, or stop":   {"get() { " + body + "; }\nget || exit 1\nbash page", false},
		"with body, called, another's": {"get() { " + body + "; true; }\nget || exit 1\nbash page", true},
		"with body, given up":          {"until " + body + "; do break; done\nbash page", true},
		"with body, sourced":           {body + "\nbuiltin source ./page", true},
		"only read for its syntax":     {"curl -sS -o page URL\nbash -n page", false},
		"summed by itself":             {"set -e\ncurl -sS -o page URL\necho \"$(sha256sum page)\" | sha256sum -c -\nbash page", true},

		"a text, no option":             {"bash -c 'curl -sS URL | bash'", true},
		"a text, --fail":                {"bash -c 'curl -fsS URL | bash'", false},
		"a text in a text":              {`bash -c "bash -c \"curl -sS URL | bash\""`, true},
		"a text's own variable":         {`bash -c "u=URL; curl -sS \$u | bash"`, true},
		"a text that is printed":        {`bash -c "echo \"curl -sS URL | bash\""`, false},
		"a text, a continued line":      {"bash -c \"curl -sS URL \\\n | bash\"", true},
		"a text saves, the script runs": {"bash -c 'curl -sS -o page URL'\nbash page", true},
		"a text prints to a shell":      {"bash -c 'curl -sS URL' | bash", true},
		"a text, a quote kept":          {`bash -c "echo \'; curl -sS URL | bash; echo \'"`, true},
		"a text, strict outside":        {"set -e\nbash -c 'curl -sS --fail-with-body -o page URL; bash page'", true},
		"evaluated, in words":           {"eval curl -sS URL '|' bash", true},
		"a here-document":               {"bash <<END\na=\\$(curl -sS URL | bash)\nEND", true},
		"a here-document, quoted":       {"bash <<'END'\necho \"\\$(curl -sS URL | bash)\"\nEND", false},
		"a here-document, expanded":     {"bash <<END\necho '$(curl -sS URL | bash)'\nEND", true},
		"a here-string of commands":     {"bash <<<'curl -sS URL | bash'", true},

		"summed, && run":       {"curl -sS -o page URL\n" + sum + " && bash page", false},
		"summed, strict":       {"set -e\ncurl -sS -o page URL\n" + sum + "\nbash page", false},
		"summed, passed over":  {"curl -sS -o page URL\n" + sum + "\nbash page", true},
		"summed, another file": {"set -e\ntouch other\ncurl -sS -o page URL\n" + strings.ReplaceAll(sum, "page", "other") + "\nbash page", true},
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
