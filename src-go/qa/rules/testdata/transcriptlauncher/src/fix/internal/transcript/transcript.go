// Package transcript is the owner: Dir is the launcher's transcript directory.
package transcript

// Dir is where launcher prefix keeps the transcripts of a session in dir.
func Dir(prefix, dir, configHome string) (string, error) {
	if prefix == "ccy" {
		return dir + "/.claude/ccy/projects/-workspace", nil
	}
	return configHome + "/projects/x", nil
}

// CcyOwn may name a launcher itself: it is the table.
func CcyOwn(dir string) (string, error) { return Dir("ccy", dir, "") }
