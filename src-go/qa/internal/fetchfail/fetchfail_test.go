package fetchfail_test

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/fetchfail"
)

const url = "https://example.test/x "

// reported are scripts whose first curl is a finding.
var reported = map[string]string{
	"pipe to a shell":              `curl -sSL ` + url + `| bash`,
	"pipe to a shell with options": `curl -sSL ` + url + `| bash -s -- --yes`,
	"pipe to a shell under sudo":   `curl -sSL ` + url + `| sudo -u root bash`,
	"pipe with stderr":             `curl -sSL ` + url + `|& sh`,
	"a Dockerfile's step":          "RUN curl " + url + "-o a.zip && \\\n    unzip a.zip",
	"a Dockerfile's step, mounts":  "RUN --mount=type=cache,target=/x curl -sL " + url + "| tar xz",
	"pipe to python":               `curl -sSL ` + url + `| python3 -`,
	"pipe to tar":                  `curl -L ` + url + `| tar xz -C /opt`,
	"through a filter":             `curl -L ` + url + `| gunzip | tar x`,
	"in a group":                   `{ curl -L ` + url + `; } | bash`,
	"after a test":                 `test -n "$a" && curl -L ` + url + `| bash`,
	"process substitution":         `bash <(curl -s ` + url + `)`,
	"sourced substitution":         `. <(curl -s ` + url + `)`,
	"command substitution":         `sh -c "$(curl -sS ` + url + `)"`,
	"evaluated":                    `eval "$(curl -sS ` + url + `)"`,
	"held in a variable":           "text=$(curl -sS " + url + ")\nbash -c \"$text\"",
	"held, then read by a shell":   "text=$(curl -sS " + url + ")\nbash <<<\"${text}\"",
	"held, then printed to one":    "text=$(curl -sS " + url + ")\nprintf '%s' \"$text\" | bash",
	"file, then run by a shell":    "curl -sSo \"$tmp\" " + url + "\nbash \"${tmp}\"",
	"file, then sourced":           "curl --output=x.sh " + url + "\nsource x.sh",
	"file, then a command":         "curl -L -o ./x " + url + "\nchmod +x ./x",
	"file, run by its own name":    "curl -L -o ./x " + url + "\n./x --version",
	"file, then installed":         "curl -L -o \"$tmp\" " + url + "\nsudo install -m 0755 \"$tmp\" /usr/local/bin/x",
	"file, then moved into place":  "curl -L -o \"$tmp\" " + url + "\nmv \"$tmp\" \"$HOME/x\"",
	"file, then unpacked":          "curl -LO https://example.test/a/x.tar.gz\ntar -xf x.tar.gz",
	"redirected, then run":         "curl -s " + url + "> x.sh\nbash x.sh",
	"tee, then run":                "curl -s " + url + "| tee x.sh > /dev/null\nbash x.sh",
	"straight into a command path": `sudo curl -L -o /usr/local/bin/x ` + url,
	"continued line":               "curl -sSL \\\n  " + url + "\\\n  | bash",
	"options that look like fail":  `curl -sS --fail-early -o- ` + url + `| bash`,
	"a value that holds an f":      `curl -sSHf ` + url + `| bash`,
	"options in an array":          "opts=(-sS -L)\ncurl \"${opts[@]}\" " + url + "| bash",
	"options nobody here can read": `curl "${opts[@]}" ` + url + `| bash`,
	"options the caller gives":     `curl "$@" ` + url + `| bash`,
	"name behind a backslash":      `\curl -sL ` + url + `| bash`,
	"file, run from its folder":    "curl -L -o x " + url + "\n./x",
	"filtered into a file":         "curl -L " + url + "| gunzip > x\nbash x",
	"pipe to a shell with a word":  `curl -sSL ` + url + `| bash -s stable`,
	"text of another interpreter":  `python3 -c "$(curl -sS ` + url + `)"`,
	"text given with -e":           `perl -e "$(curl -sS ` + url + `)"`,
	"under timeout":                `timeout -k 5 30 curl -sSL ` + url + `| bash`,
	"full path":                    `/usr/bin/curl -sSL ` + url + `| bash`,
	"in a function":                "get() {\n  curl -so \"$1\" " + url + "\n  bash \"$1\"\n}",
}

// silent are scripts with no finding.
var silent = map[string]string{
	"short flag":                    `curl -fsSL ` + url + `| bash`,
	"short flag last":               `curl -sSLf ` + url + `| bash`,
	"flag before an output":         "curl -sfo x " + url + "\nbash x",
	"long flag":                     `curl --fail -L ` + url + `| bash`,
	"with body":                     `curl --fail-with-body -L ` + url + `| bash`,
	"flag in an array":              "opts=(-sS --fail)\ncurl \"${opts[@]}\" " + url + "| bash",
	"answer parsed":                 `curl -s ` + url + `| jq -r .tag_name`,
	"answer read by a program":      `curl -s ` + url + `| python3 -c 'import json'`,
	"answer read by a script":       `curl -s ` + url + `| python3 parse.py`,
	"answer held":                   "text=$(curl -s " + url + ")\necho \"$text\"",
	"answer handed to a script":     `bash report.sh "$(curl -s ` + url + `)"`,
	"probe":                         `curl -s -o /dev/null -w '%{http_code}' ` + url,
	"file only read":                "curl -s -o x.json " + url + "\njq . x.json",
	"file written over":             "curl -s -o x.json " + url + "\ncp other x.json",
	"another file is run":           "curl -s -o x.json " + url + "\nbash y.sh",
	"another function's parameter":  "get() { curl -so \"$1\" " + url + "; }\nrun() { bash \"$1\"; }",
	"printed text":                  `echo "curl -sSL https://example.test/x | bash"`,
	"a comment":                     `# curl -sSL https://example.test/x | bash`,
	"flag beside unread options":    `curl -f "${opts[@]}" ` + url + `| bash`,
	"flag in a joined array":        "opts=(-f)\ncurl ${opts[*]} " + url + `| bash`,
	"flag in a defaulted array":     "opts=(-f)\ncurl \"${opts[@]:-}\" " + url + `| bash`,
	"another program with the name": `echo curl ` + url + `| bash`,
	"only its messages are kept":    "curl -s " + url + "2> x.log\nbash x.log",
	"a field of an answer is run":   `curl -s ` + url + `| jq -r .command | bash`,
	"a count of its lines":          `grep -c "$(curl -s ` + url + `)" list`,
	"a longer variable's name":      "text=$(curl -s " + url + ")\nbash -c \"$textual\"",
	"variable run before":           "bash -c \"$text\"\ntext=$(curl -s " + url + ")",
	"a sourced file's own words":    `source lib.bash <(curl -s ` + url + `)`,
	"a script's own words":          `bash report.sh <(curl -s ` + url + `)`,
	"thrown away":                   "curl -s -o /dev/null " + url + "\ncp /dev/null x.log",
	"file run before":               "bash x.sh\ncurl -s -o x.sh " + url,
}

func TestFindings(t *testing.T) {
	t.Parallel()
	for want, cases := range map[int]map[string]string{1: reported, 0: silent} {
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

func TestAFindingNamesTheLineAndTheUse(t *testing.T) {
	t.Parallel()
	found, err := fetchfail.Findings("a=1\ncurl -L -o x " + url + "\necho got\nbash x y\n")
	if err != nil {
		t.Fatal(err)
	}
	want := fetchfail.Finding{Line: 2, Use: "bash x"}
	if len(found) != 1 || found[0] != want {
		t.Errorf("got %v, want %v", found, want)
	}
}

func TestATemplateIsReadWithItsMarks(t *testing.T) {
	t.Parallel()
	found, err := fetchfail.FindingsInTemplate("curl -sSL https://example.test/{{ version }}/x | bash\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Errorf("got %v, want one finding", found)
	}
}

func TestTextThatDoesNotParseIsAnError(t *testing.T) {
	t.Parallel()
	if found, err := fetchfail.Findings("if true; then"); err == nil {
		t.Errorf("got %v and no error", found)
	}
}
