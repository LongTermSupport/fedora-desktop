package checkoutpin

import (
	"fmt"
	"slices"
)

// LevelEnv is the launcher's environment variable that sets how strictly the pinned checkout
// files are held (fedora-desktop issue #524). It is the host's own setting, read from the
// environment of the launcher, the restore and ccy-teams, never from a checkout file: a
// container writes its checkout, ccy.env and ccy.env.local included.
const LevelEnv = "CCY_PIN_LEVEL"

// Level is how strictly a pinned file's content is held to the content approved:
//
//   - LevelRelaxed (the default) never refuses a start. A file changed since the last start is
//     applied, and the team's coordinator is told once per content.
//   - LevelBalanced refuses only a change that widens access past the content approved (Reach,
//     Widening); a change within it is applied and told as relaxed tells it. Running
//     `ccy-teams approve` is the approval, with no question and no terminal needed, so the
//     team's coordinator seat can give it.
//   - LevelMax refuses any content not approved, and only a person at a terminal answering yes
//     approves (Plan 00266 as built).
type Level string

// The levels.
const (
	LevelRelaxed  Level = "relaxed"
	LevelBalanced Level = "balanced"
	LevelMax      Level = "max"
)

var levels = []Level{LevelRelaxed, LevelBalanced, LevelMax}

// LevelFrom is the level getenv sets: relaxed when LevelEnv is unset or empty; any other value
// but the three names is an error, so a misspelt level never runs as another.
func LevelFrom(getenv func(string) string) (Level, error) {
	v := Level(getenv(LevelEnv))
	switch {
	case v == "":
		return LevelRelaxed, nil
	case slices.Contains(levels, v):
		return v, nil
	}
	return "", fmt.Errorf("%s=%q is not a pin level: set it to relaxed (the default), balanced or max, or unset it", LevelEnv, string(v))
}
