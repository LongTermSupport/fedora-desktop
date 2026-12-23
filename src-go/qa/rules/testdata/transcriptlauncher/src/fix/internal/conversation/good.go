package conversation

import "fix/internal/teamchat/transcript"

// record is a session or seat record that says which launcher ran it.
type record struct{ prefix, dir string }

// ofRecord asks the record which launcher it was.
func ofRecord(r record, home string) (string, error) {
	return transcript.Dir(r.prefix, r.dir, home)
}

// ofLauncher is given the launcher.
func ofLauncher(launcher, checkout, home string) (string, error) {
	return transcript.Dir(launcher, checkout, home)
}
