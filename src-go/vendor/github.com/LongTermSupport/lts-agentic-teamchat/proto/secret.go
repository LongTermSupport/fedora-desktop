package proto

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// spaceChars is `\s` on Unicode scalar values: the White_Space property, as unicode.IsSpace
// (A 7.3). Go's own `\s` is ASCII only.
const (
	spaceChars = `\t\n\v\f\r \x{85}\p{Z}`
	whiteSpace = `[` + spaceChars + `]`
)

// secretPattern is one of v1's twelve secret shapes (protocol.py, P33). A leading `\b` is not
// in the expression: Go's `\b` is ASCII, so wordStart checks the boundary over Unicode word
// characters instead. Every other `\b` of v1's patterns is implied by what follows it or, for
// the AWS key, checked by wordEnd.
type secretPattern struct {
	name      string
	re        *regexp.Regexp
	wordStart bool
	wordEnd   bool
	// holdsNoValue says a match, at start in text, assigns something that cannot be a secret;
	// nil for a shape that identifies itself. value is the expression's one group.
	holdsNoValue func(text string, start int, match, value string) bool
}

var secretPatterns = []secretPattern{
	{"private-key", regexp.MustCompile(`-{5}BEGIN[A-Z0-9 ]*PRIVATE KEY-{5}`), false, false, nil},
	{"github-token", regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{30,}`), true, false, nil},
	{"github-pat", regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`), true, false, nil},
	{"aws-access-key-id", regexp.MustCompile(`(?:AKIA|ASIA)[0-9A-Z]{16}`), true, true, nil},
	{"slack-token", regexp.MustCompile(`xox[abposr]-[A-Za-z0-9-]{10,}`), true, false, nil},
	{"sk-api-key", regexp.MustCompile(`sk-[A-Za-z0-9_-]{20,}`), true, false, nil},
	{"google-api-key", regexp.MustCompile(`AIza[0-9A-Za-z_-]{35}`), true, false, nil},
	{"jwt", regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`), true, false, nil},
	{"bearer", regexp.MustCompile(`(?i)bearer` + whiteSpace + `+[A-Za-z0-9._~+/=-]{16,}`), true, false, nil},
	{"ansible-vault", regexp.MustCompile(`\$ANSIBLE_VAULT;`), false, false, nil},
	{"url-credentials", regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^` + spaceChars + `/:@]+:[^` + spaceChars + `/@]+@`), false, false, nil},
	{"credential-assignment", regexp.MustCompile(`(?i)(?:password|passwd|pwd|secret|token|access[_-]?token|api[_-]?key|access[_-]?key` +
		`|private[_-]?key|client[_-]?secret)["']?` + whiteSpace + `*[:=]` + whiteSpace + `*["']?([^` + spaceChars + `"']{8,})`), true, false, holdsNoValue},
}

// isWord is Python's `\w` over str: a letter, a number or `_`.
func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

// trailing is the punctuation a sentence or a list may put after a value.
const trailing = "[.,;:)\\]`]*"

var (
	// reference is a value that is wholly a variable reference or a placeholder. A bare $NAME
	// is in capitals, or in lowercase with an underscore: any other could be a password that
	// starts with a dollar.
	reference = regexp.MustCompile(`^(?:\$\{[A-Za-z_][A-Za-z0-9_]*\}|\$(?:[A-Z_]+|[a-z]*_[a-z_]*)|<(?:[a-z][a-z_.-]*|[A-Z][A-Z_.-]*)>|\{[a-z_]+\}|\{\{[a-z_]+\}\})` + trailing + `$`)
	// escapes is a value that is wholly line-break and colour codes written as backslash
	// sequences, as in a program's text. No other escape is taken: one could spell a value.
	escapes = regexp.MustCompile(`^(?:\\(?:[nrt]|(?:x1[bB]|033|e|u001[bB])\[[0-9;]{0,16}m))+$`)
	// label is at least two lowercase words joined, as a token is named; no generated token is.
	label = regexp.MustCompile(`^[a-z]+(?:[_-][a-z]+)+` + trailing + `$`)
	// tokenOption ends the text before the word "token" of an option that acts on a named token.
	// Its value is that name; --token= and the like take the token itself and are not here.
	tokenOption = regexp.MustCompile("(?:^|[" + spaceChars + "\"'`(\\[])--(?:add|create|delete|remove|rename|revoke|update)-$")
)

// holdsNoValue is credential-assignment's exemption (issue 66): the value is wholly a reference,
// placeholder or escape codes, or it is the label of an option such as --update-token=.
func holdsNoValue(text string, start int, match, value string) bool {
	if reference.MatchString(value) || escapes.MatchString(value) {
		return true
	}
	return strings.HasPrefix(match, "token=") && label.MatchString(value) && tokenOption.MatchString(text[:start])
}

// SecretShape is the name of the first secret shape text holds, or "own-token" when it holds
// token (R43); false when it holds neither. A sender refuses such text `secret` (A 7.3);
// receivers do not run it.
func SecretShape(text, token string) (string, bool) {
	name, _, found := SecretLine(text, token)
	return name, found
}

// SecretLine is SecretShape with the line of text, from 1, on which the shape starts. The line is
// 0 when there is none.
func SecretLine(text, token string) (string, int, bool) {
	if token != "" {
		if at := strings.Index(text, token); at >= 0 {
			return "own-token", lineAt(text, at), true
		}
	}
	for _, p := range secretPatterns {
		if at, found := p.find(text); found {
			return p.name, lineAt(text, at), true
		}
	}
	return "", 0, false
}

// lineAt is the line, from 1, holding the byte at offset at.
func lineAt(text string, at int) int { return strings.Count(text[:at], "\n") + 1 }

// find is the start of the first match whose boundaries hold and that holds a value, retrying one
// character on from a match that does not, so a refused match does not hide a later one.
func (p secretPattern) find(text string) (int, bool) {
	for from := 0; from <= len(text); {
		loc := p.re.FindStringSubmatchIndex(text[from:])
		if loc == nil {
			return 0, false
		}
		start, end := from+loc[0], from+loc[1]
		bounded := (!p.wordStart || !isWord(lastRune(text[:start]))) && (!p.wordEnd || !isWord(firstRune(text[end:])))
		if bounded && (p.holdsNoValue == nil || !p.holdsNoValue(text, start, text[start:end], text[from+loc[2]:from+loc[3]])) {
			return start, true
		}
		from = start + utf8.RuneLen(firstRune(text[start:]))
	}
	return 0, false
}

// lastRune is the last character of s; 0, not a word character, for an empty s.
func lastRune(s string) rune {
	r, size := utf8.DecodeLastRuneInString(s)
	if size == 0 {
		return 0
	}
	return r
}

// firstRune is the first character of s; 0 for an empty s.
func firstRune(s string) rune {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return 0
	}
	return r
}
