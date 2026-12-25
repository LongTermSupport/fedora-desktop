# DBF record: git run by a play, or by shell a play or the installer holds, in a directory it did not check (issue #792)

**State: fixed for the plays, the shell written in them and `fedora-install/`.** The rest of #792 is referred below.
The class is the one of [2026-12-25-gate-root-not-toplevel-part-2.md](2026-12-25-gate-root-not-toplevel-part-2.md),
whose rules do not read these places.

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

**Is the reported behaviour pinned by a test?** The rule's own tests hold both forms. For the shell,
`scripts/test-gh-alias-wrappers.bash` holds that `clone-<alias>` sets the remote of the clone it made and leaves a folder
that was there alone.

## Rule

`play-git-directory-unchecked`, described in [QA.md](../QA.md#play-git-directory-unchecked) with what it asks for, what it
does not read and how to fix a finding. No list of places: it reads every play, task file, written include, written script,
installer script and kickstart section, so a new one is judged the day it is written.

**The next wider rule, not built:** the same reading (`src-go/qa/internal/gitdirectory`) over the shell under `files/`.
Referred below.

## Independent search

One search, by an agent that saw neither the rule nor the earlier records, before the rule was in the tree:
[the report](2026-12-25-play-git-directory-search.md). It was committed with the red rule, so history shows the two together; the
order is this record's word. Its count says 12 unsure rows; its table and list hold 13.

- **By text:** it found the scripts under `files/` and Python helpers that run git, which no reading of plays alone shows.
- **By reading:** whether a check stands before a command, whether a ceiling covers it, and git behind functions that only
  pass their words on. A text search cannot tell those.

The second way found things the first had not, and no third was tried. What stands in for it is the rule itself: it
parses every file in its scope, and found nothing there that the search had not listed.

## Scope decision

**Each part of the class sentence:**

| Part                    | Detected by                                                  | Shown by                                 |
| ----------------------- | ------------------------------------------------------------ | ---------------------------------------- |
| A play's task           | the task half: git module, `git_config`, commands            | the run over `ec6f3e19b`, and unit tests |
| Shell written in a play | includes, and `copy` content with a shell shebang            | `44e3d2a67`                              |
| Shell of the installer  | `*.bash`, `*.sh` and kickstart sections of `fedora-install/` | the run over `ec6f3e19b`, and unit tests |

**The search's unsure rows**, one table row here for one or more of its own:

| Rows (its own words for the place)                            | Outcome                                                               |
| ------------------------------------------------------------- | --------------------------------------------------------------------- |
| identity, remotes, the clone's remote, the checkouts (4 rows) | caught by the rule, fixed                                             |
| the `git` wrappers, and the default-branch queries (2 rows)   | outside: see below                                                    |
| the account helper, a Python program (1 row)                  | inside the wider class, read by no rule here: the Python part of #792 |
| the prompt hooks and the aliases (2 rows)                     | outside: see below                                                    |
| the four places under `files/`                                | clean under the same reading (referral 1), and in no play             |

**The search's items it did not judge** (git behind a call that is not named git): two Python helpers and the health
units' programs belong to the Python part, referral 2; the repository's own script under `scripts/` is read by the rules of
the first record's part 2.

**Outside the class.** Clause 3.3: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision and is
required by clause 3.1's upper bound."

- *Functions that only pass their words to git.* The repository is the caller's choice, so the hazard is judged where the
  function is called; the rule reads each such call as a git command.
- *The default-branch queries.* They are given the program to run as a word (`git`, or a function's name) and ask the
  checkout the person typed the command in. The rule cannot tell such a word from any other argument, and QA.md says so.
- *Prompt hooks and aliases.* They answer for the directory the person stands in, and the repository around it is the
  one they ask about.
- *`git_here`, `git_here_routed`, `git_here_as`.* The name is the statement that the person's own checkout is meant. It
  excuses only git that names no directory, in a function that does not change directory. Tests hold that a `-C` or a `cd`
  there is judged, and that no other name has this effect.

## Sweep and count

`qa-ansible` over every play, task file, include and installer file of the tree: **8 places**, all in the GitHub accounts
play. Fixed 8, remaining 0. Tests hold that shell the gate cannot read or parse is a finding, never skipped, and that this
repository's installer is really read.

## Proof

- **Red on the tree:** commit `44e3d2a67` (`scripts/qa-ansible.bash`, exit 1, 8 findings of this rule and no other).
- **Red on the plays before the class was fixed there:** the finished gate with `--root` on an export of `ec6f3e19b`:
  18 findings. They are four git module tasks, four in the two plays that now ask first, nine in the accounts play and one in
  the installer.
- **The finished gate over those two trees,** after the review's changes: the same 8 findings and the same 18.
- **Green:** the branch's last commit.

## Fixes

- Seven of the eight work on the checkout the person stands in, and now say so.
- `clone-<alias>` names the repository of the clone it made.

Each was read on its own. The account suite passes, with the two checkout commands covered for the first time.

## Decisions referred to the owner

1. **The shell under `files/`**, which plays copy or template. Clause 4: "Accepting a known [Instance] as unfixed for any
   reason." The same reading over its 98 shell files finds 11 places, all in one folder: a copy of code owned elsewhere,
   which Plan 00270 deletes. Fixed 0, remaining 11, reported to the owners. The scope waits for that deletion, or for a yes
   to leaving that one folder out by its exact path.
2. **Python that runs git from a play's program.** Clause 4: "Accepting a known [Instance] as unfixed for any reason." The
   rule `suite-git-root-unchecked` reads files named `.py`; a template or a program without that name is not read. The search
   lists one such program, as unsure. It stays in #792, with a rule for Python as the next step.

## Permanence

The rule blocks in `qa-ansible`, has no inline suppression and is listed by `qa-ansible --help`. A changed play, installer
file or file of the rule's own packages runs it in `qa-changed.bash` and in CI.

## Toolchain and detector gaps

- A command handed to a function as a word is not read (above).
- Shell inside a here-document of a script is text to the parser, so git in it is not judged.
- A `script` task, and a file a play copies or templates from `files/`, are the `files/` part.
- The command line of a systemd unit is not read. No unit in the tree runs git there today.

## Conformance review

[The review](2026-12-25-play-git-directory-review.md) of `1ca788d80` found that the work did not conform. It judged by
reading, because its export was refused. Each finding, and what it led to:

| Finding                                    | Outcome                                                                          |
| ------------------------------------------ | -------------------------------------------------------------------------------- |
| 1. delivered shell not read, no count      | the class sentence says "written in a play"; referral 1 now carries the count    |
| 2. correct code reported                   | fixed; each form is a fixture that must stay clean                               |
| 3. forms not seen                          | fixed, each with a fixture; unit command lines are named under the gaps          |
| 4. a name that works as an opt-out         | fixed: only git with no directory, in a function that does not leave its own     |
| 5. history does not show the order         | said under "Independent search"                                                  |
| 6. referrals cite the wrong bullet         | both cite the known-instance bullet, with counts                                 |
| 7. items not placed, saturation, the count | placed under "Scope decision"; the other two are said under "Independent search" |
| 8. the help line omits the installer       | fixed                                                                            |
