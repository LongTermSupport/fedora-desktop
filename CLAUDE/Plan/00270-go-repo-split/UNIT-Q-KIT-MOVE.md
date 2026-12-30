# Unit Q: the QA module's runner and helpers move to the kit

The kit version is `v0.15.0`. The order of the commits, each built and tested before the next:

1. The version, and this record.
2. The project rules that name `qa/internal/proc` accept the kit's package beside it, each with a red
   fixture first. `project_runner_verdict_dropped` learns the kit's `CutShort` in the same step, on
   its own commit.
3. `qa/internal/proc` becomes the kit's types under the old name; its own code and tests go.
4. The import paths are rewritten by a program, so that this commit holds nothing else.
5. `cmdmain` and `cmdmaintest`, and the three old packages are deleted: nothing imports them any
   more. `src-go/extracted-trees.tsv` has a row for each, so that none can come back. That gate
   holds the old path out, and no rule fixture imports it.
6. `discovery`, with this repository's own lists in one package.

Edits made by a program are recorded, with the program's text, in
[UNIT-Q-KIT-MOVE-PROGRAMS.md](UNIT-Q-KIT-MOVE-PROGRAMS.md).

## Tests that do not move

The three scenarios of `qa/internal/proc/tree_test.go` (a whole process tree is ended) are not moved:
the kit runs the same three in its `execx/tree_test.go`. The copy here is deleted. The scenarios of
`proc_test.go` have their twins in the kit's `qakit/proc`.

## The callers of Leftover

The kit also reports `Leftover` when the command itself exited non-zero. Nineteen files here look at
`Leftover` before the exit status. Each gets one fixture, in the commit that changes the runner: the
fake runner returns a non-zero `Code` with `Leftover` true, and the test asserts what the caller
returns.

What the caller decides may change, so these come first:

- `cmd/qa-lock`
- `helpertests`
- `plantests`
- `hookhandlers`
- `godeps`
- `internal/semgrepreport` (its self-test)
- `vmtestmanifest` (its validator)

Two read an exit status that is an answer and not a failure. Both take the error: a run that left a
process behind was not seen to its end, so its exit status is not read as an answer.

- `privatenames` (its public repositories)
- `branchhygiene`

Only the text of an error may change:

- `bashlimits`
- `branchdelete`
- `discovery` (its list)
- `hiddenbindings`
- `internal/gittree`
- `nestedscratch`
- `privatenames` (its main part)
- `toolchain`
- `untrackedaudit`

`internal/cmdmaintest` is the nineteenth: it is replaced by the kit's own.

These fixtures were not seen red before the move, and could not be: the fakes set `Leftover`
themselves, and the callers already asked it first. They hold the behaviour after the move.

The kit's own `qakit/proc` tests pass when run from this module with `-race`, the ones for a command
in a group or session of its own and for a grandchild in a third group included.

The rule `project_runner_verdict_dropped` now judges the order of the reads as well: a status read
before both verdicts are known is a finding, in a wrapper too. It found 11 places here. `qa/all` read
a gate's status before `Leftover` in two of them, each fixed with a test that failed first; the other
nine changed order and wording only.

One of the two changes how a whole run goes on: a stage that exits 2 and left a process behind is now
a failed stage, so the later stages still run. Exit 2 alone still ends the run. The run fails either
way: the status of a run that left a process is no answer, so it is not read as "cannot run".

A test that goes red over a non-zero exit with a child left behind is the expected difference, not a
fault of the move.

## Discovery

`qa/discovery` and `qa/internal/rootpath` are deleted, each with its row in
`src-go/extracted-trees.tsv`. `qa/internal/repofiles` holds what is this repository's own: where the
table of trees is, and the lists of playbooks, helper tests and plan tests. Thirteen gates each held
a copy of the function that asks for a list and splits the answer; they now call `repofiles.List`.
These edits were made by hand, no program.

Proof: the command built before the change and the one built after it print the same bytes for each of
the twelve lists, over a checkout of this repository.

What differs:

- `qa-discovery` takes `--root` only. Nothing here gave it `--scripts`.
- The table of trees is always the listed tree's own `scripts/qa-trees.tsv`.
- `repofiles.List` refuses a path outside the root by name, for every gate; before, only one gate
  looked.
