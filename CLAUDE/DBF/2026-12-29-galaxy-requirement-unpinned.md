# An install that depends on the Galaxy index or a movable name (issue #342)

Specification: Defence Before Fix 1.1.0.

## The class

An Ansible role or collection the repository installs that is not named by its own source
repository and a full commit: the install then needs an index to be up, and takes whatever a name
means that day.

## The rule

`galaxy-requirement-unpinned`, `TestEveryGalaxyRequirementIsPinned` in `src-go/qa/toolchain`
([QA.md](../QA.md#galaxy-requirement-unpinned)). It reads every tracked requirements file and
every `ansible-galaxy ... install` in a Dockerfile, workflow or shell script.

The next wider rule, every installer of every kind, was not built: the other installers have their
own pin rules or none, and each needs its own parser.

## The search, made before the rule existed

A read-only agent searched tracked files and walked the playbook, task, vars, workflow and
requirements files. It found four instances in two files: the two collections of
`requirements.yml`, and the same two in `.claude/ccy/Dockerfile`. It did not read all shell, Go
and Docker files in full.

## Sweep

The rule found the same four instances. Its first form also reported message text that quotes the
command, in two shell files; it now drops a quoted text that holds a space.

An independent read then found that an install from a requirements file the rule does not read
passed, and that a flag's value was reported as a requirement. Both have rows, red in a commit of
their own.

All four are fixed. `community.general` needs `community.library_inventory_filtering_v1`, which is
named as a third entry.

## Named limits

The rule does not read, and each is stated in [QA.md](../QA.md#galaxy-requirement-unpinned):

1. a command built as a list in a playbook or in Go;
2. a command handed to a shell as one quoted text;
3. the collections the unpinned `ansible` Python package carries;
4. which flags of the command take a value, beyond a list it holds: the value of a flag not
   listed is reported as a name, which refuses a harmless command and lets nothing through.

One limit is on the routing, not the rule: a walker row nothing fails without. The rule's row
in the table of tree walks (`src-go/qa/changed/walkers_test.go`) is a pin (it passes before and
after): no test fails when it is taken out. With it there, narrowing the routing row in
`scripts/qa-routing.tsv` fails the walk test.

The two list-built installs there are (the self-update play and `consumer-install`) both read
`requirements.yml`, and no instance of 2 was found. The third stands: that package is unpinned, and
pinning it is a separate decision.

## Proof

- Red: the tests alone, in the commit before the change, `go test ./toolchain` in `src-go/qa`.
- Green: the same command on the commit after it.
- `TestGalaxyPinRuleOnMadeUpFiles` holds the pairs: a source and a full commit passes; a short
  commit, a branch, a tag, a range and a name without a source are each refused.
