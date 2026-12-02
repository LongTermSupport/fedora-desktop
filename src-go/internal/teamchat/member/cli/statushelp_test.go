package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Plan 00267 Task 5.3 (register R71): help status defines every count the team record carries,
// by its key, and every state status gives an own send at an addressee, with the old-kit case.
func TestHelpOfStatusDefinesEveryCount(t *testing.T) {
	var w world
	if w.run(digest, "help", "status") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	help := w.out.String()
	counts := reflect.TypeFor[records.TeamCounts]()
	for i := range counts.NumField() {
		key := strings.Split(counts.Field(i).Tag.Get("json"), ",")[0]
		if !strings.Contains(help, "      "+key+": ") {
			t.Errorf("help status does not define the count %q:\n%s", key, help)
		}
	}
	for _, state := range records.SendStates {
		if !strings.Contains(help, "      "+state+": ") {
			t.Errorf("help status does not define the send state %q:\n%s", state, help)
		}
	}
	for _, word := range []string{"teamchat dropped", "kit", "cannot confirm"} {
		if !strings.Contains(help, word) {
			t.Errorf("help status does not say %q:\n%s", word, help)
		}
	}
}
