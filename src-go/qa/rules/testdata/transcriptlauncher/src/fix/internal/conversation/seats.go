package conversation

import "fix/internal/teams/membership"

// forSeatsOf is the seats' conversation for a start of launcher.
func forSeatsOf(launcher, checkout string) string { return launcher + checkout }

// forSeats is ForSeats as it was: a launcher-neutral name that looked up ccy's seats only, so
// `seats conversation` never answered for a cc seat (Plan 00266 review finding 5).
func forSeats(checkout string) string {
	return forSeatsOf(membership.KindCcy, checkout) // want `a launcher fixed by a constant in the seat records' library`
}

// waysOn is WaysOn as it was: the repair line named ccy whatever ran the seats.
func waysOn(list string) string {
	return membership.Launch("ccy", list) // want `a launcher fixed by a constant in the seat records' library`
}

// waysOnFor is the clean form: the launcher handed in.
func waysOnFor(launcher, list string) string {
	return membership.Launch(launcher, list) + forSeatsOf(launcher, list)
}

// probe hands a constant to a parameter that is not a launcher: not judged.
func probe(prefix string) string { return prefix }

func probeCcy() string { return probe(membership.KindCcy) }
