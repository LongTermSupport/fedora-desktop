package ccylaunch

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutfile"
)

// LastLaunch is the launcher's saved launch choices (Quick Launch), in its checkout: the token,
// the SSH keys forwarded and the network joined. The front reads and writes it only through
// internal/checkoutfile, so a link a container put in its place is refused, never followed, and
// it is private (0600): it names tokens and key paths.
const LastLaunch = ".claude/ccy/.last-launch.conf"

// lastLaunchPath is LastLaunch in checkout, as a message names it.
func lastLaunchPath(checkout string) string { return checkout + "/" + LastLaunch }

// lastLaunchKeys are the keys the launcher writes, in its order.
var lastLaunchKeys = []string{
	lastLaunchFormat, "SAVED_CCY_VERSION", "SAVED_CCY_HASH", "LAST_TOKEN", "LAST_SSH_KEYS",
	"LAST_NETWORK", "LAST_TEAMS", "LAST_TEAM_ROLES", "LAST_LAUNCH_DATE",
}

const lastLaunchFormat = "SAVED_CONFIG_VERSION"

var (
	formatLine = regexp.MustCompile(`^` + lastLaunchFormat + `=([0-9]+)$`)
	quotedLine = regexp.MustCompile(`^([A-Z_]+)="([^"\\$` + "`" + `]*)"$`)
)

// setting is one key of LastLaunch and its value.
type setting struct{ Key, Value string }

// parseLastLaunch reads LastLaunch strictly: `#` comment lines, SAVED_CONFIG_VERSION=<digits>
// and each other key of lastLaunchKeys once as KEY="value", the value free of a quote, a
// backslash, a `$`, a backtick and every control or format character, so it means the same text
// to bash as here and draws as it reads; the last line ends in a newline, and the text is UTF-8.
func parseLastLaunch(text []byte) ([]setting, error) {
	if len(text) == 0 {
		return nil, nil
	}
	if text[len(text)-1] != '\n' {
		return nil, errors.New("it does not end in a newline (cut short?)")
	}
	var out []setting
	for i, line := range bytes.Split(text[:len(text)-1], []byte("\n")) {
		s, err := lastLaunchLine(string(line))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		if s.Key == "" {
			continue
		}
		if slices.ContainsFunc(out, func(o setting) bool { return o.Key == s.Key }) {
			return nil, fmt.Errorf("line %d: %s is set twice", i+1, s.Key)
		}
		out = append(out, s)
	}
	return out, nil
}

// lastLaunchLine is one line's setting; no key for a comment.
func lastLaunchLine(line string) (setting, error) {
	if !utf8.ValidString(line) {
		return setting{}, errors.New("it is not UTF-8 text")
	}
	if strings.ContainsFunc(line, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return setting{}, errors.New("it holds a control or format character")
	}
	if strings.HasPrefix(line, "#") {
		return setting{}, nil
	}
	if m := formatLine.FindStringSubmatch(line); m != nil {
		return setting{lastLaunchFormat, m[1]}, nil
	}
	m := quotedLine.FindStringSubmatch(line)
	if m == nil || m[1] == lastLaunchFormat {
		return setting{}, fmt.Errorf("it is not KEY=\"value\" as ccy writes it: %q", line)
	}
	if !slices.Contains(lastLaunchKeys, m[1]) {
		return setting{}, fmt.Errorf("%s is not a key ccy writes", m[1])
	}
	return setting{m[1], m[2]}, nil
}

// writeLastLaunch replaces LastLaunch in checkout with text, which must parse, private (0600).
func writeLastLaunch(checkout string, text []byte) error {
	if _, err := parseLastLaunch(text); err != nil {
		return fmt.Errorf("refusing to write %s: %w", lastLaunchPath(checkout), err)
	}
	return checkoutfile.WritePrivate(checkout, LastLaunch, text)
}
