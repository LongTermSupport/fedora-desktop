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
	"a group, or stop":                 "{ a; " + saved + "; } || exit 1\nbash x",
	"a substitution strict by itself":  "out=$(set -e; " + saved + "; bash x)",
	"a group in the stopping function": "die() { { echo no; exit 1; }; }\n" + saved + "|| die\nbash x",
	"a subshell, or stop":              "(a; " + saved + ") || exit 1\nbash x",
	"strict, after a subshell":         "set -e\n(" + saved + ")\nbash x",
	"an assignment, or stop":           "code=$(" + saved + ") || exit 1\nbash x",
	"a quoted assignment, if not":      "if ! code=\"$(" + saved + ")\"; then exit 1; fi\nbash x",
	"strict, after an assignment":      "set -e\ncode=$(" + saved + ")\nbash x",
	"tried while it fails":             "while ! " + saved + "; do sleep 1; done\nbash x",
	"tried until it works":             "until " + saved + "; do sleep 1; done\nbash x",
	"an address by its option":         "set -e\ncurl --fail-with-body --retry 3 -o x --url " + url + "\nbash x",
	"two files, told of each":          "set -e\ncurl --fail -o x " + url + "-o y " + url + "\nbash x",
	"only read for its syntax":         "curl -o x " + url + "\nbash -n x",
	"strict outside a written command": "set -e\na > >(" + saved + "; bash x)",
	"a function's status, or stop":     "get() { a; " + saved + "; }\nget || exit 1\nbash x",
	"an address with a default in it":  "set -e\ncurl --fail-with-body -o x \"https://example.test/${v:-1}\"\nbash x",
	"a sum made of another file":       "set -e\ncurl -o x " + url + "\nsha256sum y\n" + summed + "\nbash x",
	"another shopt":                    "set -e\nshopt -s nullglob\n" + saved + "\nbash x",
	"strict, a subshell and then more": "set -e\n(" + saved + "; a)\nbash x",
	"strict, a subshell's group":       "set -e\n({ " + saved + "; a; })\nbash x",
	"strict no longer in a subshell":   "set -e\n(set +e; a)\n" + saved + "\nbash x",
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
	"two files, the last one's status": "set -e\ncurl --fail-with-body -o x " + url + "-o y " + url + "\nbash x",
	"two addresses by their option":    "set -e\n" + saved + "--url=" + url + "\nbash x",
	"strict in a subshell only":        "(set -e; " + saved + ")\nbash x",
	"strict in an assignment only":     "code=$(set -e; " + saved + ")\nbash x",
	// Sound, and reported all the same: the judge does not read which status an exit gives.
	"strict, a subshell's own exit":    "set -e\n(" + saved + "|| exit 1)\nbash x",
	"a stop in a subshell only":        "(" + saved + "|| exit 1)\nbash x",
	"a subshell in the background":     "set -e\n(" + saved + ") &\nbash x",
	"a subshell at a pipe's end":       "a | (" + saved + ") || exit 1\nbash x",
	"an assignment, and then more":     "code=$(" + saved + "; a) || exit 1\nbash x",
	"a local assignment":               "get() { local code=$(" + saved + ") || exit 1; bash x; }\nget",
	"an assignment of two":             "set -e\ncode=$(" + saved + ")$(a)\nbash x",
	"a quoted assignment of two":       "set -e\ncode=\"$(" + saved + ")$(a)\"\nbash x",
	"two assignments":                  "set -e\ncode=$(" + saved + ") other=$(a)\nbash x",
	"a word of a command":              "set -e\necho $(" + saved + ")\nbash x",
	"an assignment for a command":      "set -e\ncode=$(" + saved + ") a\nbash x",
	"an array's assignment":            "set -e\ncode=($(" + saved + "))\nbash x",
	"a here-string's text":             "set -e\nread -r code <<<$(" + saved + ")\nbash x",
	"a file a command reads":           "set -e\na <(" + saved + ")\nbash x",
	"a coprocess":                      "set -e\ncoproc " + saved + "\nbash x",
	"two addresses, one file":          "set -e\n" + saved + url + "\nbash x",
	"strict outside a substitution":    "set -e\nout=$(" + saved + "; bash x)",
	"a function in a substitution":     "set -e\nget() { " + saved + "; bash x; }\nout=$(get)",
	"two functions nobody calls here":  "get() { " + saved + "|| return 1; }\nrun() { bash x; }",
	"a return outside a function":      saved + "|| return 1\nbash x",
	"an exit in a subshell":            "die() { (exit 1); }\n" + saved + "|| die\nbash x",
	"a return before the exit":         "die() { return 0; exit 1; }\n" + saved + "|| die\nbash x",
	"a return that may come first":     "die() { a && return; exit 1; }\n" + saved + "|| die\nbash x",
	"an exit in the background":        "die() { exit 1 & }\n" + saved + "|| die\nbash x",
	"a group in the background":        saved + "|| { exit 1; } &\nbash x",
	"an exit in a group behind":        saved + "|| { exit 1 & }\nbash x",
	"another machine's exit":           "die() { ssh box exit; }\n" + saved + "|| die\nbash x",
	"an exit someone made":             "exit() { echo no; }\n" + saved + "|| exit 1\nbash x",
	"a stopping function made again":   "die() { exit 1; }\ndie() { echo no; }\n" + saved + "|| die\nbash x",
	"strict no longer, by shopt":       "set -e\nshopt -uo errexit\n" + saved + "\nbash x",
	"a sum of the file itself":         "set -e\ncurl -o x " + url + "\necho \"$(sha256sum x)\" | sha256sum -c -\nbash x",
	"a sum of the file, kept a while":  "set -e\ncurl -o x " + url + "\nsum=$(sha256sum x)\necho \"$sum x\" | sha256sum -c -\nbash x",
	"a group, and then nothing":        "{ " + saved + "; a; } || exit 1\nbash x",
	"tried a while, and then given up": "until " + saved + "; do a && break; done\nbash x",
	"run between two tries":            "until " + saved + "; do bash x; done",
	"tried until it fails":             "until ! " + saved + "; do a; done\nbash x",
	"a function's other status":        "get() { " + saved + "; a; }\nget || exit 1\nbash x",
	"a group whose list is passed by":  "set -e\n{ " + saved + "&& a; }\nbash x",
	"strict by its first line only":    "#!/bin/bash -e\n" + saved + "\nbash x",
	"tried while it works":             "while " + saved + "; do a; done\nbash x",
	"fetched in the background":        "set -e\n" + saved + "&\nwait\nbash x",
	"a group fetched behind":           "set -e\n{ " + saved + "; } &\nwait\nbash x",
	"one address that is several":      "set -e\ncurl --fail-with-body -o x https://example.test/{a,b}\nbash x",
	"one address that is a range":      "set -e\ncurl --fail-with-body -o x 'https://example.test/[1-3]'\nbash x",
	"a syntax check, and then run":     "curl -o x " + url + "\nbash -n x && bash x",
	"sourced by builtin":               "curl -o x " + url + "\nbuiltin source x",
	"a second operation from a file":   "set -e\n" + saved + "--next -K more\nbash x",
	"a group in a subshell, and more":  "({ " + saved + "; a; }) || exit 1\nbash x",
	"tried until another works":        "until " + saved + "; a; do b; done\nbash x",
	"tried until its group works":      "until { " + saved + "; a; }; do b; done\nbash x",
	"strict, a group turned round":     "set -e\n! { " + saved + "; a; }\nbash x",
	"strict, a function turned round":  "set -e\nget() { " + saved + "; a; }\n! get\nbash x",
	"strict, a subshell turned round":  "set -e\n! (" + saved + "; a)\nbash x",
	"strict, a subshell in a list":     "set -e\n(" + saved + "; a) || b\nbash x",
	"a list inside a strict subshell":  "set -e\n(" + saved + "&& a; b)\nbash x",
	"a function whose exit is made":    "exit() { echo no; }\ndie() { exit 1; }\n" + saved + "|| die\nbash x",
	"strict, a group in a substitute":  "set -e\nout=$({ " + saved + "; a; })\nbash x",
	"a subshell's other status":        "(" + saved + "; a) || exit 1\nbash x",
	"strict, a function as a test":     "set -e\nget() { " + saved + "; bash x; }\nif get; then a; fi",
	"strict, a function, or something": "set -e\nget() { " + saved + "; bash x; }\nget || a",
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
