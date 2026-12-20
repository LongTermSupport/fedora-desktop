# Conformance review, eighth: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer. Checked against the method
specification (sections 3, 4, 7 and 8), the toolchain contract and the fallback guide.

- **Work reviewed:** from `828c9eb47` (the defence) to `bcacfa0f2`, the final work commit. The
  report was read at `10232a29f`, which changes only records.
- **Work since the seventh review:**
  - `538fc5325` red, `cad17226b` green: each call judged once per run, through that run's
    variables (N21);
  - `6f6d6789b` red, `b60173f76` green: `loop_var`, one file into a commands directory, fileglob
    loops, `get_url` into a directory (N22);
  - `bcacfa0f2`: N23's four call forms kept as `# LEFT-OUT:` records and referred to the owner
    (referral 4, issue #716).
- **Earlier reviews:** `-review.md` to `-review-7.md`. This review checks N21 to N24, and the
  referral of N23 as a recorded route (its quoted bullet, counts, reason and what to try), not
  whether those forms should have been widened instead.

## Verdict

**Does not yet conform.**

- N21, N22 and N24 are resolved. N23 is on a recorded route (referral 4), with one defect in the
  referral's reason (N25, REPORT) and one form named in the issue but missing from the record
  (part of N26).
- All four new commits reproduce: both reds fail where they should, both greens pass, and the
  entry point is green at `bcacfa0f2` with the rule loaded.
- A new probe found:
  - **N26 (WORK):** four call forms not seen and not recorded: a backquoted command, `bash -c`,
    a loop whose items are the calls, and `args: {cmd: ...}`. Two more at the class's edge
    (`ansible.builtin.expect`, a `pipe` lookup) need placing.
  - **N27 (WORK):** an install made by a command task (`go build -o`, `install`) into a commands
    directory is not seen and not recorded.
  - **N28 (WORK):** a call whose verb comes from its loop item is reported even when that verb is
    checked. This is a false report.
- None of the three has an instance in today's tree.

## Reproduction (section 7)

I ran these in my own detached worktree, `/workspace/untracked/worktrees/rev709h`, switching
commits with `git switch --detach`, and removed it afterwards (it was clean). The only state
needed beyond the commit was the Go module cache.

| Commit      | Harness (`go test -count=1 -run DeployedCommandVerb ./ansible/`, in `src-go/qa`)                                                                                                                                                                                    |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `538fc5325` | **FAIL**, exit 1. `tasks/importer-calls.yml` got [32], want \[9 14\]: the two importer-named calls were not reported, and line 32 (a `--help` read through the import's variable) was a false report. `TestDeployedCommandVerbUncheckedJudgesACallInEachRun` got [] |
| `cad17226b` | the whole `./ansible/` package, `ok`, exit 0                                                                                                                                                                                                                        |
| `6f6d6789b` | **FAIL**, exit 1. `tasks/flagged.yml` wants 244, 248, 252, 256, 260, 264 and 268 (the seven N22 installs), and none was reported                                                                                                                                    |
| `b60173f76` | the whole package, `ok`, exit 0                                                                                                                                                                                                                                     |
| `bcacfa0f2` | the whole package, `ok`, exit 0                                                                                                                                                                                                                                     |

At `bcacfa0f2`, `bash scripts/qa-ansible.bash` exits 0 with "no violation of the 38 checks", and
`deployed-command-verb-unchecked` is named in the pass line. `--help` lists the rule on line 40.
The fixture tree holds seventeen `# LEFT-OUT:` records, and the harness requires seventeen.

**Probe for this round.** I built a scratch git tree beside the worktree and removed it
afterwards. I ran the rule at `bcacfa0f2` over it with `qa-ansible.bash --root`:

- The probe tree's `play-installs.yml` installs each probe command by a `copy` loop into
  `/usr/local/bin`, except where the table says otherwise.
- The probe tree's `play-calls.yml`, a separate play, calls each one with the verb `scan` and
  nothing checking it.

| Probe           | The form                                                                                                           | Result                      |
| --------------- | ------------------------------------------------------------------------------------------------------------------ | --------------------------- |
| `control-tool`  | `command: /usr/local/bin/control-tool scan` (control)                                                              | reported                    |
| `ml-tool`       | a multi-line `shell: \|` block, the call on its second line                                                        | reported                    |
| `dollar-tool`   | `shell: "echo $(/usr/local/bin/dollar-tool scan)"`                                                                 | reported                    |
| `rescue-tool`   | in a block's `rescue:`                                                                                             | reported                    |
| `always-tool`   | in a block's `always:`                                                                                             | reported                    |
| `home-tool`     | `shell: "$HOME/.local/bin/home-tool scan"`                                                                         | reported                    |
| `short-tool`    | the short module name `command:`                                                                                   | reported                    |
| `include-tool`  | in a file reached by `include_tasks`                                                                               | reported                    |
| `delegate-tool` | with `delegate_to: localhost`                                                                                      | reported                    |
| `content-tool`  | installed by `copy` with `content:`, no `src`                                                                      | reported                    |
| `bq-tool`       | `` shell: "echo `/usr/local/bin/bq-tool scan`" ``                                                                  | **nothing**                 |
| `bashc-tool`    | `command: bash -c '/usr/local/bin/bashc-tool scan'`                                                                | **nothing**                 |
| `loopcall-tool` | `command: "{{ item }}"`, `loop: [/usr/local/bin/loopcall-tool scan]`                                               | **nothing**                 |
| `argscmd-tool`  | `command:` with `args: {cmd: /usr/local/bin/argscmd-tool scan}`                                                    | **nothing**                 |
| `expect-tool`   | `ansible.builtin.expect: {command: /usr/local/bin/expect-tool scan}`                                               | **nothing**                 |
| `pipe-tool`     | `set_fact` of `lookup('pipe', '/usr/local/bin/pipe-tool scan')`                                                    | **nothing**                 |
| `gob-tool`      | installed by `command: go build -o /usr/local/bin/gob-tool ./cmd/gob-tool`; called plainly                         | **nothing**                 |
| `inst-tool`     | installed by `command: install -m 0755 files/inst-tool /usr/local/bin/inst-tool`; called                           | **nothing**                 |
| `with-cmd-tool` | `argv: [/usr/local/bin/with-cmd-tool, "{{ item }}"]`, `loop: [scan]`, unchecked                                    | reported as `{{item}}`      |
| `with-cmd-tool` | the same call in the probe tree's `play-calls2.yml`, after a `--help` read and an assert of `scan` naming the play | **reported** (false report) |

## The seventh review's findings

1. **N21, the call side does not read the run's variables: resolved.**
   - `cad17226b` judges each call once per run that reaches its file. The command word, the
     list variables of its argv, and the `--help` read and asserts that check it are all read
     through that run's variables. The call is reported when any run leaves it unchecked.
   - The pairing follows the same run (`installedInRun`, in place of
     `installedByEveryImporter`). For each run it asks what the old code asked of every
     importer at once, so it covers no call the old code reported.
   - The red at `538fc5325` covers the path, the flags, and the false report on the check
     side, and it reproduces.
   - The `QA.md` and package-doc sentences N21 quoted are now true of the call side.
2. **N22, two install forms are not seen: resolved.**
   - `b60173f76` reads all of these, each red at `6f6d6789b`:
     - `loop_control.loop_var`;
     - a `copy`, `template`, `synchronize` or `get_url` of one file into a commands directory,
       by the src's base name or the url path's base name;
     - `with_fileglob` and `lookup`/`query('fileglob')` loops over the repository;
     - `{{ item | basename }}`.
   - A `get_url` url and a fileglob pattern with no static value are recorded as clause 3.2
     gaps, each with its reason (`play-installs.yml` lines 453 and 461 in the fixture tree;
     `QA.md`). The reasons hold: the name exists only when the play runs.
3. **N23, four call forms are not seen: on a recorded route.**
   - The four forms are four `# LEFT-OUT:` records: three in `tasks/clean.yml` (230, 235, 240)
     and one in the fixture tree's `play-handler-calls.yml` (14).
   - Each is also a `QA.md` bullet that gives the correct construction (clause 8.4: "write such
     a call so the command comes first, or check it as a plain call would be").
   - Each is referral 4 in the report, and issue #716 is open for the owner.
   - The referral is judged under N25. The backquote form, which the seventh review named under
     this finding, is in issue #716 but not in the record (N26).
4. **N24, the record claims more than the rule does: resolved.**
   - The Scope decision row for a task that runs a command now says **partly**, and names the
     referred forms.
   - The "this repository deploys" row names N22's forms and their two gaps.
   - Proof now says the reviewer reproduced up to `040154159`, which is true.

## New findings, by severity

### N26. Four call forms are neither seen nor recorded (WORK; clauses 3.1 and 3.3 Part B)

- **The forms**, each "an Ansible task that runs a command", the class's first part:

  - **A backquoted command** (probe `bq-tool`). `$(...)` is split and seen, but a backquote
    is not.
    - The seventh review named this under N23 ("A backquoted substitution is not split
      either"). Issue #716 lists it under item 3 ("or inside backquotes").
    - The report's referral 4, the `QA.md` bullet and the fixture records do not include it.
      So the owner's issue names a form the shipped record does not hold.
  - **`bash -c '<command>'`** (probe `bashc-tool`). The class covers a call "via an
    interpreter" (`flagged.yml` 48), but a nested shell string is read as the command `bash`.
  - **A loop whose items are the calls**: `command: "{{ item }}"` over a list of command lines
    (probe `loopcall-tool`). The rule reads loop items on the install side, but not here.
  - **`args: {cmd: ...}`**, the module's documented `args` form (probe `argscmd-tool`). The
    task's own `cmd:` key is read, as in the `clean.yml` records.

- **At the class's edge, to be placed either way:**

  - `ansible.builtin.expect` runs its `command` as `command` does (probe `expect-tool`).
  - A `pipe` lookup runs a command on the controller (probe `pipe-tool`). This repository's
    plays run on `localhost`, so the controller and the host are the same machine.
  - The class's first part lists `command`, `shell` and `raw`. Either read these, or write the
    clause 3.3 Part B sentence that puts them outside the class.

- **Why it is a miss.** None of these is in the eleven pre-round records, the six new ones, the
  `QA.md` list, or referral 4. An exclusion with no sentence is not a narrowing. Clause 3.3 Part B:
  "If they cannot, or are not sure, the exclusion is a [Suppression] and belongs to the [Owner]
  under section 4."

- **Effect in the tree: none found.** I searched `playbooks/` and `tasks/` for these shapes:

  - a backquote, `bash -c` or `sh -c` before a path under `/usr/local/{bin,sbin,libexec}` or
    `.local/bin`;
  - `args:` followed by `cmd:` or `argv:`;
  - `ansible.builtin.expect`;
  - a `pipe` lookup.

  The only match is a comment in `playbooks/dev/play-collect-diagnostics.yml`.

- **To resolve:** widen, red first, or extend the record. The record would need a `# LEFT-OUT:`
  fixture and a `QA.md` bullet for each form, and either referral 4 extended or a new referral
  with its bullet and reason. The backquote needs at least its fixture and `QA.md` line, since
  the owner has already been told it is left out.

### N27. An install made by a command task is neither seen nor recorded (WORK; clause 3.1)

- **The form.** `command: go build -o /usr/local/bin/<name> ...` or
  `command: install -m 0755 files/<name> /usr/local/bin/<name>` deploys a command into a
  commands directory (probes `gob-tool`, `inst-tool`).
  - The rule installs nothing for either, so a later call with a verb is never judged.
  - "Go binaries" and "scripts" are named in the class's second part. The rule reads the
    repository's own Go build, through the `build-go-command.yml` import, but not a direct
    `go build -o`.
- **Effect in the tree: none.** Outside `tasks/build-go-command.yml`, no task in `playbooks/` or
  `tasks/` runs `go build`, `install -m` or `install -D`.
- **To resolve:** either read a `command`/`shell` whose words put a file into a commands
  directory (`go build -o <dest>`, `install ... <dest>`), red first, or record it. A record needs
  a `# LEFT-OUT:` fixture, a `QA.md` bullet, and a reason. A command's argument grammar can
  serve as the false-report reason under section 4's last bullet, as it does for wrappers.

### N28. A verb taken from the call's loop item is a false report (WORK; clause 3.1 upper bound)

- **What happens.** On the call side, the loop item is not substituted. In
  `argv: [/usr/local/bin/with-cmd-tool, "{{ item }}"]` with `loop: [scan]`, the verb is judged as
  the literal `{{item}}`.
  - Unchecked, the call is reported with the verb `{{item}}`. That is a true report with a
    garbled message.
  - With the help read and an assert of `scan` naming the play (the probe tree's
    `play-calls2.yml`), the call is still reported. The installed copy is checked for every
    verb it is given, so this report is on code that does not carry the hazard.
- **Clause 3.1.** "One report on code that does not carry the [Hazard] is enough; there is no
  tolerated rate."
- **Effect in the tree: none.** The entry point is green at `bcacfa0f2`, so no such call is in
  the tree.
- **The install side already handles this.** It substitutes `{{ item }}`, `{{ item.<key> }}`,
  `{{ item | basename }}` and `loop_var`.
- **To resolve:** red first, judge a call once per loop item the gate can read, with the same
  substitution the install side uses. Where the items cannot be read, take a templated word as
  a value rather than a verb, or record it.

### N25. Referral 4's reason fits only half of the forms it refers (REPORT; section 4)

- **What conforms:**

  - The quoted bullet is in the specification verbatim (section 4, the last bullet).
  - The counts are given ("Fixed 0, remaining 0 known").
  - The reason exists, and the "What to try" covers each form.
  - The four records, the `QA.md` bullet and issue #716 are in place.

- **What does not.** The bullet's ground is "the wider check is harder to build without \[False
  positives\] rather than that the [Hazard] is absent". The stated reason meets that ground only
  for the forms whose option grammar varies:

  - wrappers (`timeout -k 5 30`, `flock -n file`);
  - by the same reasoning, `sudo` and `env` with options.

  The reason does not cover the other two:

  - **A shell keyword:** the word after `if`, `!` or `while` is the command. No grammar is
    needed and no false report is named.
  - **A play's `handlers:`:** no false-report difficulty is given. One could be: a handler runs
    at the end of its play or at a flush, not in place, so the install-before-call pairing has
    to model that.

  For these two, the only stated reason is "the coordinator directed recording these ... as
  none occurs in the tree". That is an absence-of-instance reason. The bullet quoted excludes it
  ("rather than that the [Hazard] is absent"). The bullet that covers absence (the
  next-wider-rule bullet) "reaches no further than the one wider [Rule] already on the record".

- **Authority is not in question.** The forms are referred, not excluded by the practitioner.
  Only the record of why is wrong.

- **To resolve:** give the false-report difficulty for the shell keyword and `handlers:` forms,
  or say plainly that none exists and that they are left for the owner by the coordinator's
  direction alone. The record must not imply that the quoted bullet covers them.

## What passed in this round

- Each widening is a separate red commit before its green (`538fc5325` → `cad17226b`,
  `6f6d6789b` → `b60173f76`). All four reproduce, and the green through
  `scripts/qa-ansible.bash` has the rule loaded (pass line and `--help`).
- Neither green narrows the rule:
  - `cad17226b` replaces `f.vars` with each run's variables, a superset, on the call and check
    sides.
  - `b60173f76` adds install forms, and makes an unreadable fileglob directory a finding rather
    than nothing.
- `bcacfa0f2` changes no detection. It adds six records and raises the harness minimum to the
  seventeen records kept.
- The report's Sweep and count is unchanged (23 instances, all fixed). No new instance was found
  in the tree, which is consistent with qa-ansible passing at `bcacfa0f2`.
- Apart from N25, the report's account of round 12 (Proof, Scope decision, the records
  paragraph, referral 4, Permanence, the seventh-review section) matches the commits.
