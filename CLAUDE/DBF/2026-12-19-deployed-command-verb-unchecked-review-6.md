# Conformance review, sixth: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer. Checked against the method
specification (sections 3, 4, 7 and 8), the toolchain contract and the fallback guide.

- **Work reviewed:** from `828c9eb47` (the defence) to `74839ef19`, the final work commit. The
  report was read at `ae462c163`, which changes records only.
- **Work since the fifth review:**
  - `02f87d5fe`: the bare-flag record (referral 3);
  - `a8d15e0a3` red, `d17567767` green: a directory `src` read through the run's variables and
    the loop's items (N15);
  - `32681fde4` red, `74839ef19` green: a `remote_src` directory copy gives no finding.
- **Earlier reviews:** `-review.md` to `-review-5.md`. This review checks N14 to N17.

## Verdict

**Conforms, with the departures the report records, once N18 and N19 are dealt with.**

- N14 to N17 are resolved.
- The new reds and greens reproduce, including the green at `74839ef19` through the entry point.
- There are two new WORK findings. Each is a form the gate can read statically but leaves out with
  no finding and no record. Neither has an instance in today's tree:
  - **N18:** a `dest` named by an importer's scalar is not read. This applies to a single-file
    install and to a directory copy.
  - **N19:** a templated `remote_src` is taken as remote, even where the run sets it false.
- There is one REPORT finding (N20). Recording it would satisfy the specification.

## Reproduction (section 7)

I ran these in a detached worktree of my own,
`/workspace/untracked/worktrees/rev709f`, which I removed afterwards (it was clean). The only state
needed beyond the commit was the Go module cache.

- **Red at `a8d15e0a3`.**

  - Harness (`go test -count=1 -run DeployedCommandVerb ./ansible/`): FAIL, exit 1.
  - `tasks/flagged.yml` wants lines 199, 203 and 207 (`importer-dir-tool`,
    `importer-play-dir-tool`, `item-dir-tool`), and none of them was reported.

- **Green at `d17567767`.** Harness: `ok`, exit 0.

- **Red at `32681fde4`.**

  - Harness: FAIL, exit 1. The fixture tree's `play-installs.yml` got an extra line, 421: "the directory
    this task copies could not be read or found ... `/var/tmp/fixture-staged-bin/` could not be
    found in the repository".
  - This is the false report the pair closes.

- **Green at `74839ef19`.**

  - Harness: the whole `./ansible/` package, `ok`, exit 0.
  - `bash scripts/qa-ansible.bash`: exit 0, "no violation of the 38 checks", with
    `deployed-command-verb-unchecked` named in the pass line.
  - `--help` lists the rule (line 40).

- **N14's ground.** I fetched `internal/sessions/usage.txt` from the pinned ccy release
  (`v0.1.67`, the tag in `files/usr/local/share/ccy/ccy-release.pin`).

  - `--ssh-passphrase-file` appears once, at line 336, and `--compact-floor-tokens` once, at
    line 339.
  - Both sit in the `ccy-sessions boot-units enable|disable|status` block (line 325), on lines
    below the verb.
  - That confirms what referral 3 says on both counts: the tree's bare-flag pair is no false
    pass, and the wider check would report correct asserts.

- **Probe for N18 and N19.** I used a scratch git tree under my session's scratch directory, with
  the rule at `74839ef19` run by `qa-ansible.bash --root`. One play installs and another calls
  each command with a verb:

  | Probe command       | How it is installed                                                                                                                            | Result      |
  | ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- | ----------- |
  | `dest-file-tool`    | a single-file `copy` in a task file, `dest: "{{ probe_bin_dir }}/dest-file-tool"`, with `probe_bin_dir: /usr/local/bin` in the import's `vars` | **nothing** |
  | `dest-dir-tool`     | a directory `copy` in the same task file, `dest: "{{ probe_bin_dir }}/"`                                                                       | **nothing** |
  | `rs-tool`           | a directory `copy` from `{{ root_dir }}/files/rs-bin/`, `remote_src: "{{ use_remote }}"`, with `use_remote: false` in the play's `vars`        | **nothing** |
  | `rs-tool`, control  | the same copy with the `remote_src` line removed                                                                                               | reported    |
  | `lit-tool`, control | a directory `copy` of a relative `lit-bin/`, `remote_src: false`                                                                               | reported    |

## The fifth review's findings

1. **N14, a flag asserted bare counts as checked: resolved, by referral.**
   - Referral 3 quotes the section 4 bullet on leaving a rule narrower where the wider check is
     harder to build without false reports. The ground holds: I checked the ccy usage (above).
   - It gives the count fixed (1), the count remaining (0 known) and what to try next.
   - `02f87d5fe` adds the `# LEFT-OUT:` record (`tasks/clean.yml`:214) and raises the harness
     minimum to 9.
   - `CLAUDE/QA.md` no longer says "the author's to get right". It lists the form among the
     left-out forms and says the choice is the owner's.
2. **N15, readable directory sources left out in silence: resolved.**
   - `d17567767` resolves the `src` through `runVariables`, which carries the scalars of each
     import on the run and its importing file, nearest first, before the repository's. It also
     reads `{{ item }}` over a literal list or a list variable (`itemSubstituted`, shared with
     `loopDests`).
   - The red at `a8d15e0a3` reproduces.
   - The `QA.md` bracket no longer names "an `item`". The package doc and the Toolchain and
     detector gaps section now name only a value no scanned file or importer sets.
   - N18 is the same kind of miss for `dest`, which this round did not reach.
3. **N16, `363d29ccd` holds a widening and its fix: resolved.** Proof records it as a second
   departure, with its `--root` reproduction. Its fixture red `38dd58db5` is a commit of its own.
4. **N17, the record lags the final commit: resolved.**
   - Permanence and Fixes name `74839ef19` as the final work commit and the last green.
   - Proof says the reviewer reproduced runs up to `e8ad78983`, which is true.
   - `e8ad78983` and its change are in Proof and in Sweep and count.
   - Sweep and count gives the total: 23 instances, 21 calls with an unchecked verb and 2 with an
     unchecked flag.
   - The "with a verb or flag" row cites `flagged.yml` 250 and 255.

## New findings, by severity

### N18. A `dest` named by an importer's scalar is not read (WORK; clauses 3.1 and 3.2)

- **What the code does.**

  - `installedNames` resolves `dest` through `f.vars`: the file's own variables, its
    `vars_files` and the repository's.
  - Since `d17567767`, the scalars an importer sets (`runVariables`) are used for a directory
    copy's `src` only. `QA.md` says so: "the lists (and, for a directory copy's `src`, the
    scalars) the files that import or include it set".
  - So a task file whose install `dest` is a variable its importer sets installs no command the
    rule knows. This covers a single-file `copy`, `template` or `get_url`, and a directory
    `copy`. The calls of those commands go unreported (probe: `dest-file-tool`,
    `dest-dir-tool`).

- **Why it is a miss, not a gap.** The value is in a scanned file, the importer's `vars`. That
  is the same form N15 found readable for `src`, and that round resolved it there. This is not
  among the ten `# LEFT-OUT:` records, the `QA.md` left-out list or the report's gaps.
  The rule has had this miss since before round 10. It is not a regression.

- **Effect in the tree: none today.** The only templated `dest` values in `tasks/` are these:

  - `go_command_dest` and `ccy_command_dest`, which the rule reads as the import's
    `*command_dest`;
  - `ccy-release-tree.yml`, a cache and `/opt` tree;
  - `lightning-team-ca.yml`, a PEM directory;
  - `lightning-team-preset.yml`, a home file.

  None of them is a command that the rule fails to place.

- **To resolve**, either:

  - **widen**, with a fixture red first: resolve `dest` (for the single-file and the directory
    path, and in `loopDests`) through the run's `scope.vars`, and pair the install per run as
    `install.via` already does; or
  - **record and refer** it under the section 4 bullet on leaving a rule narrower than the search
    showed, if there is a false-report reason not to widen. That means a `# LEFT-OUT:` record,
    a `QA.md` bullet and the counts (fixed 0, remaining 0 known).

  Recording it in the report alone would not satisfy clause 3.1. The form is inside the class,
  and the gate can read it.

### N19. A templated `remote_src` is taken as remote, even where the run sets it false (WORK; clause 3.3 Part B, section 4)

- **What the code does.** `fromManagedHost` returns true for `remote_src: true`. It also
  returns true for any `remote_src` that `boolOf` cannot read as a plain boolean, and it reads
  the node without resolving it through any variables. So `remote_src: "{{ use_remote }}"`
  with `use_remote: false` in the play is left out as a copy from the managed host. The commands
  it places from the repository go unseen (probe: `rs-tool`; with the line removed, the call is
  reported).

- **Why it matters.** The function's doc and the report give the reason for the exclusion: "no
  file of the repository holds that src". That reason holds only when `remote_src` is true. For
  a value the gate cannot read, the exclusion rests on doubt, and the specification's answer to
  doubt is the other way: "If the [Practitioner] **is not sure which**, the exclusion is
  [Suppression], and it goes to the [Owner] with the doubt stated." (clause 3.3 Part B).
  Before `74839ef19` the same copy was read as a repository copy and its commands were known.
  This is not a clause 3.2 gap either: a variable the run sets can be read through `scope.vars`,
  as `d17567767` does for `src`.

- **Effect in the tree: none today.** Every `remote_src` under `playbooks/` and `tasks/` is the
  literal `true`.

- **To resolve**, either:

  - resolve `remote_src` through the run's variables first, and leave the copy out only where the
    value is true. A value that is still a template could stay a finding, or be routed with its
    doubt stated. Show it with a fixture red first; or
  - record and refer the templated case, with a `# LEFT-OUT:` record and a `QA.md` bullet that
    says a `remote_src` the gate cannot read as false is left out.

  The `QA.md` bullet now says "any `remote_src` copy, literal path or not". That wording covers
  the `src`, not a `remote_src` value that is a template.

### N20. The Scope decision table does not name the directory-copy forms left out (REPORT)

- The "this repository deploys" row names two unread forms as clause 3.2 gaps: a `host_vars`
  loop and an `unarchive` with no `include`. It does not name two more: a directory `src` with
  no static value, and a `remote_src` directory copy. Both are among the ten `# LEFT-OUT:`
  records and in Toolchain and detector gaps. The second review's N4 resolution was that this
  row names every unread form.
- It changes nothing in the tree. Adding the two forms to the row satisfies the specification,
  together with N18's and N19's forms if either is recorded rather than widened.

## What passed in this round

- Each widening since the fifth review is a separate red commit before its green: `a8d15e0a3` →
  `d17567767`, and `32681fde4` → `74839ef19`. Both reds and both greens reproduce. The green
  through `scripts/qa-ansible.bash` has the rule loaded (pass line and `--help`).
- `02f87d5fe` is a record, not a narrowing of the rule. Its fixture is marked `# LEFT-OUT:`, and
  the harness requires it.
- There are ten `# LEFT-OUT:` records in the fixture tree, and the harness requires at least ten.
  This matches the report's list.
- The `remote_src` exclusion applies to directory copies only (`directoryCopyNames`). A
  single-file `remote_src` install, such as `build-go-command.yml`:113, is still an install, so
  the same-run pairing the tree relies on is unchanged.
- The quotations from the specification checked in this round are verbatim:
  - clause 3.3 Part A in Proof;
  - the section 4 bullets in referrals 1 to 3;
  - clause 3.2 in miss 7;
  - clause 3.1's widening sentence;
  - section 7's "Partial [Conformance]" sentence.
- Apart from N20, the report claims nothing the commits do not show.
