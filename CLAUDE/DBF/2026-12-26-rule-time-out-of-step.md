# Defence Before Fix: a semgrep rule whose time grows faster than the file (issue #771)

**This record claims no conformance.** The class is held by a test, and the method does not accept a
test as the detector. That is a toolchain gap under clause 3.2, referred to the owner below.

## Specification followed

Method specification 1.1.0, cached copy, with toolchain specification 0.2.0 and detector
specification 1.0.0.

## Toolchain

- Language of the defect: semgrep rule files (YAML), run by the Go gates. Guides used: Go, and the
  fallback guide for the rule files, which have none.
- Entry points: `scripts/qa-all.bash`, and `scripts/qa-changed.bash` for a change.
- Host: a Go test in `src-go/qa/sttrules`, the engine's own package.
- Calibration: the time semgrep itself reports for matching, never the time of day.

## Defect and class

- **Instance:** `walk-opens-non-regular-file` (`.semgrep/walk-open.yml`) and
  `exit-count-read-as-code` (`.semgrep/exit-count.yml`) ran into the 120 s limit for one rule on one
  file, on a machine that was doing other work.
- **Class:** a semgrep rule whose matching time grows faster than the length of the file it reads.
- **Hazard:** on a long file the gate gives no verdict, so a change waits or a finding goes unseen.
- **The reported behaviour**, a gate without a verdict, is exit 2 with the file named.
  `TestATimeoutOnOneFileIsExitTwoNamingTheFile` holds that for a scan, and
  `TestASelfTestTimeoutIsAFailedFixture` holds exit 1 for the rule's own fixture.

## Rule

`TestARuleTakesTimeInStepWithTheFile` (`src-go/qa/sttrules/rulegrowth_test.go`). For each row it
writes a file and one eight times as long, runs the real semgrep with the project's own rule file on
both, and compares the matching time of the named rule alone. The smaller file is measured three times
and the least time counts. Each file ends in one place the rule must find, which shows that it was
judged.

- **The limit is 24 times the time for 8 times the length.** Growth up to about the power of 1.5
  passes. The limit stands where the changed rules pass on a busy machine, not where step ends.
- **Eight rows, seven rules of 84, in five of the 21 rule files.**
- **Message:** the rule, what its file is made of, the growth measured, the limit, and
  `See CLAUDE/QA.md "Changing a Gate"` ([QA.md](../QA.md#changing-a-gate)).
- **A second test**, `TestExitCountPassesOverAFileThatNamesNoRPM`, holds that `exit-count` takes no
  matching time on a file that names no rpm. That is all it shows.

**Next wider rule, not built:** the same measure for every rule. See the gaps below.

## Proof

| Commit      | What it holds                                                        | Red on                                                                                |
| ----------- | -------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| `8bfb620e1` | the test, with new cases in the exit-count fixture and spelling test | `walk-open` 51 times, `exit-count` 66, `path-run-import` 47                           |
| `06f683536` | the row for `ccy-host-checkout-path-by-name` on here-strings         | 73 times                                                                              |
| `c92b544c5` | the rule measured alone, two more rows, more shapes a rule must keep | `exit-count` on statuses read 35 times, checkout path on shifts 70; eight lost shapes |
| `f4a197514` | the changes to three rules, and the test for a scan's time-out       | nothing: green                                                                        |
| `383db756c` | four more ways to write a main block                                 | all four                                                                              |
| `0185df36d` | the last change to `path-run-import`                                 | nothing: green                                                                        |

The growth on the final rules, for a file 8 times as long:

| Rule                                  | File made of       | Small    | Large    | Growth | Seen red |
| ------------------------------------- | ------------------ | -------- | -------- | ------ | -------- |
| `walk-opens-non-regular-file`         | plain ifs          | 0.0504 s | 0.3624 s | 7.2    | yes      |
| `path-run-import-unbootstrapped`      | functions          | 0.0126 s | 0.0821 s | 6.5    | yes      |
| `ccy-host-checkout-path-by-name`      | here-strings       | 0.0047 s | 0.0517 s | 11.0   | yes      |
| `ccy-host-checkout-path-by-name`      | shifts             | 0.2330 s | 3.8916 s | 16.7   | yes      |
| `statvfs-block-size`                  | attributes read    | 0.0286 s | 0.2596 s | 9.1    | no       |
| `completion-published-before-cleanup` | locked writes      | 0.0293 s | 0.1312 s | 4.5    | no       |
| `test-deadline-under-ten-steps`       | plain statements   | 0.0080 s | 0.0391 s | 4.9    | no       |
| `loop-stdin-swallowed-by-ssh`         | functions with ssh | 0.0047 s | 0.0370 s | 7.8    | no       |

The four rows never seen red are not shown able to fail. Their rules were in step when first measured.

`(cd src-go/qa && go test -count=1 -run 'TakesTimeInStep|PassesOver|TimeoutOnOneFile' ./sttrules/)`

## Independent search

[2026-12-26-rule-time-out-of-step-search.md](2026-12-26-rule-time-out-of-step-search.md): a separate
agent, by text search and by reading. It named seven rules as likely and six as unsure. It ran
nothing, and it did not read `secret-screen.yml`.

**Third technique, by measurement, made by the author of the fix:** every rule of all 21 rule files,
`secret-screen.yml` included, over its own fixture repeated to at least 200 lines and over one eight
times as long. 90 measures. Apart from `exit-count` (78 times, 21.8 s), none grew more than 23 times
or took more than 3.4 s. It found no rule the first two techniques had not named, so the search ends
there. What only it could show: `secret-on-normal-screen`, which nobody had searched, is in step on its
fixture. What it cannot show: a cost that comes from code the fixture does not hold.

## Scope decision

The class sentence, unchanged: a semgrep rule whose matching time grows faster than the length of the
file it reads.

- *"a semgrep rule"*: seven rules have a row. The other 77 are an in-class miss of the test, handled
  as the gap below.
- *"whose matching time"*: semgrep's own figure for each rule and file.
- *"grows faster than the length of the file"*: shown by the red runs, above the power of 1.5.

| Search finding                          | Growth when measured | Verdict                                |
| --------------------------------------- | -------------------- | -------------------------------------- |
| `walk-open` 35                          | 51 times             | in the class; fixed; row               |
| `path-run-import` 26                    | 47 times             | in the class; fixed; row               |
| `bash-conventions` 839, unsure          | 73 and 70 times      | in the class; fixed; two rows          |
| `exit-count` 31                         | 66 times             | in the class; fixed in part; see below |
| `bash-conventions` 1373, unsure         | 67 times             | in the class; not fixed; referred      |
| `speech-to-text` 206, unsure            | 37 times             | in the class; not fixed; referred      |
| `secret-screen`, not searched           | 58 times             | in the class; not fixed; referred      |
| `statvfs-size` 30                       | 9.1 times            | in step; row                           |
| `speech-to-text` 316 and 148            | 4.5 and 4.9 times    | in step on the shape named; rows       |
| `bash-conventions` 993                  | 7.8 times            | in step; row                           |
| `bash-conventions` 373 and 1424, unsure | 7.4 and 5.6 times    | in step; no row                        |
| `hook-handlers` 122, unsure             | 14 times             | within the limit; no row               |

Clause 3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn too
narrowly and the [Rule] MUST be widened until it catches them." The rows for the checkout-path rule
came from that. The four instances left are the owner's, below.

`test-deadline-under-ten-steps` grows 20 times when the file is made of its own subject, calls with a
keyword beside loops. That is within the limit.

## Sweep and count

- **Scope:** all 84 rules in `.semgrep/`.
- **Count:** seven rules in the class. Three fixed, one fixed in part, three not fixed.

## Fixes

1. `walk-open.yml`: the conditions on a check's text stand inside the `pattern-inside` they belong
   to, so a branch that is no check is dropped before it is paired with the code around it.
2. `path-run-import.yml`: the main block is found by its text, whatever `__name__` is compared with,
   a constant included.
3. `bash-conventions.yml`, the checkout-path rule: a here-string is not taken for the start of a
   here-document, and the end of one is looked for over at most 300 lines. The longest here-document
   in the repository is 209 lines; the lines of a longer one would be judged as code, never hidden.
4. `exit-count.yml`: **quick except for one shape.** The program is named inside each pattern, and a
   file whose text names no rpm is passed over. In a file that does name rpm, a function defined before
   its caller is still tried with every later function, so the time grows with the square of their
   number: about 10 s for 160 such pairs. The dearest tracked file that names rpm takes 0.46 s.

**Two rules see more than before.** Each is a widening, with no new finding in the repository's own
code:

- `path-run-import-unbootstrapped`: a main block after which the import comes, and a comparison of
  `__name__` with anything but one plain string that is another name. 8 findings before and 8 after,
  over 465 Python files.
- `ccy-host-checkout-path-by-name`: the lines between a here-string and a later line that holds its
  word. 84 findings before and 85 after, over 791 files; the one more is the new case in its fixture.

`exit-count-read-as-code` also sees rpm named by a longer expression, such as an f-string with a format:
11 findings before and 11 after, over 465 files.

**What was compared to say no finding is lost.** First, old and new rules over every tracked file, with
the rules' own exclusions taken out so that fixtures are judged too: the same places, but for the one
above. Second, 332 made files, each a different way to write what a rule looks for (73 for the main
block, 259 for the call, the program's name and the place the status is read): the old rules find 188
of them, the new ones 272, and none that the old ones find is missing. A shape in neither set is not
covered by this. `walk-open` was compared over the tracked files only, 29 findings and 29.

| Rule file         | Matching time over 465 files, old | New    |
| ----------------- | --------------------------------- | ------ |
| `walk-open`       | 425.3 s                           | 57.6 s |
| `exit-count`      | 118.0 s                           | 1.7 s  |
| `path-run-import` | 46.9 s                            | 3.0 s  |

The time limit is unchanged, and no file was excluded or split.

## Decisions referred to the owner

**1. Four instances stay.** "Accepting a known [Instance] as unfixed for any reason." Each joins two
places of the rule's own subject, so only a file full of that subject is slow:

| Rule                                                               | Measured           | Most in one tracked file |
| ------------------------------------------------------------------ | ------------------ | ------------------------ |
| `exit-count-read-as-code`: a reader before its caller              | 10 s for 160 pairs | dearest file 0.46 s      |
| `plan-kept-repo-by-directory`: a kept repository, a later use      | 1.9 s for 800      | 13                       |
| `stream-stand-in-not-a-text-stream`: a stand-in class, a later use | 1.0 s for 800      | 6                        |
| `secret-on-normal-screen`: a value taken, a later print            | 0.98 s for 800     | 3                        |

- Fixed: three rules. Remaining: these four, one of them fixed in part.
- What stops it: a bound on the distance between the two places would leave findings unseen, which is
  a narrowing. For `exit-count`, two forms that start at the top of the file grow the same way, and one
  that takes the function's name from the text holds one name for each file.
- What to try next: a Go check on the syntax tree for `exit-count`. Cost of leaving it: no gate sees a
  new file that names rpm and grows; the sign is that file's own time in `semgrep scan --time`.
- **Two rows for `exit-count` were red in `c92b544c5` and were then replaced by the test that a file
  without rpm is passed over.** They were never on the protected line.
- Default: leave the four.

**2. The class has no detector.** "Deciding that a [Class] will not be defended at all, where a [Rule]
for it is achievable", if the static form below counts as achievable. A new rule of this shape takes a
row, by the text in QA.md only. Default: the tests stay as they are.

**State:** not merged when this was written. The rules and the tests land together, with both decisions
open at their defaults.

## Permanence

The tests run in the Go gate, which `scripts/qa-all.bash` and CI run. `scripts/qa-routing.tsv` sends a
change to any of the rule files the rows name to this package, so `scripts/qa-changed.bash` runs them
too.

## Toolchain and detector gaps

- **The defence is a test, and clause 3.2 says "A test MUST NOT serve as the [Detector]."** The class
  is a property of a run: reading a rule file does not show it. The static form considered was a
  check for a `pattern-inside` that joins two distant parts of a file. It would report the four rules
  measured as in step above.
- **Measuring every rule does not work either.** The file has to be made of what the rule reads and
  passes over. A rule's own fixture written out many times did not separate the old `walk-open` rule
  from the new one.
- **A rule that is out of step on a shape its row does not hold stays green.**
- **semgrep's own cost for each match.** For a rule in semgrep's `generic` language, one expression
  that stays on a single line took 9 times as long on a file 4 times as long, when the number of
  matches grew with the file. That comes from the engine. The checkout-path rule has it on lines that
  print: 0.32 s for 3,200 of them, where no tracked file has more than 589.

## The original defect

Over the longest Python file in the repository (643 KB), `walk-open` takes 11.2 s and `exit-count`
takes no matching time, for a limit of 120 s.

## Conformance review

The first review judged `1273287f5` and found that the work did not conform:
[2026-12-26-rule-time-out-of-step-review.md](2026-12-26-rule-time-out-of-step-review.md) holds it, with
what resolved each finding.
