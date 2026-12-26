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

The table has eight rows: the four rules that were out of step, and the four others the independent
search named as likely.

**Next wider rule, not built:** the same measure for every rule of every rule file. See the gap below.

## Proof

- **Red:** commit `8bfb620e1`, the test alone with the three old rules. A file eight times as long
  took 51 times (`walk-open`), 66 times (`exit-count`) and 47 times (`path-run-import`) as long.
- **Red, second:** commit `06f683536`, the row for `ccy-host-checkout-path-by-name`
  (`.semgrep/bash-conventions.yml`) alone: 73 times.
- **Green:** all eight rows pass with the changed rules.
- `(cd src-go/qa && go test -count=1 -run TestARuleTakesTimeInStepWithTheFile ./sttrules/)`

The other four rows were never red: their rules were in step when measured. They hold the measurement.

## Independent search

[2026-12-26-rule-time-out-of-step-search.md](2026-12-26-rule-time-out-of-step-search.md): a separate
agent, by text search and by reading, with no sight of the test. It named seven rules as likely and
six as unsure, and says what each technique found that the other could not.

Its limit: it ran nothing. So every rule was measured afterwards (next section).

## Scope decision

The class sentence, unchanged: a semgrep rule whose matching time grows faster than the length of the
file it reads.

- *"a semgrep rule"*: eight rules have a row. The others are measured in this record and held by no
  row: an in-class miss of the test, handled as the gap below.
- *"whose matching time"*: semgrep's own figure for each rule and file.
- *"grows faster than the length of the file"*: shown by the red run.

| Search finding                          | Measured, for a file 8 times as long | Verdict                        |
| --------------------------------------- | ------------------------------------ | ------------------------------ |
| `walk-open` 35                          | 51 times                             | in the class; fixed; has a row |
| `exit-count` 31                         | 66 times                             | in the class; fixed; has a row |
| `path-run-import` 26                    | 47 times                             | in the class; fixed; has a row |
| `statvfs-size` 30                       | 7.9 times                            | in step; has a row             |
| `speech-to-text` 316                    | 6.0 times                            | in step; has a row             |
| `speech-to-text` 148                    | 3.7 times                            | in step; has a row             |
| `bash-conventions` 993                  | 5.6 times                            | in step; has a row             |
| `bash-conventions` 839, unsure          | 73 times                             | in the class; fixed; has a row |
| `bash-conventions` 1373, unsure         | 67 times, 1.9 s                      | bounded, see below; no row     |
| `speech-to-text` 206, unsure            | 37 times, 1.0 s                      | bounded, see below; no row     |
| `bash-conventions` 373 and 1424, unsure | 7.4 and 5.6 times                    | in step; no row                |
| `hook-handlers` 122, unsure             | 11 times                             | in step; no row                |
| `secret-screen`, not searched           | read; one join of the bounded kind   | see below; no row              |

For the four likely ones in step: the hazard cannot arise from the shape the search named, because the
measured time follows the file's length on a file made of that shape.

Clause 3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn too
narrowly and the [Rule] MUST be widened until it catches them." The rules the search was unsure of
were first measured on their own fixtures only, which showed nothing. Measured again on files made for
each, one more is an instance and has its row and its fix.

**Left without a row, and why the hazard cannot arise there.** Three joins grow faster than the file,
but only with the very things their rule is about, never with the code around them. Reaching the time
limit takes thousands of them in one file:

| Join                                                          | Time for a file of them | Most in one tracked file |
| ------------------------------------------------------------- | ----------------------- | ------------------------ |
| `plan-kept-repo-by-directory`: a kept repository, a later use | 1.9 s for 800           | 13                       |
| `stream-stand-in-not-a-text-stream`: a stand-in class, a use  | 1.0 s for 800           | 6                        |
| `exit-count`: a function reading a status, a later function   | 3 s for 160             | 51 reads of a status     |

`secret-on-normal-screen` has the same join as the first (a value taken from a secret store, a later
print of it); at most 3 in one file. It was read, not timed on a file of them. The counts are text searches of the tracked files. In all of them
a file at the limit would hold over a hundred times what any file holds today, except `exit-count`,
where it is about twenty times.

## Sweep and count

- **Scope:** all 84 rules in `.semgrep/`.
- **By file:** every rule file over the 24 longest tracked files of each kind it reads. After the
  change the slowest is `walk-open` at 11.2 s, on the longest Python file in the repository
  (643 KB); then `hook-handlers` 6.4 s, `speech-to-text` 4.1 s, `statvfs-size` 3.0 s and `arch-pin`
  1.7 s on the same file. Everything else is under 1 s. The limit is 120 s.
- **By growth:** every rule over every fixture, once and written out eight times. No rule's time on
  the longer files passes 5.5 s.
- **Shell rules:** each of the 37 rules in `bash-conventions.yml` alone, on 256 KB and on 1 MB of their
  fixture: at most 2.1 s.
- **Count:** four instances.

## Fixes

Each was examined on its own.

1. `walk-open.yml`: the conditions on a check's text stand inside the `pattern-inside` they belong
   to, so a branch that is no check is dropped before it is paired with the code around it.
2. `exit-count.yml`: where a function is defined before its caller, the pattern asks that it reads
   the exit status.
3. `path-run-import.yml`: the main block is found by its text. It now also finds the block spelt with
   single quotes, other spacing, brackets or an `elif`, and a file whose import comes after the block.
4. `bash-conventions.yml`: the checkout-path rule no longer takes a here-string for the start of a
   heredoc, so it does not look for an end that never comes. It now judges the lines between a
   here-string and a later line that holds its word, which it passed over; the fixture has that case.

**No finding was lost.** Old and new rules ran over all 465 tracked Python files with the rules' own
exclusions taken out, so that fixtures were judged too. Both found the same places:

| Rule file         | Findings, old and new | Matching time, old | New    |
| ----------------- | --------------------- | ------------------ | ------ |
| `walk-open`       | 29 and 29             | 425.3 s            | 57.6 s |
| `exit-count`      | 9 and 9               | 116.9 s            | 3.7 s  |
| `path-run-import` | 8 and 8               | 52.5 s             | 2.8 s  |

The checkout-path rule was compared the same way over 791 tracked files (everything under `files/` and
`scripts/`, and every shell script): 84 findings before and 85 after, the one more being the new case
in its fixture.

The time limit is unchanged, and no file was excluded or split.

**What is left in `exit-count`:** functions that do read an exit status are still paired with every
later function. In a file made only of such functions, eight times the length takes 37 times as long:
3 s for 160 of them, where the old rule took 10.7 s. The rule's own comment says so.

## Decisions referred to the owner

One: whether the class may stay without a detector beyond the eight rows. It falls under "Deciding
that a [Class] will not be defended at all, where a [Rule] for it is achievable", if the static form
below counts as achievable. Fixed: four. Remaining known instances: none, apart from the bounded
joins above. Default: the test stays as it is, and a new rule of this shape takes a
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
