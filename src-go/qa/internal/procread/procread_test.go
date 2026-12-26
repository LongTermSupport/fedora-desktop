package procread

import (
	"slices"
	"testing"
)

// reported are reads of a process's file whose status nothing takes, each on its last line.
var reported = map[string]string{
	"a plain read":                  `cat "/proc/$pid/stat"`,
	"a program in between":          "cat /proc/$pid/stat\necho done",
	"held in a variable":            "state=$(cat \"/proc/$pid/stat\")",
	"held by the shell itself":      `args=$(</proc/$pid/cmdline)`,
	"held by a declaration":         `f() { local state=$(cat "/proc/$pid/stat") || return 1; }`,
	"held, the last of two":         `a=$(cat "/proc/$pid/stat") b=$(date) || exit 1`,
	"in a word of a command":        `printf '%s\n' "$(cat "/proc/$pid/comm")" || exit 1`,
	"in a test":                     `if [[ $(cat "/proc/$pid/comm") == bash ]]; then echo yes; fi`,
	"in the words of a loop":        `for arg in $(cat /proc/$pid/cmdline); do echo "$arg"; done`,
	"by redirect":                   `read -r line < "/proc/$pid/stat"`,
	"by redirect to a loop":         `while read -r line; do echo "$line"; done < "/proc/$pid/status"`,
	"at the head of a pipe":         `cat "/proc/$pid/environ" | tr '\0' '\n' || exit 1`,
	"at the end of a pipe":          `echo x | grep -f - "/proc/$pid/environ"`,
	"in a process substitution":     `mapfile -t lines < <(cat "/proc/$pid/status") || exit 1`,
	"a link":                        `readlink "/proc/$pid/exe"`,
	"a listing":                     `ls "/proc/$pid/fd"`,
	"a pattern":                     `grep -l bash /proc/[0-9]*/comm`,
	"an address in braces":          `cat /proc/${pid}/stat`,
	"an address from a command":     `cat "/proc/$(pidof x)/stat"`,
	"an address in a variable":      "file=/proc/$pid/stat\ncat \"$file\"",
	"a folder in a variable":        "dir=/proc/$pid\ncat \"$dir/stat\"",
	"a loop over the folders":       "for dir in /proc/[0-9]*; do\ncat \"$dir/comm\"; done",
	"taken only by the next one":    "cat \"/proc/$pid/stat\" && echo there",
	"not the last of a condition":   `if cat "/proc/$pid/stat"; true; then echo there; fi`,
	"right of a test":               `[[ -n $pid ]] && cat "/proc/$pid/stat"`,
	"behind sudo":                   `sudo cat "/proc/$pid/environ"`,
	"in a group":                    `{ cat "/proc/$pid/stat"; }`,
	"a pipe with pipefail, not met": "set -o pipefail\ncat \"/proc/$pid/environ\" | sort",
	"a thread of its own":           `cat "/proc/self/task/$tid/stat"`,
}

// silent are shapes beside them with no finding.
var silent = map[string]string{
	"an answer after ||":            `cat "/proc/$pid/stat" || exit 1`,
	"a condition":                   `if cat "/proc/$pid/stat"; then echo there; fi`,
	"the last of a condition":       `if true; cat "/proc/$pid/stat"; then echo there; fi`,
	"an elif":                       `if false; then :; elif cat "/proc/$pid/stat"; then echo there; fi`,
	"a while":                       `while cat "/proc/$pid/stat"; do sleep 1; done`,
	"turned round":                  `! cat "/proc/$pid/stat"`,
	"held, then answered":           `state=$(cat "/proc/$pid/stat") || state=`,
	"held by the shell, answered":   `args=$(<"/proc/$pid/cmdline") || continue`,
	"held in a condition":           `if state=$(cat "/proc/$pid/stat"); then echo "$state"; fi`,
	"a chain with an answer":        `[[ -n $pid ]] && cat "/proc/$pid/stat" || exit 1`,
	"a chain before an answer":      `cat "/proc/$pid/stat" && echo there || exit 1`,
	"the status read next":          "cat \"/proc/$pid/stat\"\nrc=$?",
	"by redirect, answered":         `read -r line < "/proc/$pid/stat" || exit 1`,
	"a loop by redirect, answered":  `while read -r line; do :; done < "/proc/$pid/status" || exit 1`,
	"the end of a pipe, answered":   `echo x | grep -f - "/proc/$pid/environ" || exit 1`,
	"a pipe with pipefail":          "set -euo pipefail\ncat \"/proc/$pid/environ\" | sort || exit 1",
	"a group with an answer":        `{ cat "/proc/$pid/stat"; } || exit 1`,
	"the last of a function":        `state() { cat "/proc/$1/stat"; }`,
	"the shell's own":               `cat /proc/self/stat`,
	"the shell's own number":        `cat "/proc/$$/stat" "/proc/$BASHPID/stat"`,
	"the machine's":                 `cat /proc/meminfo; cat "/proc/sys/$name/x"`,
	"a folder's presence":           `[[ -d /proc/$pid ]]; test -e "/proc/$pid/exe"`,
	"a name that is only printed":   `echo "/proc/$pid/stat"`,
	"a name that is only held":      `file="/proc/$pid/stat"`,
	"a write":                       `echo 0 > "/proc/$pid/oom_score_adj"`,
	"a name that is only removed":   "for f in /proc/[0-9]*/fd/*; do echo \"$f\"; done\nfor f in /run/x/*; do rm -f \"$f\"; done",
	"another variable":              "file=/srv/x\ncat \"$file\"",
	"a folder that is only entered": `for dir in /proc/[0-9]*; do echo "$dir"; done`,
}

func TestReadsNobodyAnswersForAreReported(t *testing.T) {
	for name, text := range reported {
		t.Run(name, func(t *testing.T) {
			found, err := Findings(text)
			if err != nil || len(found) != 1 {
				t.Fatalf("found %v, %v; want one finding", found, err)
			}
		})
	}
}

func TestReadsWithAnAnswerAreNot(t *testing.T) {
	for name, text := range silent {
		t.Run(name, func(t *testing.T) {
			if found, err := Findings(text); err != nil || len(found) != 0 {
				t.Fatalf("found %v, %v; want none", found, err)
			}
		})
	}
}

func TestLinesAreInOrder(t *testing.T) {
	found, err := FindingsInTemplate("cat /proc/$b/stat\necho {{ x }}\ncat < /proc/$a/stat\n")
	if want := []int{1, 3}; err != nil || !slices.Equal(found, want) {
		t.Fatalf("lines %v, %v; want %v", found, err, want)
	}
}

func TestTextThatIsNoBashIsAnError(t *testing.T) {
	if _, err := Findings("if ("); err == nil {
		t.Fatal("no error for text that does not parse")
	}
}
