package commandclass

import (
	"strings"
	"testing"
)

// One command name installed in two PATH directories of the same machine means the one earlier
// on a login user's PATH shadows the other (issue #632: /usr/local/bin before /usr/local/sbin).
// The host and the ccy image are two machines, so a name in each is not a shadow.
func TestCheckRefusesOneCommandNameInTwoPathDirectories(t *testing.T) {
	rows, err := Parse(header +
		"/usr/local/bin/tool-a\tHUMAN\tfd\t-\t-\n" +
		"/usr/local/sbin/tool-a\tHUMAN\tfd\t-\t-\n" +
		"~/.local/bin/tool-b\tHUMAN\tfd\t-\t-\n" +
		"/usr/local/bin/tool-b\tHUMAN\tfd\t-\t-\n" +
		"/usr/local/bin/tool-c\tHUMAN\tfd\t-\t-\n" +
		"image:/usr/local/bin/tool-c\tHUMAN\tfd\t-\t-\n" +
		"image:/usr/bin/tool-d\tHUMAN\tfd\t-\t-\n" +
		"image:/usr/local/bin/tool-d\tHUMAN\tfd\t-\t-\n")
	if err != nil {
		t.Fatal(err)
	}
	var installs []Install
	for _, r := range rows {
		installs = append(installs, Install{Path: r.Path, Source: "p.yml:1"})
	}
	text := strings.Join(Check(rows, installs).Findings, "\n")
	for _, want := range []string{
		"tool-a is installed in two PATH directories (/usr/local/bin, /usr/local/sbin)",
		"tool-b is installed in two PATH directories (/usr/local/bin, ~/.local/bin)",
		"tool-d is installed in two PATH directories (image:/usr/bin, image:/usr/local/bin)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("findings lack %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "tool-c") {
		t.Errorf("a host install and an image install of tool-c are two machines, not a shadow:\n%s", text)
	}
}
