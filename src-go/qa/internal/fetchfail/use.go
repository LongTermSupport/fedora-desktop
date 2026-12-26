package fetchfail

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// commandDir is a directory whose files are run or read as the system's own.
var commandDir = regexp.MustCompile(`^/(usr|etc|opt)/|/s?bin/`)

// useOf is what runs or installs the output of a curl, or nothing.
func (s script) useOf(curl command) string {
	files := s.outputFiles(curl.args)
	if len(files) == 0 || files[0] == "-" {
		return s.useOfStdout(curl)
	}
	return s.useOfFiles(files, curl)
}

// outputFiles are the names the file has that curl's own options write.
func (s script) outputFiles(args []string) []string {
	for i, arg := range args {
		if name, ok := strings.CutPrefix(arg, "--output="); ok {
			return []string{name}
		}
		if arg == "--remote-name" {
			return s.remoteNames(args)
		}
		if arg == "--output" && i+1 < len(args) {
			return args[i+1 : i+2]
		}
		if len(arg) < 2 || arg[0] != '-' || arg[1] == '-' {
			continue
		}
		at := strings.IndexAny(arg, valueLetters+"O")
		switch {
		case at < 0:
		case arg[at] == 'O':
			return s.remoteNames(args)
		case arg[at] == 'o' && at+1 < len(arg):
			return []string{arg[at+1:]}
		case arg[at] == 'o' && i+1 < len(args):
			return args[i+1 : i+2]
		}
	}
	return nil
}

// remoteNames are the names a script can give the file curl -O writes: the last part of the
// address, and what cuts it from the variable that holds the address. The first stands for a name
// nothing here can read, so the list is never empty.
func (s script) remoteNames(args []string) []string {
	dir := ""
	if at := slices.Index(args, "--output-dir"); at >= 0 && at+1 < len(args) {
		dir = args[at+1]
	}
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
		if !readsStdinOf(stmt, c) || c.name == "cat" && readsOnlyFiles(c.args) {
			continue
		}
		if runsStdin(c) {
			return c.String()
		}
		if use := s.usePassedOn(c); use != "" {
			return use
		}
	}
	return ""
}

// readsOnlyFiles is a cat that is given files and not its stdin among them.
func readsOnlyFiles(args []string) bool {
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
	case c.name == "tee":
		files = c.args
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

func (s script) useOfVariable(name string, from command) string {
	holds := func(word string) bool { return mentions(word, name) }
	for _, c := range s.commands {
		if c.line < from.line {
			continue
		}
		if runsText(c, name) || slices.ContainsFunc(c.texts, holds) && runsStdin(c) {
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
	if commandDir.MatchString(s.expand(file)) {
		return "written to " + file
	}
	local := parameter.MatchString(file)
	for _, c := range s.commands {
		if c.line < from.line || local && c.in != from.in {
			continue
		}
		if usesFile(c, file) {
			return c.String()
		}
		if readsFile(c, file) {
			if use := s.usePassedOn(c); use != "" {
				return use
			}
		}
	}
	return ""
}

func sameFile(a, b string) bool { return strings.TrimPrefix(a, "./") == strings.TrimPrefix(b, "./") }

// readsFile is a command given the file to read, as its input or by name, and not as the file its
// own option writes.
func readsFile(c command, file string) bool {
	is := func(word string) bool { return sameFile(word, file) }
	return is(c.input) || slices.ContainsFunc(c.args, is) && !slices.ContainsFunc(writtenBy(c.args), is)
}

func usesFile(c command, file string) bool {
	is := func(word string) bool { return sameFile(word, file) }
	if is(c.path) || is(c.input) && runsStdin(c) {
		return true
	}
	at := slices.IndexFunc(c.args, is)
	if at < 0 {
		return false
	}
	switch {
	case c.name == "chmod":
		return executable.MatchString(c.args[0])
	case slices.Contains(placers, c.name):
		return at < len(c.args)-1
	}
	return runsArgument(c, at)
}
