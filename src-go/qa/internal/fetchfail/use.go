package fetchfail

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

var (
	shells       = []string{"sh", "bash", "dash", "ksh", "zsh"}
	interpreters = []string{"python", "python3", "perl", "ruby", "node", "php"}
	unpackers    = []string{
		"tar", "bsdtar", "unzip", "cpio", "rpm", "rpm2cpio", "dpkg", "dnf", "yum", "apt", "apt-get", "pip", "pip3",
		"pipx", "flatpak", "ansible-galaxy",
	}
	placers = []string{"install", "mv", "cp", "ln"}
	filters = []string{"cat", "gunzip", "gzip", "zcat", "xz", "xzcat", "zstd", "zstdcat", "bunzip2", "base64", "gpg", "sed", "tr"}
)

// commandDir is a directory whose files are run or read as the system's own.
var commandDir = regexp.MustCompile(`^/(usr|etc|opt)/|/s?bin/`)

// useOf is what runs or installs the output of a curl, or nothing.
func (s script) useOf(curl command) string {
	if file, ok := outputFile(curl.args); ok {
		if file == "-" {
			return s.useOfStdout(curl)
		}
		return s.useOfFile(file, curl)
	}
	return s.useOfStdout(curl)
}

// outputFile is the file curl's own options name for its output.
func outputFile(args []string) (string, bool) {
	for i, arg := range args {
		if name, ok := strings.CutPrefix(arg, "--output="); ok {
			return name, true
		}
		if arg == "--remote-name" {
			return remoteName(args), true
		}
		if arg == "--output" && i+1 < len(args) {
			return args[i+1], true
		}
		if len(arg) < 2 || arg[0] != '-' || arg[1] == '-' {
			continue
		}
		at := strings.IndexAny(arg, valueLetters+"O")
		switch {
		case at < 0:
		case arg[at] == 'O':
			return remoteName(args), true
		case arg[at] == 'o' && at+1 < len(arg):
			return arg[at+1:], true
		case arg[at] == 'o' && i+1 < len(args):
			return args[i+1], true
		}
	}
	return "", false
}

// remoteName is the file curl -O writes: the last part of the address.
func remoteName(args []string) string {
	for _, arg := range args {
		if strings.Contains(arg, "://") {
			return path.Base(arg)
		}
	}
	return ""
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
			if n.Op != syntax.Pipe && n.Op != syntax.PipeAll || i+1 >= len(c.around) || c.around[i+1] != n.X {
				continue
			}
			use, passes := s.readBy(n.Y)
			if !passes {
				return use
			}
		case *syntax.CmdSubst:
			return s.useOfText(c.around[:i], c)
		case *syntax.ProcSubst:
			return s.useOfSubstitution(n)
		case *syntax.FuncDecl:
			return ""
		}
	}
	return ""
}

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

// readBy is what the right side of a pipe does with what it reads: the use, or that it hands the
// text on.
func (s script) readBy(right *syntax.Stmt) (use string, passes bool) {
	for _, c := range s.commands {
		if !within(right, c) {
			continue
		}
		switch {
		case runsStdin(c), slices.Contains(unpackers, c.name):
			return c.String(), false
		case c.name == "tee":
			for _, file := range c.args {
				if used := s.useOfFile(file, c); !strings.HasPrefix(file, "-") && used != "" {
					return used, false
				}
			}
			return "", true
		}
		if file, ok := redirected(right); ok && slices.Contains(filters, c.name) {
			return s.useOfFile(file, c), false
		}
		return "", slices.Contains(filters, c.name)
	}
	return "", false
}

func within(stmt *syntax.Stmt, c command) bool {
	return slices.ContainsFunc(c.around, func(n syntax.Node) bool { return n == syntax.Node(stmt) })
}

// runsStdin is a shell or an interpreter that is given no script of its own.
func runsStdin(c command) bool {
	shell := slices.Contains(shells, c.name)
	if !shell && !slices.Contains(interpreters, c.name) {
		return false
	}
	for _, arg := range c.args {
		switch {
		case arg == "-" || shell && arg == "-s":
			return true
		case arg == "-c" || arg == "-e" || arg == "-m" || !strings.HasPrefix(arg, "-"):
			return false
		}
	}
	return true
}

// useOfText is what runs the text of a command substitution, which is the last of around: the
// command it is a word of, or one given the variable that holds it.
func (s script) useOfText(around []syntax.Node, from command) string {
	for i := len(around) - 1; i >= 0; i-- {
		switch n := around[i].(type) {
		case *syntax.CallExpr:
			if c, ok := s.at(n); ok && runsText(c, "") {
				return c.String()
			}
			return ""
		case *syntax.Assign:
			if n.Name == nil {
				return ""
			}
			return s.useOfVariable("$"+n.Name.Value, from)
		}
	}
	return ""
}

func (s script) at(call *syntax.CallExpr) (command, bool) {
	for _, c := range s.commands {
		if c.call == call {
			return c, true
		}
	}
	return command{}, false
}

// runsText is a command that runs a text it is given as a word: eval, or a shell's or an
// interpreter's -c or -e. With a name, the text must be that variable.
func runsText(c command, name string) bool {
	holds := func(arg string) bool {
		if name == "" {
			return strings.Contains(arg, "$(")
		}
		return mentions(arg, name)
	}
	if c.name == "eval" {
		return slices.ContainsFunc(c.args, holds)
	}
	if !slices.Contains(shells, c.name) && !slices.Contains(interpreters, c.name) {
		return false
	}
	at := slices.IndexFunc(c.args, func(arg string) bool { return arg == "-c" || arg == "-e" })
	return at >= 0 && at+1 < len(c.args) && holds(c.args[at+1])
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
	for _, c := range s.commands {
		if c.line < from.line {
			continue
		}
		given := slices.ContainsFunc(c.herestr, func(word string) bool { return mentions(word, name) })
		if runsText(c, name) || given && runsStdin(c) {
			return c.String()
		}
		if (c.name == "echo" || c.name == "printf") && slices.ContainsFunc(c.args, func(arg string) bool { return mentions(arg, name) }) {
			if use := s.useOfStdout(c); use != "" {
				return use
			}
		}
	}
	return ""
}

// useOfSubstitution is the command that reads a process substitution as a script or an archive.
func (s script) useOfSubstitution(sub *syntax.ProcSubst) string {
	for _, c := range s.commands {
		if c.call.Pos().After(sub.Pos()) || sub.End().After(c.call.End()) {
			continue
		}
		at := slices.IndexFunc(c.args, func(arg string) bool { return strings.HasPrefix(arg, "<(") })
		if at >= 0 && runsArgument(c, at) {
			return c.String()
		}
	}
	return ""
}

// runsArgument is a command that runs or unpacks the file its argument at this place names.
func runsArgument(c command, at int) bool {
	switch {
	case c.name == "source" || c.name == ".":
		return at == 0
	case slices.Contains(unpackers, c.name):
		return true
	case slices.Contains(shells, c.name) || slices.Contains(interpreters, c.name):
		before := c.args[:at]
		return !slices.Contains(before, "-c") && !slices.Contains(before, "-m") &&
			!slices.ContainsFunc(before, func(arg string) bool { return !strings.HasPrefix(arg, "-") })
	}
	return false
}

// executable is a mode that makes a file a command.
var executable = regexp.MustCompile(`^([ugoa]*\+[rwX]*x|0?[1357][0-7]{2}|0?[0-7][1357][0-7]|0?[0-7]{2}[1357])`)

// parameter is one of a function's or a script's own.
var parameter = regexp.MustCompile(`\$[0-9@*]`)

// useOfFile is the first command after the download that runs or installs the file. A function's
// own parameter means that file only inside the function.
func (s script) useOfFile(file string, from command) string {
	if file == "" || file == "/dev/null" {
		return ""
	}
	if commandDir.MatchString(file) {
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
	}
	return ""
}

func usesFile(c command, file string) bool {
	if c.name == file || c.name == "./"+file {
		return true
	}
	at := slices.Index(c.args, file)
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
