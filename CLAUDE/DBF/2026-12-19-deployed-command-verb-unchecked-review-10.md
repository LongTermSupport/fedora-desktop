# Conformance review, tenth: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer. Checked against the method
specification (sections 3, 4, 7 and 8), the toolchain contract and the fallback guide.

- **Work reviewed:** from `828c9eb47` (the defence) to `e2fb32930`, the final work commit. The
  report was read at `0861195d6`, which adds only the report revision.
- **Work since the ninth review:**
  - `13991ec28` red, `828fb240f` green: a looped assert is read per item (N30);
  - `0c26133a6` red, `e312bc665` green: a templated argument is read through the task's and the
    run's variables (N31);
  - `eff8d5b1b` red, `59f5d4935` green: a fileglob is matched as Python's glob matches it, and
    the `0283362a2` record is removed (N32);
  - `9c24408cb` red, `e2fb32930` green: calls over the loops the gate reads are judged again
    (N29, by fix-forward).
- **Earlier reviews:** `-review.md` to `-review-9.md`. As directed, a form recorded with a
  `# LEFT-OUT:` fixture and referred to the owner is judged as a recorded route.
- **This is the last review.** The team coordinator has ruled that no further round follows, so
  every finding is listed and classed. A non-conforming verdict goes to the owner.

## Verdict

**Does not conform.**

- N29 to N33 are resolved. Every new red and green reproduces, and the entry point is green at
  `e2fb32930` with the rule loaded.
- Three new WORK findings, and one REPORT finding:
  - **N34 (WORK, false report):** a call that names `{{ item }}` inside a loop with its own
    `loop_var` is judged with that loop's items, not the outer `item`. A checked call is
    reported under the wrong verb.
  - **N35 (WORK, unrecorded forms and a wrong statement):** `e312bc665` and `templateLoop` make
    some statically readable verbs into values, and the record calls them "known only when the
    play runs". The forms are a conditional or string-literal template, a list element that is a
    run variable, and a YAML list item that templates a run variable. These are unchecked calls
    the rule reported before and does not report now.
  - **N36 (WORK, false report, low):** a fileglob class Python reads, but Go's regexp does not
    (a reversed range), is a finding on any call, include or check over it. That includes a call
    of a command the repository does not install.
  - **N37 (REPORT):** one stale sentence, and the report's statement of the clause 3.2 gap
    repeats N35's wrong statement.
- No finding has an instance in today's tree. The entry point is green at `e2fb32930`, and at
  `0283362a2` and `bcacfa0f2`, and nothing outside `tests/`, `src-go/` and `CLAUDE/` changed
  between `bcacfa0f2` and `e2fb32930`. Before `e312bc665` the forms in N35 were reported, so the
  tree holds no unchecked call of them.

## Reproduction (section 7)

All runs were in my own detached worktree, `/workspace/untracked/worktrees/rev709j`, switched
with `git checkout --detach` and `git switch --detach`. It was clean when I removed it. The only
state needed beyond the commit was the Go module cache. `GOFLAGS=-p=4`, `GOMAXPROCS=4`.

| Commit      | Run                                            | Result                                                                                                                                                                                                                      |
| ----------- | ---------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `13991ec28` | `go test -count=1 ./ansible/` (in `src-go/qa`) | **FAIL**, exit 1: `tasks/clean.yml` got [274 287], want []. These are `tool tidy-a` and `tool tidy-c`, each checked by a looped assert                                                                                      |
| `828fb240f` | the package; `bash scripts/qa-ansible.bash`    | `ok`; exit 0, "no violation of the 38 checks"                                                                                                                                                                               |
| `0c26133a6` | the package                                    | **FAIL**, exit 1: `tasks/clean.yml` got [302 309 318], want \[\]: `tool {{fixture_trim_verb}}`, `tool {{fixture_trim_item}}`, and the new record `tool {{fixture_unset_verb}}`                                              |
| `e312bc665` | the package; the entry point                   | `ok`; exit 0, 38 checks                                                                                                                                                                                                     |
| `eff8d5b1b` | the package                                    | **FAIL**, exit 1: `tasks/clean.yml` got [319 324] (`.dot-glob-tool --scan`, `bang-glob-tool --scan`, false reports), want []; `tasks/flagged.yml` is missing 264 (`neg-glob-tool --report`, an install `path.Match` missed) |
| `59f5d4935` | the package; the entry point                   | `ok`; exit 0, 38 checks                                                                                                                                                                                                     |
| `9c24408cb` | the package                                    | **FAIL**, exit 1: the fixture tree's `play-loop-calls.yml` got [], want [10 15 21 27]; `tasks/loop-included.yml` got [], want [6]                                                                                           |
| `e2fb32930` | the package; the entry point                   | `ok`; exit 0, "no violation of the 38 checks", with `deployed-command-verb-unchecked` named in the pass line. The harness requires 27 `# LEFT-OUT:` records, and the tree has 27 (16 + 9 + 1 + 1)                           |

**Probes.** I built a scratch git tree, ran the rule over it with `qa-ansible.bash --root`, and
removed the tree afterwards. The probe tree's `play-installs.yml` copies every `p*-tool` and
`q*-tool` into `/usr/local/bin` in a loop. Its `play-glob.yml` installs `"../files/gbin/*"` into
`bin` and `"../files/gbin/[!b]*"` into `sbin`. Every call is in a separate play, so a call meets
a copy another run installed. A check means a `--help` read and an assert naming the play.

| Probe | The form                                                                                                                                  | `0283362a2`                     | `e2fb32930`                                     |
| ----- | ----------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------- | ----------------------------------------------- |
| pa    | looped assert `item in pa_help.stdout` over `[scan, reap]`; call over the same loop                                                       | reported: false (N30)           | nothing                                         |
| pb    | the same, test `"'{{ item }}' in pb_help.stdout"`                                                                                         | reported: false (N30)           | nothing                                         |
| pc    | call `"{{ item }}"` in a file an `include_tasks` loops into over `[scan]`; unchecked                                                      | nothing (N29)                   | reported (`scan`)                               |
| pd    | `pd-tool {{ item }}`, `with_fileglob: "../files/conf/*.conf"`; unchecked                                                                  | nothing (N29)                   | reported (`files/conf/x.conf`)                  |
| pe    | `loop: "{{ ['scan'] }}"`; unchecked                                                                                                       | nothing (N29)                   | reported                                        |
| pf    | `"{{ item.value }}"` over `{{ {'a': 'scan'} \| dict2items }}`; unchecked                                                                  | nothing (N29)                   | reported                                        |
| pk    | `loop: "{{ pk_verbs }}"`, play var `"{{ ['scan'] }}"`; unchecked                                                                          | nothing (N29)                   | reported                                        |
| ph    | `"{{ ph_verb }}"`, task vars `ph_verb: scan`; `'scan'` checked                                                                            | reported: false (N31)           | nothing                                         |
| pj    | the same, `pj_verb: "{{ item }}"`, `loop: [scan]`                                                                                         | reported: false (N31)           | nothing                                         |
| pm    | `"{{ item }}"`, `loop: [scan]`; unchecked                                                                                                 | reported (control)              | reported (control)                              |
| qd    | looped assert over `[scan, reap]`; call over `[scan, purge]`                                                                              | reported (`scan`)               | reported (`purge`): correct                     |
| G1    | `/usr/local/bin/.dotg-tool scan` (a dotfile in `gbin`)                                                                                    | reported: false (N32)           | nothing                                         |
| G3    | `/usr/local/sbin/bang-tool scan`                                                                                                          | reported: false (N32)           | nothing                                         |
| G4    | `/usr/local/sbin/a-tool scan` (the negation keeps it)                                                                                     | not run                         | reported (control)                              |
| qg    | include over `[scan]`, then an inner include over `[a]` with `loop_var: qg_inner`; inner call `"{{ item }}"`; `'scan'` checked            | nothing                         | **reported `qg-tool a`: false**                 |
| qh    | include over `[scan]`; the call has its own `loop: [a]`, `loop_var: qh_x`, argv `[qh-tool, "{{ item }}", "{{ qh_x }}"]`; `'scan'` checked | **reported `qh-tool a`: false** | **reported `qh-tool a`: false**                 |
| qc    | as qg, unchecked                                                                                                                          | nothing                         | reported, as `qc-tool a` (the run calls `scan`) |
| qa    | `argv: [qa-tool, "{{ 'apply' if qa_go \| bool else 'check' }}"]`; unchecked                                                               | reported                        | **nothing**                                     |
| qb    | `argv: [qb-tool, "{{ 'scan' }}"]`; unchecked                                                                                              | reported                        | **nothing**                                     |
| qe    | `argv: [qe-tool, "{{ qe_verb \| default('scan') }}"]`; unchecked                                                                          | reported                        | nothing (a filter, recorded)                    |
| ql    | `loop: "{{ [ql_verb] }}"`, play var `ql_verb: scan`; unchecked                                                                            | nothing                         | **nothing**                                     |
| qn    | `loop: ["{{ qn_verb }}"]`, play var `qn_verb: scan`; unchecked                                                                            | reported                        | **nothing**                                     |
| qf    | `/usr/bin/printf {{ item }}`, `with_fileglob: "../files/conf/[z-a]*"` (printf is no installed command)                                    | nothing                         | **finding: false**                              |

For qf: Python 3.13's `fnmatch.translate("[z-a]*")` gives `(?s:(?!).*)\Z`, so Ansible's fileglob
matches nothing and raises no error. The rule says "the fileglob pattern "[z-a]\*" cannot be read:
error parsing regexp: invalid character class range".

## The ninth review's findings

1. **N29, loops the gate can read left unjudged on a false gap reason: resolved.**
   - `9c24408cb` is a red of its own: five calls over a fileglob, a Jinja list literal, a play
     variable holding one, `dict2items`, and an `include_tasks` loop are not reported. At
     `e2fb32930` they are reported (probes pc, pd, pe, pf, pk).
   - `CLAUDE/QA.md` now says "a YAML list variable" where `listLoop` reads only YAML, and it
     names the new loop forms.
   - The clause 3.2 gap is narrowed to items "known only when the play runs". N35 shows that
     this is still wider than its reason for some forms.
2. **N30, a looped assert: resolved.** Probes pa and pb are clean, and qd still reports the
   unchecked item. The red at `13991ec28` reproduces.
3. **N31, a verb through a scalar variable: resolved.** Probes ph and pj are clean, and the red
   at `0c26133a6` reproduces. The resolution brought a narrowing with it (N35).
4. **N32, the fileglob matcher: resolved.**
   - The wrong record is removed.
   - Fileglob parts are matched as Python's glob matches them: no dotfile unless the part starts
     with a dot, and `[!...]` is negation. `TestGlobDirMatchesAsPythonsGlob` covers this.
   - The red at `eff8d5b1b` shows both directions: the two false reports, and the missed
     `neg-glob-tool` install. Probes G1 and G3 are clean, and G4 is reported.
   - N36 is a residual difference.
5. **N33, the Scope decision rows and the round account: resolved.**
   - The task row now lists N26's six forms and the loop forms read.
   - The deploys row names N27's command-task installs and the fileglob matching.
   - The round account covers `0283362a2` and the final round.
   - The record count is twenty-seven, and Permanence and Proof name `e2fb32930`.
   - The eighth-review entry qualifies N28.

## New findings, by severity

### N34. `{{ item }}` inside a loop with its own `loop_var` is read as that loop's item: a false report (WORK; clause 3.1 upper bound)

- **What happens.**
  - In probe qh, the call has its own `loop: [a]` with `loop_control: {loop_var: qh_x}`. It
    names both `{{ item }}`, the item of the include that brings its file in (`[scan]`), and
    `{{ qh_x }}`.
  - Ansible runs `qh-tool scan a`. `'scan'` is checked, so the call carries no hazard.
  - The rule reports `qh-tool a`.
  - Probe qg is the same false report through `includeLoop`: the nearest include that loops has
    `loop_var: qg_inner`, and the call's `{{ item }}` belongs to the outer include.
  - Probe qc, unchecked, is a true report that names the wrong verb (`a`, where the run calls
    `scan`).
- **Why.**
  - `asItem` rewrites the loop's `loop_var` as `item`, but leaves a `{{ item }}` that is already
    there unchanged.
  - `argumentWords` and `substituted` then put the `loop_var` loop's items into that `{{ item }}`.
    `includeLoop` takes only the nearest include that loops, so an outer include's `item` is
    never read.
- **When it began.**
  - The own-loop form (qh) is in place at `0283362a2`, from `1367b4770`, and no earlier review
    found it.
  - The include form (qg) arrives with `e2fb32930`.
- **The record.** `QA.md` says an argument naming the loop item is read once per item of "the
  nearest `include_tasks` that brings its file in". It says nothing of an `item` that belongs to
  another loop.
- **Clause 3.1:** "One report on code that does not carry the [Hazard] is enough; there is no
  tolerated rate."
- **Effect in the tree: none** (the entry point is green).
- **What would resolve it:** red first. When the loop's `loop_var` is not `item`, leave
  `{{ item }}` to the next loop out (an enclosing include's), or treat it as a value.

### N35. Statically readable verbs made values and recorded as known only at run time (WORK; clauses 3.1, 3.2, section 4)

- **What changed.**

  - `e312bc665` added this to `commandCallOf`: a word whose part before `=` still contains
    `{{` is a value. Before that commit, such a word was judged as its literal template.
  - Probes qa (a conditional, `'apply' if ... else 'check'`), qb (`{{ 'scan' }}`) and qn (a YAML
    list item `"{{ qn_verb }}"` with the play setting `qn_verb: scan`) are reported at
    `0283362a2` and give nothing at `e2fb32930`.
  - In qn the argument is resolved before the item is put in (`resolvedArgs` runs before
    `argumentWords`). The item's own template is never read through the run's variables.
  - `templateLoop` makes any element of a list literal that is no string literal a run-time
    item. So probe ql (`"{{ [ql_verb] }}"`, with the play setting `ql_verb: scan`) is not judged.
    That item is a variable the run sets.
  - Each of these is an unchecked call of an installed command with a verb, which is the hazard.

- **How it is recorded.**

  - The `QA.md` bullets say an argument still a template, or an item "known only when the play
    runs", "exists only when the play runs". Their examples are "a variable no scanned file or
    importer sets, a registered fact, a filter" and "an element of a list or dict literal that is
    no string literal".
  - The report's task row and its ninth-review entry give the same reason, as a clause 3.2 gap.
  - The only fixture is the unset-variable record (`tasks/clean.yml`, `fixture_unset_verb`).

- **Why the reason is false for these forms.**

  - The values are static.
  - The rule already reads a conditional's alternatives in a list template (`jinjaAlternatives`,
    `templateListElements`).
  - It already resolves a bare variable through the run's variables (`resolve`, `taskVars`), and
    string literals inside list templates (`jinjaArgvs`).
  - For qe (`default('scan')`), a run-time value is defensible: an extra var can set `qe_verb`.
    The record names filters, so I do not count qe.

- **The clauses.**

  - Clause 3.2: a gap is a case where "a bespoke [Detector] is not practical". That is not so for
    forms the detector reads elsewhere.
  - Section 4: what remains is a rule left "narrower than an independent search under clause 3.1
    showed it should be". The forms were found by this review's search, the practitioner states
    no false-report difficulty, and they are not referred.
  - This has the same shape as N29, and it came in during the round that resolved N29.

- **Effect in the tree: none.** qa, qb and qn were reported at `0283362a2`, and the entry point
  was green there with the same tree. ql was reported at `bcacfa0f2`, which was also green.

- **What would resolve it:** red first, and read each of these through what the rule already
  parses:

  - a scalar template's conditional alternatives and string literals;
  - a list element that names a variable, through the run's variables;
  - a loop item's own template, resolved after it is put in.

  Otherwise, record each form with its own `# LEFT-OUT:` fixture, refer it under section 4's last
  bullet (referral 4, issue #716), and correct `QA.md`, the package doc and the report so that
  the clause 3.2 gap covers only values that exist only at run time.

### N36. A fileglob class Python reads but Go's regexp rejects is a finding on any looped task (WORK; clause 3.1 upper bound; low)

- **What happens.**
  - `globDir` compiles `globPattern`'s output with Go's `regexp`.
  - Python's `fnmatch` drops a reversed range such as `[z-a]` and matches nothing. Go rejects
    the range.
  - `loopGlobError` (new in `e2fb32930`) runs this for every `command`, `shell`, `raw`,
    `include_tasks`, `assert` and `fail` task with a fileglob loop, whether or not the task
    calls an installed command.
  - So probe qf, a `printf` over `"../files/conf/[z-a]*"`, is a finding. The same pattern on an
    install was a silent non-match under `path.Match` at `0283362a2`, and is a finding now.
- **Why it matters.** The pattern is unusual. The task carries no hazard, and clause 3.1 sets no
  tolerated rate. The fixed matcher is still not Python's for every pattern Python accepts.
- **Effect in the tree: none.** The tree's only fileglob loops are over `helpers/vmtest/*.py`.
- **What would resolve it:** red first. Translate a class as `fnmatch` does (drop an empty
  range, and match nothing for an empty class). Or limit `loopGlobError` to tasks whose call or
  check the rule goes on to judge.

### N37. A stale sentence, and the clause 3.2 gap stated too widely (REPORT; section 7, template)

- The Proof section still says "The conformance reviewer reproduced every red and green run up
  to `bcacfa0f2` (its reviews, below)". The ninth review reproduced `5da714cc5` and
  `1367b4770`, and ran the entry point at `50642848b` and `0283362a2`.
- The task row ("an item or argument known only at run time is a value, a clause 3.2 gap") and
  the ninth-review entry ("the gap stays only for items known only at run time") restate the
  reason that N35 shows is false for some forms. If the work stays as it is, the report should
  say which forms are read statically and which are left, as N35 asks.

## What passed in this round

- **Clause 3.3 Part A.**
  - Each of the four reds is a commit of its own before its green, and each fails for the reason
    its message states.
  - The N29 fix-forward red shows the narrowing that `1367b4770` made.
  - The N32 red shows both directions of the matcher's difference.
- **Clause 3.5.**
  - The entry point is green at `e2fb32930` with the rule loaded (the pass line), and at each
    green.
  - The harness minimum follows the record count (27). One record went with `0283362a2`'s
    removal, and one came with `0c26133a6`.
- **Clauses 3.6 and 8.4.** `QA.md` gives the correct construction for the looped assert
  (`that: item in help.stdout`) and the templated verb. The identifier and its resolution are
  unchanged.
- **Section 4.** Referral 4 and issue #716 are unchanged and still hold every form recorded in
  rounds 12 and 13. The quoted section 4 bullet is verbatim.
- **Clause 3.4.** The sweep and count are unchanged: 23 instances, all fixed. The real tree did
  not change in this round, and the entry point is green at `e2fb32930`.
- **Check reading.** A looped assert clears only the items it tests. In probe qd, `purge` is
  still reported.
