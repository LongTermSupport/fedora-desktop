// Package modelladder orders Claude models and efforts, so a floor ("opus 5.5 at medium") can be
// asked of what a session reports (Plan 00003). It is pure: no clock, no file, no environment.
//
// A higher family meets a floor whatever its version, and a version counts only within a family
// (D2). A model or effort that is not on the ladder is a named error, never a pass, and an effort
// that was not reported fails a floor (D17).
package modelladder

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrNotOnTheLadder is the error of every id, family or effort the ladder does not know.
var ErrNotOnTheLadder = errors.New("not on the model ladder")

// Family is a model family; a higher one is a stronger family. The zero value is no family.
type Family int

// The families, weakest first.
const (
	Haiku Family = iota + 1
	Sonnet
	Opus
	Fable
)

var familyNames = []struct {
	name   string
	family Family
}{
	{"haiku", Haiku}, {"sonnet", Sonnet}, {"opus", Opus}, {"fable", Fable},
}

// String is the family's name in a model id.
func (f Family) String() string {
	for _, n := range familyNames {
		if n.family == f {
			return n.name
		}
	}
	return "unknown"
}

// Effort is a reasoning effort level; a higher one is more. The zero value is an effort that was
// not reported.
type Effort int

// The efforts, lowest first; EffortUnknown is an effort not reported.
const (
	EffortUnknown Effort = iota
	Low
	Medium
	High
	XHigh
	Max
)

var effortNames = []struct {
	name   string
	effort Effort
}{
	{"low", Low}, {"medium", Medium}, {"high", High}, {"xhigh", XHigh}, {"max", Max},
}

// String is the effort as the status line and a policy spell it; an effort not reported is
// "unknown".
func (e Effort) String() string {
	for _, n := range effortNames {
		if n.effort == e {
			return n.name
		}
	}
	return "unknown"
}

// ParseEffort is the effort named s, exactly as the status line and a policy spell it.
func ParseEffort(s string) (Effort, error) {
	for _, n := range effortNames {
		if n.name == s {
			return n.effort, nil
		}
	}
	return EffortUnknown, fmt.Errorf("%w: effort %q", ErrNotOnTheLadder, s)
}

// maxVersion bounds a version number, so no parser input is a number that could overflow.
const maxVersion = 1000

// Model is a family and its version.
type Model struct {
	Family       Family
	Major, Minor int
}

// String is the model's id in the long spelling, which ParseModel reads back to the same model.
func (m Model) String() string {
	return "claude-" + m.Family.String() + "-" + strconv.Itoa(m.Major) + "-" + strconv.Itoa(m.Minor)
}

// ParseModel reads a model id: "claude-opus-5-5", "opus-5.5" or "claude-opus-5" (minor 0), with an
// optional trailing "[...]" such as "[1m]". Anything else, a date suffix included, is not on the
// ladder.
func ParseModel(id string) (Model, error) {
	bad := func(why string) (Model, error) {
		return Model{}, fmt.Errorf("%w: model %q: %s", ErrNotOnTheLadder, id, why)
	}
	rest := id
	if i := strings.IndexByte(rest, '['); i >= 0 {
		if !strings.HasSuffix(rest, "]") || i == 0 {
			return bad("an unclosed or empty bracket suffix")
		}
		rest = rest[:i]
	}
	rest = strings.TrimPrefix(rest, "claude-")
	parts := strings.Split(rest, "-")
	family, ok := familyOf(parts[0])
	if !ok {
		return bad("an unknown family")
	}
	nums := parts[1:]
	if len(nums) == 1 && strings.Contains(nums[0], ".") {
		nums = strings.Split(nums[0], ".")
	}
	if len(nums) < 1 || len(nums) > 2 {
		return bad("a version of one or two numbers is needed")
	}
	major, ok := versionNumber(nums[0])
	if !ok {
		return bad("a version that is not a number")
	}
	minor := 0
	if len(nums) == 2 {
		if minor, ok = versionNumber(nums[1]); !ok {
			return bad("a version that is not a number")
		}
	}
	return Model{Family: family, Major: major, Minor: minor}, nil
}

func familyOf(name string) (Family, bool) {
	for _, n := range familyNames {
		if n.name == name {
			return n.family, true
		}
	}
	return 0, false
}

// versionNumber is s as a version number: one to four digits, at most maxVersion.
func versionNumber(s string) (int, bool) {
	if s == "" || len(s) > 4 {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n > maxVersion {
		return 0, false
	}
	return n, true
}

// Floor is the least a seat may run: a family, optionally from a version, at an effort. The zero
// value is no floor and is met by nothing.
type Floor struct {
	Family       Family
	Versioned    bool
	Major, Minor int
	Effort       Effort
}

// ParseFloor is the floor of model ("sonnet" for a family, "opus-5.5" from a version) at effort,
// which must be on the ladder.
func ParseFloor(model string, effort Effort) (Floor, error) {
	if effort < Low || effort > Max {
		return Floor{}, fmt.Errorf("%w: a floor needs an effort", ErrNotOnTheLadder)
	}
	if family, ok := familyOf(strings.TrimPrefix(model, "claude-")); ok {
		return Floor{Family: family, Effort: effort}, nil
	}
	m, err := ParseModel(model)
	if err != nil {
		return Floor{}, err
	}
	return Floor{Family: m.Family, Versioned: true, Major: m.Major, Minor: m.Minor, Effort: effort}, nil
}

// Model is the floor's model as ParseFloor reads it: the family alone, or the family from a version
// as "opus-5.5".
func (f Floor) Model() string {
	if !f.Versioned {
		return f.Family.String()
	}
	return f.Family.String() + "-" + strconv.Itoa(f.Major) + "." + strconv.Itoa(f.Minor)
}

// AtLeast is whether f is not below of: its family is higher, or equal with a version not below a
// versioned of's (a family-only f is below a versioned of), and its effort is not lower. No floor is
// at least nothing, and every floor is at least no floor.
func (f Floor) AtLeast(of Floor) bool {
	switch {
	case f.Family == 0:
		return false
	case of.Family == 0:
		return true
	case f.Effort < of.Effort:
		return false
	case f.Family != of.Family:
		return f.Family > of.Family
	case !of.Versioned:
		return true
	}
	return f.Versioned && (f.Major > of.Major || f.Major == of.Major && f.Minor >= of.Minor)
}

// Meets is whether a session running observed at effort meets f (D2, D17): its family is higher,
// or equal and its version is not below a versioned floor's, and its effort, which must have been
// reported, is not below the floor's.
func Meets(observed Model, effort Effort, f Floor) bool {
	return f.AllowsModel(observed) && f.AllowsEffort(effort)
}

// AllowsModel is whether m is at or above the floor's model alone: a higher family, or the same
// family from the floor's version if it has one. A zero floor allows nothing.
func (f Floor) AllowsModel(m Model) bool {
	switch {
	case f.Family == 0:
		return false
	case m.Family > f.Family:
		return true
	case m.Family < f.Family:
		return false
	case !f.Versioned:
		return true
	}
	return m.Major > f.Major || m.Major == f.Major && m.Minor >= f.Minor
}

// AllowsEffort is whether e is at or above the floor's effort alone; an effort not reported never
// is (D17).
func (f Floor) AllowsEffort(e Effort) bool {
	return f.Family != 0 && e != EffortUnknown && e >= f.Effort
}

// Verdict is what a floor makes of what a session reported (Plan 00003 Task 3.2).
type Verdict int

// The verdicts. Unverified is nothing reported yet, which is not a pass and not a breach.
const (
	Unverified Verdict = iota
	OK
	Below
)

// String is the verdict's word in the run's record.
func (v Verdict) String() string {
	switch v {
	case OK:
		return "ok"
	case Below:
		return "below"
	case Unverified:
		return "unverified"
	}
	return "unverified"
}

// Judge is f's verdict on a session that reported model and effort: Unverified when it reported
// no model, OK when it meets f, Below otherwise. A model that is off the ladder and an effort that
// is not reported or not read are Below, never a pass (D17).
func Judge(f Floor, model string, effort *string) Verdict {
	if model == "" {
		return Unverified
	}
	m, err := ParseModel(model)
	if err != nil || effort == nil {
		return Below
	}
	e, err := ParseEffort(*effort)
	if err != nil || !Meets(m, e, f) {
		return Below
	}
	return OK
}
