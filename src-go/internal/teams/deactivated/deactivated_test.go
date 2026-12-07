package deactivated

import (
	"errors"
	"strings"
	"testing"
)

// A refusal names what was refused, is ErrV1, and names the teamchat route and the take-down that
// still works.
func TestRefusalNamesWhatTheRouteAndTheTakeDown(t *testing.T) {
	err := Refusal("ccy-teams create")
	if !errors.Is(err, ErrV1) {
		t.Fatalf("%v is not ErrV1", err)
	}
	for _, want := range []string{"ccy-teams create: ", "agent-bus (v1) teams are deactivated", "which ccy-teams create makes", "ccy-teams remove"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q lacks %q", err, want)
		}
	}
}
