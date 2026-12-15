# Defence Before Fix report: remote-dir-copy repairs that do not cover

## Specification followed

Defence Before Fix method specification 1.1.0 (published 2026-10-02), from the cached copy the
refresh script listed at the start of the session.

## Toolchain

- **Languages.** The class lives in Ansible YAML, and the detector is Go. The Go guide applies
  to the detector's tests. Ansible has no guide, so the contract was filled from the fallback
  guide: the project's own Go rule host for Ansible, `src-go/qa/ansible`.
- **Entry point.** `scripts/qa-ansible.bash`, which builds and runs `qa-ansible`. It runs in
  `qa-all.bash`, and `qa-changed.bash` runs it for any change to YAML or to `src-go/qa/`.
- **Single-rule harness.** `go test ./ansible/ -run RemoteDirCopy` in `src-go/qa`, against
  `tests/fixtures/ansible-remote-dir-copy/flagged.yml` (each `# EXPECT-FINDING` line must be
  reported, and nothing else) and `clean.yml` (nothing may be reported).
- **Listing.** `qa-ansible --help` and `CLAUDE/QA.md` name every rule. The rule already existed,
  so this work widens a defence the project has.
- **Rule host.** The existing rule (`remote-dir-copy`), first in the contract's rule-host order.
- **Calibration.** None recorded. Every finding blocks.

## Defect and class

**Originating instance.** Issue #653: `modeSetUnder` in `src-go/qa/ansible/remotedircopy.go`
accepted, as the fix for a `remote_src` tree copy, a recursive `file` task that leaves the
hazard in place. The issue names four ways: a mode without read for others, a templated mode, a
`when`, and different tags.

**Class.** A `copy` task with `remote_src: true` that copies a directory tree on the managed
host, where the run does not then guarantee that every copied file and directory gets a mode
that others can read and enter, on every run that runs the copy.

**Hazard.** Each copied file keeps its source's mode (ansible-core 2.21 and later; a source
unpacked under umask 0077 is 0600), or before 2.21 gets the files' mode on its directories too.
Another user, such as a rootless podman build reading the tree, then cannot read or traverse
it, and the build fails.

## Rule

- **Detector:** `qa-ansible`, rule `remote-dir-copy`, documented in `CLAUDE/QA.md#remote-dir-copy`.
  The section now lists what counts as the fix.
- **Message:** "copies a directory on the managed host, so no mode it gives sets the copied
  files: … follow it with a file task on its destination with recurse: true and a mode that lets
  others read the files and enter the directories, run on every run that runs the copy (no when,
  loop or tag of its own)".
- **Width.** A later `file` task on the destination, with `recurse: true`, counts as the fix only
  when all of the following hold:
  - **Mode.** Worked out on a file at 0600 and a directory at 0700, the mode lets others read
    the file and enter the directory. The rule evaluates octal modes, unquoted YAML integers and
    symbolic modes. A templated mode never counts.
  - **Gates.** Each of its gates (`when` items, `loop`, `with_*`, `delegate_to`, `check_mode`
    other than false, a play's `hosts`), its own or inherited from a block or play, is one the
    copy has too.
  - **Tags.** Its tags, own and inherited, are exactly the copy's.
  - **Rescue.** It is not in a rescue the copy is not in.
  - **Failure.** It has no `ignore_errors` (its own or a block's) and no `failed_when`.
- **Excluded as hazard-free:**
  - A repair with extra conditions the copy also has: the two run together.
  - A repair in the copy's `always` section, which runs whether or not the copy fails.
- **Next wider rule considered:** a later task that takes the modes back away, such as a
  `file`, `copy` or `command` task after the repair that sets a mode without read for others on
  the destination or on a path under it, or a second copy into the tree. I did not build it. No
  instance exists today, and it would flag a file kept private on purpose inside a shared tree.
  The decision is referred below.

## Proof

- **Red 1, 4dea3ec77.** Fourteen flagged cases, one for each way a repair fails, and five clean
  covering repairs. The unchanged rule reported none of the fourteen:
  `go test ./ansible/ -run RemoteDirCopy` gave
  `got [14 … 136]` against `want [14 … 136 151 163 175 187 199 211 224 239 253 267 284 296 309 322]`.
- **Green 1, 54a229a59.** `go test ./ansible/ ./cmd/qa-ansible/` is ok.
- **Red 2, 5cf659f0f** (the widening from the reconciliation). The cases `ignore_errors` on the
  repair, `failed_when: false`, and `ignore_errors` on the repair's block gave
  `got [… 309 322]` against `want [… 309 322 335 348 361]`.
- **Green 2, 1511edbf4.** `go test ./ansible/ ./cmd/qa-ansible/` is ok.
- **Through the entry point.** A throwaway git tree holds one playbook and `tasks/proof.yml`,
  which is a tree copy followed by a repair with `when: voices_fix | bool`. On that tree,
  `scripts/qa-ansible.bash --root <tree>` exits 1 and reports
  `tasks/proof.yml:3: remote-dir-copy`. The run's other three errors are the scratch playbook's
  hygiene, scope and audience.

## Independent search

The `defence-before-fix:independent-searcher` agent was dispatched before any rule change. It
had the class and hazard sentences and was kept out of the detector, its fixtures and the QA.md
section. Its file is `dbf/search-remote-dir-copy-cover.md`.

- **What it found.** Two `remote_src` tree copies, both in `tasks/claude-yolo-image.yml`
  (lines 117 and 142). Each has a repair straight after it, with the same tags and
  `u=rwX,go=rX`. It also listed about 30 single-file `remote_src` copies, the `unarchive` tree
  extractions, and no `cp -r`, `rsync` or `synchronize` task.
- **Text search alone** proved the list complete, and proved that no shell tree copy exists.
- **Reading alone** found which copies are trees (a `src` ending in `/` and no mode), that the
  repairs match their copies in tags, path and conditions, and that the import sites carry no
  tags or `when`.
- **What the rule initially missed.** The search counted `ignore_errors` among the ways a repair
  can miss, and the first widening did not check it. The rule was widened in 5cf659f0f and
  1511edbf4.

## Scope decision

Class sentence, unchanged: "A `copy` task with `remote_src: true` that copies a directory tree
on the managed host, where the run does not then guarantee that every copied file and directory
gets a mode that others can read and enter, on every run that runs the copy."

**Each part of the sentence, and how the rule detects it:**

- **"a `copy` task with `remote_src: true`"**: detected (`copiesRemoteTree`). Shown by every
  flagged case, and by the clean `remote_src: false` and `unarchive` cases.

- **"that copies a directory tree"**: detected when the `src` ends in `/` or the task has a
  `directory_mode`. Not detected for a `src` naming a directory with neither, because reading the
  task cannot tell such a source from a file. This is an in-class miss. It is a widening no
  practical detector can express: only the managed host knows whether the path is a directory,
  and the alternative, flagging every `remote_src` copy, would flag the roughly 30 single-file
  copies. It is a toolchain gap under clause 3.2, recorded in the project's known-gap record for
  the rule, the "cannot see it" sentence of `CLAUDE/QA.md#remote-dir-copy`, and the rule is built
  as far as it can go. The search, by reading, found no such copy today. Each `remote_src` copy
  without a trailing slash copies one file. The searcher left three unsure:

  - `play-teamchat.yml:393` copies a downloaded release asset.
  - `tasks/ccy-release-command.yml:68` copies a downloaded release binary.
  - `tasks/build-go-command.yml:113` copies one built binary.

  I read all three, and each is a single file.

- **"every copied file and directory gets a mode others can read and enter"**: detected by
  `modeOpensTree`. Shown by the flagged cases `0700`, `u=rwX,go=`, `0644` and `u=rwX,go=r`, and
  the templated mode; by the clean cases `0755`, `a+rX`, `u=rwX,g=rX,o=rX` and `u=rwX,go=u-w`;
  and by the 26-row unit table `TestAModeCoversOnlyWhenOthersCanReadEveryFileAndEnterEveryDirectory`.

- **"on every run that runs the copy"**: detected by `runsWith`. Shown by flagged cases for each
  of these:

  - a `when` on the repair, and on its block;
  - other tags, extra tags, and a block's tag;
  - a rescue;
  - a loop;
  - `check_mode`;
  - `delegate_to`;
  - `ignore_errors` on the repair, and on its block;
  - `failed_when`.

  The clean cases are the same `when` and tags, a shared block, an unconditional repair after a
  conditional copy, and a repair in `always`.

**Each finding in the search file:**

- `tasks/claude-yolo-image.yml:117` and `:142`: caught by the rule as tree copies. Each has a
  repair that covers it, so neither is reported. Inside the class, and fixed before this work.
- **Single-file `remote_src` copies:** outside the class. The Part B sentence is: "The source
  is one file, so the copy's own `mode` sets the file it writes on every ansible-core release,
  and there is no tree whose files could keep their source's modes." I confirmed it by reading
  each one, and the searcher read the rest.
- **`unarchive` with a mode** (`ccy-release-tree.yml:78`, `play-network-tools.yml:71`,
  `play-nvidia.yml:185`, `install-fzf.yml:57`, `play-cli-tools.yml:306`, `play-python.yml:215`,
  `:259` and `:301`): outside the class, because the module is not `copy`. The Part B sentence
  is: "`unarchive` applies its `mode` to every member it extracts, so the tree it writes has the
  mode the task gives." Each sets a mode with read for others (`u=rwX,go=rX` or `0755`).
- **`unarchive` without a mode** (`play-toolbox-install.yml:91`,
  `play-virtualbox-windows-vm-setup.yml:63`): outside the class. The Part B sentence is: "Each
  unpacks into the running user's own scratch directory or Downloads, and only that user reads
  the files (the Toolbox installer run from it, and VBoxManage importing the OVA), so no other
  user's read can fail." I confirmed it by reading the tasks after each unpack, at
  `play-toolbox-install.yml:91-110` and `play-virtualbox-windows-vm-setup.yml:63-80`.
- **`tar -x` in `play-markless.yml:60` and `play-qobuz.yml:62`:** outside the class. The Part B
  sentence is: "Each extracts one binary into a temporary or Downloads directory and moves that
  one file, so no tree is left for another user to read."
- **The read-back assert at `tasks/claude-yolo-image.yml:485-505`:** not an instance. It is a
  detective check on the build context.

**Clause texts relied on**, quoted from the copy read:

- **For the ignore_errors widening**, clause 3.1: "If an independent search finds [Instances]
  the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be widened until it
  catches them."
- **For each exclusion above**, clause 3.3 Part B: "Can the [Practitioner] write down why the
  [Hazard] cannot arise in the code being excluded? If they can, the exclusion is a
  [Narrowing], it is theirs to make, and they record that sentence."
- **For the class bounds**, section 4: "What [Class] the [Defect] belongs to, and where its
  bounds sit (clause 3.1)."

## Sweep and count

- **Scope.** Every file the gate reads: what git would publish under `playbooks/`, `tasks/`,
  `vars/`, `environment/` and `roles/`. That is all first-party Ansible.
- **Excluded.** `tests/fixtures/` (the fixtures) and `CLAUDE/Plan/Completed/` (plan records
  that Ansible never loads).
- **Runs.** `scripts/qa-ansible.bash` exited 0 at 54a229a59 and again at 1511edbf4.
- **Count.** 0 instances. Both tree copies in the repository are covered by a repair that meets
  every condition.

## Fixes

None needed. The sweep found no instance, and the search agrees. No instance was suppressed or
left with the hazard.

## Decisions referred to the owner

1. **The next wider rule, a later task taking the modes back away, is left unbuilt.** It falls
   under this section 4 bullet: "Leaving unbuilt the next wider [Rule] that clause 3.1 required
   the [Practitioner] to name, where it was rejected because no [Instance] of it exists today
   rather than because the [Hazard] cannot arise there."

   - **What it would add.** Any task after the repair that sets a mode without read for others
     on the destination or under it, and a second copy into the tree.
   - **Counts.** 0 fixed and 0 remaining; no instance exists.
   - **What stopped it.** It would also flag a file kept private on purpose inside a shared tree,
     which then needs an exception route.
   - **What it would take.** A rule over the later tasks' paths and modes, with an allowlist of
     private paths.

   The rule as built is merged at full width for the class above. This leaves only the extension
   to the owner.

## Permanence

`remote-dir-copy` is part of `qa-ansible.bash`, which `scripts/qa-gates.tsv` runs in
`qa-all.bash` and which `qa-changed.bash` runs for YAML and `src-go/qa/` changes.

- **Green.** `scripts/qa-ansible.bash` exits 0 over the repository.
- **Loaded.** The same entry point reports the rule on the proof tree. The gate's pass line does
  not name the rule, which is filed as issue #659.
- **CI.** `.github/workflows/qa.yml` runs `qa-changed.bash` (diff mode) or `qa-all.bash` (full
  mode). Both reach this gate for these files. This work did not change CI.

## Toolchain and detector gaps

- **A directory `src` with neither a trailing slash nor a `directory_mode`** cannot be seen. This
  is clause 3.2, recorded in `CLAUDE/QA.md#remote-dir-copy`.
- **The pass line of `qa-ansible.bash` omits several rules**, `remote-dir-copy` among them, so a
  reader cannot confirm from it that the rule ran. Filed as issue #659.

## The original defect

The defect was the rule's own under-reach, and the widened rule is its fix.
`TestRemoteDirCopyProvesItselfAgainstTheFlaggedFixture` reproduces it: each of the issue's four
cases has a flagged fixture (`0700` and `u=rwX,go=`, the templated mode, the `when`, and the
other tags), red at 4dea3ec77 and green at 54a229a59.

## Conformance review

Pending.
