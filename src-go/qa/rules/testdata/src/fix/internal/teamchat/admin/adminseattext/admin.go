// Package adminseattext is the fixture of project_seat_number_text in teamchat-admin's tree: its
// operator text is a person's, so a handle to type is judged there; agent-facing teamchat text
// elsewhere is not (outsideseattext).
package adminseattext

const rotateHelp = `place each again with: sudo teamchat-admin member reissue --team <team> --handle <handle> --credential password` // want `a command that names the seat \(project_seat_number_text\)`

// Rotated is a rotation's next step, a handle to type.
func Rotated(team string) string {
	return "place it again: sudo teamchat-admin member reissue --team " + team + " --handle <handle> --credential token" // want `a command that names the seat \(project_seat_number_text\)`
}

// Help is the verb's help.
func Help() string { return rotateHelp }

// PlacedAgain names the seat for diagnosis and the way on by its team.
func PlacedAgain(handle string) string {
	return handle + " holds the old CA: run ccy-teams seats add <team> in its checkout"
}
