// Package deactivated is the one wording of the agent-bus (v1) deactivation (Plan 00282, the
// owner's decision of 7 Dec): every route that would start, join or create a v1 team refuses with
// it, naming the teamchat (v2) route. Taking a running v1 team down (ccy-teams remove) still works,
// and the refusal says so. The v1 code stays in the tree, unreachable from these routes, until it
// is deleted.
package deactivated

import (
	"errors"
	"fmt"
)

// ErrV1 is every refusal of a v1 route.
var ErrV1 = errors.New("agent-bus (v1) teams are deactivated")

// Route is the way on a refusal names.
const Route = "a team is now a teamchat (v2) team, which ccy-teams create makes"

// TakeDown is the one v1 verb left.
const TakeDown = "ccy-teams remove <team> still takes a running v1 team down"

// Refusal is ErrV1 for what, with the route and the take-down.
func Refusal(what string) error {
	return fmt.Errorf("%s: %w; %s (%s)", what, ErrV1, Route, TakeDown)
}
