package probeexit

import (
	"slices"
	"testing"
)

// A heredoc the script runs as a shell script is judged as a script, at its own lines.
func TestAHeredocRunAsAScriptIsJudged(t *testing.T) {
	cases := map[string]struct {
		script string
		want   []int
	}{
		"fed to a shell": {
			"set -euo pipefail\nbash <<'EOF'\nif getent passwd u >/dev/null; then\n  exit 1\nfi\nEOF\n",
			[]int{3},
		},
		"fed to a shell in a guest": {
			"lxc-attach -n c -- sh -s -- a <<'EOF'\nif ! pgrep -x x >/dev/null; then echo gone; fi\nEOF\n",
			[]int{2},
		},
		"fed to ssh": {
			"ssh -o BatchMode=yes host <<EOF\nrpm -q foo || echo none\nEOF\n",
			[]int{2},
		},
		"piped into a shell": {
			"cat <<'EOF' | sudo bash\nif ! systemctl is-active -q u; then echo off; fi\nEOF\n",
			[]int{2},
		},
		"captured and run by sh -c": {
			"X=\"$(\n  cat <<'EOF'\nset -eu\nif getent passwd \"$1\" >/dev/null; then\n  exit 1\nfi\nEOF\n)\"\nrun guest sh -c \"${X}\" sh u\n",
			[]int{4},
		},
		"read and run through a here-string": {
			"read -r -d '' X <<'EOF'\nif ! pgrep -x x; then echo gone; fi\nEOF\nbash -s <<<\"$X\"\n",
			[]int{2},
		},
		"a shebang script": {
			"cat >\"$d/stub\" <<'EOF'\n#!/usr/bin/env bash\nif ! pgrep -x x; then echo gone; fi\nEOF\n",
			[]int{3},
		},
		"an unquoted heredoc's escapes are removed by the outer shell": {
			"bash <<EOF\ni=\\$((i + 1))\nif ! pgrep -x \"\\${name}\"; then echo gone; fi\nEOF\n",
			[]int{3},
		},
		"an expansion of the outer script is not re-read": {
			"bash <<EOF\necho $(\n  printf x\n)\nif ! pgrep -x x; then echo gone; fi\nEOF\n",
			[]int{5},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			found, err := Findings(c.script)
			if err != nil {
				t.Fatal(err)
			}
			if got := lines(found); !slices.Equal(got, c.want) {
				t.Fatalf("want %v, reported %v", c.want, found)
			}
		})
	}
}

// A heredoc that is data, not a script the code runs, is not judged as one.
func TestAHeredocThatIsDataIsNotJudged(t *testing.T) {
	for name, script := range map[string]string{
		"a config file":           "cat >/etc/x.conf <<'EOF'\nif ! pgrep -x x; then echo gone; fi\nEOF\n",
		"the input of a program":  "grep -q sh <<'EOF'\nif ! pgrep -x x; then echo gone; fi\nEOF\n",
		"a shell given a script":  "bash -c 'cat >/f' <<'EOF'\nif ! pgrep -x x; then echo gone; fi\nEOF\n",
		"captured and only shown": "X=$(cat <<'EOF'\nif ! pgrep -x x; then echo gone; fi\nEOF\n)\nprintf '%s\\n' \"$X\"\n",
		"a Python script":         "python3 - <<'EOF'\nimport os\nEOF\n",
	} {
		t.Run(name, func(t *testing.T) {
			found, err := Findings(script)
			if err != nil {
				t.Fatal(err)
			}
			if len(found) != 0 {
				t.Fatalf("reported %v", found)
			}
		})
	}
}

// A heredoc script that does not parse is an error: the rule has not judged it.
func TestAHeredocScriptThatDoesNotParseIsAnError(t *testing.T) {
	if _, err := Findings("bash <<'EOF'\nif then fi ((\nEOF\n"); err == nil {
		t.Fatal("an unparsable heredoc script was judged")
	}
}
