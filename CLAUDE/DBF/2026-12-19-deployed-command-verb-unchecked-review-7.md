# Conformance review, seventh: deployed-command-verb-unchecked (issue #709)

Reviewer: the Defence Before Fix conformance reviewer. Checked against the method
specification (sections 3, 4, 7 and 8), the toolchain contract and the fallback guide.

- **Work reviewed:** from `828c9eb47` (the defence) to `040154159`, the final work commit. The
  report was read at `08e28cb2a`, which changes only records.
- **Work since the sixth review:**
  - `42fc44d92` red, `442f53447` green: an install's `dest` read through the run's variables
    (N18);
  - `e38e2bdb8` red, `040154159` green: `remote_src` read through the run's variables, and the
    copy left out only when the value is true (N19).
- **Earlier reviews:** `-review.md` to `-review-6.md`. This review checks N18 to N20.

## Verdict

**Does not yet conform. Three forms inside the class are still left out with no finding and no
record (N21 to N23).**

- N18, N19 and N20 are resolved.
- The four new commits reproduce: both reds fail where they should, and the green at
  `040154159` passes through the entry point with the rule loaded.
- As asked, I hunted for every remaining form in this round rather than one. A probe tree turned
  up nine shapes the rule does not see, in three groups:
  - **N21:** the call side does not read the run's variables. This is N18's shape, but on the
    call instead of the install.
  - **N22:** two kinds of install are not seen: a loop with its own `loop_var`, and one file
    copied into a commands directory.
  - **N23:** four kinds of call are not seen: `sudo` with an option, a wrapper command, a
    command after a shell keyword, and a play's `handlers:`.
- None of the three has an instance in today's tree. Each needs a widening (red first) or a
  record and referral.
- N24 (REPORT) follows from them.

## Reproduction (section 7)

I ran these in my own detached worktree, `/workspace/untracked/worktrees/rev709g`, and removed
it afterwards (it was clean). The only state needed beyond the commit was the Go module cache.

| Commit      | Harness (`go test -count=1 -run DeployedCommandVerb ./ansible/`)                                                                                                                                                                                                            |
| ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `42fc44d92` | **FAIL**, exit 1. `tasks/flagged.yml` wants 213, 217, 221, 225 and 229 (`dest-file-tool`, `dest-template-tool`, `dest-url-tool`, `dest-loop-tool`, `dest-dir-tool`), and none was reported                                                                                  |
| `442f53447` | `ok`, exit 0                                                                                                                                                                                                                                                                |
| `e38e2bdb8` | **FAIL**, exit 1. `tasks/flagged.yml` wants 235 and 239 (`rs-tool`, `rs-doubt-tool`); the fixture tree's `play-installs.yml` wants 464 (a `remote_src` the gate cannot read, whose src is in no repository directory: "could not be found"). None of the three was reported |
| `040154159` | the whole `./ansible/` package, `ok`, exit 0                                                                                                                                                                                                                                |

At `040154159`, `bash scripts/qa-ansible.bash` exits 0 with "no violation of the 38 checks", and
`deployed-command-verb-unchecked` is named in the pass line. `--help` lists the rule on line 40.
There are eleven `# LEFT-OUT:` records in the fixture tree, and the harness requires at least
ten.

**Probe for N21 to N23.** I built a scratch git tree in my session's scratch directory (removed
afterwards) and ran the rule at `040154159` over it with `qa-ansible.bash --root`:

- The probe tree's `play-installs.yml` installs each probe command with a plain `copy` into
  `/usr/local/bin/<name>`, except where the table says otherwise.
- The probe tree's `play-calls.yml`, a separate play, calls each one with a verb and nothing checking
  it.
- `tasks/caller.yml` is imported by `play-calls.yml` with
  `vars: {probe_tool_dir: /usr/local/bin, probe_flags: ["--deep"]}`.

| Probe                | The form                                                                                                           | Result      |
| -------------------- | ------------------------------------------------------------------------------------------------------------------ | ----------- |
| `control-tool`       | `command: /usr/local/bin/control-tool scan` (control)                                                              | reported    |
| `call-dir-tool`      | in `caller.yml`: `command: "{{ probe_tool_dir }}/call-dir-tool scan"`                                              | **nothing** |
| `importer-flag-tool` | in `caller.yml`: `argv: "{{ ['/usr/local/bin/importer-flag-tool'] + probe_flags }}"`                               | **nothing** |
| `loopvar-tool`       | installed by `copy`, `dest: "/usr/local/bin/{{ tool }}"`, `loop: [loopvar-tool]`, `loop_control: {loop_var: tool}` | **nothing** |
| `dirdest-tool`       | installed by `copy`, `src: files/dirdest-tool`, `dest: /usr/local/bin/`                                            | **nothing** |
| `wrap-tool`          | `command: sudo -u root /usr/local/bin/wrap-tool scan`                                                              | **nothing** |
| `wrap-tool`          | `command: timeout 30 /usr/local/bin/wrap-tool scan`                                                                | **nothing** |
| `shell-tool`         | `shell: "if /usr/local/bin/shell-tool scan; then echo ok; fi"`                                                     | **nothing** |
| `handler-tool`       | in the play's `handlers:`: `command: /usr/local/bin/handler-tool reload`, notified by a task                       | **nothing** |

## The sixth review's findings

1. **N18, a `dest` named by an importer's scalar is not read: resolved for installs.**

   - `installedNames` now reads every install path through `scope.vars`, the output of
     `runVariables`:
     - the single-file `dest` and each `loopDests` dest;
     - a directory copy's `dest`;
     - an `unarchive` `dest`;
     - an import's `*command_dest`.
   - `scope.vars` holds the file's own scalars, then each importer's nearest first, then the
     repository's. Installs pair per run through `install.via`, as before.
   - The red at `42fc44d92` covers a `copy`, a `template`, a `get_url`, a loop and a directory
     copy, and it reproduces.
   - `CLAUDE/QA.md` and the package doc say an install's `dest` is read this way.
   - The same gap on the call side was not part of N18 and was not touched: N21.

2. **N19, a templated `remote_src` is taken as remote: resolved.**

   - `fromManagedHost` resolves the value through `scope.vars`, and it returns true only for a
     plain boolean true. A false value, or one still a template, is a repository copy.
   - The two LEFT-OUT records cover a literal true and a variable set true. The red at
     `e38e2bdb8` covers a variable set false, a variable nothing sets, and a variable nothing
     sets with a host path. It reproduces.
   - The exclusion no longer rests on doubt (clause 3.3 Part B, "Doubt is [Suppression]").
   - One consequence, recorded here rather than raised as a finding: a `remote_src` the gate
     cannot read, with a src on the host, is now a "could not be found" finding (fixture line
     464). It is the same strict direction the third review accepted for an unplaced directory
     (N6), and the report names it as that direction.

3. **N20, the Scope decision table omits the directory-copy forms left out: resolved.** The
   "this repository deploys" row now names, as left out:

   - a directory `src` with no static value;
   - a `remote_src` that is true once the run's variables are read;

   and, as read per run:

   - an importer's `dest` and `remote_src` (with the round 11 commits).

## New findings, by severity

### N21. The call side does not read the run's variables (WORK; clauses 3.1 and 3.6)

- **What the code does.**
  - `taskCalls`, `argvCalls` and `callOf` resolve the command word through `f.vars`: the file's
    own variables, its `vars_files` and the repository's.
  - `listVariableWords` reads a list of flags from `f.lists` and `f.repoLists`.
  - None of them uses `runVariables`. So a task file whose call names the command, or a list of
    flags, through a variable its importer sets is a call the rule never sees, or a call whose
    flags it never judges.
  - In the probe, `call-dir-tool` (path) and `importer-flag-tool` (flags) gave nothing.
- **Why it is a miss.**
  - The value is in a scanned file, the import's `vars`. It is the same form N15 resolved for a
    directory `src` and N18 resolved for `dest`. Round 11 brought only the install side up to
    it.
  - It is in none of the eleven `# LEFT-OUT:` records, the `QA.md` list or the report's gaps.
- **The documentation says the opposite.** That is a clause 3.6 matter, since the remediation
  docs ship as part of the defence.
  - `QA.md`: "The command is matched by file name, ... and through a variable. A file's
    variables are those it sets ..., then the lists and scalars the files that import or include
    it set for it, through every importer up to the play".
  - The package doc says the same: "It is known by its file name, so a call through a variable
    is resolved to it. A file's variables (readVerbFiles) are ... then the lists and scalars the
    imports of each run that reaches it set".
  - For a call, neither is true.
- **The check side has the same narrowing.**
  - A `--help` read "resolved through the file's variables" (`uncheckedVerbs`,
    `checkTextResolved`) uses `f.vars`.
  - So a call with a literal path, checked by a `--help` read that names the command through an
    importer's variable, is a false report.
  - That would breach clause 3.1's upper bound if it occurred: "One report on code that does
    not carry the [Hazard] is enough". No instance is known.
- **Effect in the tree: none today.** The tree's templated call paths in `tasks/` are these:
  - `podman_store_old_range_bin` and `podman_store_old_range_yes`, which the task file sets in
    its own block `vars`;
  - `container_engine` and `secret_name`, which are not deployed commands.
- **To resolve**, either:
  - widen, with a fixture red first: judge each call once per run that reaches its file, with
    the command word, list variables and check registers resolved through that run's
    `scope.vars` and `scope.lists`. Report the call where any run leaves it unchecked; or
  - record and refer it, with a `# LEFT-OUT:` record, a `QA.md` bullet, and a corrected
    sentence in `QA.md` and the package doc. That needs the section 4 bullet and a
    false-report reason not to widen. None is apparent.

### N22. Two install forms are not seen (WORK; clauses 3.1 and 3.2)

- **A loop with its own `loop_var`.**
  - `loopDests` and `directoryCopyNames` substitute only `{{ item }}` and `{{ item.<key> }}`.
  - With `loop_control: {loop_var: tool}`, the dest `/usr/local/bin/{{ tool }}` still matches
    `binDir`. So it installs the key `bin/{{tool}}`, which no call has (probe: `loopvar-tool`).
  - The tree uses `loop_var` once (`tasks/ask-and-save-secret.yml`:85, not an install).
- **One file copied into a commands directory.**
  - `copy` (or `template`) with `src: files/x` and `dest: /usr/local/bin/` installs
    `/usr/local/bin/x`.
  - `binDir` needs a file name after `bin/`, and `copiedDirNames` needs a src ending in `/`.
    So it installs nothing the rule knows (probe: `dirdest-tool`).
  - The same holds, by reading the code (not probed):
    - for a loop over files into such a dest (`src: "{{ item }}"`, `dest: /usr/local/bin/`);
    - for `with_fileglob` and a `lookup('fileglob')` loop, which `loopList` does not read
      (`listLoopKeys` is `loop`, `with_items` and `with_list`; a templated `loop` other than a
      bare variable gives nil);
    - for `get_url` into a directory dest, where the file name comes from the URL or the
      server's `Content-Disposition`.
  - The last two, a fileglob over the repository and a server-chosen name, may have no static
    value. Each is either read (the glob is over scanned files; the URL basename) or recorded
    as a clause 3.2 gap with its reason.
  - The tree has no install of these shapes into a commands directory today. My grep found no
    `dest` ending in a commands directory, and the one fileglob loop deploys into
    `/usr/local/lib`.
- **Why it is a miss.** Each is a common way to "deploy a command to the host", which is the
  class sentence's second part. None is in the records, `QA.md` or the report.
  - Clause 3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was
    drawn too narrowly and the [Rule] MUST be widened until it catches them."
  - The review's probe is a search in that sense. No instance exists today, but the forms are
    inside the class and the gate can read them, which N18 treated the same way.
- **To resolve:**
  - widen, with a fixture red first: substitute `loop_control.loop_var`, and read a commands
    directory `dest` ending in `/` as `dest + basename(src)` (for each loop item where `src`
    names it);
  - for the fileglob and `get_url` forms, read them or record them as above.

### N23. Four call forms are not seen (WORK; clauses 3.1 and 3.3 Part B)

- **`sudo` with an option.**
  - `callOf` drops a bare `sudo`, `exec`, `env` or `VAR=value`.
  - After `sudo -u root`, the next word `-u` is taken as the command, so the call is unseen
    (probe: `wrap-tool`). The same holds for `sudo -E` and `env -u NAME`.
- **A wrapper command.**
  - `timeout 30 tool scan` is read as the command `timeout` (probe), and so are `nice`,
    `setsid`, `nohup`, `flock`, `runuser -u x --` and `xargs`.
  - The tree has one wrapper call, `play-hd-audio.yml`:395 (`timeout 30 bluetoothctl connect`),
    of a third-party program.
- **A command after a shell keyword.**
  - `commandSeparators` splits on `;`, `&&`, `||`, `|`, `&` and parentheses. A segment that
    opens with `if`, `then`, `else`, `do`, `while`, `until`, `!` or `time` takes the keyword as
    the command (probe: `shell-tool`).
  - A backquoted substitution is not split either.
  - In shell tasks, `if <command> <verb>; then` is the usual way to test a result.
- **A play's `handlers:`.**
  - `runTasks` reads `pre_tasks`, `tasks` and `post_tasks` only, so a handler that runs a
    deployed command with a verb is never judged (probe: `handler-tool`).
  - 17 plays have `handlers:`. My reading of every `command` or `shell` in them found only
    third-party programs (`udevadm`, `bluetoothctl`, `systemctl`, `fc-cache`, `sysctl`,
    `pkill`).
- **Why these are misses.** Each is "an Ansible task that runs a command", the class's first
  part. The Scope decision table marks that part "yes", and the docs claim only the four
  prefixes. Nothing records these forms as left out, so the exclusion has no Part B sentence.
  Clause 3.3 Part B: "If they cannot, or are not sure, the exclusion is a [Suppression] and
  belongs to the [Owner] under section 4."
- **Effect in the tree: none found.** My search for these shapes before a deployed command or a
  path under `/usr/local/{bin,sbin,libexec}` or `.local/bin` found only
  `play-github-cli-multi.yml`:1486 (`if ! detected_alias=$(_git-account-helper detect ...)`).
  That line is shell text a `blockinfile` writes into a dotfile, so it is the wider class
  (issue #715), not an Ansible task's call.
- **To resolve:**
  - widen, with a fixture red first: skip the options of `sudo` and `env`, read a short list of
    wrappers to their command, take the word after a shell keyword, and read `handlers:` as
    tasks;
  - or record and refer what is left, with a `# LEFT-OUT:` record, a `QA.md` bullet and the
    section 4 bullet for each. A wrapper whose argument count cannot be known (`timeout` with
    options) is a candidate for a record, with the reason.

### N24. The record claims more than the rule does (REPORT)

- **The Scope decision table.** The row "an Ansible task that runs a command (`command`,
  `shell`, `raw`)" says **yes**. N23's forms show it is **partly**. The "this repository
  deploys" row also omits N22's forms.
- **Proof.** It says "The conformance reviewer reproduced every red and green run up to
  `e8ad78983`". The sixth review reproduced up to `74839ef19`, and this one up to `040154159`.
  This understates rather than overclaims, but it should be updated.
- **To resolve:** update the rows and sentences once N21 to N23 are settled. That includes the
  `QA.md` and package-doc sentence N21 quotes, if N21 is recorded rather than widened.

## What passed in this round

- Each widening since the sixth review is a separate red commit before its green: `42fc44d92` →
  `442f53447`, and `e38e2bdb8` → `040154159`. Both reds and both greens reproduce. The green
  through `scripts/qa-ansible.bash` has the rule loaded (pass line and `--help`).
- Neither green narrows the rule:
  - `442f53447` widens `vars` from `f.vars` to `scope.vars`, which holds every name `f.vars`
    held (own, `vars_files` and repository).
  - `040154159` turns the doubtful `remote_src` from left out to judged.
- The eleventh `# LEFT-OUT:` record (a `remote_src` the play sets true) is in the fixture, and
  the harness still requires at least ten.
- The report's Sweep and count is unchanged (23 instances, all fixed), and no new instance was
  found in the tree. That is consistent with qa-ansible passing at `040154159`.
- Apart from N24, the report's account of round 11 (Proof, Scope decision "Round 11",
  Permanence, Fixes, the sixth-review section) matches the commits.
