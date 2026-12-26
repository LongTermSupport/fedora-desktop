package downloadfail

import "testing"

// Only a RUN instruction is shell; every line keeps its place.
func TestTheShellOfADockerfileIsItsRunInstructions(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ in, want string }{
		"other instructions": {"FROM x (y\n# a (comment\nLABEL a=\"b\" \\\n  c=(d\nRUN true\n", "\n\n\n\ntrue\n"},
		"a long one":         {"RUN a && \\\n    b\nENV c=(d\n", "a && \\\n    b\n\n"},
		"a comment inside":   {"RUN a && \\\n  # why (this\n\n    b\n", "a && \\\n\\\n\\\n    b\n"},
		"its options":        {"RUN --mount=type=cache,target=/c --network=none a\n", "a\n"},
		"lower case":         {"run\ta\n", "a\n"},
		"not the word":       {"RUNNER a\n", "\n"},
		"no last newline":    {"FROM x\nRUN a", "\na"},
	} {
		if got := runInstructions(c.in); got != c.want {
			t.Errorf("%s:\ngot  %q\nwant %q", name, got, c.want)
		}
	}
}

// A here-document's lines are the instruction's own: a script for RUN, a file for COPY.
func TestAHereDocumentInADockerfile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ in, want string }{
		"a script":    {"RUN <<EOF\na\n  b\nEOF\nENV c=(d\n", "\na\n  b\n\n\n"},
		"quoted":      {"RUN <<-'END'\na\n\tEND\nRUN b\n", "\na\n\nb\n"},
		"to a shell":  {"RUN bash <<EOF\na\nEOF\n", "bash <<EOF\na\nEOF\n"},
		"a copy":      {"COPY <<EOF /x\nRUN a\nEOF\nRUN b\n", "\n\n\nb\n"},
		"a here-word": {"RUN cat <<<x\nENV y=(z\n", "cat <<<x\n\n"},
	} {
		if got := runInstructions(c.in); got != c.want {
			t.Errorf("%s:\ngot  %q\nwant %q", name, got, c.want)
		}
	}
}
