package ansible

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The probe-failure-permits rule (CLAUDE/QA.md, "probe-failure-permits"; issue #640). A probe
// run with failed_when: false or ignore_errors answers "I could not tell" when it fails, yet a
// when: whose top-level or holds a failure test on it treats that answer as one of the safe
// ones, so the task it gates runs exactly when the play knows least. play-podman ran podman
// system migrate, which stops every rootless container, when podman ps had failed or listed
// nothing.
//
// The rule reports a task, in a play's pre_tasks, tasks and post_tasks (blocks, rescues and
// always opened) or in a task list outside a play, that stops, removes or resets live state,
// whose own when: or an enclosing block's has, in a top-level or of one of its conditions, a
// failure test (failureTestPattern) on a register that a task of the same file probes with
// failed_when: false or ignore_errors, or that only another file registers and probes. Live
// state: a command or shell that stopsLiveCommand matches; a module whose state stopModules
// lists, a unit masked, or a reboot. Not reported: a failure test alone or in an and (a
// reaction to a known failure, not a failure read as "nothing found"); a gated task that
// installs, starts or reports; a package removal (reinstallable, no live state).

// ruleProbeFailurePermits is the rule ID, printed with every finding and the anchor of its section.
const ruleProbeFailurePermits = "probe-failure-permits"

// stopsLiveCommand is a command line that stops, removes or resets running work or data, by a
// tool's own verb: a container engine's stop, kill, removal, prune or reset of any object; a
// signal to a process (not kill -0, which only asks); a systemctl verb that stops, masks or
// reboots, flags allowed before it; a libvirt domain or LXC container stopped or deleted; a
// distrobox or toolbox container removed or stopped.
var stopsLiveCommand = regexp.MustCompile(
	`\b(?:(?:podman|docker|nerdctl)(?:\s+compose)?|(?:podman|docker)-compose)\s+(?:system\s+(?:migrate|reset|prune)|` +
		`(?:(?:container|pod|volume|image|network|machine|secret)\s+)?(?:stop|kill|restart|rm|rmi|prune|down|reset))\b|` +
		`\b(?:pkill|killall)\b|\bkill\s+(?:-s\s+\S+\s+|-[1-9A-Za-z]\S*\s+)*[0-9$%"'{]|` +
		`\bsystemctl\s+(?:-\S+\s+)*(?:stop|kill|restart|try-restart|reload-or-restart|disable|mask|isolate|` +
		`reboot|poweroff|halt|kexec)\b|` +
		`\bvirsh\s+(?:destroy|undefine|shutdown|reboot|reset)\b|\blxc\s+(?:stop|delete|restart)\b|` +
		`\blxc-(?:stop|destroy)\b|\b(?:distrobox|toolbox)\s+(?:-\S+\s+)*(?:rm|stop|kill)\b`)

// stopsLiveScript is whether a command or shell task's text stops, removes or resets live
// state: a tool verb stopsLiveCommand names, or a simple command of the script, or of a script
// it hands to a shell, a trap, eval, ssh or a substitution, whose command word halts the machine
// or removes a path that is not the play's own temporary file.
func stopsLiveScript(text string) bool {
	if stopsLiveCommand.MatchString(text) {
		return true
	}
	commands, nested := lexScript(text)
	for _, words := range commands {
		if simpleCommandStopsLive(commandWords(words)) {
			return true
		}
	}
	for _, script := range nested {
		if stopsLiveScript(script) {
			return true
		}
	}
	return false
}

// scriptLexer reads a script as the shell does, far enough to find its simple commands and their
// words: quotes removed with their contents kept as one word, a backslash escaping the next
// character (a backslash-newline joins lines), a Jinja expression one word with its spaces
// dropped, a redirection and its target left out, and a control operator, newline, bracket or
// command substitution ending a command. A substitution inside double quotes is kept as a nested
// script.
type scriptLexer struct {
	src      []rune
	i        int
	word     strings.Builder
	inWord   bool
	dropNext bool
	cmd      []string
	commands [][]string
	nested   []string
}

// lexScript is a script's simple commands, each as its words, and the scripts nested in its
// double-quoted strings.
func lexScript(text string) ([][]string, []string) {
	l := &scriptLexer{src: []rune(text)}
	for l.i < len(l.src) {
		l.step()
	}
	l.endCommand()
	return l.commands, l.nested
}

func (l *scriptLexer) peek(n int) rune {
	if l.i+n < len(l.src) {
		return l.src[l.i+n]
	}
	return 0
}

func (l *scriptLexer) step() {
	r := l.src[l.i]
	switch {
	case r == '\\':
		l.escape()
	case r == '\'':
		l.single()
	case r == '"':
		l.double()
	case r == '{' && l.peek(1) == '{':
		l.jinja()
	case r == '>' || r == '<' || r == '&' && l.peek(1) == '>':
		l.redirect()
	case r == '$' && l.peek(1) == '(':
		l.endCommand()
		l.i += 2
	case strings.ContainsRune(";&|()`\n", r):
		l.endCommand()
		l.i++
	case r == ' ' || r == '\t':
		l.endWord()
		l.i++
	default:
		l.add(r)
		l.i++
	}
}

func (l *scriptLexer) add(r rune) {
	l.word.WriteRune(r)
	l.inWord = true
}

func (l *scriptLexer) escape() {
	if next := l.peek(1); next != '\n' && next != 0 {
		l.add(next)
	}
	l.i += 2
}

func (l *scriptLexer) single() {
	l.inWord = true
	l.i++
	for l.i < len(l.src) && l.src[l.i] != '\'' {
		l.add(l.src[l.i])
		l.i++
	}
	l.i++
}

func (l *scriptLexer) double() {
	l.inWord = true
	l.i++
	for l.i < len(l.src) && l.src[l.i] != '"' {
		switch r := l.src[l.i]; {
		case r == '\\' && strings.ContainsRune("\"\\$`", l.peek(1)):
			l.add(l.peek(1))
			l.i += 2
		case r == '$' && l.peek(1) == '(':
			l.nested = append(l.nested, l.until(l.i+2, ')'))
		case r == '`':
			l.nested = append(l.nested, l.until(l.i+1, '`'))
		default:
			l.add(r)
			l.i++
		}
	}
	l.i++
}

// until is the text from start to the closing rune (brackets counted for ')'), leaving the
// lexer past it.
func (l *scriptLexer) until(start int, closing rune) string {
	depth := 0
	j := start
	for ; j < len(l.src); j++ {
		r := l.src[j]
		if r == closing && depth == 0 {
			break
		}
		if closing == ')' && r == '(' {
			depth++
		}
		if closing == ')' && r == ')' {
			depth--
		}
	}
	l.i = j + 1
	return string(l.src[start:min(j, len(l.src))])
}

func (l *scriptLexer) jinja() {
	end := strings.Index(string(l.src[l.i:]), "}}")
	stop := len(l.src)
	if end >= 0 {
		stop = l.i + len([]rune(string(l.src[l.i:])[:end])) + 2
	}
	for _, r := range l.src[l.i:stop] {
		if r != ' ' && r != '\t' {
			l.add(r)
		}
	}
	l.i = stop
}

// redirect leaves out a redirection: a file descriptor number before it, the operator, and its
// target word (none for a duplication such as 2>&1).
func (l *scriptLexer) redirect() {
	if l.inWord && strings.Trim(l.word.String(), "0123456789") == "" {
		l.word.Reset()
		l.inWord = false
	} else {
		l.endWord()
	}
	if l.src[l.i] == '&' {
		l.i++
	}
	for l.i < len(l.src) && (l.src[l.i] == '>' || l.src[l.i] == '<') {
		l.i++
	}
	if l.peek(0) == '|' {
		l.i++
	}
	if l.peek(0) == '&' {
		l.i++
		for l.i < len(l.src) && strings.ContainsRune("0123456789-", l.src[l.i]) {
			l.i++
		}
		return
	}
	l.dropNext = true
}

func (l *scriptLexer) endWord() {
	if !l.inWord {
		return
	}
	if l.dropNext {
		l.dropNext = false
	} else {
		l.cmd = append(l.cmd, l.word.String())
	}
	l.word.Reset()
	l.inWord = false
}

func (l *scriptLexer) endCommand() {
	l.endWord()
	l.dropNext = false
	if len(l.cmd) > 0 {
		l.commands = append(l.commands, l.cmd)
	}
	l.cmd = nil
}

// shellKeywords is each word before a command word that only opens a shell construct.
var shellKeywords = map[string]bool{
	"then": true, "do": true, "else": true, "if": true, "elif": true, "while": true, "until": true,
	"!": true, "{": true,
}

// runner is a command that runs the command after it: its options that take the next word as a
// value, and how many words it takes before the command.
type runner struct {
	valueOptions map[string]bool
	positionals  int
}

// runners is each command that hands on to the command after it.
var runners = map[string]runner{
	"sudo":    {valueOptions: setOf("-u", "-g", "-p", "-C", "-D", "-U", "-r", "-t", "-h")},
	"doas":    {valueOptions: setOf("-u", "-C")},
	"env":     {valueOptions: setOf("-u", "-C", "-S")},
	"nice":    {valueOptions: setOf("-n")},
	"ionice":  {valueOptions: setOf("-c", "-n", "-p", "-P", "-u")},
	"timeout": {valueOptions: setOf("-s", "-k"), positionals: 1},
	"flock":   {valueOptions: setOf("-w", "-E"), positionals: 1},
	"stdbuf":  {valueOptions: setOf("-i", "-o", "-e")},
	"setsid":  {},
	"nohup":   {},
	"exec":    {valueOptions: setOf("-a")},
	"command": {},
	"builtin": {},
	"time":    {},
}

func setOf(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, w := range words {
		set[w] = true
	}
	return set
}

// skip is the words after this runner's options and positional words.
func (r runner) skip(words []string) []string {
	for len(words) > 0 && strings.HasPrefix(words[0], "-") && words[0] != "-" {
		if words[0] == "--" {
			words = words[1:]
			break
		}
		if r.valueOptions[words[0]] && len(words) > 1 {
			words = words[1:]
		}
		words = words[1:]
	}
	for n := r.positionals; n > 0 && len(words) > 0; n-- {
		words = words[1:]
	}
	return words
}

// commandWords is a simple command's words from its command word on, the command word by its
// base name: leading assignments, shell keywords and runners (with their options) dropped.
func commandWords(words []string) []string {
	for len(words) > 0 {
		raw := words[0]
		name := raw[strings.LastIndex(raw, "/")+1:]
		switch r, isRunner := runners[name]; {
		case !strings.HasPrefix(raw, "-") && strings.Contains(raw, "=") && !strings.Contains(raw, "/"):
			words = words[1:]
		case shellKeywords[name]:
			words = words[1:]
		case isRunner:
			words = r.skip(words[1:])
		default:
			return append([]string{name}, words[1:]...)
		}
	}
	return words
}

// shells is each shell whose -c option takes a script.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true}

// shellScript is whether a shell's arguments run, through -c (alone or among other single-letter
// options), a script that stops live state.
func shellScript(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-o" || a == "+o":
			i++
		case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "c"):
			return i+1 < len(args) && stopsLiveScript(args[i+1])
		case !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "+"):
			return false
		}
	}
	return false
}

// sshValueOptions is each ssh option whose value is the next word.
var sshValueOptions = setOf("-b", "-c", "-D", "-E", "-e", "-F", "-I", "-i", "-J", "-L", "-l", "-m",
	"-O", "-o", "-p", "-Q", "-R", "-S", "-W", "-w")

// remoteScript is whether ssh's arguments run, on the remote machine, a command that stops live
// state: the words after the options and the destination.
func remoteScript(args []string) bool {
	args = runner{valueOptions: sshValueOptions, positionals: 1}.skip(args)
	return len(args) > 0 && stopsLiveScript(strings.Join(args, " "))
}

// haltCommands is each command word that reboots, shuts down or halts the machine.
var haltCommands = map[string]bool{"reboot": true, "shutdown": true, "poweroff": true, "halt": true}

// xargsValueOptions is each xargs option whose value is the next word.
var xargsValueOptions = map[string]bool{"-n": true, "-I": true, "-P": true, "-d": true, "-L": true, "-s": true, "-E": true, "-a": true}

// simpleCommandStopsLive is whether one simple command, from its command word on, halts the
// machine or removes a path that is not temporary.
func simpleCommandStopsLive(words []string) bool {
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "rm":
		return anyLivePath(operands(words[1:]))
	case "find":
		return findRemovesLive(words[1:])
	case "xargs":
		rest := words[1:]
		for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
			if xargsValueOptions[rest[0]] && len(rest) > 1 {
				rest = rest[1:]
			}
			rest = rest[1:]
		}
		cmd := commandWords(rest)
		return len(cmd) > 0 && cmd[0] == "rm" || simpleCommandStopsLive(cmd)
	case "trap":
		return len(words) > 1 && stopsLiveScript(words[1])
	case "eval":
		return stopsLiveScript(strings.Join(words[1:], " "))
	case "ssh":
		return remoteScript(words[1:])
	}
	if shells[words[0]] {
		return shellScript(words[1:])
	}
	return haltCommands[words[0]]
}

// operands is the words of a command that are not options.
func operands(args []string) []string {
	var out []string
	optionsEnded := false
	for _, a := range args {
		switch {
		case !optionsEnded && a == "--":
			optionsEnded = true
		case optionsEnded || !strings.HasPrefix(a, "-"):
			out = append(out, a)
		}
	}
	return out
}

// findRemovesLive is whether a find deletes what it finds (-delete, or -exec rm) under a path
// that is not temporary; a find with no path searches the working directory. Its leading
// options (-H, -L, -P, -D with its value, -O<level>) come before the paths.
func findRemovesLive(args []string) bool {
	args = skipFindOptions(args)
	var paths []string
	for len(args) > 0 && !strings.HasPrefix(args[0], "-") && args[0] != "!" && args[0] != "\\(" {
		paths = append(paths, args[0])
		args = args[1:]
	}
	removes := false
	for i, a := range args {
		if a == "-delete" || (a == "-exec" || a == "-execdir" || a == "-ok") && i+1 < len(args) && args[i+1] == "rm" {
			removes = true
		}
	}
	if !removes {
		return false
	}
	return len(paths) == 0 || anyLivePath(paths)
}

// skipFindOptions is find's arguments after its leading options, which come before the paths.
func skipFindOptions(args []string) []string {
	for len(args) > 0 {
		switch a := args[0]; {
		case a == "-D" && len(args) > 1:
			args = args[2:]
		case a == "-H" || a == "-L" || a == "-P" || strings.HasPrefix(a, "-O"):
			args = args[1:]
		default:
			return args
		}
	}
	return args
}

// tempPrefixes is each way a play names its own temporary file, lower-cased: under /tmp or
// /var/tmp, or through a variable or Jinja expression whose name starts with tmp.
var tempPrefixes = []string{"/tmp/", "/var/tmp/", "$tmp", "${tmp", "{{tmp", "{{_tmp"}

// anyLivePath is whether one of the paths is not temporary; no path removes nothing.
func anyLivePath(paths []string) bool {
	for _, p := range paths {
		if !isTempPath(p) {
			return true
		}
	}
	return false
}

// isTempPath is whether a path (a Jinja expression's spaces dropped) names a temporary file:
// under a temporary prefix, and never climbing out of it through a .. segment.
func isTempPath(p string) bool {
	p = strings.ToLower(strings.ReplaceAll(strings.Trim(p, `"'`), " ", ""))
	if p == ".." || strings.HasPrefix(p, "../") || strings.HasSuffix(p, "/..") || strings.Contains(p, "/../") {
		return false
	}
	for _, prefix := range tempPrefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// stopModules is each module whose state can stop or remove live work, with those states.
var stopModules = map[string]map[string]bool{
	"systemd":           {"stopped": true, "restarted": true},
	"systemd_service":   {"stopped": true, "restarted": true},
	"service":           {"stopped": true, "restarted": true},
	"podman_container":  {"absent": true, "stopped": true},
	"docker_container":  {"absent": true, "stopped": true},
	"podman_pod":        {"absent": true, "stopped": true, "killed": true},
	"podman_volume":     {"absent": true},
	"docker_volume":     {"absent": true},
	"podman_image":      {"absent": true},
	"docker_image":      {"absent": true},
	"podman_network":    {"absent": true},
	"docker_network":    {"absent": true},
	"podman_play":       {"absent": true},
	"docker_compose_v2": {"absent": true, "stopped": true, "restarted": true},
	"lxc_container":     {"absent": true, "stopped": true, "restarted": true, "frozen": true},
	"virt":              {"destroyed": true, "shutdown": true, "paused": true},
	"file":              {"absent": true},
}

// alwaysStops is each module that stops live work whatever its arguments.
var alwaysStops = map[string]bool{"reboot": true}

// masksUnit is the modules whose masked: true stops a unit from running.
var masksUnit = map[string]bool{"systemd": true, "systemd_service": true}

// rcFilters is the filters a failure test may pipe a value through without changing what it
// tests: int, bool, and default (d) with any fallback.
const rcFilters = `(?:\s*\|\s*(?:int|bool|default\([^()]*\)|d\([^()]*\)))*`

// failureTestPattern is a failure test on one register, %[1]s being its quoted name and %[2]s
// the rc reference: rc compared above zero or equal to a non-zero code, on either side, rc not
// in [0], a negated rc == 0, or the failed/failure and succeeded/success/successful tests.
const failureTestPattern = `^(?:\(?%[1]s%[2]s` + rcFilters + `\)?\s*` +
	`(?:!=\s*0|>\s*0|>=\s*1|==\s*[1-9][0-9]*|not\s+in\s+\[\s*0\s*\])|` +
	`(?:0\s*(?:!=|<)|1\s*<=|[1-9][0-9]*\s*==)\s*\(?%[1]s%[2]s` + rcFilters + `\)?|` +
	`not\s+\(?\s*%[1]s%[2]s` + rcFilters + `\s*==\s*0\s*\)?|` +
	`%[1]s\s+is\s+(?:failed|failure)|\(?%[1]s\.failed` + rcFilters + `\)?(?:\s*==\s*(?:true|True))?|` +
	`%[1]s\s+is\s+not\s+(?:succeeded|success|successful)|not\s+%[1]s\s+is\s+(?:succeeded|success|successful))$`

// probeFailurePermits returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in document order. elsewhere is the registers other files probe, used for a register
// this file never registers. A file the YAML library cannot parse is a finding.
func probeFailurePermits(rel string, data []byte, elsewhere map[string]bool) []string {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var findings []string
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return findings
		}
		if err != nil {
			line := "1"
			if m := yamlErrorLine.FindStringSubmatch(err.Error()); m != nil {
				line = m[1]
			}
			return append(findings, rel+":"+line+": cannot be parsed as YAML, so its when: conditions cannot be judged: "+err.Error())
		}
		for _, top := range doc.Content {
			findings = append(findings, probeFailureFindings(rel, runTasks(top), elsewhere)...)
		}
	}
}

// fileProbeRegisters is the registers the tasks of one YAML file probe; a file that does not
// parse has none (its parse failure is that file's own finding).
func fileProbeRegisters(data []byte) map[string]bool {
	probes := map[string]bool{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc yaml.Node
		if dec.Decode(&doc) != nil {
			return probes
		}
		for _, top := range doc.Content {
			for reg := range probeRegisters(runTasks(top)) {
				probes[reg] = true
			}
		}
	}
}

// probeRegistersByFile is, for each YAML file the scan reads, the registers its tasks probe.
func probeRegistersByFile(fsys fs.FS, dirs []string) (map[string]map[string]bool, error) {
	byFile := map[string]map[string]bool{}
	for _, dir := range dirs {
		files, err := yamlFiles(fsys, dir, true)
		if err != nil {
			return nil, err
		}
		for _, rel := range files {
			data, err := fs.ReadFile(fsys, rel)
			if err != nil {
				return nil, fmt.Errorf("a file could not be read: %w", err)
			}
			byFile[rel] = fileProbeRegisters(data)
		}
	}
	return byFile, nil
}

// probesElsewhere is the registers that files other than rel probe.
func probesElsewhere(byFile map[string]map[string]bool, rel string) map[string]bool {
	elsewhere := map[string]bool{}
	for file, regs := range byFile {
		if file == rel {
			continue
		}
		for reg := range regs {
			elsewhere[reg] = true
		}
	}
	return elsewhere
}

// probeFailureFindings is the rule's findings among one document's tasks.
func probeFailureFindings(rel string, tasks []uxTask, elsewhere map[string]bool) []string {
	probes := probeRegisters(tasks)
	registered := map[string]bool{}
	for _, t := range tasks {
		if reg := scalarValue(t.node, "register"); reg != "" {
			registered[reg] = true
		}
	}
	for reg := range elsewhere {
		if !registered[reg] {
			probes[reg] = true
		}
	}
	facts := failureFacts(tasks, probes)
	var findings []string
	for _, t := range tasks {
		if !stopsLive(t) {
			continue
		}
		if reg := permittedFailure(t, probes, facts); reg != "" {
			findings = append(findings, rel+":"+t.line()+": "+ruleProbeFailurePermits+": this task stops, removes or "+
				"resets live state, and its when: lets it run when the probe "+reg+" failed, which means the state is "+
				"unknown; fail the play on a failed probe (or make running anyway an explicit opt-in) and gate the task "+
				"on the probe having succeeded")
		}
	}
	return findings
}

// probeRegisters is the registers of the tasks that run as probes: failed_when false, or
// ignore_errors true.
func probeRegisters(tasks []uxTask) map[string]bool {
	probes := map[string]bool{}
	for _, t := range tasks {
		reg := scalarValue(t.node, "register")
		if reg == "" {
			continue
		}
		fw := mappingValue(t.node, "failed_when")
		if fw != nil && fw.Kind == yaml.ScalarNode {
			if value, plain := boolOf(fw); plain && !value {
				probes[reg] = true
			}
		}
		if ie := mappingValue(t.node, "ignore_errors"); ie != nil && constantTrue(ie) {
			probes[reg] = true
		}
	}
	return probes
}

// failureFacts is each fact a set_fact derives from a probe's failure (a value whose top-level
// or has a failure test on a probe), mapped to that probe: the fact is true when the probe
// failed, so a when: that needs it true lets the failure through.
func failureFacts(tasks []uxTask, probes map[string]bool) map[string]string {
	facts := map[string]string{}
	for _, t := range tasks {
		if t.module != "set_fact" {
			continue
		}
		args := moduleArgs(t.node, t.moduleValue())
		if args == nil || args.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(args.Content); i += 2 {
			value := args.Content[i+1]
			if value.Kind != yaml.ScalarNode {
				continue
			}
			expr := strings.TrimSpace(value.Value)
			expr = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(expr, "{{"), "}}"))
			if reg := orFailure(&yaml.Node{Kind: yaml.ScalarNode, Value: expr}, probes); reg != "" {
				facts[args.Content[i].Value] = reg
			}
		}
	}
	return facts
}

// factGate is the probe behind a failure fact that a condition needs true (the fact, or the
// fact | bool, as one side of its top-level or or one term of a side's and); "" when none.
func factGate(c *yaml.Node, facts map[string]string) string {
	if c.Kind != yaml.ScalarNode || len(facts) == 0 {
		return ""
	}
	for _, side := range splitTop(normaliseCondition(c.Value), "or") {
		for _, term := range splitTop(normaliseCondition(side), "and") {
			term = strings.TrimSpace(normaliseCondition(term))
			if m := factTerm.FindStringSubmatch(term); m != nil && facts[m[1]] != "" {
				return facts[m[1]]
			}
		}
	}
	return ""
}

// factTerm is a bare variable, or one piped through bool and default (d), which a when: reads
// as true or false.
var factTerm = regexp.MustCompile(`^\(?([A-Za-z_][A-Za-z0-9_]*)(?:\s*\|\s*(?:bool|default\([^()]*\)|d\([^()]*\)))*\)?$`)

// stopsLive is whether a task stops, removes or resets live state.
func stopsLive(t uxTask) bool {
	if t.module == "" || t.moduleKey == nil {
		return false
	}
	if t.module == modCommand || t.module == modShell {
		text := commandText(t.moduleValue())
		if text == "" {
			if args := mappingValue(t.node, "args"); args != nil {
				text = commandText(args)
			}
		}
		return stopsLiveScript(text)
	}
	if alwaysStops[t.module] {
		return true
	}
	args := moduleArgs(t.node, t.moduleValue())
	if masksUnit[t.module] {
		if m := mappingValue(args, "masked"); m != nil && constantTrue(m) {
			return true
		}
	}
	return stopModules[t.module][scalarValue(args, "state")]
}

// permittedFailure is the probe register whose failure the task's own when, or an enclosing
// block's, lets through, as one side of a top-level or or through a failure fact; "" when
// there is none.
func permittedFailure(t uxTask, probes map[string]bool, facts map[string]string) string {
	holders := append(append([]*yaml.Node{}, t.enclosing...), t.node)
	for _, h := range holders {
		w := mappingValue(h, "when")
		if w == nil {
			continue
		}
		conditions := []*yaml.Node{w}
		if w.Kind == yaml.SequenceNode {
			conditions = w.Content
		}
		for _, c := range conditions {
			if reg := orFailure(c, probes); reg != "" {
				return reg
			}
			if reg := factGate(c, facts); reg != "" {
				return reg
			}
		}
	}
	return ""
}

// orFailure is the probe register one side of a condition's top-level or tests for failure;
// "" when the condition has no such or.
func orFailure(c *yaml.Node, probes map[string]bool) string {
	if c.Kind != yaml.ScalarNode {
		return ""
	}
	sides := splitTop(normaliseCondition(c.Value), "or")
	if len(sides) < 2 {
		return ""
	}
	for _, side := range sides {
		for reg := range probes {
			if failureTestOn(normaliseCondition(side), reg) {
				return reg
			}
		}
	}
	return ""
}

// failureTestOn is whether a normalised condition with no top-level or is a failure test on
// the register reg and nothing else.
func failureTestOn(s, reg string) bool {
	if len(splitTop(s, "and")) > 1 || len(splitTop(s, "or")) > 1 {
		return false
	}
	failed := fmt.Sprintf(failureTestPattern, regexp.QuoteMeta(reg), rcRef)
	return regexp.MustCompile(failed).MatchString(strings.TrimSpace(s))
}
