package reissue

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

func TestCommandNamesTeamHandleAndCredential(t *testing.T) {
	id, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := Command(id, "h1", "token"), "sudo teamchat-admin member reissue --team alpha --handle h1 --credential token"; got != want {
		t.Fatalf("Command = %q, want %q", got, want)
	}
	if got, want := Command(id, "h1", ""), "sudo teamchat-admin member reissue --team alpha --handle h1 --credential <password or token>"; got != want {
		t.Fatalf("Command = %q, want %q", got, want)
	}
}
