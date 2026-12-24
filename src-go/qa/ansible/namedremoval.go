package ansible

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
	"mvdan.cc/sh/v3/syntax"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/probeexit"
)

// The container-removed-by-name rule (CLAUDE/QA.md, "container-removed-by-name"). A name says
// nothing about who made a container, image or volume: the person may have one of the same name,
// and a removal cannot be undone. play-claude-yolo removed any distrobox container called
// playwright-tests, with --force, on every host it ran on (issue 786).
//
// The rule reports a task that removes a container, image or volume by a name written in the
// file (a literal, a literal loop item, or a variable the play or a block sets to a literal) when
// its when:, or an enclosing block's, holds no evidence that this repository made the thing.
// Evidence is a condition that reads a label's value, or the answer (not the mere success) of an
// earlier task of the file that asks for a label or is a stat of a file. A probe that asks only
// whether the name exists is none. A removal of every one there is (--all) has no evidence at all.

// ruleNamedRemoval is the rule ID, printed with every finding and the anchor of its section.
const ruleNamedRemoval = "container-removed-by-name"

// removalModules are the modules that remove a container, image or volume, each with what it
// removes; every one but alwaysRemoves does so with state: absent.
var removalModules = map[string]string{
	"podman_container": "container", "docker_container": "container",
	"podman_image": "image", "docker_image": "image", alwaysRemoves: "image",
	"podman_volume": "volume", "docker_volume": "volume", "podman_pod": "pod",
}

// alwaysRemoves is the module that takes no state: it only removes.
const alwaysRemoves = "docker_image_remove"

// removalVerbs is each engine's words that remove something, with what they remove.
var removalVerbs = map[string]string{
	"rm": "container", "rmi": "image", "container rm": "container", "image rm": "image", "volume rm": "volume",
	"container remove": "container", "image remove": "image", "volume remove": "volume",
	"pod rm": "pod",
}

// removalOptions is the options of those verbs that take the next word as a value.
var removalOptions = runner{valueOptions: setOf("-t", "--time", "--timeout", "--filter", "--cidfile", "--depend-on")}

// engineVar is a template naming the container engine, such as {{ container_engine }}.
var engineVar = regexp.MustCompile(`\{\{\s*\w*engine\w*\s*\}\}`)

// plainVar is a template that is one variable and nothing else.
var plainVar = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// labelAsked is a command's question for a label: a label filter, or the labels in a format.
var labelAsked = regexp.MustCompile(`(?:^|[\s='"])label=|\.Labels?\b`)

// labelRead is a condition's read of the labels in what an engine printed.
var labelRead = regexp.MustCompile(`(?:\.|\[\s*['"])Labels\b`)

// everyOne is the option that removes all there are, alone or in a group of short flags.
var everyOne = regexp.MustCompile(`^(?:--all(?:=true)?|-[A-Za-z]*a[A-Za-z]*)$`)

// unresolved stands in a word for a template the rule cannot resolve: such a name is not literal.
const unresolved = "UNRESOLVED_TEMPLATE"

// removal is one thing a task removes by name; no name is every one there is.
type removal struct{ kind, name string }

// removedByName returns the rule's findings of one YAML file, "<rel>:<line>: <rule>: <why>", in
// document order, a play's handlers last. A file the YAML library cannot parse is skipped:
// command-always-changed reports it.
func removedByName(rel string, data []byte) []string {
	var findings []string
	for _, doc := range parsedDocs(data) {
		evidence := map[string]*regexp.Regexp{}
		for _, top := range doc.Content {
			for _, t := range append(runTasks(top), handlerTasks(top)...) {
				if why := unprovenRemoval(t, evidence); why != "" {
					findings = append(findings, rel+":"+t.line()+": "+ruleNamedRemoval+": "+why)
				}
				if reg := scalarValue(t.node, "register"); reg != "" {
					evidence[reg] = answerOf(t, reg)
				}
			}
		}
	}
	return findings
}

// handlerTasks is every task of the handlers of a document's plays: runTasks leaves them out, and
// a handler removes as surely as a task does.
func handlerTasks(top *yaml.Node) []uxTask {
	if top.Kind != yaml.SequenceNode {
		return nil
	}
	var tasks []uxTask
	for _, play := range top.Content {
		if play.Kind == yaml.MappingNode && mappingValue(play, "hosts") != nil {
			flattenUnder(mappingValue(play, keyHandlers), play, false, &tasks)
		}
	}
	return tasks
}

// unprovenRemoval is why a task's removal is a finding, "" when it is none.
func unprovenRemoval(t uxTask, evidence map[string]*regexp.Regexp) string {
	gone := removals(t)
	for _, r := range gone {
		if r.name == "" {
			return "removes every " + r.kind + ", the person's own too; remove by a label this repository gives " +
				"what it makes (--filter label=...)"
		}
	}
	if len(gone) == 0 || provesOwnership(t, evidence) {
		return ""
	}
	return "removes the " + gone[0].kind + " " + strconv.Quote(gone[0].name) + " for its name alone, which may be the " +
		"person's own; remove it only when a label, or a stat of a file only this repository's install writes, " +
		"shows this repository made it"
}

// answerOf is what a condition must read of a task's register to learn who made a thing: what a
// stat found, or what a question for a label printed. Nil for any other task. That the task
// succeeded is no answer: a stat of a missing file succeeds, and so does a question nothing matches.
func answerOf(t uxTask, reg string) *regexp.Regexp {
	const item = `(?:\.results\[\w+\])?`
	read := `(?:^|[^\w.])` + regexp.QuoteMeta(reg) + item
	switch {
	case t.module == "stat":
		return regexp.MustCompile(read + `\.stat\.\w`)
	case t.module != modCommand && t.module != modShell:
		return nil
	case labelAsked.MatchString(taskCommand(t)) || labelAsked.MatchString(strings.Join(argvWords(t), " ")):
		return regexp.MustCompile(read + `\.stdout(?:_lines)?\b`)
	}
	return nil
}

// provesOwnership is whether a condition the task runs under reads a label or an answer.
func provesOwnership(t uxTask, evidence map[string]*regexp.Regexp) bool {
	when := nodeText(mappingValue(t.node, "when"))
	for _, outer := range t.enclosing {
		when += "\n" + nodeText(mappingValue(outer, "when"))
	}
	if labelRead.MatchString(when) {
		return true
	}
	for _, answer := range evidence {
		if answer != nil && answer.MatchString(when) {
			return true
		}
	}
	return false
}

// removals is what a task removes by a name the rule can read, once per item of a literal loop.
func removals(t uxTask) []removal {
	if t.module == "" || t.moduleKey == nil {
		return nil
	}
	items, literal := loopItems(t.node)
	if !literal {
		items = []*yaml.Node{nil}
	}
	var gone []removal
	for _, item := range items {
		if kind, ok := removalModules[t.module]; ok {
			args := managedArgs(t)
			name := literalText(t, scalarArg(args, "name"), item)
			if (t.module == alwaysRemoves || scalarArg(args, "state") == "absent") && isLiteralName(name) {
				gone = append(gone, removal{kind: kind, name: name})
			}
			continue
		}
		if t.module != modCommand && t.module != modShell {
			continue
		}
		if argv := argvWords(t); argv != nil {
			words := make([]string, 0, len(argv))
			for _, w := range argv {
				words = append(words, literalText(t, w, item))
			}
			gone = append(gone, commandRemovals(words)...)
			continue
		}
		gone = append(gone, scriptRemovals(literalText(t, taskCommand(t), item))...)
	}
	return gone
}

// taskCommand is a command or shell task's text, from the module or from its args.
func taskCommand(t uxTask) string {
	if text := commandText(t.moduleValue()); text != "" {
		return text
	}
	if args := mappingValue(t.node, "args"); args != nil {
		return commandText(args)
	}
	return ""
}

// literalText is a task's text with the engine, the loop item and every variable the play, a
// block or the task sets to a literal put in place, and unresolved for any other template.
func literalText(t uxTask, text string, item *yaml.Node) string {
	holders := append(slices.Clone(t.enclosing), t.node)
	text = withItem(engineVar.ReplaceAllString(text, "podman"), item)
	text = plainVar.ReplaceAllStringFunc(text, func(ref string) string {
		name := plainVar.FindStringSubmatch(ref)[1]
		for _, holder := range slices.Backward(holders) {
			if vars := mappingValue(holder, keyVars); vars != nil && vars.Kind == yaml.MappingNode {
				if v := mappingValue(vars, name); v != nil && v.Kind == yaml.ScalarNode {
					return v.Value
				}
			}
		}
		return ref
	})
	return templateSpan.ReplaceAllString(text, unresolved)
}

// scriptRemovals is what the simple commands of a script remove by a literal name. A script bash
// cannot parse gives none.
func scriptRemovals(text string) []removal {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(probeexit.JinjaAsWords(text)), "")
	if err != nil {
		return nil
	}
	var gone []removal
	syntax.Walk(file, func(node syntax.Node) bool {
		if call, ok := node.(*syntax.CallExpr); ok {
			words := make([]string, 0, len(call.Args))
			for _, w := range call.Args {
				words = append(words, wordText(w))
			}
			gone = append(gone, commandRemovals(words)...)
		}
		return true
	})
	return gone
}

// commandRemovals is what one simple command removes by a literal name; a shell's -c script is
// read as a script.
func commandRemovals(words []string) []removal {
	cmd := verbWords(commandWords(words))
	if len(cmd) < 2 {
		return nil
	}
	if shells[cmd[0]] {
		for i, w := range cmd[1:] {
			if strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "--") && strings.HasSuffix(w, "c") && i+2 < len(cmd) {
				return scriptRemovals(cmd[i+2])
			}
		}
		return nil
	}
	kind, rest := removalVerb(cmd)
	if kind == "" {
		return nil
	}
	if removesAll(rest) && !labelAsked.MatchString(strings.Join(rest, " ")) {
		return []removal{{kind: kind}}
	}
	var gone []removal
	for len(rest) > 0 {
		if rest = removalOptions.skip(rest); len(rest) == 0 {
			break
		}
		if isLiteralName(rest[0]) {
			gone = append(gone, removal{kind: kind, name: rest[0]})
		}
		rest = rest[1:]
	}
	return gone
}

// removesAll is whether a removal's words hold --all, and not as another option's value.
func removesAll(words []string) bool {
	for i, w := range words {
		if w == "--" {
			return false
		}
		if everyOne.MatchString(w) && (i == 0 || !removalOptions.takesValue(words[i-1])) {
			return true
		}
	}
	return false
}

// removalVerb is what a command removes and its words after the verb; "" for any other command.
func removalVerb(cmd []string) (string, []string) {
	switch cmd[0] {
	case "distrobox-rm":
		return "container", cmd[1:]
	case "distrobox":
		if cmd[1] == "rm" {
			return "container", cmd[2:]
		}
	case "podman", "docker", "nerdctl", "toolbox":
		if kind := removalVerbs[cmd[1]]; kind != "" {
			return kind, cmd[2:]
		}
		if len(cmd) > 2 {
			if kind := removalVerbs[cmd[1]+" "+cmd[2]]; kind != "" {
				return kind, cmd[3:]
			}
		}
	}
	return "", nil
}

// isLiteralName is whether a word is a name the file itself writes: no template, no shell value.
func isLiteralName(word string) bool {
	return word != "" && !strings.Contains(word, unresolved) && !strings.ContainsAny(word, "$<{")
}
