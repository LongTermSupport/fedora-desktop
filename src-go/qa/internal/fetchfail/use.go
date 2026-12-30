package fetchfail

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// commandDir is a directory whose files are run or read as the system's own.
// So is a file of the user's that a login, a shell or the session reads by itself.
var commandDir = regexp.MustCompile(`^/(usr|etc|opt)/|/s?bin/` +
	`|/\.(bashrc|bash_profile|bash_login|bash_logout|bash_aliases|profile|xprofile|xinitrc|xsession)$` +
	`|/\.(zshrc|zshenv|zprofile|zlogin|zlogout)$|/\.ssh/(authorized_keys2?|rc)$` +
	`|/\.config/(fish|systemd/user|autostart|environment\.d)/|/\.local/share/systemd/user/`)

// useOf is what runs or installs the output of a curl, or nothing.
func (s script) useOf(curl command) string {
	files := s.outputFiles(curl.args)
	if len(files) == 0 || slices.Contains(files, "-") {
		if use := s.useOfStdout(curl); use != "" {
			return use
		}
	}
	return s.useOfFiles(files, curl)
}

// outputFiles are the names the files have that curl's own options write.
func (s script) outputFiles(args []string) []string {
	dir := ""
	if at := slices.Index(args, "--output-dir"); at >= 0 && at+1 < len(args) {
		dir = args[at+1]
	}
	var files []string
	saved := func(name string) {
		if name != "-" && dir != "" {
			name = path.Join(dir, name)
		}
		files = append(files, name)
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		option, value := outputOption(arg)
		switch {
		case option == 'O':
			files = append(files, s.remoteNames(args, dir)...)
		case option == 'o' && value != "":
			saved(value)
		case option == 'o' && i+1 < len(args):
			saved(args[i+1])
		}
		if takesNext(arg, valueLetters, []string{"--output"}) {
			i++
		}
	}
	return files
}

// outputOption is the option in a word that names curl's output, o or O, and the name joined to it.
func outputOption(arg string) (byte, string) {
	if joined, ok := strings.CutPrefix(arg, "--output="); ok {
		return 'o', joined
	}
	switch {
	case arg == "--output":
		return 'o', ""
	case arg == "--remote-name" || arg == "--remote-name-all":
		return 'O', ""
	case len(arg) < 2 || arg[0] != '-' || arg[1] == '-':
		return 0, ""
	}
	at := strings.IndexAny(arg, valueLetters+"O")
	if at < 0 {
		return 0, ""
	}
	return arg[at], arg[at+1:]
}

// remoteNames are the names a script can give the file curl -O writes: the last part of the
// address, and what cuts it from the variable that holds the address. The first stands for a name
// nothing here can read, so the list is never empty.
func (s script) remoteNames(args []string, dir string) []string {
	names := []string{path.Join(dir, "(the remote name)")}
	for _, arg := range args {
		if address := s.expand(arg); strings.Contains(address, "://") {
			names = append(names, path.Join(dir, path.Base(address)))
		}
		if name, ok := strings.CutPrefix(arg, "$"); ok {
			names = append(names, "${"+name+"##*/}", "$(basename $"+name+")")
		}
	}
	return names
}

// useOfStdout follows a command's stdout outwards through what stands around it.
func (s script) useOfStdout(c command) string {
	for i := len(c.around) - 1; i >= 0; i-- {
		switch n := c.around[i].(type) {
		case *syntax.Stmt:
			if file, ok := redirected(n); ok {
				return s.useOfFile(file, c)
			}
		case *syntax.BinaryCmd:
			if isPipe(n) && i+1 < len(c.around) && c.around[i+1] == n.X {
				if slices.ContainsFunc(n.Y.Redirs, givesStdin) {
					return ""
				}
				return s.readBy(n.Y)
			}
		case *syntax.CmdSubst, *syntax.ProcSubst:
			return s.useOfSubstitution(n, c.around[:i], c)
		case *syntax.FuncDecl:
			return ""
		}
	}
	if s.outerStdout != nil {
		return s.outerStdout()
	}
	return ""
}

func isPipe(n *syntax.BinaryCmd) bool { return n.Op == syntax.Pipe || n.Op == syntax.PipeAll }

// writes are the redirections that send stdout to a file.
var writes = []syntax.RedirOperator{
	syntax.RdrOut, syntax.AppOut, syntax.RdrClob, syntax.AppClob,
	syntax.RdrAll, syntax.AppAll, syntax.RdrAllClob, syntax.AppAllClob,
}

// redirected is the file a statement's stdout goes to.
func redirected(stmt *syntax.Stmt) (string, bool) {
	for _, r := range stmt.Redirs {
		if (r.N == nil || r.N.Value == "1") && slices.Contains(writes, r.Op) {
			return plain(r.Word), true
		}
	}
	return "", false
}

// texts are the redirections that give a statement a text of the script's as its stdin.
var texts = []syntax.RedirOperator{syntax.Hdoc, syntax.DashHdoc, syntax.WordHdoc}

// givesStdin is a redirection of a statement's stdin.
func givesStdin(r *syntax.Redirect) bool {
	return (r.N == nil || r.N.Value == "0") && (r.Op == syntax.RdrIn || slices.Contains(texts, r.Op))
}

// readBy is what a statement does with what it reads on its stdin.
func (s script) readBy(stmt *syntax.Stmt) string {
	for _, c := range s.commands {
		if c.fed || !readsStdinOf(stmt, c) || readsOnlyFiles(c) {
			continue
		}
		if runsStdin(c) {
			return c.String()
		}
		if use := s.usePassedOn(c); use != "" {
			return use
		}
		if use := s.useInText(c); use != "" {
			return use
		}
	}
	return ""
}

// useInText is the use a shell's own text makes of the shell's stdin.
func (s script) useInText(c command) string {
	if s.hops++; s.hops > maxDepth {
		return ""
	}
	inner, file, _, ok := s.inside(c)
	if !ok {
		return ""
	}
	return inner.readByAny(file.Stmts)
}

func (s script) readByAny(stmts []*syntax.Stmt) string {
	for _, stmt := range stmts {
		if use := s.readBy(stmt); use != "" {
			return use
		}
	}
	return ""
}

// readsOnlyFiles is a cat or a dd that is given files and not its stdin among them.
func readsOnlyFiles(c command) bool {
	if c.name == "dd" {
		return len(operand(c, "if=")) > 0
	}
	return c.name == "cat" && namesOnlyFiles(c.args)
}

// operand is the file a dd is given by this word.
func operand(c command, word string) []string {
	for _, arg := range c.args {
		if name, ok := strings.CutPrefix(arg, word); ok && c.name == "dd" {
			return []string{name}
		}
	}
	return nil
}

func namesOnlyFiles(args []string) bool {
	files := false
	for _, arg := range args {
		if arg == "-" || slices.Contains(stdinPaths, arg) {
			return false
		}
		files = files || !strings.HasPrefix(arg, "-")
	}
	return files
}

// readsStdinOf is a command inside the statement that has the statement's own stdin: a subshell, a
// group and a substitution hand it on, a pipe and a redirection inside give another.
func readsStdinOf(stmt *syntax.Stmt, c command) bool {
	at := slices.Index(c.around, syntax.Node(stmt))
	if at < 0 {
		return false
	}
	for i, n := range c.around[at+1:] {
		switch n := n.(type) {
		case *syntax.BinaryCmd:
			if isPipe(n) && c.around[at+i+2] == n.Y {
				return false
			}
		case *syntax.Stmt:
			if slices.ContainsFunc(n.Redirs, givesStdin) {
				return false
			}
		case *syntax.FuncDecl:
			return false
		}
	}
	return true
}

// usePassedOn is the use of what a command that hands its text on writes.
func (s script) usePassedOn(c command) string {
	if s.hops++; s.hops > maxDepth {
		return ""
	}
	var files []string
	switch {
	case slices.Contains(readers, c.name):
		for _, name := range variablesRead(c) {
			if use := s.useOfVariable("$"+name, c); use != "" {
				return use
			}
		}
		return ""
	case c.name == "tee" || c.name == "sponge":
		files = c.args
	case c.name == "dd":
		files = operand(c, "of=")
	case slices.Contains(placers, c.name):
		return s.useOfFiles(placed(c), c)
	case slices.Contains(filters, c.name):
		files = writtenBy(c.args)
	default:
		return ""
	}
	if use := s.useOfFiles(files, c); use != "" {
		return use
	}
	return s.useOfStdout(c)
}

// variablesRead are the variables read or mapfile fills.
func variablesRead(c command) []string {
	names := []string{"REPLY", "MAPFILE"}
	valued := "dinNptu"
	if c.name != "read" {
		valued = "CcdnOsu"
	}
	for i := 0; i < len(c.args); i++ {
		if takesNext(c.args[i], valued, nil) {
			i++
		} else if !strings.HasPrefix(c.args[i], "-") {
			names = append(names, c.args[i])
		}
	}
	return names
}

// placed are the names a copied, moved or linked file has: the target, and its own name in it.
func placed(c command) []string {
	words := slices.DeleteFunc(slices.Clone(c.args), func(w string) bool { return strings.HasPrefix(w, "-") })
	if len(words) == 0 {
		return nil
	}
	dir := words[len(words)-1]
	if at := slices.IndexFunc(c.args, func(w string) bool { return w == "-t" || w == "--target-directory" }); at >= 0 && at+1 < len(c.args) {
		dir = c.args[at+1]
	}
	names := []string{dir}
	for _, w := range words {
		if w != dir {
			names = append(names, path.Join(dir, path.Base(w)))
		}
	}
	return names
}

// writtenBy is the file a filter's own option names for its output.
func writtenBy(args []string) []string {
	for i, arg := range args {
		if name, ok := strings.CutPrefix(arg, "--output="); ok {
			return []string{name}
		}
		if (arg == "-o" || arg == "--output") && i+1 < len(args) {
			return args[i+1 : i+2]
		}
	}
	return nil
}

// useOfSubstitution is what runs or unpacks a substitution, by what stands around it: the command
// it is a word of, the statement it is the stdin of, or one given the variable that holds it.
func (s script) useOfSubstitution(sub syntax.Node, around []syntax.Node, from command) string {
	for i := len(around) - 1; i > 0; i-- {
		switch n := around[i].(type) {
		case *syntax.CallExpr:
			at := slices.IndexFunc(s.commands, func(c command) bool { return c.call == n })
			if at < 0 {
				return ""
			}
			return s.useOfWord(sub, s.commands[at])
		case *syntax.Assign:
			if n.Name == nil {
				return ""
			}
			return s.useOfVariable("$"+n.Name.Value, from)
		case *syntax.WordIter:
			return s.useOfVariable("$"+n.Name.Value, from)
		case *syntax.Redirect:
			if stmt, ok := around[i-1].(*syntax.Stmt); ok && givesStdin(n) {
				return s.readBy(stmt)
			}
			return ""
		case *syntax.Stmt:
			return ""
		}
	}
	return ""
}

// useOfWord is what a command does with a substitution that is one of its words.
func (s script) useOfWord(sub syntax.Node, c command) string {
	if _, ok := sub.(*syntax.CmdSubst); ok {
		switch {
		case runsText(c, ""):
			return c.String()
		case slices.Contains(printers, c.name):
			return s.useOfStdout(c)
		}
		return ""
	}
	at := slices.IndexFunc(c.args, func(arg string) bool { return strings.HasPrefix(arg, "<(") })
	if at >= 0 && runsArgument(c, at) {
		return c.String()
	}
	return s.usePassedOn(c)
}

var wordStart = regexp.MustCompile(`^\w`)

// mentions is a word that holds the variable, and not only a longer name.
func mentions(word, name string) bool {
	return holdsName(word, name) || strings.HasPrefix(name, "$") && holdsName(word, "${"+name[1:])
}

func holdsName(word, name string) bool {
	for rest := word; ; {
		at := strings.Index(rest, name)
		if at < 0 {
			return false
		}
		rest = rest[at+len(name):]
		if !wordStart.MatchString(rest) {
			return true
		}
	}
}

// after is a command that stands after another or is run after it.
func (s script) after(c, from command) bool { return c.line >= from.line || s.ranAfter(c, from) }

func (s script) ranAfter(c, from command) bool {
	earlier := s.runsOf(from.place(), 0)
	return slices.ContainsFunc(s.runsOf(c.place(), 0), func(r run) bool {
		return slices.ContainsFunc(earlier, func(e run) bool { return slices.Compare(e.path, r.path) < 0 })
	})
}

func (s script) useOfVariable(name string, from command) string {
	holds := func(word string) bool { return mentions(word, name) }
	for _, c := range s.commands {
		if !s.after(c, from) {
			continue
		}
		if c.path == name || runsText(c, name) || slices.ContainsFunc(c.texts, holds) && runsStdin(c) {
			return c.String()
		}
		if slices.Contains(printers, c.name) && slices.ContainsFunc(c.args, holds) {
			if use := s.useOfStdout(c); use != "" {
				return use
			}
		}
	}
	return ""
}

// executable is a mode that makes a file a command.
var executable = regexp.MustCompile(`^([ugoa]*\+[rwX]*x|0?[1357][0-7]{2}|0?[0-7][1357][0-7]|0?[0-7]{2}[1357])`)

// parameter is one of a function's or a script's own.
var parameter = regexp.MustCompile(`\$\{?[0-9@*]`)

// useOfFiles is the first use of a file that has one of these names; an option is no name.
func (s script) useOfFiles(files []string, from command) string {
	for _, file := range files {
		if strings.HasPrefix(file, "-") {
			continue
		}
		if use := s.useOfFile(file, from); use != "" {
			return use
		}
	}
	return ""
}

// useOfFile is the first command after the download that runs or installs the file. A function's
// own parameter means that file only inside the function.
func (s script) useOfFile(file string, from command) string {
	if file == "" || file == "/dev/null" {
		return ""
	}
	if sink, ok := s.sinks[file]; ok {
		return s.readByAny(sink.Stmts)
	}
	if commandDir.MatchString(s.expand(file)) {
		return "written to " + file
	}
	local := parameter.MatchString(file)
	for _, c := range s.commands {
		if !s.after(c, from) || local && c.in != from.in || s.guarded(file, from, c) {
			continue
		}
		if s.usesFile(c, file) {
			return c.String()
		}
		if readsFile(c, file) {
			if use := s.usePassedOn(c); use != "" {
				return use
			}
		}
	}
	if s.outer != nil && !local {
		return s.outer(file)
	}
	return ""
}

func sameFile(a, b string) bool { return strings.TrimPrefix(a, "./") == strings.TrimPrefix(b, "./") }

// readsFile is a command given the file to read, as its input or by name, and not as the file its
// own option writes.
func readsFile(c command, file string) bool {
	is := func(word string) bool { return sameFile(word, file) }
	return is(c.input) || slices.ContainsFunc(operand(c, "if="), is) || slices.ContainsFunc(c.args, is) && !slices.ContainsFunc(writtenBy(c.args), is)
}

func (s script) usesFile(c command, file string) bool {
	is := func(word string) bool { return sameFile(word, file) }
	if files, _ := orders(c); is(c.path) || is(c.input) && runsStdin(c) || slices.ContainsFunc(files, is) {
		return true
	}
	at := slices.IndexFunc(c.args, is)
	if at < 0 {
		return false
	}
	switch {
	case c.name == "chmod":
		return executable.MatchString(c.args[0])
	case c.name == "install":
		return at < len(c.args)-1
	case slices.Contains(placers, c.name):
		// A name the script spells out, or one beside the first, is followed as the file itself is.
		target := c.args[len(c.args)-1]
		return at < len(c.args)-1 && path.Dir(file) != path.Dir(target) && strings.Contains(s.expand(target), "$")
	}
	return runsArgument(c, at)
}
