package probeexit

import (
	"regexp"
	"strings"
)

// jinjaOpen is the start of a Jinja expression, statement or comment.
var jinjaOpen = regexp.MustCompile(`\{[{%#]`)

// jinjaClose is the end of each kind of Jinja tag, by its second character.
var jinjaClose = map[byte]string{'{': "}}", '%': "%}", '#': "#}"}

// JinjaAsWords makes each Jinja tag something bash parses, every line kept where it was. A tag
// ends at its close outside a quoted string, so {{ '{{' }} is one tag. The scripts plays run and
// write are read through it (this rule, and qa/ansible's probe-failure-permits).
func JinjaAsWords(text string) string {
	var b strings.Builder
	for {
		at := jinjaOpen.FindStringIndex(text)
		if at == nil {
			b.WriteString(text)
			return b.String()
		}
		end := tagEnd(text[at[1]:], jinjaClose[text[at[0]+1]])
		if end < 0 {
			b.WriteString(text)
			return b.String()
		}
		b.WriteString(text[:at[0]])
		b.WriteString(jinjaWord(text[at[0] : at[1]+end]))
		text = text[at[1]+end:]
	}
}

// tagEnd is the index just past the first close outside a quoted string, or -1.
func tagEnd(s, closing string) int {
	var quote byte
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case strings.HasPrefix(s[i:], closing):
			return i + len(closing)
		}
	}
	return -1
}

// jinjaWord is what one Jinja tag becomes for bash: an expression a word (/tmp/J when it names a
// tmp… value, so a temporary path stays temporary, else {J}, which is no temporary path), a
// statement or comment a space, so a tag inside a command leaves the command whole.
func jinjaWord(tag string) string {
	lines := strings.Repeat("\n", strings.Count(tag, "\n"))
	if !strings.HasPrefix(tag, "{{") {
		return " " + lines
	}
	name := strings.ToLower(strings.TrimSpace(strings.Trim(tag, "{}")))
	if strings.HasPrefix(name, "tmp") || strings.HasPrefix(name, "_tmp") {
		return "/tmp/J" + lines
	}
	return "{J}" + lines
}
