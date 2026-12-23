# Conformance review, round 4: policy-unit-by-side-effect (issue 641)

Reviewer: independent conformance review against SPEC.md 1.1.0, sections 3, 4, 7 and 8.
Work: branch fix-641-firewall, base bce409f93, this round b4e75dc94 (red 5), e9d142050 (green 5)
and 61ed2e133 (the record, the tip; it changes only the two DBF files). Line numbers are at the
tip unless stated otherwise.

## Reproduction (section 7)

Each commit was checked out in a detached worktree of the reviewer's own and run through
`./scripts/qa-ansible.bash`; both worktrees were removed afterwards with `git worktree remove`.

| Commit    | Expected                                                                               | Observed                                                                                                                                                                                                                                                           |
| --------- | -------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| b4e75dc94 | exit 1, two findings: play-lxc-install-config.yml:448, play-prevent-ssh-suspend.yml:32 | exit 1, exactly those two play-ux findings, `policy-unit-by-side-effect`: "writes a unit with Requires=docker.service ..." at :448 and "writes a unit with Wants=sshd.service ..." at :32, each with `Why and how to fix: CLAUDE/QA.md#policy-unit-by-side-effect` |
| e9d142050 | exit 0, the rule's ID in the pass line                                                 | exit 0, "no violation of the 33 checks (... probe-failure-permits, policy-unit-by-side-effect)", so the rule was loaded                                                                                                                                            |

At the tip, `cd src-go/qa && go test -count=1 ./ansible/` passes, and `./scripts/qa-docs.bash`
exits 0. The fixture holds 14 `# EXPECT-FINDING` lines, as the report says.

The originating symptom (a host with no firewall boots into firewalld) needs a provisioned host
and a reboot; it cannot be rerun through the entry point, so the verdict rests on the red and
green runs and static reading.

A throwaway Go test, written only in the reviewer's own detached worktree at e9d142050 and
deleted before the worktree was removed, called `policyUnitBySideEffect` on spellings the
committed tests do not cover. Its results are used in finding 2.

## Round-3 findings

| #   | Kind   | Resolved?                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| --- | ------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | work   | **Yes, for the two instances; partly for the class.** Red 5 reads `Wants=`/`Requires=`/`BindsTo=`/`Upholds=` from a copy/template `content` or a `{{ root_dir }}/` unit-file `src` (policyunit.go:350-374), and fires on both sites. Green 5 fixes both: the guard keeps `After=sshd.service` only (play-prevent-ssh-suspend.yml:40), and the reconcile unit drops `Requires=` and is `WantedBy=docker.service`. Other spellings of a start through a unit file remain undetected and unnamed (finding 2). |
| 2   | work   | **Yes.** `reloaded` and a templated `state` count as starts (policyunit.go:80-82, :292-294); `unit`/`service` and `pkg` are read (:290, :317). Each has a test (policyunit_test.go:43-56).                                                                                                                                                                                                                                                                                                                 |
| 3   | work   | **No, as written** (finding 1). The row is now backed by a real owner decision, but it cites the wrong document for it, and the table's rule now admits a "merged design choice", which section 4 does not allow an agent to treat as an Exception.                                                                                                                                                                                                                                                        |
| 4   | work   | **Yes.** QA.md:3325-3329 gives the kickstart's `firewall --enabled --service=ssh` its sentence, confirmed against `fedora-install/ks.cfg`; the report's Scope decision repeats it.                                                                                                                                                                                                                                                                                                                         |
| 5   | work   | **Yes.** Plan 00135 PLAN.md:391-407 is history in the past tense, names `_fd-ssh-suspend-guard`, and no longer says "that issue".                                                                                                                                                                                                                                                                                                                                                                          |
| 6   | work   | **Yes.** "boot" is gone from policyunit.go:16; the class sentence now matches QA.md:3233-3236 and policyunits.tsv.                                                                                                                                                                                                                                                                                                                                                                                         |
| 7   | report | **Yes.** Report Proof (:119-122) gives `play-lxde-install.yml:34`.                                                                                                                                                                                                                                                                                                                                                                                                                                         |

## Checks of this round's work

- **The unit-dependency reader** (policyunit.go:350-374). It reads every line of `content`, or
  the `src` file when the path ends in a unit suffix (`.service`, `.socket`, `.timer`, `.path`,
  `.target`, `.mount`, optionally `.j2`). It splits on the first `=` after trimming the line, and
  reports a dependency key naming a policy unit the file does not own. An unreadable unit `src`
  is reported, never skipped. Correct for what it covers. It does not read drop-ins (`.conf`)
  by `src`, other start keys, or a `Key = value` spelling (finding 2).
- **`Requisite=` removed in green 5** (policyunit.go:89-91; QA.md:3267). The sentence is right:
  systemd.unit(5) says a `Requisite=` unit fails when the named unit is not already active and
  never starts it, so that is precision under clause 3.1's upper bound. Two things fall short.
  The narrowing was made in the green commit, not in a commit of its own. And no test pins
  `Requisite=` as silent, so the "both ways" proof of clause 3.3 Part B rests on the sentence
  alone. The reviewer's probe confirmed it is silent at e9d142050. This is minor: no instance
  depended on it, and the red and green runs are unaffected. Adding the case to
  `TestPolicyUnitBySideEffectReadsAUnitFilesDependencies` would close it.
- **The reconcile unit and its [Install] section.**
  `files/etc/systemd/system/lxc-docker-user-iptables-reconcile.service` now has `After=` and
  `PartOf=docker.service`, `Type=oneshot` with `RemainAfterExit=yes`, and
  `WantedBy=docker.service`.
  - Enabling it makes a `docker.service.wants` link, so docker starting (at boot, or on a
    restart) pulls the unit in. Nothing in the unit starts docker.
  - `PartOf=` propagates docker's stop and restart to the unit, which stays active through
    `RemainAfterExit`. The persistence path is kept and the hazard is gone. Correct.
- **The task that removes the old link** (play-lxc-install-config.yml:458-466). It removes
  `multi-user.target.wants/lxc-docker-user-iptables-reconcile.service` before the enable task
  (:471-478, `daemon_reload: true`). The reasoning in its comment holds:
  - `systemctl is-enabled` reads the links on disk, so a stale link would report the unit
    enabled.
  - The systemd module would then skip `enable`, and the new `docker.service.wants` link would
    never be made.
  - The task is idempotent, and gated on the same `docker_daemon_check` as its neighbours.
  - The rule does not flag the reconcile unit's own `enabled: true`/`state: started`, which is
    right: that unit is not a policy unit.
- **play-prevent-ssh-suspend.** Dropping `Wants=` leaves the guard ordered after sshd. With sshd
  off there is no session to guard. Correct.
- **Message and docs.** The finding message keeps the stable ID and the QA.md anchor (SPEC 3.6,
  8.3). QA.md states the correct construction for a unit (`After=` alone, or `PartOf=` plus
  `WantedBy=` the policy unit; :3355-3357), as 8.4 asks. The catalogue line names the new path
  (catalogue.go:71-72).

## Findings

1. **About the work.** As written, play-docker's row and the table's rule do not meet section 4
   or clause 3.3 Part B.

   - **Which rule applies.** policyowners.tsv:6-9, QA.md:3249-3254 and the fix text every finding
     prints (policyunit.go:41-43) now say a row may cite "an owner decision or a merged design
     choice", recorded by "the team's coordinator".
     - Section 4: "An [Exception] exists only where a human has discussed it, agreed it and
       documented it for that project. Nothing an [Agent] concludes on its own creates one."
     - A team coordinator is an agent seat. In this repository agents write design documents and
       merge them to F44 themselves (CLAUDE.md, "QA Mandatory Before Commits").
     - So "a merged design choice" is not, as a class, a human's agreement. As worded, the rule
       lets an agent create an exception by citing agent-written, agent-merged text, and every
       finding message tells the next agent it may do so.
     - Clause 3.5 adds: "every [Suppression] it carries is covered by a recorded decision".
   - **What the row cites.** The row cites CLAUDE/ContainerEngines.md line 62 and
     `CLAUDE/Plan/Completed/033-ddev-installation/container-engine-strategy.md`.
     - Line 62 is a summary pointing at that analysis.
     - The analysis's own status line (:5) reads "Analysis — awaiting user decision".
     - Read as cited, the row rests on an analysis awaiting a decision, not on a decision.
   - **What exists but is not cited.** The owner's decision is recorded elsewhere, and it covers
     exactly what the rule reports.
     - `CLAUDE/Plan/Completed/033-ddev-installation/PLAN.md`:19 reads "User approved Approach C
       on 2026-04-21".
     - Decision 1 (:156-173, "user approved") chooses rootful Docker.
     - Decision 2 (:175-183) has `docker.service` and `docker.socket` enabled so DDEV works
       straight after boot.
     - So the substance holds: the hazard ("without its owner having chosen it") cannot arise in
       play-docker. The Part B sentence can be written and confirmed, which makes the row a
       Narrowing within the practitioner's authority, enumerable in the table.
   - **Doubt in the record.** The record does not write that sentence. It frames the row as the
     coordinator's act, listed under "Decisions referred to the owner" for the owner to reverse.
     Clause 3.3 Part B and section 4 read a referral made out of doubt as a Suppression.
   - **What would resolve it.**
     - Cite Plan 033 PLAN.md's user approval (Decisions 1 and 2) in the row.
     - Write the Part B sentence with it, in the row or QA.md: "the owner approved docker.service
       and docker.socket enabled and started by this play, so the hazard cannot arise here".
     - Remove "or a merged design choice" from policyowners.tsv's header, QA.md and
       `policyUnitFix`, keeping "a recorded owner decision".
     - Then move the play-docker item out of "Decisions referred" into the Scope decision as a
       Narrowing, with its clause quoted. No code behaviour changes.

2. **About the work.** Other spellings of "started through another unit" are silent, unnamed
   misses.

   The reviewer's probe at e9d142050 found none of these reported:

   - a drop-in copied by `src` (`files/x.service.d/override.conf` with `Wants=sshd.service`);
     `isUnitFile` rejects `.conf`, though QA.md:3263-3265 says the `src` file is read. The path is
     used: play-systemd-user-tweaks.yml:166 and play-claude-yolo.yml:1347 copy drop-ins by `src`;
   - a timer's or path unit's `Unit=sshd.service` / `Unit=firewalld.service`, which starts that
     unit when it fires;
   - `OnFailure=` (and `OnSuccess=`) naming a policy unit, which starts it;
   - `[Install] Also=sshd.service`, which makes enabling the unit enable sshd;
   - `Wants = sshd.service`, with spaces around `=`, which systemd's parser accepts;
   - the `ansible.builtin.sysvinit` module, which starts and enables services.

   None has an instance today. The reviewer's search of every tracked file for these keys on a
   policy unit found only the fixed reconcile unit's `PartOf=` and `WantedBy=docker.service`;
   the `Unit=` lines name the repository's own units, and nothing uses `sysvinit:`.

   QA.md "What it cannot see" (:3347-3350) names a `lineinfile` edit, a drop-in assembled from
   parts, a variable `src` and `WantedBy=` a policy target. It names none of the above. This is
   the same kind as round-3 finding 2: clause 3.1 counts writing the idiom the other ways it is
   spelt as a search technique.

   What would resolve it: either widen the rule, or list each spelling in QA.md's limits under
   the wider-rule-2 referral. Widening is cheap here:

   - read `.conf` sources under a `.d/` directory;
   - add `Unit`, `OnFailure`, `OnSuccess` and `Also` to the keys;
   - trim the key before matching;
   - add `sysvinit` to `unitStateModules`.

3. **About the report.** The fix count counts play-docker as fixed.

   - Report "Fixes" (:310-311) says "10 instances in 9 files (the five of red 3, ...)". Red 3's
     five plays include play-docker. Its findings were cleared by a row in policyowners.tsv, not
     by a change to the play.
   - The instances changed in code are nine: play-vpn, the four green-3 plays, play-lxde-install,
     agent-bus-install, and the two red-5 units.
   - Clause 3.4 requires the record to say which instances were fixed. The resolution is to
     count play-docker apart, as the Narrowing of finding 1.

4. **About the report.** Quotation and clause citations around play-docker.

   - "Decisions referred" (:330-331) quotes section 4 as "Nothing an [Agent] concludes on its own
     creates one [an Exception]." The specification's sentence ends at "creates one."
     - The added "[an Exception]" uses the specification's own bracket style for defined terms,
       so it reads as quoted text.
     - Mark it as an editorial gloss, or quote the preceding sentence instead.
   - The Scope decision item for play-docker (:188-193) quotes no clause for its decision. The
     reviewer's brief requires each decision there to quote the clause text it relies on.

## Independent search

Techniques used, none invoking the rule:

- Every unit-file directive that can start or enable another unit (`Wants`, `Requires`,
  `BindsTo`, `Upholds`, `Requisite`, `PartOf`, `Also`, `Unit`, `OnFailure`, `OnSuccess`,
  `WantedBy`, `RequiredBy`, `UpheldBy`, `Sockets`, `TriggeredBy`, and the spaced `Key = value`
  form) was searched with `git grep` across all tracked files, the completed plans and DBF
  records excluded. Each match was checked for whether it names a unit of policyunits.tsv.
  - Found: the fixed reconcile unit (`PartOf=`/`WantedBy=docker.service`, neither of which
    starts docker), the rule's own tests and fixture, and a quoted unit in an active plan review
    (CLAUDE/Plan/00065-.../reviews/2026-07-29-phase3-design-decision-fable.md:155-156). That
    last one is prose, not a deployed file.
  - The five `Unit=` lines name the repository's own units.
- Every copy/template `src` of a unit file in `playbooks/` and `tasks/` was listed: all are under
  `{{ root_dir }}/`. The drop-ins copied by `src` were listed (two), and their contents hold no
  dependency key.
- The new [Install] section of the reconcile unit and the link-removal task were read against
  systemd's enable semantics (above).
- The rule's reader was probed on the spellings in finding 2.

New: finding 2, the misses with no instance. No in-class instance remains in the tree that the
widened rule misses.

## Summary

| Kind             | Count | Findings |
| ---------------- | ----- | -------- |
| About the work   | 2     | 1, 2     |
| About the report | 2     | 3, 4     |

Red 5 and green 5 reproduce exactly as stated, the Go tests and the docs gate pass, and both
red-5 instances are fixed correctly, including the link migration. Round-3 findings 1 (for its
instances), 2, 4, 5, 6 and 7 are resolved.

The conformance does not yet hold, because of two gaps:

- **play-docker's row (finding 1).** It is backed by a real owner approval (Plan 033 PLAN.md
  :19 and Decisions 1 and 2), but the row cites an analysis marked "awaiting user decision".
  The table's rule, its docs and every finding message now let "a merged design choice"
  recorded by an agent stand in for a human's decision, which section 4 forbids.
- **Unit-file spellings (finding 2).** Several unit-file spellings of a start are neither
  detected nor named as limits.

Verdict: DOES NOT CONFORM
