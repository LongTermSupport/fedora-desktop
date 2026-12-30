# Conformance review, ninth: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer. Checked against the method
specification (sections 3, 4, 7 and 8), the toolchain contract and the fallback guide.

- **Work reviewed:** from `828c9eb47` (the defence) to `0283362a2`. The coordinator named
  `0283362a2` the final work commit after this round began. The report was read at `0f8cbe01d`,
  which does not yet mention `0283362a2`.
- **Work since the eighth review:**
  - `5da714cc5` red, `1367b4770` green: a call's verb taken from its loop item is judged once
    per item (N28);
  - `50642848b`: N26's six call forms and N27's two install forms kept as `# LEFT-OUT:` records
    and added to referral 4 and issue #716;
  - `0283362a2`: a record of the fileglob matcher's difference from Python's glob (records only).
- **Earlier reviews:** `-review.md` to `-review-8.md`. As directed, a form recorded with a
  `# LEFT-OUT:` fixture and referred to the owner is judged as a recorded route: I check the
  record and the referral, not whether the form should have been widened instead.

## Verdict

**Does not yet conform.**

- N25, N26 and N27 are resolved. N28 is resolved for the form the review named (a literal
  assert of each verb), but a looped check of the same calls is still a false report (N30).
- The new red and green reproduce, and the entry point is green at `50642848b` and at
  `0283362a2` with the rule loaded.
- New findings:
  - **N29 (WORK):** `1367b4770` stopped judging calls whose loop the gate can read (an
    `include_tasks` loop, a fileglob loop, a Jinja list literal, `dict2items` over a literal).
    It recorded them as one clause 3.2 gap, on a reason that is false for these forms. These
    are unrecorded in-class forms, and the record is a wrong statement.
  - **N30 (WORK):** a call checked by a looped assert is reported. This is a false report.
  - **N31 (WORK):** a verb given through a scalar variable is judged as the literal template,
    so a call that is checked is still reported. This is a false report.
  - **N32 (WORK):** the matcher difference that `0283362a2` records gives a false report, not
    the "lenient miss" its record describes. The fixture does not show the behaviour it claims.
    This is a false report, and the record is a wrong statement.
  - **N33 (REPORT):** two Scope decision rows were not updated for N26 and N27, and the report
    does not yet cover `0283362a2`.
- No finding has an instance in today's tree: the entry point is green at `0283362a2`, and it
  was green at `bcacfa0f2`, before the narrowing in N29.

## Reproduction (section 7)

All runs were in my own detached worktree, `/workspace/untracked/worktrees/rev709i`, switched
with `git switch --detach`. It was clean when I removed it. The only state needed beyond the
commit was the Go module cache.

| Commit      | Run                                                                     | Result                                                                                                                                                                                                                                                                                        |
| ----------- | ----------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `5da714cc5` | `go test -count=1 -run DeployedCommandVerb ./ansible/` (in `src-go/qa`) | **FAIL**, exit 1. In `tasks/clean.yml`, got [243 249 260], want \[\]: the two checked looped calls are reported with the verbs `{{item}}` and `{{fixture_sweep.verb}}`, and the unread-loop record is reported. `TestDeployedCommandVerbUncheckedNamesALoopItemsVerb` got the verb `{{item}}` |
| `1367b4770` | the whole `./ansible/` package                                          | `ok`, exit 0                                                                                                                                                                                                                                                                                  |
| `50642848b` | the whole package; `bash scripts/qa-ansible.bash`                       | `ok`; exit 0, "no violation of the 38 checks", the rule named in the pass line; `--help` lists it on line 40; 26 `# LEFT-OUT:` records (15 + 9 + 1 + 1)                                                                                                                                       |
| `0283362a2` | the whole package; `bash scripts/qa-ansible.bash`                       | `ok`; exit 0, "no violation of the 38 checks", the rule in the pass line; 27 records, which the harness requires                                                                                                                                                                              |

**Probe for this round.** I built a scratch git tree, ran the rule over it with
`qa-ansible.bash --root`, and removed the tree afterwards. The probe tree's `play-installs.yml`
copies `pa-tool` to `pm-tool` into `/usr/local/bin` in a loop. The probe tree's
`play-calls.yml`, a separate play, calls them. Its `play-glob.yml` installs by `with_fileglob`,
and its `play-glob-calls.yml` calls what that installs.

| Probe | The form                                                                                                                                                                  | `bcacfa0f2`              | `50642848b` / `0283362a2`           |
| ----- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------ | ----------------------------------- |
| pa    | help read; `assert: {that: item in pa_help.stdout, fail_msg: <names the play>}` with `loop: [scan, reap]`; the call is `argv: [pa-tool, "{{ item }}"]` over the same loop | reported (`{{item}}`)    | **reported (`scan`): false report** |
| pb    | the same, but the test is `"'{{ item }}' in pb_help.stdout"`                                                                                                              | reported                 | **reported: false report**          |
| pc    | `argv: [pc-tool, "{{ item }}"]` in a file reached by `include_tasks` with `loop: [scan]`; unchecked                                                                       | reported                 | **nothing**                         |
| pd    | `command: pd-tool {{ item }}`, `with_fileglob: ../files/*.conf` (one tracked file matches); unchecked                                                                     | reported                 | **nothing**                         |
| pe    | `loop: "{{ ['scan'] }}"`; unchecked                                                                                                                                       | reported                 | **nothing**                         |
| pf    | `"{{ item.value }}"`, `loop: "{{ {'a': 'scan'} \| dict2items }}"`; unchecked                                                                                              | reported                 | **nothing**                         |
| pk    | `loop: "{{ pk_verbs }}"`, with play `vars: {pk_verbs: "{{ ['scan'] }}"}`; unchecked                                                                                       | reported                 | **nothing**                         |
| ph    | `argv: [ph-tool, "{{ ph_verb }}"]` with task `vars: {ph_verb: scan}`; help read and `'scan'` asserted, naming the play                                                    | reported (`{{ph_verb}}`) | **reported: false report**          |
| pj    | the same, with `pj_verb: "{{ item }}"` and `loop: [scan]`                                                                                                                 | reported                 | **reported: false report**          |
| pi    | `argv: [pi-tool, scan, "{{ item }}"]` over three items; unchecked                                                                                                         | reported once            | reported once (control)             |
| pm    | `argv: [pm-tool, "{{ item }}"]`, `loop: [scan]`; unchecked                                                                                                                | reported (`{{item}}`)    | reported (`scan`) (control)         |
| G1    | `/usr/local/bin/.dotg-tool scan`; the dotfile is in the fileglob directory of `"../files/gbin/*"`                                                                         | not run                  | **reported: false report**          |
| G2    | `/usr/local/bin/nothing-tool scan`, which nothing installs                                                                                                                | not run                  | nothing (control)                   |
| G3    | `/usr/local/sbin/bang-tool scan`; `bang-tool` is in the directory of `"../files/gbin/[!b]*"`                                                                              | not run                  | **reported: false report**          |

## The eighth review's findings

1. **N25, referral 4's reason fits only half its forms: resolved.**
   - Referral 4 now splits its forms into two groups. The first is the forms with a stated
     false-report difficulty, under the quoted bullet:
     - wrappers, and `sudo`/`env` with options;
     - `go build -o` and `install -m`, by each program's argument grammar;
     - `bash -c` and a `pipe` lookup (a second level of shell reading);
     - `handlers:` (when a handler runs).
   - The second group is the forms left "by the coordinator's direction alone", with the plain
     statement that "the bullet above does not cover them".
   - The quoted bullet is verbatim in the specification (section 4, last bullet).
   - The record no longer implies that the bullet covers the second group. That group rests on
     no section 4 bullet: it is an owner decision asked for outright, which section 4's "The
     default position is that none of these are permitted at all" leaves to the owner. Since the
     forms are referred and not excluded by the practitioner, this conforms as a recorded route.
2. **N26, four call forms neither seen nor recorded: resolved by record.**
   - `50642848b` adds six records in `tasks/clean.yml`: backquotes, `bash -c`, a loop of command
     lines, `args: {cmd: ...}`, `expect` and a `pipe` lookup.
   - It also adds a `CLAUDE/QA.md` bullet giving the correct construction (clause 8.4), the
     package doc, and referral 4.
   - The issue #716 comment lists all six (items 05 to 09).
3. **N27, an install by a command task: resolved by record.**
   - Two installs in the fixture tree's `play-installs.yml` (`go build -o`, `install -m`), and
     two `# LEFT-OUT:` calls of them.
   - A `QA.md` bullet with the reason and the construction to use ("Install a command with
     `copy`, `template` or that import instead"), referral 4, and issue #716 item 10.
4. **N28, a looped verb reported though checked: resolved for the form named.**
   - At `1367b4770` a call over a literal list is judged once per item: `tool sweep-a` and
     `tool sweep-b`, each cleared by its assert. A finding names the item's verb (probe pm).
   - The red at `5da714cc5` reproduces.
   - A check written with the same loop is still not read (N30).

## New findings, by severity

### N29. The green commit narrowed the rule for loops the gate can read, and recorded them as a toolchain gap on a false reason (WORK; clauses 3.1, 3.2, section 4)

- **What changed.** Before `1367b4770`, a call whose argument names the loop item was judged
  with the literal template as its verb. That gave a true report when the call was unchecked,
  and the N28 false report when it was checked. Since `1367b4770`, when `listLoop` does not read
  the loop, the argument is a value and the call is not judged at all. Probes pc, pd, pe, pf and
  pk were reported at `bcacfa0f2` and give nothing now. Each is an unchecked call of an
  installed command with a verb: the hazard is present.
- **How it is recorded.** There is one `# LEFT-OUT:` record (`tasks/clean.yml`, "a verb from a
  loop whose items the gate cannot read", over a variable no file sets). The `QA.md` bullet
  gives as examples "a variable no run's variables hold, a registered fact, a fileglob loop".
  The bullet and the package doc both give the reason "the items, and so the verbs, exist only
  when the play runs". The report lists it among "the clause 3.2 gaps".
- **Why the reason is false for these forms.** The gate can read their items:
  - **A fileglob loop (pd).** The install side reads the same loop (`globItems`). The call side
    turns it off on purpose (`taskCalls`: `if _, glob := loopGlob(t); glob { items.loop = taskLoop{} }`).
  - **A Jinja list literal (pe), or a play variable holding one (pk).** The rule already parses
    these for an argv (`jinjaArgvs`, `listVariableWords`: "a template that opens with a list
    literal").
  - **`dict2items` over a literal dict (pf), and an `include_tasks` loop over a literal list
    (pc).** Both are static in the file.
- **A wrong statement in `QA.md`.** It says the call side reads "a list variable of the run's".
  Elsewhere `QA.md` defines a list variable as "a YAML list, or a template that opens with a list
  literal", but `listLoop` reads only the YAML form (probe pk).
- **The clauses.**
  - Clause 3.2: a gap is a case where "a bespoke [Detector] is not practical". For forms the
    detector reads elsewhere, that is not the case.
  - Section 4: these are forms left "narrower than an independent search under clause 3.1
    showed it should be". Their reason is either false-report difficulty, which the
    practitioner has not stated, or "none occurs in the tree". Either way the decision belongs
    to the owner, and they are not referred.
  - The gap label also takes them out of referral 4 and issue #716.
- **Effect in the tree: none.** The entry point was green at `bcacfa0f2`, so no call of this
  shape was reported in the tree before the narrowing.
- **To resolve:** either judge these loops on the call side as the install side does (red
  first), or record each readable form as its own `# LEFT-OUT:` fixture and refer it (referral 4
  and issue #716), with a true reason. In either case, keep the clause 3.2 gap only for items
  that exist only at run time (a registered fact, a variable no scanned file sets), and correct
  the `QA.md` bullet, the package doc and the report's list of gaps to match.

### N30. A call checked by a looped assert is a false report (WORK; clause 3.1 upper bound)

- **What happens.** Probes pa and pb read `--help` into a register. Each then asserts each verb
  with `loop: [scan, reap]` (`that: item in pa_help.stdout`, or `"'{{ item }}' in ..."`) and
  names the play. The call runs the same loop. Each installed verb is checked, but the call is
  reported (`pa-tool scan`). `uncheckedVerbs` matches the verb against the assert's text
  (`containsWord`), and an assert's loop is never substituted.
- **Why it matters.** This is the natural way to check verbs that come from a loop, the form
  N28 was about. Clause 3.1: "One report on code that does not carry the [Hazard] is enough;
  there is no tolerated rate."
- **The record.** The report says N28 was "fixed, each readable item judged as its own call",
  and makes no mention of looped checks.
- **Effect in the tree: none** (the entry point is green).
- **To resolve:** red first, read an assert's or fail's loop (the same `listLoop` and
  `itemSubstituted`) so that each item counts as a verb it checks. Otherwise record the form
  under the upper bound and refer it.

### N31. A verb given through a scalar variable is judged as its template, a false report (WORK; clause 3.1 upper bound)

- **What happens.** In probe ph, `argv: [ph-tool, "{{ ph_verb }}"]` with task
  `vars: {ph_verb: scan}`, after a help read and an assert of `'scan'` naming the play, is
  reported as `ph-tool {{ph_verb}}`. Probe pj, where the variable takes the loop item, behaves
  the same way.
- **Why.** `commandCallOf` takes argument words as written. Only the command word and whole
  list variables are resolved through the run's variables, and the task's own `vars` are not
  among those. So the verb `{{ph_verb}}` can never be cleared by an assert of `scan`.
- **When it began.** It is present at `bcacfa0f2` and was not found by earlier reviews. It is
  an in-class false report all the same.
- **The record.** `QA.md` says a call's command and list variables are read through the run's
  variables. It says nothing of a scalar verb, and there is no record of one.
- **Effect in the tree: none** (the entry point is green).
- **To resolve:** red first, resolve a templated argument through the task's `vars`, its
  blocks' and play's, and the run's variables, as `checkTextResolved` does for the check. A
  template still unresolved after that is a value (as N28's resolution takes a loop item it
  cannot read), or else a record.

### N32. The fileglob matcher's difference gives a false report, not the "lenient miss" its record states (WORK; clause 3.1 upper bound, clause 3.3)

- **What `0283362a2` says** (`QA.md`, and the fixture tree's `play-installs.yml`):
  - "a dotfile in the directory counts as installed though Ansible skips it, and a call of it
    after the loop is cleared";
  - "A rare miss in the lenient direction".
- **What the rule does across runs.** In probe G1, a play installs `"../files/gbin/*"` and a
  separate play calls `/usr/local/bin/.dotg-tool scan`. The call is reported as installed by
  the probe tree's `play-glob.yml`. Ansible never installs the dotfile, so the call is of a
  command nothing deploys. That is not the class's hazard (an older installed copy), and the
  rule reports no uninstalled command (control G2). Probe G3 is the same false report from the
  negation: Go's `path.Match` reads `[!b]*` as "starts with `!` or `b`" and matches
  `bang-tool`, which Python's glob excludes.
- **The difference cuts both ways.** A file Python's glob matches and `path.Match` does not
  (`[!b]*` against `a-tool`) is an install the rule misses: that is a lenient miss. A file
  `path.Match` matches and Python does not (a dotfile, `bang-tool`) is a false report in any
  other run. The record names only the first direction, and gives it the second's examples.
- **The fixture does not show what it says.** Its call is in the same play, after the loop:
  - If the dotfile is matched, the rule clears the call as a same-run install.
  - If it is not matched, nothing installs the command, and the rule reports nothing either.
  - So the record gives no finding whichever way the matcher behaves, and no change to the
    matcher could turn it red. The words "though it would fail" describe a "not found" failure,
    which is outside the class.
- **Effect in the tree: none.** The tree's only fileglob loops are in
  `playbooks/imports/optional/common/play-vm-test-lab.yml`, over `helpers/vmtest/*.py`.
- **To resolve:** red first, match fileglob patterns as Python's glob does: skip names starting
  with a dot unless the pattern's part starts with one, and read `[!...]` as negation. Otherwise
  record the false-report direction as such, with a fixture that a fix would change: a dotfile
  installed by one play and called with a verb in another. Then correct the `QA.md` sentence and
  the fixture comment.

### N33. The report's Scope decision rows and round 13 account are incomplete (REPORT; section 7, template)

- The row "an Ansible task that runs a command" lists only N23's forms (`bcacfa0f2`) as not
  read. N26's six forms (`50642848b`) are missing.
- The row "this repository deploys" does not name N27's command-task installs.
- It also does not name the loop forms the call side now leaves out (N29). If they stay
  unread, they belong in the task row.
- The report does not mention `0283362a2`. The records paragraph says twenty-six records (now
  twenty-seven), and Permanence and Proof name `50642848b` as the final work commit. The
  coordinator has said the report will be revised, so this is listed only so that the revision
  covers it.
- The eighth-review section says N28 is "fixed", which N30 qualifies.

## What passed in this round

- `5da714cc5` is a red commit of its own before its green. Both reproduce, and the green through
  `scripts/qa-ansible.bash` has the rule loaded (pass line, `--help`, fixture lines).
- `1367b4770` adds no false report. Its only narrowing is N29.
- `50642848b` and `0283362a2` change no detection. The harness minimum follows the record count
  (26, then 27), and the count of `# LEFT-OUT:` markers matches it.
- Referral 4 states the counts ("Fixed 0, remaining 0 known"), what stopped the fixing, and
  what to try for every form. Issue #716 holds every form recorded in rounds 12 and 13.
- The quoted section 4 bullet is verbatim.
- Sweep and count: unchanged at 23 instances, all fixed. The entry point is green at
  `0283362a2`, and no new instance was found in the tree.
