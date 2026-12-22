package probeexit

import (
	"regexp"
	"slices"
	"strings"
)

// A probe is a program whose non-zero exit is its "no" (not running, not there, no match) and
// also its own failure (cannot look, cannot read, not permitted), with the same status or with
// a status a bare test cannot tell apart. Each entry says which calls of the program are such a
// probe; a program is named by its basename.
var probes = map[string]func(args []string) bool{
	"pgrep":      always,
	"pidof":      always,
	"mountpoint": always,
	"findmnt":    always,
	"blkid":      always,
	"getent":     always,
	"id":         func(a []string) bool { return len(operands(a)) > 0 }, // with no user, it is the caller
	"fuser":      always,
	"lsof":       always,
	"which":      always,
	"mokutil":    always,
	"modinfo":    always,
	"lxc-info":   always,
	"lxc-ls":     always,
	"ps":         always,
	"cmp":        always,
	"diff":       always,
	"systemctl":  anyArg("is-active", "is-enabled", "is-failed", "is-system-running"),
	"rpm":        anyArgPrefix("-q", "--query"),
	"dnf":        firstWord("list", "info", "repoquery", "versionlock"),
	"ssh-add":    anyArg("-l", "-L"),
	"gh":         firstWords([]string{"auth", "status"}, []string{"repo", "view"}, []string{"release", "view"}, []string{"api"}),
	"git":        gitProbe,
	"podman":     containerProbe,
	"docker":     containerProbe,
	"flatpak":    firstWord("info", "list", "remotes"),
	"gsettings":  firstWord("get"),
	"lpass":      firstWord("status"),
	"ip":         anyArg("show"),
	"nmcli":      anyArg("show"),
	"tmux":       firstWord("has-session", "has", "list-sessions", "ls", "list-clients", "list-windows", "list-panes"),
	"kill":       anyArg("-0"),
	"grep":       grepReadsFile,
	"egrep":      grepReadsFile,
	"fgrep":      grepReadsFile,
}

// builtinProbes are the shell's own tests: run directly, their only non-zero is the answer;
// run through a carrier, they are a probe like any other.
var builtinProbes = map[string]bool{"test": true, "[": true, "command": true, "type": true, "hash": true}

// builtins are commands of the shell itself (or that cannot fail for a reason of their own), whose
// failure is never a program's.
var builtins = map[string]bool{
	"test": true, "[": true, "echo": true, "printf": true, "true": true, "false": true, ":": true,
	"command": true, "type": true, "hash": true, "read": true, "local": true, "declare": true,
	"export": true, "readonly": true, "cd": true, "pushd": true, "popd": true, "set": true,
	"shift": true, "source": true, ".": true, "eval": true, "exec": true, "trap": true,
	"wait": true, "let": true, "getopts": true, "compgen": true, "complete": true, "shopt": true,
	"unset": true, "return": true, "exit": true, "break": true, "continue": true, "mapfile": true,
	"readarray": true, "typeset": true, "builtin": true, "caller": true, "jobs": true,
}

// filters read a producer's output and answer with their own exit.
var filters = map[string]bool{"grep": true, "egrep": true, "fgrep": true, "rg": true}

// trivialProducers write text the script already holds; they cannot fail for a reason of their own.
var trivialProducers = map[string]bool{"echo": true, "printf": true, "true": true, ":": true}

// failWords name a function that ends the run: die, fail, abort and their kin.
var failWords = regexp.MustCompile(`(^|[_-])(die|fail|failed|abort|fatal|bail|panic)($|[_-])`)

// negativeWords are the words of a negative answer: a fallback that says one of them turns a
// failure into the answer "not there".
var negativeWords = regexp.MustCompile(`(?i)(\balready\b|\bnot[ _-]?(running|installed|found|present|enabled|active|logged|mounted|configured|connected|available|set|built|building)\b|\babsent\b|\bmissing\b|\bnone\b|\bno such\b|\bskipp|\bneeds?_auth\b|\bunknown\b)`)

// negativeValues are the values of a negative answer, as a whole word.
var negativeValues = map[string]bool{"": true, "0": true, "no": true, "false": true, "none": true, "NONE": true, "absent": true, "missing": true}

func always([]string) bool { return true }

func anyArg(words ...string) func([]string) bool {
	return func(args []string) bool {
		return slices.ContainsFunc(args, func(a string) bool { return slices.Contains(words, a) })
	}
}

func anyArgPrefix(prefixes ...string) func([]string) bool {
	return func(args []string) bool {
		for _, a := range args {
			for _, p := range prefixes {
				if strings.HasPrefix(a, p) {
					return true
				}
			}
		}
		return false
	}
}

// operands are the arguments that are not options.
func operands(args []string) []string {
	var out []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			out = append(out, a)
		}
	}
	return out
}

func firstWord(words ...string) func([]string) bool {
	return func(args []string) bool {
		ops := operands(args)
		return len(ops) > 0 && slices.Contains(words, ops[0])
	}
}

func firstWords(seqs ...[]string) func([]string) bool {
	return func(args []string) bool {
		ops := operands(args)
		for _, seq := range seqs {
			if len(ops) >= len(seq) && slices.Equal(ops[:len(seq)], seq) {
				return true
			}
		}
		return false
	}
}

// gitProbe is a git call whose exit is an answer: a ref, a key, a remote, an ancestor, a
// difference or a tracked path asked about.
func gitProbe(args []string) bool {
	rest := skipGitOptions(args)
	if len(rest) == 0 {
		return false
	}
	sub, tail := rest[0], rest[1:]
	switch sub {
	case "show-ref", "ls-remote", "symbolic-ref", "check-ignore", "describe":
		return true
	case "rev-parse":
		return slices.ContainsFunc(tail, func(a string) bool { return a == "--verify" || a == "-q" || a == "--quiet" })
	case "config":
		return slices.ContainsFunc(tail, func(a string) bool { return strings.HasPrefix(a, "--get") || a == "get" })
	case "remote":
		return slices.Contains(tail, "get-url")
	case "merge-base":
		return slices.Contains(tail, "--is-ancestor")
	case "diff":
		return slices.ContainsFunc(tail, func(a string) bool { return a == "--quiet" || a == "--exit-code" })
	case "cat-file":
		return slices.Contains(tail, "-e")
	case "ls-files":
		return slices.Contains(tail, "--error-unmatch")
	}
	return false
}

// skipGitOptions drops git's own options before the subcommand.
func skipGitOptions(args []string) []string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-C" || a == "-c" || a == "--git-dir" || a == "--work-tree" || a == "--namespace":
			i++
		case strings.HasPrefix(a, "-"):
		default:
			return args[i:]
		}
	}
	return nil
}

// containerProbe is a podman or docker call that asks whether a thing exists or runs.
func containerProbe(args []string) bool {
	ops := operands(args)
	if len(ops) == 0 {
		return false
	}
	switch ops[0] {
	case "exists", "inspect", "ps", "images", "info":
		return true
	case "container", "image", "network", "volume", "pod", "manifest", "secret":
		return len(ops) > 1 && slices.Contains([]string{"exists", "inspect", "ls", "list", "ps"}, ops[1])
	}
	return false
}

// grepValued are grep's options that take a value as the next argument.
var grepValued = map[string]bool{"-m": true, "-A": true, "-B": true, "-C": true, "--max-count": true, "--label": true}

// grepReadsFile is a grep that reads a file it is named: its 2 (the file missing or unreadable)
// is read as its 1 by a bare test. A grep of its stdin is judged as the end of a pipe instead.
func grepReadsFile(args []string) bool {
	var ops []string
	patternGiven := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			ops = append(ops, args[i+1:]...)
			i = len(args)
		case a == "-e" || a == "-f" || a == "--regexp" || a == "--file":
			patternGiven = true
			i++
		case strings.HasPrefix(a, "--regexp=") || strings.HasPrefix(a, "--file="):
			patternGiven = true
		case grepValued[a]:
			i++
		case strings.HasPrefix(a, "-") && len(a) > 1:
		default:
			ops = append(ops, a)
		}
	}
	if patternGiven {
		return len(ops) > 0
	}
	return len(ops) > 1
}
