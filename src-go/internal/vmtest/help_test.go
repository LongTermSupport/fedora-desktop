package vmtest

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// E1: every verb the dispatcher routes answers --help (or -h) with the usage on stdout and
// exit 0, before its parser runs, and runs nothing: `fetch --help` is not a key to fetch.
func TestE1EveryVerbAnswersHelp(t *testing.T) {
	for _, verb := range HelpVerbs() {
		for _, flag := range []string{"--help", "-h"} {
			k := newKit(t)
			k.wantCode(k.run(append(slices.Clone(verb), flag)...), term.ExitOK)
			name := verb[len(verb)-1]
			if !strings.Contains(k.out.String(), "vmtest "+name) || k.err.Len() != 0 || len(k.fake.Calls()) != 0 {
				t.Errorf("%v %s: calls %d stdout %q stderr %q", verb, flag, len(k.fake.Calls()), k.out.String(), k.err.String())
			}
		}
	}
}

// The help list is the dispatch table, every verb of it.
func TestHelpVerbsAreTheDispatchTable(t *testing.T) {
	got := make([]string, 0, len(HelpVerbs()))
	for _, v := range HelpVerbs() {
		got = append(got, strings.Join(v, " "))
	}
	if want := slices.Sorted(maps.Keys(commands)); !slices.Equal(got, want) {
		t.Fatalf("HelpVerbs() = %q, want %q", got, want)
	}
}

// A remote command's own -h or --help is the remote command's: member-ssh answers help only
// among its own words (--as USER and the member), so `member-ssh m5 df -h` runs df -h.
func TestE1MemberSSHRemoteHelpIsTheCommands(t *testing.T) {
	for _, args := range [][]string{{"m5", "df", "-h"}, {"--as", "root", "m5", "ls", "--help"}} {
		k := newKit(t)
		k.write("members/m5/ssh-port", "40123\n")
		k.fake.On([]string{"ssh"}, execx.Result{})
		k.wantCode(k.run(append([]string{"member-ssh"}, args...)...), term.ExitOK)
		want := strings.Join(args[len(args)-2:], " ")
		if c := k.mustCall("ssh "); !strings.HasSuffix(c.Line(), want) {
			t.Fatalf("%q: got %s", args, c.Line())
		}
	}
	k := newKit(t)
	k.wantCode(k.run("member-ssh", "--as", "root", "--help"), term.ExitOK)
	if len(k.fake.Calls()) != 0 || !strings.Contains(k.out.String(), "vmtest member-ssh") {
		t.Fatalf("member-ssh --as root --help: calls %d stdout %q", len(k.fake.Calls()), k.out.String())
	}
}
