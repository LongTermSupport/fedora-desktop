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
	"mvdan.cc/sh/v3/syntax"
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

// stopsLiveCommand is a simple command, its words joined from the command word on, that stops,
// removes or resets running work or data by a tool's own verb: a container engine's stop, kill,
// removal, prune or reset of any object; a signal to a process (not kill -0, which only asks); a
// systemctl verb that stops, masks or reboots, flags allowed before it; a libvirt domain or LXC
// container stopped or deleted; a distrobox or toolbox container removed or stopped. It is
// anchored at the command word, so the verb in an argument (echo "podman stop x") is not one.
// It is matched on verbWords, so a tool's options before its verb are already gone.
var stopsLiveCommand = regexp.MustCompile(
	`^(?:(?:podman|docker|nerdctl)(?:\s+compose)?|(?:podman|docker)-compose)\s+(?:system\s+(?:migrate|reset|prune)|` +
		`(?:(?:container|pod|volume|image|network|machine|secret)\s+)?(?:stop|kill|restart|rm|rmi|prune|down|reset))\b|` +
		`^(?:pkill|killall)\b|^kill\s+(?:-s\s*[1-9A-Za-z$"'{]\S*\s+|-[1-9A-KM-Za-km-rt-z]\S*\s+)*(?:--\s+-?)?[0-9$%"'{]|` +
		`^kill\s+(?:-s\s*[1-9A-Za-z$"'{]\S*|-[1-9A-KM-Za-km-rt-z]\S*)\s+(?:--\s+)?-[0-9$%"'{]|` +
		`^systemctl\s+(?:-\S+\s+)*(?:stop|kill|restart|try-restart|reload-or-restart|disable|mask|isolate|` +
		`reboot|poweroff|halt|kexec)\b|` +
		`^virsh\s+(?:destroy|undefine|shutdown|reboot|reset)\b|^(?:lxc|incus)\s+(?:stop|delete|restart)\b|` +
		`^lxc-(?:stop|destroy)\b|^(?:distrobox|toolbox)\s+(?:-\S+\s+)*(?:rm|stop|kill)\b|^distrobox-(?:stop|rm)\b`)

// stopsLiveScript is whether a command or shell task's text stops, removes or resets live
// state: a simple command anywhere in the script parsed as bash (in a list, pipeline, block,
// loop, condition or substitution, or a script handed to a shell, su, a trap, eval, ssh, watch,
// or on a shell's stdin), whose words from the command word on hold a tool verb
// stopsLiveCommand names, or whose command word halts the machine or removes a path that is not
// the play's own temporary file. A script bash cannot parse is judged live: what it runs cannot
// be known, so only the gate side decides.
func stopsLiveScript(text string) bool {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(jinjaAsWords(text)), "")
	if err != nil {
		return true
	}
	live := false
	syntax.Walk(file, func(node syntax.Node) bool {
		if stmt, ok := node.(*syntax.Stmt); ok && !live {
			live = statementStopsLive(stmt)
		}
		return !live
	})
	return live
}

// jinjaOpen is the start of a Jinja expression, statement or comment.
var jinjaOpen = regexp.MustCompile(`\{[{%#]`)

// jinjaClose is the end of each kind of Jinja tag, by its second character.
var jinjaClose = map[byte]string{'{': "}}", '%': "%}", '#': "#}"}

// jinjaAsWords makes each Jinja tag something bash parses, every line kept where it was. A tag
// ends at its close outside a quoted string, so {{ '{{' }} is one tag.
func jinjaAsWords(text string) string {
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

// statementStopsLive is whether one statement's simple command stops live state: a tool verb in
// its words, a halt or removal by its command word, or a script it reads on stdin.
func statementStopsLive(stmt *syntax.Stmt) bool {
	call, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}
	words := make([]string, 0, len(call.Args))
	for _, w := range call.Args {
		words = append(words, wordText(w))
	}
	cmd := commandWords(words)
	if len(cmd) == 0 {
		return false
	}
	if commandStopsLive(cmd) {
		return true
	}
	return stdinScriptStopsLive(stmt, cmd)
}

// stdinScriptStopsLive is whether a command that reads a script on stdin runs one that stops
// live state: a shell with no -c and no script file, or ssh with no remote command or a remote
// shell reading stdin. A heredoc or here-string is judged as the script; a shell fed by a pipe
// or anything else reads a script the rule cannot see, so it is live.
func stdinScriptStopsLive(stmt *syntax.Stmt, cmd []string) bool {
	switch {
	case shells[cmd[0]] && readsStdin(cmd[1:]):
		if script, ok := stdinScript(stmt); ok {
			return stopsLiveScript(script)
		}
		return true
	case cmd[0] == "ssh":
		remote := runner{valueOptions: sshValueOptions, positionals: 1}.skip(cmd[1:])
		if len(remote) == 0 || shells[baseName(remote[0])] && readsStdin(remote[1:]) {
			script, ok := stdinScript(stmt)
			return ok && stopsLiveScript(script)
		}
	}
	return false
}

// stdinScript is the text a statement's heredoc or here-string gives its stdin.
func stdinScript(stmt *syntax.Stmt) (string, bool) {
	for _, r := range stmt.Redirs {
		switch {
		case r.Hdoc != nil:
			return wordText(r.Hdoc), true
		case r.Op == syntax.WordHdoc && r.Word != nil:
			return wordText(r.Word), true
		}
	}
	return "", false
}

// readsStdin is whether a shell's arguments leave it reading its script from stdin: no -c and
// no script file.
func readsStdin(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-o" || a == "+o":
			i++
		case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "c"):
			return false
		case !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "+"):
			return false
		}
	}
	return true
}

// unseenText and unseenFile are what a command and a process substitution become in a word:
// output the rule cannot see, and no temporary path. A command substitution's output is text,
// so a shell given it as its -c script runs an unseen script; a process substitution's is a
// file, so a shell given it as its script file, or . or source given it, does.
const (
	unseenText = "$(?)"
	unseenFile = "<(?)"
)

// wordText is a word as the command receives it, as far as the rule needs: quotes removed, a
// parameter as $name, a command substitution as unseenText, a process substitution as
// unseenFile, and any other expansion as $( ), which is no temporary path.
func wordText(w *syntax.Word) string {
	var b strings.Builder
	writeParts(&b, w.Parts)
	return b.String()
}

func writeParts(b *strings.Builder, parts []syntax.WordPart) {
	for _, part := range parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(unescape(p.Value))
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			writeParts(b, p.Parts)
		case *syntax.ParamExp:
			b.WriteString(paramText(p))
		case *syntax.CmdSubst:
			b.WriteString(unseenText)
		case *syntax.ProcSubst:
			b.WriteString(unseenFile)
		default:
			b.WriteString("$( )")
		}
	}
}

// paramText is a parameter expansion as the rule reads it: $name when it is the bare variable, or
// a default (${tmp:-/tmp}) that is itself a temporary path; any other modifier changes the path
// (${tmp%/*} is its parent, ${tmp:-/} is / when unset), so it is $( ), no temporary path.
func paramText(p *syntax.ParamExp) string {
	plain := p.Slice == nil && p.Repl == nil && p.Index == nil && !p.Length && !p.Excl && !p.Width
	if plain && p.Exp == nil {
		return "$" + p.Param.Value
	}
	isDefault := p.Exp != nil && (p.Exp.Op == syntax.DefaultUnset || p.Exp.Op == syntax.DefaultUnsetOrNull)
	if plain && isDefault && p.Exp.Word != nil && isTempPath(wordText(p.Exp.Word)+"/") {
		return "$" + p.Param.Value
	}
	return "$( )"
}

// unescape is an unquoted literal with its backslashes applied.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	escaped := false
	for _, r := range s {
		if r == '\\' && !escaped {
			escaped = true
			continue
		}
		escaped = false
		b.WriteRune(r)
	}
	return b.String()
}

// shellKeywords is each word before a command word that only opens a shell construct.
var shellKeywords = map[string]bool{
	"then": true, "do": true, "else": true, "if": true, "elif": true, "while": true, "until": true,
	"!": true, "{": true,
}

// runner is a command that runs the command after it: its options that take the next word as a
// value, its short options whose value is optional and only ever attached, and how many words
// it takes before the command.
type runner struct {
	valueOptions    map[string]bool
	attachedOptions map[string]bool
	positionals     int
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
	"taskset": {positionals: 1},
	"chrt":    {positionals: 1},
	"nsenter": {valueOptions: nsenterValueOptions, attachedOptions: nsenterNamespaceOptions},
	"systemd-run": {valueOptions: setOf("-u", "--unit", "-p", "--property", "-E", "--setenv", "-M", "--machine",
		"--uid", "--gid", "--slice", "--description", "-H", "--host", "--working-directory")},
	"pkexec":        {valueOptions: setOf("--user")},
	"runuser":       {valueOptions: setOf("-u", "--user", "-g", "--group", "-G", "--supp-group")},
	"flatpak-spawn": {valueOptions: setOf("--directory", "--env", "--forward-fd")},
}

// nsenterValueOptions is each nsenter option whose value is the next word.
var nsenterValueOptions = setOf("-t", "--target", "-S", "--setuid", "-G", "--setgid")

// nsenterNamespaceOptions is each nsenter namespace option, whose file is optional and only
// ever attached to its letter (-n/proc/1/ns/net).
var nsenterNamespaceOptions = setOf("-m", "-u", "-i", "-n", "-p", "-U", "-C", "-T", "-r", "-w")

// assignment is a word that assigns a shell variable before a command.
var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\+?=`)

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
		if r.takesValue(words[0]) && len(words) > 1 {
			words = words[1:]
		}
		words = words[1:]
	}
	for n := r.positionals; n > 0 && len(words) > 0; n-- {
		words = words[1:]
	}
	return words
}

// takesValue is whether an option word takes the next word as its value: a value option, or a
// group of short flags (-nu) read as getopt reads it, where the first letter that takes a value
// takes the rest of the word (-uroot, -Hhost) and the next word only when it is the last letter.
// A letter whose value is optional and only attached (nsenter -n/path) takes the rest of the
// word and never the next word.
func (r runner) takesValue(option string) bool {
	if r.valueOptions[option] {
		return true
	}
	if strings.HasPrefix(option, "--") || len(option) <= 2 {
		return false
	}
	for i := 1; i < len(option); i++ {
		letter := "-" + option[i:i+1]
		if r.attachedOptions[letter] {
			return false
		}
		if r.valueOptions[letter] {
			return i == len(option)-1
		}
	}
	return false
}

// commandWords is a simple command's words from its command word on, the command word by its
// base name: leading assignments, shell keywords and runners (with their options) dropped. A
// command -v or -V only asks where a command is, so it runs nothing; a flock -c runs a script.
func commandWords(words []string) []string {
	for len(words) > 0 {
		raw := words[0]
		name := baseName(raw)
		r, isRunner := runners[name]
		switch {
		case assignment.MatchString(raw), shellKeywords[name]:
			words = words[1:]
		case name == "command" && len(words) > 1 && (words[1] == "-v" || words[1] == "-V"):
			return nil
		case name == "runuser" && !runuserNamesCommand(words[1:]):
			return append([]string{"su"}, words[1:]...)
		case isRunner:
			words = r.skip(words[1:])
			if name == "flock" && len(words) > 1 && (words[0] == "-c" || words[0] == "--command") {
				return []string{"sh", "-c", words[1]}
			}
		default:
			return append([]string{name}, words[1:]...)
		}
	}
	return words
}

// runuserNamesCommand is whether runuser's arguments name its user with -u or --user, the form
// that runs the words after it as a command; without either, runuser takes su's arguments (a
// user, then -c and a script).
func runuserNamesCommand(args []string) bool {
	for _, a := range args {
		if a == "-u" || a == "--user" || strings.HasPrefix(a, "--user=") {
			return true
		}
	}
	return false
}

// baseName is a command word without its directory.
func baseName(word string) string {
	return word[strings.LastIndex(word, "/")+1:]
}

// watchValueOptions is each watch option whose value is the next word.
var watchValueOptions = setOf("-n", "--interval", "-d", "--differences", "-q", "--equexit")

// suScript is whether su's arguments run, through -c or --command, a script that stops live
// state.
func suScript(args []string) bool {
	for i, a := range args {
		if (a == "-c" || a == "--command") && i+1 < len(args) {
			return stopsLiveScript(args[i+1])
		}
	}
	return false
}

// shells is each shell whose -c option takes a script.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true}

// shellScript is whether a shell's arguments run, through -c (alone or among other single-letter
// options), a script that stops live state, or a script the rule cannot see (a command
// substitution's output as the -c script, a process substitution as the script file), which is
// live as a piped one is.
func shellScript(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-o" || a == "+o":
			i++
		case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "c"):
			return i+1 < len(args) && (args[i+1] == unseenText || stopsLiveScript(args[i+1]))
		case !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "+"):
			return a == unseenFile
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

// commandStopsLive is whether one simple command, from its command word on, stops live state: a
// tool verb stopsLiveCommand names, or what simpleCommandStopsLive judges.
func commandStopsLive(cmd []string) bool {
	return stopsLiveCommand.MatchString(strings.Join(verbWords(cmd), " ")) || simpleCommandStopsLive(cmd)
}

// toolOptions is each tool whose own options can stand between it and the verb
// stopsLiveCommand names, with those of them that take the next word as a value. Any other
// option is read as a flag: an unlisted option that takes a value leaves its value where the
// verb would be, and the verb is missed.
var toolOptions = map[string]runner{
	"podman": {valueOptions: setOf("-c", "--connection", "--url", "--identity", "--log-level", "--module",
		"--db-backend", "--config",
		"--root", "--runroot", "--imagestore", "--storage-driver", "--storage-opt", "--runtime",
		"--runtime-flag", "--conmon", "--cgroup-manager", "--events-backend", "--hooks-dir", "--tmpdir",
		"--network-cmd-path", "--network-config-dir", "--volumepath", "--cdi-spec-dir", "--ssh", "--out")},
	"docker": {valueOptions: setOf("-c", "--context", "-H", "--host", "-l", "--log-level", "--config",
		"--tlscacert", "--tlscert", "--tlskey")},
	"nerdctl": {valueOptions: setOf("-n", "--namespace", "-a", "-H", "--address", "--host", "--snapshotter",
		"--storage-driver", "--cni-path", "--cni-netconfpath", "--data-root", "--cgroup-manager",
		"--hosts-dir", "--host-gateway-ip", "--bridge-ip")},
	"podman-compose": {valueOptions: composeValueOptions},
	"docker-compose": {valueOptions: composeValueOptions},
	"systemctl": {valueOptions: setOf("-t", "--type", "--state", "-p", "--property", "-P", "--what",
		"-s", "--signal", "--kill-whom", "--kill-value", "-H", "--host", "-M", "--machine", "--root",
		"--image", "--image-policy", "-n", "--lines", "-o", "--output", "--job-mode", "--preset-mode",
		"--boot-loader-entry", "--timestamp", "--check-inhibitors", "--reboot-argument", "--message",
		"--when", "--drop-in")},
	"virsh": {valueOptions: setOf("-c", "--connect", "-d", "--debug", "-e", "--escape", "-k",
		"--keepalive-interval", "-K", "--keepalive-count", "-l", "--log")},
	"lxc":     {valueOptions: setOf("--project")},
	"incus":   {valueOptions: setOf("--project")},
	"toolbox": {valueOptions: setOf("--log-level")},
}

// composeValueOptions is each compose option, before its verb, whose value is the next word.
var composeValueOptions = setOf("-f", "--file", "-p", "--project-name", "--env-file", "--profile",
	"--project-directory", "--ansi", "--parallel", "--progress", "--podman-path", "--podman-args",
	"--pod-args", "--in-pod", "--podman-pull-args", "--podman-push-args", "--podman-build-args",
	"--podman-inspect-args", "--podman-run-args", "--podman-start-args", "--podman-stop-args",
	"--podman-rm-args", "--podman-volume-args")

// composeEngines is each container engine whose compose verb takes the compose options.
var composeEngines = map[string]bool{"podman": true, "docker": true, "nerdctl": true}

// verbWords is a simple command's words with the tool's own options before its verb dropped
// (and compose's, after an engine's compose), so the verb stands straight after the tool.
func verbWords(cmd []string) []string {
	if len(cmd) == 0 {
		return cmd
	}
	r, ok := toolOptions[cmd[0]]
	if !ok {
		return cmd
	}
	rest := r.skip(cmd[1:])
	if composeEngines[cmd[0]] && len(rest) > 0 && rest[0] == "compose" {
		rest = append([]string{"compose"}, runner{valueOptions: composeValueOptions}.skip(rest[1:])...)
	}
	return append([]string{cmd[0]}, rest...)
}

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
		return len(cmd) > 0 && cmd[0] == "rm" || commandStopsLive(cmd)
	case "trap":
		return len(words) > 1 && stopsLiveScript(words[1])
	case "eval":
		return stopsLiveScript(strings.Join(words[1:], " "))
	case "ssh":
		return remoteScript(words[1:])
	case "su":
		return suScript(words[1:])
	case "watch":
		rest := runner{valueOptions: watchValueOptions}.skip(words[1:])
		return len(rest) > 0 && stopsLiveScript(strings.Join(rest, " "))
	case ".", "source":
		return len(words) > 1 && words[1] == unseenFile
	}
	if shells[words[0]] {
		return shellScript(words[1:])
	}
	return haltCommands[words[0]]
}

// execCommand is the command a find -exec runs: its words up to the ; or + that ends it.
func execCommand(args []string) []string {
	for i, a := range args {
		if a == ";" || a == "+" {
			return args[:i]
		}
	}
	return args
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
		execs := (a == "-exec" || a == "-execdir" || a == "-ok") && i+1 < len(args)
		if a == "-delete" || execs && baseName(args[i+1]) == "rm" {
			removes = true
		} else if execs && commandStopsLive(commandWords(execCommand(args[i+1:]))) {
			return true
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
// /var/tmp (a Jinja expression named tmp… reaches here as /tmp/J, from jinjaAsWords), or through
// a variable whose name starts with tmp.
var tempPrefixes = []string{"/tmp/", "/var/tmp/", "$tmp", "$_tmp"}

// anyLivePath is whether one of the paths is not temporary; no path removes nothing.
func anyLivePath(paths []string) bool {
	for _, p := range paths {
		if !isTempPath(p) {
			return true
		}
	}
	return false
}

// braceList is a bash brace expansion, a list or a range, which makes one word several paths.
var braceList = regexp.MustCompile(`\{[^{}]*(?:,|\.\.)[^{}]*\}`)

// isTempPath is whether a path (a Jinja expression's spaces dropped) names a temporary file:
// under a temporary prefix, never climbing out of it through a .. segment, and not a brace list.
func isTempPath(p string) bool {
	p = strings.ToLower(strings.ReplaceAll(strings.Trim(p, `"'`), " ", ""))
	if p == ".." || strings.HasPrefix(p, "../") || strings.HasSuffix(p, "/..") || strings.Contains(p, "/../") ||
		braceList.MatchString(p) {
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
			findings = append(findings, probeFailureFindings(rel, ruleTasks(top), elsewhere)...)
		}
	}
}

// ruleTasks is every task the rule judges in one YAML document: runTasks's, and each play's
// handlers, which run on notify and carry the same hazard when a failed probe gates them.
func ruleTasks(top *yaml.Node) []uxTask {
	tasks := runTasks(top)
	if top.Kind != yaml.SequenceNode {
		return tasks
	}
	for _, item := range top.Content {
		if item.Kind == yaml.MappingNode && mappingValue(item, "hosts") != nil {
			flattenUnder(mappingValue(item, keyHandlers), item, false, &tasks)
		}
	}
	return tasks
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
			for reg := range probeRegisters(ruleTasks(top)) {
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

// argvWords is a command task's argv list, which Ansible runs as given with no shell, or nil.
func argvWords(t uxTask) []string {
	for _, v := range []*yaml.Node{t.moduleValue(), mappingValue(t.node, "args")} {
		if v == nil || v.Kind != yaml.MappingNode {
			continue
		}
		if argv := mappingValue(v, "argv"); argv != nil && argv.Kind == yaml.SequenceNode {
			words := make([]string, 0, len(argv.Content))
			for _, w := range argv.Content {
				words = append(words, w.Value)
			}
			return words
		}
	}
	return nil
}

// stopsLive is whether a task stops, removes or resets live state.
func stopsLive(t uxTask) bool {
	if t.module == "" || t.moduleKey == nil {
		return false
	}
	if t.module == modCommand || t.module == modShell {
		if words := argvWords(t); words != nil {
			return commandStopsLive(commandWords(words))
		}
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
