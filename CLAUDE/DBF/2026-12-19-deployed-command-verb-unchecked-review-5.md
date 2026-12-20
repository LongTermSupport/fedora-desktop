# Conformance review, fifth: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer. Checked against the method
specification (sections 3, 4, 7 and 8), the toolchain contract and the fallback guide.

- **Work reviewed:** from `828c9eb47` (the defence) to `e8ad78983`, which the coordinator named as
  the final work commit after this review began. The report was read at `ef7b44114`, which
  changes records only.
- **Work since the fourth review:**
  - red/green pairs `e75d2c9a1`/`d2f52a6a9`, `38dd58db5`/`363d29ccd`, `7cb5caed0`/`3ded4033b`,
    `b1b484483`/`c8815384c`, `801766c08`/`d5e0fa1c5`, `c3c55c293`/`addc40e15` and
    `e3f945d9c`/`d76c3bc58`;
  - `44290fb7b` (docs);
  - `e8ad78983` (standing reviewer round 3: the old-range assert names each flag with its verb,
    a `QA.md` sentence, and the finding text names the import depth).
- **Earlier reviews:** `-review.md` to `-review-4.md` (findings N9 to N13 are checked here).

## Verdict

**Conforms, with the departures the report records, once N14 and N15 are dealt with.**

- N9 to N13 are resolved.
- The required reds and greens reproduce, including the green at `e8ad78983`.
- There are two new WORK findings. Both are detector misses inside the class, and neither is
  routed:
  - **N14:** a bare-flag assert counts as a check. It may change two lines in today's tree; I
    could not settle that from here.
  - **N15:** `d5e0fa1c5` turned a loud finding into a silent miss for directory sources that can
    be read statically. It changes no call in today's tree.
- There are two REPORT findings (N16, N17). They change nothing in the tree, and recording them
  would satisfy the specification.

## Reproduction (section 7)

I ran these in detached worktrees of my own under `/workspace/untracked/worktrees/rev709e-<sha>`,
all removed afterwards. The only state needed beyond the commit was the Go module cache.

- **Red at `38dd58db5`.**

  - Harness: FAIL, exit 1. `...ProvesItselfAgainstTheFixtureTree`, `tasks/flagged.yml`, wants
    lines `... 250 255` (the list-variable flag calls). Neither line was reported.
  - Entry point: exit 0, "no violation of the 38 checks". The red belongs to the fixture.

- **Red at `e3f945d9c`.**

  - Harness: FAIL, exit 1. `tasks/upchain-caller.yml` got `[8]` and wants `[]`: the false
    report this pair closes. `...NamesTheInstallingPlay` fails on the same finding.
  - Entry point: exit 0.

- **Green at `d76c3bc58`.**

  - Harness: PASS, exit 0, all 16 tests.
  - `bash scripts/qa-ansible.bash`: exit 0, "no violation of the 38 checks", with the rule named
    in the pass line.
  - `--help` lists it (line 40).

- **Green at `e8ad78983`.**

  - Harness: `ok`, exit 0.
  - Entry point: exit 0, "no violation of the 38 checks", with the rule named in the pass line.

- **The widening of `363d29ccd` over the tree before its fix.** I ran `qa-ansible.bash --root`
  with the rule from `363d29ccd` over the tree at `38dd58db5`:

  - exit 1, 2 findings, both this rule;
  - `tasks/podman-store-old-range.yml`:129 and :140, `container-images old-range`, "has
    `--yes`";
  - see N16.

- **Probe for N15.** A scratch git tree under my session's scratch directory, holding three
  directory copies into `/usr/local/bin/`, each called with a verb by another play:

  | Probe command       | How the directory is named                                            | Rule at `38dd58db5`           | Rule at `d76c3bc58` |
  | ------------------- | --------------------------------------------------------------------- | ----------------------------- | ------------------- |
  | `control-tool`      | `{{ root_dir }}/files/ctltools/`                                      | reported                      | reported            |
  | `importer-var-tool` | `{{ tool_src }}/`, with `tool_src` set in the importing play's `vars` | finding: "could not be found" | **nothing**         |
  | `item-tool`         | `{{ item }}/`, a loop over the literal list `[itemtools]`             | finding: "could not be found" | **nothing**         |

## The fourth review's findings

1. **N9, the `~`-built path: resolved.**
   - `d2f52a6a9` reads a `~` concatenation that ends in a quoted path as that path
     (`jinjaChunk.element`, the `path` case).
   - The `boot-units enable` call is now a call the rule sees, and the assert covers it.
   - The count prose now says 9 found plus that call fixed alongside them.
   - `QA.md` narrows the clause 3.2 wording to "an argv template with no static command name".
   - The tree holds no other `~`-built argv.
2. **N10, a flag in a list variable: resolved.**
   - `363d29ccd` reads a list variable (`listVariableWords`, `templateListWords`). The red at
     `38dd58db5` reproduces.
   - `--yes` was added to the assert. `e8ad78983` then made that assertion name the flag's verb
     too, which leads to N14.
3. **N11, a list two imports away: resolved.**
   - `3ded4033b` adds `importRuns` and `runLists`, transitive to `maxImportDepth`.
   - `c8815384c` pairs per run (`install.via`, `everyRun`).
   - `addc40e15` and `d76c3bc58` make the same-run pairing transitive in both directions.
   - "only a `host_vars` list" is corrected in `QA.md` ("a variable no run's variables hold")
     and in the package doc.
4. **N12, `914af1246` holds both the widening and the fix: resolved.**
   - It is recorded as a departure under Proof, with its reproduction.
   - The clause 3.3 Part A quotation is verbatim (`SPEC.md`, lines 460 to 462).
5. **N13: resolved.**
   - The table row now lists `untagged`.
   - Proof states that `0eb9f3622` left the entry point red, and names the pair that fixed it.

## New findings, by severity

### N14. An assert that names a flag without its verb counts as a check (WORK; clauses 3.1 and 3.3 Part B, section 4)

- **What the code does.** `uncheckedVerbs` deletes a verb or flag from `unchecked` when an
  assert or fail that names the play contains that word anywhere (`namesThePlay`). A bare
  `'[--yes]'` therefore cleared `--yes` on `old-range reown` and `remove`. The tree was green at
  `d76c3bc58` with exactly that assert.

- **Why it is a real miss.** `e8ad78983` says why itself. `prune`'s usage also prints `[--yes]`,
  so a copy that has `prune` but predates `reown` and `remove` passed the assert. That is the
  class's hazard in a call the rule calls checked.

- **What was done.** `e8ad78983` fixed the one instance and wrote "the rule cannot tell, so this
  is the author's to get right" into `QA.md`. That is neither a widening nor a recorded route:

  - no `# LEFT-OUT:` fixture;
  - no Part B sentence, and none can be written, because the hazard did arise;
  - no referral quoting a section 4 bullet.

- **Possibly in the tree today.** `play-claude-yolo.yml` (:1261 and :1262 at `e8ad78983`) asserts
  the bare `'--ssh-passphrase-file'` and `'--compact-floor-tokens'` in `ccy-sessions --help`.
  They cover the `boot-units enable` call (:1374 and :1375).

  - If another `ccy-sessions` verb prints either flag in its usage, the same false pass exists
    here.
  - I could not settle this: ccy's source is not in this checkout (moved repository, installed
    from its release).
  - If it holds, fixing it would change those two assert lines to name `boot-units` with each
    flag, as `ccy-sessions --help` prints them.

- **To resolve**, either of:

  - **Widen**, with a fixture red first: a flag counts as checked only when the asserted string
    that names it also names the call's first argument (the verb). Then sweep: the ccy-sessions
    lines above would be reported unless written with their verb.
  - **Refer it** under the section 4 bullet on leaving a rule narrower than the search showed,
    with the count fixed (1), the count remaining (the ccy-sessions pair: unknown, to be settled
    against ccy's usage), and a `# LEFT-OUT:` record.

  Recording it in the report alone would not satisfy the specification: there is no clause
  under which "the author gets it right" can stand.

### N15. `d5e0fa1c5` makes a statically readable directory source a silent miss (WORK; clauses 3.1, 3.2 and 3.3 Part B)

- **What the code does.** `directoryCopyNames` returns nothing when the `src` still holds `{{`
  after `resolve(..., f.vars)` (except under `root_dir`). `f.vars` holds only the file's own
  scalars, its `vars_files` and the repository's. So two kinds of `src` the gate can read are
  now left out with no finding:

  - a scalar the importing play sets (the import's or the importer's `vars`). `runLists` reads
    lists per run, not scalars;
  - `{{ item }}` over a literal loop list, which `loopDests` already reads for `dest`.

- **The probe.** Before `d5e0fa1c5` both forms gave the "could not be found" finding that
  `2ae214be5` added. At `d76c3bc58` both give nothing, and the verb calls of the commands they
  install go unreported (table above).

- **Why the routing does not hold.** The report and `QA.md` route this as a clause 3.2 gap: "its
  value exists only when the play runs". That is true for a `remote_src` tree, a `host_vars`
  value or a registered fact. It is not true for these two. `QA.md`'s own bracket names "an
  `item`" among the run-time values, and says "a variable no scanned file sets", which the
  importer case contradicts. This is the same error N9 found for the argv.

- **Effect in the tree: none today.** The only templated directory sources not under `root_dir`
  are:

  - `play-fedora-desktop-panel.yml`:92, into an extensions directory;
  - `tasks/claude-yolo-image.yml`:143 and :169, `remote_src` into `/opt/claude-yolo/`.

  None of them goes into a commands directory.

- **To resolve**, either of:

  - leave out only a `src` the gate cannot resolve (`remote_src`, or a name no scanned file or
    importer sets), and resolve importer scalars per run and `{{ item }}` over a literal list,
    with a fixture red first;
  - or keep those two forms as findings, as before `d5e0fa1c5`.

  Then correct the `QA.md` bracket, the package doc, and the Toolchain and detector gaps section
  (which does not list this form at all). Recording it in the report alone would not satisfy
  clause 3.1: the form is in the class and readable.

### N16. `363d29ccd` also holds both the widening and its fix (REPORT; clause 3.3 Part A)

- **What happened.** The list-variable widening and the `[--yes]` assert are one commit. No
  commit carries the widened rule over the unfixed tree. This is the departure N12 recorded for
  `914af1246`, and Proof records only that one.
- **How it reproduces.** No hand revert is needed: `363d29ccd`'s rule run with `--root` over its
  parent `38dd58db5` reports the 2 calls (Reproduction above).
- **Effect.** It changes nothing in the tree. Recording it as a second departure under Proof,
  with that command, satisfies the specification.

### N17. The record lags the final commit (REPORT)

Each of these changes nothing in the tree, and correcting it satisfies the specification:

- **Permanence and Fixes** name `8e67a6bf8` as the final work commit and the last green. Sweep
  and count says "Over the fixed tree at `44290fb7b`: none". The final work commit is now
  `e8ad78983`, which this review reproduced green.
- **Proof** says the reviewer reproduced runs "up to `8e67a6bf8`". It now extends to
  `e8ad78983`.
- **`e8ad78983`** appears nowhere in the report:
  - its replacement of the bare `[--yes]` (N14);
  - its finding-text change.
- **Sweep and count:**
  - It says "one further unchecked flag, `--yes` on `old-range reown` and `remove`" but gives no
    total. The rule found 21 calls, and then 2 more calls for the flag. State the instance total
    and what it counts.
  - The "with a verb or flag" row of the Scope decision table does not mention flags read
    through a list variable (`flagged.yml` 250 and 255).

## What passed in this round

- Every pair since the fourth review is a separate red commit before its green. I reproduced
  `38dd58db5` and `e3f945d9c` red, and `d76c3bc58` and `e8ad78983` green through the entry
  point, with the rule loaded.
- The eight `# LEFT-OUT:` records are present, and the harness requires them.
- Import cycles end at `maxImportDepth`, which a test covers (`...EndsAnImportCycle`). The
  finding text now says how deep the rule looked.
- Each `--tags` gate along an import chain is carried (`applyImport` replaces `importedGates`),
  and a test covers it (`...JudgesATransitiveImportedInstallByItsTags`).
- The Proof quotation of clause 3.3 Part A is verbatim.
- Apart from N16 and N17, the report claims nothing the commits do not show.
