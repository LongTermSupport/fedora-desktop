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
// Evidence is a condition that reads a label, or the register of an earlier task of the file that
// asks for a label or is a stat of a file. A probe that asks only whether the name exists is none.

// ruleNamedRemoval is the rule ID, printed with every finding and the anchor of its section.
const ruleNamedRemoval = "container-removed-by-name"

// removalModules are the modules that remove a container, image or volume, each with what it
// removes; every one but alwaysRemoves does so with state: absent.
var removalModules = map[string]string{
	"podman_container": "container", "docker_container": "container",
	"podman_image": "image", "docker_image": "image", alwaysRemoves: "image",
	"podman_volume": "volume", "docker_volume": "volume",
}

// alwaysRemoves is the module that takes no state: it only removes.
const alwaysRemoves = "docker_image_remove"

// removalVerbs is each engine's words that remove something, with what they remove.
var removalVerbs = map[string]string{
	"rm": "container", "rmi": "image", "container rm": "container", "image rm": "image", "volume rm": "volume",
	"container remove": "container", "image remove": "image", "volume remove": "volume",
}

// removalOptions is the options of those verbs that take the next word as a value.
var removalOptions = runner{valueOptions: setOf("-t", "--time", "--timeout", "--filter", "--cidfile", "--depend-on")}

// engineVar is a template naming the container engine, such as {{ container_engine }}.
var engineVar = regexp.MustCompile(`\{\{\s*\w*engine\w*\s*\}\}`)

// plainVar is a template that is one variable and nothing else.
var plainVar = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// labelRead is a look at a label.
var labelRead = regexp.MustCompile(`(?i)label`)

// unresolved stands in a word for a template the rule cannot resolve: such a name is not literal.
const unresolved = "UNRESOLVED_TEMPLATE"

// removal is one thing a task removes by name.
type removal struct{ kind, name string }

// removedByName returns the rule's findings of one YAML file, "<rel>:<line>: <rule>: <why>", in
// document order. A file the YAML library cannot parse is skipped: command-always-changed
// reports it.
func removedByName(rel string, data []byte) []string {
	var findings []string
	for _, doc := range parsedDocs(data) {
		evidence := map[string]bool{}
		for _, top := range doc.Content {
			for _, t := range runTasks(top) {
				if gone := removals(t); len(gone) > 0 && !provesOwnership(t, evidence) {
					findings = append(findings, rel+":"+t.line()+": "+ruleNamedRemoval+": removes the "+gone[0].kind+" "+
						strconv.Quote(gone[0].name)+" for its name alone, which may be the person's own; remove it only when "+
						"a label, or a stat of a file only this repository's install writes, shows this repository made it")
				}
				if reg := scalarValue(t.node, "register"); reg != "" {
					evidence[reg] = asksWhoMadeIt(t)
				}
			}
		}
	}
	return findings
}

// asksWhoMadeIt is whether a task's result can show who made a thing: a stat, or a look at labels.
func asksWhoMadeIt(t uxTask) bool {
	if t.module == "stat" {
		return true
	}
	if t.module != modCommand && t.module != modShell {
		return false
	}
	return labelRead.MatchString(taskCommand(t)) || labelRead.MatchString(strings.Join(argvWords(t), " "))
}

// provesOwnership is whether a condition the task runs under reads evidence or a label.
func provesOwnership(t uxTask, evidence map[string]bool) bool {
	when := nodeText(mappingValue(t.node, "when"))
	for _, outer := range t.enclosing {
		when += "\n" + nodeText(mappingValue(outer, "when"))
	}
	proven := map[string]bool{}
	for reg, shows := range evidence {
		if shows {
			proven[reg] = true
		}
	}
	return labelRead.MatchString(when) || readsAny(when, proven)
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
