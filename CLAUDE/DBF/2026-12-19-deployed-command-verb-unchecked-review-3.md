# Conformance review, third: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer. Checked against the method
specification 1.1.0 (sections 3, 4, 7 and 8), the toolchain contract and the fallback guide.

- **Work reviewed:** from `828c9eb47` (the defence) to `2190e3a2b`.
- **Work commits since the second review:**
  - `57c8c2411`: red;
  - `c7f4ed3a0`: green;
  - `7cb328987`: the LEFT-OUT records;
  - `b720f8742`: a copied directory the rule cannot read is now a finding.
- **Report:** read at `2190e3a2b`.
- **Earlier reviews:** `-review.md` and `-review-2.md` (findings N1 to N4).

## Verdict

**Conforms, with the departures the report records, once two small work findings and three
record findings are dealt with.**

- N1 to N4 of the second review are resolved.
- The new red and the green reproduce, through the harness and through the entry point.
- No new finding is an instance in the tree. Each is an install form or record the rule or its
  documentation gets wrong, and no current call is affected:
  - N5: a loop over a list in a scanned `vars/` file is unread, and is recorded as a gap no
    detector here could close;
  - N6: a relative directory `src` on the importing play's search path installs nothing, with
    no word said;
  - N7: one "left out" form has no record, though `QA.md` now says every form below has one.

## Reproduction (section 7)

I ran these in detached worktrees of my own under `untracked/worktrees/`, all removed since. No
ignored state was needed beyond the Go module cache.

- **Red at `57c8c2411`**, harness
  (`cd src-go/qa && GOFLAGS=-p=4 GOMAXPROCS=4 go test ./ansible/ -run DeployedCommandVerb -count=1`):
  - result: FAIL, exit 1;
  - `tasks/flagged.yml` got 20 finding lines and wanted 24;
  - 180, 184, 188 and 193 are missing (with_list, list variable, unarchive include, relative
    directory), exactly as the commit says.
  - The entry point at that commit passes ("no violation of the 38 checks"). The real tree has
    no instance of the new forms, so the red is the fixture's.
- **Green at `2190e3a2b`:**
  - harness: PASS, exit 0, 6 tests, among them
    `TestDeployedCommandVerbUncheckedReportsAnUnreadableCopiedDirectory` and
    `TestDeployedCommandVerbUncheckedCatchesTheIssue709Shape`;
  - `bash scripts/qa-ansible.bash`: exit 0, "no violation of the 38 checks", with
    `deployed-command-verb-unchecked` named in the pass line;
  - `--help` lists it (line 40).
  - The harness passes at the same commit, so the rule loaded and fires.
- **Probe** (a scratch git tree under my session's scratch directory, run with the `qa-ansible`
  binary built at `2190e3a2b` and `--root`). Each command is installed in one play and called as
  `<cmd> scan` in another:
  - `control-tool`, a single-file `copy`: **reported** (the control);
  - `varfile-tool`, installed by `loop: "{{ probe_tools }}"`, where `probe_tools` is a list in
    `vars/tools.yml` (a scanned file) loaded by `vars_files`: **not reported** (N5);
  - `relplay-tool`, installed by `copy: src: relbin/ dest: /usr/local/bin/` in `tasks/inst.yml`,
    which the probe tree's `imports/play-installer.yml` imports; the directory is
    `playbooks/imports/files/relbin/`: **not reported** (N6).

## The second review's findings

1. **N1, four install forms unseen: resolved.**
   - `57c8c2411` is the red and `c7f4ed3a0` the green. Both are reproduced above.
   - `unarchive` by `include`, `with_list`, a same-file list variable and a relative directory
     `src` are now read (`unarchivedNames`, `listLoopKeys`, `loopList`, `sourceDir`).
   - The two forms left are routed as clause 3.2 toolchain gaps, with the clause quoted. The
     quotation is verbatim at SPEC.md lines 407 to 409.
   - The way the first of those gaps is drawn is new finding N5.
2. **N2, narrowings without a fixture: resolved.**
   - `7cb328987` adds four `# LEFT-OUT:` records: a loop over an unread variable, an
     `unarchive` with no `include`, `--skip-tags`, and `import_playbook` tags.
   - The harness minimum is raised from 2 to 6, and the fixture tree has 6 records.
3. **N3, miss 7 on the wrong ground and the `import_playbook` tags missing: resolved.**
   - Miss 7 is rerouted to clause 3.2.
   - The `import_playbook` tags (and an importer's importer) are stated as outside the class,
     with the reason. I checked the reason against the code:
     - `installedEarlierIn` looks only at the call's own file and the files that file imports
       directly;
     - `installedByEveryImporter` does not recurse past the direct importer;
     - so an install the rule pairs with a call is always in a file the outer tags reach
       together with the call. Where the install sits further away, the rule reports the call.
       That errs towards a finding, not a miss.
   - One stale fragment is left: referral 2 still ends "for 7, reading the loop's variable from
     the example host vars". See N8.
4. **N4, wording: resolved.**
   - The records are counted as "two" plus "four more".
   - The table row names every unread form.
   - The row's wording of the variable-loop boundary is wrong, though. See N5.

## New findings, by severity

### N5. A loop over a list in another scanned file is unread, and is recorded as a toolchain gap (WORK and REPORT; clauses 3.1, 3.2 and 3.3 Part B)

- **Where the boundary really is.** `collectVars` fills `f.lists` from the call's own file
  only, so `loopList` resolves a list variable only when **the same file** sets it.
- **What the records say instead.**
  - `QA.md`, the package doc and the report put the boundary at "a variable **no scanned file**
    sets".
  - The report routes that case to clause 3.2: "A detector reads code, not a host's private
    variables ... so no bespoke detector of this repository can know those names".
- **What the probe shows.** A list in `vars/tools.yml`, loaded by `vars_files`, is not read.
  `vars/` is inside the gate's scanned scope, so a bespoke detector here can read it.
- **Why that matters.** That half is not a clause 3.2 gap. It is an in-class narrowing with no
  route, no Part B record and no widening. A rule narrower than the class without a recorded
  route is a finding against clause 3.1.
- **In the tree.** No variable loop installs into a bin or libexec directory today (I read every
  `loop: "{{ var }}"` in `playbooks/` and `tasks/`), so no instance is missed.
- **To resolve**, either:
  - widen: read the lists of the `vars_files` a play loads, and of `vars/` files generally, as
    the call's variables are read; or
  - record the form as a narrowing, with its route and the section 4 bullet it falls under,
    add a `# LEFT-OUT:` record, and correct "no scanned file sets" to "a file other than the
    installing file sets" in `QA.md`, the package doc and the report (Scope decision table, miss
    7, Toolchain and detector gaps). The host_vars half stays a clause 3.2 gap.

### N6. A relative directory `src` the rule cannot place installs nothing, and nothing says so (WORK and REPORT; clause 3.1, clause 3.3 Part B)

- **What the rule searches.** `sourceDir` looks for a relative `src` beside the task's own file
  or its parent, directly or under `files/`.

- **What Ansible searches.** For a task file brought in by `import_tasks`, Ansible also
  searches the importing play's directory and its `files/`.

- **What happens when the rule cannot place it.** `directoryCopyNames` returns no names and no
  error, and the bare directory `dest` (`/usr/local/bin/`) does not match `binDir`. The task
  silently installs nothing.

- **What the probe shows.** A task in `tasks/inst.yml` copies `relbin/` from
  `playbooks/imports/files/` into `/usr/local/bin/`. The command it installs is called with a
  verb in another play, and the call is not reported.

- **The record.** `QA.md` says the relative `src` is "found as Ansible finds it". That is not
  quite true, and this form is not among the left-out forms.

- **Why it matters.** `b720f8742` made an unreadable directory a finding. A directory that is
  not found is the same unknown, but it passes in silence.

- **In the tree.** No directory copy into a bin directory uses a relative `src` today. The five
  directory copies in the tree go to extension and ccy library directories.

- **To resolve**, either:

  - search each importer's directory too; or
  - fail closed: report a relative directory `src` into a command directory that the rule
    cannot place, as `b720f8742` does for one it cannot read. Ansible fails on a `src` it cannot
    find, so the only real case this would report is a miss.

  Add the fixture red first, and adjust "found as Ansible finds it".

### N7. One "left out" form has no record, though `QA.md` says each has one (WORK and REPORT; clause 3.3 Part B)

- **The sentence.** `2190e3a2b` moved "Each form below is kept as a record in the fixture tree,
  marked `# LEFT-OUT:`" to head the list. The list below it has seven bullets, and the fixture
  tree has six records.
- **The bullet with no record.** "An argv the rule cannot read gives no call: a template that is
  not Jinja list literals, an unbalanced or unterminated one, or a task file imported through a
  variable."
- **Part of that bullet is also wrong.** A task file imported through a variable does not "give
  no call". `importsFile` fails, so the install in that file is not counted as same-run, and the
  call **is reported**. That errs towards a finding.
- **Where the report has it.** Miss 6 mentions the argv half only in passing ("an expression it
  cannot read gives no call"). That half is an in-class narrowing with no route and no record.
- **To resolve:**
  - add a `# LEFT-OUT:` call whose argv is a template the rule cannot read, and raise the
    harness minimum to 7;
  - give that half a route in the report (miss 6 or a miss of its own, with its section 4
    bullet);
  - drop "or a task file imported through a variable" from the bullet, or restate it as what
    it is: a case reported where it may not need to be.

### N8. Smaller record errors (REPORT)

- **Referral 2's stale fragment.** It ends "for 7, reading the loop's variable from the example
  host vars the repository ships". Miss 7 is no longer referred there (it is a clause 3.2 gap),
  and the example host vars hold none of an install's private names. Remove the fragment, or
  fold it into N5's route.
- **What made `b720f8742`.** The Proof section lists `b720f8742` as a change of its own. The
  commit's message says what prompted it: the project rule `project_stat_error_dropped` refused
  `c7f4ed3a0`. So the "green" `c7f4ed3a0` passed the harness and qa-ansible but not the Go
  gate. Say so. Also say the new finding path was proven by the unit test added in the same
  commit, not by a red commit of its own.
- **Permanence names old greens.** It still names only `0786add5d` and `58701545c` as green
  through the entry point. Name the final commit. This review reproduces green at `2190e3a2b`.

## What passed in this round

- The red `57c8c2411` is a separate commit, it reproduces, and `c7f4ed3a0` follows it.
- Green at `2190e3a2b` went through the project's entry point. The rule is loaded, listed,
  named in the pass line and blocking.
- Every new `# LEFT-OUT:` record is a call the harness requires not to be reported, and the
  minimum count holds the records in place.
- The clause 3.2 quotation added in this revision is verbatim in the 1.1.0 copy.
- The `QA.md` sentence move in `2190e3a2b` is the only non-report change in that commit. It
  makes N7 visible but changes no behaviour.
- The report claims nothing the commits do not show, apart from N5, N7 and N8.
