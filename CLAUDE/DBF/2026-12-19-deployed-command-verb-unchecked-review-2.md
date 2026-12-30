# Conformance review, second: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer, against the method specification 1.1.0
(sections 3, 4, 7 and 8), the toolchain contract and the fallback guide. The work reviewed runs
from `828c9eb47` (the defence) to `78fe1b851` (the new final work commit). The report is read
at `0cce3dc92`, the first review at
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review.md`.

## Verdict

**Conforms, with the departures the report records, once one work finding and three record
findings are dealt with.** All nine findings of the first review are resolved, by a work commit
or by the report. Findings 3 and 4 of that review are stated as departures, not claimed as
conformance, which is what section 7 asks for. I found one new gap in the work. The rule still
does not see some install forms (`unarchive` into a bin directory, `with_list`, a loop over a
variable the same file sets, a directory copy whose `src` is relative). Neither the report nor
`QA.md` records them. One of these forms is in the tree today (three `unarchive` tasks in
`play-python.yml`), although no call of those commands uses a verb.

## Reproduction (section 7)

I ran everything in detached worktrees of my own under `untracked/worktrees/`, all removed since.
No ignored state was needed beyond the Go module cache.

- **New red `62126e755`** (the loop and directory installs), single-rule harness: FAIL,
  `tasks/flagged.yml` got 16 findings and wanted 20. Lines 160, 164, 169 and 174 are missing,
  exactly as the commit says. **`d6c7c5caf`**: PASS.

- **New red `0c2205e7e`** (the two false reports): FAIL. the fixture tree's `play-installs.yml:258`
  (`sibling-tool --new-verb`, installed by an imported task file) and `tasks/clean.yml:119`
  (`tool --sideways`, help read through a variable) are reported where no finding is wanted.
  **`69d798aa4`**: PASS.

- **Green at `78fe1b851`, through the entry point** (`bash scripts/qa-ansible.bash`): exit 0,
  "no violation of the 38 checks", with `deployed-command-verb-unchecked` in the pass line.
  `--help` lists it (line 40). The harness passes at the same commit, so the rule loaded and
  fires.

- **The final rule over the earlier trees**: I built `qa-ansible` at `78fe1b851` and ran it
  with `--root` over two older trees:

  - over `828c9eb47^` (before any fix) it gives the same 12 findings as the first review;
  - over `ba0f9dadc` it gives 10.

  So the new exclusions in `69d798aa4` (the help read through a variable, the install in an
  imported task file) cleared no real instance.

- **Probe of install forms** (a scratch repository, the `78fe1b851` binary, each command
  installed in one play and called as `<cmd> scan` in another):

  - reported, as expected: a single-file `copy` (control) and a `get_url` into
    `/usr/local/bin`;
  - **not reported**: an `unarchive` into `/usr/local/bin` with an `include:` list, a `copy`
    looped over `{{ var_tools }}` where `var_tools` is a play var of the same file, a
    `with_list` loop, and a directory copy with a relative `src: files/bin/`.

## The first review's findings

1. **Rule wider than the class: resolved (report and `78fe1b851`).**
   - The class is redrawn to any verb or flag of another run's copy. The hazard for old verbs
     is stated in the report and in `QA.md`: "a copy from a release that renamed or dropped
     it", which is the newer-copy direction.
   - The bounds are the practitioner's, and the report quotes section 4 for it.
   - All 12 matches now fall inside the redrawn class, and the count no longer mixes classes.
   - The catalogue line and the package doc match the new class.
2. **Loop and directory installs unseen: resolved for the shapes named.**
   - `62126e755` is the red and `d6c7c5caf` the green (both reproduced).
   - A loop over a host variable is recorded as miss 7 and referred.
   - Further unseen install forms are new finding N1 below. Miss 7's bullet is N3.
3. **Independent search after the rule: resolved as a recorded departure.** The report's
   "Departure from clause 3.1, not conformance" paragraph claims no conformance for the
   ordering and quotes section 7.
4. **Fixes before their defence: resolved as a recorded departure.**
   - The Fixes section gives the order as it happened.
   - The report counts 4 calls fixed before their rule, not the 3 I named: it adds
     `team remove --team`. That is more complete, and the run over `ba0f9dadc`, which reports
     10, confirms it.
   - "The original defect" restates the early fix as a departure.
5. **Known false reports: resolved (`0c2205e7e` red, `69d798aa4` green, both reproduced).**
   - The fix for the imported install keeps the tag rule, and has a unit test both ways.
   - The report says why the tolerate-then-assert `copy-look` fixes stay.
   - Issue #714 is still open on GitHub. It is fixed on this branch, and should be closed when
     the branch merges.
6. **No retained fixtures, no narrowing sentences: largely resolved (`a04f8a92a`, `78fe1b851`).**
   - Two `# LEFT-OUT:` records exist (the sub-verb and the `when:` install), and the harness
     counts them.
   - `QA.md` now has "What it leaves out, and why", with the same-run sentence.
   - Some narrowings named in `QA.md` still have no fixture. That is new finding N2.
7. **Wider class not recorded: resolved.**
   - Issue #715 is open, names the class and lists the callers and their calls (13 calls).
   - The referral quotes the bullets that fit ("Deciding that a [Class] will not be defended at
     all ...", "Accepting a known [Instance] as unfixed ..."). Fixed 0, remaining 13.
8. **Runner check: resolved.** "The original defect" says no runner check pins the rc 64
   behaviour, and why: it needs a VM-lab scenario with an older release installed. Clause 3.1
   asks for exactly that answer.
9. **Smaller record errors: resolved.**
   - Proof lists every red/green pair.
   - The report says "will merge".
   - The Part B sentences are labelled as the report's own words.

## New findings, by severity

### N1. More install forms are unseen, and nothing records them (WORK and REPORT; clause 3.1, section 4)

- **The gap.** The class names a command "this repository deploys". The rule reads only some
  install modules and loop shapes. My probe shows four forms produce no install:
  - `ansible.builtin.unarchive` into a bin directory (the tree does this at
    `playbooks/imports/play-python.yml:219, 264, 307`, for shellcheck, golangci-lint and
    gitleaks at pinned versions);
  - `with_list`;
  - `loop: "{{ var }}"` over a variable the same file sets, though the rule resolves that
    file's variables for calls;
  - a directory `copy` whose `src` is relative rather than `{{ root_dir }}/...`.
- **Why it matters.** The rule already treats a `get_url` of a third-party binary into a bin
  directory as a deployed command. A pinned binary unpacked by `unarchive` is the same case.
  Today those three commands are called only with `--version`, which the rule leaves out, so
  no instance is missed. A later `gitleaks detect ...` task in another play would be.
- **The record.** The report's table row "this repository deploys" lists only miss 7 (a loop
  over a host variable). `QA.md`'s left-out list names "a dest built from a loop over a
  variable", but nothing about `unarchive`, `with_list` or a relative directory `src`.
- **The rule.** A rule narrower than the named class, without a widening or a recorded route,
  is a finding against clause 3.1.
- **To resolve.** Widen: read `unarchive`'s `include:` basenames into a bin `dest`, treat
  `with_list` like `with_items`, expand a loop over a same-file list variable, and accept a
  relative `files/...` directory `src`. Each is small. For any form not widened, list it as an
  in-class miss with its route and bullet, add it to `QA.md`'s left-out list, and keep a
  `# LEFT-OUT:` fixture for it.

### N2. Some narrowings `QA.md` names have no retained fixture (WORK; clause 3.3 Part B)

- **What `QA.md` leaves out without a fixture:**
  - miss 7, a loop over a host variable;
  - an install `--skip-tags` skips;
  - tags an `import_playbook` or an importer's importer gives, which are not read.
- **What Part B asks.** "the before state is a [Fixture] of the wider pattern the [Rule] does
  not catch, retained as the record of what was left out".
- **What exists.** Only the sub-verb and the `when:` install have `# LEFT-OUT:` records.
- **To resolve.** Add a `# LEFT-OUT:` fixture for each. A loop over an undefined variable
  stands in for the host-var case, and an `import_playbook` with tags covers the last. Raise the
  harness's minimum count to match.

### N3. Two left-out shapes are misrouted or missing in the report (REPORT; section 4, clause 3.2)

- **Miss 7 has the wrong ground.** It is referred under "Leaving a [Rule] narrower ... where the
  reason is that the wider check is harder to build without [False positives]". The reason
  given is different: the names live only in `host_vars`, which the gate does not read. That is
  a detector gap (clause 3.2), and the Toolchain gaps section already lists it. Route it there,
  or say why the false-positive bullet fits.
- **One narrowing is missing from the report.** `QA.md` says the tags an `import_playbook` or an
  importer's importer gives are not read, a shape where "the hazard can arise". The report's
  in-class misses and its referral do not include it, though miss 5 covers `--skip-tags`. Add it
  to miss 5 (or as its own miss) with its route.

### N4. Wording in the report (REPORT)

- "Misses 4 and 5 and the sub-verb shape are kept as fixtures": miss 4 is the sub-verb shape,
  so there are two records, not three.
- The table row's "a loop over a host variable is not read (miss 7)" understates `QA.md`'s
  wider "a loop over a variable". The probe shows a loop over a same-file variable is not read
  either (see N1).

## What passed in this round

- Both new reds are separate commits and reproduce. Each green follows its red.
- The green at `78fe1b851` ran through the project's entry point, with the rule loaded, listed
  and named in the pass line. The rule is blocking.
- The final rule still finds all 12 instances on the tree before any fix. The new exclusions
  cost no detection on real code.
- Every specification quotation added in the revision is verbatim in the 1.1.0 copy:
  - section 4's bounds bullet;
  - the two referral bullets;
  - section 7's "Partial [Conformance]" sentence.
- The report claims nothing the commits do not show, apart from the items in N3 and N4.
