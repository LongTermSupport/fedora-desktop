package downloadfail

import (
	"regexp"
	"strings"
)

var (
	// runWord is RUN and its own options, which end where the shell starts.
	runWord = regexp.MustCompile(`(?i)^\s*RUN\s+(--\S+\s+)*`)
	// hereDoc is a here-document's opening; the group is its end word. "<<<" is not one.
	hereDoc = regexp.MustCompile(`(?:^|[^<])<<-?\s*["']?(\w+)`)
	// hereScript is a RUN whose whole script is a here-document.
	hereScript = regexp.MustCompile(`^<<-?\s*["']?\w+["']?\s*$`)
)

// runInstructions is a Dockerfile with everything but the shell of its RUN instructions emptied, so
// each line of that shell keeps its number.
func runInstructions(dockerfile string) string {
	lines := strings.Split(dockerfile, "\n")
	for i := 0; i < len(lines); i++ {
		word := runWord.FindString(lines[i])
		first := i
		i = instruction(lines, i, word != "")
		lines[first] = strings.TrimPrefix(lines[first], word)
		end := ""
		if m := hereDoc.FindStringSubmatch(lines[i]); m != nil && !isComment(lines[i]) {
			end = m[1]
		}
		script := hereScript.MatchString(lines[first])
		if word == "" || script {
			clear(lines[first : i+1])
		}
		if end == "" {
			continue
		}
		for i++; i < len(lines) && strings.TrimLeft(lines[i], "\t") != end; i++ {
			if word == "" {
				lines[i] = ""
			}
		}
		if i < len(lines) && (word == "" || script) {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

// instruction is the last line of the instruction that starts at line i. In one that is kept, a
// comment or an empty line between its lines, which Docker drops, becomes a bare continuation.
func instruction(lines []string, i int, keep bool) int {
	if isComment(lines[i]) {
		return i
	}
	for strings.HasSuffix(strings.TrimRight(lines[i], " \t"), `\`) && i+1 < len(lines) {
		i++
		if keep && i+1 < len(lines) && (isComment(lines[i]) || strings.TrimSpace(lines[i]) == "") {
			lines[i] = `\`
		}
	}
	return i
}

func isComment(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "#") }
