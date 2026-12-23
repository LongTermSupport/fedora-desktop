package sessions

import "fix/internal/teamchat/transcript"

// A test plants a transcript where one launcher keeps it, and is not judged.
func plant(checkout string) (string, error) { return transcript.Dir("ccy", checkout, "") }
