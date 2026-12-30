package fetchfail

import (
	"slices"
	"strings"
)

// follower is a tool that does what a file tells it to, and how it is given the file.
type follower struct {
	verbs      []string // the words one of which makes it one
	valued     string   // its short options that take another word
	long       []string // its long ones
	option     string   // its short options that name the file
	longOption []string // its long ones
	rest       bool     // after such an option its own words name files too
	word       int      // which of its own words names the file, from one, or everyWord
	stdin      bool     // with no file named it reads its stdin
	told       string   // the option that makes it read its stdin
	idle       []string // the options with which it follows nothing
}

const everyWord = -1

var (
	awkProgram = follower{valued: "Fv", long: []string{"--assign", "--field-separator"}, option: "fEi", longOption: []string{"--file", "--exec", "--include"}}
	makefile   = follower{valued: "CIoW", long: []string{"--directory"}, option: "f", longOption: []string{"--file", "--makefile"}}
	sevenZip   = follower{verbs: []string{"x", "e"}, word: 1, told: "-si"}

	followers = map[string]follower{
		"crontab": {valued: "u", word: 1, stdin: true, idle: []string{"-l", "-e", "-r", "-T"}},
		"patch": {
			valued: "pdBDFgorVYz", long: []string{"--strip", "--directory", "--output", "--reject-file"},
			option: "i", longOption: []string{"--input"}, word: 2, stdin: true, idle: []string{"--dry-run"},
		},
		"git": {
			verbs: []string{"apply", "am"}, valued: "Ccp", word: everyWord, stdin: true,
			idle: []string{"--stat", "--numstat", "--summary", "--check", "--abort", "--quit", "--skip", "--continue", "--resolved", "--show-current-patch"},
		},
		"dconf":  {verbs: []string{"load"}, stdin: true},
		"sysctl": {option: "pf", longOption: []string{"--load"}, rest: true},
		"awk":    awkProgram, "gawk": awkProgram, "mawk": awkProgram, "nawk": awkProgram,
		"make": makefile, "gmake": makefile,
		"ansible-playbook": {
			valued: "ieMtlufcT", word: everyWord,
			long: []string{"--inventory", "--extra-vars", "--module-path", "--tags", "--skip-tags", "--limit", "--user", "--forks", "--connection", "--timeout", "--start-at-task"},
			idle: []string{"--syntax-check", "--list-tasks", "--list-hosts", "--list-tags"},
		},
		"7z": sevenZip, "7za": sevenZip, "7zr": sevenZip, "7zz": sevenZip,
	}
)

// orders are the files whose orders a command follows, and whether it follows its stdin's.
func orders(c command) (files []string, stdin bool) {
	f, ok := followers[c.name]
	if !ok {
		return nil, false
	}
	verb, own := len(f.verbs) == 0, 0
	for i := 0; i < len(c.args); i++ {
		arg := c.args[i]
		name, words := f.named(c.args[i:])
		switch {
		case slices.Contains(f.idle, arg):
			return nil, false
		case words > 0:
			files = append(files, name)
			i += words - 1
		case takesNext(arg, f.valued, f.long):
			i++
		case arg != "-" && strings.HasPrefix(arg, "-"):
			stdin = stdin || arg == f.told
		case !verb:
			if verb = slices.Contains(f.verbs, arg); !verb {
				return nil, false
			}
		default:
			own++
			if own == f.word || f.word == everyWord || f.rest && len(files) > 0 {
				files = append(files, arg)
			}
		}
	}
	return files, verb && (stdin || f.stdin && len(files) == 0 || slices.ContainsFunc(files, isStdin))
}

// named is the file the option that starts these words names, and how many words that takes: none
// when it names no file.
func (f follower) named(words []string) (file string, taken int) {
	for _, option := range f.longOption {
		if name, ok := strings.CutPrefix(words[0], option+"="); ok {
			return name, 1
		}
	}
	if takesNext(words[0], f.option, f.longOption) && len(words) > 1 {
		return words[1], 2
	}
	if len(words[0]) < 2 || words[0][0] != '-' || words[0][1] == '-' {
		return "", 0
	}
	at := strings.IndexAny(words[0], f.option+f.valued)
	if at < 0 || at == len(words[0])-1 || !strings.Contains(f.option, words[0][at:at+1]) {
		return "", 0
	}
	return words[0][at+1:], 1
}

func isStdin(name string) bool { return name == "-" || slices.Contains(stdinPaths, name) }
