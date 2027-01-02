# DBF record: git run by a play, or by shell a play or the installer holds, in a directory it did not check (issue #792)

**State: fixed for the plays, the shell written in them and `fedora-install/`.** The scripts under `files/` are not covered:
they are issue #793. The class is the one of
[2026-12-25-gate-root-not-toplevel-part-2.md](2026-12-25-gate-root-not-toplevel-part-2.md), whose rules do not read these
places.

## Specification followed

Defence Before Fix method specification 1.1.0, the cached copy the refresh script printed.

## Toolchain

`qa-ansible` (`src-go/qa/ansible`), this repository's own Go gate over the plays, holds the rule. It parses YAML, and
shell with `mvdan.cc/sh`. `qa-changed.bash`, `qa-all.bash` and CI run it. The guides used were `go.md`, `shell.md` and
`fallback.md` (no guide covers Ansible).

## Defect and class

**Original defect:** the earlier searches found git run in unchecked directories by plays and by shell that plays write. Those
places were fixed one by one, and no rule read them.

**Class:** a play, shell written in a play for a machine, or shell of the installer, that runs git in a directory without
showing that the directory is the top of its own checkout, or which repository git will use.

**Hazard:** git answers for, or changes, a repository the author did not mean.

**The class sentence was narrowed after the search began.** The search was given "shell a play writes to a machine", which
includes the scripts under `files/` that a play copies. Commit `8b80949f6` (25 December 2026, 05:42 UTC), after the first
conformance review, changed it to "shell written in a play for a machine". The reason is not that the hazard is absent there:
it is present. Blocking on those scripts waits for a decision that is not this work's to take (referral 1). They are now a
class of their own, issue #793, and the rule's text in QA.md says it does not cover them.

**Is the reported behaviour pinned by a test?** The rule's own tests hold both forms. For the shell,
`scripts/test-gh-alias-wrappers.bash` holds that `clone-<alias>` sets the remote of the clone it made and leaves a folder
that was there alone.

## Rule

`play-git-directory-unchecked`, described in [QA.md](../QA.md#play-git-directory-unchecked) with what it asks for, what it
does not read and how to fix a finding. It has no list of places: it reads every play, task file, include, written script,
installer script and kickstart section, so a new one is judged the day it is written. It leaves out the scripts under
`files/`, as told above.

**The next wider rule, not built:** the same reading (`src-go/qa/internal/gitdirectory`) over the scripts under `files/`.
Referred below.

## Independent search

Three techniques, by two agents that saw neither the rule nor the earlier records.

**The first search**, before the rule was in the tree: [the report](2026-12-25-play-git-directory-search.md). It was committed
with the red rule, so history shows the two together; the order is this record's word. Its count says 12 unsure rows; its table
and list hold 13.

- **By text:** it found the scripts under `files/` and Python helpers that run git, which no reading of plays alone shows.
- **By reading:** whether a check stands before a command, whether a ceiling covers it, and git behind functions that only
  pass their words on. A text search cannot tell those.

**The second search**, after the second review, because reading had found what text had not:
[the report](2026-12-25-play-git-directory-search-3.md). It walked every task and every string of the plays by structure, over
the tree of `ec6f3e19b`, where the class was not yet fixed.

- Its four instances are all among the 18 places the rule reports on that tree.
- It lists as clean the git module tasks and two tasks of the git hooks play, which the rule reports. The rule is the
  stricter, and all are fixed.
- Of its five unsure rows, two are the accounts play's own commands, judged below. The other three name no git where they run: a
  script under `scripts/`, read by the rules of the first record's part 2, and two Python programs, read by
  `suite-git-root-unchecked`.
- It found no place in the class that the first search had not listed.
- **It is incomplete.** Its search by effect and its reading of delivered scripts were refused by a local guard and not
  retried. What it shows holds for the plays and task files only. It read no shell of the installer, so for the installer
  there is one search and saturation is not shown.

## Scope decision

**When it was written:** this section first appears in `1ca788d80`, after the fixes, so history does not show that it came
before the sweep.

**Each part of the class sentence:**

| Part                    | Detected by                                                  | Shown by                                 |
| ----------------------- | ------------------------------------------------------------ | ---------------------------------------- |
| A play's task           | the task half: git module, `git_config`, commands            | the run over `ec6f3e19b`, and unit tests |
| Shell written in a play | includes, and `copy` content with a shell shebang            | `44e3d2a67`                              |
| Shell of the installer  | `*.bash`, `*.sh` and kickstart sections of `fedora-install/` | the run over `ec6f3e19b`, and unit tests |

An include whose text a play copies or templates from `files/` is read too, because the rule beside this one already did.

**The first search's unsure rows**, one table row here for one or more of its own:

| Rows (its own words for the place)                            | Outcome                                                            |
| ------------------------------------------------------------- | ------------------------------------------------------------------ |
| identity, remotes, the clone's remote, the checkouts (4 rows) | caught by the rule, fixed                                          |
| the `git` wrappers, and the default-branch queries (2 rows)   | outside: see below                                                 |
| the account helper, a Python program (1 row)                  | outside: see below                                                 |
| the prompt hooks and the aliases (2 rows)                     | outside: see below                                                 |
| the four places under `files/`                                | issue #793; the same reading, run over them once, found them clean |

**The first search's items it did not judge** (git behind a call that is not named git): two Python helpers and the health
units' programs are `.py` files, which `suite-git-root-unchecked` reads; the repository's own script under `scripts/` is read
by the rules of the first record's part 2.

**Outside the class.** Clause 3.3: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision and is
required by clause 3.1's upper bound."

- *Functions that only pass their words to git.* The repository is the caller's choice, so the hazard is judged where the
  function is called; the rule reads each such call as a git command.

- *The default-branch queries.* They are given the program to run as a word (`git`, or a function's name) and ask the
  checkout the person typed the command in. The rule cannot tell such a word from any other argument, and QA.md says so.

- *Prompt hooks and aliases.* They answer for the directory the person stands in, and the repository around it is the
  one they ask about.

- *`git_here`, `git_here_routed`, `git_here_as`.* The name is the statement that the person's own checkout is meant. It
  excuses only git that names no directory, where the function that holds the command does not change directory. Tests hold
  that a `-C` or a `cd` there is judged, and that no other name has this effect.

- *The account helper.* A Python program that says which account git would act as in a directory. It has to find the
  repository git itself would find from there, so the walk up is the answer wanted. It only reads the configuration.

The four places under `files/` in the table are not among the 11 of referral 1: those 11 lie in one other folder, whose
code the first search left out.

## Sweep and count

`qa-ansible` over every play, task file, include and installer file of the tree: **8 places**, all in the GitHub accounts
play. Fixed 8, remaining 0. Tests hold that shell the gate cannot read or parse is a finding that says why, never skipped, and
that this repository's installer is really read.

## Proof

- **Red on the tree:** commit `44e3d2a67`, its own gate run from an export of it (`scripts/qa-ansible.bash`, exit 1, 8 findings
  of this rule and no other). The third reviewer reproduced this run and the two below.
- **Red on the plays before the class was fixed there:** the finished gate with `--root` on an export of `ec6f3e19b`:
  18 findings. They are four git module tasks, four in the two plays that now ask first, nine in the accounts play and one in
  the installer.
- **The finished gate over those two trees,** run again after each review's changes: the same 8 findings and the same 18.
- **Green:** the branch's last commit.

## Fixes

- Seven of the eight work on the checkout the person stands in, and now say so.
- `clone-<alias>` names the repository of the clone it made.

Each was read on its own. The account suite passes; the two checkout commands and `gh-update-git-config` are covered for the
first time.

## Decision referred to the owner

**The scripts under `files/`**, which plays copy or template: issue #793. Clause 4: "Accepting a known [Instance] as unfixed
for any reason." The same reading over the 98 shell files there finds 11 places, all in one folder: a copy of code owned
elsewhere, which Plan 00270 deletes. Fixed 0, remaining 11, reported to the owners. The folder is not named here; the owner is
given its name with the question. The question is whether the rule for the plays and the installer may block while those
places stay until the deletion.

**The owner's answer** (30 December 2026, 15:19 UTC), to whether the `files/` folder may stay outside the rule: yes. The
rule judges the rest. Issue #793 stays the record of the places under `files/`.

## Permanence

The rule blocks in `qa-ansible`, has no inline suppression and is listed by `qa-ansible --help`. A changed play, installer
file, shell include or file of the rule's own packages runs it in `qa-changed.bash` and in CI.

## Toolchain and detector gaps

- A command handed to a function as a word is not read (above), nor git behind a variable of a name the rule does not know.
- A `cd` made by the caller of a function is not seen from inside it.
- Shell inside a here-document of a script is text to the parser, so git in it is not judged.
- A `script` task, and a script a play copies or templates from `files/`, are issue #793.
- The command line of a systemd unit is not read. No unit in the tree runs git there today.
- Text a play adds to a script with `blockinfile` or `lineinfile` is read only for the shell includes.
- A `cd` anywhere outside every function, even after the command, makes a `git_here` there a finding. That is stricter than
  needed, and no such place is in the tree.
- `suite-git-root-unchecked` reads Python files named `.py`. Nine programs in the tree are Python by their first line only; one
  of them runs git, the account helper judged above.

## Conformance reviews

**The first**, [of `1ca788d80`](2026-12-25-play-git-directory-review.md), found that the work did not conform. It judged by
reading, because its export was refused. Each finding, and what it led to:

| Finding                                    | Outcome                                                                      |
| ------------------------------------------ | ---------------------------------------------------------------------------- |
| 1. delivered shell not read, no count      | the class sentence was narrowed, as told above; referral 1 carries the count |
| 2. correct code reported                   | fixed; each form is a fixture that must stay clean                           |
| 3. forms not seen                          | fixed, each with a fixture; unit command lines are named under the gaps      |
| 4. a name that works as an opt-out         | fixed: only git with no directory, in a function that does not leave its own |
| 5. history does not show the order         | said under "Independent search"                                              |
| 6. referrals cite the wrong bullet         | the one that is left cites the known-instance bullet, with counts            |
| 7. items not placed, saturation, the count | placed under "Scope decision"; a third technique was run                     |
| 8. the help line omits the installer       | fixed                                                                        |

**The second**, [of `8b80949f6`](2026-12-25-play-git-directory-review-2.md), found that it still did not conform:

| Finding                                       | Outcome                                                                                                                    |
| --------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| 1. the agreed names after a `cd`              | fixed, each form with a fixture; a caller's own `cd` is named under the gaps                                               |
| 2. options joined to a letter or with a value | fixed, each with a fixture                                                                                                 |
| 3. a sort key taken for an address            | fixed, with a fixture                                                                                                      |
| 4. correct code reported                      | fixed; each form is a fixture that must stay clean                                                                         |
| 5. git beside the check in one task           | fixed, with a fixture: a check covers only the tasks after its own                                                         |
| 6. a directory made by another function       | fixed: only the same function, or the script outside every function, counts; the other forms fixed or named under the gaps |
| 7. no third technique                         | run; see "Independent search" for what it could not do                                                                     |
| 8. the rule merges while `files/` waits       | the owner has since allowed `files/` to stay outside, see below                                                            |
| 9. referral 2 without a count                 | no longer referred: the program was read, and is outside the class                                                         |
| 10. the order, the narrowing, what is read    | said where each belongs, here and in QA.md                                                                                 |

**The third**, [of `268ae922b`](2026-12-25-play-git-directory-review-3.md), reproduced the red and the green runs, and found that
it still did not conform. It could not check that its exports match their commits; for the final export that was checked
afterwards, by content hash: all 4242 files are the same.

| Finding                                         | Outcome                                                                         |
| ----------------------------------------------- | ------------------------------------------------------------------------------- |
| A. verbs missing for a helper's git             | fixed, each form with a fixture                                                 |
| B. a variable set for a shell's command         | fixed, with fixtures; also the reverse, a variable that `sudo` does not hand on |
| C. a sort key as a word of its own              | fixed: the address is the first word that is no option or option's value        |
| D. the narrowing is the owner's to allow        | the owner has since allowed `files/` to stay outside, see below                 |
| E. referral 2 is not the owner's                | taken back: the program was read and judged, see "Outside the class"            |
| F. saturation not shown for the installer       | said under "Independent search"                                                 |
| G. the rule's text reads wider than the rule is | QA.md's first sentence, its table row and the help line say what is left out    |

**The fourth**, [of `5d8b7be45`](2026-12-25-play-git-directory-review-4.md), looked at what the third had led to. It reproduced
the three runs, found A, B, C, E and F resolved, and found nothing new that must be fixed. It could not read the rule's section of
QA.md, so its word on G covers the help line only. D stays open. Its five remarks on the code are kept there and not acted on: one
is a correct call reported when `sudo` is given `-E` joined to another letter, which shows itself, and four are forms no play or
installer here holds.

**A read of the whole branch** at `49ef9b44f`, by the member who reads this repository's rule changes, found nothing that must be
fixed and gave three remarks:

| Remark                                              | Outcome                                                                                          |
| --------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| 1. a variable with no value counted as a name       | fixed, in shell and in a task's `environment`; so are `env -u`, `env -i` and a later empty value |
| 2. the runners and the verbs are closed lists       | named as a limit in QA.md                                                                        |
| 3. `gh-update-git-config` now writes with plain git | intended: it writes to the checkout the person stands in, and the account suite holds it         |

Seventeen new cases expect a finding: thirteen in shell and four in a play. Sixteen were seen red on the rule as it was. The
seventeenth, `export` with an empty value, was a finding already and is kept as a guard. The message of `3673e1c06` says sixteen
expect one, which is one short. The tree has no such place: the stricter rule passes on it. For `GIT_DIR` the finding is about a command that can never work, since git refuses an
empty one; for the ceiling it is the hazard itself, since git takes an empty one as none.

**The finding the owner settled.** The second and the third review held that the rule stays unmerged until the owner had
answered for `files/`, citing section 4: "leaves the [Rule] unmerged rather than merged in a weakened form". The third review
also called the change of the class sentence a suppression. This repository's own instructions say the same: leaving a known
instance unfixed, or narrowing a rule, is the owner's decision. The owner has answered that `files/` may stay outside the
rule, which was the narrowing in question.

## Bringing the branch level with the protected line

The protected line was merged in after the reviews above. Both sides had added a rule to the same lists, so the rule's
catalogue row, its call, its routing row and its QA.md row were each joined by hand, the QA.md row by a throwaway program read
before its result was kept. A test added on the protected line had a helper with the name of a type here, so the type is now
`checkedTops`. At the merge commit `77044781e` the tests of `qa/ansible` and `qa/internal/gitdirectory`, the account and
self-update suites, `tests/helpers/test_git_top.py` and the gate pass. Of the `qa/changed` tests, the one that needs
semgrep was not run there; CI runs it.
