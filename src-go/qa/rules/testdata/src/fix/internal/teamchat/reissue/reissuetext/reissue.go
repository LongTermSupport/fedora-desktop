// Package reissuetext is the fixture of project_seat_number_text in the tree of the one text of
// member reissue, which every fix text that sends a person to reissue a seat names.
package reissuetext

// Command is the admin command that issues handle's credential again.
func Command(team, handle string) string {
	return "sudo teamchat-admin member reissue --team " + team + " --handle " + handle + " --credential password" // want `a command that names the seat \(project_seat_number_text\)`
}
