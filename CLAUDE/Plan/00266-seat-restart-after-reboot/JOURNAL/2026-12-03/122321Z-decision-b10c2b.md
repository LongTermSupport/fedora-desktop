## 12:23 · decision · —

DBF follow-ups of the stat sweep (decision (b) of the coordinator): class 1, the `err == nil` form,
and class 2, "a caller folds a distinct error back into one".

Class 1. The rule project_stat_error_dropped now also flags a stat whose error is only compared
with nil in either direction. It was red first on fixtures (two commits: the red, then the rule).
The sweep found 61 sites (56 in src-go, 5 in src-go/qa) and the independent search had named 56
confident and 7 unsure: every confident one and the unsure ones are among the 61 except three the
analyzer cannot reach (two stats through a function value or field, outside the rule; one site under
the `tuwunel` build tag, fixed with a vet run under that tag). All fixed test first in five groups.
Two bool helpers other packages use as seams were done by hand: `ccyenv.InContainerAt` returns
(bool, error) and `InContainer` refuses (is true) when /workspace cannot be looked at, because it
guards a host tool; `term.FileIsTerminal` asks the terminal (termios) when /dev/null cannot be
looked at.

Class 2. Named: a caller folds a distinct error back into one (the shape that kept
`transcript.For`'s defect alive in conversation). The rule project_error_folded_to_absence flags an
`if err != nil` that says a thing is absent and never examines the error. Red on its fixtures, and
on the history: four findings in internal/conversation at 5f561ee8c^, the sites the plan named. The
first sweep found 54 (40 and 14). Fixed 53 in four groups, test first. Two rule gaps the groups
found were fixed in the rule with a fixture each (generic errors.AsType; a multi-line usage text).
One site is left and the rule is NOT registered in All(): keeper/seats.go:234 (and :254, whose
error is examined to pick the decode refusal while the rest still folds) publish the report code
`missing` for any failure to watch or read the desired file, which membership_test.go pins as the
contract of B 2.10. A new code (`unreadable`) is a contract change in state.desiredCodes and
wire.desiredOf, an older reader would refuse it: the owner's decision, referred with the count
fixed (53), the count remaining (1 flagged, 1 not flagged), what stopped it and the proposal.

Also for the owner: the vmtest `readable` possible false alarm and the stats only a race reaches
(unchanged from the sweep); stats through a function value are a toolchain gap.
