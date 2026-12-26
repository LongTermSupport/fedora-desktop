# Defence Before Fix: a semgrep rule whose time grows faster than the file (issue #771)

**This record claims no conformance.** The class is held by a test, and the method does not accept a
test as the detector. That is a toolchain gap under clause 3.2, referred to the owner below.

**State:** the fixes are in the main line; the test and this record wait on their branch for the owner.
Before that branch is merged, `2026-12-26-open-rules-hand-over.md` beside this file is deleted from it:
it also describes two other rules and is of no use once they are decided.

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
and the least time counts. The larger one is measured until one measure is within the limit, three
times at most. Each file ends in one place the rule must find, which shows that it was judged.

- **When semgrep gives up on a file**, the smaller or the larger, at its own limit of 120 s, that try
  gives no figure and the next one is made. If no try gives a figure, the test fails and says that it
  ran into the time limit, not that the rule grew. `TestLeastOfPassesOverATryWithoutAFigure`,
  `TestInStepTriesASlowMeasureAgain` and `TestRanIntoTheTimeLimitReadsTheReport` hold this without
  semgrep.
- **A try is given up for any rule of the rule file that ran into the limit**, not only the measured
  one. That can cost a try and never passes a slow rule.
- **At worst the test ends without its own message.** Three tries that run into the limit take six
  minutes, the rows run four at a time, and `go test` stops the package after its default of ten
  minutes. It is red then too, but names the running tests and not the reason.
- **The limit is 24 times the time for 8 times the length.** Growth up to about the power of 1.5
  passes. The limit stands where the changed rules pass on a busy machine, not where step ends. The most
  measured is 16.7 on a quiet machine and 16.9 on a busier one, so a later figure of 20 to 22 is more
  likely load than a new fault: measure again on a quiet machine before looking for one.
- **Nine rows, eight rules of 85, in six of the 21 rule files.** The 85th rule is the half that
  `exit-count` was split into.
- **Message:** the rule, what its file is made of, the growth measured, the limit, and
  `See CLAUDE/QA.md "Changing a Gate"` ([QA.md](../QA.md#changing-a-gate)).
- **A second test**, `TestExitCountPassesOverAFileThatNamesNoRPM`, holds that `exit-count` takes under
  a tenth of the matching time on a file that names no rpm that it takes on the same file with rpm in
  it, each the least of three measures. That is all it shows.

**Next wider rule, not built:** the same measure for every rule. See the gaps below.

## Proof

| Commit      | What it holds                                                           | Red on                                                                                |
| ----------- | ----------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| `8bfb620e1` | the test, with new cases in the exit-count fixture and spelling test    | `walk-open` 51 times, `exit-count` 66, `path-run-import` 47                           |
| `06f683536` | the row for `ccy-host-checkout-path-by-name` on here-strings            | 73 times                                                                              |
| `c92b544c5` | the rule measured alone, two more rows, more shapes a rule must keep    | `exit-count` on statuses read 35 times, checkout path on shifts 70; eight lost shapes |
| `f4a197514` | the changes to three rules, and the test for a scan's time-out          | nothing: green                                                                        |
| `383db756c` | four more ways to write a main block                                    | all four                                                                              |
| `0185df36d` | a change to `path-run-import` for those four                            | nothing: green                                                                        |
| `f9fd7088c` | the results-handed-on row back, three spellings, an empty here-document | the row 61 times, the spellings, the here-document                                    |
| `627c132c9` | `exit-count` split in two, and the text conditions for those shapes     | nothing: green                                                                        |

So the test was seen red on the three rules as they stood before their fixes: 51, 66 and 47 times,
against a limit of 24. How it measures has changed since (more tries, for the smaller file too); the
old rules were not run again through it as it is now.

The test for a scan's time-out is green on the judge as it stands. It was seen red with one condition
switched off in a copy: `len(r.Errors) > 0` in `Judge`, `src-go/qa/internal/semgrepreport/report.go`. The
gate then ended with exit 0 where 2 was asked for.

The growth on the final rules, for a file 8 times as long:

| Rule                                  | File made of       | Small    | Large    | Growth | Seen red |
| ------------------------------------- | ------------------ | -------- | -------- | ------ | -------- |
| `walk-opens-non-regular-file`         | plain ifs          | 0.0807 s | 0.6473 s | 8.0    | yes      |
| `path-run-import-unbootstrapped`      | functions          | 0.0125 s | 0.1779 s | 14.3   | yes      |
| `exit-count-read-as-code`             | results handed on  | 0.0280 s | 0.0867 s | 3.1    | yes      |
| `ccy-host-checkout-path-by-name`      | here-strings       | 0.0049 s | 0.0415 s | 8.5    | yes      |
| `ccy-host-checkout-path-by-name`      | shifts             | 0.2307 s | 3.8994 s | 16.9   | yes      |
| `statvfs-block-size`                  | attributes read    | 0.0578 s | 0.2699 s | 4.7    | no       |
| `completion-published-before-cleanup` | locked writes      | 0.0304 s | 0.1682 s | 5.5    | no       |
| `test-deadline-under-ten-steps`       | plain statements   | 0.0149 s | 0.0300 s | 2.0    | no       |
| `loop-stdin-swallowed-by-ssh`         | functions with ssh | 0.0047 s | 0.0370 s | 7.8    | no       |

The figures are from one run, with the machine at a load of 19. The four rows never seen red are not
shown able to fail. Their rules were in step when first measured.

`(cd src-go/qa && go test -count=1 -run 'TakesTimeInStep|PassesOver|TimeoutOnOneFile' ./sttrules/)`

**Again on `928431af7`,** which holds the last change to the test (`c3b71e846`), with the machine at a load
of 9: every test passed. The growth of the nine rows was between 4.3 and 16.7 times, the most again for
the checkout-path rule on shifts, against the limit of 24.

## Independent search

[2026-12-26-rule-time-out-of-step-search.md](2026-12-26-rule-time-out-of-step-search.md): a separate
agent, by text search and by reading. It named seven rules as likely and six as unsure. It ran
nothing, and it did not read `secret-screen.yml`.

**Third technique, by measurement, made by the author of the fix:** every rule of all 21 rule files,
`secret-screen.yml` included, over its own fixture repeated to at least 200 lines and over one eight
times as long. 90 measures. Apart from `exit-count` (78 times, 21.8 s), none grew more than 23 times
or took more than 3.4 s on its own fixture.

**Fourth technique, also by its author:** a file made of a rule's own subject, two distant parts of it
many times over. It found what the third could not, because a fixture holds few such pairs:
`secret-on-normal-screen`, in step on its fixture, grows 58 times on its subject.

**The search is not shown to be saturated.** The fourth technique was used on the rules the first two
had named and on `secret-on-normal-screen`, not on all 84, and it found an instance the others had
not. A rule nobody named may have the same growth on its own subject.

## Scope decision

The class sentence, unchanged: a semgrep rule whose matching time grows faster than the length of the
file it reads.

- *"a semgrep rule"*: eight rules have a row. The other 77 are an in-class miss of the test, handled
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

- **Scope:** all 84 rules that `.semgrep/` held when the work began.
- **Count:** seven rules in the class. Three fixed, one fixed in part, three not fixed.

## Fixes

1. `walk-open.yml`: the conditions on a check's text stand inside the `pattern-inside` they belong
   to, so a branch that is no check is dropped before it is paired with the code around it.
2. `path-run-import.yml`: the main block is found by its text, whatever `__name__` is compared with,
   a constant included.
3. `bash-conventions.yml`, the checkout-path rule: a here-string is not taken for the start of a
   here-document, and the end of one is looked for over at most 300 lines. The longest here-document
   in a file the gate judges is 221 lines, and in any other shell file here 294; the lines of a longer
   one would be judged as code, never hidden.
4. `exit-count.yml`: **quick except for one shape.** The program is named inside each pattern, and a
   file whose text names no rpm is passed over. A function defined before its caller has its own body
   asked for the status before it is tried with every later function. A status read in a header of such
   a function is asked for by a second rule, `exit-count-read-as-code-in-a-header`, which passes over a
   file whose text has no such place. What still grows with the square of the number is a file of many
   functions that do read a status before their callers: about 3 s for 160 of them.

**Three rules see more than before.** Each is a widening, with no new finding in the repository's own
code:

- `path-run-import-unbootstrapped`: a main block after which the import comes, and a comparison of
  `__name__` with anything but one plain string that is another name. 8 findings before and 8 after,
  over 465 Python files.

- `ccy-host-checkout-path-by-name`: the lines between a here-string and a later line that holds its
  word, the first line of a here-document that holds no line, and the lines of one longer than 300
  lines. No shell file here holds one that long. 84 findings before and 87 after, over 791 files; the three
  more are the new cases in its fixture.

- `exit-count-read-as-code`: a status read as the subject of a `match`, and rpm named by any text inside
  the first item, where one plain text was asked for before: added strings, brackets, a conditional, a
  call such as `str("rpm")`, or a module constant. 12 findings before and 12 after, over 465 files; three of them
  are now reported by the rule for headers.

**What was compared to say no finding is lost.** First, old and new rules over every tracked file, with
the rules' own exclusions taken out so that fixtures are judged too: the same places, but for the three
above. Second, 332 made files, each a different way to write what a rule looks for (73 for the main
block, 259 for the call, the program's name and the place the status is read): the old rules find 188
of them, the new ones 272, and none that the old ones find is missing. A shape in neither set is not
covered by this. For `walk-open`, 5520 made files: 4680 findings from the old rule and from the new, the
same places; and 29 and 29 over the tracked files.

| Rule file         | Matching time over 465 files, old | New    |
| ----------------- | --------------------------------- | ------ |
| `walk-open`       | 367.1 s                           | 50.9 s |
| `exit-count`      | 103.9 s                           | 3.2 s  |
| `path-run-import` | 42.2 s                            | 2.3 s  |

The time limit is unchanged, and no file was excluded or split.

## Decisions referred to the owner

**1. Four instances stay.** "Accepting a known [Instance] as unfixed for any reason." Each joins two
places of the rule's own subject, so only a file full of that subject is slow:

| Rule                                                               | Measured       | Most in one tracked file |
| ------------------------------------------------------------------ | -------------- | ------------------------ |
| `exit-count-read-as-code`: a reader before its caller              | 2.7 s for 160  | dearest file 1.0 s       |
| `plan-kept-repo-by-directory`: a kept repository, a later use      | 1.9 s for 800  | 13                       |
| `stream-stand-in-not-a-text-stream`: a stand-in class, a later use | 1.0 s for 800  | 6                        |
| `secret-on-normal-screen`: a value taken, a later print            | 0.98 s for 800 | 3                        |

- Fixed: three rules. Remaining: these four, one of them fixed in part.
- What stops all four: a bound on the distance between the two places would leave findings unseen,
  which is a narrowing.
- Cost of leaving them: no gate sees a new file that is full of one of these subjects. The sign is that
  file's own time in `semgrep scan --time`.
- To try next, for each:
  - `exit-count-read-as-code`: two forms that start at the top of the file were tried and grow the same
    way, and one that takes the function's name from the text holds one name for each file. Next is a Go
    check on the syntax tree.
  - `plan-kept-repo-by-directory` and `stream-stand-in-not-a-text-stream`: ask the first place's own
    text for what makes it a subject before it is paired, as was done for `exit-count`.
  - `secret-on-normal-screen`: a rule in semgrep's taint mode, which follows a value from where it is
    taken to where it is printed, compared with this one over the same made files.
- **One row for `exit-count`, on statuses read, was red in `c92b544c5` and was then replaced by the
  test that a file without rpm is passed over.** A second row, on results handed on, passed there, was
  taken out with it, and was red when it came back in `f9fd7088c`. Neither was ever on the protected
  line.
- Default, until the owner decides: the test and this record stay unmerged. The changes to the rules
  have landed by themselves, and the class is not called defended.

**2. The class has no detector.** "Deciding that a [Class] will not be defended at all, where a [Rule]
for it is achievable", if the static form below counts as achievable. A new rule of this shape takes a
row, by the text in QA.md only. Default: the tests stay as they are.

**State:** the changes to the rules are on the protected line, as `56997c2bd` and `4dd415d60`, merged
by `8b325ac74`. This branch has that line merged in and holds no rule text of its own. The tests and
this record stay on it, unmerged, until the owner has decided.

## Permanence

The tests run in the Go gate, which `scripts/qa-all.bash` and CI run. `scripts/qa-routing.tsv` sends a
change to any of the rule files the rows name to this package, so `scripts/qa-changed.bash` runs them
too. A rule file that gets its first row needs that routing as well, and QA.md says so.

The Go gate has no separate set for slow tests. These run in it with all the others, at most four at
once in one package (`test_parallelism` in `src-go/qa/go-qa.toml`), and each semgrep run uses one job.
They are heavy: nine rows, each with two sizes of file and up to three tries of each. A run by hand
counts as a heavy job, one at a time on a machine that is not busy.

## Toolchain and detector gaps

- **The defence is a test, and clause 3.2 says "A test MUST NOT serve as the [Detector]."** The class
  is a property of a run: reading a rule file does not show it. The static form considered was a
  check for a `pattern-inside` that joins two distant parts of a file. It would report the four rules
  measured as in step above.
- **Measuring every rule does not work either.** The file has to be made of what the rule reads and
  passes over. A rule's own fixture written out many times did not separate the old `walk-open` rule
  from the new one.
- **semgrep does not look into the condition of a `case`** (`case x if …`), so neither the old rule nor
  the new one finds a status read there. The rule for headers does look at an `except` clause's class
  and at a `type` statement, where sixteen places in all are named.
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
what resolved each finding. The second judged `51cd963d5`, found the same, and is in that file too. The
third read `928431af7`, ran nothing, and found that the work conforms once two points of this record
were mended, apart from the gap this record begins with.
