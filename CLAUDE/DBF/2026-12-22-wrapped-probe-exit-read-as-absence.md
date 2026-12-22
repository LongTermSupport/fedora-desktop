# Defence Before Fix report: a wrapped probe's exit read as absence (issue #719, part 2)

## Specification followed

Method specification 1.1.0, fetched by `refresh-spec.bash` on 2026-12-22.

## Toolchain

Pending: written once the remediation is complete.

## Defect and class

Pending.

## Rule

Pending.

## Proof

Pending.

## Independent search

Pending.

## Scope decision

Written at the reconciliation step, before the sweep, against the rule as of commit `e946c72b9`.

**The class, as named at attribution:** "A probe whose answer is read from its exit status alone,
where a non-zero status (any non-zero, or one code the probe's carrier can also produce) is taken
as the negative answer (absent, not installed, not running), although the command that carries
the probe can fail for its own reasons with the same status."

**Each part of the sentence, and whether the rule detects it:**

- "any non-zero ... taken as the negative answer": detected, in the `if`, `else`, after-the-`if`
  and tagless switch case forms, for `execx.ExitedNonZero` and `Code`/`ExitCode` `!= 0`, `> 0`,
  `>= 1` on an `ExitError` or a `Result`, and for a success test (`Code == 0`) whose answer is set
  only inside it. Shown by the `badexit` fixture (red) and the real tree (findings 1, 3, 7, 8).
- A command run's bare `err != nil` read as absence (any non-zero, and any failure to run):
  detected when the branch says so in words. Added after the search (finding 6); shown by the
  `badexit` fixtures `DebugInfo` and `BareIf` and the real tree (`tripwire.go:549`).
- "one code the probe's carrier can also produce": not detected. An in-class miss (findings 2, 4,
  5). Kept as the `beyondexit` fixture `ExactCode`.
- A non-zero test outside an `if` or a switch case (a returned or assigned boolean), a tagged
  switch on the code, and a bare `err != nil` behind a function that returns the error alone: not
  detected; in-class misses with no instance in the search. Kept in `beyondexit`.
- A path that hands the error to a call and still answers negative: not detected (the rule takes
  the call for a report). In-class where the call does not report; no instance in the search.
  Kept in `beyondexit` (`HandedOn`).

**Every finding of the search file**
(`CLAUDE/DBF/2026-12-22-wrapped-probe-exit-read-as-absence-search.md`):

| #   | Site                                                       | Marked                                                                                    |
| --- | ---------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| 1   | `internal/sysupdate/sysupdate.go:235-238` `userTool`       | caught (`sysupdate.go:236`), the originating instance                                     |
| 2   | `internal/ftpcamera/teardown.go:105-110` `firewallHas`     | inside the class, missed by the rule (exact code 1)                                       |
| 3   | `internal/sysupdate/sysupdate.go:250-263` `akmodsBuilding` | caught (`sysupdate.go:255`, the negated form)                                             |
| 4   | `internal/ftpcamera/remote.go:110-116` `findMount`         | inside the class, missed by the rule (exact code `findmntNone`, 1)                        |
| 5   | `internal/rclonerc/mounts.go:30-33` `Mounts`               | inside the class, missed by the rule (exact code 1 with empty stdout)                     |
| 6   | `internal/lightning/watch/tripwire.go:545-554`             | inside the class, missed by the first form; caught after the widening (`tripwire.go:549`) |
| 7   | `qa/changed/ahead.go:36-42`                                | caught (`ahead.go:40`)                                                                    |
| 8   | `qa/privatenames/publicrepos.go:108-118`                   | caught (`publicrepos.go:113`, the success test whose answer is set only inside it)        |

No finding is outside the class, so no Part B sentence is owed for one.

**Finding 6, widened.** The search found an instance the rule missed, and a rule can express it
(a command run's error is known by the call's result type). Clause 3.1, step 3: "Widen the
[Class] if the search found [Instances] the [Rule] would miss; narrow it if the [Rule] would match
code that does not carry the [Hazard]." The widening is commit `e946c72b9`, red on its own
fixtures and on `tripwire.go:549`.

**Findings 2, 4 and 5: a toolchain gap.** An exact code is the answer only when no carrier
produces it: firewall-cmd's `--query-*` and findmnt exit 1 for a plain "no", and sudo and findmnt
also exit 1 for their own failures, while `getent` 2 or `podman exists` 1 under no wrapper are
sound. Telling them apart needs each program's exit table and the carrier the call goes through
(a `sudo` wrapper several calls away), which no rule over one package's syntax and types has, and
a bespoke detector would be that table, not a reading of the code. Clause 3.2: "Only where a
bespoke [Detector] is not practical either is the [Class] undefended. That is a **[Toolchain] gap
and MUST be recorded as one**, with the reason a bespoke [Detector] was not practical, rather
than treated as the [Defect] being out of scope." It is recorded in the rule's Known limits in
`CLAUDE/GoProjectRules.md`. The rule is narrower than the search showed for this part, so the
section 4 bullet also applies, and the part left undefended is referred: "Leaving a [Rule]
narrower than an independent search under clause 3.1 showed it should be, where the reason is
that the wider check is harder to build without [False positives] rather than that the [Hazard]
is absent from what it would add. The [Instances] the search found are fixed regardless; what
stays with the [Owner] is the [Class] left partly undefended." The three instances are fixed and
counted under Fixes.

**The handed-on exclusion.** The rule passes over a path that hands the error or the result to a
call. That is precision where the call reports the failure (`r.failed(line, err)`, `v.failed(..., res.Stdout)`), but I cannot write that the hazard cannot arise where the call only prints it
beside a negative answer, so it is not a Narrowing. Section 4: "Uncertainty is itself an
[Escalation] trigger. Where the [Practitioner] is not confident that code they are about to
exclude is free of the [Hazard], that exclusion is a [Suppression] and belongs to the [Owner],
whatever it is called." It is referred, with no instance found by the search there.

**Exclusions written as Narrowings** (clause 3.3 Part B: "Can the [Practitioner] write down why
the [Hazard] cannot arise in the code being excluded? If they can, the exclusion is a
[Narrowing], it is theirs to make, and they record that sentence."):

- A path ending in a `return` with a non-nil error: "the non-zero exit is returned as a failure,
  so no negative answer is given on it." Confirmed by the sweep: every such path in both modules
  returns or wraps the exit.
- A stated default (constants, none `false`, `0` or `""`): "the value is not a negative answer, so
  nothing is skipped, removed or changed as absent on it" (`open`'s tput width 80, `"unknown"`, an
  exit status such as `ExitCannotRun`). Confirmed by reading the sites the first sweep reported
  and this exclusion clears (`qa/helpertests/run.go:304`, `qa/plantests/run.go:386`).
- A condition that also reads the probe's `Stderr`: "the second test is the one the carrier
  cannot pass, so the exit alone is not read as the answer." Confirmed by search: the sites
  (`chatclientinfo`, `nvidiastatus`, `sudo`'s password case) test a phrase the tool prints.
- A success test with no `else` whose body assigns nothing declared before it
  (`qa/changed/run.go:607` marks a result in place): "no answer is set on success alone, so the
  other exits leave nothing at a negative value." Confirmed by reading the one site.

## Sweep and count

Pending.

## Fixes

Pending.

## Decisions referred to the owner

Pending.

## Permanence

Pending.

## Toolchain and detector gaps

Pending.

## The original defect

Pending.

## Conformance review

Pending.
