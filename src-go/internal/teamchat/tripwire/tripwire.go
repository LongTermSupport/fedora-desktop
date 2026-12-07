// Package tripwire is a team's Lightning memory tripwire as a value (Plan 00268): the sizes of
// its lightning_tripwire key, the rule they must keep (a limit MinMargin or more above the trip
// line) and the text of the tripwire file the Lightning apply writes and its watch reads back.
//
// It is pure and in the teamchat group so that the declaration reader (internal/teamchat/declare)
// and the Lightning tools (internal/lightning, internal/lightning/watch) judge a key by one rule.
//
// This package is teamchat's published API (Plan 00270 Task 1.3): another repository's code
// imports it, so a change to its exported names is a change to teamchat's API, made with its
// callers.
package tripwire

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MinMargin is the least a tripwire's limit may sit above its trip line: a runaway grows about
// 2.7 GB a minute (Plan 00268), and MemoryHigh at the line slows it while the capture is read
// and the core written; a limit closer than this risks the kernel's kill, which leaves no core,
// coming first.
const MinMargin = 1 << 30

// sizeText is a size a team's key takes: a whole number of MiB or GiB.
var sizeText = regexp.MustCompile(`^([1-9][0-9]{0,6})([MG])$`)

// ParseSize is a size of a team's lightning_tripwire key in bytes: a whole number followed by M
// or G (binary, as systemd reads them), so every limit is a whole number of pages.
func ParseSize(s string) (int64, error) {
	m := sizeText.FindStringSubmatch(s)
	if m == nil {
		return 0, errors.New("must be a whole number of M or G, such as 3G")
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, err
	}
	shift := 20
	if m[2] == "G" {
		shift = 30
	}
	return n << shift, nil
}

// Tripwire is a team's trip line and hard limit, in bytes.
type Tripwire struct{ Trip, Max int64 }

// New is the tripwire of a team's key: both sizes, the limit MinMargin or more above the line.
func New(trip, maxSize string) (Tripwire, error) {
	t, err := ParseSize(trip)
	if err != nil {
		return Tripwire{}, fmt.Errorf("trip %w", err)
	}
	m, err := ParseSize(maxSize)
	if err != nil {
		return Tripwire{}, fmt.Errorf("max %w", err)
	}
	tw := Tripwire{Trip: t, Max: m}
	return tw, tw.check()
}

func (t Tripwire) check() error {
	if t.Trip <= 0 || t.Max-t.Trip < MinMargin {
		return errors.New("max must be at least 1G above trip, so the capture is done before the kill")
	}
	return nil
}

// High is the scope's MemoryHigh: halfway from the line to the limit, so a runaway trips the
// line before the kernel slows it, and is slowed while it is captured.
func (t Tripwire) High() int64 { return t.Trip + (t.Max-t.Trip)/2 }

// Text is the tripwire file's content.
func (t Tripwire) Text() string {
	return "trip=" + strconv.FormatInt(t.Trip, 10) + "\nmax=" + strconv.FormatInt(t.Max, 10) + "\n"
}

// Parse reads a tripwire file's content: exactly a trip= and a max= line, in bytes.
func Parse(text string) (Tripwire, error) {
	var tw Tripwire
	seen := map[string]bool{}
	for line := range strings.Lines(text) {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		n, err := strconv.ParseInt(value, 10, 64)
		if !ok || err != nil || seen[key] {
			return Tripwire{}, fmt.Errorf("not a trip= and a max= line in bytes: %q", line)
		}
		seen[key] = true
		switch key {
		case "trip":
			tw.Trip = n
		case "max":
			tw.Max = n
		default:
			return Tripwire{}, fmt.Errorf("no key %q", key)
		}
	}
	if !seen["trip"] || !seen["max"] {
		return Tripwire{}, errors.New("a trip= and a max= line are required")
	}
	return tw, tw.check()
}
