# A host-only run is scrubbed on every way it ends (issue #799)

Specification: Defence Before Fix 1.1.0, clause 3.2 (a class no detector is practical for).

## The class

A step that a run owes on every way it ends is written on one of those ways only.

## Why no rule

Clause 3.2: "Only where a bespoke [Detector] is not practical either is the [Class] undefended. That
is a **[Toolchain] gap and MUST be recorded as one**, with the reason a bespoke [Detector] was not
practical".

- Which step a run owes on every end is a decision of its specification (here E45 of
  [SPEC-vmtest.md](../Plan/00192-bash-line-in-the-sand-go-for-tooling/SPEC-vmtest.md)). The code
  does not say it: a call before one return and not before another is the usual shape of sound code.
- A rule could be told the one function by name. This module has one such step, called from two
  places, so the rule would judge one name in one file, which the test below judges by running it.
- The next wider rule, "a function called before some returns only", would report most of the
  module.

The gap is open to revisit when a second step of this kind is written: the rule would then take a
marker on the function that is owed.

## What holds it instead

`TestFaultInjectionOverWholeRuns` makes each command of a passing run fail in turn. For a run whose
guest was given a secret it asks that the transcript was redacted and verified once, after the guest
was removed. A step added to the run later is covered without a new case, and the test fails if
fewer than five of the faults fall in the part it is about.

`TestE45ScrubOnEveryEnd` adds an interrupted run, and a scrub that fails after the run has already
failed. `TestE45ScrubOutlivesAnInterrupt` interrupts the scrub itself, `TestE45ScrubIsBounded` holds
its own bound, and `TestE44HostOnlyRun` its order. A new kind of end needs a case of its own.

- Red: the tests alone, in the commit before the change, `go test ./internal/vmtest/`.
- Green: the same command on the commit after it.
