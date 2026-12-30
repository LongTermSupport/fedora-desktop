package fetchfail_test

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/fetchfail"
)

const piped = `curl -sSL https://example.test/x | bash`

// inText are scripts that hand a shell a text with a download in it, by the lines of the findings.
var inText = map[string]struct {
	text string
	want []int
}{
	"a shell's text":                    {`bash -c '` + piped + `'`, []int{1}},
	"under sudo":                        {`sudo -u root sh -c "` + piped + `"`, []int{1}},
	"in a container":                    {`podman exec -it box sh -c '` + piped + `'`, []int{1}},
	"on another host":                   {`ssh host '` + piped + `'`, []int{1}},
	"on another host, by its shell":     {`ssh host "bash -c '` + piped + `'"`, []int{1}},
	"on another host, to a file":        {`ssh host 'curl -sL https://example.test/x > /usr/local/bin/x'`, []int{1}},
	"another user's text":               {`su user -c '` + piped + `'`, []int{1}},
	"another user's joined text":        {`su user --command='` + piped + `'`, []int{1}},
	"evaluated":                         {`eval '` + piped + `'`, []int{1}},
	"in a Dockerfile's step":            {`RUN sh -c '` + piped + `'`, []int{1}},
	"a text inside a text":              {`bash -c "sudo sh -c '` + piped + `'"`, []int{1}},
	"escaped in a text":                 {`bash -c "sh -c \"` + piped + `\""`, []int{1}},
	"a variable of its own":             {`bash -c "u=x; curl -sL \$u | sh"`, []int{1}},
	"a text in pieces":                  {`bash -c 'curl -sL '"$address"' | sh'`, []int{1}},
	"its later lines":                   {"a\nbash -c '\nb\n" + piped + "\n" + piped + "\n'", []int{4, 5}},
	"a continued line":                  {"bash -c \"curl -sL x \\\n  | sh; a\n" + piped + "\"", []int{1, 3}},
	"a line continued out of quotes":    {"eval curl\\ -sL\\ x\\ \\\n\\|\\ sh", []int{1}},
	"through filters out and in a text": {`curl -sL x | cat | cat | bash -c 'cat | cat | cat | cat | sh'`, []int{1}},
	"saved in the text, run outside":    {"bash -c 'curl -sLo x https://example.test/x'\nbash x", []int{1}},
	"saved and run in the text":         {`bash -c 'curl -sLo x https://example.test/x; bash x'`, []int{1}},
	"printed by the text to a shell":    {`bash -c 'curl -sL https://example.test/x' | sh`, []int{1}},
	"the text's output in a substitute": {`eval "$(bash -c 'curl -sL https://example.test/x')"`, []int{1}},
	"a here-document":                   {"bash <<'END'\na\n" + piped + "\nEND", []int{3}},
	"a here-document on another host":   {"ssh host <<END\n" + piped + "\nEND", []int{2}},
	"a here-document's own variable":    {"sudo bash -s <<END\ncurl -sL \\$u | sh\nEND", []int{2}},
	"a here-string":                     {`bash <<<'` + piped + `'`, []int{1}},
	"a filter in a text, then a shell":  {`curl -sL https://example.test/x | sh -c 'gunzip' | bash`, []int{1}},
	"put in place on another host":      {`curl -sL https://example.test/x | ssh host 'cat > /usr/local/bin/x'`, []int{1}},
	"only once, by its substitution":    {`bash -c "a=$(` + piped + `)"`, []int{1}},
	"stops after it, by the outer":      {"bash -c 'curl --fail-with-body -o x https://example.test/x'\nbash x", []int{1}},
	"a here-document's substitution":    {"bash <<END\na=\\$(" + piped + ")\nEND", []int{2}},
	"a here-document's continued line":  {"bash <<END\ncurl -sL x \\\n | sh; a\n" + piped + "\nEND", []int{2, 4}},
	"evaluated, in words":               {`eval curl -sL https://example.test/x '|' sh`, []int{1}},
	"a quote behind a backslash":        {`bash -c "echo \'; ` + piped + `; echo \'"`, []int{1}},
	"a list on another host":            {`ssh host 'curl -sLo x https://example.test/x; bash x'`, []int{1}},
	"two lines on another host":         {"ssh host 'curl -sLo x https://example.test/x\nbash x'", []int{1}},
	"two lines of another user":         {"su user -c 'curl -sLo x https://example.test/x\nbash x'", []int{1}},

	"the option in the text":           {`sudo bash -c 'curl -fsSL https://example.test/x | sh'`, nil},
	"the option, on another host":      {`ssh host 'curl -fsSL https://example.test/x | sh'`, nil},
	"an answer read in a text":         {`bash -c 'curl -s https://example.test/x | jq .'`, nil},
	"an answer on another host":        {`ssh host 'curl -s https://example.test/x | jq . > x.json'`, nil},
	"printed inside a text":            {`bash -c "echo '` + piped + `'"`, nil},
	"printed inside a text, escaped":   {`bash -c "echo \"` + piped + `\""`, nil},
	"a text only read for its syntax":  {`bash -nc '` + piped + `'`, nil},
	"a script's word":                  {`bash x.sh '` + piped + `'`, nil},
	"a text's own word":                {`bash -c 'echo "$1"' _ '` + piped + `'`, nil},
	"an interpreter's text":            {`python3 -c '` + piped + `'`, nil},
	"a here-document that is printed":  {"cat <<END\n" + piped + "\nEND", nil},
	"a here-document only read":        {"while read -r a; do b; done <<END\n" + piped + "\nEND", nil},
	"a here-document beside a script":  {"bash x.sh <<END\n" + piped + "\nEND", nil},
	"a text no one can read":           {`bash -c 'if curl'`, nil},
	"the file is checked outside":      {"set -e\nbash -c 'curl -sLo x https://example.test/x'\necho 'abc  x' | sha256sum -c -\nbash x", nil},
	"the text's own strict curl":       {"bash -c 'set -e; curl --fail-with-body -o x https://example.test/x; bash x'", nil},
	"a quoted here-document's quotes":  {"bash <<'END'\necho \"\\$(" + piped + ")\"\nEND", nil},
	"an escaped here-document's":       {"bash <<\\END\necho \"\\$(" + piped + ")\"\nEND", nil},
	"copied there and back in a text":  {"curl -sLo x https://example.test/x\ncp x y\nbash -c 'cp y x'", nil},
	"a file the script does not reach": {"bash -c 'curl -sLo y https://example.test/x'\nbash x", nil},
}

func TestADownloadInAShellsTextIsJudgedAtItsOwnLine(t *testing.T) {
	t.Parallel()
	for name, c := range inText {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			found, err := fetchfail.Findings(c.text)
			if err != nil {
				t.Fatal(err)
			}
			var lines []int
			for _, f := range found {
				lines = append(lines, f.Line)
			}
			if !slices.Equal(lines, c.want) {
				t.Errorf("got lines %v, want %v in:\n%s", lines, c.want, c.text)
			}
		})
	}
}

// A file a login, a shell or the session reads by itself is in use as soon as it is written.
func TestAFileReadByItselfIsAUse(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]int{
		"~/.ssh/authorized_keys": 1, "~/.ssh/rc": 1, "$HOME/.ssh/authorized_keys2": 1, "~/.bash_aliases": 1, "~/.bash_login": 1,
		"~/.bash_logout": 1, "~/.zprofile": 1, "~/.zlogin": 1, "~/.zlogout": 1, "~/.xprofile": 1, "~/.xinitrc": 1,
		"~/.xsession": 1, "~/.config/fish/config.fish": 1, "~/.config/fish/conf.d/x.fish": 1,
		"~/.config/systemd/user/x.service": 1, "~/.local/share/systemd/user/x.timer": 1,
		"~/.config/autostart/x.desktop": 1, "~/.config/environment.d/x.conf": 1,
		"~/.ssh/known_hosts": 0, "~/.config/x.json": 0, "~/authorized_keys.txt": 0, "~/.bash_history": 0,
	} {
		for _, write := range []string{"curl -sL -o " + file + " " + url, "curl -sL " + url + ">> " + file, "curl -sL " + url + "| tee -a " + file} {
			found, err := fetchfail.Findings(write)
			if err != nil {
				t.Fatal(err)
			}
			if len(found) != want {
				t.Errorf("%s: got %v, want %d finding(s)", write, found, want)
			}
		}
	}
}
