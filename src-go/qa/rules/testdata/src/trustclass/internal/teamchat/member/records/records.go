// Package records stands for teamchat's records: a ping and a team, each with a Trust field.
package records

// Ping is a PING item.
type Ping struct {
	Ref   *string
	Trust string
}

// Team is a team record; its Trust is the team's own, not a reference's class.
type Team struct{ Trust string }
