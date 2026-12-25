# DBF record: a command's run whose error nobody is told of (issue #762)

**State: fixed in this repository, before the conformance review.**

## Specification followed

Defence Before Fix method specification 1.1.0, the cached copy the refresh script printed.

## Toolchain

Go only: the class is about the kit's `execx` runner, which only Go code calls. The guide used was `go.md`. The host is
the project's own analyzers in `src-go/qa/rules`, run by `scripts/qa-go-qa.bash` over both modules, and by
`qa-changed.bash`, `qa-all.bash` and CI. No inline suppression exists for them.

## Defect and class

**The issue** was written for one error, `ErrWaitDelay`: a command that ended while a process it left kept its output
open. The runner gives a complete result beside it.

**Class:** a command's run through the module's runner whose error can be set, on a path that ends in an answer, where that
error is neither returned, nor tested for its kind with the other kinds handled, nor said.

**Hazard:** the caller takes the answer for the command's own, when the command did not give it.

The words, as the rules use them:

- **An answer** is what the function returns when it does not return an error, or what it goes on to do as if the run had
  worked.
- **Said** is printed or warned in a normal run, or a function that ends in a failure. A line shown only with a debug flag
  is not said.
- **Output** is Stdout, Stderr and the exit code. Whether it is read makes no difference.

**Widened from the issue:** the first two searches showed that the paths which drop `ErrWaitDelay` drop every other error too.

## Rule

| Identifier                        | Asks                                                                                                        |
| --------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| `project_run_error_unsaid`        | does the run's error leave the function on every path                                                       |
| `project_record_failure_unread`   | where a function puts the failure in a record: does each caller, and each later reader, ask for the failure |
| `project_command_failure_dropped` | widened: is a run's error discarded outright, now also by `defer`, `go` and a `var` declaration             |

The first two are new. [GoProjectRules.md](../GoProjectRules.md) describes all three under their identifiers, with what each
does not catch.

**Against the neighbours:** `project_error_folded_to_absence` judges an error turned into "not there".
`project_runner_verdict_dropped` judges the order in which a run's verdicts and its status are read.

**The next wider rules, not built:**

- *Any error of any call.* `errcheck` already holds a dropped one, and most calls are not commands.
- *A function of the same package that runs a command and returns its error last, counted as a run.* It was built as a trial
  and measured: 35 findings in `src-go`, 0 in `src-go/qa`. All 35 were read and none is in the class. Run over the tree
  before the third search's fixes, it caught none of the four places that search found.

## Independent search

Three searches by agents that did not see the rules, and one by machine.

| Search                                                   | Technique                                                 | What only it found                         |
| -------------------------------------------------------- | --------------------------------------------------------- | ------------------------------------------ |
| [1](2026-12-25-run-error-unsaid-search.md)               | text search, and excerpts around each call                | most places of the class                   |
| [2](2026-12-25-run-error-unsaid-search.md#second-search) | 22 files read whole, among them the 21 the first left out | the records that carry a failure           |
| [3](2026-12-25-run-error-unsaid-search.md#third-search)  | each result followed outward through its wrappers         | four places here, and five owned elsewhere |
| [4](2026-12-25-run-error-unsaid-search.md#fourth-search) | the trial rule above, over both modules                   | nothing                                    |

Clause 3.1: "the search is complete when the last technique added found nothing the earlier ones had missed".

## Scope decision

**Each part of the class sentence:**

| Part                                       | Detected by                                                            | Shown by                                                   |
| ------------------------------------------ | ---------------------------------------------------------------------- | ---------------------------------------------------------- |
| not returned                               | `project_run_error_unsaid`                                             | `neverTested`, `foldedToFalse`                             |
| one kind tested, the others fall through   | the same                                                               | `oneKindNamed`                                             |
| a killed command taken for one that exited | the same, since `3a93cc55a`, and asking what decides since `4ff7a2a75` | `anyEnd`, `anyEndInHelper`, `exitedDropped`, `codeNotZero` |
| not said, or said only under a debug flag  | the same                                                               | the fixture's helper cases                                 |
| the error put in a record                  | `project_record_failure_unread`                                        | `badunread`, 26 cases                                      |
| the error discarded outright               | `project_command_failure_dropped`                                      | `badkitfailure`, `spelled.go`                              |
| handed through a parameter or an interface | taken as not said by the first rule, and as asked by the record one    | named as a limit in the catalogue                          |

**The searches' findings:**

| Places                                                                                                                                                                                       | Judged                                                                             |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| `sshkey/copyid`, `ftpcamera/verify`, `wsi/prepare`, `reclaim/actions` (`du`), `reclaim/report`, `ftpcamera/network` and `wifipass`                                                           | in the class, caught by the first rule, fixed                                      |
| `wsi/record`                                                                                                                                                                                 | in the class, missed: the error is stored and sent on. Fixed with a test           |
| `nvidiastatus/sections`                                                                                                                                                                      | in the class through a record, missed by the first rule, so the second was built   |
| `wsi/transcribe`, `ghaccount/app`, `ftpcamera/remote`, `ftpcamera/network` (the devices)                                                                                                     | in the class, missed by both rules, fixed. See the next section                    |
| `metadeploy/batch`, `sysupdate`'s dnf retry, `reclaim/actions`' previews, `rclonecache/app`, `nord/connect`, `wsitoken/app`, `engine/store`, `ftpcamera/upload`, `lightning/restart`, `sudo` | outside: the kind is tested and said, the error's text is shown, or it is returned |
| `open/launch`, `wsi/record` after its own stop, `ftpcamera/remote`'s fallback, `ftpcamera/network` (the name of the network)                                                                 | outside, for the reasons below                                                     |
| the others: the kit's, and trees that have moved to ccy's repository                                                                                                                         | reported to their owners, and not listed here                                      |

**Outside the class.** For each: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision and is
required by clause 3.1's upper bound."

- A run the program itself stopped, whose end is therefore no news: `open/launch`, `wsi/record` after its stop.
- A first source that is absent, before a second one is asked and answers: `ftpcamera/remote`'s fallback.
- The same run tried again, the first failure said.
- An answer whose lack is shown to the person as such: the name of the network.

**The four places the rules missed**, and what was done about each miss:

- `ghaccount`: a test for an exit error counted as naming the kind, though a killed command gives that error too. The rule
  now asks how the command ended. It then named this place, and no other.
- `wsi/transcribe`: the function ends in a failure for another reason, and a failure exit counts as said.
- `ftpcamera/network` and `remote`: the reason goes into a helper that is quiet by design.

The last three are referred below.

## Sweep and count

**Scope:** all first-party Go in `src-go` and `src-go/qa`, test files left out, generated and vendored code left out. The
gate loads every package of both modules.

| Rule                                         | On                                                   | `src-go` | `src-go/qa` |
| -------------------------------------------- | ---------------------------------------------------- | -------- | ----------- |
| `project_run_error_unsaid`                   | the tree after the first camera fixes                | 18       | 0           |
| the same, asking how a command ended         | `a3276df3a`                                          | 1        | 0           |
| `project_record_failure_unread`, at the call | `d8b00aa24` (6 with two fixed before it was written) | 4        | 0           |
| the same, at the reader                      | `a3276df3a`                                          | 2        | 1           |
| all project rules                            | `3a93cc55a`                                          | 0        | 0           |

The two rules' last tightening, `4ff7a2a75`, found nothing more: an answer held by pointer is now judged like one held by
value, and all project rules report 0 in both modules at that commit and with the correction after it.

**A stated limit, measured:** the record rule does not judge a record of another package's type held by pointer. With that
line taken out it reports 0 more in both modules, and does report such a place in a trial package.

**Remaining in this repository:** none known. Nothing is suppressed, baselined or left out by a row.

## Proof

| What                                       | Red                                                         | Green       |
| ------------------------------------------ | ----------------------------------------------------------- | ----------- |
| `project_run_error_unsaid`                 | `a3c2a2f0d`                                                 | `60620f6a1` |
| `project_record_failure_unread`            | `d8b00aa24`: 4 findings                                     | `0bf5ec9d8` |
| the same, following the record             | 17 fixture cases, before `1f64e0dcd`                        | `1f64e0dcd` |
| the same, at the reader                    | 6 fixture cases, and 3 findings on the files of `a3276df3a` | `3a93cc55a` |
| the test for how a command ended           | 2 fixture cases, and 1 finding on the file of `a3276df3a`   | `3a93cc55a` |
| `project_command_failure_dropped`, widened | its new fixture lines, before `ab7dcef42`                   | `ab7dcef42` |

**The last tightening**, `4ff7a2a75`, was seen red on 6 new fixture cases: 4 for how a command ended, 2 for an answer held
by pointer. Two more new cases were caught already and are kept. The commit after it adds one case, seen red: a method that
fills a copy does not make its type an object.

**One commit has the wrong message.** `f87acf8cb` holds this record, its searches and the program's text, and no rule. Its
message is a copy of `d8b00aa24`'s, by mistake. The red run is `d8b00aa24` alone.

From `1f64e0dcd` on, the red runs were made in the work tree before the change they are committed with, not as commits of
their own.

**The tools' behaviour:** each changed message or outcome has a test, seen to fail before its fix, but for:

- `reclaim`'s, whose test file did not compile before the fix, so that only the build error was seen;
- `TestStoppedJournalIsNotTheWhole`, which guards behaviour that was already right;
- the two records split in `3a93cc55a` (`rclonecache`, `qa/ansible`), which change no behaviour. The rule holds them.

## Fixes

Every place was read and edited on its own, none by pattern.

- **A run that did not end by itself is said with the answer, or no answer is given:** the camera tool, the ssh key tools,
  the recorder and its helpers, `reclaim`, the VM lab.
- **`nvidia-status`** keeps no fact from a program that failed or was stopped, and says why.
- **`gh-account-setup`** gives no verdict from an ssh that was stopped before it ended.
- **Two records** were split, so that the failure stands beside the one value it is about.
- The specifications of the tools in Plan 00192 say the new behaviour.

**One change made by a program:** an edit of `runerrorunsaid.go`, committed in `a3c2a2f0d`. Its text is in
[2026-12-25-run-error-unsaid-program.md](2026-12-25-run-error-unsaid-program.md). It was tried on a copy, its whole diff was
read, and the editing guards were asked about the file: one probed, none refused.

## Decisions referred to the owner

**1. Two forms no rule sees.** Section 4: "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it
should be, where the reason is that the wider check is harder to build without [False positives] rather than that the
[Hazard] is absent from what it would add."

- *The forms:* a function that ends in a failure for another reason than the run's; and a reason given to a helper that
  shows it only in some runs, where the helper is reached through a value.
- *What a wider rule would wrongly flag:* every function that fails after a second step, and every helper that takes a
  message.
- *Fixed:* the three places. *Remaining:* none known.
- *Tried:* the trial rule named under Rule, which catches none of them.

**2. Places in code owned elsewhere, reported to the owners.** Section 4: "Accepting a known [Instance] as unfixed for any
reason." This repository may not change them. The kit's come back here with its next version.

## Permanence

All three rules are in the analyzer table and fail the Go gate on a finding, in `qa-go-qa.bash`, `qa-changed.bash`,
`qa-all.bash` and CI. The table's own test pins how many rules there are.

## Toolchain and detector gaps

- The rules follow a value inside one package. A failure handed to another package is taken to be asked for there.
- A generic call written with its type argument is resolved by these rules and not yet by the older ones (issue #796).
- The project has no command that lists its rules or resolves an identifier. The catalogue serves for both.

## The original defect

`ErrWaitDelay` is one of the errors the first rule asks for, and no caller drops it now. The issue's own sibling for the QA
runner is `project_runner_verdict_dropped`, which landed before this work.

## Conformance review

Not made yet.
