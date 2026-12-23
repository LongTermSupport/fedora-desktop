// Package carrytext is the fixture of project_seat_number_text in teamchat-admin's backup tree:
// a refusal that has the operator type a pending member's handle is judged there.
package carrytext

import "fmt"

// Pending is a refusal naming the verb that completes a pending member operation.
func Pending(team, word, handle string) error {
	verb := "member " + word + " --team " + team + " --handle " + handle // want `a command that names the seat \(project_seat_number_text\)`
	return fmt.Errorf("run %s first", verb)
}

// PendingByTeam names the verb by its team alone.
func PendingByTeam(team string) error {
	return fmt.Errorf("run team apply --team %s first, which finishes it", team)
}
