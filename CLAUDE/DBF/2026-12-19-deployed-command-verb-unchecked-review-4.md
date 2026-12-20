# Conformance review, fourth: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer. Checked against the method
specification 1.1.0 (sections 3, 4, 7 and 8), the toolchain contract and the fallback guide.

- **Work reviewed:** from `828c9eb47` (the defence) to `8e67a6bf8`. The report was read at
  `fa7768fa7`, which changes records only.
- **Work since the third review:**
  - `0eb9f3622`, the copy-look asserts and their Python test;
  - nine red/green pairs, from `c163acfed`/`407288e9b` to `4ec9c0391`/`8e67a6bf8`.
- **Earlier reviews:** `-review.md`, `-review-2.md` and `-review-3.md` (findings N5 to N8 are
  checked here).

## Verdict

**Conforms, with the departures the report records, once the findings below are dealt with.**

- N5 to N8 are resolved. One sentence of N5's resolution overstates what is left (N11).
- The required reds and the green reproduce. Run over the tree before the fix, the widened
  rule reports exactly 9 calls.
- Three new install or argv forms are still unread (N9, N10, N11). They do not leave an
  unchecked call that can fail today:
  - **N9:** the one call in the tree with this form is already checked by hand.
  - **N10:** the one call in the tree with this form passes a flag that is as old as its verb.
    Fixing it would add one line to the assert in `tasks/podman-store-old-range.yml`.
  - **N11:** there is no instance in the tree.
- Two record findings (N12, N13).

## Reproduction (section 7)

I ran these in detached worktrees of my own under `untracked/worktrees/` (`rev709d-<sha>`).
The only state needed beyond the commit was the Go module cache.

- **Red at `5656dedfa`.**

  - Harness: FAIL, exit 1.
    `TestDeployedCommandVerbUncheckedProvesItselfAgainstTheFixtureTree` got
    `[134 147 179 197 223 237 253]` and wanted `... 192 ...`. Line 192 is the untagged call
    after an install tagged `alpha`, the new expected finding.
  - Entry point: exit 0, "no violation of the 38 checks". The red belongs to the fixture.

- **Red at `da1a929ba`.**

  - Harness: FAIL, exit 1. Two tests fail:
    - `...FindsARelativeDirectoryBesideItsImporter` got `[]`;
    - `...ReportsAnUnplacedCopiedDirectory` got `[]` for each of `nowhere/`,
      `{{ tools_dir }}/` and `{{ root_dir }}/files/nowhere/`.
  - Entry point: exit 0. This red is unit tests, not a fixture line, as the commit says.

- **Green at `8e67a6bf8`.**

  - Harness: PASS, exit 0, all 10 tests.
  - `bash scripts/qa-ansible.bash`: exit 0, "no violation of the 38 checks", with
    `deployed-command-verb-unchecked` named in the pass line.
  - `--help` lists it (line 40).
  - The harness passing at the same commit shows the rule is loaded and fires.

- **The 9 untagged calls on the tree before their fix.** I ran `qa-ansible.bash --root` over
  the tree at `5656dedfa` (which is `914af1246^`), once with the rule from `914af1246` and once
  with the rule from `8e67a6bf8`. Both runs: exit 1, **9 findings**, all
  `deployed-command-verb-unchecked`:

  - `play-claude-yolo.yml`:1249 and :1258 (`ccy-sessions failover`);
  - `play-claude-yolo.yml`:1360 (`ccy-sessions boot-units`, the **disable** task);
  - `play-claude-yolo.yml`:1534 and :1541 (`ccy-teams seats`);
  - `tasks/podman-store-old-range.yml`:81, 88, 104 and 115 (`container-images old-range`).

  The `boot-units enable` task at :1345 is **not** among them (N9). `914af1246` over its own
  tree: exit 0.

- **Python test** (`test_play_lightning_look_assert`) at `8e67a6bf8`: 8 tests, OK. I did not
  reproduce its red against the assert before `0eb9f3622`; that rests on the commit message.

- **Probe.** A scratch git tree under my session's scratch directory, run with
  `qa-ansible.bash --root` from `8e67a6bf8`. Each command is installed in one play and called
  with a verb in another.

  | Probe command   | Shape                                                                                                                                              | Result                 |
  | --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------- |
  | `control-tool`  | control                                                                                                                                            | reported               |
  | `varfile-tool`  | a loop over a `vars_files` list (N5's probe)                                                                                                       | **reported**           |
  | `relplay-tool`  | a relative directory beside the importing play (N6's probe)                                                                                        | **reported**           |
  | `nested-tool`   | a loop over a list the play sets, in `tasks/inner.yml`, which `tasks/middle.yml` imports, which the play imports                                   | **not reported** (N11) |
  | `concat-tool`   | argv `{{ ['/usr/local/' ~ 'bin/concat-tool', 'scan'] }}`                                                                                           | **not reported** (N9)  |
  | `yes-tool scan` | argv `{{ ['yes-tool', 'scan'] + yes_flag }}`, `yes_flag` set in the file as `{{ ['--yes'] if ... else [] }}`, a `--help` assert naming only `scan` | **not reported** (N10) |

## The third review's findings

1. **N5, lists in other scanned files: resolved, with one overstatement.**
   - `07fbe6a0a`/`78176f5ad` read `vars_files` and `vars/`/`group_vars` lists, and
     `4ec9c0391`/`8e67a6bf8` read lists the importers set (`readVerbFiles`, `importerLists`).
   - The probe's `varfile-tool` is now reported.
   - `QA.md` now says "none of the installing file's variables holds", which matches the code.
   - The report says what stays unread is "only a `host_vars` list" (miss 7, Rounds 5 and 6).
     That is not quite so: `importerLists` reads direct importers only. See N11.
2. **N6, a relative directory not placed: resolved.**
   - `sourceDir` also searches each importer's directory and its `files/`.
   - A directory that still cannot be placed is a finding (`directoryCopyNames`), proven by the
     two tests of `da1a929ba`.
   - The probe's `relplay-tool` is reported.
   - "found as Ansible finds it" is replaced in `QA.md` and the package doc.
3. **N7, the unreadable-argv record: resolved.**
   - `clean.yml:187` is the record (`split(' ')`).
   - The harness requires at least 7 records, and the tree has 7.
   - `QA.md` drops "or a task file imported through a variable" and states that case as
     erring towards a finding.
   - The clause 3.2 routing of this form is too broad, though. See N9.
4. **N8, record errors: resolved.**
   - Referral 2 no longer mentions miss 7.
   - Proof says `b720f8742` has no red of its own, and why.
   - Permanence names `8e67a6bf8`.

## New findings, by severity

### N9. A command path built with `~` gives no call, and the report counts the one such call among the rule's 9 (WORK and REPORT; clauses 3.1, 3.2 and 3.3 Part B)

- **What the code does.** In a Jinja list argv, `jinjaChunk.element` makes any element of more
  than one token a `jinjaValue`. When the first element is such a value, `callOf` returns no
  call.
- **The call in the tree.** `play-claude-yolo.yml`, "Install The ccy Boot Units" (:1345 at
  `5656dedfa`, :1370 now). Its argv is
  `{{ ['/home/' ~ user_login ~ '/.local/bin/ccy-sessions', 'boot-units', 'enable'] + ... }}`,
  so the rule never sees it. The probe's `concat-tool` confirms the form is unread.
- **Why it is not a clause 3.2 gap.** The report routes "an argv the rule cannot read" as a
  clause 3.2 gap because "its value exists only when the play runs". That holds for
  `split(' ')`, but not here: the file name is a string literal at the end of the
  concatenation, readable statically.
- **What it is instead.** An in-class narrowing with no route and no record: a finding against
  clause 3.1.
- **Effect in the tree.** None today. `914af1246` placed the `ccy-sessions --help` assert, which
  names `boot-units`, `--ssh-passphrase-file` and `--compact-floor-tokens`, before this call. So
  the call is checked, but by hand, not because the rule asked for it. Removing that assert
  would pass qa-ansible as long as the disable call kept some check. I found no other
  `~`-built command word in a `command`/`shell` task.
- **What the report gets wrong.** Sweep and count and Fixes name "boot-units enable|disable"
  among the "9 further instances" the widening reported. The rule reported 9 calls, and the
  enable call is not one of them. The commit message of `914af1246` lists 10 calls
  (failover ×2, boot-units ×2, seats units ×2, old-range ×4) under "nine".
- **To resolve:**
  - widen, with a fixture red first: read a concatenation whose last part is a string literal
    holding a path as that path's file name; or
  - record it as a `# LEFT-OUT:` form with its route, and narrow the clause 3.2 wording to
    templates with no static command name;
  - and correct the count prose: 9 found by the rule, plus `boot-units enable` fixed alongside
    them, unseen by the rule.

### N10. A flag held in a list variable is a value, so it is never judged; one call in the tree passes one (WORK; clauses 3.1 and 3.3 Part B)

- **What the code does.** In a Jinja list argv, a name after the first element is a
  `jinjaValue`, even when the file sets it as a template of list literals holding flags.

- **The calls in the tree.** In `tasks/podman-store-old-range.yml`, `old-range reown` and
  `old-range remove` (:130, :141 at `8e67a6bf8`) append `podman_store_old_range_yes`, which is
  `{{ ['--yes'] if ... else [] }}`. The assert added in `914af1246` checks
  `reown --plan` and `remove --plan`, not `--yes`. The probe's `yes-tool` confirms the form
  passes.

- **Is it in the class?** Yes. Under the redrawn class every flag is in scope. `QA.md`'s left-out
  list does not name this form; "any other element is a value" describes it, but gives no
  reason the hazard cannot arise there.

- **Does it fail a host today?** No. `--yes` came in the same commit as `reown` and `remove`
  (`7564f9f96`), so no installable copy has the verb without the flag.

- **Would it change a call?** Yes, one line: `--yes` added to that assert.

- **To resolve**, either:

  - widen, with a fixture red first: resolve a list-variable element through the file's
    variables and judge the quoted flags of each list it can be; or
  - record it as a `# LEFT-OUT:` form, with its section 4 route.

  Either way, add `--yes` to the assert.

### N11. A list two imports away is unread, silently, and is not a `host_vars` list (WORK and REPORT; clauses 3.1 and 3.2)

- **What the code does.** `importerLists` reads only the direct importers of a file.

- **The probe.** A play sets `nested_tools` and imports `tasks/middle.yml`, which imports
  `tasks/inner.yml`, which loops `/usr/local/bin/{{ item }}` over `nested_tools`. Ansible sees
  that list. The rule installs nothing, and the verb call is not reported.

- **Why it is not a clause 3.2 gap.** The list is in a scanned file, so the report's "only a
  `host_vars` list" stays unread is not accurate. This case can be read.

- **Silent where the directory case is not.** An unresolved loop dest falls through to a key
  `bin/{{item}}` that no call matches. Since `2ae214be5`, a directory that cannot be placed is a
  finding, but a loop list that cannot be resolved still installs nothing in silence.

- **In the tree.** No instance. The only variable loops into a command directory are
  `play-rclone.yml`'s `host_vars` helpers.

- **To resolve:**

  - widen: follow importers transitively, as `installedByEveryImporter` would also need to if
    it matters;
  - or record the form;
  - and correct "only a `host_vars` list" in the report and the package doc.

  Making an unresolved loop into a command directory a finding, as for directories, would also
  report the rclone helpers. That would need its record, so it is the practitioner's choice, not
  a requirement.

### N12. `914af1246` holds both the widening and the fix of the 9 calls (REPORT; clause 3.3 Part A)

- **What the clause requires.** "Where the [Defence] and the fix share a commit, the red run can
  only be reconstructed by hand-reverting lines".
- **What happened.** The red on real code for the 9 does not survive as a commit. The commit
  of its own is the fixture red `5656dedfa`.
- **How it reproduces.** No hand revert is needed: the parent commit is exactly the unfixed
  tree, and the rule from `914af1246` run with `--root` over it reports 9.
- **What the report says.** It records the fixture-first order, but not that no commit carries
  the widened rule over the unfixed tree.
- **To resolve.** Record it as a departure in Proof or Fixes, like the earlier ones, with the
  reproduction command.

### N13. Smaller record errors (REPORT)

- **The Scope decision table.** The row "installed by another run" lists the tag selections
  judged (own, block-inherited and import tags, `never`, `always`) but not `untagged`, which
  `914af1246` added.
- **`0eb9f3622` left the entry point red.** Its commit message says qa-ansible reported both
  copy-look calls there. Proof lists it only as the assert change. Say that the tree was red at
  `0eb9f3622` and that `c163acfed`/`407288e9b` is the rule's fix for that false report. The
  "Rounds 5 and 6" bullet nearly says so.

## What passed in this round

- Every red named in Proof since the third review is a separate commit before its green. I
  reproduced `5656dedfa` and `da1a929ba` red, and `8e67a6bf8` green through the entry point.
- The 9 untagged calls each now sit after a `--help` read and an assert naming the installing
  play. The reads and asserts are untagged, like the calls, and carry no `when:`, so no
  selection runs a call without its check.
- The `--tags untagged` semantics in `gatePasses` and `callSelections` match Ansible:
  - an untagged task runs only under `untagged`;
  - `always` covers every selection;
  - `never` needs an explicit selection.
- The seven `# LEFT-OUT:` records are present and the harness minimum holds them.
- The report claims nothing the commits do not show, apart from N9 (the count prose), N11 and
  N12.
