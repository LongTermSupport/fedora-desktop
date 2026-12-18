# Conformance review, round 5: policy-unit-by-side-effect (issue 641)

Reviewer: independent conformance review against SPEC.md 1.1.0, sections 3, 4, 7 and 8.
Work: branch fix-641-firewall, base bce409f93, defence first introduced at 6f427f23b. This round
covers 9af6810a3 (red 6) and 6abfbf4e0 (the record and tip; it changes only the two DBF files,
so the code at the tip is 9af6810a3's). Line numbers are at the tip unless stated otherwise.

## Reproduction (section 7)

The tip was checked out in a detached worktree of the reviewer's own, run, and removed with plain
`git worktree remove`.

| Run                                                                   | Expected                                       | Observed                                                                                                                                                                       |
| --------------------------------------------------------------------- | ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `./scripts/qa-ansible.bash` at 6abfbf4e0                              | exit 0, the rule loaded                        | exit 0, "no violation of the 33 checks (... probe-failure-permits, policy-unit-by-side-effect)": the rule is in the pass line, so it ran                                       |
| `go test -count=1 ./ansible/` at 6abfbf4e0                            | pass                                           | `ok`                                                                                                                                                                           |
| `./scripts/qa-docs.bash` at 6abfbf4e0                                 | exit 0                                         | exit 0, 114 files OK                                                                                                                                                           |
| the tip's `policyunit_test.go` against e9d142050's rule (red-6 proof) | fails on every new spelling; passes at the tip | exit 1, seven failing cases: `.d/override.conf` drop-in, timer `Unit=`, `OnFailure=`, `Also=`, spaced `Wants =`, `sysvinit` enabled, and the reworded message on `c.socket.j2` |

The red-6 run was made in a scratch copy (`git archive e9d142050` extracted under the
reviewer's scratch directory, with the tip's test file put over its own), outside every tracked
file, and deleted afterwards. Six of the seven failures are the new spellings. The seventh is the
existing `c.socket.j2` case, whose expected text changed with the message ("enables"). The one
other new case, `files/other.conf` expected silent, passes at e9d142050 too, as it should.
`OnSuccess=` has no case of its own (see "Checks").

The earlier red runs (red 1 at 6f427f23b through red 5 at b4e75dc94) were reproduced in rounds
1 to 4 and those commits have not changed. As in earlier rounds, the originating symptom (a host
with no firewall booting into firewalld) needs a provisioned host and a reboot, so it cannot be
rerun through the entry point.

A throwaway Go test was written only in a second scratch copy of the tip and deleted with it.
It called `policyUnitBySideEffect` on spellings the committed tests do not cover. Its results are
used below.

## Round-4 findings

| #   | Kind   | Resolved?                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| --- | ------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | work   | **Yes, in substance.** policyowners.tsv now cites Plan 033 PLAN.md (owner approval of Approach C, line 19; Decisions 1 and 2), and "merged design choice" is gone from the table header, `policyUnitFix` (policyunit.go:41-44) and QA.md. The report's Scope decision records play-docker as a Narrowing with its clause 3.3 Part B sentence, and the both-ways proof (red 3 fired on it; silent with the row; `clean.yml` reported four times with no row). One wording error remains in the row (finding 2). |
| 2   | work   | **Yes, for the spellings named.** `OnFailure`, `OnSuccess`, `Unit`, `Also` are added to `unitDependencyKeys` (policyunit.go:93). The key is trimmed (:366). A `.conf` under a `.d/` is read by `src` (`isUnitFile`, :383-388). `sysvinit` is in `unitStateModules` (:79). Each has a test except `OnSuccess=`; the reviewer's probe confirms `OnSuccess=` fires. QA.md names ini_file, directory `src`, and socket or D-Bus activation as limits. Other spellings remain silent and unnamed (finding 1).       |
| 3   | report | **Yes.** Fixes: "Fixed in code: 9 instances in 9 files", with play-docker counted apart as a Narrowing.                                                                                                                                                                                                                                                                                                                                                                                                        |
| 4   | report | **Yes.** The bracketed gloss is gone. The Scope decision item quotes clause 3.3 Part B and section 4. Both quotations were checked against SPEC.md (lines 496-497 and 800-801) and are verbatim.                                                                                                                                                                                                                                                                                                               |

## Checks of this round's work

- **Red 6 as a commit of its own (clause 3.3 Part A).** 9af6810a3 widens the rule and changes
  only the table, its docs and tests. It fixes no instance, because the tree has none.
  Its red is the unit tests' fixtures, and the before state reproduces as stated. Accepted
  under clause 3.3 ("on the [Instance] or a [Fixture]").
- **play-docker as a Narrowing (clause 3.3 Part B, section 4).**
  - The sentence can be confirmed. PLAN.md:19 reads "User approved Approach C on 2026-04-21".
    Approach C is "Install, enable, add to `docker` group" (:162), and Decision 1 is dated
    "2026-04-21 (user approved)" (:173).
  - The proof runs both ways, as the clause asks.
  - The row is enumerable in the table that lists every exception the rule makes.
- **The drop-in reader.** `isUnitFile` cuts the path at the first `.d/`. A drop-in whose path
  holds an earlier `.d/` directory (`files/x.d/d.service.d/o.conf`) is therefore not read (probe:
  silent). No tracked path has two `.d/` segments. This goes into finding 1.
- **`Requisite=` and `OnSuccess=`.** Round 4 asked for a test pinning `Requisite=` as silent. It
  is still absent. The probe confirms it is silent at the tip, and `OnSuccess=` fires there. This
  is minor and not counted as a finding, as in round 4. Adding both cases to
  `TestPolicyUnitBySideEffectReadsAUnitFilesDependencies` would close it.
- **Message and docs (clauses 3.6, 8.3, 8.4).** Every finding keeps the stable ID and the
  `CLAUDE/QA.md#policy-unit-by-side-effect` anchor. The fix text now tells an agent with no
  record to refer the row to the owner, which is section 4's route.
- **The record commit's message.** 6abfbf4e0 says red 6's "seven new test expectations fail
  against green 5's rule". In fact six new expectations fail, the seventh new one passes, and
  the seventh failure is a changed expectation. The report's own wording ("fails on e9d142050's
  rule for each new spelling") is accurate. No action is needed; this is noted for accuracy.

## Findings

1. **About the work.** Some spellings of turning a policy unit on through systemd's own files
   are still silent and unnamed (clause 3.1, the same kind as round-4 finding 2).

   The reviewer's probe at the tip reported none of these:

   - **An enable by link.** An `ansible.builtin.file` task with `state: link` whose `dest` is
     `/etc/systemd/system/multi-user.target.wants/sshd.service`. This is exactly what
     `systemctl enable` writes, so it enables sshd at boot. It is neither a unit written another
     way nor a `command`/`shell` task, so none of QA.md's limits (:3343-3356) names it.
   - **Unit suffixes the reader does not know.** A unit file `src` ending in `.slice`,
     `.automount` or `.swap` (or a drop-in under such a unit's `.d/`) with `Wants=sshd.service`.
     `unitFileSuffixes` (policyunit.go:96) lists only `.service`, `.socket`, `.timer`, `.path`,
     `.target` and `.mount`. Yet QA.md:3264-3270 says the file a copy or template `src` names
     is read. The tree has `files/home/.config/systemd/user/agents.slice.j2` and its
     `agents.slice.d/` drop-in. The rule does not read them; neither holds a dependency key
     today. The same unit written by `content` is reported, so the miss is in the `src` path
     only.
   - **A drop-in below an earlier `.d/` directory** (see "Checks").

   None has an instance today. Every tracked `.wants` mention under `playbooks/` and `tasks/`
   is a comment, a `stat`, or the removal at play-lxc-install-config.yml:463. No `file` task
   links into a `.wants/` directory.

   What would resolve it: either widen the rule or name each spelling in QA.md's limits (and the
   report's wider-rule-2 referral). Widening is cheap:

   - a `file` task with `state: link` whose `dest` is under `*.wants/`, `*.requires/` or
     `*.upholds/`, naming a policy unit;
   - add `.slice`, `.automount` and `.swap` to `unitFileSuffixes`;
   - cut a drop-in path at its last `.d/`, not its first.

2. **About the work.** play-docker's row says more than its source shows.

   The row (policyowners.tsv:10) cites "Decision 1 ... and Decision 2 (docker.service and
   docker.socket both enabled), both marked user approved". Decision 1 is marked
   "(user approved)" (PLAN.md:173). Decision 2's date line (:183) reads only "2026-04-21", with
   no such mark.

   The Narrowing still holds. Approach C, which the owner approved (:19), includes "enable"
   (:162), and both docker units map to the one policy unit `docker`. But clause 3.3 Part B asks
   for the sentence to be confirmed, and the table is that sentence's record.

   What would resolve it: drop "both marked user approved", or say "approved with Approach C
   (line 19); Decision 1 marked user approved".

3. **About the report.** The report's Rule section and Scope table still describe the rule as it
   was before red 6 (clause 3.7: the template filled in full and matching the commits).

   - **The Rule section** (lines 59-80) still says each row of policyowners.tsv cites "an owner
     decision or a merged design choice". It quotes the old fix text ending "a row citing an
     owner decision or a merged design choice, never an agent's own judgement". It lists
     `systemd`, `systemd_service`, `service` without `sysvinit`. For unit files it gives only
     `Wants=`, `Requires=`, `BindsTo=`, `Upholds=` and the old message ("which starts the policy
     unit sshd whenever that unit starts"). It also omits drop-ins, the spaced key, `OnFailure=`,
     `OnSuccess=`, `Unit=` and `Also=`.
   - **The Scope decision's part table** (line 169) still reads "started through another unit's
     `Wants=`/`Requires=`/`BindsTo=`/`Upholds=`", with no row or evidence for the red-6
     spellings or `sysvinit`.
   - This is the route round-4 finding 1 removed. The report's own "Conformance review" item 1
     says it is gone, yet the Rule section still prints it.

   What would resolve it: bring the Rule section and the table's row up to 9af6810a3. Cite
   red 6's tests as the evidence for the new parts, and quote the current `policyUnitFix`.

## Independent search

These techniques were used, none of them through the rule:

- **Unit-file settings.** Every unit-file setting that starts or enables another unit (`Wants`,
  `Requires`, `BindsTo`, `Upholds`, `OnFailure`, `OnSuccess`, `Unit`, `Also`, spaced or not) was
  searched with `git grep` across all tracked files except the completed plans and DBF records.
  The matches were filtered for the policy units' names.
  - Found: the rule's own fixture (`flagged.yml:82`), and the quoted unit in an active plan
    review (CLAUDE/Plan/00065-.../reviews/2026-07-29-phase3-design-decision-fable.md:155). That
    second one is prose, not a deployed file, as in round 4.
- **Links into `.wants/`.** `.wants` was searched in `playbooks/`, `tasks/` and `roles/`, and
  every `state: link` task was checked for a systemd target. Nothing links a policy unit.
- **Unit and drop-in files.** Every tracked file with a unit or drop-in suffix outside the
  reader's six was listed: `agents.slice.j2` and three `.d/*.conf` drop-ins. The `.slice` file
  and its drop-in were read; neither holds a dependency key. No tracked path has two `.d/`
  segments.
- **Copy and template sources.** Every copy/template `src` of a unit or `.conf` in `playbooks/`
  and `tasks/` not under `{{ root_dir }}/` was listed. The one hit (play-speech-to-text.yml:924)
  is a user config file, not a unit.
- **Probes.** The tip's reader was probed on the spellings in finding 1, on `OnSuccess=`, on
  `Requisite=`, on a `.slice` written by `content`, on `sysvinit` `state: started`, and on
  `systemd_service` `name: docker.socket`.

New: finding 1, spellings with no instance. No in-class instance remains in the tree that the
rule misses.

## Summary

| Kind             | Count | Findings |
| ---------------- | ----- | -------- |
| About the work   | 2     | 1, 2     |
| About the report | 1     | 3        |

The tip is green through `./scripts/qa-ansible.bash` with the rule loaded. The Go tests and the
docs gate pass. Red 6's proof reproduces: each new spelling fails against e9d142050's rule.
Round-4 findings 3 and 4 are resolved, and 1 and 2 are resolved in substance.

The conformance does not yet hold, for three reasons:

- **Unnamed spellings (finding 1).** Spellings of the same start remain neither detected nor
  named as limits: an enable by a `.wants/` link, a `.slice`/`.automount`/`.swap` unit by `src`,
  and a drop-in below an earlier `.d/`. These are by the standard round 4 applied.
- **The table row (finding 2).** play-docker's row claims an approval mark that Decision 2 does
  not carry.
- **The stale report (finding 3).** The report's Rule section and Scope table still describe the
  pre-red-6 rule, including the "merged design choice" route that was removed.

Each is a small change: a widening or a limits sentence, a wording fix in one row, and a report
update.

Verdict: DOES NOT CONFORM
