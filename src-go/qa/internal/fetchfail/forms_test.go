package fetchfail_test

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/fetchfail"
)

const get = "curl -sSL " + url

// moreReported are further spellings of a use, by what they add to a plain pipe or file.
var moreReported = map[string]string{
	// --fail-with-body writes the error page and tells only the exit status, which these lose.
	"with body, piped":                `curl --fail-with-body ` + url + `| sh`,
	"with body, unpacked":             `curl -L --fail-with-body ` + url + `| tar xz`,
	"with body, substituted":          `bash <(curl --fail-with-body ` + url + `)`,
	"with body, as a text":            `sh -c "$(curl --fail-with-body ` + url + `)"`,
	"with body, to a command path":    `curl --fail-with-body -o /usr/local/bin/x ` + url,
	"read from a substitution":        `bash < <(` + get + `)`,
	"unpacked from a substitution":    `tar xz < <(` + get + `)`,
	"substitution through a filter":   `gunzip < <(` + get + `) | bash`,
	"read from a here-string":         `bash <<<"$(` + get + `)"`,
	"read from a here-document":       "bash <<END\n$(" + get + ")\nEND",
	"held, then a here-document":      "text=$(" + get + ")\nbash <<END\n$text\nEND",
	"printed to a shell":              `echo "$(` + get + `)" | bash`,
	"text of a login shell":           `bash -lc "$(` + get + `)"`,
	"text with other options":         `bash -ec "$(` + get + `)"`,
	"text after an option's word":     `bash -o pipefail -c "$(` + get + `)"`,
	"text of php":                     `php -r "$(` + get + `)"`,
	"text of node":                    `node -p "$(` + get + `)"`,
	"text of a versioned interpreter": `python3.12 -c "$(` + get + `)"`,
	"shell in a subshell":             get + `| (cd /opt && tar xz)`,
	"shell in a group":                get + `| { cd /opt; bash; }`,
	"filter in a subshell":            get + `| (cd /opt && gunzip | tar x)`,
	"key put in place":                get + `| sudo gpg --dearmor -o /usr/share/keyrings/x.gpg`,
	"key put in place, long option":   get + `| gpg --dearmor --output=/etc/apt/keyrings/x.gpg`,
	"key imported":                    get + `| gpg --import`,
	"filter's own output, then run":   get + `| zstd -d -o x.sh` + "\nbash x.sh",
	"stdin sourced by its path":       get + `| source /dev/stdin`,
	"stdin run by its path":           get + `| bash /dev/stdin --yes`,
	"stdin installed by its path":     get + `| sudo install -m 0755 /dev/stdin "$HOME/x"`,
	"shell with an option's word":     get + `| bash -euo pipefail`,
	"interpreter, an option's word":   get + `| python3 -W ignore`,
	"sudo with joined options":        get + `| sudo -iu user bash`,
	"sudo with a long option":         get + `| sudo --user user bash`,
	"root's own shell":                get + `| sudo -i`,
	"under doas":                      get + `| doas -u user sh`,
	"under chroot":                    get + `| chroot /mnt bash`,
	"on another host":                 get + `| ssh -p 22 host bash`,
	"on another host, quoted":         get + `| ssh host 'sudo bash -s'`,
	"in a container":                  get + `| podman exec -i -u root box bash`,
	"file as a shell's input":         "curl -sL -o x " + url + "\nbash < x",
	"file as an unpacker's input":     "curl -sL -o x " + url + "\ntar xz < x",
	"file named with its folder":      "curl -sL -o x " + url + "\nbash ./x",
	"address held in a variable":      "address=https://example.test/a/x.sh\ncurl -LO \"$address\"\nbash x.sh",
	"name cut from the address":       "curl -LO \"$1\"\ntar xf \"${1##*/}\"",
	"name taken by basename":          "curl -LO \"$address\"\nbash \"$(basename \"$address\")\"",
	"remote name in a folder":         "curl -L --output-dir /opt/x -O https://example.test/a/x.sh",
	"command path in a variable":      "to=/usr/local/bin/x\ncurl -L -o \"$to\" " + url,
	"options in a variable":           "opts=-sSL\ncurl $opts " + url + "| bash",
	"variable set two ways":           "opts=-fsSL\nopts=-sSL\ncurl $opts " + url + "| bash",
	"flag as an option's value":       `curl -sSL -H -f ` + url + `| bash`,
	"joined file name":                "curl -sLox.sh " + url + "\nbash x.sh",
	"long output option":              "curl -sL --output x.sh " + url + "\nbash x.sh",
	"long remote name":                "curl -sL --remote-name https://example.test/a/x.sh\nbash x.sh",
	"behind a file, by cat":           get + `| cat header - | bash`,
	"a file of the substitution":      `cat <(` + get + `) | bash`,
	"shell in a substitution":         get + `| { said=$(bash); }`,
	"env with a variable":             get + `| env HOME=/tmp bash`,
	"text's option with a word":       `bash -co pipefail "$(` + get + `)"`,
	"with body, saved":                "curl --fail-with-body -o x " + url + "\nbash x",
	"with body, held":                 "text=$(curl --fail-with-body " + url + ")\nbash -c \"$text\"",
	"with body after the option":      `curl -f --fail-with-body ` + url + `| bash`,
	"through a filter of lines":       get + `| grep -v '^#' | bash`,
	"through awk":                     get + `| awk 'NR > 1' | sudo sh`,
	"through a filter, held":          "text=$(" + get + "| tail -n +2)\neval \"$text\"",
	"file, printed to a shell":        "curl -sL -o x " + url + "\ncat x | bash",
	"file, as a filter's input":       "curl -sL -o x " + url + "\ntail -n +2 < x | bash",
	"file, as a shell's text":         "curl -sL -o x " + url + "\nbash -c \"$(cat x)\"",
	"file, filtered into another":     "curl -sL -o x " + url + "\ngunzip -c x > y\nbash y",
	"key file put in place":           "curl -sL -o k " + url + "\ngpg --dearmor -o /usr/share/keyrings/x.gpg k",
	"key file imported":               "curl -sL -o k " + url + "\ngpg --batch --import k",
	"another user's shell":            get + `| su - user`,
	"another user's shell by name":    get + `| su - user -c bash`,
	"another user's joined option":    get + `| su user --command=bash`,
	"root's shell by su":              get + `| sudo su`,
	"another user's text":             `su user -c "$(` + get + `)"`,
	"another user's sudo":             get + `| su user -c 'sudo bash -s'`,
	"a user's shell by runuser":       get + `| runuser - user -c bash`,
	"a user's command by runuser":     get + `| runuser -u user -- bash`,
	"packages from stdin":             get + `| rpm -i -`,
	"requirements from stdin":         get + `| pip install -r /dev/stdin`,
	"flag set after a test":           "[[ $a ]] && opts=-f\ncurl $opts " + url + "| bash",
	"flag set in a branch":            "if a; then opts=-f; fi\ncurl $opts " + url + "| bash",
	"flag set in the other branch":    "if a; then opts=-f; else curl $opts " + url + "| bash; fi",
	"flag set in a case":              "case $a in x) opts=-f ;; esac\ncurl $opts " + url + "| bash",
	"flag set in a loop":              "for a in $b; do opts=-f; done\ncurl $opts " + url + "| bash",
	"flag set in a while loop":        "while a; do opts=-f; done\ncurl $opts " + url + "| bash",
	"flag added in a branch":          "opts=(-sS)\nif a; then opts+=(-f); fi\ncurl \"${opts[@]}\" " + url + "| bash",
}

// moreSilent are shapes beside them with no finding.
var moreSilent = map[string]string{
	"flag set and used in a branch": "if a; then opts=-f; curl $opts " + url + "| bash; fi",
	"flag set before a test":        "opts=-f && curl $opts " + url + "| bash",
	"flag set in a function":        "get() { local opts=-f; curl $opts " + url + "| bash; }",
	"lines of an answer":            get + `| grep -c x`,
	"a field of an answer":          "tag=$(" + get + "| grep tag | cut -d: -f2)\necho \"$tag\"",
	"a file shown":                  "curl -sL -o x " + url + "\ncat x",
	"a file written over by one":    "curl -sL -o x " + url + "\ngzip -dc -o x y | bash",
	"a file and itself":             "curl -sL -o x " + url + "\ncat x > y\ncat y > x",
	"a key file shown":              "curl -sL -o k " + url + "\ngpg --show-keys k",
	"another user's program":        get + `| su user -c 'jq .'`,
	"another user's joined program": get + `| su user --command='jq .'`,
	"a user's program by runuser":   get + `| runuser -u user -- jq .`,
	"packages by name in a group":   get + `| { read -r v; apt-get update; }`,
	"with body and the option":      `curl --fail-with-body -f ` + url + `| bash`,
	"flag in a variable":            "opts=-fsSL\ncurl $opts " + url + "| bash",
	"flag in a braced variable":     "opts='-sS --fail'\ncurl ${opts} " + url + "| bash",
	"answer read from a file":       `jq . < <(` + get + `)`,
	"another descriptor":            `bash report.sh 3< <(` + get + `)`,
	"a script given an answer":      `bash report.sh <<<"$(` + get + `)"`,
	"an answer printed":             `echo "$(` + get + `)"`,
	"a group that reads":            get + `| { read -r line; echo "$line"; }`,
	"another pipe in the group":     get + `| { jq .; cat y | bash; }`,
	"another command's text":        get + `| { jq .; echo "$(cat y | bash)"; }`,
	"a named script under sudo":     get + `| sudo -u user bash parse.sh`,
	"a program on another host":     get + `| ssh host jq .`,
	"a key only shown":              get + `| gpg --show-keys`,
	"a module":                      get + `| python3 -m json.tool`,
	"an interpreter's filter":       get + `| perl -ne 'print'`,
	"another file as its input":     "curl -sL -o x " + url + "\nbash < y",
	"an answer as a script's input": "curl -sL -o x " + url + "\nbash y < x",
	"another address's name":        "curl -LO \"$address\"\nbash \"${other##*/}\"",
	"a variable elsewhere":          "to=/srv/x\ncurl -L -o \"$to\" " + url,
	"a shell on another descriptor": `bash 3< <(` + get + `)`,
	"a shell given another file":    get + `| { jq .; bash < y; }`,
	"a shell given another text":    get + `| { jq .; bash <<<"echo done"; }`,
	"a shell given another output":  get + `| { jq .; bash < <(cat y); }`,
	"a group given another file":    get + `| { jq .; { read -r a; bash; } < y; }`,
	"a pipe to one with a file":     get + `| bash < y`,
	"an answer as an argument":      `bash -c 'jq . <<<"$1"' _ "$(` + get + `)"`,
	"a container's secret":          get + `| podman secret create sh -`,
	"a function only made there":    get + `| { run() { bash; }; jq .; }`,
}

func TestMoreForms(t *testing.T) {
	t.Parallel()
	for want, cases := range map[int]map[string]string{1: moreReported, 0: moreSilent} {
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
