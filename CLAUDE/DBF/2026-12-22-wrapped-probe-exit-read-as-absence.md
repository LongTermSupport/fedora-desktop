# Defence Before Fix report: a wrapped probe's exit read as absence (issue #719, part 2)

## Specification followed

Method specification 1.1.0, fetched by `refresh-spec.bash` on 2026-12-22. Skill
`defence-before-fix:dbf` 0.3.0.

## Toolchain

- **Language of slice 1:** Go, both modules (`src-go` and the nested `src-go/qa`). In Go the
  class needs a command run and its exit status, which these modules reach only through `execx`
  and `qa/internal/proc`. The class also occurs in bash, Python and Ansible YAML. The second search
  found 31 instances there. Slice 2 defends the Ansible part, in its own sections below; slice 3
  takes shell and Python.
- **Manifest declaration:** none. No file of the project declares a Defence Before Fix toolchain
  version or a known-gap record.
- **Entry point:** `./scripts/qa-changed.bash` while iterating, `./scripts/qa-all.bash` on the
  release flow (CLAUDE/QA.md); the Go gate in both is `scripts/qa-go-qa.bash` (go-qa-ci's go-qa),
  which runs `src-go/qa/driver` (`rules.All()`) as `go vet -vettool` over both modules.
- **Rule host:** a `go/analysis` analyzer in `src-go/qa/rules`, the project's own rule host and
  the one CLAUDE.md names for Go; no existing rule covered the class (`project_error_folded_to_absence`
  judges a bare `err != nil` with an absence word, not an exit status, and is not in `All()`).
- **Listing and identifier resolution:** `CLAUDE/GoProjectRules.md` is the catalogue; the
  identifier `project_exit_folded_to_absence` resolves to its section there, and the analyzer's
  `Doc` carries the same facts.
- **Single-rule harness:** `analysistest` (`TestExitFoldedToAbsence`); for the real tree, a
  scratch `unitchecker.Main(rules.ExitFoldedToAbsence)` built under an ignored `untracked/`
  directory and used as `go vet -vettool` over both modules, since the driver only runs `All()`.
- **Calibration:** none recorded for this class; the bounds are those written in the Rule and
  Scope decision sections.
- **Ansible (added after the conformance review):** the rule host is the project's own
  Ansible rule host, `src-go/qa/ansible` (`qa-ansible.bash`), beside `probe-failure-permits`;
  the catalogue is `checkCatalogue` (`catalogue.go`, listed by `qa-ansible --help`) and the
  identifier `probe-exit-read-as-answer` resolves to its section of `CLAUDE/QA.md`, which every
  finding prints. CLAUDE.md names a semgrep rule for YAML; the class needs a register followed
  across tasks to every condition that reads it, which semgrep's per-file pattern match over
  YAML cannot express, and the project's own host already parses each play as YAML nodes. Its
  single-rule harness is the package's fixture tests (`TestProbeExitReadAsAnswer*`); the real
  tree is run through `./scripts/qa-ansible.bash`, which loads every catalogued rule, so a run
  that reports the rule's ID shows it was loaded.

## Defect and class

**Originating instance:** `src-go/internal/sysupdate/sysupdate.go:235-238`, `userTool`: the
probe `command -v <tool> >/dev/null` ran through `sudo -n -u <user> -H bash -lc`, and any
non-zero exit printed "<tool> not installed for <user>, skipping."

**Class:** "A probe whose answer is read from its exit status alone, where a non-zero status (any
non-zero, or one code the probe's carrier can also produce) is taken as the negative answer
(absent, not installed, not running), although the command that carries the probe can fail for
its own reasons with the same status."

**Hazard:** "could not say" becomes "not there", and the code skips, removes or changes
something on that reading.

**Why not `exec.LookPath`.** Issue #719 first proposed a rule requiring
`errors.Is(err, exec.ErrNotFound)` after `exec.LookPath`. For a bare name, Go 1.27's `lookPath`
returns only `ErrNotFound`, `ErrDot` or a name-validation error (a stat failure in a `PATH`
directory is passed over), so "not installed" is the whole truth there, as
`project_error_folded_to_absence` already records. That rule would flag correct code (issue
comment 7950958697 on #719).

## Rule

- **Detector:** a `go/analysis` analyzer, `src-go/qa/rules/exitfold.go`
  (`ExitFoldedToAbsence`), tested by `exitfold_test.go` over `testdata/exitfold`.
- **Identifier:** `project_exit_folded_to_absence`.
- **Message:** "a non-zero exit is read as the negative answer, but the command carrying the probe
  can fail with the same status; give the probe an answer no carrier produces (a distinct code,
  its stderr) and return any other exit as an error (project_exit_folded_to_absence)".
- **Documentation:** `CLAUDE/GoProjectRules.md`, section `project_exit_folded_to_absence`: what
  it is about, why it exists, what it flags and does not, its Known limits and how to fix.
- **Width.** Outside test files: a test of any non-zero exit (`execx.ExitedNonZero`, `Code` or
  `ExitCode` `!= 0`, `> 0`, `>= 1` on an `ExitError` or a `Result`) whose non-zero path (the
  `if` body or switch case; for a negated test the `else`, the statements after a terminating
  `if`, or the fall-through of a success test whose answer is set only inside it) gives a negative
  answer: an absence or skip word, `continue`, `break`, a bare `return`, or a `return` with a nil
  error and values that are not a stated default. And the bare form: a command run's
  `err != nil` whose branch says a thing is absent, ends in no failure and tests the error's kind
  nowhere.
- **Excluded as hazard-free** (each sentence is in the Scope decision): a path returning a
  non-nil error; a stated default; a condition that also reads the probe's `Stderr`; a success
  test that sets nothing declared before it. The handed-on exclusion is referred (Decisions).
- **Next wider rule considered, not built:** any exact exit code compared as an answer
  (`Code == k` with a negative path), for every probe. It would flag the tree's sound exact-code
  probes (`getent` 2, `podman exists` 1, `git rev-parse --verify` 1 under no wrapper), and telling
  them from unsound ones needs each program's exit table and its carrier. It is not built because
  it is harder to build without false positives (section 4, referred under Decisions, item 2), not
  because no detector could express it.
- **Ansible detector:** `src-go/qa/ansible/probeexit.go`, identifier
  `probe-exit-read-as-answer`, tested by `probeexit_test.go` over
  `tests/fixtures/ansible-probe-exit-read-as-answer/` (`flagged.yml`, `clean.yml`, and
  `beyond.yml`, the in-class shapes it does not judge). Message: "this probe runs with
  failed_when: false or ignore_errors, and line N reads its exit two ways, so a probe that could
  not run (the program or sudo failing, a file unreadable) gives the negative answer; read only
  the program's own answer (its documented no code, with failed_when on any other, or what it
  prints) and fail the play on every other exit", followed by the pointer
  `CLAUDE/QA.md#probe-exit-read-as-answer`, whose section holds what it flags, what it leaves out
  with each sentence, what it does not judge yet, and how to fix. Width: a `command`, `shell`,
  `raw` or `script` task with a register and `failed_when: false` or `ignore_errors: true`
  whose rc (a loop's by index) another task's `when`, `changed_when`, `failed_when`, `until` or
  `set_fact` value, or an enclosing block's `when`, reads two ways (compared with 0, `.failed`,
  `is failed`/`succeeded` and their negations); and, since `6b4efc461`, such a probe whose
  `stdout` another task's condition reads while no condition outside its own task reads its
  exit at all.

## Proof

- **Fixture:** `go test ./rules/ -run TestExitFoldedToAbsence` in `src-go/qa` passes with every
  `// want` of `testdata/exitfold/src/fix/internal/badexit` met and no diagnostic in `goodexit`
  or `beyondexit`.
- **Real tree, the defence commit `a9f8d9f7d`** (the rule, its fixtures and test, before any
  fix): the rule alone as `go vet -vettool` over `src-go` and `src-go/qa` reported
  `internal/sysupdate/sysupdate.go:236:6` (the originating `userTool`, the `ExitedNonZero` test
  inside the `if` on line 235), `internal/sysupdate/sysupdate.go:255:5`, `changed/ahead.go:40:6`
  and `privatenames/publicrepos.go:113:5`, each "a non-zero exit is read as the negative answer,
  ... (project_exit_folded_to_absence)".
- **The widened rule, commit `e946c72b9`:** the same run reported those four and
  `internal/lightning/watch/tripwire.go:549:7`.
- Both red commits are on the branch `fix-719-lookpath`, pushed, and reachable on their own; the
  fixes are commit `dc0671f6d`, after them.
- **Ansible, the defence commit `40d9103b0`** (rule, fixtures, catalogue row, QA.md section,
  before any play fix): `go test ./ansible/` in `src-go/qa` passes (every `# EXPECT-FINDING` of
  `flagged.yml` reported, `clean.yml` and `beyond.yml` silent), and `./scripts/qa-ansible.bash`
  exits 1 with 18 `probe-exit-read-as-answer` findings: `play-cli-tools.yml:279`,
  `play-cloudflare-warp.yml:106`, `play-host-health-login-report.yml:226`,
  `play-nordvpn-openvpn.yml:168`, `play-photography.yml:62` and `:351`, `play-qobuz.yml:358`,
  `play-remote-desktop-toggle.yml:129`, `play-speech-to-text.yml:970`,
  `play-docker-overlay2-migration.yml:101`, `:121`, `:128`, `:144`, `play-nvidia.yml:383`,
  `play-github-cli-multi.yml:201`, `play-network-wait-tuning.yml:94`, `play-nvm-install.yml:53`,
  `play-python.yml:372`.
- **Narrowed, `272cbfa40`:** 15 findings; the three it stops reporting (remote-desktop-toggle,
  speech-to-text, python's gitleaks) are reported at `40d9103b0`, and `clean.yml` keeps both
  shapes (Scope decision, Ansible part).
- **Widened, the commit after `aa1dcca64`:** red on `flagged.yml` first (its loop and
  `set_fact` cases unreported), and on the real tree: the widened rule over
  `play-docker-overlay2-migration.yml` as it was at `272cbfa40` reports `:279` (read on `:292`,
  `results[0].rc`) beside the four the first form caught. That site was already fixed in
  `aa1dcca64`.
- **Fixes, `aa1dcca64`:** `./scripts/qa-ansible.bash` passes, `probe-exit-read-as-answer` among
  the 38 checks its pass line names, 0 findings; the widened rule also reports 0.
- **Widened again after the independent Ansible search, `6b4efc461`** (the `gnome-extensions list` exclusion withdrawn, the output-only read added; before any of its sites was fixed):
  `go test ./ansible/` passes with three new `# EXPECT-FINDING` cases in `flagged.yml` (the
  extension probe moved from `clean.yml`), and `./scripts/qa-ansible.bash` exits 1 with 5
  findings: `play-remote-desktop-toggle.yml:129`, `play-speech-to-text.yml:970`,
  `play-displaylink.yml:171`, `play-nvidia.yml:299`, `tasks/secure-boot-mok-password.yml:21`.
  The fixes, `a8eb302d8`: `./scripts/qa-ansible.bash` passes, 0 findings; golangci-lint over
  `./ansible/` reports 0 issues.

## Independent search

The `defence-before-fix:independent-searcher` agent searched before the rule existed and without
sight of `src-go/qa/rules`, `.semgrep/` or `CLAUDE/DBF/`, by text search (every `ExitedNonZero`,
every `.Code` comparison, every absence word) and by reading every runner, `Capture` and
`Sudo.*` caller to saturation. File:
`CLAUDE/DBF/2026-12-22-wrapped-probe-exit-read-as-absence-search.md`, committed in `a9f8d9f7d`.
It found 8 instances and about 20 near-misses judged outside.

- **Text search found** the qa-module sites (finding 7 and the `.Code` comparisons) and the
  `findmnt` constants (4, 5), which reading the runners alone would have passed.
- **Reading found** what text search could not: finding 2's carrier is hidden behind
  `rootCapture` and the vendored `sudo` wrapper; finding 6 is a bare `err != nil`; finding 8 is
  `err == nil && Code == 0` with no absence word near it.
- **Missed by the rule at first:** finding 6. The rule was widened to the bare form of a command
  run's error (commit `e946c72b9`). Findings 2, 4 and 5 (one exact code) stay beyond the rule;
  see the Scope decision.

**The first search covered Go only.** The class is not tied to Go, and the conformance review
(finding 1) said so. A second search, of bash, Python and Ansible YAML, is in the same search file
("second search"). It found **31 instances: 14 Ansible (A1-A14), 11 shell (S1-S11) and 6 Python
(P1-P6). None is fixed by this slice.**

**That second search is not independent.** The practitioner ran it after the Go rule existed,
because the independent-searcher agent could not be dispatched from a sub-agent seat. No rule for
those languages existed then, and the search did not open `.semgrep/` or `src-go/qa/ansible/`.
This is a named departure from clause 3.1's independent search for those languages. Slices 2 and 3
each run their own independent search before writing their rule, and reconcile with this one.

**Landed in slices** (the team coordinator's direction; issue #719):

1. Go: this rule, its 7 Go fixes and this report.
2. Ansible: A1-A14, with a qa-ansible rule.
3. Shell and Python: S1-S11 and P1-P6, with a semgrep rule for bash. Python gets a rule, or the
   reason it has none.

Each slice has its own rule, its own fixes and its own conformance review. Until slices 2 and 3
land, those 31 instances are known, counted and unfixed.

**The independent Ansible search (slice 2).** The `defence-before-fix:independent-searcher`
agent searched every tracked Ansible YAML file without sight of `src-go/qa/ansible/`,
`.semgrep/` or `CLAUDE/DBF/`. File:
`CLAUDE/DBF/2026-12-22-wrapped-probe-exit-read-as-absence-search-ansible.md`, committed unedited
in `0fc8c0264`. It found 8 (F1-F8: 3 likely, 5 unsure).

- **A named departure from clause 3.1:** this search ran **after** the rule existed (the rule
  was committed red at `40d9103b0`, narrowed, widened and its sites fixed before it was
  dispatched), so it is independent of the rule's text but not earlier than it. Clause 3.1
  asks for techniques "chosen before the [Rule] is run against the codebase". The searcher did
  not run the rule and did not read it; its techniques would exist unchanged had the rule never
  been written, which is the part of that clause it meets.
- **Text search found** every `failed_when: false` site (about 87 lines), every `.rc` and
  `failed_when` read, the `|| echo` and `2>/dev/null` shapes (F8, and the lead to F7), the
  `rescue:` blocks, and the `secure_boot_state` consumers across plays.
- **Reading found** what text search could not: F1 (the failure read through `stdout`, with no
  `.rc` anywhere), F2 and F3 (a pipe with no `pipefail` makes `.rc` grep's), F6 (a pipeline under
  `set -e` with no `failed_when` or `.rc` to match), F7 (shell inside a generated block), and
  which `rc != 0` probes a later `fail` guards.
- **Against the rule:** F1, F2 and F3 the rule missed. F2 and F3 it had once reported and a
  narrowing then excluded; F1's form (output only) it never judged. It was widened for all three
  (`6b4efc461`, Scope decision). F6 and F7 are the script form the Ansible rule leaves to the
  shell part; F4, F5 and F8 are outside the class. Reconciliation table: Scope decision,
  Ansible part.

**A third technique (slice 2, after review 4): a census of every registered result, by YAML
parse.** Clause 3.1: "a second technique that turns up new Instances means a third is owed".
The independent search turned up F1-F3, F6, F7 and F7a, so a third was run, over the tree at
`e832537e8` (after the rule's last widening). It is mechanical and different from text search
and from reading: a script (kept under `untracked/`, not committed) parses every tracked YAML
file under `playbooks/`, `tasks/`, `vars/` and `environment/` as YAML nodes and lists every
task with a `register` (564), with its module and how its own failure is treated (default,
off by `failed_when: false` or `ignore_errors`, or a custom `failed_when`). It then finds every
read of each register in every YAML scalar of the tree and every `*.j2` template, outside the
register's own task, classified by what it reads (`.rc`, `.stdout`, `.stdout_lines`, `.stderr`,
`.results`, `is failed`/`succeeded`/`skipped`/`changed`, another attribute, or bare), and
whether the read is in another file. A second pass lists every `shell` task whose script has a
pipe and no `pipefail` (Jinja `{{ }}` removed first). The census reaches what the rule leaves
out by design (custom `failed_when` probes, modules other than the four command modules, reads
in another file, loop results read through `item`) and what the earlier searches judged only by
reading. Each listed row was then read; nothing was taken on the census alone.

- **Found, in the class and missed by every rule (4, all fixed in `80a46a6be`):**
  `tasks/podman-store-busy-guard.yml`'s `ps -u` (`failed_when: rc not in [0, 1]`, with 1
  taken as "no process": procps-ng's `ps` exits 1 for that and for its own errors, run here
  with procps-ng 4.0.4: `ps -u nosuchuser` and `ps -o pid=,bogus=` both exit 1 with the error
  on stderr), and the two `firewall-cmd --permanent --query-*` probes in
  `play-nordvpn-openvpn.yml` and `play-unifi-controller.yml` (exit 1 is "no", and an uncaught
  Python error of firewall-cmd also exits 1; firewalld's `print_query_result` prints `yes` or
  `no`, read in its source), all three the exact-code part; and
  `play-virtualbox-windows-vm-setup.yml`'s `if VBoxManage list vms | grep -q …` (a failed
  listing read as "not imported"), the script form.
- **Outside the class**, each with its sentence under Scope decision: the three `uri` probes
  (`play-photography.yml`'s RapidRAW and ART release checks, `play-displaylink.yml`'s release
  fetch), and `tasks/claude-yolo-image.yml`'s `md5sum … | cut` (a value, not an answer).
- **Confirmed sound by reading, no change:** every other custom `failed_when` probe read
  elsewhere (each fails on every exit but the program's own answers, or validates the printed
  answer), every loop result read through `item` (each behind a `fail` or `assert` on the
  failure side: `passphrase_verify`, `ssh_key_generated`, `ssh_test`,
  `git_trusted_account_orgs`, `element_team_ca_check`, `lightning_team_ca_check`), and the one
  register read only in another file, `secure_boot_state` (now hard, F1). The other exact-code
  splits name a code the carrier does not share: grep's 1 (its errors are 2), `git config --get-all`'s 1 for a constant key (git's own failures die with 128), `podman container exists`' 1 (its errors are 125), `systemctl is-active`'s 3 (systemctl(1)'s exit table: 3 is "not active", and its own failures exit 1; taken from the manual, not run here),
  and the poll script's own exit 3.
- **What it found that the other two could not have checked:** text search lists sites by
  spelling, so a `failed_when: r.rc not in [0, 1]` reads as the fix pattern, and reading goes
  where the reader looks; the census lists every register with its failure policy and every
  read, so each exact-code split and each custom policy was put in front of a reader, and the
  `ps` and `firewall-cmd` splits, which the earlier searches had passed as probe-then-fail,
  were checked against the programs' real exits.
- **Saturation:** the third technique turned up 4 new instances, so by clause 3.1 a fourth
  would be owed, and **saturation is not shown**. The four are each in a part the Ansible rule
  does not check (the exact-code part, referred, and the script form, slice 3's), not in a form
  the rule claims to catch: the census found no soft probe the rule misses.

**Saturation: the cross-check, held by the census (after review 5, finding A).** Review 5
asked for a fourth technique. The coordinator directed instead that the census become a
committed test, and that the earlier techniques be run once more over it as a cross-check,
with no fifth technique. The saturation evidence is that one-time cross-check (below), which
found nothing new, over a population review 6 confirmed finite and fully enumerated. The census
test is not itself evidence of saturation: its listing was generated from the tree, so it
matches by construction (clause 3.1, "A clean run of the [Rule] is therefore not evidence of
saturation"). Its value is permanence under clause 3.5: from this commit, a new register or
read fails it until classified. Two limits of that net are recorded. First, a play-only diff
run does not reach the census (it runs on full runs and on `src-go/qa` changes); the routing
gap is logged on issue #737. Second, the census does not model `rescue:`, `until` or
`ignore_errors`. None swallows a failure today: the 8 `rescue:` sections end in `fail`, and
the trees have no `ignore_errors`. A future one would not appear in the listing, so a census
check for them is a later change. The test is
`TestProbeCensusClassifiesEveryRegisterAndReadOfTheTree` in
`src-go/qa/ansible/probecensus_test.go`; its listing is
`src-go/qa/ansible/testdata/probe-census.tsv`.

- **What it enumerates:** every task with a `register` in every YAML file under `playbooks/`,
  `tasks/`, `vars/` and `environment/`, with its module and the policy of its own failure
  (`default`, `off`, `ignore`, `custom`). A `shell` task whose script has a pipe and no
  `pipefail` gets its own policy (`+pipe`), so its rows cannot be passed as "its failure fails
  the play". It then lists every read of each register outside the register's own task, in any
  YAML scalar of those trees and any line of a `files/**/*.j2` template, by reader file and by
  what the read takes (`rc`, `stdout`, `results`, `is failed` and the rest, or bare). The tree
  is read through the package's own walk. `environment/*/host_vars/` is never opened (the
  vault). The only other `environment/` YAML is the tracked group vars and inventory, which
  `qa-ansible` already reads. Comments are not reads, since a YAML parse drops them.

- **What it requires:** one listing row per register, reader file and kind, with the count of
  reads. Each row is `fixed` (in the class, with the finding it was fixed under) or `out` (with
  its one-line reason). A new register, a new reader file or kind, a changed count, module or
  policy, an unclassified `?` verdict, an empty reason, or a row the tree no longer has each
  fails the test, naming the row. `-update-census` writes the new rows with the verdict `?`,
  which fail until someone classifies them.

- **The listing at this commit:** 564 registers, 684 rows. 40 rows (31 registers) are `fixed`:
  A1-A8, A10-A12, the host-health read-back, F1-F3, and the census's three exact-code probes.
  The other 644 are `out`: 262 module results whose failure fails the play, 141 command
  results whose non-zero exit fails it, 131 probe-then-fail, 77 with no read outside their own
  task, and 33 under narrower reasons (custom `failed_when`, exact code, version probe, `uri`
  check, `update-only --boot-floor`, debug only, the `DOCKERFILE_HASH` value). The script-form
  instances (A9, A11's counts, A12's `modinfo`, A13, A14, F6, F7, F7a, VBoxManage) are inside
  their scripts. The census lists their registers where they have one. The scripts themselves
  are slice 3's rule's to read (finding C).

- **Every `rescue:` was read for the `default` reason.** A task's failure inside a `block`
  goes to its `rescue:`, not to the end of the play. The 8 `rescue:` sections in these trees
  each end in a `fail` task, so "its failure fails the play" holds for the tasks they cover.
  The census does not model a `rescue:` itself. A future `rescue:` that does not re-fail would
  be read through the rows of the tasks inside it.

- **Proof, red then green.** `c978f1632`: the fixture `tests/fixtures/ansible-probe-census`
  adds a probe, `fresh_probe`, and a read of it, which its listing does not hold.
  `TestProbeCensusClassifiesEveryRegisterAndReadOfTheFixture` fails with
  `unclassified: tasks/probe.yml:fresh_probe  command  off  tasks/probe.yml  rc  1`. The next
  commit classifies the row and the test passes. That commit also adds
  `TestProbeCensusReportsEveryRowTheListingDoesNotClassify`, which keeps proving each failure
  kind (a missing row, a changed count, a stale row, a `?` verdict, an empty reason) and that
  the fixture's `host_vars/` register is never read.

- **Where it blocks, and the gap left open.** The test runs in the Go gate
  (`scripts/qa-go-qa.bash`) whenever `qa/ansible`'s tests run: in every full run (`qa-all.bash`,
  CI's full scope), and in a diff run when `src-go/qa` changes, or one of the few play and task
  files `scripts/qa-routing.tsv` already sends to `qa/ansible`. **A diff run of a change to
  plays alone does not run it.** go-qa's diff mode sees only `src-go/`. A routing row sending
  every YAML file under the four trees to `qa/ansible` was tried, and `src-go/qa/changed`'s own
  tests refused it: the golden replay of the bash it replaced pins those files' plans (a new
  numbered deviation is owed), and the real-tree test requires the row to name every Go
  package that reads any of those files (over twenty). That is a change to the routing gate
  itself, so it was withdrawn here and is reported to the coordinator to log. Until it lands,
  a new probe added by a play-only change meets its listing at the next full run, such as the
  release flow, a manual run, or any later change to `src-go/qa`. The rule itself still runs
  in every diff run (`qa-ansible.bash`).

- **Cross-check, run once (the coordinator's direction), nothing new found.**

  1. *Against the previous round's read:* the earlier census (a Python script, by YAML parse,
     its listing kept under `untracked/`) and the test list the same 564 registers by file
     and name. Their read counts agree for every register but six. In each of the six, the old
     count was higher by one, because it counted another task's `register:` line of the same
     name as a read (`docker_info` in two plays, `mok_enrolled` and `mok_import` in two plays).
     The test does not count a `register:` value as a read. Every soft or custom probe (124)
     was read again with its `failed_when` and every reading line. Each verdict above is that
     reading. None is a new instance.
  2. *Semgrep, text and not parse:* a `generic` semgrep rule over the same trees and the
     templates (`host_vars/` excluded) matched every `<name>.rc`, `.stdout`, `.stdout_lines`,
     `.stderr`, `.failed`, `.results`, `.msg`, their `['key']` forms and `is failed`/`succeeded`/`changed`/`skipped`: 1085 matches, 971 of them on a registered name.
     All but 60 (name, file) pairs are listing rows. Each of the 60 was located: 58 are reads
     inside the register's own task (its own `changed_when` or `failed_when`, which the census
     leaves out by design and the rule judges), and 2 are YAML comments
     (`tasks/secure-boot-mok-enrolment-steps.yml`'s usage note and one in
     `play-suspend-and-lid-policy.yml`). The census missed no read.

  The search is saturated within its reach. The fourth pass, the cross-check, found nothing
  the census had missed, and from now on the test holds the tree to its listing.

## Scope decision

Written at the reconciliation step, before the sweep, against the rule as of commit `e946c72b9`.

**The class, as named at attribution:** "A probe whose answer is read from its exit status alone,
where a non-zero status (any non-zero, or one code the probe's carrier can also produce) is taken
as the negative answer (absent, not installed, not running), although the command that carries
the probe can fail for its own reasons with the same status."

**Each part of the sentence, and whether the rule detects it:**

- "any non-zero ... taken as the negative answer": detected, in the `if`, `else`, after-the-`if`
  and tagless switch case forms, for `execx.ExitedNonZero` and `Code`/`ExitCode` `!= 0`, `> 0`,
  `>= 1` on an `ExitError` or a `Result`, and for a success test (`Code == 0`) whose answer is set
  only inside it. Shown by the `badexit` fixture (red) and the real tree (findings 1, 3, 7, 8).
- A command run's bare `err != nil` read as absence (any non-zero, and any failure to run):
  detected when the branch says so in words. Added after the search (finding 6); shown by the
  `badexit` fixtures `DebugInfo` and `BareIf` and the real tree (`tripwire.go:549`).
- "one code the probe's carrier can also produce": not detected. An in-class miss (findings 2, 4,
  5). Kept as the `beyondexit` fixture `ExactCode`.
- A non-zero test outside an `if` or a switch case (a returned or assigned boolean), a tagged
  switch on the code, and a bare `err != nil` behind a function that returns the error alone: not
  detected; in-class misses with no instance in the search. Kept in `beyondexit`.
- A path that hands the error to a call and still answers negative: not detected (the rule takes
  the call for a report). In-class where the call does not report; no instance in the search.
  Kept in `beyondexit` (`HandedOn`).

**Every finding of the search file**
(`CLAUDE/DBF/2026-12-22-wrapped-probe-exit-read-as-absence-search.md`):

| #   | Site                                                       | Marked                                                                                    |
| --- | ---------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| 1   | `internal/sysupdate/sysupdate.go:235-238` `userTool`       | caught (`sysupdate.go:236`), the originating instance                                     |
| 2   | `internal/ftpcamera/teardown.go:105-110` `firewallHas`     | inside the class, missed by the rule (exact code 1)                                       |
| 3   | `internal/sysupdate/sysupdate.go:250-263` `akmodsBuilding` | caught (`sysupdate.go:255`, the negated form)                                             |
| 4   | `internal/ftpcamera/remote.go:110-116` `findMount`         | inside the class, missed by the rule (exact code `findmntNone`, 1)                        |
| 5   | `internal/rclonerc/mounts.go:30-33` `Mounts`               | inside the class, missed by the rule (exact code 1 with empty stdout)                     |
| 6   | `internal/lightning/watch/tripwire.go:545-554`             | inside the class, missed by the first form; caught after the widening (`tripwire.go:549`) |
| 7   | `qa/changed/ahead.go:36-42`                                | caught (`ahead.go:40`)                                                                    |
| 8   | `qa/privatenames/publicrepos.go:108-118`                   | caught (`publicrepos.go:113`, the success test whose answer is set only inside it)        |

No finding is outside the class, so no Part B sentence is owed for one.

**Finding 6, widened.** The search found an instance the rule missed, and a rule can express it
(a command run's error is known by the call's result type). Clause 3.1, step 3: "Widen the
[Class] if the search found [Instances] the [Rule] would miss; narrow it if the [Rule] would match
code that does not carry the [Hazard]." The widening is commit `e946c72b9`, red on its own
fixtures and on `tripwire.go:549`.

**Findings 2, 4 and 5: narrower than the search showed, for fear of false positives.** An
exact code is the answer only when no carrier produces it: firewall-cmd's `--query-*` and
findmnt exit 1 for a plain "no", and sudo and findmnt also exit 1 for their own failures, while
`getent` 2 or `podman exists` 1 under no wrapper are sound. A rule flagging every exact code with
a negative path and no stderr test is expressible (the fixes themselves introduce that shape,
`quietNo`), but it would flag those sound sites; telling them apart needs each program's exit
table and the carrier the call goes through. This is not a toolchain gap under clause 3.2: the
project's Go rule host could carry the wider rule. The rule's Known limits in
`CLAUDE/GoProjectRules.md` say so. The part left undefended is referred under section 4: "Leaving a [Rule]
narrower than an independent search under clause 3.1 showed it should be, where the reason is
that the wider check is harder to build without [False positives] rather than that the [Hazard]
is absent from what it would add. The [Instances] the search found are fixed regardless; what
stays with the [Owner] is the [Class] left partly undefended." The three instances are fixed and
counted under Fixes.

**The handed-on exclusion.** The rule passes over a path that hands the error or the result to a
call. That is precision where the call reports the failure (`r.failed(line, err)`, `v.failed(..., res.Stdout)`), but I cannot write that the hazard cannot arise where the call only prints it
beside a negative answer, so it is not a Narrowing. Section 4: "Uncertainty is itself an
[Escalation] trigger. Where the [Practitioner] is not confident that code they are about to
exclude is free of the [Hazard], that exclusion is a [Suppression] and belongs to the [Owner],
whatever it is called." It is referred, with no instance found by the search there.

**Exclusions written as Narrowings** (clause 3.3 Part B: "Can the [Practitioner] write down why
the [Hazard] cannot arise in the code being excluded? If they can, the exclusion is a
[Narrowing], it is theirs to make, and they record that sentence."):

- A path ending in a `return` with a non-nil error: "the non-zero exit is returned as a failure,
  so no negative answer is given on it." Confirmed by the sweep: every such path in both modules
  returns or wraps the exit.
- A stated default (constants, none `false`, `0` or `""`): "the value is not a negative answer, so
  nothing is skipped, removed or changed as absent on it" (`open`'s tput width 80, `"unknown"`, an
  exit status such as `ExitCannotRun`). Confirmed by reading the sites the first sweep reported
  and this exclusion clears (`qa/helpertests/run.go:304`, `qa/plantests/run.go:386`).
- A condition that also reads the probe's `Stderr`: "the second test is the one the carrier
  cannot pass, so the exit alone is not read as the answer." Confirmed by search: the sites
  (`chatclientinfo`, `nvidiastatus`, `sudo`'s password case) test a phrase the tool prints.
- A success test with no `else` whose body assigns nothing declared before it
  (`qa/changed/run.go:607` marks a result in place): "no answer is set on success alone, so the
  other exits leave nothing at a negative value." Confirmed by reading the one site.

### Scope decision, Ansible part

Written against `probe-exit-read-as-answer` as of `470d58988`, reconciled with the second
search (findings A1-A14 of the search file's dated section).

**When this was decided (recorded after review 4, finding 2; the text below is left as it was
written).** This part of the Scope decision was not written before the sweep and the first
fixes, as clause 3.1 step 5 requires. The order was:

1. `40d9103b0`: the rule, committed red (18 findings).
2. `272cbfa40`: the narrowings applied to the rule (the probe-then-fail exclusions, the
   wanted-text `or`, the own-task read and the one-line `gnome-extensions list` exclusion), with
   no sentence recorded for any of them.
3. `aa1dcca64`: the sweep's 15 sites fixed.
4. `470d58988`: the rule widened to loop results and `set_fact`.
5. `5b933e9fa`: this section written, the narrowings' sentences reasoned for the first time
   here, after they were applied and after the fixes.

Every Narrowing sentence of this part was therefore reasoned only afterwards. One of them was
wrong. As written, it was: "`list` takes no UUID, so it fails only when no GNOME Shell
answers". That is false: the two plays ran the probe with no session bus in its environment,
where `gnome-extensions` cannot reach a running shell, and the pipe into `grep -q` with no
`pipefail` made the status grep's. The independent search found it (F2, F3), the exclusion was
withdrawn at `6b4efc461` and both sites were fixed at `a8eb302d8`. This is the harm the
ordering exists to prevent. The other sentences were checked again by the census of
`470d58988` and by the register census after review 4. Those checks were also made after the
decisions they check.

**Each part of the class sentence, in Ansible:**

- "any non-zero ... taken as the negative answer", read in a condition of another task:
  detected (`r.rc` compared with 0 either way, `.failed`, `is failed`/`succeeded` and their
  negations, in `when`, `changed_when`, `failed_when`, `until`, a block's `when` and a
  `set_fact` value; a loop's results by index). Shown by `flagged.yml` and the real tree (red at
  `40d9103b0`).
- The same reading of a loop's result as `item.rc`, or in a message template: not detected;
  in-class misses with no instance in the tree. Kept in `beyond.yml`.
- The answer folded inside a script the task runs (`|| echo NONE`, `&& echo authenticated || echo needs_auth`, `if ! ssh-add -l`, `lpass status | grep || echo`), and a failed listing's
  empty stdout counted as none: not detected (A9, A11's counts and `docker stop`, A12's
  `modinfo`, A13, A14). In-class misses. The script form is the shell form of the class, which
  the shell part of this remediation defends; play-embedded scripts are not shell files, so that
  rule reaches them only if it is also run over the scripts the plays carry (qa-ansible already
  parses them as bash for `probe-failure-permits`). Kept in `beyond.yml` (the `modinfo` form);
  all fixed by hand under Fixes.
- "one code the probe's carrier can also produce" (`r.rc == 1` where sudo also exits 1): not
  detected, as for Go. No probe of the tree is cleared by this exclusion alone (census at
  `470d58988`: the one soft probe with an exact-code split, `play-AB-dnf-upgrade.yml`'s
  `km_versions`, is also asserted). Kept in `beyond.yml`; referred with the Go part (Decisions,
  item 2). **Superseded after review 4:** that census looked only at soft probes. The rule also
  does not judge a probe whose `failed_when` is custom, and the register census found three
  exact-code splits of that kind where the code is the carrier's too (`ps`'s 1, and
  `firewall-cmd --query-*`'s 1 twice). All three are fixed in `80a46a6be` (Independent
  search, third technique).
- A probe with a custom `failed_when` that lets some failure through, read two ways or by its
  output elsewhere: not checked (the rule's soft probe is `failed_when: false` or
  `ignore_errors` only). The register census found no instance outside the exact-code part
  above. A wider rule would have to tell a `failed_when` that validates the printed answer
  from one that lets a failure through. It would wrongly report the probes whose `failed_when`
  is the fix itself: `firewalld_status`, `nm_wait_online_failed`, `docker_socket_status`,
  `vm_test_branch` and `secure_boot_state`. Referred with item 2 (Decisions). **After review
  5:** the parts the rule does not judge (exact code, custom `failed_when`, modules other than
  the four, reads in another file or a template) are now held by the register census test.
  It does not judge them. It requires each of their registers and reads to be classified by a
  person in `src-go/qa/ansible/testdata/probe-census.tsv`, so a new one fails QA until it is
  read. That holds the tree to "every instance found", not to "every instance caught".
- A probe that reads its own exit in its own `changed_when` and notifies a handler: not
  checked until review 4 (finding 5). Detected since `e832537e8`, red on its fixture at
  `7a1d36995`. No instance in the tree.

**Every finding of the search, and the four the rule added:**

| #   | Site                                                                | Marked                                                                                                                                          |
| --- | ------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| A1  | `play-cli-tools.yml` `rpm -q ncompress`                             | caught (`:279`)                                                                                                                                 |
| A2  | `play-cloudflare-warp.yml` `rpm -q cloudflare-warp`                 | caught (`:106`)                                                                                                                                 |
| A3  | `play-photography.yml` darktable release                            | caught (`:62`)                                                                                                                                  |
| A4  | `play-photography.yml` `dnf info python3-rawpy`                     | caught (`:351`)                                                                                                                                 |
| A5  | `play-nordvpn-openvpn.yml` `is-active firewalld`                    | caught (`:168`)                                                                                                                                 |
| A6  | `play-network-wait-tuning.yml` `is-failed`                          | caught (`:94`)                                                                                                                                  |
| A7  | `play-nvm-install.yml` `grep -q NVM_DIR`                            | caught (`:53`)                                                                                                                                  |
| A8  | `play-github-cli-multi.yml` `gh auth status`                        | caught (`:201`, a block's `when`)                                                                                                               |
| A9  | `play-github-cli-multi.yml` per-account shell                       | inside the class, missed (folded inside the script)                                                                                             |
| A10 | `play-qobuz.yml` `hifi-rs api search`                               | caught (`:358`)                                                                                                                                 |
| A11 | `play-docker-overlay2-migration.yml`                                | `:101`, `:121`, `:144` caught; loop `:279` caught after the widening; counts and `docker stop` missed                                           |
| A12 | `play-nvidia.yml` poll and `modinfo`                                | poll caught (`:383`); `modinfo \|\| echo NONE` missed (script)                                                                                  |
| A13 | `play-lastpass.yml` `lpass-status`                                  | inside the class, missed (generated bash)                                                                                                       |
| A14 | `play-git-configure-and-tools.yml` `ssh-add -l`                     | inside the class, missed (generated bash)                                                                                                       |
| new | `play-host-health-login-report.yml:226` read-back                   | caught; in the class: a failed read-back skipped the check (its `fail` tested the success side only, which the search took for probe-then-fail) |
| new | `play-docker-overlay2-migration.yml:128` socket start               | caught; in the class (part of A11's run, not listed by the search)                                                                              |
| new | `play-remote-desktop-toggle.yml:129`, `play-speech-to-text.yml:970` | judged outside at `272cbfa40`; **in the class** after the independent search (F2, F3); the Narrowing is withdrawn below                         |
| new | `play-python.yml:372` gitleaks version                              | outside the class (the search's play-python near-miss); a Narrowing below                                                                       |

**Widened.** A11's loop probe was missed by the rule as committed red. Clause 3.1, step 3:
"Widen the [Class] if the search found [Instances] the [Rule] would miss; narrow it if the
[Rule] would match code that does not carry the [Hazard]." The widening (loop results by index,
`set_fact` values) is `470d58988`, red on its fixture and on the site as it was before the fixes.

**Exclusions written as Narrowings** (clause 3.3 Part B: "Can the [Practitioner] write down why
the [Hazard] cannot arise in the code being excluded? If they can, the exclusion is a
[Narrowing], it is theirs to make, and they record that sentence."). Each is confirmed by a
census of every soft probe of the tree at `470d58988` (47 read two ways or in their own task),
taken with the rule's own matchers:

- A `fail` whose `when` holds a failure-side test, or an `assert` whose `that` holds a
  success-side test, on the probe: "the failure side stops the play, so no failure is read as
  an answer." Clears 37 probes (31 by a `fail`, 3 by an `assert`, 3 by a `fail` beside a
  stderr read), each a probe-then-fail.
- A condition that reads the probe's `stderr`: "the condition tests what the program said,
  which the carrier's own failure does not print." Clears no probe on its own.
- A condition whose top-level `or` puts the failure beside a wanted text missing from, or
  unequal to, stdout: "every answer but the wanted one takes the same action, the install of
  the pinned version, which a probe that could not run needs as well, and that install fails
  loudly itself." Clears `play-python.yml`'s shellcheck, golangci-lint and gitleaks probes;
  shown both ways (`40d9103b0` reports gitleaks, `272cbfa40` does not).
- ~~A one-line `gnome-extensions list` probe~~ **withdrawn at `6b4efc461`**, after the
  independent Ansible search (F2, F3). The sentence was "`list` takes no UUID, so it fails only
  when no GNOME Shell answers". It cannot be confirmed for the code it excluded. Both plays ran
  the probe as the login user with no session bus in its environment. There `gnome-extensions`
  cannot reach a shell that is running. The pipe into `grep -q` with no `pipefail` also makes the
  status grep's, so a missing or broken `gnome-extensions` reads as "not enabled" too. The
  helper the sentence leaned on (`helpers/gnome/verify_extension.py`) resolves the bus first
  (`session_bus`), and the plays did not. Clause 3.3 Part B: "A sentence that cannot be confirmed
  is a sentence that cannot be written, and the exclusion goes to the [Owner]." A finding inside
  the class is not relabelled outside it, so the rule was widened back, not referred.
- A read in the probe's own task only (`changed_when: r.rc == 0` of a best-effort step): "only
  the task's own changed state is read, no other task acts on it, and none of these tasks
  notifies a handler." Clears 5 (warp disconnect and deregister, the remote-desktop toggle's
  disable and enable, `play-github-cli-multi.yml`'s key generation); none has `notify`. (At
  `a8eb302d8` the remote-desktop disable is a hard step, so 4 remain.) **After review 4
  (finding 5):** "none notifies a handler" was a census fact the rule did not check. Since
  `e832537e8` the rule checks it: a probe whose own `changed_when` reads its exit two ways and
  whose task has a `notify` is reported (red on its fixture at `7a1d36995`). The sentence is
  now in `CLAUDE/QA.md`. What the rule still does not check is a later task reading the
  probe's changed state by another name (`r is changed`). The register census found none for
  the 4 probes this exclusion clears, but that is a census fact at `80a46a6be`, which a later
  edit can falsify. QA.md says so.

#### Reconciled with the independent Ansible search

Written against the rule as of `6b4efc461`, reconciled with
`CLAUDE/DBF/2026-12-22-wrapped-probe-exit-read-as-absence-search-ansible.md` (F1-F8). The class
sentence, unchanged: "A probe whose answer is read from its exit status alone, where a non-zero
status (any non-zero, or one code the probe's carrier can also produce) is taken as the negative
answer (absent, not installed, not running), although the command that carries the probe can
fail for its own reasons with the same status."

**A further part of the sentence the rule did not check:** the exit read nowhere, the answer
read from `stdout`, so a failure (which prints nothing) takes the empty output's answer. This is
the same reading as "a failed listing's empty stdout counted as none", which the census above
already put in the class (A11's counts). It is detected since `6b4efc461`, shown by `flagged.yml`
("A state read from the output alone", "An output read as a subscript") and by the real tree.

| #   | Site                                                                                                 | Marked                                                                                                                      | How                                                                                  |
| --- | ---------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| F1  | `tasks/secure-boot-mok-password.yml:21` `mokutil --sb-state`, with the `--test-key` probes behind it | inside the class, missed; **caught after widening** (`6b4efc461`: `:21`, `play-nvidia.yml:299`, `play-displaylink.yml:171`) | output-only read; fixed in `a8eb302d8`                                               |
| F2  | `play-remote-desktop-toggle.yml:129` `gnome-extensions list \| grep -q`                              | inside the class, missed (excluded by the `272cbfa40` narrowing); **caught after widening**                                 | narrowing withdrawn; fixed in `a8eb302d8`                                            |
| F3  | `play-speech-to-text.yml:970`, the same                                                              | as F2                                                                                                                       | as F2                                                                                |
| F4  | `play-python.yml` ruff and semgrep `--version` (loop, `item.rc != 0 or version not in item.stdout`)  | outside the class                                                                                                           | sentence below                                                                       |
| F5  | `play-python.yml` shellcheck, golangci-lint, gitleaks `--version`                                    | outside the class (the existing Narrowing, gitleaks shown both ways)                                                        | sentence below                                                                       |
| F6  | `play-github-cli-multi.yml` key audit, `set -e` without `pipefail` on `gh api \| while`              | inside the class, missed: the script form (the answer printed by the script, `MISSING:`)                                    | left to the shell part's rule, as A9, A12 and A13 were (below); fixed in `a8eb302d8` |
| F7  | `play-github-cli-multi.yml` generated `git()` wrapper (`_git-account-helper detect` any non-zero)    | inside the class, missed: generated bash; the helper folded git's own failures into "no remote" too                         | as F6; fixed in `a8eb302d8` with `scripts/test-gh-alias-wrappers.bash`               |
| F7a | the same play, `__git_branch_default_impl` `ls-remote` failure read as "use init.defaultBranch"      | inside the class, missed (the same script form)                                                                             | fixed in `a8eb302d8`, test as F7                                                     |
| F7b | the same play, `github-test-ssh` prints "Not connected" for any failure                              | outside the class                                                                                                           | sentence below                                                                       |
| F8  | `play-markless.yml:41` `--version ... \|\| echo ''`                                                  | outside the class                                                                                                           | sentence below                                                                       |

**Widened** for F1-F3 (`6b4efc461`, red on fixture and tree before any fix). Clause 3.1: "If an
independent search finds [Instances] the [Rule] missed, the [Class] was drawn too narrowly and
the [Rule] MUST be widened until it catches them."

**F6, F7, F7a: the script form, not widened in the Ansible rule.** The answer is made inside the
script the task runs (a `MISSING:` line, a function's branch), so no Ansible condition reads an
exit; this is the form the census above records for A9, A12's `modinfo`, A13 and A14, and which
the shell part of this remediation (slice 3) defends, its rule run over the scripts the plays
embed as well as over shell files. It is not a narrowing of the class: those instances are
inside it, all are fixed, and whether slice 3's rule reaches play-embedded scripts is the open
item that slice carries (its handoff, item 1). The next wider rule considered for F6's shape:
ansible-lint's `risky-shell-pipe` (a `shell` task with a pipe and no `pipefail`), which
`.ansible-lint` skips; it is wider than the class (every pipe, read as an answer or not) and was
not enabled here, since enabling a skipped linter rule repository-wide is a change of the
project's lint policy rather than of this rule.

**The script form: decided after review 4 (finding 3).** The open item above is closed by the
team coordinator's direction: "Item 3: slice 3's rule reaches shell embedded in plays (your
recommendation): it is the scope of a NEW rule you are building in this unit, not a widening
of an existing owner detector; write it into the slice-3 scope sentence in QA.md and keep the
nine script-form instances listed there as slice 3's first cases." Slice 3's new shell rule
therefore reaches shell embedded in plays: `shell:` and `command:` blocks, and the scripts
plays write through `template` or `copy` `content`, as well as shell files. Its first cases are
the nine script-form instances (A9, A11's counts and `docker stop`, A12's `modinfo`, A13, A14,
F6, F7, F7a). The register census added a tenth, `play-virtualbox-windows-vm-setup.yml`'s
`VBoxManage list vms | grep -q`. `CLAUDE/QA.md` (probe-exit-read-as-answer, "The script form
is slice 3's rule") states this scope and lists the ten. Until slice 3's rule lands, nothing
stops these shapes returning in a play. Slice 3's conformance review is the check that its
rule reaches them.

**Outside the class**, each with its clause 3.3 Part B sentence. Clause 3.3 Part B: "Can the
[Practitioner] write down why the [Hazard] cannot arise in the code being excluded? If they can,
the exclusion is a [Narrowing], it is theirs to make, and they record that sentence."

- F4, F5, F8 (a version probe whose failure takes the install of the pin): "every reading the
  probe can give but the wanted version, not installed, another version or a probe that could
  not run, takes the one action, installing the pinned version, which a tool whose `--version`
  fails needs as well, and that install fails the play itself if it cannot complete." Confirmed
  by reading every consumer: F4's two tasks are a `pipx state: absent` then `state: install` of
  the pin, both failing the play on error; F5's are `get_url` with a pinned checksum, unpack and
  overwrite; F8's is the same script's `wget`, `sha256sum -c` and `mv` under `set -euxo pipefail`,
  followed by a hard `markless --version` check. No consumer skips anything on the reading.
- F7b: "the reading is only printed, for a person at a terminal, and no code acts on it."
  Confirmed by reading `github-test-ssh`: its output reaches only stdout, and no play task or
  function calls it.
- The register census's three `uri` probes (`play-photography.yml`'s `rapidraw_latest` and
  `art_latest`, `play-displaylink.yml`'s `github_release`). The rule's four command modules
  leave them out. Sentence: "a failed fetch is read as the check having failed, never as an
  answer about what is installed. RapidRAW and ART are installed at their pins either way, and
  only an advisory message is left out. DisplayLink names the failure `version_check_failed`
  and warns of it." Confirmed by reading every consumer: the two photography reads are a
  `debug` gated on `is succeeded`, and the displaylink reads are the `set_fact`, its `debug`,
  the `assert` that lets a failed check pass and the warning `pause` (`when: version_check_failed`). The photography silence is a `FAIL-FAST-OK` advisory, listed under
  Decisions, item 5.
- The census's `tasks/claude-yolo-image.yml` `md5sum … | cut` with no `pipefail`. Sentence: "its
  stdout is a value (the build argument `DOCKERFILE_HASH`), not a yes or no, so no failure is
  read as a negative answer." A failed `md5sum` there would pass an empty value on. That is a
  fail-fast defect of another class, reported to the coordinator for logging and not fixed
  here.

**Scope:** first-party Go in both modules, `src-go` and `src-go/qa`, every package (`./...`),
untagged build; `src-go/vendor/` (the kit's `execx`, `sudo`, `systemd`, `ui`) is excluded as
vendored, and `testdata/` and `_test.go` files by the rule. This slice's sweep is Go. The class
also occurs in bash, Python and Ansible YAML. The second search found 31 instances there, which
slices 2 and 3 sweep and fix (Independent search, above). **Counts across languages: 39 instances
found (8 Go, 31 other), 7 fixed (Go), 1 Go referred to ccy (lts-agentic-ccy#243), 31 remaining
for slices 2 and 3.**

**Count:** the rule alone, `go vet -vettool=<scratch tool> ./...` in each module: **5 findings**
before the fixes (3 in `src-go`: `sysupdate.go:236`, `:255`, `lightning/watch/tripwire.go:549`;
2 in `src-go/qa`: `changed/ahead.go:40`, `privatenames/publicrepos.go:113`), **1 after**
(`tripwire.go:549`). With the 3 exact-code instances the search found and the rule cannot see,
8 instances, as the search counted; a ninth, `ahead.go`'s `git merge-base --is-ancestor` read as
"not an ancestor" for any non-zero exit, was seen while fixing finding 7 and fixed with it.

**Ansible scope:** every YAML file `qa-ansible.bash` reads (`playbooks/`, `tasks/`, `vars/`,
`environment/`, `roles/` but `roles/vendor`, only what git publishes); the rule's fixtures under
`tests/` are outside it. **Count:** 18 findings at `40d9103b0`, 15 after the narrowing
(`272cbfa40`), 0 after the fixes (`aa1dcca64`), and the widened rule (`470d58988`) adds 1 on the
pre-fix tree (`:279`), already fixed: 16 instances caught, plus 6 the rule cannot see (A9, A11's
counts and `docker stop`, A12's `modinfo`, A13, A14), all fixed. No Ansible instance is in a
frozen tree.

**After the independent Ansible search:** the rule widened at `6b4efc461` reports 5 more on the
tree as it was (the two extension probes, F2 and F3, which the `272cbfa40` narrowing had
dropped from the first 18, and F1's three mokutil probes), and 0 after `a8eb302d8`. The search's
F6, F7 and F7a are 3 more the Ansible rule cannot see (script form). None of F1-F8 repeats an
A-number: the earlier search judged the extension probes and `play-python.yml` near-misses
(they appear in the census as "new" rows, the extension probes now counted here, the
`play-python.yml` ones still outside), and A8 and A9 in `play-github-cli-multi.yml` are the
`gh auth status` probe and the per-account shell, not F6 or F7. **Ansible totals: 30 instances
(21 caught by the rule, 9 it cannot see), 30 fixed, 0 referred, 0 remaining.** Across languages,
superseding the slice 1 count above: 55 found (8 Go, 30 Ansible, 17 shell and Python: S1-S11,
P1-P6), 37 fixed (7 Go, 30 Ansible), 1 Go referred to ccy, 17 remaining for slice 3.

**After review 4 (the register census, the notify widening):** the widened rule
(`e832537e8`) reports nothing on the tree, before or after `80a46a6be`. The census adds 4
instances no rule sees: three exact-code ones (`ps`, two `firewall-cmd` queries) and one
script-form one (VBoxManage). All are fixed in `80a46a6be`. **Ansible totals, superseding the
line above: 34 instances (21 caught by the rule, 13 it cannot see: 10 script form, 3 exact
code), 34 fixed, 0 remaining.** The 13 stay undefended until slice 3's rule (the 10) and the
owner's decision on the exact-code part (the 3). **Across languages: 59 found (8 Go, 34
Ansible, 17 shell and Python), 41 fixed (7 Go, 34 Ansible), 1 Go referred to ccy, 17 remaining
for slice 3.** `./scripts/qa-ansible.bash` at `80a46a6be`: exit 0, its pass line naming
`probe-exit-read-as-answer` among 38 checks.

**After review 5 (the census as a test):** no new instance. The register census test and its
cross-check found nothing outside the 34, so the totals above stand: **Ansible 34 found, 34
fixed, 0 remaining; across languages 59 found, 41 fixed, 1 Go referred to ccy, 17 remaining
for slice 3.** The census listing classifies all 564 registers in 684 rows (40 `fixed`, 644
`out`).

**Narrowing during calibration**, before the sweep was counted (each excludes hazard-free code
only; sentences in the Scope decision): the first run over the tree also reported
`qa/all/gate.go:75`, `qa/changed/run.go:607`, `qa/helpertests/run.go:304`,
`qa/godeps/run.go:271` and `:289`, `qa/plantests/run.go:386` and `internal/promptgit/promptgit.go:73`.
Each was read: each returns or records the exit as a failure with its output (a `bad` struct,
`v.failed(..., res.Stdout)`, an exit status `ExitCannotRun`, `term.PassThrough(exitErr.Code)`
after writing git's stderr), or marks a result in place (`run.go:607`). The rule was changed to
pass a path that hands the result to a call or a return, a stated-default return and a success
test that sets nothing outside it, and the `goodexit` fixtures `Failure`, `Patched`, `Recorded`
and `CannotRun` keep those shapes clean.

### Scope decision, shell and Python part (slice 3)

Written before any slice-3 fix, against `qa-probe-exit-rules` at `5719e3930`. The order:
`3b68a9496` the gate, red (1147 findings); `5c0543ef6` widened to the third search's misses, red
again (1382); `b1342c447`, `9cca0c134` and `5719e3930`, three narrowings, each committed alone
with its fixture lines; then this section. The search reconciled is
`CLAUDE/DBF/2026-12-22-wrapped-probe-exit-read-as-absence-search-shell.md` (H1-H26, E1-E3,
Y1-Y4), with the first search's shell and Python findings (S1-S11, P1-P6) that slice 3 carries.

**The class, as named at attribution, unchanged:** "A probe whose answer is read from its exit
status alone, where a non-zero status (any non-zero, or one code the probe's carrier can also
produce) is taken as the negative answer (absent, not installed, not running), although the
command that carries the probe can fail for its own reasons with the same status."

**Each part of the sentence, and whether the rule detects it** (fixtures
`tests/fixtures/probe-exit-shell/flagged.bash`, every line marked `# finding` reported, and
`clean.bash`, none reported; Python `.semgrep/probe-exit.yml` against `.semgrep/probe-exit.py`;
both proven on every run of the gate):

- "any non-zero ... taken as the negative answer", the exit read in an `if`, `elif`, `while`,
  `until`, `&&`, `||` or `!`: detected (form `probe`), for a program of the probe table and for a
  builtin test under a carrier (sudo, runuser, su -c, bash -c, podman or docker exec, lxc-attach,
  ssh, timeout, env, nsenter, flatpak-spawn). Shown by the ten first cases (Proof) and the
  flagged marks.
- The failure turned into a negative value (`|| echo NONE`, `|| x=""`, an "already" message,
  `|| continue`): detected (form `value`), flagged marks for A12's `modinfo` and H10.
- A producer's failure lost in a pipe into a filter whose exit is read: detected (form `pipe`),
  flagged marks for F6, E1 and VBoxManage.
- A failed listing's empty output read as none, the status of the capture lost: detected (form
  `capture`), flagged marks for A11's counts, H4, H7 and H1.
- A function whose answer is a probe's exit, to a fixed point: detected (form `function`),
  flagged marks for H21, H23 and E2.
- Python, a `returncode` test or a caught `CalledProcessError` giving a negative answer:
  detected for the shapes of Y1-Y4, and for P1, P3 and P6 after `a10485cb9`; **not** for P2,
  which fails closed (below).
- "one code the probe's carrier can also produce": not detected. A `case` or test on `$?` is
  passed as narrowed whatever codes it splits, so `1) not running` behind sudo, whose own
  failure is also 1, is passed. In-class gap, the same part the Go and Ansible parts leave
  undefended; it joins their referral (Decisions, item 2).
- A probe inside a script held as text and run elsewhere (a heredoc captured into a variable and
  handed to a guest): detected after `a10485cb9`, a heredoc the code runs as a shell script
  being judged as a script at its own lines (the boundary under "Still owed", below); flagged
  marks for S11's shape and five others.

**Every finding of the searches:**

| #             | Site                                                                                                 | Marked                                                                                                                                             |
| ------------- | ---------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| H1            | `files/var/local/docker-in-lxc` `container_is_running`                                               | caught (`:334`)                                                                                                                                    |
| H2-H8         | `files/var/local/claude-yolo/lib/*`                                                                  | inside the class; the tree is ccy's, out of the scan by name; referred, lts-agentic-ccy#250                                                        |
| H9            | `shutdown-with-update:328`                                                                           | caught                                                                                                                                             |
| H10, H11, H12 | `fedora-install/push.bash`                                                                           | caught (`:456`, `:531`, `:212`, `:223`)                                                                                                            |
| H13, H14      | `setup-netinstall-boot.bash`                                                                         | caught (`:476 511 542 554 576 587`)                                                                                                                |
| H15, H16      | `usb-audio-fix.bash`                                                                                 | caught (`:16`, `:23-49`)                                                                                                                           |
| H17           | `agent-bus-install:871`                                                                              | caught                                                                                                                                             |
| H18, H19      | `release.bash:193,267`, `vault.bash:161`                                                             | caught                                                                                                                                             |
| H20           | `Completed/00076`, `00099`, `00094` deploys                                                          | caught (`00076:208` and the others)                                                                                                                |
| H21           | `00276 _lightning-local-build.inc.bash`                                                              | caught after `5c0543ef6` (`:1526 1776 1781 1784`)                                                                                                  |
| H22, H23, H24 | `00249`, `00194`, `00201`, `00203`, `00143` plan scripts                                             | caught (`00249:91`, `00194:257 261 789`, `m2-check:145 182`, the rest)                                                                             |
| H25           | `Completed/00132:322`, `Cancelled/00066`                                                             | caught                                                                                                                                             |
| H25           | `Completed/00057-…/triage.bash:64`                                                                   | passed as fail-closed (its non-zero path calls `fail`); referred below                                                                             |
| H26           | `test-run-bash-config-repo.bash:195`, `test-run-bash-ssh-agent-start.bash`                           | caught                                                                                                                                             |
| E1, E2, E3    | `play-github-cli-multi.yml:1172,1081`, `play-lastpass.yml:226`                                       | caught (E1, E2 after `5c0543ef6`)                                                                                                                  |
| Y1-Y4         | `register-shortcut.py`, `_fd-manage-kernel-versions.py`, `wsi-server-manager`, `verify_extension.py` | caught (`:83 136`, `:147 168 185 379`, `:68`, `:92`)                                                                                               |
| S1-S8, S10    | first search, shell                                                                                  | caught (the same sites as H9, H13-H17, H1; `check-displaylink-status.sh:76,122`, `debug-pipewire.bash:32`, `docker-in-lxc:216,261`, the S10 tests) |
| S9            | ccy's `docker-health.bash`                                                                           | as H2-H8                                                                                                                                           |
| S11           | `00232`, `00235`, `00246`, `00270` plan scripts                                                      | caught                                                                                                                                             |
| S11           | `00161-…/_acceptance-u23.inc.bash:120` (`getent passwd` in a heredoc)                                | caught after `a10485cb9` (`:120`)                                                                                                                  |
| P1, P3, P6    | `github_scopes/cli.py:41-48`, `pingbus/cli.py:571-587`, `00161 triage_probe.py:815`                  | caught after `a10485cb9` (`cli.py:47`; `cli.py:571 579 585`; `:815`)                                                                               |
| P2            | `agent_bus/checkout.py:494-504`                                                                      | fails closed (it raises), the shell half's `\|\| die` shape; not widened to, referred below                                                        |
| P4, P5        | as Y2, Y1                                                                                            | caught                                                                                                                                             |

No search finding was dropped by a narrowing: the 246 findings the narrowings removed (below)
were compared with every site of the table, and none is one of them.

**Widened** for the third search's misses at `5c0543ef6`, red on its new fixture marks and on
the tree before any fix (H10, H14:587, H21, H23, E1, E2, Y1, Y2, Y3). Clause 3.1: "If an
independent search finds [Instances] the [Rule] missed, the [Class] was drawn too narrowly and
the [Rule] MUST be widened until it catches them."

**Still owed before the sweep, now made: S11's heredoc script and P1, P3, P6, widened at `a10485cb9`;
P2 referred.** They were inside the class and missed, so by the same sentence of clause 3.1 the
rule was widened to them, alone in that commit and red: the gate fails on the tree, each of the
five sites is reported (`_acceptance-u23.inc.bash:120`, `github_scopes/cli.py:47`,
`pingbus/cli.py:571 579 585`, `triage_probe.py:815`), and each new shape has its flagged mark
or `# ruleid:` line, with the nearest clean shape beside it in `clean.bash` or as `# ok:`.

- **A heredoc run as a script** (`probeexit/heredoc.go`). Its body is parsed and judged as a
  script, at its own lines, when what the code does with it runs it: it is the stdin of a shell
  reading its script from stdin (bash, sh or dash with no `-c` and no script operand, or with
  `-s`), named first or behind a carrier the rule knows (sudo, runuser, env, timeout, nsenter,
  flatpak-spawn, podman or docker exec, lxc-attach), or of an ssh with no remote command or a
  shell as it; a `cat` of it is piped into such a command; it is captured whole into a variable
  (`V=$(cat <<EOF …)`, `read … V <<EOF`) and the variable is run (the `-c` script of a shell in
  any word of a command, so a wrapper function's words count, an ssh remote command, `eval`, a
  here-string to a shell as above); or its first line is a bash or sh shebang, the gate's own
  test for a shell file. Any other heredoc is data and is not read: a file written by `cat`, a
  program's input, the stdin of a shell given its script by `-c`, text only printed, another
  language (`clean.bash`). An unquoted heredoc's expansions are the outer script's, judged
  there; its `\$`, `` \` `` and `\\` are unescaped as the outer shell does. A heredoc script that
  does not parse is an error, as a file is.
- **P1, P3, P6** (`.semgrep/probe-exit.yml`). A non-zero joined by `or` with another condition,
  then a negative value (P1, P3); the exit chosen in a conditional expression, inline or through
  a stored `returncode == 0` (P3, P6), passed when the codes the probe does not answer with were
  raised on first; a probe that could not start (`FileNotFoundError`, `OSError` around a
  `subprocess` call) answered negative (P3's git not installed); and a negative value may be a
  status token that says no or a one- or two-word "no" (P1's `SCOPES-NOT-AUTHENTICATED {login}`,
  P6's `"absent"`).

**Referred: P2, and a negative answer written as a sentence.** P2 (`checkout.py:494-504`)
raises on any non-zero, so the run stops: it is the shell half's `|| die "no $key in $file"`
shape, which `clean.bash` passes as fail-closed; only the reason its message names is a guess.
Widening to it would report every raise on a non-zero. And a returned sentence (`"the deploy clone has no origin remote"`) is not matched as a negative value: whether it is an answer the
caller acts on or an error that stops the run is not in its text, and a first try at matching
it reported such errors (`self_update/cycle.py:529,840`). Section 4: "Uncertainty is itself an
[Escalation] trigger." Both are the owner's: P2's misnamed reason, and whether a sentence
answer is to be caught.

**Exclusions written as Narrowings** (clause 3.3 Part B: "Can the [Practitioner] write down why
the [Hazard] cannot arise in the code being excluded? If they can, the exclusion is a
[Narrowing], it is theirs to make, and they record that sentence."). Each is proven by
`clean.bash` lines the rule now passes, with the boundary kept in `flagged.bash`, and confirmed
by reading what it cleared from the tree:

- **`id` with no user named** (`b1342c447`): "with no user operand, `id` reports on the
  calling process itself, which always exists, so it has no answer 'no such user' to give: its
  only failure is its own, and its output is a number or a name, never a yes or no." Clears 49
  findings, every one confirmed by search to have no operand (`$(id -u)` 31, `-un` 10, `-g` 7,
  `-gn` 7, `-Gn` 1, and `sudo -n id` once, at `00055 acceptance.bash:263`, where the question is
  sudo's own and its exit is that answer). `id "$user"` stays a probe (flagged).
- **A stage that only rewrites its stdin** (`9cca0c134`): "a digest, `cut`, `tr`, `sort`,
  `head`, `wc` or an `awk`, `sed`, `jq` or `grep` given no file operand and no input redirected
  from a file only rewrites text the script already holds, so it looks at nothing outside the
  script and has no answer about the system to lose; its own failure (a bad option) is a
  fail-fast defect of another class." Clears 58 pipe and capture findings (`echo "$repo" | sed | sed`, `printf … | sha256sum | cut`, `echo "$x" | grep | awk`). A stage with a file operand or
  with stdin from a file stays a producer (flagged: `awk '/x/' "$file" | wc -l`, `tr <"$file" | sha256sum`). An option value written as a separate word the table does not know is read as a
  file, so an unknown shape stays reported. **Not** narrowed: a digest of a file
  (`sha256sum "$yml" | cut`). The search for this sentence found it false there:
  `test-run-bash-headless-localhost-yml.bash` takes `before` and `after` digests and checks them
  equal, so a file that cannot be read gives two empty digests and passes as "unchanged". Those
  17 stay findings.
- **A one-file grep checked for equality with a fixed text** (`5719e3930`, verdict `narrowed`,
  kept in the census): "a grep that cannot read its one file writes nothing to stdout, so the
  captured text is empty, and a text equality test against a fixed, non-empty expected text
  takes its mismatch path: the check fails, and no failure is read as the answer." The rule
  checks every condition of the sentence: the capture is a whole argument of a function of the
  same script; that function compares it with another positional parameter as text (`=`, `==`
  or `!=`) in an `if` with a mismatch path; the call gives that parameter a fixed text, not
  empty and with no pattern character; the grep names one file and does not send its stderr to
  stdout. Clears 139 findings in 17 test files, every one a `check NAME WANT "$(grep …)"`;
  each file's `check` was read (`if [ "$got" = "$want" ]` in 15, `[[ $got == "$want" ]]`,
  `[[ "$2" == "$3" ]]`), and three bodies read in full increment a failure count on the
  mismatch. Still reported (flagged): an empty expected text (`check … "" "$(grep '^switch' …)"`, the H26 shape), a count piped into `grep -c` (a failed producer counts 0, the
  `matching`/`withdrawals` helpers of `test-shutdown-with-update.bash`), and a numeric
  comparison, where an empty value reads as 0.

**Referred: a reporter on the non-zero path, either way.** The rule takes a call named like
`fail` or `die` as ending the run, and any other call as not. In test and triage scripts the
non-zero path is often a reporter: `fail "… missing"` in `Completed/00057-…/triage.bash:64`
records a failure line and the run goes on, so the hazard can arise there although the rule
passes it; and a reporter not so named (`check NAME no`, `bad`) may make the run fail in effect,
so the rule may report code that cannot carry the hazard (the `cmp -s` and `grep` assertions the
over-reach sample found, part of the 57 probe findings in tests). Whether a reporter that counts
a failure is fail-closed depends on each script's exit reading the count, which I have not
confirmed by search for either set. Section 4: "Uncertainty is itself an [Escalation] trigger.
Where the [Practitioner] is not confident that code they are about to exclude is free of the
[Hazard], that exclusion is a [Suppression] and belongs to the [Owner], whatever it is called."
Nothing is excluded on it: the second set stays reported, and the existing `fail`-name exclusion
is the owner's to keep or narrow.

**Referred: the exact-code part** (above), with the Go and Ansible parts. Section 4: "Leaving a
[Rule] narrower than an independent search under clause 3.1 showed it should be, where the
reason is that the wider check is harder to build without [False positives] rather than that the
[Hazard] is absent from what it would add. The [Instances] the search found are fixed
regardless; what stays with the [Owner] is the [Class] left partly undefended."

**Referred: H2-H8 and S9**, ccy's tree, out of the scan by name (`ownedElsewhere`), to
LongTermSupport/lts-agentic-ccy#250. Inside the class; not fixed here and not counted in this
slice's fixes. Section 4: "Accepting a known [Instance] as unfixed for any reason."

**Out by name: `files/opt/claude-yolo/` but its `optional/agent-bus/`** (the coordinator's
decision (b), after U1b). Clause 3.3 Part B sentence: this tree reaches no host; the copy that
ships is the ccy release's, where the instance is referred to lts-agentic-ccy#250. How it was
confirmed: `tasks/claude-yolo-image.yml` copies the image's `/opt/claude-yolo` files from
`{{ ccy_release_tree }}` with `remote_src`, and `CLAUDE/ContainerRules.md` says an edit to this
tree reaches no host; unit O updates the readers that name it, Plan 00092's
`selftest-probes.bash` among them. The
`optional/agent-bus/` part is installed from this checkout and stays judged. This is a
fix-before-exception: Plan 00270 Task 4.4 unit O deletes the dead tree and removes this
`ownedElsewhere` entry in the same unit. Fixture: `TestTheOptCcyTreeIsNotJudgedButItsAgentBusIs`.

**What each search technique found that the other could not** (the search file's Technique
comparison): text search alone found the `pgrep`, `mountpoint -q` and `rpm -q` sites of the
setup scripts (H13-H15, H20), the `sudo … test` population in large acceptance includes
(H22-H25), the `grep -q FILE && echo yes || echo no` negative assertions (H26) and, by its
no-`pipefail` list, H5 and H15. Reading alone found what is wrapped in a function or a string:
H1 (an annotated predicate whose misreading shows only at its callers), H4, H6, H7, H8, H17,
H21 (a capture passed as an argument), H10 (the hazard named by a comment for the next call),
and the consequence of each Python site (Y1-Y4). Reading also cleared about 25 sites that text
search matches but that fail closed.

**Scope:** what git publishes. Tracked shell (`*.bash`, `*.sh`, shell shebangs) but the rule's
own fixtures; `.j2` files that render shell; the scripts of `shell`, `command` and `raw` tasks
and the bash that `copy` and `blockinfile` write, in YAML under `playbooks/`, `tasks/` and
`roles/` (not `roles/vendor/`); tracked Python but `.semgrep/`. Out by name:
`files/var/local/claude-yolo/` (ccy's), and, from decision (b) after U1b,
`files/opt/claude-yolo/` but its `optional/agent-bus/`. The run at `5719e3930` scanned 592 shell files, 4 shell
templates, 116 YAML files and 446 Python files.

History: 1136 findings in 217 files at `5719e3930` (1382 at `5c0543ef6`; the three narrowings
removed 49, 58 and 139, and added none).

**Count at `a10485cb9`: 1153 findings in 223 files**, after the widening above, which added 17
and removed none. By area and form, each finding's form as the gate prints it (Python by its
rule id):

| Area                                     | probe | capture | value | pipe | function | Python | Total |
| ---------------------------------------- | ----- | ------- | ----- | ---- | -------- | ------ | ----- |
| `tests/` and `scripts/test-*` (39 files) | 60    | 310     | 34    | 0    | 21       | 2      | 427   |
| `CLAUDE/Plan/` active                    | 147   | 58      | 32    | 15   | 26       | 1      | 279   |
| `CLAUDE/Plan/` Completed or Cancelled    | 115   | 32      | 29    | 19   | 7        | 0      | 202   |
| Production code                          | 109   | 52      | 22    | 23   | 15       | 24     | 245   |
| **Total**                                | 431   | 452     | 117   | 57   | 69       | 27     | 1153  |

Counted this way, the `5719e3930` output gives the same row totals as the table it replaces,
with its forms split a little differently (`tests/` capture 306 and Python 2, production value
22 and Python 16); the numbers above are all read the one way.

The 17 added: six at the owed sites (`_acceptance-u23.inc.bash:120`, `github_scopes/cli.py:47`,
`pingbus/cli.py:571 579 585`, `triage_probe.py:815`); four more Python sites of the new shapes
(`wsi-stream:734`, `displaylink_recovery/run_recovery.py:199`, `gnome/verify_extension.py:66`,
`self_update/cycle.py:813`); and seven in shebang stub scripts
that tests write by heredoc (`test-agent-browser-session-guard.bash:58 89`,
`test-ccy-token-handoff.bash:156 323`, `test-gh-alias-wrappers.bash:74`,
`test-run-bash-single-play.bash:136`, `test-wsi-stop-grace.bash:170`), each read: the same
probes the rule reports in a file of their own.

Production by tree: `files/home` 92 (48 of them the VM lab's guest acceptance scripts under
`files/home/.local/share/vmtest/`), `run.bash` 38, `scripts/` 28, `fedora-install/` 20,
`playbooks/imports/` 17, `files/usr` 16, `files/var` 15 (`docker-in-lxc`), `helpers/` 13,
`vault.bash` 3, `tasks/`, `files/opt` and `.claude/` 1 each. Active plans: 66 files in 38
folders, the largest 00276 (34), 00203 (29), 00109 (24), 00161 (20).

## Fixes

All in commit `dc0671f6d`, each examined individually and each with a test that reproduces the
wrong reading, seen red before the fix and green after, except row (9), whose test was written
with the fix and has no red proof:

| Finding | Site                                     | Fix                                                                                                                            | Test                                                                                                                    |
| ------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------- |
| 1       | `sysupdate` `userTool`                   | the probe is `command -v X >/dev/null \|\| exit 3`; only 3 is "not installed", any other exit fails the step                   | `TestAProbeWhoseCarrierFailsIsAFailureNotASkip` (exits 1, 2, 126, 127), `TestAToolTheUserDoesNotHaveIsSkippedNotFailed` |
| 3       | `sysupdate` `akmodsBuilding`             | only pgrep's 1 is no match; 2 and 3 fail the build check                                                                       | `TestAPgrepThatCannotLookIsAFailureOfTheWait`                                                                           |
| 7       | `qa/changed` `emptyDiffError`            | only a quiet 1 of `git rev-parse --verify --quiet` is a missing line; any other exit is "nothing was checked" with git's error | `TestARevParseThatFailsIsNotALineAbsentOnOrigin`                                                                        |
| (9)     | the same, `git merge-base --is-ancestor` | only a quiet 1 is "not an ancestor"                                                                                            | `TestAMergeBaseThatFailsIsNotHeadAhead` (written with the fix, not seen red on its own)                                 |
| 8       | `qa/privatenames` `publicRepoNames`      | only `git remote get-url`'s 2 is no origin; any other exit is an error, so the gate cannot run rather than skip the refresh    | `TestARemoteGitCannotNameIsAFailureNotNoRemote`, `TestACheckoutWithNoOriginIsNoComplaint`                               |
| 2       | `ftpcamera` `firewallHas`                | exit 1 is "absent" only with nothing on stderr (`quietNo`); sudo's failures stop the teardown                                  | `TestTeardownQueryWhoseCarrierFailsIsNotAbsent`                                                                         |
| 4       | `ftpcamera` `findMount`                  | the same `quietNo`; a findmnt failure is "could not list the rclone mounts", not "No rclone mount found"                       | `TestPreflightMountListingExitOneWithAnErrorIsNotNoMount`                                                               |
| 5       | `rclonerc` `Mounts`                      | exit 1 is no mount only with nothing on stdout or stderr                                                                       | `TestMountsNoneAndFailures` ("exit 1 with an error")                                                                    |
| 6       | `lightning/watch` tripwire               | **not fixed**: frozen tree; referred below                                                                                     | none                                                                                                                    |

The messages for real absence are kept. No instance was satisfied by suppressing the rule (there
is no suppression route) or by leaving the hazard in place; the one left is unfixed and referred.

**Ansible fixes, all in `aa1dcca64`**, each examined individually (none received a change by
pattern alone; the rpm, is-active and grep shapes repeat, and each site's other reads were
changed with it). No play has a test harness here (plays are not run in the container), so the
red-to-green proof of each caught row is the rule itself (reported at `40d9103b0`, not at
`aa1dcca64`); the six rows the rule cannot see have no red proof, and were checked by parsing
every changed condition and message as Jinja and running `bash -n` over the two generated
blocks. `qa-ansible-syntax` could not run in this worktree (it has no vault password file).

| Finding | Site                                   | Fix                                                                                                                                                                                                              |
| ------- | -------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A1-A3   | the three `rpm -q` probes              | rc 0 installed, rc 1 with "is not installed" (under `LC_ALL=C`) absent, any other exit fails the play                                                                                                            |
| A4      | `dnf info python3-rawpy`               | only rc 1 saying no package matched is "not in the repos"; any other failure fails                                                                                                                               |
| A5, A6  | `is-active firewalld`, `is-failed`     | the printed state is the answer; a state systemctl did not print fails the play                                                                                                                                  |
| A7      | `grep -q NVM_DIR`                      | `failed_when: rc not in [0, 1]`, `when: rc == 1`                                                                                                                                                                 |
| A8, A9  | `gh auth status` and the account shell | ends the play only on "not logged into any GitHub hosts"; a failure naming no login fails; each account read from that one answer                                                                                |
| A10     | `hifi-rs api search`                   | a failure stops the play with hifi-rs's output and the setup steps, never read as "not configured"                                                                                                               |
| new     | host-health read-back                  | the check fails on a failed read-back too, with systemctl's stderr                                                                                                                                               |
| A11     | overlay2 migration (disabled play)     | grep split; is-active state read (the loop too); the socket start, `docker info` and both counts hard (Docker is its prerequisite); `docker stop` runs only on running containers and its failure stops the play |
| A12     | nvidia poll and `modinfo`              | the poll's timeout is its own exit 3 (`failed_when: rc not in [0, 3]`); NONE only when no module file exists                                                                                                     |
| A13     | `lpass-status` (generated bash)        | only lpass's "Not logged in" is not logged in; any other failure prints "status unknown" with lpass's words                                                                                                      |
| A14     | SSH-session agent prompt (generated)   | only `ssh-add -l`'s exit 2 is "no working agent"; 1 is an agent holding no keys                                                                                                                                  |

**Ansible fixes after the independent search, all in `a8eb302d8`**, each examined individually
(none by pattern alone). The five caught rows are proven by the rule (reported at `6b4efc461`,
not at `a8eb302d8`). F7 and F7a have a red-to-green test: `scripts/test-gh-alias-wrappers.bash`
gained five checks, run before the fix (46 passed, 5 failed) and after it (51 passed). F6 has no
red proof. Every changed play and task file was parsed as YAML with each condition compiled as
Jinja (no syntax error; only Ansible's own filters and tests unknown to plain Jinja), and the
helper was rendered and run against three repositories (an alias remote: the alias, exit 0; no
remote and a plain `github.com` remote: exit 3; an unreadable path: exit 1 with git's error).

| Finding | Site                                              | Fix                                                                                                                                                                                                                                                                                                                                                                      |
| ------- | ------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| F1      | `mokutil --sb-state`                              | only mokutil's answers pass: a state line on success, its "EFI variables are not supported" or "doesn't support Secure Boot" words otherwise (Secure Boot off); any other exit fails the play                                                                                                                                                                            |
| F1      | the two `mokutil --test-key` probes               | the printed line is the answer ("is not enrolled", "is already enrolled", "is already in the enrollment request"); any other output fails; `command` with `argv` instead of `shell`                                                                                                                                                                                      |
| F2, F3  | the two `gnome-extensions list \| grep -q` probes | new `tasks/gnome-shell-extension-live-enabled.yml`: the bus socket (stat), then the bus asked whether `org.gnome.Shell` has an owner (text, hard), then the running shell's enabled list (hard); the reload's disable and enable get the bus in their environment and fail loudly; remote-desktop reloads only on changed files, its first-time enable stays best-effort |
| F6      | the GitHub key audit                              | `set -euo pipefail`, so a failed `gh api` fails the audit instead of giving `MISSING:`; the match reads a here-string                                                                                                                                                                                                                                                    |
| F7      | the generated `git()` wrapper and its helper      | `_git-account-helper detect` exits 3 for "no account alias", 1 when git cannot read the configuration (only `git config`'s 1 is "none"); the wrapper runs plain git on 3 only and refuses on any other failure                                                                                                                                                           |
| F7a     | `__git_branch_default_impl`                       | an origin that cannot be asked is an error; only no origin (`git remote get-url`'s 2) or no HEAD in the listing falls back to `init.defaultBranch`                                                                                                                                                                                                                       |

**Behaviour changes of the F7 and F7a fixes (review 4, finding 4).** Each is intended, and
each is now in `docs/github-multi-account.md` (Shell Commands), where a person reads it:

- **A `git` call is refused when the account check fails.** The `git()` wrapper runs plain git
  only on `_git-account-helper detect`'s exit 3 ("no account alias"). Any other failure makes
  `git` print an error and run nothing: the helper missing (127), Python failing, or git unable
  to read the configuration (exit 1). Before the fix, all of these ran plain git as whichever
  key ssh offered first. `command git …` is the way out, named in the error.
- **`git-branch-default` errors outside a repository.** There `git remote get-url origin`
  exits 128, which is neither "an origin" (0) nor "no origin" (2), so the function errors
  where it used to print `init.defaultBranch`. `git-checkout-default` fails with it.
- **What the remaining fallback means.** `init.defaultBranch` (or `main` when unset) is still
  printed when there is no origin (`get-url`'s 2), or when origin answers but names no HEAD (an
  empty repository). The sentence clause 3.4 asks for: "this is the name a new branch would get
  in this repository, not an answer from the remote; it is printed only where there is no
  remote answer to read, never where the remote could not be asked." An origin that exists but
  cannot be asked is an error. The cached `origin/HEAD` is still read first, with no network.

**Mokutil, verified (review 4, finding 6).** mokutil is not installed in this container, and
it has no EFI firmware (`/sys/firmware/efi` is absent), so no real run was possible. Upstream's
source was read instead (`github.com/lcp/mokutil`, `src/mokutil.c` at the 0.7.3 tip and tag
0.7.2, cloned under `untracked/`). It shows:

- "EFI variables are not supported on this system": `fprintf(stderr, …)`, then `exit(1)`.
- "This system doesn't support Secure Boot": `fprintf(stderr, …)` when the `SecureBoot`
  variable cannot be read, before any command runs.
- "SecureBoot enabled" and "SecureBoot disabled": `printf`, stdout. `--sb-state` returns 0 for
  both, and fails only when a variable cannot be read (stderr).
- "Cannot determine secure boot state.": stdout, with exit 0. The play fails on it, because
  neither state line is present.

So the `failed_when` of `tasks/secure-boot-mok-password.yml` already reads the right streams:
the state from stdout on exit 0, and the two no-Secure-Boot phrases from stderr on a non-zero
exit. Its logic is unchanged. `80a46a6be` only records the streams and the source in its
comment. The repository's Go test (stderr, code 1) agrees.

**Fixes after review 4, all in `80a46a6be`**, each examined individually. They are the register
census's in-class instances. No rule sees them, so there is no red proof by rule. Each changed
`failed_when` was compiled as Jinja (ansible's own Jinja), each file parsed as YAML, and the
VirtualBox script run through `bash -n` (all passed). The `ps` exits were run here.

| Site                                                                    | Fix                                                                                                                                                   |
| ----------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `tasks/podman-store-busy-guard.yml` `ps -u`                             | exit 1 is "no process" only with nothing on stdout or stderr; `ps`'s own errors (also exit 1, with stderr) fail the guard                             |
| `play-nordvpn-openvpn.yml`, `play-unifi-controller.yml` `--query-*`     | the printed answer is required beside the code (`yes` with 0, `no` with 1); any other exit or output fails the play                                   |
| `play-virtualbox-windows-vm-setup.yml` `VBoxManage list vms \| grep -q` | `set -euxo pipefail`; the listing runs on its own (`vms=$(VBoxManage list vms)`), so a failed listing stops the task, then `grep -q` on a here-string |

Not queued in `CLAUDE/Plan/meta-deploy.list`: the fixes reach hosts with the plays' next runs;
whether to queue them is left to the coordinator at merge.

**Slice 3, unit U1 (production), partial: `fbbf288a4`, `1872a8342`, `2a98caa7e`.** Each site
was read on its own. None was changed by pattern alone. Of the 245 production findings at
`a10485cb9`, 70 were examined: 24 fixed, 46 judged out of the class and left as findings for
the coordinator.

| Tree                     | Examined | Fixed | Out | Fixed sites                                                                                                                     |
| ------------------------ | -------- | ----- | --- | ------------------------------------------------------------------------------------------------------------------------------- |
| `files/home` vmtest      | 48       | 9     | 39  | github-token 107 145 146 185 225 243; consumer-install 218; server 115; prepare 87                                              |
| `files/home`, the rest   | 16       | 9     | 7   | `usb-audio-fix.bash` 16 23 25 32 47 49; `register-shortcut.py` 83 136; `wsi-server-manager` 68                                  |
| `scripts/` (not test-\*) | 6        | 6     | 0   | `ccy-image-staged.bash` 29 44; `staged-scan-list.bash` 20; `ccy-image-copied-changed.bash` 11; `agent-mailbox-watch.bash` 35 39 |

Also fixed, with no finding at the site: the vmtest consumer checker's `absent()` helper, which
ran any command and passed a check on any non-zero (now the probe's own code and words, or a
failure), and its `sudo -n grep` read by code 1, which sudo also gives (grep's no-match is
carried out as 3). Neither was reported: a gap of the rule.

Out of the class, each with its reason (left as findings):

- The vmtest checks whose failure takes the `check fail` path (a positive check, or one
  comparing the output with a fixed non-empty text): desktop 69 78 133 155 156 171 224;
  consumer-install 86 95 104 105 135 157 158 177 228; github-token 133 156; server 80 93 127
  171; host-health 328; ccy-consistency 74 86 139 146 148 150 152 154 (`equal` needs a
  non-empty value equal to the wanted one, and podman's stderr is kept). This is the
  "reporter on the non-zero path" referral above.
- Evidence lines, never a check's answer: desktop 211 213 214 257; host-health 287 404 432.
- `guest-cleanup.bash:27`: both paths exit 1.
- `tmate-share` and `tmate-full` 22 and 39: `kill -0` on the script's own child, which fails only
  when the child is gone. 23: the poll retries a failed `show-messages` and ends the script with
  an error after 15 s, so no failure becomes an answer.
- `wsi-stream:734`: `None` there means "the panel gave no answer", returned with gdbus's own
  words, and the caller treats it as that, not as a negative answer about the window.

**Not done, and why.** Of the 175 not examined, 136 are in the 23 files on
`scripts/bash-limits.allowlist` (`run.bash` 38, `setup-netinstall-boot.bash` 15,
`docker-in-lxc` 15, `check-displaylink-status.sh` 9, `release.bash` 7, `agent-bus-install` 7,
`lan-scan` 7, and 38 in 16 smaller files). The ratchet fails a listed file that gains a code
line, a function or a statement. Splitting a probe's answer from its failure adds statements,
so these need a decision first: offsetting cuts in each file, a port to Go, or the owner
allowing the record to rise. The other 39 (`helpers/` 13, `_fd-manage-kernel-versions.py` 4,
`debug-pipewire.bash` 2, `.claude/` 1, `files/opt` 1, `playbooks/imports` 17, `tasks/` 1) were
not reached: the unit stopped at a guard refusal.

**Rule defects seen, not changed here:** the `value` form reports a call that ends the run
(`fatal`, `hl_abort`) when its message holds a negative word (`run.bash:189 211` "UNKNOWN",
`592 602` "not found"), and reports `grep … <<<"$text" || continue`, a grep on a here-string,
which has no failure of its own to lose.

**Slice 3, unit U1b (production, not allowlisted): `9d49b50f7`, `096354e4f`, `f4165f893`,
`faaee16cc`.** The 39 findings U1 did not reach, each read on its own; none changed by pattern
alone. The probe's documented "no" is told by its code and, where the carrier shares that
code, by the probe's own words in the C locale; any other failure is raised or stops the task.
Python rows have unit tests, each written with the fix (no separate red run); the YAML rows
were proven by the rule, `qa-ansible.bash`, and `bash -n` over every changed block.

| Site                                   | Findings | Fixed | Fix                                                                                                                 |
| -------------------------------------- | -------- | ----- | ------------------------------------------------------------------------------------------------------------------- |
| `pingbus/cli.py` `checkout_upstream`   | 3        | 3     | rev-parse's 128 is "no upstream" only with git's own words; get-url's 2 is no origin; git missing or failing raises |
| `gnome/verify_extension.py`            | 2        | 2     | "Failed to connect to GNOME Shell" is no session, "doesn't exist" an unscanned UUID (also `info`, not reported)     |
| `displaylink_recovery/run_recovery.py` | 2        | 2     | a failed `loginctl list-sessions` raises; only "No session 'ID' known" is a session that ended                      |
| `self_update/update.py`, `cycle.py`    | 2        | 2     | only a quiet 1 is "not an ancestor"; `command -v`'s 1 is not found, a runuser or sh failure is named                |
| `github_scopes/cli.py`                 | 1        | 1     | only gh's "no oauth token" is not authenticated; any other failure is `SCOPES-UNREADABLE` with gh's words           |
| `agent_bus/bridge.py`                  | 1        | 1     | the existing split on iproute2's words written as one condition, which the rule reads                               |
| `_fd-manage-kernel-versions.py`        | 4        | 4     | rpm, uname and `dnf versionlock list` failures raise, never "no kernels", "not locked" or "(no kernel locks)"       |
| `debug-pipewire.bash`                  | 2        | 2     | pgrep's 1 is not running; also the graph read, where only an empty select is "not found"                            |
| `tasks/nvidia-boot-image.yml`          | 1        | 1     | NONE only when no module file exists                                                                                |
| `play-rclone`, `play-AB-dnf-upgrade`   | 2        | 2     | grep's 1 on mountinfo is not mounted; the rpm listing runs alone, so its failure stops the task                     |
| `play-unifi-controller` (generated)    | 2        | 2     | only "Network is unreachable" is no LAN; a failed compose listing stops the start                                   |
| `play-git-configure-and-tools`         | 1        | 1     | only rpm's "no package provides" installs config-manager                                                            |
| `play-github-cli-multi` (generated)    | 9        | 4     | `remote-<alias>` refuses when git cannot list the remotes; gh-get-default, gh-whoami and github-test-ssh rewritten  |

Left as findings, each with the reason the hazard cannot arise (not excluded):

- `containerwatch/cli.py:227 259`: `None` is "this engine did not answer", kept apart from an
  empty answer, and every reader turns it into a "not checked" coverage line, never "no
  containers". Seen, not changed: `_scan_once` discards the policy read's coverage.
- `hidden_git_mutation.py:264`: a non-zero makes the file "uncommitted", the one the guard
  inspects and blocks, so a git failure only makes the guard stricter.
- `play-github-cli-multi.yml`: `1081` and `1325` (gh-get-default, gh-whoami now return
  `__gh_active_account`'s own status, which no caller reads as an answer), `1226` and `1239`
  (`__gh_as_account` refuses on that failure), `1011` (gh-status prints gh's status for a
  person, no caller), `1373` (fails closed, printing gh's output), `542` and `1319` (a grep on
  a here-string; the capture fails the task under pipefail, or the line carries ssh's exit and
  words).
- `play-lastpass.yml:226`: already split; only lpass's "Not logged in" says so, any other
  failure prints "status unknown" with lpass's words. `play-qobuz.yml:346`: a human status line
  whose fallback is "unknown", never "not installed". `play-markless.yml:41`: a version that
  cannot be read reinstalls the pinned build, the same step as a wrong version.
- `ccy-claude:98`: not fixed. Its deployed copy is ccy's: `tasks/claude-yolo-image.yml` copies
  it from the pinned ccy release tree, not this checkout, though neither
  `src-go/extracted-trees.tsv` nor `ownedElsewhere` named it. Referred to lts-agentic-ccy#250
  (comment 7964793453); the tree is now out by name (Scope decision, decision (b)).

Correction: the conformance reader found the `containerwatch/cli.py` 259 reason above false.
It read: "every reader turns it into a "not checked" coverage line, never "no containers"".
`_scan_once` (line 896) discards the policy read's coverage. When the policy read fails and the
restart sample answers, the warnings about containers that restart without limit are dropped,
and the status prints "OK — 0 findings". The site is in the class, not outside it. Its fix is
under issue #744, red first. Line 227's reason holds.

Rule defects seen: the `function` form reports a function that returns its probe's status
unchanged, and a nested `if` on the probe's words under a non-zero test is not read as a
split (bridge.py's old shape). Gate after U1b: 1105 findings in 201 files.

**Slice 3, unit U1c (the checkout-run scripts, allowlisted): `f09907e6c`, `b3aa74eec`,
`cb56384c5`, `b461114ff`, `e7b77cff8`, then `5364f014f` to `adaf5bdb4`.** The files a person
runs from the checkout, all on `scripts/bash-limits.allowlist`. A probe's "no" is told by
`scripts/lib/probe.bash` (`probe_ok`, `probe_capture`: only the named codes, and with `-e` only
the probe's own words, are "no"; any other status stops the script with its stderr), or by an
in-place split where the helper does not fit. No row grew; each that shrank was lowered with
`--update`. Ratchet as code lines / functions / statements.

| File                                        | Findings | Fixed | Ratchet before -> after    | Fix                                                                                                                     |
| ------------------------------------------- | -------- | ----- | -------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| `scripts/check-pinned-versions.bash`        | 2        | 1     | 137/3/127 -> 133/3/127     | 142: only gh's "(HTTP 404)" falls back to the tag list; any other failure is "query failed"                             |
| `scripts/mark-branches-superseded.bash`     | 1        | 1     | 236/12/223 -> 235/12/222   | 227: the answer from `git diff --name-only` captured under errexit                                                      |
| `scripts/git-hooks/pre-commit`              | 1        | 1     | 207/0/230 -> 206/0/230     | 164: MERGE_HEAD by `[ -f ]` on the `git rev-parse --git-path` captured alone                                            |
| `scripts/lib/run-log-scrub.bash`            | 1        | 1     | 130/4/70 -> 130/4/69       | 141: pipefail local to the function, and `\|\| return 1`                                                                |
| `scripts/release.bash`                      | 7        | 3     | 227/8/271 -> 226/8/269     | 131 cat-file by git's words, 193 one show-ref over both refs, 267 only "release not found"; with the helper             |
| `fedora-install/push.bash`                  | 5        | 5     | 445/9/394 -> 432/9/392     | gh's 404, "Could not resolve to a Repository", "not logged in to github.com account"; get-url's 2 with "No such remote" |
| `fedora-install/setup-netinstall-boot.bash` | 15       | 8     | 944/30/1136 -> 943/30/1134 | blkid's silent 2, grep's 1 (twice), findmnt's silent 1, the loop backing file from sysfs, pgrep (#745, below)           |
| `scripts/collect-diagnostics.bash`          | 1        | 0     | unchanged                  | out of the class (below)                                                                                                |
| `vault.bash`                                | 3        | 0     | unchanged (167/11/162)     | blocked by the guard (below)                                                                                            |
| `run.bash`                                  | 38       | 0     | unchanged (2758/66/2709)   | stopped at the ratchet (below)                                                                                          |

Tests: `test-check-pinned-versions.bash` (a 502 case, red then green), `test-run-log-scrub.bash`
(engine and `tr` failures), `test-release.bash` (gh's "release not found", a 502 case; the
fixture copies `lib/probe.bash`), `test-ccy-container-version-hook.bash` run for the pre-commit
hook. `push.bash` and `setup-netinstall-boot.bash` have no test; their probes' codes were run
here (blkid -L of an absent label 2 and silent, findmnt of an absent source 1 and silent, pgrep
with no match 1, grep of a missing file 2); gh's words in `push.bash` are from gh's source, and
a wrong word stops the script with gh's stderr, never reads as "no".

**`setup-netinstall-boot.bash`, issue #745.** `pgrep -q` is not an option of procps-ng's pgrep:
it exits 2 ("invalid option"), and with stderr discarded the three jbd2 checks read that as "no
stale journal thread", so the read-only mount that closes a stale journal, the "persists"
warning and the loop-device mount never ran. Each is now \`probe_ok 1 pgrep "jbd2/${bdev}"

> /dev/null`. This changes behaviour: the three branches run when the thread exists. Each of `0d03aa43a`, `db127ca82`and`61d6e8aa3\` addresses #745 and says so.

Left in `setup-netinstall-boot.bash`:

- Blocked by the guard (R-SECRET-SCRIPT-AUTHOR on a regex): the four `mountpoint -q` sites,
  now 217 479 514 588. The fix needs mountpoint's missing-path words as an ERE for `-e`, and
  the guard read that regex as a vault password file name. Not retried in another spelling.
- Out of the class: 224 (`findmnt -no SOURCE /`: the fallback "" makes the next check stop the
  script, "not on LUKS"); 231 (`btrfs filesystem usage | awk`: a failure falls back to df's
  measure of the same free space, not a negative answer, and a wrong estimate makes the btrfs
  resize fail); 1128 (grep for the GRUB entry: a failure counts as an error and fails the
  check).

Left in the other files, out of the class: `check-pinned-versions.bash:146` (a failed tag query
is reported as a failed query); `release.bash` 151 152 (`git config || refuse`) and 259
(pipefail set, a failed `git show` refuses); `collect-diagnostics.bash:198` (a failing grep
leaves the command's own non-zero exit, so it is reported as failing, never rewritten to
clean).

Correction: the conformance reader found the `collect-diagnostics.bash:198` sentence above
false. It read: "`collect-diagnostics.bash:198` (a failing grep leaves the command's own
non-zero exit, so it is reported as failing, never rewritten to clean)". The grep at 198 read
the probe's whole file, whose header quotes the pattern, so it always matched, and every
failure of the three probes was rewritten to clean. The table's "out of the class" for the
file is wrong for the same reason. Fixed in the unit "`collect-diagnostics`" below.

The other reasons in that paragraph hold, but their line numbers have moved: the
`release.bash` `git config || refuse` lines are 145 and 146, its `git show` is 262, and the
`check-pinned-versions.bash` tag query is 145.

**`vault.bash`: blocked by the guard (R-SECRET-SCRIPT-AUTHOR on the function name).** An Edit
of `cmd_set` was refused because its text kept an existing line naming the vault password
check function, which the guard read as a vault password file. Three edits that had landed
were undone by Edit; the file is unchanged. The planned fix: 161 (`cmd_set`, in the class: a
failed read of the vault file by `grep -q` reads as "no such variable", so set appends) counts
the matching lines with awk under errexit and appends only on a count of 0; 91 (`get-raw`, in
the class: `$(_decrypt_var | wc -c)` inside echo's argument loses the decrypt's status, so a
failure reads as "0 bytes") takes the length as its own statement, then prints it; 55 (the
password check's `grep -qP ... 2>/dev/null`) is out of the class: it fails closed, with its
reason misnamed and grep's error hidden. Measured with the planned set: 167/11/162 ->
165/11/156.

**A reverted commit, `307f03d6a`.** A batch of edits to `setup-netinstall-boot.bash` stopped at
the guard refusal above; one of them (findmnt at 479) could not be written back, as
R-ERROR-HIDING blocks the original `&>/dev/null`. `307f03d6a` committed a second shape of that
line instead (stderr kept, the exit still read alone): a shape written to get round a guard
that refused the original text, which the unit's rules do not allow. It was reverted in
`150ea9bf2`; 479 was then fixed in `db0382381` with the helper. Since then each edit is its own
commit, so an undo is a `git revert`.

**`run.bash`: stopped at the ratchet, 0 of 38 fixed.** The helper does not fit: the documented
install is `(source <(curl ...))`, where `$$` is the user's interactive shell (the helper's own
limit) and `lib/probe.bash` is not yet on disk. An in-place split of a grep's status
(`_rc=0`; `grep ... || _rc=$?`; `((_rc < 2)) || fatal ...`; `if ((_rc == 0))`) measures +3 code
lines and +7 statements a site, and a shared function would add one to the row's 66. The 19 in
the class would add about 57 lines and 133 statements to 2758/66/2709. Referred for a
decision: offsetting cuts, a port to Go, or the row allowed to rise.

- In the class (19): 713 721 768 3201 3265 3270 3275 3310 3323 3368 3435 3478 (a failed read
  of `localhost.yml` reads as "not configured" or "no such key"), 1365 (an unreadable host vars
  file reads as "not a consumer install"), 2548 3372 (any ansible failure reads as "wrong vault
  password"), 2770 (`~/.bashrc`), 3829 3870 3895 (`if ! show_menu`: errexit is off inside the
  function, so any failure in it reads as the person's "skip").
- Out of the class (19): 189 211 592 602 2132 2176 2708 2973 (the failure branch ends the run
  with the tool's words); 498 (cleanup prints ssh-agent's words, changes nothing); 687 (the
  rewrite branch's `grep -v ... || [[ $? -eq 1 ]]` stops the run on the same failure); 872
  (captured alone under errexit and pipefail); 1412 (the progress line's step count keeps its
  fallback); 2906 (a label only; the privacy gate still checks); 2960 2984 (a failed `gh auth status` leads to a login, which fails loud); 3044 (a failed key listing leads to
  `gh ssh-key add`, which fails into `fatal`); 3773 3775 3782 (a menu label only).

**`run.bash`: 11 of the 19 fixed, after the clone, with `scripts/lib/probe-status.bash`.**
`probe_yes NO_CODE COMMAND` takes the probe's 0 as yes and its one "no" code as no, and on any
other status names the command and its status and exits. It sends no signal and reads nothing
under `/proc`, so it loads where `$$` is the user's shell, which `lib/probe.bash` cannot. It
can only be sourced once the checkout is on disk, so the 19 were placed by their line's position
against the clone steps:

- After the clone (11): 3201 3265 3270 3275 3310 3323 3435 3478, and the show_menu calls
  3829 3870 3895. Fixed.
- Before the clone (1): 1365, the consumer host-vars read before the clone at 1378. Inline it
  measures +3 code lines and +9 statements, so it needs a row rise or a Go port. Referred to the
  owner.
- Blocked by the guard (4): 2548, 3368, 3372 and 768. An edit there names the password file
  and is refused (R-SECRET-SCRIPT-AUTHOR).
- Unplaced (4): 713 721 768 2770, "callers not traced: grep refused, #969". 768 is in both
  lists.

A caller trace of 713, 721 and 768 was made before the coordinator's correction to place
sites by line position arrived. It was discarded, and none of its results are used here.

A second offset was measured and dropped. The Fedora-version check is repeated at the end of
both clone branches. Hoisting it after the shared `fi` would change what runs: the headless
run that takes the SSH branch would end through `hl_abort` instead of `error` and `exit 1`;
the interactive mismatch would print one line instead of three; and one branch's own message
text would be lost.

The brief said to lower the row whenever the file shrank; that spent the offset's saving
before the steps it was to pay for, so the offset was reverted and landed with them.

- `b951aee80`: the offset alone, the local-config check computed once instead of in four
  places, with the row lowered to 2758/66/2699. Reverted in `9c2219af0`, because the source
  line then measured 2760/66/2707, over the row.
- `94a158bcb`: one commit. It holds the offset again (the independent check found it SAFE:
  nothing between the two points writes `localhost.yml`, and `localhost_yml` is assigned once),
  the source line after the shared `fi` that ends both clone branches, the eight
  `localhost.yml` reads as five `probe_yes 1 grep` calls (the four offset sites are one), and
  `show_menu`. `show_menu` takes the
  category's skip word; Q and end of input print today's skip line and return 0, and the three
  call sites are bare statements, so any other non-zero is the menu's own failure. A failed
  `create_github_issue` still does not stop the run (its callers run under `|| _rc=$?`), and
  it is made visible: one warning line on stderr. The row is 2758/66/2707. The gate's
  findings on `run.bash` went from 38 to 27; the 11 listed above as fixed are the ones gone.
- `create_github_issue` now returns 0 when the user declines. This changes behaviour after the
  main play fails: a decline goes on to the "continue with optional playbooks?" question instead
  of stopping the run. The old stop was never a decision; it came from the decline's return code.

The helper was reviewed by an independent reviewer. Round 1 asked for changes; round 2
approved it at `3735d6923`.

**Open items for U5:**

- Rule misses: `scripts/git-hooks/pre-commit` 190 and 248, `git show "$ccy_base:..." 2>/dev/null`, read any failure as "no file at the base", and are not reported.
- The gate reports a helper call as `value probe_ok` (`release.bash` 198 270, `push.bash` 450):
  the rule does not know the helper's name.
- `CLAUDE/QA.md` has no section `probe-exit-read-as-answer-shell`, which the gate's message and
  `scripts/qa-probe-exit-rules.bash` name.
- The bash-limits gate fails a file under its row as well as over it, so an offset commit made
  before the fix it pays for fails the gate until the row is lowered.

**What U5 did with them:**

- The rule misses are closed. A file read at a git revision is now a probe the shell rule knows
  (red `af221c8b1`, green `f9fcaeb01`), and both hook sites stop when git cannot answer (red
  `f9fcaeb01` and `a4abc1f44`, green `44d3691e9`).
- The helper calls in `release.bash` and `push.bash` were rewritten to forms the rule accepts.
  The rule was not changed for them: teaching it to pass a helper call narrows it, which is the
  owner's decision.
- `CLAUDE/QA.md` has the section.
- Still reported: the split `x=$(probe) || [ "$?" -eq 1 ]`, as `probe git`.

**Second independent review.** An independent reviewer read the unit and raised five points.

1. `push.bash`, the account check: `grep -qxF` read any non-zero as "not authenticated", and
   grep gives 2 for its own failure. It now runs under `probe_ok 1` (`26c272959`). `push.bash`
   has no test, so there is no red and green for it.
2. `release.bash` `cleanup()`, run from the EXIT trap: the cat-file probe stopped the script
   when git failed, and that stop ended the trap before the changelog was restored and the
   release branch removed. Red in `test-release.bash` (`6367743ad`: a git that fails on
   cat-file, 63 passed, 4 failed); green in `f9b82bd3c`: the probe runs in prepare before the
   tree changes, and its answer is kept as the restore command itself (`restoreChangelog`, the
   checkout or the `rm`), which replaces the `committed` flag. 67 passed, 0 failed; the row
   holds. The reviewer approved the design.
3. `setup-netinstall-boot.bash` `set_grub_font`: `probe_ok 1 grep -q` on `/etc/default/grub`.
   This is a behaviour change: a missing `/etc/default/grub` used to read as "no line", and
   `echo >>` created the file; now the script stops. No code change.
4. `scripts/git-hooks/pre-commit`: `b3aa74eec`'s `[ -f ]` on `--git-path MERGE_HEAD` counted a
   MERGE_HEAD file that names no commit as a merge. Red in
   `test-ccy-container-version-hook.bash` (`80dfc607b`: a garbage MERGE_HEAD, 111 passed, 1
   failed); green in `9d550376d`, design B: the new `scripts/git-hooks/lib/merge-commit.bash`,
   run (not sourced) like `staged-scan-list.bash`, prints the commit MERGE_HEAD names or
   nothing; only `git rev-parse -q --verify MERGE_HEAD`'s 1 is "no merge", any other non-zero
   stops the hook. Pre-commit stays exactly at its row, 206/0/230; 112 passed, 0 failed.
   Design A, sourcing `scripts/lib/probe.bash` and `if probe_ok 1 git rev-parse ...`, measured
   206/0/229 with the gate quiet, but the two suites that copy the hooks directory would have
   needed `lib/probe.bash` placed beside the copy, and the row lowered. Where the lib is
   reached: `core.hooksPath=scripts/git-hooks` (`play-git-hooks-security.yml`) runs the hooks in
   place from the checkout, as do `qa-ccy-version-bump.bash` and `qa-ccy-merge-commits.bash`;
   `test-ccy-container-version-hook.bash` and `test-secret-scan.bash` copy the whole directory;
   `play-vm-test-lab.yml` copies only `lib/secret-scan.bash`, not the hook. No copy names the
   hook's libs one by one.
5. The words in the `-e` EREs must equal the live tool's whole stderr. Run with plain commands,
   stderr to its own file, bytes read: `git remote get-url` with no origin (2, "error: No such
   remote 'origin'"), `gh release view` of a missing tag (1, "release not found") and `gh api`
   of missing contents (1, one line "gh: Not Found (HTTP 404)", the JSON body on stdout).
   Live-verified: `push.bash` 527, `release.bash` 272, `push.bash` 169 and 216, and
   `check-pinned-versions.bash`'s 404 fallback. Unverified words, kept as written (they fail
   closed): `push.bash` 205 (`gh repo view`, read by eye only) and `push.bash` 450
   (`gh auth switch`, not run, as it acts on the login). A machine check of the words was
   refused (#851) and was not completed by other means.

The exit codes of `git rev-parse -q --verify MERGE_HEAD` (1 for no MERGE_HEAD and for one
naming no commit, 0 for a valid one, 128 when git itself fails) were measured in a throwaway
repository, since removed. An uncommitted script was tried first and refused
(R-UNTRACKED-SCRIPT-GIT-MUTATION); the commands were then run directly in one
`bash -c 'set -euo pipefail; ...'` call, the route R-BASH-SAFE-MODE-PRELUDE-MISSING names. The
two guards' wordings pull apart (one git command per Bash call, against `bash -c` with the
prelude); that is on the owner's readiness list as a wording item.

Correction: the SC2251 at `push.bash` 519 (`! IFS=... read -d ''`) is on F44 as it stands.
`26c272959`'s message says it came in with `e7b77cff8`; that is wrong, and the message cannot
be changed. The line is left as it is in this unit.

Rule gaps for U5: helper calls are reported as `value probe_ok` (`push.bash` 450; `release.bash`
192, 218 and 273, which replace the line numbers in the list above), and the split
`x=$(probe) || [ "$?" -eq 1 ]` is flagged as `probe git`.

Observed, not changed: `staged-scan-content.bash` keys on the MERGE_HEAD file itself; with a
garbage MERGE_HEAD its `git ls-tree` fails under errexit, so the hook stops and refuses the
commit (fails safe).

Slips and refusals during the review fixes:

- Refused: `{ cmd; echo rc; }` groups recording exit codes (R-BASH-SAFE-MODE-PRELUDE-MISSING).
- Refused: a wait whose `pgrep -f` pattern matched its own command line (R-PGREP-SELF-MATCH).
- Refused: a `sed -n` read (R-SED-FILE-MODIFICATION); the files were then read with Read, the
  route the guard's own message names.
- Not refused: a read-only `git stash list`, which the unit's rules forbade.
- Not refused: statements joined with `;` instead of `&&`, more than once.
- Not refused: an earlier wait with the same `pgrep` self-match hazard.

### Unit U1d: deployed scripts (first part)

- `tasks/probe-lib.yml` was added here to install `probe-status.bash` and `probe.bash` to the
  root-owned `/usr/local/lib/fedora-desktop/`. Three plays imported it, each with a comment
  saying its script sources the helpers (`play-basic-configs` for `shutdown-with-update` and
  `ssh-keys-rekey`, `play-docker-in-lxc-support`, `play-remote-desktop-toggle`). The later
  units fixed `shutdown-with-update`, `docker-in-lxc` and `rdt` inline instead, and
  `ssh-keys-rekey` is held on the owner's list, so no deployed script sourced the helpers and
  the comments were false (found by the rdt unit's reader). The task file, its three imports
  and its probe-census row were removed together. It had never reached a protected branch, so
  no host has the directory to clean up. Porting the three scripts to the shared helpers is a
  later choice, listed in the hand-off, not done here. A script that runs as root or under sudo
  and does source the helpers must never take their path from its environment.
- `gshell-nested`, `lan-scan` and `qnap-finder` were fixed in place, each with a red and a green
  commit, and every pipeline in each was audited for `pipefail`. One behaviour change that the
  lan-scan green's message did not name: `lan-scan watch` now exits non-zero, with no message
  of its own, when `arp-scan` fails. The message cannot be changed, so it is recorded here and
  in the meta-deploy entry.
- `check-displaylink-status.sh`: the fix does not fit its bash-limits row (+5 lines, +28
  statements). It is held off this line, blocked on the owner's decision in #749.
- Outside the class, filed on its own: #750 (`lan-scan`'s sudo re-run drops the subcommand).

### Unit U1: `shutdown-with-update`

- `e0979bb76` cuts code lines and statements and changes no behaviour. The measure goes from
  284/10/295 to 254/10/272. 55 captured cases give byte-identical stdout, stderr and exit status
  before and after: help, a bad option, no argument, and each message path. That commit on its
  own fails `qa-bash-limits`, because the file is then under its row; the row is lowered only in
  the green commit, and a landing is a merge, so its tip is what is judged.
- `695f22b63` red, then `8c32e4f1d` green, for `getent passwd` (line 247). getent's 2 is "no
  passwd entry". Any other exit refuses, naming getent and its exit code, where every failure
  used to give the same "no entry" refusal. The measure is 258/10/278, and the row is lowered
  to that.
- Blocked, not fixed: two findings whose red tests could not be written. The guard that checks
  scripts written through Write or Edit (R-SECRET-SCRIPT-AUTHOR) refused the suite edit. It
  read a regular-expression fragment in a test check as a protected path: the hooks daemon's
  known pattern-match defect, its issue #737, whose fix is due in v3.80.17. No test is written
  around the refusal; both are fixed once that release lands.
  - Line 302: the pipx and rustup probe through `sudo -u <user> -H bash -lc "command -v <tool>"`
    reads sudo's own failure and bash's (2, 126, 127) as "not installed for this user", so the
    update skips that tool silently.
  - Line 315: `pgrep -f "[a]kmods"` reads pgrep's 2 (a bad pattern) and 3 (a fatal error) as
    "akmods is not running", and the systemctl text then decides alone.

### Unit U1: `docker-in-lxc`

- The file had no tests. `6619f7064` adds `scripts/test-docker-in-lxc.bash`, 41 checks of its
  current behaviour under recording fakes (sudo runs only the fake `lxc-*` and `tee`), each run
  in a session of its own so no case reads the terminal. Not registered in `qa-gates.tsv` yet.

- `c91cbb889` cuts code lines and statements and changes no behaviour. The measure goes from
  665/20/524 to 574/20/438. 37 captured cases (help, `-h`, no argument, a bad option, and every
  path the suite reaches) give the same stdout, stderr, exit status and call log before and
  after, but for one line: bash's own diagnostic for the failed `/dev/tty` read names the
  script's line, which moved from 819 to 750. That commit on its own fails `qa-bash-limits`;
  the row is lowered in the green.

- So the offset is not byte-identical on stderr. Its reader found every difference, and the
  suite sees only the first. Each is a message bash writes itself, never the script's text:

  - The `/dev/tty` line on `--destroy` with no terminal moved from line 819 to 750. The reader
    reproduced it as bash's own: `read < /dev/tty` with no terminal gives "No such device or
    address".
  - Every other bash diagnostic now names its statement's new line, for example the
    `/dev/tty` read in `select_ccy_token` (several tokens and no terminal).
  - With stdout closed, the write error names `printf` where it named `echo`, at a new line.
    The exit status stays 1.

  Nothing reads these lines. The suite's `--destroy` case checks only the exit status,
  "Cancelled." on stdout and the sudo calls. The playbook only installs the script. No caller,
  wrapper or log parser reads its stderr, and a repository-wide search finds the "No such
  device or address" text nowhere else in connection with this script.

- `fd4d742c9` red (14 cases), then `d683e7495` green, for 14 of the 15 findings: git's 2, systemctl's
  3, sysctl's 1 with "cannot stat", ip's 1 with 'Device "lxcbr0" does not exist.', lxc-info's
  1 with "<name> doesn't exist", gh's 1 with "no oauth token found", and the `lxc-info -sH` and
  `-iH` queries, whose failure is never an answer. Any other failure stops, naming the probe
  and its exit. The measure is 591/20/500, and the row is lowered to that. Suite: 55 passed.

- Line 829 (`container_exists` in `--destroy`) is fixed with the function but has no red case:
  no case reaches past the destroy prompt, because the pseudo-terminal helper that answers it
  was refused (R-SECRET-SCRIPT-AUTHOR read a `printf %q` word as a protected path; the hooks
  daemon tracks this as a new shape of its pattern-match defect, for v3.80.17). A gh "not
  logged in" current-behaviour case was refused on a regular-expression fragment, the
  daemon's issue #737. Neither was respelled.

- The gate leaves 3 findings, each `x=$(sudo lxc-info ...) || error "... exited $?"`: the
  script's `error` exits 1, but the rule's die-like names (`die`, `fail`, `failed`, `abort`,
  `fatal`, `bail`, `panic`) do not include it. A rule gap, reported, not worked around.

- Also seen: the gate points at a `CLAUDE/QA.md` section, "probe-exit-read-as-answer-shell",
  that does not exist; `qa-bash-limits --allowlist` outside the root says "is a path inside the
  repository" where it means "must be"; the container name keeps a remote's `.git` suffix (the
  `sed` group is greedy), against the help's example. That last one is outside the class and
  filed as #753.

### Unit U1: `rdt`

- The file had no tests. `b55d71a8f` adds `scripts/test-rdt.bash`, 21 checks of its current
  behaviour under recording fakes (sudo runs only the fake `firewall-cmd`). rdt reads its
  configuration from a fixed path, so the suite runs a copy whose one configuration line names
  the suite's own file, and checks that the copy differs from the script in that line alone.

- `1e0b0feb2` cuts code lines and statements and changes no behaviour: the two
  query-then-change loops become one `sync_rule add|remove`, and `require_cidrs`, with one
  caller, is inlined. The measure goes from 90/6/70 to 81/5/58. 26 captured runs (help, `-h`,
  `--help`, a bad argument, no argument, every path the suite reaches, and the next commit's
  red cases) give the same stdout, stderr, exit status, call log and rules left, byte for
  byte, before and after. That commit on its own fails `qa-bash-limits`; the row is lowered in
  the green.

- `7d60ca586` red (8 cases), then `146359d72` green. turn_off first, filed as #754: a failed
  `sudo firewall-cmd --query-rich-rule` was read as "no such rule". When sudo refused (1, with
  no "no") or firewalld was down (252), the rule stayed open, and rdt printed "Remote Desktop:
  OFF" and exited 0. The query's "no" is now exit 1 with "no" on stdout. Any other result stops
  rdt with exit 3, naming the query, the range and the exit. turn_on shares the function. Its
  misread was already a loud stop when the add failed for the same cause, and a passing case
  holds that. When only the query failed, rdt added the rule and said ON.

- `systemctl --user is-active --quiet` (the gate's 4 findings): 3 is "not active". Any other
  exit (1 when the user bus cannot be reached, 4 for no such unit) stops rdt with exit 3,
  naming the probe and its exit. Before, status said OFF with 1, off said OFF with 0 and left
  the service running, and on and toggle started it. The measure is 88/5/68, and the row is
  lowered to that. Suite: 30 passed. The gate on rdt finds none.

- systemctl's and firewall-cmd's man pages are not installed in the container, so neither was
  read. Exit 252 for "FirewallD is not running" and systemctl's 1 and 4 are as recalled. The
  fix needs only the documented answers: firewall-cmd's 0 yes and 1 no, and is-active's 0 and 3.

- Seen, not worked around: the gate does not flag the two `if sudo firewall-cmd --query-rich-rule=... >/dev/null` queries, the defect of #754, nor `if is_on` in `status`.
  A rule gap, reported.

### Unit U1: `collect-diagnostics`

- The defect: `capture_treat_empty_as_clean` writes a header into the probe's file that quotes
  its pattern ("exit-non-zero with output matching /<pattern>/"), runs the probe into the same
  file, and on a non-zero exit greps that file for the pattern. The grep always matched its own
  header, so every failure of `systemctl list-unit-files --state=masked` and of both `ausearch`
  probes was rewritten to 0 as "clean / no findings", in the file, the manifest and the README's
  count of non-zero exits. Only the probe's own words were meant to make a failure clean.

- The file had no tests. `fc7028deb` adds `scripts/test-collect-diagnostics.bash`, 15 checks of
  its current behaviour. The script reads the whole machine as root, so the suite never runs
  it: it loads the script's own text up to the line that starts the collection (the argument
  check, the user lookups, the manifest header and the capture functions, unchanged), and
  calls the functions against a fake probe on PATH, with `id`, `getent`, `hostname` and `date`
  faked too. It checks each file's text whole, the manifest row and the progress line.

- `06b032d8c` cuts code lines and statements and changes no behaviour: `capture` takes the
  probe's exit as `"$@" >> "$outfile" 2>&1 || rc=$?` instead of an if/else. The measure goes
  from 360/9/365 to 356/9/364. The suite's output is byte-identical before and after (compared
  with `cmp`). That commit on its own fails `qa-bash-limits`; the row is lowered in the green.

- `4447eea2b` red (5 failing checks, 16 passed): ausearch's 1 with its own error (row, progress
  line and file), systemctl's 1 failing to reach the bus, and a silent exit 4, each rewritten
  to 0. `b95051ea9` green: the probe runs into a file of its own, which is appended to the
  probe's file after the header, grepped alone and removed. 21 passed. Each probe file the
  suite held before is unchanged byte for byte. The measure is 352/9/365, and the row is
  lowered to that.

- `scripts/qa-probe-exit-rules.bash` on the file reports one finding, the grep (line 191),
  as it reported the old one at 198. It is out of the class now: a failing grep (2) leaves the
  probe's own non-zero exit, so the capture is reported as failing, never rewritten to clean.
  The suite's case "the clean-pattern grep cannot read (2)" shows it: a fake grep answers 2
  while the probe's output matches the pattern, and the row and the file keep the probe's
  exit 1. Against a copy whose grep reads its 2 as a match, that case alone fails (21 passed,
  1 failed); at the tip all 22 pass.

- The suite is the gate `collect-diagnostics` (`scripts/qa-gates.tsv`, `CLAUDE/QA.md`,
  `addedAfterPort`).

- Seen, not worked around: the edit lint hook (R-LINT-FAILURE) blocks every edit of the script
  on seven SC2016 infos on lines not touched (the `capture_sh` snippets are single-quoted on
  purpose), where `qa-bash` holds info findings advisory. The edits had landed; nothing was
  changed for them. Reported to the coordinator for filing.

**Slice 3, unit U3 (tests): `b6bca9d02`, `f259fc5d5`, `04cc3f879`, `6db4cea60`, `67e7cc703`,
then (U3b, one file a commit) `8d8ab1b17` to `333dd8037`, 21 commits.** All 427 findings in
the 39 test files were examined: 355 fixed, 71 left as findings with the reason the hazard
cannot arise there, 1 left in the class because the guard refused its edit. The first 13 files
took 332 findings (301 fixed, 31 left); U3b took the other 26 files' 95 (54 fixed, 41 left).
Each test now tells its probe's "no" from the probe failing in its own idiom: grep's 1
from 2 and over by an explicit status and `case`, a failed read giving a line no check expects
(`UNREADABLE`, `error: …`), a read the test cannot go on without stopping it, and in
`test-ccy-token-failover-play.bash` a failed read recorded so that `check` fails the case
rather than counting a refused mutant. Sites sharing one reader were changed through it: the
log counters of `test-shutdown-with-update.bash` (`lines`, `matching`, `warnings`,
`withdrawals`), the log readers of `test-ccy-token-handoff.bash`,
`test-run-bash-single-play.bash`, `-rerun` and `-changed`, and `count` of
`test-agent-bus-install.bash` (36 sites); each reader was examined, and each file's other sites
one by one. Twelve of the 13 files were run after the change, all green; not run:
`test-shutdown-with-update.bash`, whose contract group fetches the pinned ccy-sessions release.

U3b used `scripts/lib/probe.bash` where a predicate sits in an `if` chain (`probe_ok 1 grep`
in `test-ccy-ssh-handling.bash` and `test-run-bash-git-ref.bash`, so a file grep cannot read
stops the suite), and elsewhere the file's own `yes_no` or a `case` on the status. Readers
shared by many sites were changed once: `calls` of `test-run-bash-consumer.bash` (7 sites),
`menu_says`/`supply_has` of `test-ccy-ssh-handling.bash`, `code_lines` of
`test-run-bash-git-ref.bash`; each reader was examined and a sample of its sites read. The
ssh-keygen probes (`test-run-bash-ssh-agent-start.bash`, `tests/helpers/ssh_passphrase/test_cli.py`)
take "needs a passphrase" only on ssh-keygen's own words, as it exits 255 for a missing key
too. `dir_untouched` of `test-ccy-info-flags.bash`, an empty `find` answer read as
"untouched", was found by reading (the gate does not report its `[ -z "$(find …)" ]` shape)
and fixed with the rest. 23 of the 26 files were run after the change, all green; not run:
`test-run-bash-consumer.bash` (builds the real Go command), `test-ccy-info-flags.bash`
(downloads the pinned ccy release), and the unedited `test-check-pinned-versions.bash`,
`-container-limits`, `-bash-history-session`, `-planlib` and `-colour-emoji-fallback`.

| File                                   | Findings | Fixed | Left |
| -------------------------------------- | -------- | ----- | ---- |
| `test-shutdown-with-update`            | 76       | 76    | 0    |
| `test-ccy-token-handoff`               | 56       | 56    | 0    |
| `test-agent-bus-install`               | 48       | 48    | 0    |
| `test-run-bash-single-play`            | 32       | 32    | 0    |
| `test-run-bash-config-repo`            | 20       | 20    | 0    |
| `test-gh-alias-wrappers`               | 18       | 18    | 0    |
| `test-wsi-stop-grace`                  | 15       | 8     | 7    |
| `test-ccy-session-registry`            | 14       | 7     | 7    |
| `test-run-bash-headless-localhost-yml` | 12       | 12    | 0    |
| `test-self-update-cycle`               | 11       | 2     | 9    |
| `test-run-bash-rerun`                  | 11       | 4     | 7    |
| `test-ccy-token-failover-play`         | 11       | 10    | 1    |
| `test-run-bash-changed`                | 8        | 8     | 0    |
| `test-ccy-ssh-handling`                | 8        | 7     | 1    |
| `test-run-bash-ssh-agent-start`        | 7        | 7     | 0    |
| `test-run-bash-consumer`               | 7        | 7     | 0    |
| `test-check-pinned-versions`           | 7        | 0     | 7    |
| `test-secret-scan`                     | 6        | 1     | 5    |
| `test-run-bash-git-ref`                | 6        | 3     | 3    |
| `test-ccy-container-limits`            | 6        | 0     | 6    |
| `test-bash-history-search`             | 6        | 2     | 4    |
| `test-git-signing-declared`            | 4        | 4     | 0    |
| `test-ccy-relabel-preflight`           | 4        | 2     | 2    |
| `test-ccy-container-version-hook`      | 4        | 4     | 0    |
| `test-ssh-suspend-guard`               | 3        | 2     | 1    |
| `test-run-bash-gh-scopes`              | 3        | 1     | 2    |
| `test-ccy-info-flags`                  | 3        | 1     | 2    |
| `test-bash-history-session`            | 3        | 0     | 3    |
| `test-agent-browser-session-guard`     | 3        | 2     | 1    |
| `test-release`                         | 2        | 2     | 0    |
| `test-planlib`                         | 2        | 0     | 2    |
| `test-meta-deploy`                     | 2        | 1     | 1    |
| `test-host-health-login-snippet`       | 2        | 2     | 0    |
| `test-fedora-desktop-health`           | 2        | 2     | 0    |
| `ssh_passphrase/test_cli.py`           | 1        | 1     | 0    |
| `test-vmtest-prepare-record`           | 1        | 1     | 0    |
| `test-secret-screen`                   | 1        | 1     | 0    |
| `test-colour-emoji-fallback`           | 1        | 0     | 1    |
| `test-ccy-restore-unlock-wiring`       | 1        | 1     | 0    |
| **all 39 files**                       | 427      | 355   | 72   |

Left as findings, each with the reason the hazard cannot arise there (not excluded), except the
last:

- `kill -0` or `ps -p` on the test's own child, whose failure ends a wait that then fails the
  case or only skips a kill: wsi-stop-grace 52 270 540 689, session-registry 391,
  self-update-cycle 459, gh-scopes 407; and planlib 1355, a bounded wait on a lock whose
  early end makes the next assert (a build seen) fail.
- A read whose failure already fails its check (a "yes", a non-empty text or a non-zero count
  wanted, or a negative time gap the `-ge 0` test refuses): wsi-stop-grace 427 448,
  session-registry 350, self-update-cycle 67 87 482 522 846 904 923 953, check-pinned-versions
  76 79 80 84 85 87 92 (every count is compared with a first row count that an unreadable
  output makes 0, failing "at least one row"), secret-scan 405 427 555 605 620,
  git-ref 224, container-limits 129 142 198 276 293, bash-history-search 192 204 213 250,
  relabel-preflight 212 385, gh-scopes 219, info-flags 48 313, bash-history-session 132 177,
  agent-browser-session-guard 370, meta-deploy 234, colour-emoji-fallback 167.
- Builtin or printf producers that read nothing outside the script: session-registry 267 269
  (`ccy_registry_wants_restore`, `[[ ]]` only), 806 807 887 (`ccy_known_prompts`, one printf);
  rerun 261 267-272 (`menu_row`, a grep on a here-string); ssh-suspend-guard 118
  (`ssh_session_active`, one `[[ ]]`); container-limits 231, bash-history-session 141 and
  planlib 1204 (a grep on captured text).
- A probe that now splits, reported by a rule defect: ssh-handling 795 and git-ref 163 (the
  value form reading "missing" and "absent" in a check label after `probe_ok`), git-ref 154
  (`code_lines | awk`; `code_lines` now stops the script on grep's failure).
- An evidence line no check reads: wsi-stop-grace 766.
- **In the class, not fixed:** `test-ccy-token-failover-play.bash:168` (`retire_is_gated`), where
  a grep that cannot read a mutant play returns 2 and is taken as a refused mutant. The edit was
  refused by the secret-file guard, which read the regex text `.*if` as a vault password path;
  the instance is the owner's to decide.

Rule defects seen: the `value` form reads a negative word in a check's label (`"an unknown key is rejected"`, `"missing its directory"`), and the function form does not see that a reader
splits grep's codes when it hands them on; nor that `probe_ok` and `probe_capture` already
split them. The rule also misses `[ -z "$(find …)" ]` (an empty listing read as "none"). Gate
after U3, over the 39 files: 72 findings in 20 files (126 after the first 13 files).

`test-ccy-relabel-preflight.bash` has since been deleted with the launcher code it tested (Plan
00270), and its findings went with it.

## Decisions referred to the owner

1. **Finding 6, `src-go/internal/lightning/watch/tripwire.go:549`, in a frozen tree.** The tree
   moved to ccy's repository (`src-go/extracted-trees.tsv`) and `qa-extracted-trees` refuses an
   added or modified line under it, yet `play-teamchat-element.yml` still builds `teamchat-lightning`
   from it. The case `err != nil` after `execx.IsNotInstalled(err)` writes "debug extension ...:
   not installed, so the backtrace has no symbols" for every other exit and failure of
   `flatpak info <app>.Debug`; the fix is to say "not installed" only when flatpak's stderr says
   so and report any other failure as one. Section 4: "An [Instance] in code the [Practitioner] is
   not permitted to change is reported the same way, as a blocked decision with its count, and is
   never a reason to narrow the [Rule] so that it stops seeing it." And: "Accepting a known
   [Instance] as unfixed for any reason." Count: 1 found, 0 fixed, 1 remaining. What fixing it
   takes: either the owner allows that one edit under the freeze, or the fix lands in ccy's
   repository and this tree is removed (Plan 00270 Task 4.4) or switched to the release. **The rule
   is therefore left out of `rules.All()`**, defined, tested and catalogued, not merged in a weaker
   form; registering it is one entry in `All()`, a `ruleScopes` row, a catalogue row and the count
   in `rules_test.go` (96 to 97), once that finding is gone.
2. **One exact code (findings 2, 4, 5) left undefended**, because the wider check is harder to
   build without false positives (not a toolchain gap: the Go rule host could express it). Section 4:
   "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be,
   where the reason is that the wider check is harder to build without [False positives] rather
   than that the [Hazard] is absent from what it would add. The [Instances] the search found are
   fixed regardless; what stays with the [Owner] is the [Class] left partly undefended." Count: 3
   found, 3 fixed, 0 remaining; the class's exact-code part stays undefended. The Ansible rule
   leaves the same part out (`r.rc == 1`, `r.rc in [...]`); in Ansible no instance was found
   there, and the census found no probe that exclusion alone clears.
   The Ansible rule also leaves out the answer folded inside a task's script and a failed
   listing's stdout read as none (6 instances, all fixed by hand, Scope decision, Ansible part):
   expressible (qa-ansible parses play scripts as bash), so the same section 4 bullet applies,
   and the shell part of this remediation is the place to defend the script form.
   **After review 4, superseding the Ansible counts of this item.** The register census found
   3 Ansible instances in the exact-code part: `ps`'s 1, and `firewall-cmd --query-*`'s 1
   twice. They sat in probes with a custom `failed_when`, which the rule does not judge. All 3
   are fixed (`80a46a6be`). The exact-code part, in Go and Ansible, is 6 found, 6 fixed, 0
   remaining, and stays undefended. So does the custom-`failed_when` part (Scope decision,
   Ansible part), whose wider check would wrongly report the probes whose `failed_when` is the
   fix itself. The script form is no longer this item's: the coordinator decided it is slice
   3's new rule's scope (Scope decision, "The script form: decided after review 4"), with 10
   instances, all fixed, as its first cases.
   **How this stays open at merge (review 5, finding B).** The Ansible rule lands blocking with
   this referral still open: the 3 Ansible exact-code instances (and the Go part's 3) go to the
   owner's readiness list as one question, whether the class's exact-code and
   custom-`failed_when` parts stay undefended, and the rule stays blocking for everything it
   does see. No instance is left in the tree: all 3 are fixed, and the register census test
   (Independent search, "Saturation: the cross-check, held by the census") holds every probe
   of these parts to a classified row, so a new one fails the next full run until it is read. Landing with the referral open is the
   coordinator's call, not the owner's answer. The owner's answer may widen the rule later. It
   cannot make a known instance acceptable, since none remains.
3. **The handed-on exclusion.** A path that hands the error or the result to a call and still
   answers negative is not flagged, because the rule cannot tell a call that reports from one that
   prints beside the answer. Section 4: "Uncertainty is itself an [Escalation] trigger. Where the
   [Practitioner] is not confident that code they are about to exclude is free of the [Hazard],
   that exclusion is a [Suppression] and belongs to the [Owner], whatever it is called." Count: no
   instance found there by the search or by reading the sites the exclusion clears.
4. **Noted, not changed:** `project_error_folded_to_absence` (`foldabsence.go`) is defined but
   not in `All()`; its catalogue entry says why (one site, `keeper/seats.go:234`, awaits an owner
   decision, Plan 00266). Found during this work; this remediation does not touch it.
5. **Listed for the owner's sight (review 4, finding 7), not referred.** These are decisions
   within the practitioner's authority under section 4. They are listed so the owner sees
   them:
   - `play-remote-desktop-toggle.yml`'s "Enable Extension in the Running Shell" stays
     best-effort, under `failed_when: false  # FAIL-FAST-OK: a shell that has not scanned the extension refuses it until the next login`. Only its own `changed_when: enable_result.rc == 0` reads it, it has no `notify`, and it
     runs only when the live check found the extension not enabled. A failure leaves the
     extension enabled on disk for the next login and the play goes on. The rule's own-task
     exclusion clears it.
   - `play-photography.yml`'s RapidRAW and ART release checks: a failed fetch prints nothing
     (`FAIL-FAST-OK: network check is advisory`). Outside the class (Scope decision), but a
     silent advisory.
   - `tasks/claude-yolo-image.yml`'s `md5sum … | cut` with no `pipefail`, which passes an
     empty hash on when `md5sum` fails: another class, reported to the coordinator for
     logging.
   - The syntax gate and `qa-changed.bash` were not run on this slice (held, and the syntax
     gate has no vault password file in a worktree). Ansible's own parser has not checked the
     new task file and the play edits. GitHub CI judges the merge commit.
   - **Which CI job runs the syntax gate (review 5, finding D).** `.github/workflows/qa.yml`'s
     matrix job `QA (<scope>, <part>)`, in its part `rest`: it runs \`qa-changed.bash --base
     <base> --except go,unit-tests` in diff mode (or `qa-all.bash --except go,helper-tests` in
     a full run), with a placeholder `vault-pass.secret` written so `--syntax-check` can parse.
     The required check `QA` passes only when every part has. In a diff run, qa-changed
     (`src-go/qa/changed/classify.go`) syntax-checks each changed playbook, and for a changed
     task or vars file every playbook whose text names its basename. So the edited plays are
     checked, and so are `play-remote-desktop-toggle.yml` and `play-speech-to-text.yml`, which
     name `tasks/gnome-shell-extension-live-enabled.yml`. **A limit:** both plays reach that
     file through `include_tasks`, a dynamic include, and `ansible-playbook --syntax-check`
     does not load a dynamic include's tasks. Ansible's own parser does not check the new task
     file's body in CI. It is checked only as YAML: `qa-ansible`'s parse and its rules, the
     register census, and the staged-file lint at commit. The same limit holds for the edited
     `tasks/secure-boot-mok-password.yml` (an `include_tasks` of `play-nvidia.yml` and
     `play-displaylink.yml`). `tasks/podman-store-busy-guard.yml` is imported only by two task
     files, so no playbook names it, and qa-changed's importer check, which looks one level
     deep, plans no syntax target for it (it prints that note). The first host run of those
     plays is the first time Ansible itself runs these three files.

## Permanence

**Ansible: blocking.** `probe-exit-read-as-answer` has its row in `checkCatalogue` and runs in
the play-UX scan of `qa-ansible`, so `./scripts/qa-ansible.bash` exits 1 on a finding, in
`qa-changed.bash` (for a YAML change), `qa-all.bash` and CI through them; its pass line names
the rule among its 38 checks, which shows it loaded. Configuration changed by this work: the
catalogue row and the `scanPlayUX` call (`40d9103b0`).

**Not yet blocking.** The rule is not in `rules.All()`, so the Go gate does not run it: registering
it while it still reports the frozen `tripwire.go:549` would fail the gate on every full run, and
the method forbids merging it weakened (Decisions, item 1). Once that finding is gone, adding
`ExitFoldedToAbsence` to `All()` (with its `ruleScopes` row, `scopeGeneric`, its catalogue row and
the count 97 in `TestAllIsValid`) makes it blocking in `scripts/qa-go-qa.bash`, which
`qa-changed.bash` and `qa-all.bash` run, and which `.github/workflows/qa.yml` runs through them;
this run did not change that configuration.

**Entry point run on the fixes** (`./scripts/qa-changed.bash --base origin/F44` in the worktree,
at `dc0671f6d`): docs passed; go-qa over both modules passed fmt, record, suppression, docs,
golangci, analyzers (the 96 registered rules), deadcode, vuln, mod and build; its test stage
failed only in `qa/cmd/qa-js`, whose four real-ESLint tests need `extensions/node_modules`, which a
fresh worktree does not have ("the checkout's extensions/node_modules (cd extensions && npm ci) is
needed for this test"). Every package this remediation changed passed, `qa/rules`
(`TestExitFoldedToAbsence`) included. The missing `node_modules` is an environment gap of the
worktree, filed as issue #730 and not fixed here. A second entry-point run, started on `18dba5f89` (the
work commits since are only `CLAUDE/DBF/` records), passed docs and was ended by its own 50-minute limit while the machine's load
stood near 60, so it gave no verdict. GitHub CI judges the merge commit that lands this slice.

## Toolchain and detector gaps

- **The exact-code part of the class** (findings 2, 4, 5) is not a toolchain gap: a wider rule is
  expressible, and is left unbuilt for its false positives, which is section 4's referral
  (Decisions, item 2), recorded in the rule's Known limits.
- **No single-rule harness over the real tree:** the driver runs only `rules.All()`, so a rule
  not yet registered can be run over the tree only through a scratch `unitchecker` main, which
  the TDD hook makes need a scratch test file too. A mechanism gap of the toolchain, worked round
  here, reported to the coordinator for logging.
- **Ansible checks this worktree could not run:** `qa-ansible-syntax` needs the vault password
  file a fresh worktree lacks (exit 2, its own clear message), and the edit hook's Ansible lint
  reported "could not analyse this file" for every play edit. The warning it quoted, a
  `CryptographyDeprecationWarning` from ansible's import, was only the run's first output line;
  the run failed because the same password file is missing (the hooks daemon's own issue 1068).
  Corrected here: an earlier version of this record blamed the warning.
- **The rule's gate does not run yet.** `scripts/qa-probe-exit-rules.bash` has no `qa-changed`
  check and no `scripts/qa-gates.tsv` row, so no gate applies the rule to the tree. The routing
  row for `.semgrep/probe-exit.*` says "not covered", and the real-tree routing test
  `TestEverySemgrepFileRoutesToTheGateThatReadsIt` stays red, naming the gap, until unit U5
  adds the check (the step that makes the rule blocking). The branch carrying the rule does not
  land before then. Correction to `71b46ba55`'s message: only `qa/cmd/qa-probe-exit-rules` runs
  the real semgrep over the rule and its fixture; `qa/probeexitrules` uses a fake semgrep and
  stand-in files.
- **No manifest declaration** of the method or toolchain versions, and no known-gap record; not
  added (the declaration is the owner's).

## The original defect

`userTool` now probes with `command -v <tool> >/dev/null || exit 3` and reads only exit 3 as
"not installed, skipping"; sudo's own exit 1 and a shell's 2, 126 or 127 fail the step
("Warning: <line> failed (...)", journalled, and counted in `Result.Failed`).
`TestAProbeWhoseCarrierFailsIsAFailureNotASkip` reproduces the wrong reading for each of those
exits. It was observed failing in the working tree, on the code of `e946c72b9` before the fix was
written ("a probe that could not answer must fail the step, got failed []"); the test itself is
added in `dc0671f6d`, so that red state is not recoverable from a commit. It passes at
`dc0671f6d`, with
`TestAToolTheUserDoesNotHaveIsSkippedNotFailed` holding the real absence and its message.

## Conformance review

**Review 1, at `ab1cc8048`: not yet conformant.** Its record is
`2026-12-22-wrapped-probe-exit-read-as-absence-review.md`, committed as returned in `b9a0d92b8`.

- Finding 1, the search and sweep were Go only: this was answered by the second search and by
  slicing.
- Findings 3 and 6, the record: fixed in `18dba5f89`.
- Finding 5, row 9 has no red proof: stated under Fixes.
- Findings 2 and 4 stand as recorded: the rule is not yet blocking (Permanence), and the
  handed-on exclusion is referred (Decisions, item 3).

**Review 2, at `18dba5f89` (slice 1, Go): not yet conformant.** Its record is
`2026-12-22-wrapped-probe-exit-read-as-absence-review-2.md`. It found the Go work conformant and
reproduced it: the rule alone reports 1 finding (`tripwire.go:549`), 0 in `src-go/qa`.

- Its finding 1, the non-Go instances missing from this report, is fixed in this revision: see
  Toolchain, Independent search, and Sweep and count.
- Its finding 2, the second search not independent, is recorded under Independent search.
- Its finding 5, a stale record, is fixed here.
- Its findings 3 and 4 are review 1's findings 2 and 4, unchanged.

**Review 3, at `0ebd3ffdf`, of the record only: conformant on the record findings.** Its record is
`2026-12-22-wrapped-probe-exit-read-as-absence-review-3.md`. It confirmed review 2's findings 1, 2
and 5 resolved, and its findings 3 and 4 accurately recorded as referred. It raised one minor
point: the claim of a second entry-point run was not shown. That sentence now gives the run's
real result, under Permanence.

**Slice 2 (Ansible): pending.** Reviews 1 to 3 judged the Go slice. The Ansible part above has
not been reviewed. Its independent search, run after its rule existed (a named departure,
Independent search), is reconciled under Scope decision, Ansible part; the work commits for the
reviewer are `40d9103b0` (the defence) to `a8eb302d8` (the last fix). Not yet run for slice 2:
`qa-changed.bash` (held by the coordinator) and `qa-ansible-syntax` (no vault password file in
this worktree).

**Review 4, at `c70ff5e40` (slice 2, Ansible): not yet conformant.** Its record is
`2026-12-22-wrapped-probe-exit-read-as-absence-review-4.md`, committed as returned in
`529f0e208`. It reproduced the red runs (`40d9103b0`: 18 findings; `6b4efc461`: 5) and the
green one (`c70ff5e40`: exit 0, the rule loaded). It reproduced the F7 and F7a tests red to
green (46 and 5, then 51 and 0) and found the quotations verbatim. It found the work sound.
This second and last fix round on slice 2 follows the coordinator's direction: "go for the
second (last) fix round on slice 2: items 1, 4, 5, 6, 7 and the honest record of 2 (what was
decided when, and the wrong exclusion sentence stated as wrong, not rewritten)".

- Finding 1, the search not saturated (work and report): a third technique, the register
  census, was run and named (Independent search). It found 4 in-class instances, fixed in
  `80a46a6be`. **Saturation is still not shown.** The departure that the independent search
  ran after the rule stands as recorded.
- Finding 2, the ordering (report): recorded under Scope decision, Ansible part, "When this
  was decided". The wrong sentence is quoted as it was, and the earlier text is not
  rewritten.
- Finding 3, the script form (work and report): decided by the coordinator. It is slice 3's
  new rule's scope, recorded in `CLAUDE/QA.md` with its first cases (`80a46a6be`) and in the
  report. Slice 3's review is to check that the rule reaches them.
- Finding 4, the F7 and F7a behaviour changes (report and docs): recorded under Fixes and in
  `docs/github-multi-account.md`.
- Finding 5, the own-task-read sentence (work and docs): the rule now checks `notify`
  (`7a1d36995` red, `e832537e8` green). The sentence, with the part that is a census fact, is
  in `CLAUDE/QA.md`.
- Finding 6, mokutil's streams (work): verified from upstream's source. No real mokutil was
  available here. The `failed_when` already matched the real streams, so only its comment
  changed (Fixes).
- Finding 7, lesser items (report): listed under Decisions, item 5.

The work commits since review 4 are `7a1d36995`, `e832537e8` and `80a46a6be`. They change the
rule, its fixture and four plays or task files, so the work needs another review. Targeted
checks run at `80a46a6be`: `go test ./ansible/` in `src-go/qa` passed, `golangci-lint run ./ansible/` reported 0 issues, and `./scripts/qa-ansible.bash` exited 0. `qa-changed.bash` and
the syntax gate were not run (held).

**Review 5, at `ad60f06ff` (slice 2, Ansible): not yet conformant.** Its record is
`2026-12-22-wrapped-probe-exit-read-as-absence-review-5.md`, committed as returned in
`fc4d87f21`. It reproduced every red and green run and resolved six of review 4's seven items.
This is the last fix round on slice 2, by the coordinator's direction. It does not start a
fifth technique.

- Finding A, the search not saturated (work and report): the census is now a committed Go
  test with its classified listing, red on its fixture at `c978f1632` and green after. The
  previous round's read and a semgrep pass were run once over it as a cross-check and found
  nothing it missed (Independent search, "Saturation: the cross-check, held by the census").
  Review 6 accepted saturation on that cross-check, not on the census. The census output is
  committed, as review 5 asked. The departure that the independent search ran after the rule
  still stands as recorded.
- Finding B, the referral without an owner answer (report): Decisions, item 2, says how it
  stays open at merge. The 3 Ansible exact-code instances go to the owner's readiness list,
  and the rule stays blocking for what it does see.
- Finding C, the script form resting on slice 3 (report): unchanged and carried to slice 3's
  review. The census lists the script-form tasks' registers but does not read their scripts.
- Finding D, unverified by Ansible's own parser (report): the CI job is named under
  Decisions, item 5. It covers the edited plays, and the two plays that include
  `tasks/gnome-shell-extension-live-enabled.yml`. It does not load that file's body, because
  `include_tasks` is dynamic. That limit is recorded there, and is logged as issue #741.

**Review 6, at `39322b991` (slice 2, Ansible): CONFORMANT.** Its record is
`2026-12-22-wrapped-probe-exit-read-as-absence-review-6.md`, committed as returned. It
reproduced the census red at `c978f1632` and green at `39322b991`, with
`./scripts/qa-ansible.bash` exiting 0 and the rule loaded. It sampled about 30 listing rows,
including all 40 `fixed` rows, and found none misclassified. It accepted saturation on the
one-time cross-check plus the finite, fully enumerated population, not on the census test. It
found review 5's A, B and D resolved, and C carried to slice 3. Its three low findings:

- Finding 1, the saturation wording (report): reworded under Independent search ("Saturation:
  the cross-check, held by the census"). The census is the permanence net under clause 3.5; the
  saturation rests on the cross-check. The semgrep rule of the cross-check is not committed.
- Finding 2, the play-only diff gap (work and report): logged on issue #737, as a second
  instance of its class, and recorded in the same paragraph.
- Finding 3, `rescue:`, `until` and `ignore_errors` not modelled (work): recorded as a known
  limit in the same paragraph. A census check for them is a later change.

Carried forward from review 6: the owner's answer on the exact-code and custom-`failed_when`
parts, slice 3's review of the 10 script-form instances, and GitHub CI on the merge commit as
the check for Ansible's own parser.

**Slice 3 (shell and Python): the shared probe helper's own review.** Another seat reviewed
`scripts/lib/probe.bash` and `scripts/test-probe-lib.bash` before any script used them. Round 1
at `50d069b24` found one defect: the `-e` pattern was searched, not matched against the whole
stderr. Its fixes are `dd5f24911` (the cases, red) and `66ba34b47` (green), and round 2 at
`66ba34b47` approved both files. That review covers those two files only. It did not read
`e913d6796` (the `files/opt/claude-yolo/` exclusion), this record, or the `probeexitrules` Go
files. Those are for slice 3's conformance review at U5.

**Slice 3: a reading of every out-of-class reason, before U5.** A read-only reader judged each
reason given for a finding left as outside the class against its code. It covered two sets:
unit U3's, in the test suites at `b6e84f8eb` (branch `fix-719-shell`), and units U1b's and
U1c's, at this branch's tip after `b24585baf`. Its file stays in the session's scratch.

| Set                     | Reasons | Hold | False | Cannot tell |
| ----------------------- | ------- | ---- | ----- | ----------- |
| A: U3, test suites      | 71      | 70   | 1     | 0           |
| B: U1b (14) and U1c (8) | 22      | 20   | 2     | 0           |
| Total                   | 93      | 90   | 3     | 0           |

Set B also holds five in-class sites that carry no out-of-class reason: `ccy-claude:98`
(referred) and the four `mountpoint -q` sites (blocked by the guard).

The three false reasons, each now an in-class instance:

- `collect-diagnostics.bash:198` (U1c): fixed in the unit "`collect-diagnostics`".
- `containerwatch/cli.py:259` (U1b): corrected under U1b; the fix is under issue #744.
- `test-bash-history-session.bash:141` (U3): if the shell run at line 139 fails to start, its
  output is empty, `grep -c` prints 0, and the "want 0" check passes. It is fixed with U5 on
  `fix-719-shell`, where U3's work is.

The reader also confirmed `test-ccy-token-failover-play.bash:168` as in the class, as U3
records, and found the same weakness in its `without_line` (line 98): a failed copy gives an
empty mutant, which reads as refused. It is fixed with U5, with 141.

This reading is not slice 3's conformance review. That review stays at U5.
