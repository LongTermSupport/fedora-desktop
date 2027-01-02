package proto

import "strconv"

// The members of a `silent` notice's detail object, in the notice's own object.
const (
	keySilentOldest   = "oldest"
	keySilentUnproven = "unproven"
	keySilentFor      = "silent_min"
	keySilentGrew     = "grew_min"
	keySilentHook     = "hook_min"
	keySilentTool     = "tool_min"
)

var silentDetailKeys = []string{keySilentOldest, keySilentUnproven, keySilentFor, keySilentGrew, keySilentHook, keySilentTool}

// validAge is an age that is within range, or NotSeen when the member never saw the event.
func validAge(m int64) bool { return m == NotSeen || m >= 0 && m <= MaxSilentMin }

// Valid is whether d is a detail a notice may carry: a count in range that is nonzero exactly when
// an oldest delivery id (the delivery's eight hex digits) is named, a silent age in range, and the
// other ages in range or NotSeen.
func (d SilentDetail) Valid() bool {
	if d.Unproven < 0 || d.Unproven > maxCount || (d.Oldest != "") != (d.Unproven > 0) {
		return false
	}
	if d.Oldest != "" && !nonceRe.MatchString(d.Oldest) {
		return false
	}
	return d.SilentMin >= 0 && d.SilentMin <= MaxSilentMin && validAge(d.GrewMin) && validAge(d.HookMin) && validAge(d.ToolMin)
}

// members are d's members of the notice object: an age that was not seen is left out.
func (d SilentDetail) members() []Member {
	var out []Member
	if d.Oldest != "" {
		out = append(out, M(keySilentOldest, Str(d.Oldest)))
	}
	out = append(out, M(keySilentUnproven, Int(d.Unproven)), M(keySilentFor, Int(d.SilentMin)))
	for _, a := range []struct {
		key string
		min int64
	}{{keySilentGrew, d.GrewMin}, {keySilentHook, d.HookMin}, {keySilentTool, d.ToolMin}} {
		if a.min != NotSeen {
			out = append(out, M(a.key, Int(a.min)))
		}
	}
	return out
}

// readSilentDetail is a notice object's detail: nil when it names none of the detail's members,
// otherwise the detail with every age not named NotSeen. The unproven count and the silent age
// are required once any member is named; a detail that is not Valid breaks the schema.
func readSilentDetail(f *fields) *SilentDetail {
	named := false
	for _, k := range silentDetailKeys {
		named = named || f.has(k)
	}
	if !named {
		return nil
	}
	d := SilentDetail{
		Oldest:    f.str(keySilentOldest, false, ReasonSchema),
		Unproven:  f.integer(keySilentUnproven, true, 0, ReasonSchema),
		SilentMin: f.integer(keySilentFor, true, 0, ReasonSchema),
		GrewMin:   f.integer(keySilentGrew, false, NotSeen, ReasonSchema),
		HookMin:   f.integer(keySilentHook, false, NotSeen, ReasonSchema),
		ToolMin:   f.integer(keySilentTool, false, NotSeen, ReasonSchema),
	}
	for _, c := range []struct {
		key string
		min int64
	}{{keySilentGrew, d.GrewMin}, {keySilentHook, d.HookMin}, {keySilentTool, d.ToolMin}} {
		if f.has(c.key) && c.min < 0 {
			f.fail(ReasonSchema)
		}
	}
	if f.has(keySilentOldest) && d.Oldest == "" || !d.Valid() {
		f.fail(ReasonSchema)
	}
	return &d
}

// minutesText is an age in whole minutes, "not seen" for NotSeen.
func minutesText(m int64) string {
	if m == NotSeen {
		return "not seen"
	}
	return strconv.FormatInt(m, 10) + " min ago"
}

// lines are d's lines of a `silent` NOTICE entry.
func (d SilentDetail) lines() []string {
	owed := "none"
	switch {
	case d.Unproven == 1:
		owed = "1 delivery, oldest " + d.Oldest
	case d.Unproven > 1:
		owed = strconv.FormatInt(d.Unproven, 10) + " deliveries, oldest " + d.Oldest
	}
	return []string{
		"unproven: " + owed,
		"silent for: " + strconv.FormatInt(d.SilentMin, 10) + " min",
		"transcript grew: " + minutesText(d.GrewMin),
		"last hook: " + minutesText(d.HookMin),
		"last tool hook: " + minutesText(d.ToolMin),
	}
}
