# Conformance review, round 8: policy-unit-by-side-effect (issue 641)

Scope, set by the team's coordinator: the diff of `62de9d0e4` (red 9) and the record lines that
describe it in `07214d399` (the report's round-7 entry). Nothing else is judged here.

## Reproduction (section 7)

- **Green at the tip (`07214d399`).** `cd src-go/qa && go test -count=1 ./ansible/`: `ok`.
  `./scripts/qa-ansible.bash`: exit 0. Its summary line lists `policy-unit-by-side-effect` among
  the 33 checks run, so the rule was loaded. The record commit touches only markdown, so
  `62de9d0e4` and the tip run the same code.
- **Red 9 reproduced.** In a detached worktree at `541f710d6`, with `policyunit_test.go`
  overwritten from `62de9d0e4`, `go test -count=1 -run TestPolicyUnitBySideEffect ./ansible/`
  fails only `TestPolicyUnitBySideEffectRecordsEveryLoopItemsDecision`. It got two findings: the
  correct "starts or enables the policy unit sshd", and the false "this file is recorded as
  owning the policy unit firewalld ..., but no systemd or service task of it sets its enabled or
  masked state". The test wants only the first. The test file was put back from `541f710d6`,
  `git status --porcelain --ignored` came back empty, and the worktree was removed with a plain
  `git worktree remove`.

## Round-7 finding resolution

Round 7's single finding is resolved, and the fix is the one round 7 suggested. In `sideEffect`,
the item loop no longer returns at the first non-empty reason. It calls `unitSideEffect` for
every item, so each item's `enabled` or `masked` reaches `decided`. It keeps the first non-empty
reason in `first` and returns that. The new test covers the case round 7 named: a finding item
(`sshd`) before an owned item (`firewalld`) in a file recorded as owning firewalld, expecting
exactly the sshd finding.

## Checks

- **First reason in item order.** The guard is `first == ""`, and the `why` from that same
  iteration is assigned. So `first` takes the first item whose reason is non-empty, and every
  later reason is computed but dropped. An item that yields `""` before a reporting item leaves
  `first` empty, and the reporting item then sets it. With the order of round 7's probe
  reversed (`[firewalld, sshd]`), the result is the same one sshd finding as before red 9. No
  item order now changes the findings.
- **Non-loop task unchanged.** A non-loop task has `literal == false`, so `items` is `[nil]`.
  The single iteration sets `first = why`, which is `""` or the reason, and `first` is returned.
  That is exactly what the old code returned. The package-module branch below the loop is
  untouched. The full package suite and the tree sweep (`qa-ansible.bash`) stay green.
- **The test fails without the change.** Reproduced above, with the exact false finding round 7
  described.
- **QA.md's reworded sentence.** It names `{{ item['key'] }}`, a unit file's `content`, and
  every item's `enabled` or `masked` counting. Round 7's probes already showed the `item['key']`
  form and `content` expansion working at red 8, and red 9 does not touch them. The `content`
  argument is read at `policyunit.go` line 410, next to `src`. The "every item's decision"
  clause is what the new loop does. The sentence now matches the code, where before it said
  less than the code did.
- **The report's round-7 entry.** It records round 7 as DOES NOT CONFORM, with 1 finding about
  the work and 0 about the report, which matches the round-7 file kept in `07214d399`. It
  describes red 9 accurately: every item is judged, the first reason is kept, and the test puts
  a finding item before an owned item in an owning file. It also says the test fails against
  `541f710d6` and passes at red 9, and both were reproduced here. The QA.md rewording it
  describes matches the diff. The entry says "a later item's `enabled` went unrecorded", but
  `masked` was lost the same way. That is a narrower way to say the same thing, not a false
  claim.

## Findings

None about the work. None about the report.

## Outside scope

None raised in this round. Round 7's outside-scope items (nested `with_items`, a renamed
`loop_var`, and `with_dict` / `with_together` not in `loopKeys`) stand as round 7 recorded them,
for the follow-up issue.

## Summary

| Kind             | Count |
| ---------------- | ----- |
| About the work   | 0     |
| About the report | 0     |

Red 9 resolves round 7's finding. The new test is red at `541f710d6` and green at the tip with
the rule loaded. The first reported reason is still the first item's in order, a non-loop task
behaves exactly as before, and the QA.md sentence and the report's round-7 entry match the code.

Verdict: CONFORMS
