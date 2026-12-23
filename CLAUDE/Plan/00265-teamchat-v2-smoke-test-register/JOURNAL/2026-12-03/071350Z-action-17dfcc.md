## 07:13 · action · —

CI on 8dddc2c79 failed in go-qa's project analyzers: three project_duration_overflow findings
(keeper/seats.go readSignal, link/opsignal.go notice twice), a Duration built from the signal's
minutes, a number bounded only by state's decoder in another package, which the rule cannot see.

Class: an existing project rule (project_duration_overflow) already names it; no new detector.
Red: link TestASignalPastItsBoundIsNotCurrent, a warning of 10081 minutes (past the week the
file allows) was current and told. Fix: state.OperatorSignal.UntilMS works out a signal's time
in one place, refusing a signal that breaks the file's rules (so minutes are at most a week and
the millisecond sum stays in int64); the keeper and the link both use it, and the link's
minutes-left is integer milliseconds, with no Duration from a number. CancelFresh moved to state
(it was defined twice). State test TestOperatorSignalUntilMS covers a week plus one and MaxInt.
