package fetchfail_test

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/fetchfail"
)

// saved is a download curl tells the failure of by its exit status only.
const saved = "curl --fail-with-body -o x " + url

// summed is a check of the file saved, by a sum that names it.
const summed = "echo \"abc  x\" | sha256sum -c -"

// kept are scripts in which a failed download, or a file with another sum, is never run.
var kept = map[string]string{
	"a function that ends the script":  "die() { echo \"$1\" >&2; exit 1; }\n" + saved + "|| die failed\nbash x",
	"the same function":                "get() { " + saved + "|| return 1; bash x; }\nget",
	"the rest of a loop":               "for a in $b; do " + saved + "|| continue; bash x; done",
	"the loop's end":                   "while a; do " + saved + "|| break; bash x; done",
	"an else that leaves":              "if " + saved + "; then :; else exit 1; fi\nbash x",
	"the other branch":                 "if ! " + saved + "; then echo failed; else bash x; fi",
	"a list, and then run":             saved + "&& echo got && bash x",
	"a list, or stop":                  saved + "&& echo got || exit 1\nbash x",
	"a strict script's list, its end":  "set -e\na && " + saved + "\nbash x",
	"a strict script's long option":    "set -o errexit\n" + saved + "\nbash x",
	"a strict script's branch":         "set -e\nif a; then " + saved + "; fi\nbash x",
	"a strict script's function":       "set -e\nget() { " + saved + "; }\nget\nbash x",
	"the function that runs it":        "run() { bash x; }\n" + saved + "|| exit 1\nrun",
	"moved into place":                 "set -e\n" + saved + "\nmv x \"$HOME/x\"",
	"in the same subshell":             "(set -e; " + saved + "; bash x)",
	"a sum, and a function that stops": "die() { exit 1; }\ncurl -o x " + url + "\n" + summed + "|| die\nbash x",
	"a sum of a file in its folder":    "set -e\ncurl -o x " + url + "\necho 'abc *./x' | shasum -a 256 -c\nbash x",
	"a sum in a here-document":         "set -e\ncurl -o x " + url + "\nsha256sum -c <<END\nabc  x\nEND\nbash x",
	"a sum in a condition":             "curl -o x " + url + "\nif ! " + summed + "; then exit 1; fi\nbash x",
}

// passed are scripts beside them that go on after the failure.
var passed = map[string]string{
	"a function that only says it":     "die() { echo \"$1\" >&2; }\n" + saved + "|| die failed\nbash x",
	"a function nobody made":           saved + "|| die failed\nbash x",
	"a function left, the caller not":  "get() { " + saved + "|| return 1; }\nget\nbash x",
	"a loop left, the script not":      "for a in $b; do " + saved + "|| continue; done\nbash x",
	"run in the list's other half":     saved + "|| bash x",
	"a list with nothing after it":     "set -e\n" + saved + "&& echo got\nbash x",
	"a strict script's condition":      "set -e\nif " + saved + "; then echo got; fi\nbash x",
	"a strict script's loop condition": "set -e\nwhile " + saved + "; do break; done\nbash x",
	"a strict script's group":          "set -e\n{ " + saved + "; } || echo failed\nbash x",
	"a strict script's tried function": "set -e\nget() { " + saved + "; }\nget || echo failed\nbash x",
	"a strict script's other status":   "set -e\n! " + saved + "\nbash x",
	"a subshell of its own":            "(" + saved + "|| exit 1)\nbash x",
	"in the background":                "set -e\n" + saved + "&\nbash x",
	"strict too late":                  saved + "\nset -e\nbash x",
	"strict in a branch":               "if a; then set -e; fi\n" + saved + "\nbash x",
	"another option of the shell":      "set -o pipefail\n" + saved + "\nbash x",
	"a word after the options":         "set -- -e\n" + saved + "\nbash x",
	"down a pipe into the file":        "set -e\ncurl --fail-with-body " + url + "| gunzip > x\nbash x",
	"a second address":                 "set -e\n" + saved + "--next -o y " + url + "\nbash y",
	"the option taken back":            "set -e\n" + saved + "--no-fail\nbash x",
	"a sum before the download":        "set -e\n" + summed + "\ncurl -o x " + url + "\nbash x",
	"a sum that is only made":          "set -e\ncurl -o x " + url + "\nsha256sum x\nbash x",
	"a condition that says nothing":    "if ! " + saved + "; then echo failed; fi\nbash x",
	"another command's condition":      "if " + saved + "; a; then bash x; fi",
	"run once more after it":           "run() { bash x; }\nif " + saved + "; then run; fi\nrun",
	"run before the script stops":      saved + "|| { bash x; exit 1; }",
	"another function ends the script": "die() { exit 1; }\nsay() { echo no; }\n" + saved + "|| say\nbash x",
	"a function that may end it":       "die() { if a; then exit 1; fi; }\n" + saved + "|| die\nbash x",
	"strict in a subshell":             "(set -e)\n" + saved + "\nbash x",
	"strict no longer, long option":    "set -e\nset +o errexit\n" + saved + "\nbash x",
	"its name counted in a text":       "set -e\ncurl -o x " + url + "\necho \"abc  x\" | grep -c x\nbash x",
	"sums of the sums":                 "set -e\ncurl -o x " + url + "\necho \"abc  x\" | sha256sum\nbash x",
	"straight to a command path":       "set -e\ncurl --fail-with-body -o /usr/local/bin/x " + url,
}

func TestAFailureThatKeepsTheFileFromBeingRun(t *testing.T) {
	t.Parallel()
	for want, cases := range map[int]map[string]string{1: passed, 0: kept} {
		for name, text := range cases {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				found, err := fetchfail.Findings(text)
				if err != nil {
					t.Fatal(err)
				}
				if len(found) != want {
					t.Errorf("got %v, want %d finding(s) in:\n%s", found, want, text)
				}
			})
		}
	}
}
