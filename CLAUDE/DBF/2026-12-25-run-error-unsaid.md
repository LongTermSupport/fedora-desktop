# DBF record: a command's run whose error nobody is told of (issue #762)

**State: every place found in this repository is fixed. The rules leave three forms of the class unseen, and whether to
widen them is referred to the owner (referral 1). They are blocking as built, which no place here fails.**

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
- **A failure that names another cause** than the run's is an answer too: the person acts on the cause it names. One whose
  words are true and leave the run's cause out is not in the class, since nobody takes it for the command's answer. Where
  such a one was found it was given its cause all the same.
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

Five searches by agents that did not see the rules, and one by machine. The first two were done before the first rule was
written or run (`a3c2a2f0d` is the first). The third, fifth and sixth came after it: their readers were told the class and
kept away from the rules and these records. This record itself was first committed after the first sweep, in `f87acf8cb`.

| Search                                                   | Technique                                                 | What only it found                         |
| -------------------------------------------------------- | --------------------------------------------------------- | ------------------------------------------ |
| [1](2026-12-25-run-error-unsaid-search.md)               | text search, and excerpts around each call                | most places of the class                   |
| [2](2026-12-25-run-error-unsaid-search.md#second-search) | 22 files read whole, among them the 21 the first left out | the records that carry a failure           |
| [3](2026-12-25-run-error-unsaid-search.md#third-search)  | each result followed outward through its wrappers         | four places here, and five owned elsewhere |
| [4](2026-12-25-run-error-unsaid-search.md#fourth-search) | the trial rule above, over both modules                   | nothing                                    |
| [5](2026-12-25-run-error-unsaid-search.md#fifth-search)  | backwards from what each command prints or exits with     | three failures of the VM lab               |
| [6](2026-12-25-run-error-unsaid-search.md#sixth-search)  | from every branch taken because an error is set           | nothing in the class                       |

Clause 3.1: "the search is complete when the last technique added found nothing the earlier ones had missed". The sixth is
that technique. The fourth is a form of the rule and does not count as one.

## Scope decision

**Each part of the class sentence:**

| Part                                                                                                                | Detected by                                                            | Shown by                                                   |
| ------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------- | ---------------------------------------------------------- |
| not returned                                                                                                        | `project_run_error_unsaid`                                             | `neverTested`, `foldedToFalse`                             |
| one kind tested, the others fall through                                                                            | the same                                                               | `oneKindNamed`                                             |
| a killed command taken for one that exited                                                                          | the same, since `3a93cc55a`, and asking what decides since `4ff7a2a75` | `anyEnd`, `anyEndInHelper`, `exitedDropped`, `codeNotZero` |
| not said, or said only under a debug flag                                                                           | the same                                                               | the fixture's helper cases                                 |
| the error put in a record                                                                                           | `project_record_failure_unread`                                        | `badunread`, 27 cases                                      |
| the error discarded outright                                                                                        | `project_command_failure_dropped`                                      | `badkitfailure`, `spelled.go`                              |
| a run in the foreground                                                                                             | the first rule, since `2436ce307`                                      | `foreground`                                               |
| a record of another package's type, by pointer                                                                      | the record rule, since `2436ce307`                                     | `fromElsewhere`                                            |
| a failure that names another cause; a reason given to a quiet helper; an error stored and read through an interface | no rule                                                                | referral 1                                                 |
| a function of the package that runs a command and returns its error, its caller judged                              | no rule; the caller was measured, 35 findings, none in the class       | referral 1                                                 |
| handed through a parameter or an interface                                                                          | taken as not said by the first rule, and as asked by the record one    | named as a limit in the catalogue                          |

**The searches' findings:**

| Places                                                                                                                                                                                       | Judged                                                                                                 |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `sshkey/copyid`, `ftpcamera/verify`, `wsi/prepare`, `reclaim/actions` (`du`), `reclaim/report`, `ftpcamera/network` and `wifipass`                                                           | in the class, caught by the first rule, fixed                                                          |
| `wsi/record`                                                                                                                                                                                 | in the class, missed: the error is stored and read through an interface. Fixed with a test, referral 1 |
| `nvidiastatus/sections`                                                                                                                                                                      | in the class through a record, missed by the first rule, so the second was built                       |
| `wsi/transcribe`, `ghaccount/app`, `ftpcamera/remote`, `ftpcamera/network` (the devices)                                                                                                     | in the class, missed by both rules, fixed. See the next section                                        |
| `metadeploy/batch`, `sysupdate`'s dnf retry, `reclaim/actions`' previews, `rclonecache/app`, `nord/connect`, `wsitoken/app`, `engine/store`, `ftpcamera/upload`, `lightning/restart`, `sudo` | outside: the kind is tested and said, the error's text is shown, or it is returned                     |
| `open/launch`, `wsi/record` after its own stop, `ftpcamera/remote`'s fallback, `ftpcamera/network` (the name of the network)                                                                 | outside, for the reasons below                                                                         |
| `vmtest/probe`, `vmtest/guest` (the unlock), `vmtest/copycheck`                                                                                                                              | in the class, missed: a failure that names another cause. Fixed with tests in `243fc7160`, referral 1  |
| `wsi/deliver`, `rclonerc`, `setuprclone/app`, `toolrange/pins`, `nord/connect`, `convert/app`, `vmtest/guest` (a bounded run's status), and every other place the searches call outside      | outside: the error, its status or the program's own words are given back or said                       |
| `disktriage/worktrees`, `ftpcamera/server` (a stop within the grace), `ftpcamera/remote` (a later mount answers)                                                                             | outside, for the reasons below                                                                         |
| `wsi/prepare` (two), `ftpcamera/upload` (the move), `vmtest/run` (the judge)                                                                                                                 | outside: a true failure without its cause. Given the cause in `243fc7160`                              |
| the others: the kit's, and trees that have moved to ccy's repository                                                                                                                         | reported to their owners, and not listed here                                                          |

**Outside the class.** For each: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision and is
required by clause 3.1's upper bound."

- A run the program itself or the person stopped, whose end is therefore no news and is taken for no answer: `open/launch`,
  `wsi/record` after its stop, `ftpcamera/server` within its grace.
- A first source that did not answer, before a second one is asked and answers: the answer is the second's own.
  `ftpcamera/remote`'s fallback, and its later mount.
- The same run tried again, the first failure said.
- An answer whose lack is shown to the person as such: the name of the network.
- An answer read from the disk itself and not from the command: `disktriage/worktrees`.
- Test files: a test that drops a run's error can only fail or pass wrongly in the gate, and gives no person or caller an
  answer. With the exclusion taken out the first rule names 20 places in them. All 20 were read: each ends the test on the
  error, or asserts it.

Each was confirmed by reading the place and what its caller does with the result, after the searches named it.

**The four places of the third search the rules missed**, and what was done about each miss:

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

**Total before fixing:** 31 places in `src-go`, 22 by the first rule and 9 by the record one. That is the reviewer's run of
the finished rules on `a3c2a2f0d`. The table's rows are what each rule named when it was written.

**The widenings of `2436ce307`** named two places on the tree, both runs in the foreground whose answer is why the context
ended, asked through two functions. That is sound, so the rule learned to follow it; no code was changed. Since then, and
with the fixes of `243fc7160`, all project rules report 0 in both modules.

**Remaining in this repository:** none known in code this repository may change; referral 2 has the rest. Nothing is suppressed, baselined or left out by a row.

## Proof

| What                                       | Red                                                         | Green       |
| ------------------------------------------ | ----------------------------------------------------------- | ----------- |
| `project_run_error_unsaid`                 | `a3c2a2f0d`                                                 | `60620f6a1` |
| `project_record_failure_unread`            | `d8b00aa24`: 4 findings                                     | `0bf5ec9d8` |
| the same, following the record             | 9 of the 17 fixture cases, before `1f64e0dcd`               | `1f64e0dcd` |
| the same, at the reader                    | 6 fixture cases, and 3 findings on the files of `a3276df3a` | `3a93cc55a` |
| the test for how a command ended           | 2 fixture cases, and 1 finding on the file of `a3276df3a`   | `3a93cc55a` |
| `project_command_failure_dropped`, widened | its new fixture lines, before `ab7dcef42`                   | `ab7dcef42` |

**A tightening**, `4ff7a2a75`, was seen red on 6 new fixture cases: 4 for how a command ended, 2 for an answer held by
pointer. Two more new cases were caught already and are kept. `2ddbb0801` adds one case, seen red: a method that fills a
copy does not make its type an object.

**The widenings after the first review** are red in `6ca8355b7`, a commit of its own, and green in `2436ce307`.

**One commit has the wrong message.** `f87acf8cb` holds this record, its searches and the program's text, and no rule. Its
message is a copy of `d8b00aa24`'s, by mistake. The red run is `d8b00aa24` alone.

**A departure from clause 3.3.** From `1f64e0dcd` to `2ddbb0801` the red runs were made in the work tree before the change
they are committed with, not as commits of their own; and `3a93cc55a` holds changes to the rules and the fixes of what they
found together. From `6ca8355b7` on, the red cases are committed first, and rules and fixes apart.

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

**1. Three forms no rule sees.** Section 4: "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it
should be, where the reason is that the wider check is harder to build without [False positives] rather than that the
[Hazard] is absent from what it would add."

- *The forms:* a function that ends in a failure for another reason than the run's; a reason given to a helper that shows it
  only in some runs, where the helper is reached through a value; and an error stored in a value and read through an
  interface.
- *What a wider rule would wrongly flag:* every function that fails after a second step; every helper that takes a message;
  and every type that keeps an error for a caller to ask for, which is how a sound one works too.
- *Fixed:* all seven places: `wsi/transcribe`, `vmtest/probe`, `vmtest/guest`, `vmtest/copycheck`, `ftpcamera/network`,
  `ftpcamera/remote`, `wsi/record`. *Remaining:* none known.
- *Tried:* the trial rule named under Rule, which judges a wrapper's callers. It gives 35 findings, none of them in the
  class, and catches none of the seven. Judging a wrapper's callers is therefore part of this referral.
- *Without an answer* the rules stay as they are built, blocking.

**2. Places in code owned elsewhere, reported to the owners.** Section 4: "Accepting a known [Instance] as unfixed for any
reason." Five, by the third search. This repository may not change them: a gate refuses it. The kit's come back here with
its next version. The others are in trees that moved to ccy's repository and wait here only to be deleted (Plan 00270).
The rules read those trees too, and report nothing in them.

## Permanence

All three rules are in the analyzer table and fail the Go gate on a finding, in `qa-go-qa.bash`, `qa-changed.bash`,
`qa-all.bash` and CI. The table's own test pins how many rules there are.

## Toolchain and detector gaps

- The rules follow a value inside one package. A failure handed to another package is taken to be asked for there.
- A generic call written with its type argument is resolved by these rules and not yet by the older ones (issue #796).
- The rules' driver lists them with `help`, and explains one with `help project_<name>`. No script of the project wraps it.

## The original defect

`ErrWaitDelay` is one of the errors the first rule asks for, and no caller drops it now. Three tests in
`src-go/internal/metadeploy/app_test.go` reproduce it, and were there before this work:
`TestUnitWithAProcessStillHoldingItsOutputHasPassed`, `TestUnitThatLeftAProcessHoldingItsOutputSaysSoInTheSummary` and
`TestUnitThatLeftAProcessHoldingItsOutputSaysSoInItsLog`. They cover `meta-deploy` alone. For the other tools the rule
asks that the error be said, whichever it is; no test gives them this one by name. The issue's own sibling for the QA
runner is `project_runner_verdict_dropped`, which landed before this work.

## Conformance review

**First round**, on `2ddbb0801`: *does not conform (spec 1.1.0)*, nine findings. The report is in
[2026-12-25-run-error-unsaid-review.md](2026-12-25-run-error-unsaid-review.md).

| Finding                                       | About  | Resolved by                                                          |
| --------------------------------------------- | ------ | -------------------------------------------------------------------- |
| 1. `wsi/record`'s form                        | work   | referral 1                                                           |
| 2. Saturation not shown                       | work   | the fifth and sixth searches; `243fc7160` fixes what the fifth found |
| 3. No test named for the original defect      | work   | The original defect                                                  |
| 4. Parts of the class not seen                | work   | `6ca8355b7`, `2436ce307`; referral 1; test files, Scope decision     |
| 5. The state, and referral 2's count          | work   | the State line; referral 2                                           |
| 6. Rules and fixes in one commit              | work   | stated under Proof                                                   |
| 7. Four false sentences                       | record | corrected here; the catalogue in `2436ce307`                         |
| 8. No total before fixing                     | record | Sweep and count                                                      |
| 9. The searches' order, and places not placed | record | Independent search, Scope decision, referral 2                       |

The second round is not made yet.
