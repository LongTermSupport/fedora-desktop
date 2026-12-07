package checkoutpin

import (
	"strings"
	"testing"
)

// L1: unset or empty is relaxed; each of the three names is itself; anything else is an error
// naming the variable, the value and the three levels.
func TestLevelFrom(t *testing.T) {
	for value, want := range map[string]Level{"": LevelRelaxed, "relaxed": LevelRelaxed, "balanced": LevelBalanced, "max": LevelMax} {
		got, err := LevelFrom(func(k string) string { return map[string]string{LevelEnv: value}[k] })
		if err != nil || got != want {
			t.Errorf("LevelFrom(%q) = %q, %v", value, got, err)
		}
	}
	for _, bad := range []string{"Max", "strict", "off", " max"} {
		_, err := LevelFrom(func(k string) string { return map[string]string{LevelEnv: bad}[k] })
		if err == nil {
			t.Errorf("LevelFrom(%q) passed", bad)
			continue
		}
		for _, want := range []string{LevelEnv, "relaxed", "balanced", "max"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("LevelFrom(%q) error %q lacks %q", bad, err, want)
			}
		}
	}
}
