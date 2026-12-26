package fetchfail

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// carrier is a program that runs the command that follows its own words.
type carrier struct {
	verb   string   // the word that makes it one
	valued string   // its short options that take a word
	long   []string // its long options that take a word
	words  int      // its own words before the command
	shell  bool     // with no command it starts a shell
	user   bool     // it takes the command as su does
	text   string   // its short option that gives the command as a text, --command being the long one
	line   bool     // a word with a space in it is a command line
	marks  []string // the words that only part its command from what it is run on
	feeds  bool     // the command does not get its stdin
	hands  []string // the options with which it does after all
}

var container = carrier{verb: "exec", valued: "eudw", long: []string{"--env", "--user", "--workdir"}, words: 1}

var carriers = map[string]carrier{
	"sudo":    {valued: "CDghpRrTtUu", long: []string{"--user", "--group", "--chdir", "--host", "--prompt"}, shell: true},
	"doas":    {valued: "Cu", shell: true},
	"runuser": {valued: "gGu", long: []string{"--user", "--group"}, user: true},
	"su":      {user: true},
	"env":     {valued: "Cu", long: []string{"--unset", "--chdir"}},
	"timeout": {valued: "ks", long: []string{"--kill-after", "--signal"}},
	"nice":    {valued: "n"}, "ionice": {valued: "cn"}, "stdbuf": {valued: "eio"}, "exec": {valued: "a"},
	"command": {}, "builtin": {}, "nohup": {}, "time": {}, "setsid": {}, "retry": {},
	"RUN":    {}, // a Dockerfile's step
	"chroot": {words: 1, shell: true},
	"xargs":  {feeds: true, valued: "adEILnPs", long: []string{"--arg-file", "--delimiter", "--max-args", "--max-procs", "--max-lines", "--max-chars", "--replace"}},
	"ssh":    {valued: "BbcDEeFIiJLlmOoPpQRSWw", words: 1, shell: true},
	"podman": container, "docker": container,
	"flock":      {valued: "wE", long: []string{"--timeout", "--wait", "--conflict-exit-code"}, words: 1, text: "c"},
	"script":     {valued: "BEIOTmo", words: 1, text: "c", shell: true},
	"watch":      {valued: "nq", long: []string{"--interval", "--equexit"}, line: true},
	"lxc-attach": {valued: "nPsguvfola", long: []string{"--name", "--uid", "--gid"}, shell: true},
	"pkexec":     {long: []string{"--user"}, shell: true},
	"busybox":    {},
	"systemd-run": {
		valued: "puHMCE", feeds: true, hands: []string{"-P", "-t", "--pipe", "--pty", "--scope"},
		long: []string{"--property", "--unit", "--description", "--slice", "--setenv", "--uid", "--gid", "--nice", "--working-directory", "--host", "--machine"},
	},
	"parallel": {
		valued: "jnNLaISdC", feeds: true, hands: []string{"--pipe", "--pipepart"}, line: true, shell: true, marks: []string{":::", "::::", ":::+"},
		long: []string{"--jobs", "--max-args", "--arg-file", "--sshlogin", "--delimiter", "--colsep", "--timeout", "--retries", "--joblog"},
	},
}

var (
	assignment = regexp.MustCompile(`^\w+=`)
	duration   = regexp.MustCompile(`^[0-9.]+[smhd]?$`)
)

// carrierOf is the carrier a word names, by its name alone or in a directory of programs.
func carrierOf(word string) (carrier, bool) {
	dir, name := path.Split(word)
	k, ok := carriers[name]
	return k, ok && (dir == "" || strings.HasSuffix(dir, "bin/"))
}

// carried is a command's words from the program that does the work, and whether that is run
// without the stdin the command is given.
func carried(words []string) (work []string, fed bool) {
	for len(words) > 0 {
		k, ok := carrierOf(words[0])
		if !ok || k.verb != "" && (len(words) < 2 || words[1] != k.verb) {
			return words, fed
		}
		if k.verb != "" {
			words = words[1:]
		}
		if k.user {
			if as, ok := asUser(words[1:]); ok {
				return as, fed
			}
		}
		given := slices.DeleteFunc(slices.Clone(words[1:]), func(w string) bool { return slices.Contains(k.marks, w) })
		words = k.commandIn(given)
		if len(words) == 0 && k.shell {
			return []string{"sh"}, fed
		}
		fed = fed || k.feeds && !slices.ContainsFunc(given[:max(0, len(given)-len(words))], k.handsStdin)
	}
	return words, fed
}

// handsStdin is an option with which a carrier gives its command its own stdin.
func (k carrier) handsStdin(word string) bool {
	return slices.ContainsFunc(k.hands, func(option string) bool {
		return word == option || len(option) == 2 && ofCluster(word, option[1:])
	})
}

// asUser is the command su runs, as runuser does without --user: the text of its option, or a shell.
func asUser(words []string) ([]string, bool) {
	for i, w := range words {
		text, joined := strings.CutPrefix(w, "--command=")
		switch {
		case ofCluster(w, "u") || w == "--user" || strings.HasPrefix(w, "--user="):
			return nil, false
		case joined:
		case (ofCluster(w, "c") || w == "--command") && i+1 < len(words):
			text = words[i+1]
		default:
			continue
		}
		return []string{"sh", "-c", text}, true
	}
	return []string{"sh"}, true
}

// ofCluster is a cluster of short options that holds this one.
func ofCluster(word, flag string) bool {
	return strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "--") && strings.Contains(word, flag)
}

// commandIn is the command among the words after a carrier's name.
func (k carrier) commandIn(words []string) []string {
	own := k.words
	for len(words) > 0 {
		switch w := words[0]; {
		case k.text != "" && (ofCluster(w, k.text) || w == "--command") && len(words) > 1:
			return []string{"sh", "-c", words[1]}
		case takesNext(w, k.valued, k.long):
			words = words[min(2, len(words)):]
		case strings.HasPrefix(w, "-") || assignment.MatchString(w) || k.words == 0 && duration.MatchString(w):
			words = words[1:]
		case own > 0:
			own--
			words = words[1:]
		case k.words > 0 && k.text == "" && len(words) == 1, k.line && strings.Contains(w, " "):
			return []string{"sh", "-c", w} // a command line in quotes, as ssh takes one
		default:
			return words
		}
	}
	return nil
}

// takesNext is an option whose value is the next word: a long one, or a cluster of short ones that
// ends with one that takes a value.
func takesNext(word, valued string, long []string) bool {
	if strings.HasPrefix(word, "--") {
		return slices.Contains(long, word)
	}
	if len(word) < 2 || word[0] != '-' {
		return false
	}
	at := strings.IndexAny(word[1:], valued)
	return at >= 0 && at == len(word)-2
}

// language is how a shell or an interpreter is given its program.
type language struct {
	shell    bool
	text     string   // its short options that take the program as a text
	longText []string // its long ones
	valued   string   // its short options that take another word
	long     []string // its long ones
	module   string   // its short option that names a program it has, joined to it or not
}

var (
	shell     = language{shell: true, text: "c", valued: "oO", long: []string{"--rcfile", "--init-file"}}
	languages = map[string]language{
		"sh": shell, "bash": shell, "dash": shell, "ksh": shell, "zsh": shell,
		"fish":   {text: "c", longText: []string{"--command"}, valued: "C", long: []string{"--init-command"}},
		"lua":    {text: "e", valued: "l"},
		"python": {text: "c", valued: "WX", module: "m"},
		"perl":   {text: "eE"},
		"ruby":   {text: "e", valued: "Ir"},
		"node":   {text: "ep", longText: []string{"--eval", "--print"}, valued: "r", long: []string{"--require", "--import"}},
		"php":    {text: "r", longText: []string{"--run"}, valued: "cd"},
	}
)

// ownShell is the variable that names the user's shell, or the one that runs the script.
var ownShell = regexp.MustCompile(`^\$\{?(SHELL|BASH)\b`)

// languageOf is the language a program runs, whatever version its name ends with.
func languageOf(name string) (language, bool) {
	if ownShell.MatchString(name) {
		return shell, true
	}
	l, ok := languages[strings.TrimRight(name, "0123456789.")]
	return l, ok
}

// source is where a program comes from.
type source int

const (
	fromStdin source = iota
	fromText
	fromFile
)

// given is where a shell or an interpreter takes its program from, and the place of the word that
// gives it.
type given struct {
	from source
	at   int
}

// program reads the arguments of a shell or an interpreter.
func (l language) program(args []string) given {
	text := false
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case !text && (arg == "-" || slices.Contains(stdinPaths, arg)):
			return given{fromStdin, i}
		case !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+"):
			if text {
				return given{fromText, i}
			}
			return given{fromFile, i}
		case l.shell && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "s"):
			return given{fromStdin, i}
		case l.namesModule(arg):
			return given{fromFile, i}
		case l.givesText(arg):
			text = true
			if takesNext(arg, l.valued, nil) {
				i++
			}
		case takesNext(arg, l.valued, l.long):
			i++
		}
	}
	if text {
		return given{fromText, len(args)}
	}
	return given{fromStdin, len(args)}
}

func (l language) namesModule(arg string) bool {
	if l.module == "" || !strings.HasPrefix(arg, "-") || strings.HasPrefix(arg, "--") {
		return false
	}
	at := strings.IndexAny(arg, l.module+l.text+l.valued)
	return at > 0 && arg[at:at+1] == l.module
}

// givesText is an option after which the program stands as a text.
func (l language) givesText(arg string) bool {
	if strings.HasPrefix(arg, "--") || len(arg) < 2 {
		return slices.Contains(l.longText, arg)
	}
	if l.shell {
		return strings.Contains(arg, l.text)
	}
	return strings.Contains(l.text, arg[len(arg)-1:])
}

// stdinPaths are the names a command's stdin has as a file.
var stdinPaths = []string{"/dev/stdin", "/dev/fd/0", "/proc/self/fd/0"}

var (
	// streamers unpack their stdin without being told to.
	streamers = []string{"tar", "bsdtar", "funzip", "cpio", "rpm2cpio"}
	unpackers = append([]string{
		"unzip", "rpm", "dpkg", "dnf", "yum", "apt", "apt-get", "apt-key",
		"pip", "pip3", "pipx", "flatpak", "ansible-galaxy",
	}, streamers...)
	// placers give a file another name; install also makes it a command.
	placers = []string{"install", "mv", "cp", "ln"}
	readers = []string{"read", "mapfile", "readarray"}
	filters = []string{
		"cat", "gunzip", "gzip", "zcat", "xz", "unxz", "xzcat", "zstd", "unzstd", "zstdcat", "bzip2", "bunzip2", "bzcat",
		"base64", "gpg", "gpg2", "sed", "tr", "pv",
		"grep", "egrep", "fgrep", "head", "tail", "awk", "gawk", "cut", "sort", "uniq", "tac", "dos2unix", "iconv", "envsubst",
	}
	printers = []string{"echo", "printf"}
)

// lists is a command of an unpacker that only shows what a file holds, or a shell that only reads
// a script for its syntax.
func lists(c command) bool {
	if l, ok := languageOf(c.name); ok && l.shell {
		return slices.ContainsFunc(c.args[:l.program(c.args).at], func(arg string) bool { return ofCluster(arg, "n") })
	}
	has := func(options ...string) bool {
		return slices.ContainsFunc(c.args, func(arg string) bool { return slices.Contains(options, arg) })
	}
	switch c.name {
	case "tar", "bsdtar":
		return listsTar(c.args)
	case "cpio":
		return has("--list") || slices.ContainsFunc(c.args, func(arg string) bool { return ofCluster(arg, "t") })
	case "unzip":
		return has("-l", "-t", "-v", "-Z")
	case "rpm":
		return has("--query") || slices.ContainsFunc(c.args, func(arg string) bool { return strings.HasPrefix(arg, "-q") })
	case "dpkg":
		return has("-I", "-c", "--info", "--contents")
	}
	return false
}

// listsTar is a tar told to list, by its first word or an option. It takes one such order only.
func listsTar(args []string) bool {
	shown := false
	for i, arg := range args {
		letters, dash := strings.CutPrefix(arg, "-")
		switch {
		case arg == "--list":
			shown = true
		case strings.HasPrefix(letters, "-") || !dash && i > 0:
			continue
		}
		if at := strings.IndexAny(letters, "fCTXbgHKNVI"); dash && at >= 0 {
			letters = letters[:at]
		}
		shown = shown || strings.Contains(letters, "t")
	}
	return shown
}

// runsStdin is a command that runs, unpacks or installs what it reads on its stdin.
func runsStdin(c command) bool {
	if lists(c) {
		return false
	}
	if l, ok := languageOf(c.name); ok {
		return l.program(c.args).from == fromStdin
	}
	if _, stdin := orders(c); stdin {
		return true
	}
	at := slices.IndexFunc(c.args, func(arg string) bool { return slices.Contains(stdinPaths, arg) })
	switch c.name {
	case "source", ".":
		return at == 0
	case "install":
		return at >= 0 && at < len(c.args)-1
	case "gpg", "gpg2":
		return slices.Contains(c.args, "--import")
	}
	return slices.Contains(streamers, c.name) || slices.Contains(unpackers, c.name) && (at >= 0 || slices.Contains(c.args, "-"))
}

// runsText is a command that runs a text it is given as a word: eval, or a shell's or an
// interpreter's option for one. With a name, the text must be that variable.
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
	l, ok := languageOf(c.name)
	if !ok {
		return false
	}
	text := l.program(c.args)
	return text.from == fromText && text.at < len(c.args) && holds(c.args[text.at])
}

// runsArgument is a command that runs or unpacks the file its argument at this place names.
func runsArgument(c command, at int) bool {
	if lists(c) {
		return false
	}
	if l, ok := languageOf(c.name); ok {
		return l.program(c.args) == given{fromFile, at}
	}
	if c.name == "gpg" || c.name == "gpg2" {
		return slices.Contains(c.args[:at], "--import")
	}
	files, _ := orders(c)
	return slices.Contains(files, c.args[at]) || (c.name == "source" || c.name == ".") && at == 0 || slices.Contains(unpackers, c.name)
}
