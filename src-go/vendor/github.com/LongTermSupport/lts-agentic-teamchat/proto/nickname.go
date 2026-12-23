package proto

import (
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
)

// MaxNicknameRunes is a nickname's length in code points (Plan 00023, issue 160).
const MaxNicknameRunes = 24

// ValidNickname is whether s is a nickname, the short label a person reads in place of a seat's
// handle: 1 to MaxNicknameRunes code points of letters, digits, hyphen, underscore and single
// inner spaces. A handle has a dot and a plus, so no nickname has a handle's shape. A nickname is
// a label and never an address: it decides no role and no routing.
func ValidNickname(s string) bool {
	if n := utf8.RuneCountInString(s); n < 1 || n > MaxNicknameRunes {
		return false
	}
	if strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") || strings.Contains(s, "  ") {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// NicknameKey is what two nicknames are compared by: the label with its case folded fully, so
// "Straße" and "STRASSE" are one. No two seats of a team have the same key.
func NicknameKey(s string) string { return cases.Fold().String(s) }

// validNicknames is whether every nickname of the roster's members is a nickname and no two are
// alike apart from case: what a writer checks before it writes a roster.
func (r Roster) validNicknames() bool {
	taken := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(r.Members)) {
		nick := r.Members[id].Nickname
		if nick == "" {
			continue
		}
		key := NicknameKey(nick)
		if !ValidNickname(nick) || taken[key] {
			return false
		}
		taken[key] = true
	}
	return true
}

// keepNicknames drops, from members read off the wire, a nickname that breaks the limits and one
// that repeats an earlier seat's by user id: a label is never a reason to refuse a roster, so a
// reader keeps the roster and shows the seat by its handle.
func keepNicknames(members map[string]RosterMember) {
	taken := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(members)) {
		m := members[id]
		if m.Nickname == "" {
			continue
		}
		key := NicknameKey(m.Nickname)
		if !ValidNickname(m.Nickname) || taken[key] {
			m.Nickname = ""
			members[id] = m
			continue
		}
		taken[key] = true
	}
}
