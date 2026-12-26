# Defence Before Fix: a semgrep rule whose time grows faster than the file (issue #771)

## Specification followed

Method specification 1.1.0, cached copy, with toolchain specification 0.2.0 and detector
specification 1.0.0.

## Toolchain

- Language of the defect: semgrep rule files (YAML), run by the Go gates. Guides used: Go, and the
  fallback guide for the rule files, which have none.
- Entry points: `scripts/qa-all.bash`, and `scripts/qa-changed.bash` for a change.
- Host: a Go test in `src-go/qa/sttrules`, the engine's own package. Why it is not a detector, and
  what follows from that, is under "Toolchain and detector gaps".
- Calibration: the time semgrep itself reports for matching, never the time of day; a file eight
  times as long may take 24 times as long.

## Defect and class

- **Instance:** `walk-opens-non-regular-file` (`.semgrep/walk-open.yml`) and
  `exit-count-read-as-code` (`.semgrep/exit-count.yml`) ran into the 120 s limit for one rule on one
  file, on a machine that was doing other work.
- **Class:** a semgrep rule whose matching time grows faster than the length of the file it reads.
- **Hazard:** on a long file the gate gives no verdict, so a change waits or a finding goes unseen.
- **The reported behaviour** (a gate without a verdict) is already pinned: the engine exits 2 and
  names the file when semgrep reports a time-out, and its own tests hold that.

## Rule

`TestARuleTakesTimeInStepWithTheFile` (`src-go/qa/sttrules/rulegrowth_test.go`). For each row it
writes a file and one eight times as long, runs the real semgrep with the project's own rule file on
both, and compares the matching times. Each file ends in one place the rule must find, which shows
that it was judged. Documented in [QA.md](../QA.md#changing-a-gate).

The table has seven rows: the three rules that were out of step, and the four others the independent
search named as likely.

**Next wider rule, not built:** the same measure for every rule of every rule file. See the gap below.

## Proof

- **Red:** commit `8bfb620e1`, the test alone with the three old rules. A file eight times as long
  took 51 times (`walk-open`), 66 times (`exit-count`) and 47 times (`path-run-import`) as long.
- **Green:** all seven rows pass with the changed rules.
- `(cd src-go/qa && go test -count=1 -run TestARuleTakesTimeInStepWithTheFile ./sttrules/)`

The four rows added after the red commit were never red: their rules were in step when measured.
They hold the measurement.

## Independent search

[2026-12-26-rule-time-out-of-step-search.md](2026-12-26-rule-time-out-of-step-search.md): a separate
agent, by text search and by reading, with no sight of the test. It named seven rules as likely and
six as unsure, and says what each technique found that the other could not.

Its limit: it ran nothing. So every rule was measured afterwards (next section).

## Scope decision

The class sentence, unchanged: a semgrep rule whose matching time grows faster than the length of the
file it reads.

- *"a semgrep rule"*: seven rules have a row. The others are measured in this record and held by no
  row: an in-class miss of the test, handled as the gap below.
- *"whose matching time"*: semgrep's own figure for each rule and file.
- *"grows faster than the length of the file"*: shown by the red run.

| Search finding                            | Measured, for a file 8 times as long       | Verdict                        |
| ----------------------------------------- | ------------------------------------------ | ------------------------------ |
| `walk-open` 35                            | 51 times                                   | in the class; fixed; has a row |
| `exit-count` 31                           | 66 times                                   | in the class; fixed; has a row |
| `path-run-import` 26                      | 47 times                                   | in the class; fixed; has a row |
| `statvfs-size` 30                         | 7.9 times                                  | in step; has a row             |
| `speech-to-text` 316                      | 6.0 times                                  | in step; has a row             |
| `speech-to-text` 148                      | 3.7 times                                  | in step; has a row             |
| `bash-conventions` 993                    | 5.6 times                                  | in step; has a row             |
| the six unsure rules, and `secret-screen` | under 3 s on every fixture 8 times as long | no sign of it; no row          |

For the four in step: the hazard cannot arise from the shape the search named, because the measured
time follows the file's length on a file made of that shape.

Clause 3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn too
narrowly and the [Rule] MUST be widened until it catches them." Every rule the search called likely
has a row, so the search found none that the test misses.

## Sweep and count

- **Scope:** all 84 rules in `.semgrep/`.
- **By file:** every rule file over the 24 longest tracked files of each kind it reads. After the
  change the slowest is `walk-open` at 11.2 s, on the longest Python file in the repository
  (643 KB); then `hook-handlers` 6.4 s, `speech-to-text` 4.1 s, `statvfs-size` 3.0 s and `arch-pin`
  1.7 s on the same file. Everything else is under 1 s. The limit is 120 s.
- **By growth:** every rule over every fixture, once and written out eight times. No rule's time on
  the longer files passes 5.5 s.
- **Count:** three instances.

## Fixes

Each was examined on its own.

1. `walk-open.yml`: the conditions on a check's text stand inside the `pattern-inside` they belong
   to, so a branch that is no check is dropped before it is paired with the code around it.
2. `exit-count.yml`: where a function is defined before its caller, the pattern asks that it reads
   the exit status.
3. `path-run-import.yml`: the main block is found by its text. It now also finds the block spelt with
   single quotes, other spacing, brackets or an `elif`, and a file whose import comes after the block.

**No finding was lost.** Old and new rules ran over all 465 tracked Python files with the rules' own
exclusions taken out, so that fixtures were judged too. Both found the same places:

| Rule file         | Findings, old and new | Matching time, old | New    |
| ----------------- | --------------------- | ------------------ | ------ |
| `walk-open`       | 29 and 29             | 425.3 s            | 57.6 s |
| `exit-count`      | 9 and 9               | 116.9 s            | 3.7 s  |
| `path-run-import` | 8 and 8               | 52.5 s             | 2.8 s  |

The time limit is unchanged, and no file was excluded or split.

**What is left in `exit-count`:** functions that do read an exit status are still paired with every
later function. In a file made only of such functions, eight times the length takes 37 times as long:
3 s for 160 of them, where the old rule took 10.7 s. The rule's own comment says so.

## Decisions referred to the owner

One: whether the class may stay without a detector beyond the seven rows. It falls under "Deciding
that a [Class] will not be defended at all, where a [Rule] for it is achievable", if the static form
below counts as achievable. Fixed: three. Remaining known instances: none, apart from the bounded
case in `exit-count` above. Default: the test stays as it is, and a new rule of this shape takes a
row.

## Permanence

The test runs in the Go gate, which `scripts/qa-all.bash` and CI run. `scripts/qa-routing.tsv` sends a
change to any of the six rule files the rows name to this package, so `scripts/qa-changed.bash` runs
it too.

## Toolchain and detector gaps

- **The defence is a test, and clause 3.2 says "A test MUST NOT serve as the [Detector]."** The class
  is a property of a run: reading a rule file does not show it. The static form considered was a
  check for a `pattern-inside` that joins two distant parts of a file. It would report the four rules
  measured as in step above. Measuring every rule without a row does not work either: the file has to
  be made of what that rule reads and passes over, and a rule's own fixture written out many times did
  not separate the old `walk-open` rule from the new one.
- **semgrep's own cost for each match.** For a rule in semgrep's `generic` language, one expression
  that stays on a single line took 9 times as long on a file 4 times as long, when the number of
  matches grew with the file. That comes from the engine, not from how a rule is written. Its size
  here: `secret-in-argv`, the rule with most of it, took 0.65 s to 0.85 s on 260 KB of its own
  fixture, with 544 findings in it.

## The original defect

The two gates now read the longest file in 11.2 s and under 1 s. The test above reproduces the defect
on the old rules and passes on the new ones.

## Conformance review

Pending.
