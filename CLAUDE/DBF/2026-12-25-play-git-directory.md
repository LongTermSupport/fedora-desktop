# DBF record: git run by a play, or by shell a play or the installer holds, in a directory it did not check (issue #792)

**State: fixed for the plays, the shell they write and `fedora-install/`.** The rest of #792 is referred below.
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

**Class:** a play, shell a play writes to a machine, or shell of the installer, that runs git in a directory without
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
[the report](2026-12-25-play-git-directory-search.md).

- **By text:** it found the scripts under `files/` and Python helpers that run git, which no reading of plays alone shows.
- **By reading:** whether a check stands before a command, whether a ceiling covers it, and git behind functions that only
  pass their words on. A text search cannot tell those.

## Scope decision

**Each part of the class sentence:**

| Part                   | Detected by                                          | Shown by                                 |
| ---------------------- | ---------------------------------------------------- | ---------------------------------------- |
| A play's task          | the task half: git module, `git_config`, commands    | the run over `ec6f3e19b`, and unit tests |
| Shell a play writes    | includes, and `copy` content with a shell shebang    | `44e3d2a67`                              |
| Shell of the installer | `*.bash` and kickstart sections of `fedora-install/` | the run over `ec6f3e19b`, and unit tests |

**The search's unsure rows**, one table row here for one or more of its own:

| Rows (its own words for the place)                            | Outcome                                                               |
| ------------------------------------------------------------- | --------------------------------------------------------------------- |
| identity, remotes, the clone's remote, the checkouts (4 rows) | caught by the rule, fixed                                             |
| the `git` wrappers, and the default-branch queries (2 rows)   | outside: see below                                                    |
| the account helper, a Python program (1 row)                  | inside the wider class, read by no rule here: the Python part of #792 |
| the prompt hooks and the aliases (2 rows)                     | outside: see below                                                    |
| the four places under `files/`                                | outside, for the same reasons, and in no play: the `files/` part      |

**Outside the class.** Clause 3.3: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision and is
required by clause 3.1's upper bound."

- *Functions that only pass their words to git.* The repository is the caller's choice, so the hazard is judged where the
  function is called; the rule reads each such call as a git command.
- *The default-branch queries.* They are given the program to run as a word (`git`, or a function's name) and ask the
  checkout the person typed the command in. The rule cannot tell such a word from any other argument, and QA.md says so.
- *Prompt hooks and aliases.* They answer for the directory the person stands in, and the repository around it is the
  one they ask about.
- *`git_here`, `git_here_routed`, `git_here_as`.* The name is the statement that the person's own checkout is meant. A
  test holds that no other name has this effect.

## Sweep and count

`qa-ansible` over every play, task file, include and installer file of the tree: **8 places**, all in the GitHub accounts
play. Fixed 8, remaining 0. Tests hold that shell the gate cannot read or parse is a finding, never skipped, and that this
repository's installer is really read.

## Proof

- **Red on the tree:** commit `44e3d2a67` (`scripts/qa-ansible.bash`, exit 1, 8 findings of this rule and no other).
- **Red on the plays before the class was fixed there:** the finished gate with `--root` on an export of `ec6f3e19b`:
  18 findings. They are four git module tasks, four in the two plays that now ask first, nine in the accounts play and one in
  the installer.
- **Green:** the branch's last commit.

## Fixes

- Seven of the eight work on the checkout the person stands in, and now say so.
- `clone-<alias>` names the repository of the clone it made.

Each was read on its own. The account suite passes, with the two checkout commands covered for the first time.

## Decisions referred to the owner

1. **The shell under `files/`.** Clause 4: "Accepting a known [Instance] as unfixed for any reason." One folder there is a
   copy of code owned elsewhere, which Plan 00270 deletes. The scope waits for that deletion, or for a yes to leaving that
   one folder out by its exact path.
2. **Python that runs git from a play's program.** Clause 4: "Leaving unbuilt the next wider [Rule]". The rule
   `suite-git-root-unchecked` reads files named `.py`; a template or a program without that name is not read. It stays in #792.

## Permanence

The rule blocks in `qa-ansible`, has no inline suppression and is listed by `qa-ansible --help`. A changed play, installer
file or file of the rule's own packages runs it in `qa-changed.bash` and in CI.

## Toolchain and detector gaps

- A command handed to a function as a word is not read (above).
- Shell inside a here-document of a script is text to the parser, so git in it is not judged.
- A `script` task, and a file a play copies from `files/`, are the `files/` part.

## Conformance review

To be added from the review.
