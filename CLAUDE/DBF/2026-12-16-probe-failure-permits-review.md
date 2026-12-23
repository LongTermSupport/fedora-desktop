# Conformance review: probe-failure-permits (issue #640)

Reviewer: the DBF conformance reviewer, run as a general agent with the plugin's role definition.
Specification: SPEC.md 1.1.0 (the cached copy). Final commit reviewed: `1a41e583f` (merged as
`b786645f8`). Defence commit: `e86757693`.

## Reproduction

Worktrees I made (detached, read-only, since removed): one at `e86757693`, one at `1a41e583f`. I
also used the existing checkout of `dc0634c86`. Entry point: `./scripts/qa-ansible.bash`.

| Run                                                                                      | Result                                                                                                                                                                                  |
| ---------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Red: `e86757693`, entry point on its own tree                                            | exit 1, exactly two findings: `play-unifi-controller.yml:699` and `play-podman.yml:93`, both `probe-failure-permits` with the `CLAUDE/QA.md#probe-failure-permits` pointer. Reproduced. |
| Green: `1a41e583f`, entry point on its own tree                                          | exit 0, "no violation of the 32 checks", `probe-failure-permits` in the printed list; `--help` lists it. Reproduced.                                                                    |
| First widening: `dc0634c86` scanned with the `e86757693` and `dc0634c86` rule (`--root`) | green (rule too narrow for the fact read through `default` and `bool`). The report's account is true.                                                                                   |
| `dc0634c86` tree scanned with the final rule                                             | exit 1, one finding `play-unifi-controller.yml:716`, the `always:` stop. Reproduced.                                                                                                    |
| `go test -count=1 ./ansible/`                                                            | ok.                                                                                                                                                                                     |

Verified: the search file (`f6be715f2`, 13:20) predates the rule (`e86757693`, 13:28). The three
clause quotations I checked (3.1 widening sentence, 3.3 Part B sentence, section 4 "Leaving unbuilt
the next wider" bullet) are verbatim in SPEC.md. The 13-task count (findings 3-9) adds up. The two
fixes are sound on reading: both fail the play on a failed probe, the opt-in is explicit, and the
`always:` stop reads a fact set after the check.

I also tried a second-direction search (every stop/rm/migrate/mask/absent task in `playbooks/` and
`tasks/`, read for a `when:` with an `or`): it found no instance the rule misses in the live tree
(`play-python.yml:167` is the excluded pipx removal). So no live instance is left unfixed.

## Findings, ranked

### 1. The rule is narrower than the class on destructive forms (about the work) — medium, clause 3.1 lower and upper bounds, 3.3 "the proof"

I scanned a scratch checkout (outside the repository) with the final rule: two probes and 18 gated
tasks, each with `when: <probe failure> or <something>`. The rule reported 8. It did not report
these, though each stops, removes or resets live state:

- `podman image rm`, `podman network rm` (the pattern admits only `container|pod|volume` before the verb)
- `pkill`, `killall`-style kills of a process
- `podman-compose down`
- `systemctl mask`
- `virsh destroy` (and any non-podman, non-docker engine such as `lxc`)
- `rm -f <path>` (non-recursive removal of a data file)

The class sentence says "stops, removes or resets live state", with no engine named. The report's
Scope decision table marks "command/shell forms: yes" with a list of the forms in the fixture, so
it shows the listed forms and nothing about the unlisted ones. No search finding is missed (no
live instance), so this is a 3.1 widening owed, not a missed instance; but the report records no
route for it (no Part B sentence, no owner referral). The rule's own comment even says what it
reports "podman or docker" only. Resolve: widen `stopsLiveCommand` to the verbs and engines the
class names, or write down, per omitted form, why the hazard cannot arise (a Part B sentence), or
refer the narrower width under section 4 with the count.

### 2. The failure-test spellings are narrower than "every failure spelling" (about the work, and about the report) — medium, clause 3.1

In the same scratch run, `p.rc == 1 or …` and `(p.rc | default(1)) != 0 or …` were not reported.
Both lets the destructive step run when the probe failed. The pattern covers `!= 0`, `> 0`,
`>= 1` and `| int`, and the tests `is failed`, `.failed`, `is not succeeded`. The report's table row
"lets it run when the probe failed: every failure spelling — yes" is an overclaim. Resolve: add
the spellings (`== <nonzero>`, `| default(n)`, `not in [0]`, `is not 0`) or narrow the claim and
record the next wider rule for it.

### 3. The independent search shares its blind spot with the rule (about the work) — medium, clause 3.1 (independence; "where a later technique shows that two earlier checks shared a blind spot, they were one technique")

Technique 1 is a regex for the failure spellings; technique 2 reads "every hit's task". Technique
2 only reads what technique 1 hit, and technique 1's spelling list is the rule's spelling list. A
`rc == 1` or `default(1)` disjunction is invisible to both, which is what finding 2 shows. No
search started from the destructive side (every stop/rm/migrate task, read for its `when:`),
which is the direction that would have caught findings 1 and 2. The search was also made by the
session that had formed the class, not an independent agent; the report records that and the
pool-guard cause, so that part is disclosed (clause 8 and the report's own gap list). I ran the
destructive-side search myself and it found no live instance, so the result stands; the method
did not meet "would miss different things". Resolve: record a destructive-side technique (I
supply one above) or state that the two shared a blind spot and a third was run.

### 4. The widening's red proof is not a commit of its own, and `dc0634c86` is labelled red but is green (about the work, partly the report) — low, clause 3.3 Part A

`dc0634c86` carries "(red)" in its subject but the tree scans green with its own rule; the report
says so. The rule change that made the real tree fire and the fixture case for `default | bool`
arrive together in `08c4f0e69`, so there is no commit where that fixture is red on its own. The
real-code red is reproducible only by scanning `dc0634c86` with the final rule through `--root`,
which I did. Resolve: acceptable as recorded for a rule defect found while proving; note in the
report that the proof for that part is the `--root` scan, with the command.

### 5. Section 3.1 record: behaviour pinning not stated (about the report) — low, clause 3.1 "what this clause leaves on the record"

The five things include, where the defect was reported as a behaviour, whether a runner-executed
check pins it. The report ties the original defect to the rule's red run only. A play-level
check does not exist and the container cannot run plays; the report should say that in one
sentence rather than leave the item absent.

### 6. Residual notes (about the report) — low

- The "Conformance review: Pending" section needs this verdict recorded.
- The referral of the multi-hop rule is correct (it quotes section 4's bullet; counts fixed 2/2,
  remaining 0). After findings 1 and 2, the same section should carry the widths those findings
  name.
- The podman opt-in `podman_migrate_unknown_state=true` also runs the migrate when containers are
  listed. It is an explicit opt-in, as the rule's message permits; no change asked.

## Checked and fine

Rule blocking and permanent in the one catalogue; stable identifier resolving to
`CLAUDE/QA.md#probe-failure-permits` (section exists); fixture pair kept with an EXPECT marker
test; sweep scope covers `playbooks/` and `tasks/` (the trees plays load), with a parse failure a
finding; no suppression, baseline or narrowing beyond the three recorded exclusions (each checked
against the search table and Part B quotation); both instances fixed and examined individually;
no tool gap worked around.

## Verdict

Not yet conforming: the rule reproduces red and green and both instances are properly fixed, but
the rule is drawn narrower than the class sentence on two axes (findings 1 and 2) with no recorded
route, and the search shares a blind spot with the rule (finding 3). Counts: findings about the
work: 4 (1, 2, 3, 4); about the report: 3 (5, 6, and the overclaim in 2, shared with the work).
No live instance is unfixed.
