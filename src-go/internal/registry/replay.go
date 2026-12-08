package registry

import "strings"

// flagNoRestore is the registry's opt-out: consumed before the launcher runs.
const flagNoRestore = "--no-restore"

// ReplayArgsOf is what a launch of prefix with argv args records: ReplayArgs for ccy; for cc,
// which forwards everything to claude, args with --no-restore removed before any `--`, then
// every flag kept with the word after it, and a bare word no flag precedes (a first message)
// dropped, as ccy_registry_replay_args does for any prefix but ccy.
func ReplayArgsOf(prefix string, args []string) []string {
	if prefix == prefixCCY {
		return ReplayArgs(args)
	}
	out := []string{}
	afterDD, valueSlot := false, false
	for _, w := range args {
		switch {
		case afterDD:
			out = append(out, w)
		case w == flagNoRestore:
		case w == "--":
			afterDD = true
			out = append(out, w)
		case strings.HasPrefix(w, "-"):
			valueSlot = true
			out = append(out, w)
		default:
			if valueSlot {
				out = append(out, w)
			}
			valueSlot = false
		}
	}
	return out
}

// ReplayArgs is what a ccy launch with argv args records as its arguments: args with
// --no-restore removed before any `--` (ccy_registry_launch_args), then the one-shot set removed
// (ccy_registry_replay_args). A value-taking flag consumes the next word whatever it is, `--`
// ends ccy's options and every word after it is claude's, kept as it is, and a word that is not a
// flag is a first message, stale on a replay, unless it follows a flag ccy does not know, when it
// is that flag's value.
func ReplayArgs(args []string) []string {
	out := []string{}
	afterDD, dropNext, keepNext, valueSlot := false, false, false, false
	for _, w := range args {
		switch {
		case !afterDD && w == flagNoRestore:
			// The launcher never sees it, so it consumes no value slot either.
			continue
		case afterDD:
			out = append(out, w)
			continue
		case w == "--":
			afterDD = true
			out = append(out, w)
			continue
		case dropNext:
			dropNext = false
			continue
		case keepNext:
			keepNext = false
			out = append(out, w)
			continue
		}
		class := FlagClass(w)
		dropNext = class == ClassDropValue
		keepNext = class == ClassKeepValue
		isFlag := strings.HasPrefix(w, "-")
		if class == ClassKeep || keepNext || (class == ClassUnknown && (isFlag || valueSlot)) {
			out = append(out, w)
		}
		valueSlot = class == ClassUnknown && isFlag
	}
	return out
}
