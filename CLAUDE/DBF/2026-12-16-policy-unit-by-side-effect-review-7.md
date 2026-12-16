# Conformance review, round 7: policy-unit-by-side-effect (issue 641)

Scope, set by the team's coordinator: the diff of `541f710d6` (red 8) and the record lines that
describe it in `6be1c66d3`. Round 6's finding 2 is scoped out to issue #672 and not re-raised.

## Reproduction (section 7)

- **Green at the tip (`6be1c66d3`).** `cd src-go/qa && go test -count=1 ./ansible/`: `ok`.
  `./scripts/qa-ansible.bash`: exit 0, and its summary line lists `policy-unit-by-side-effect`
  among the 33 checks run, so the rule was loaded. The record commit touches only markdown, so
  `541f710d6` and the tip run the same code.
- **Red 8 reproduced.** In a detached worktree at `7ebd0bd1f`, with `policyunit_test.go`
  overwritten from `541f710d6`, `go test -run TestPolicyUnitBySideEffect ./ansible/` fails
  `TestPolicyUnitBySideEffectExpandsALiteralLoopForUnits` on exactly four expectations: the
  unit task by `{{ item }}` (sshd), the unit task by `{{ item.unit }}` (firewalld), the enable
  link (sshd), the unit `src` (`Wants=sshd.service`). Each got `[]`. The three negative cases
  pass both before and after, as negatives should. The test file was put back from `7ebd0bd1f`,
  the worktree checked clean, and removed without `--force`.

## Round-6 finding 1 resolution

Resolved. Unit tasks, enable links and unit-file `src` are now judged once for each item of a
literal loop list. `sideEffect` sends all three through `loopItems`, and `argsWithItem` /
`nodeWithItem` copy the task's argument mappings with `withItem` applied to every scalar,
sequence items included. The code took the first of round 6's two suggested resolutions, with a
test for each spelling. QA.md's general sentence now names the four places the item is read.
The report's referral of the other spellings is round 6's finding 2, out of scope.

## Checks of red 8

Each check was run as a probe test against `policyUnitFindings` at the tip, in the reviewer's
own worktree. The probe was deleted afterwards.

- Mapping items: `{{ item.key }}` and `{{ item['key'] }}` both resolve. Fine.
- Arguments under `args:` as well as under the module key: expanded. `with_items` as well as
  `loop`: expanded. A handler's loop: expanded and reported. `{{ item }}.service`: resolves.
- Item text in `content`: expanded too. A copy whose `content` reads `Wants={{ item }}` over
  `[sshd.service]` is reported. QA.md does not list this, but it says less than the code does,
  not more.
- A variable loop (`loop: '{{ units }}'`): `loopItems` returns not-literal, and the code falls
  back to one nil item, which is the unexpanded text. That is red 7's behaviour, so there is no
  regression. A `{{ item }}` name is still no unit.
- Non-loop tasks: `loopItems` gives `[nil]`, and `argsWithItem(args, nil)` returns `args`
  unchanged, so the path is identical to red 7's. The full package suite and the tree sweep
  stay green.
- An owned unit in a loop: `enabled: true` over `[chronyd, firewalld]` with firewalld owned
  gives no findings, so `decided` is recorded for each item. `state: started` over
  `[firewalld]` while owned gives no findings, so owned units stay silent.
- A unit `src` item that names a missing unit file is reported as "could not be read". That is
  consistent with the non-loop rule for an unreadable unit `src`.
- **The order of loop items changes the findings.** See finding 1.
- Tests: the four positive cases fail without the change (reproduced above). The three negative
  cases would pass without it. They guard against over-expansion: a variable loop, `stopped`,
  and an item file with no dependency key. No test covers a loop in a file that owns a unit.

## Findings

1. **About the work.** One loop task can report the owning file for not deciding a unit's boot
   state when that task does decide it. This is a false positive (clause 3.1, upper bound: "One
   report on code that does not carry the [Hazard] is enough; there is no tolerated rate.").

   `sideEffect` returns as soon as one item yields a finding. The items after it never reach
   `unitTask`, so their units are never recorded in `decided`. Probe, in a file recorded as
   owning firewalld:

   ```yaml
   - ansible.builtin.systemd:
       name: '{{ item }}'
       enabled: true
     loop: [sshd, firewalld]
   ```

   This gives two findings. The first, "starts or enables the policy unit sshd", is correct. The
   second, "this file is recorded as owning the policy unit firewalld ..., but no systemd or
   service task of it sets its enabled or masked state", is false: this very task sets it. With
   the list reversed (`[firewalld, sshd]`), only the correct finding appears.

   The task is red either way. But the second message tells the reader something untrue, and
   the result depends on item order. Red 8 introduced this: before it, a unit task judged only
   one name, so there was nothing after the return to miss. Nothing in the tree is affected today
   (`qa-ansible.bash` exits 0), and no test covers a loop in an owning file.

   What would resolve it: in the loop of `sideEffect`, keep the first reason but still call
   `unitSideEffect` for every item, so `decided` records each one. Add a test in an owning file
   with the finding item before the owned item, expecting exactly one finding.

2. **About the report:** none. The Rule section's new sentence matches what the code does. The
   Proof line for red 8 is reproduced as written: four failing expectations at `7ebd0bd1f`, and a
   pass and exit 0 at `541f710d6`. The Conformance review entry for round 6 matches the round-6
   file (2 about the work, 0 about the report, DOES NOT CONFORM) and states the coordinator's
   scoping. QA.md's loop sentence and its #672 limit line are accurate. As noted above, the loop
   sentence leaves out `content` and the `item['key']` form, which the code also reads.

## Outside scope

For the follow-up issue. Each is a limit of the shared `loopItems` / `withItem` helpers in
`managedblock.go`, not of red 8:

- `with_items` flattens one level of nesting in Ansible, so `with_items: [[sshd]]` runs once
  with `item` = `sshd`. `loopItems` passes the nested sequence through as one item, `withItem`
  leaves the reference unresolved, and the task is silent. This also affects package names.
- `loop_control: {loop_var: svc}` with `name: '{{ svc }}'` is silent. QA.md's wording ("reads
  the loop item (`{{ item }}` ...)") arguably covers this, but no limit line names a renamed
  loop variable.
- `with_dict` and `with_together` are not in `loopKeys`. A task that loops by them falls back
  to the unexpanded text and no "variable loop" limit applies to it, so it is a silent spelling.
  The reviewer did not search the tree for one.

## Summary

| Kind             | Count | Findings |
| ---------------- | ----- | -------- |
| About the work   | 1     | 1        |
| About the report | 0     |          |

Red 8 resolves round 6's finding 1. It reproduces red at `7ebd0bd1f` and green at the tip with
the rule loaded, and it changes no non-loop behaviour. One defect remains in the change itself:
the early return in the item loop leaves later items' units out of `decided`. That produces a
false "owning file decides nothing" finding whenever the owned unit comes after a reported item
in the same task.

Verdict: DOES NOT CONFORM
