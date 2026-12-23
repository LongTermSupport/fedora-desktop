package sessions

import "fix/internal/teams/membership"

// ccyLine is a ccy-only caller outside the seat records' library: it may name its own launcher.
func ccyLine(list string) string { return membership.Launch(membership.KindCcy, list) }
