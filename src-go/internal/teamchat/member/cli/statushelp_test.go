package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Plan 00265 R71, Plan 00267 Task 5.3: help status defines every count of the team record, by
// the record's own keys so a new count cannot go undefined, names where each drop is listed
// (dropped, link.log), and defines each receipt state a send's status shows.
func TestHelpOfStatusDefinesEveryCountAndState(t *testing.T) {
	var w world
	if w.run(digest, "help", "status") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	help := w.out.String()
	counts := reflect.TypeFor[records.TeamCounts]()
	for i := range counts.NumField() {
		key, _, _ := strings.Cut(counts.Field(i).Tag.Get("json"), ",")
		if !strings.Contains(help, "      "+key+": ") {
			t.Errorf("help status does not define the count %s:\n%s", key, help)
		}
	}
	states := []string{proto.ReceiptDelivered, proto.ReceiptHeld, proto.ReceiptBounced, proto.ReceiptRecorded, records.ReceiptNone}
	for _, s := range states {
		if !strings.Contains(help, "      "+s+": ") {
			t.Errorf("help status does not define the receipt state %s:\n%s", s, help)
		}
	}
	for _, word := range []string{"teamchat dropped", "link.log", "confirmable", "kit"} {
		if !strings.Contains(help, word) {
			t.Errorf("help status does not name %s:\n%s", word, help)
		}
	}
}

// Plan 00267 Task 7.2: help recv and help wait define the receipt records they print after the
// items: the receipts of this member's own sends not yet read, only beside items, fetched once
// the records arrived.
func TestHelpOfRecvDefinesItsReceiptRecords(t *testing.T) {
	for _, verb := range []string{"recv", "wait"} {
		var w world
		if w.run(digest, "help", verb) != term.ExitOK {
			t.Fatal(w.err.String())
		}
		help := w.out.String()
		for _, word := range []string{"receipt record", "not yet read", "after the items", "never on their own", "teamchat help status"} {
			if !strings.Contains(help, word) {
				t.Errorf("help %s does not say %q:\n%s", verb, word, help)
			}
		}
	}
}
