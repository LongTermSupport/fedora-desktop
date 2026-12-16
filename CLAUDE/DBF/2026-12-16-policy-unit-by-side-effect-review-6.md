# Conformance review, round 6: policy-unit-by-side-effect (issue 641)

Reviewer: independent conformance review against SPEC.md 1.1.0, sections 3, 4, 7 and 8.
Work: branch fix-641-firewall, base bce409f93, defence first introduced at 6f427f23b. This round
covers 7ebd0bd1f (red 7) and e56951a5e (the record and tip; it changes only the two DBF files,
so the code at the tip is 7ebd0bd1f's). Line numbers are at the tip unless stated otherwise.

## Reproduction (section 7)

The tip was checked out in a detached worktree of the reviewer's own, run, and removed with plain
`git worktree remove`.

| Run                                                                   | Expected                                  | Observed                                                                                                                                                                                |
| --------------------------------------------------------------------- | ----------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `./scripts/qa-ansible.bash` at e56951a5e                              | exit 0, the rule loaded                   | exit 0, "no violation of the 33 checks (... probe-failure-permits, policy-unit-by-side-effect)": the rule is in the pass line, so it ran                                                |
| `go test -count=1 ./ansible/` at e56951a5e                            | pass                                      | `ok`                                                                                                                                                                                    |
| `./scripts/qa-docs.bash` at e56951a5e                                 | exit 0                                    | exit 0, 115 files OK                                                                                                                                                                    |
| the tip's `policyunit_test.go` against 9af6810a3's rule (red-7 proof) | fails on each new spelling; passes at tip | `TestPolicyUnitBySideEffectReadsAUnitFilesDependencies` fails three expectations: the nested drop-in `files/x.d/y.service.d/z.conf`, the `agents.slice.j2` template, the `.wants/` link |

The red-7 run was made in a scratch copy (`git archive 9af6810a3 src-go` extracted under the
reviewer's scratch directory, with the tip's test file put over its own), outside every tracked
file, and deleted afterwards. Only `src-go` was extracted, so the fixture and table tests that
read files outside it failed for that reason alone; the policy-unit expectations are the three
named, as the report says. The two new silent cases (a link removal, a link to a non-policy unit)
pass at 9af6810a3 as they should.

The earlier red runs (red 1 at 6f427f23b through red 6 at 9af6810a3) were reproduced in rounds
1 to 5 and those commits have not changed. As before, the originating symptom (a host with no
firewall booting into firewalld) needs a provisioned host and a reboot, so it cannot be rerun
through the entry point.

A throwaway Go test was written only in a second scratch copy of the tip and deleted with it. It
called `policyUnitBySideEffect` on spellings the committed tests do not cover. Its results are
used below.

## Round-5 findings

| #   | Kind   | Resolved?                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| --- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | work   | **Yes, for the three spellings named.** `unitEnableLink` (policyunit.go:389-401) reports a `file` task with `state: link` whose `dest`, `path` or `name` is under `.wants/`, `.requires/` or `.upholds/` and named for a policy unit. `unitFileSuffixes` (:96-98) adds `.automount`, `.swap` and `.slice`. `isUnitFile` (:405-411) cuts at the last `.d/`. Each has a test. The probe confirms a `.socket` link by `path:` and a link by `name:` under `ansible.legacy.file` both fire. |
| 2   | work   | **Yes.** policyowners.tsv:10 now cites Approach C approved on 2026-04-21 (PLAN.md:19), Decision 1 marked user approved (:173), and Decision 2 as part of that approach, with no approval mark claimed for it. Checked against PLAN.md: Decision 2's date line (:183) reads "2026-04-21" alone, as the row now implies. QA.md:3255-3257 says the same.                                                                                                                                   |
| 3   | report | **Yes.** The Rule section (lines 67-90) now lists `sysvinit`, every unit-file key, drop-ins, unit types and the link, and quotes the current `policyUnitFix`. The Scope table has rows for the red-6 and red-7 spellings with their evidence (lines 184-186). The "merged design choice" route is gone from the Rule section.                                                                                                                                                           |

## Checks of this round's work

- **Red 7 as a commit of its own (clause 3.3 Part A).** 7ebd0bd1f widens the rule and changes
  only the rule, its docs, its tests and the one table row. It fixes no instance, because the
  tree has none. Its red is the unit tests' fixtures, and the before state reproduces as stated.
  Accepted under clause 3.3 ("on the [Instance] or a [Fixture]").
- **The link reader.** A link removal (`state: absent`) and a link named for a non-policy unit
  are pinned silent. A hard link, a copied regular file or a `touch` in a `.wants/` directory are
  also silent; systemd reads only symlinks there, so these start nothing and are not counted.
- **play-docker's row (clause 3.3 Part B, section 4).** The sentence is now confirmable line by
  line against Plan 033, and the proof still runs both ways (unchanged since round 4).
- **Message and docs (clauses 3.6, 8.3, 8.4).** The new link message carries the stable ID and the
  shared fix text with the `CLAUDE/QA.md#policy-unit-by-side-effect` route; QA.md documents the
  link bullet (:3275-3276).
- **`Requisite=` and `OnSuccess=`.** Still no test case for either (probe: `Requisite=` silent,
  `OnSuccess=` fires). Minor, not counted, as in rounds 4 and 5.

## Findings

1. **About the work.** A unit name, link `dest` or unit `src` that reads the loop item over a
   literal loop list is not judged, yet QA.md says it is (clause 3.1; clause 3.7 for the docs).

   QA.md:3279-3280 says, after the list of what the rule reports: "A literal name is judged, and
   one that reads the loop item, once per item of a literal loop list." In the code only
   `packageNames` (policyunit.go:330-345) expands the loop. `unitTask` (:302-318),
   `unitEnableLink` and `unitFileDependency` read the raw text, so `{{ item }}` resolves to no
   unit. The reviewer's probe at the tip reported none of these:

   - `ansible.builtin.systemd: {name: '{{ item }}', state: started}` with `loop: [sshd]`;
   - `ansible.builtin.file` with `dest: /etc/systemd/system/multi-user.target.wants/{{ item }}`,
     `state: link`, `loop: [sshd.service]`;
   - `ansible.builtin.copy` with `src: '{{ root_dir }}/files/{{ item }}'` over a literal list
     naming a unit file with `Wants=sshd.service`.

   The limit at QA.md:3347 names "a package or unit name held in a variable, or a loop over one",
   which is a loop over a variable, not a literal list. The `src` case is close to the limit "a
   `src` held in a variable" (:3358), but the general sentence above says the item is judged.
   So the unit-task and link spellings are unbuilt and, as documented, claimed built.

   This shape is common in the tree. Ten `systemd`/`systemd_service` tasks name `{{ item }}`
   (for example play-self-update.yml:919, play-hd-audio.yml:319, play-teamchat.yml:910), and six
   unit `copy` tasks take `src: "{{ root_dir }}/files/.../{{ item }}"` over a literal list
   (play-container-watch.yml:97, play-self-update.yml:895, play-speech-to-text.yml:846,
   play-vm-test-lab.yml:605, play-podman.yml:171, play-claude-yolo.yml:1018). None names a policy
   unit today: the reviewer read each loop list and grepped every tracked unit file for a
   dependency key naming one.

   What would resolve it: either expand the literal loop for unit tasks, links and unit `src`, as
   `packageNames` already does (`loopItems`, `withItem`), with a test each; or confine QA.md's
   sentence to package tasks and name the three loop spellings in "What it cannot see" and in the
   report's wider-rule-2 referral.

2. **About the work.** Other spellings of the same install, start or enable are silent and not
   named (clause 3.1).

   The reviewer's probe at the tip reported none of these:

   - **Free-form module arguments.** `ansible.builtin.systemd: name=sshd state=started`,
     `ansible.builtin.dnf: name=firewalld state=present` and
     `ansible.builtin.file: src=... dest=/etc/systemd/system/multi-user.target.wants/sshd.service state=link`.
     Every branch reads mapping arguments only (`managedArgs`, `argWords`). QA.md's limits
     (:3344-3360) do not name the `key=value` form. A `git grep` of every unit, package, file,
     copy and template module key followed by `word=` under `playbooks/`, `tasks/` and `roles/`
     found no use today.
   - **A unit whose repository name is not a unit's.** `isUnitFile` decides from `src` alone, so
     `src: '{{ root_dir }}/files/sshd-pull.conf'` copied to
     `/etc/systemd/system/foo.service.d/pull.conf`, or an extensionless `files/pull-unit` copied
     to `/etc/systemd/system/pull.service`, is not read, though `dest` shows it is a unit. QA.md
     (:3270-3272) describes what `src` is read, but "What it cannot see" does not name a unit
     with a non-unit `src` name. Every `{{ root_dir }}/` `src` of a system or user unit write in
     the tree has a unit-shaped name today (the reviewer listed the 18 such tasks).
   - **A templated link `state`.** `state: "{{ s }}"` on a `.wants/` link is silent, while a
     templated `state` on a unit task counts as starting (QA.md:3264-3265). Not named.

   None has an instance today. What would resolve it: for each, either build it (parse a
   free-form argument string; judge a copy as a unit when `src` or `dest` is unit-shaped; count a
   templated link `state` as a link) or name it in "What it cannot see" and the report's
   wider-rule-2 referral.

No finding about the report this round. Resolving findings 1 and 2 will need the Rule section,
the Scope table and the Conformance review section brought up to the new commit, as in round 5.

## Independent search

These techniques were used, none of them through the rule:

- **Unit-file settings.** Every setting that starts, enables or pulls in a unit (`Wants`,
  `Requires`, `BindsTo`, `Upholds`, `OnFailure`, `OnSuccess`, `Unit`, `Also`, `WantedBy`,
  `RequiredBy`, `UpheldBy`, `Sockets`, `Service`), spaced or not, was searched with `git grep`
  across all tracked files except completed plans, DBF records and `untracked/`, filtered for
  every unit name in `policyunits.tsv`.
  - Found: the rule's fixture (`flagged.yml:82`); the active plan review's quoted
    `Requires=docker.service` (prose, as in rounds 4 and 5); and
    `files/etc/systemd/system/lxc-docker-user-iptables-reconcile.service:16`
    `WantedBy=docker.service`, which is green 5's fix and starts no docker (it is pulled in by
    docker, not the reverse).
- **Unit writes by destination.** Every `dest:` under `playbooks/`, `tasks/` and `roles/` naming
  a systemd path, a unit suffix or a `.d/` directory (64 lines) was listed, and the `src` or
  `content` of each system and user unit write was read. All are `content` or a
  `{{ root_dir }}/` `src` with a unit-shaped name, or a `{{ item }}` `src` over a literal list
  (finding 1). None names a policy unit.
- **Links.** Every `state: link` or `state: hard` task (9) was read: each links a binary or a
  directory under `/usr/local/bin` or a kit root, none into a systemd directory. Every
  `.wants`/`.requires`/`.upholds` mention is a comment, a debug hint, or the removal at
  play-lxc-install-config.yml:463 and play-claude-yolo.yml:1065.
- **Loop-item unit tasks.** Every unit task whose `name`, `unit` or `service` reads `{{ item }}`
  (19 matches, 10 unit tasks) was read with its loop: none names a policy unit.
- **Free-form arguments.** No unit, package, file, copy or template task in the tree uses
  `key=value` arguments.
- **Probes** at the tip, listed under the findings and "Checks".

New: findings 1 and 2, spellings with no instance. No in-class instance remains in the tree that
the rule misses.

## Summary

| Kind             | Count | Findings |
| ---------------- | ----- | -------- |
| About the work   | 2     | 1, 2     |
| About the report | 0     |          |

The tip is green through `./scripts/qa-ansible.bash` with the rule loaded, and the Go tests and
docs gate pass. Red 7's proof reproduces: three expectations fail against 9af6810a3's rule and
pass at the tip. All three round-5 findings are resolved.

The conformance does not yet hold, for two reasons:

- **The loop item (finding 1).** QA.md says a name reading the loop item over a literal list is
  judged; only package tasks do it. Unit tasks, links and unit `src` over a literal loop are
  silent, a shape the tree uses sixteen times.
- **Unnamed spellings (finding 2).** Free-form module arguments, a unit copied from a
  non-unit-named `src`, and a templated link `state` are neither detected nor named as limits.

Each is either a small widening or a limits sentence, by the standard rounds 4 and 5 applied.

Verdict: DOES NOT CONFORM
