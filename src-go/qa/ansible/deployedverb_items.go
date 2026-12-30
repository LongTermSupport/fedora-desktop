package ansible

import (
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// How the deployed-command-verb-unchecked rule reads a word: the texts its templates can be
// (expandText), and the loop item it names, by the loop that names the item's variable
// (callItems).

// gapMark stands for a space a squeezed template must keep: one between two names, or one inside
// a string literal. It is no white space, so a squeezed template stays one word.
const gapMark = '\x1f'

// unreadMark opens a template no variable or loop of the scanned files can give a value to.
const unreadMark = "\x00"

// unreadValue is a template whose value exists only when the play runs: a value, never a verb.
const unreadValue = "{{" + unreadMark + "}}"

// maxAlternatives bounds the choices one template or word list is multiplied out to. Past it the
// choices are not read in part: a tooManyMark stands for them, and a call or an install that
// holds one is a finding of its own (commandCall.tooMany, errTooManyChoices).
const maxAlternatives = 1024

// tooManyMark is in a text that stands for more than maxAlternatives choices. It is no white
// space and no template, so it stays in the word it is in.
const tooManyMark = "\x01"

// errTooManyChoices is an install whose dest or src holds a tooManyMark.
var errTooManyChoices = errors.New("its templates can make more than " + strconv.Itoa(maxAlternatives) +
	" different texts, which the gate does not read: use fewer conditionals")

// joinTexts is each of the texts a with each of b after it, or, past maxAlternatives, the one
// text tooManyMark.
func joinTexts(a, b []string) []string {
	if len(a)*len(b) > maxAlternatives {
		return []string{tooManyMark}
	}
	joined := make([]string, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			joined = append(joined, x+y)
		}
	}
	return joined
}

// joinLists is each of the lists a with each of b after it, or, past maxAlternatives, each
// different first entry (by key) a joined list has, with mark after it: the first word is the
// command, so a command nothing installs is still told from one that is installed.
func joinLists[T any](a, b [][]T, mark T, key func(T) string) [][]T {
	joined := make([][]T, 0, min(len(a)*len(b), maxAlternatives))
	if len(a)*len(b) <= maxAlternatives {
		for _, x := range a {
			for _, y := range b {
				joined = append(joined, slices.Concat(x, y))
			}
		}
		return joined
	}
	firsts := a
	if slices.ContainsFunc(a, func(x []T) bool { return len(x) == 0 }) {
		firsts = slices.Concat(a, b)
	}
	seen := map[string]bool{}
	for _, list := range firsts {
		if len(list) == 0 || seen[key(list[0])] {
			continue
		}
		seen[key(list[0])] = true
		joined = append(joined, []T{list[0], mark})
	}
	return joined
}

// joinWords is each of the word lists a with each of b after it (joinLists).
func joinWords(a, b [][]string) [][]string {
	return joinLists(a, b, tooManyMark, func(word string) string { return word })
}

// holdsTooMany is whether a word stands for more choices than are read.
func holdsTooMany(word string) bool { return strings.Contains(word, tooManyMark) }

// isSpaceByte is whether a byte is white space in a template.
func isSpaceByte(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r'
}

// squeezeTemplates takes the spaces out of each {{ }}, so a template is one word; one between
// two names, or inside a string literal, becomes gapMark.
func squeezeTemplates(s string) string {
	return templateBraces.ReplaceAllStringFunc(strings.TrimSpace(s), squeezeTemplate)
}

// squeezeTemplate is one {{ }} with its spaces taken out, as squeezeTemplates says.
func squeezeTemplate(m string) string {
	out := make([]byte, 0, len(m))
	var quote byte
	gap := false
	for i := 0; i < len(m); i++ {
		ch := m[i]
		if isSpaceByte(ch) {
			if quote != 0 {
				out = append(out, gapMark)
			}
			gap = true
			continue
		}
		if quote == 0 && gap && isNameByte(ch) && isNameByte(out[len(out)-1]) {
			out = append(out, gapMark)
		}
		gap = false
		out = append(out, ch)
		switch {
		case quote == 0 && (ch == '\'' || ch == '"'):
			quote = ch
		case quote != 0 && ch == '\\' && i+1 < len(m):
			i++
			out = append(out, m[i])
		case ch == quote:
			quote = 0
		}
	}
	return string(out)
}

// conditionalBranches is the values "x if c else y" can be (y's own conditionals split too), the
// expression itself when it has no conditional, and whether the last one has an else.
func conditionalBranches(tokens []listToken) ([][]listToken, bool) {
	var branches [][]listToken
	for {
		i := depthZero(tokens, "if")
		if i < 0 {
			return append(branches, tokens), true
		}
		branches = append(branches, tokens[:i])
		rest := tokens[i+1:]
		e := depthZero(rest, "else")
		if e < 0 {
			return branches, false
		}
		tokens = rest[e+1:]
	}
}

// insideParentheses is the tokens of an expression that is one parenthesised expression, without
// its parentheses, and whether it is one.
func insideParentheses(tokens []listToken) ([]listToken, bool) {
	if len(tokens) < 2 || tokens[0].kind != '(' || closingIndex(tokens) != len(tokens)-1 {
		return nil, false
	}
	return tokens[1 : len(tokens)-1], true
}

// scalarChoices is the texts a scalar expression can be: each branch of a conditional, a string
// literal's text, a name as {{name}}, those joined by ~, and any other expression as a template of
// its own, which stays a value.
func scalarChoices(tokens []listToken) []string {
	if inner, ok := insideParentheses(tokens); ok {
		return scalarChoices(inner)
	}
	branches, whole := conditionalBranches(tokens)
	if whole && len(branches) == 1 {
		return joinedChoices(tokens)
	}
	var choices []string
	for _, branch := range branches {
		choices = append(choices, scalarChoices(branch)...)
	}
	if !whole {
		choices = append(choices, unreadValue)
	}
	return choices
}

// joinedChoices is the texts an expression with no conditional of its own can be: each choice of
// what is left of a ~ with each of what is right of it, a string literal's text, or the
// expression as a template.
func joinedChoices(tokens []listToken) []string {
	if i := depthZero(tokens, "~"); i >= 0 {
		return joinTexts(scalarChoices(tokens[:i]), scalarChoices(tokens[i+1:]))
	}
	if len(tokens) == 1 && tokens[0].kind == 's' {
		return []string{tokens[0].text}
	}
	return []string{templateOf(tokens)}
}

// templateOf is an expression's tokens written as a squeezed template.
func templateOf(tokens []listToken) string {
	var b strings.Builder
	b.WriteString("{{")
	var prev listToken
	for _, t := range tokens {
		if prev.kind == 'i' && t.kind == 'i' {
			b.WriteByte(gapMark)
		}
		if t.kind == 's' {
			b.WriteString("'" + strings.NewReplacer(`\`, `\\`, "'", `\'`, " ", string(gapMark)).Replace(t.text) + "'")
		} else {
			b.WriteString(t.text)
		}
		prev = t
	}
	b.WriteString("}}")
	return b.String()
}

// templateChoices is the texts a word with squeezed templates can be, each template in it read as
// scalarChoices reads it.
func templateChoices(word string) []string {
	choices := []string{""}
	last := 0
	for _, at := range templateBraces.FindAllStringIndex(word, -1) {
		alternatives := []string{squeezeTemplate(word[at[0]:at[1]])}
		if tokens, ok := listTokens(word[at[0]+2 : at[1]-2]); ok && len(tokens) > 0 {
			alternatives = scalarChoices(tokens)
		}
		choices = joinTexts(choices, []string{word[last:at[0]]})
		choices = joinTexts(choices, alternatives)
		last = at[1]
	}
	return joinTexts(choices, []string{word[last:]})
}

// expandText is the texts a word can be, its templates read through the variables (resolve) and
// each choice they make (templateChoices), a few levels deep, each once; past maxAlternatives,
// the one text tooManyMark.
func expandText(word string, vars map[string]string) []string {
	choices := []string{word}
	for range 4 {
		var next []string
		for _, c := range choices {
			for _, text := range templateChoices(resolve(c, vars)) {
				if !slices.Contains(next, text) {
					next = append(next, text)
				}
			}
			if len(next) > maxAlternatives {
				return []string{tooManyMark}
			}
		}
		if slices.Equal(next, choices) {
			break
		}
		choices = next
	}
	return choices
}

// expandWords is the word lists a list of words can be (expandText), a text split into words
// again when split, as a command line's is.
func expandWords(words []string, vars map[string]string, split bool) [][]string {
	rows := [][]string{nil}
	for _, w := range words {
		var choices [][]string
		for _, text := range expandText(w, vars) {
			if split {
				choices = append(choices, strings.Fields(text))
			} else {
				choices = append(choices, []string{text})
			}
		}
		rows = joinWords(rows, choices)
	}
	return rows
}

// lineCommands is a command line, its templates squeezed, split into its commands at each
// separator outside a template.
func lineCommands(line string) []string {
	templates := templateBraces.FindAllStringIndex(line, -1)
	var commands []string
	last := 0
	for _, at := range commandSeparators.FindAllStringIndex(line, -1) {
		if slices.ContainsFunc(templates, func(t []int) bool { return t[0] < at[0] && at[0] < t[1] }) {
			continue
		}
		commands = append(commands, line[last:at[0]])
		last = at[1]
	}
	return append(commands, line[last:])
}

// callItems is one loop whose item a task's words may name: the name of its item (loopVar), its
// items, and the loop further out, an include's that brings the task's file in, whose item a
// mention of another name is. The zero value is no loop.
type callItems struct {
	name string
	// mention is a template that opens with the item: whole for the forms put reads ({{item}},
	// {{item.key}}, {{item|basename}}), its opening for any other.
	mention *regexp.Regexp
	loop    taskLoop
	outer   *callItems
}

// itemsNamed is the loop whose item is called name, inside the loop outer.
func itemsNamed(name string, loop taskLoop, outer *callItems) callItems {
	mention := regexp.MustCompile(`\{\{` + regexp.QuoteMeta(name) + `\b(?:\|basename\}\}|\.\w+\}\}|\}\})?`)
	return callItems{name: name, mention: mention, loop: loop, outer: outer}
}

// put is a text with an item in place of each mention of this loop's (nil: not known), a mention
// the item has no text for left as a value.
func (c *callItems) put(text string, item *yaml.Node) string {
	return c.mention.ReplaceAllStringFunc(text, func(m string) string {
		form, whole := strings.CutSuffix(strings.TrimPrefix(m, "{{"+c.name), "}}")
		if !whole {
			return "{{" + unreadMark + c.name
		}
		if value, ok := itemText(item, form); ok {
			return value
		}
		return unreadValue
	})
}

// itemText is the text of an item as a mention's form reads it: a scalar itself (""), or its base
// name (|basename), or a mapping's scalar under a key (.key); false for any other.
func itemText(item *yaml.Node, form string) (string, bool) {
	switch {
	case item == nil:
		return "", false
	case item.Kind == yaml.ScalarNode && form == "":
		return squeezeTemplates(item.Value), true
	case item.Kind == yaml.ScalarNode && form == "|basename":
		return path.Base(squeezeTemplates(item.Value)), true
	case item.Kind == yaml.MappingNode && strings.HasPrefix(form, "."):
		if v := mappingValue(item, form[1:]); v != nil && v.Kind == yaml.ScalarNode {
			return squeezeTemplates(v.Value), true
		}
	}
	return "", false
}

// argumentWords is the words once per item of each loop whose item they name, the nearest loop
// first, so a name is the item of the innermost loop that has it, and an item's own text may name
// a loop's further out. An item's text is read through the task's variables (vars, expandWords).
// The words themselves, once, when they name no loop's item.
func (c *callItems) argumentWords(words []string, vars map[string]string, split bool) [][]string {
	rows := [][]string{words}
	for level := c; level != nil && level.mention != nil; level = level.outer {
		var next [][]string
		for _, row := range rows {
			next = append(next, level.itemRows(row, vars, split)...)
		}
		rows = next
	}
	return rows
}

// itemRows is the words once per item of this one loop, or once when they do not name its item or
// its items are not known, each mention then a value.
func (c *callItems) itemRows(words []string, vars map[string]string, split bool) [][]string {
	if !slices.ContainsFunc(words, c.mention.MatchString) {
		return [][]string{words}
	}
	items := c.loop.items
	if !c.loop.read {
		items = []*yaml.Node{nil}
	}
	var rows [][]string
	for _, item := range items {
		row := make([]string, 0, len(words))
		for _, w := range words {
			row = append(row, c.put(w, item))
		}
		rows = append(rows, expandWords(row, vars, split)...)
	}
	return rows
}

// checkedTexts is a check's text once per item of each loop whose item it names, as a template or
// as a bare name in an expression (item in x.stdout, item.key), the nearest loop first, as
// argumentWords reads a call's. A loop whose items are not known leaves its name as it is, and no
// loop further out takes it.
func (c *callItems) checkedTexts(text string, vars map[string]string) []string {
	texts := []string{squeezeTemplates(text)}
	var unread []string
	for level := c; level != nil && level.mention != nil; level = level.outer {
		if !level.loop.read {
			unread = append(unread, level.name)
		}
		if slices.Contains(unread, level.name) {
			continue
		}
		bare := regexp.MustCompile(`(^|[^\w.{'"])` + regexp.QuoteMeta(level.name) + `((?:\.\w+)?)\b`)
		var next []string
		for _, s := range texts {
			if !containsWord(s, level.name) {
				next = append(next, s)
				continue
			}
			s = bare.ReplaceAllString(s, "${1}{{"+level.name+"${2}}}")
			for _, item := range level.loop.items {
				next = append(next, expandText(level.put(s, item), vars)...)
			}
		}
		texts = next
	}
	return texts
}
