# Defence Before Fix report: a runnable Python file that can run only as a module (issue #708)

## Specification followed

Defence Before Fix method specification `SPEC.md` 1.1.0, `DETECTOR-SPEC.md` 1.0.0 and
`TOOLING-SPEC.md` 0.2.0. The refresh script read all three from its cache. The project prompt
was the copy generated from that `SPEC.md`.

## Toolchain

- **Languages:** the class is spelt in Python. The guide used was `references/toolchain/python.md`.
  The callers that run a helper (bash, YAML, systemd units, Go) were searched as callers only
  (see Independent search): a caller cannot carry the hazard, which sits in the file that is run.
- **Manifest declaration:** none for Python. The project has no `pyproject.toml`; ruff is pinned
  by `ruff.toml` and the QA scripts.
- **Entry point:** `scripts/qa-changed.bash` while iterating, and `scripts/qa-all.bash` (CI
  `.github/workflows/qa.yml` line 472). Listing: `scripts/qa-gates.tsv` and the `CLAUDE/QA.md`
  gate table. Identifier resolution: the rule id names its section in `CLAUDE/QA.md`.
- **Rule host:** Semgrep, a rule in `.semgrep/` run on the project's `sttrules` engine. That is the
  project's own host for Python rules (CLAUDE.md: "Bash, YAML, Python: a semgrep rule in
  `.semgrep/` with its fixture"). Ruff has no rule for this class. Its `E402` is the opposite check:
  it flags a module-level import placed after code, the bootstrap included.
- **Single-rule harness:** `sttrules` proves the rule against `.semgrep/path-run-import.py` (its
  `ruleid:` and `ok:` lines) before every run. The real-semgrep tests of
  `src-go/qa/cmd/qa-path-run-import` hold the two all-silent fixtures (see Toolchain and detector
  gaps).
- **Calibration:** the project records none for Semgrep. Severity ERROR, blocking, no allowlist.
- **New gate:** `scripts/qa-path-run-import.bash` (command `src-go/qa/cmd/qa-path-run-import`,
  spec `PathRunImport`). It is a `qa-gates.tsv` row (qa-all), and the `qa-changed` check
  `path-run-import` runs for any changed Python file (`SPEC-qa-changed.md` B82). The
  `qa-changed` golden scenarios were repinned with `-update-deviations`.

## Defect and class

- **Originating instance:** `helpers/play_ledger/changed_plays.py`. Its `__main__` block is at
  line 732 and its first `helpers` import at line 89 (F44 before the fix). Run as
  `python3 helpers/play_ledger/changed_plays.py`, it fails with
  `ModuleNotFoundError: No module named 'helpers'`.
- **Class:** a Python file with a top-level `if __name__ == "__main__":` block that imports this
  repository's own `helpers` or `tests` package (bare, dotted, from-import or aliased, at module
  level or in a function) before putting the checkout root on `sys.path`.
- **Hazard:** run by path, Python puts the script's own directory on `sys.path`, not the
  checkout root. So the import fails before the `__main__` block runs. The `__main__` block says
  the file is a command, and a reader runs a command by path.

## Rule

- **Identifier:** `path-run-import-unbootstrapped`, in `.semgrep/path-run-import.yml`.
- **Message:** "path-run-import-unbootstrapped: this file has a __main__ block but imports this
  repository's own package before putting the checkout root on sys.path, so running it by path
  fails with ModuleNotFoundError. Insert the root, derived from __file__, before the first such
  import. See CLAUDE/QA.md "path-run-import-unbootstrapped"."
- **Documentation:** `CLAUDE/QA.md`, section `path-run-import-unbootstrapped`, and its gate-table
  row.
- **Width:** every import form of `helpers` or `tests`: `import M`, `import M as A`,
  `from M import N`, `from M import N as A`, and `from M import a, b`, where M is `helpers`,
  `tests` or a dotted name under them. It covers module level and function bodies, in any file
  with a top-level `__main__` block.
- **What it credits:** a `sys.path.insert(...)` or `sys.path.append(...)` before the import, in
  the same block or an enclosing one. A call after the import does not count, in a function or anywhere else (widened
  after the conformance review; see Proof). The rule does not check which directory the call adds
  (Scope decision).
- **Deliberately excluded:**
  - A file with no `__main__` block. It is a library: it is imported by name, so `sys.path` is
    the importer's.
  - A file whose imports are stdlib or third-party only. A path run of it works.
- **Next wider rule considered:** the same check over a file with no `__main__` block that is
  executable with a Python shebang, because such a file also runs its module body by path. Not
  built: among the 23 executable tracked `.py` files, none imports `helpers` or `tests` without a
  `__main__` block (`git ls-files -s`, mode 100755, read for imports). The hazard can arise
  there, so leaving this unbuilt is the owner's call under section 4 (Decisions, item 1).

## Proof

- **Red commit:** `0458f5f0a`, "DBF #708: path-run-import-unbootstrapped, the defence red". It
  is a commit of its own, with no instance fixed.
- **Fixture:** `sttrules` proves the rule against `.semgrep/path-run-import.py` on every run
  ("proved: path-run-import-unbootstrapped").
- **On the real tree:** `scripts/qa-path-run-import.bash` exits 1 with 91 findings in 59 files:
  50 under `helpers/`, 7 under `tests/` and 2 under `CLAUDE/Plan/`. Every file was scanned (exit
  1, not 2). The originating instance is among them.
- **Widening, red then green:** the conformance review asked whether a `sys.path` call placed
  after the import is credited. A probe showed it was, inside a function: the rule's second
  exclusion credited any function whose body held a `sys.path` call anywhere.
  - Red `ff7bcfb7e`: the fixture gains `import_before_its_insert`, an import followed by an insert
    in the same function. The unchanged rule fails its proof: "missed lines [49]".
  - Green `0cb7ff2ad`: the function-wide exclusion is removed. The remaining one, a call
    followed by the import in the same block or an enclosing one, covers the guarded case. The
    gate proves the rule and finds 0 in 448 files, and the command's Go tests pass. No file in
    the tree had that shape, so nothing new was found.
- **Widening, red then green, the credited methods:** the review also noted that the credit took
  any `sys.path` method.
  - Red `ec90b28e3`: the fixture gains `import_after_a_removal`, a `sys.path.remove` followed by
    the import. The rule fails its proof: "missed lines [59]".
  - Green `3c826d5dc`: only `sys.path.insert` and `sys.path.append` are credited. The gate proves
    the rule and finds 0 in 448 files, and the command's Go tests pass.

## Independent search

- **Search file:** `CLAUDE/DBF/2026-12-23-helper-path-run-search.md`. It is the
  independent-searcher's report, committed verbatim in `43dcbf6a1` before the rule existed. Its
  one change is the checkout path, replaced by `<checkout>`.
- **Technique 1, text search:**
  - It counted the census of the 62 `helpers/` files with a `__main__` block, split 50 with an
    own-package import and 12 without.
  - It established the absences: no relative imports, no `__init__.py` under `helpers/`, no
    path-run guard, no `.pth` or `sitecustomize`.
  - It found every `-m` caller, and showed that no caller runs a failing file by path.
  - Reading could not have covered the whole tree for these counts and absences.
- **Technique 2, reading:**
  - The live path run at `tasks/element-team-ca.yml:79-81` is safe, because `nss.py` imports
    only the stdlib.
  - `consent_check.py` and `callback_plugins/play_ledger.py` carry a guard on a nearby line.
  - The `argparse` `prog=` strings and docstrings name the working form but guard nothing.
  - A text search cannot judge what a target file imports, or whether a guard comes first.
- **Technique 3, running each file by path.** It was chosen after the rule had run, so it is not
  one of the two techniques clause 3.1 asks for, chosen beforehand. It is recorded as an added
  check, and it covers `tests/` only:
  - A scratch script ran every tracked runnable `tests/` file that imports `helpers` or `tests`
    by path, with `python3 -I <file> -h`, from a directory outside the checkout. `unittest.main`
    prints its usage only once every module-level import has succeeded, and runs no test.
  - At the red commit, 167 files ran and 7 failed with `ModuleNotFoundError`: exactly the 7 the
    rule found under `tests/`. At the tip, 167 ran and 0 failed.
  - This checks the 83 test files whose insert has another form (`REPO_ROOT`, or a
    `dirname(__file__)/../../..` chain). The rule credits those forms without proving they name
    the root, and the depth test does not read them.
- **Found by the search and missed by the rule at first:** nothing. The rule's first version
  missed the single-name `from helpers import x`; its own fixture caught that, and the form was
  added before the red commit.
- **Found by the rule and missed by the search:**
  - `tests/helpers/git_trusted_remotes/test_play_org_query.py` and
    `tests/helpers/qa_environment/test_textual_bindings.py`. The search's
    `grep -L "sys\.path|__file__"` was fooled by a `__file__` used elsewhere in each file.
    Technique 3 confirms both as real instances.
  - `CLAUDE/Plan/00161-agent-team-bus-matrix/test_acceptance_check.py`, which the search marked
    "unsure". It imports `helpers` in functions, with no guard.

## Scope decision

**When this was written.** The skill asks for this section before the sweep and the fixes. It was
not committed then. Before the fixes, working notes recorded one part of the reconciliation:
the two `tests/` files the search had missed, which the rule caught. The fix sub-agent was given
the gate's full list of 59 files. The rest of this section (each part of the class, each search
finding marked, the Part B sentences) was written with the report, after the fixes. The order
cannot be repaired after the fact; it is recorded here as it happened.

The class sentence, unchanged: "a Python file with a top-level `if __name__ == "__main__":` block
that imports this repository's own `helpers` or `tests` package (bare, dotted, from-import or
aliased, at module level or in a function) before putting the checkout root on `sys.path`."

**The parts of the sentence:**

| Part                                         | Detected by the rule? | How it was shown                                                                                                                                                                                                                                   |
| -------------------------------------------- | --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| a top-level `__main__` block                 | yes                   | `pattern-inside`; `path-run-import-nomain.py` (a library) is held silent by the command's Go tests                                                                                                                                                 |
| `helpers` or `tests` package                 | yes                   | `metavariable-regex ^(helpers\|tests)(\.\|$)`; fixture `ruleid:` lines for both                                                                                                                                                                    |
| bare, dotted, from-import, aliased           | yes                   | one `ruleid:` fixture line per form                                                                                                                                                                                                                |
| at module level or in a function             | yes                   | fixture; on the real tree, `test_acceptance_check.py` (function-level) is flagged                                                                                                                                                                  |
| before putting the checkout root on the path | in part               | the rule credits an earlier `sys.path.insert` or `sys.path.append`. Whether that call names the root is checked by `tests/helpers/test_path_run_bootstrap.py` for the `parents[N]` form, and by Technique 3 today for every other form in `tests/` |

**Every finding in the search file:**

| Finding                                                                    | Marked                                         |
| -------------------------------------------------------------------------- | ---------------------------------------------- |
| the 50 `helpers/` instances (§1a), the reported one included               | caught by the rule (50 of 50)                  |
| the 5 `tests/` instances (§3a)                                             | caught by the rule (5 of 5)                    |
| `CLAUDE/Plan/00211-…/spike_probe.py` (§3b)                                 | caught by the rule                             |
| `CLAUDE/Plan/00161-…/test_acceptance_check.py` (§3b, "unsure")             | caught by the rule; it is an instance          |
| the 12 stdlib-only `__main__` files (§1b), `nss.py` among them             | outside the class (Part B sentence below)      |
| `CLAUDE/Plan/00201-…/consent_check.py` (§3b, guarded)                      | outside the class: it carries the fix          |
| `callback_plugins/play_ledger.py` (§3c, guarded, no `__main__`)            | outside the class (sentence below)             |
| `helpers/pingbus/statusline.py` function-level imports, no `__main__` (§1) | outside the class (sentence below)             |
| the `-m` callers (§2a) and the non-runs (§2b)                              | outside the class: callers, not runnable files |

**The Part B sentences, each confirmed by search:**

- **No own-package import** (the 12 stdlib-only files): "A file that imports nothing from
  `helpers` or `tests` needs nothing on `sys.path` beyond what Python puts there itself, so a
  path run of it cannot fail this way." The search read the import lists of all 12 (§1b).
- **No `__main__` block** (`callback_plugins/play_ledger.py`, `pingbus/statusline.py`, and every
  library module): "A file with no `__main__` block is imported by name, so `sys.path` is set by
  whatever imported it, and a path run of it does nothing a reader would run it for." The check
  under Rule found no executable own-package importer without a `__main__` block, so no such
  file runs by its shebang.

**In-class miss: a `sys.path` call that does not name the root.** The rule credits an earlier
`sys.path.insert` or `sys.path.append`, so an insert of the wrong directory satisfies the rule and still fails. Semgrep
cannot work out which directory a call adds: that takes the file's depth and the value of a
variable. This is closed by a second check and by measurement, not by widening the rule:

- **The `parents[N]` form:** `tests/helpers/test_path_run_bootstrap.py` reads every
  `sys.path.insert(_, str(Path(__file__)....parents[N]))` under `helpers/`, `tests/` and
  `CLAUDE/Plan/`, and asserts that `parents[N]` is the checkout root. It runs in
  `qa-helper-tests` on every QA run, and holds all 59 fixes.
- **Every other form** (`REPO_ROOT` variables, `dirname` chains, a computed root such as
  `consent_check.py`'s `_checkout_root()`): Technique 3 ran all 167 runnable `tests/` files by
  path, with 0 failures. No instance exists today. No standing check holds a future file of these
  forms; that gap goes to the owner (Decisions, item 2).

Clause text relied on, quoted verbatim from `SPEC.md` 1.1.0:

- Clause 3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn
  too narrowly and the [Rule] MUST be widened until it catches them." The search found no
  instance the rule missed, so no widening was owed.
- Clause 3.1, on the next wider rule: "the next wider [Rule] that was not built, with the
  reason".
- Clause 3.3 Part B: "Can the [Practitioner] write down why the [Hazard] cannot arise in the code
  being excluded? If they can, the exclusion is a [Narrowing], it is theirs to make, and they
  record that sentence." And: "The sequence is: write the sentence; confirm it by search, the way
  clause 3.1's search confirms the [Class], so that the excluded code is looked at and not
  assumed; record both."
- Section 4, for the two referrals: "Leaving unbuilt the next wider [Rule] that clause 3.1
  required the [Practitioner] to name, where it was rejected because no [Instance] of it exists
  today rather than because the [Hazard] cannot arise there." And: "Leaving a [Rule] narrower
  than an independent search under clause 3.1 showed it should be, where the reason is that the
  wider check is harder to build without [False positives] rather than that the [Hazard] is absent
  from what it would add."

## Sweep and count

- **Scope:** every Python file git would publish (448 files), from the project's shared
  discovery list. The project had no recorded scope, so this is recorded as its decision. The 448
  reconcile with the 453 tracked `.py` files:
  - less 12 under `.semgrep/`, the rules' own fixtures, which hold the patterns on purpose;
  - less 1 under `.claude/ccy/`, a daemon-owned tree the discovery table drops;
  - plus 8 extensionless files with a Python shebang under `files/home/.local/bin/`.
- **Scan:** Semgrep runs with the gate's `--timeout=120`. The default 5 s timed out on 4 large
  files, which would have dropped them silently. With the gate's flag, every file was scanned and
  none was reported unscanned.
- **Count:** 91 findings (import sites) in 59 files: 50 under `helpers/`, 7 under `tests/`, 2
  under `CLAUDE/Plan/`. No narrowing was applied.

## Fixes

All 59 files are fixed, by one form: before the first own-package import,
`sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[N]))`, with `N` naming the
checkout root. 57 files spell it `pathlib.Path`. Two tests that already imported `Path`
(`containerwatch/test_cpu_sampler.py`, `dconf/test_staleness.py`) spell it `Path`. Ruff accepts
it with no `E402` ignore.

| Commit      | Tree                                        | Files | Depth        |
| ----------- | ------------------------------------------- | ----- | ------------ |
| `491d2c0aa` | `helpers/` (the 49 other than the original) | 49    | `parents[2]` |
| `c06a1e5d0` | `tests/`                                    | 7     | `parents[3]` |
| `2dfd65e3f` | `CLAUDE/Plan/`                              | 2     | `parents[3]` |
| `7b26ac585` | the original, `changed_plays.py`            | 1     | `parents[2]` |

- **By pattern:** a sub-agent applied the one form to all 59 files, grouped by tree.
- **Checked on every file, not sampled:**
  - Each of the 59 added inserts has the expected form (`git diff`, tallied).
  - The depth test asserts each `N` names the root.
  - The gate finds 0 in 448 files at the tip.
  - Ruff passes on every changed file.
- **Run:** the 8 changed `tests/` modules (the 7 fixes and the new test) pass under `unittest`,
  175 tests. Technique 3 runs all 167 runnable test files by path, with 0 failures. Of the 50
  helpers, only `changed_plays.py` was run by path, by the test below. The other 49 are held by
  the depth test and the gate. They were not executed, because a helper's `__main__` may act on
  the system.
- **No suppression:** no instance was satisfied by an exclusion, an allowlist or a `noqa`. No
  file's imports were moved into a function to escape the rule.

## Decisions referred to the owner

Both referrals leave the rule merged at full width for what it checks. Neither is a known
instance left unfixed: the count fixed is 59 files, and the count remaining is 0.

1. **The next wider rule: executable files with no `__main__` block.**
   - Falls under "Leaving unbuilt the next wider [Rule] that clause 3.1 required the
     [Practitioner] to name, where it was rejected because no [Instance] of it exists today
     rather than because the [Hazard] cannot arise there."
   - **What:** an executable `.py` file with a Python shebang and no `__main__` block runs its
     module body by path too. Fixed 0, remaining 0: none exists among the 23 executable files.
   - **What stopped it:** no instance exists, so it was not built unasked.
   - **To build it:** a second `pattern-either` branch keyed on the file mode, which Semgrep
     cannot read. It would take a pre-filter in `qa-path-run-import` that lists executable files.
2. **The root of a non-`parents[N]` insert.**
   - Falls under "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it
     should be, where the reason is that the wider check is harder to build without \[False
     positives\] rather than that the [Hazard] is absent from what it would add."
   - **What:** a known part of the class left unpinned. The rule credits an earlier
     `sys.path.insert` or `sys.path.append`. The depth test proves the `parents[N]` form names the root, but no standing check
     holds an insert of any other form. The 83 existing test files of other forms are proven
     only by Technique 3's one run. Fixed 0, remaining 0 (167 of 167 run by path); a future file
     of another form with a wrong root would pass every check.
   - **What stopped it:** proving another form statically means evaluating a variable or a
     `dirname` chain. Requiring the `parents[N]` form instead would flag those 83 correct files.
   - **What to try next:** add Technique 3 to `qa-helper-tests` as a standing test (run each
     runnable test by path with `-h`). Or rewrite the 83 inserts to the `parents[N]` form, after
     which the rule can require that form.

## Permanence

- **Blocking checks:** the rule is blocking, with no allowlist. It is a `qa-gates.tsv` row in
  `qa-all.bash`, and the `qa-changed` check `path-run-import` for any changed Python file. CI runs
  both entry points: `.github/workflows/qa.yml` runs `qa-changed.bash` on a `ci/<topic>` push and
  `qa-all.bash` on a full run (line 472). This run read that file and did not change it.
- **Rule docs:** `CLAUDE/QA.md` states what the rule credits, what it leaves out and why, and
  the case it does not cover (`0cb7ff2ad`, `3c826d5dc`).
- **Green run:** at `3c826d5dc`, `scripts/qa-path-run-import.bash` printed "proved:
  path-run-import-unbootstrapped" and "passed: 448 failed: 0". That shows the rule was loaded and
  proved in the run.
- **Through the entry point:** the full local `qa-changed.bash` run is held for load. The green
  run through the entry point will be CI's QA on the landing merge commit, and its run id is
  recorded at landing.

## Toolchain and detector gaps

- **One fixture per language.** The `sttrules` engine proves a rule against one fixture per
  language on every run. `path-run-import-nomain.py` and `path-run-import-bootstrapped.py` are
  all-silent fixtures, so they are held by the real-semgrep tests of
  `src-go/qa/cmd/qa-path-run-import`, not on each gate run.

- **Semgrep's default timeout.** The 5 s default skips large files with only a warning. The gate
  passes `--timeout=120`, and any direct run must do the same.

- **A brief rule broken during wiring.** The sub-agent that wired the gate made its five edits to
  `src-go/qa/changed/checks_test.go` through a Python heredoc, not Edit or Write. That route
  skips the pre-write content guards. Checked afterwards:

  - the word diff is the template's 4 insertions, 0 deletions;
  - the name scan finds 0;
  - `gofmt`, `golangci-lint ./changed/` and `go test ./changed/` are clean.

  The team's coordinator was told, and it is recorded here.

## The original defect

- **Fix:** commit `7b26ac585` puts the checkout root on `sys.path` in `changed_plays.py`
  (`parents[2]`) before its first `helpers` import.
- **Test:** `tests/helpers/test_path_run_bootstrap.py`, added red in `32e28b5b2`:
  - `test_changed_plays_runs_by_path_from_outside_the_checkout` runs
    `python3 -I helpers/play_ledger/changed_plays.py --help` from a temporary directory. At
    `32e28b5b2` it fails with `ModuleNotFoundError`; at `7b26ac585` it passes.
  - `test_every_runnable_file_inserts_the_checkout_root` is not red at `32e28b5b2`. It passes
    there, because 82 files already carried a correct `parents[N]` insert. It holds the depth of
    every insert from then on, the 59 fixes included; it is not a reproduction of the defect.
    (The draft said it failed at `32e28b5b2`. That came from a run on a `git archive` copy, where
    the test's `git ls-files` finds no file; the conformance review corrected it.)

## Conformance review

**Review 1**, on the work commits `0458f5f0a` to `7b26ac585` and the draft report `7b2f4f4cd`.
It is in `2026-12-23-helper-path-run-review.md`.

- **Reproduced:** red at `0458f5f0a` (91 findings in 59 files, exit 1), green at `7b26ac585`
  (448 passed, 0 failed, exit 0), Technique 3 (7 failures at red, 0 at the tip), and the
  original defect's test.
- **Not run:** `qa-changed.bash` and `qa-all.bash`, which are held for load.
- **Verdict:** not yet conforming, on one finding about the work and two about the report.

**The findings, and what resolved each:**

1. **Report:** the depth test was wrongly said to be red at `32e28b5b2`. The Original defect
   section is corrected.
2. **Report:** the Scope decision was not written before the sweep. This is recorded under Scope
   decision. It cannot be repaired after the fact.
3. **Work:** the exclusions and what the rule credits were in the report only. The review also
   asked whether a call after the import is credited.
   - `CLAUDE/QA.md` now states them (`0cb7ff2ad`).
   - The probe showed a call after the import inside a function was credited. The rule is
     widened, red `ff7bcfb7e`, green `0cb7ff2ad` (Proof).
   - Any `sys.path` method was credited, `remove` included. Only `insert` and `append` are now
     credited: red `ec90b28e3`, green `3c826d5dc` (Proof).
4. **Report:** referral 2 should say plainly that a known part of the class is unpinned. Revised.
5. **Report, minor:**
   - The 448 files are reconciled with the 453 tracked ones (Sweep and count).
   - The fix form is spelt as it is in the files (Fixes).
   - Technique 3 is recorded as chosen after the rule, covering `tests/` only.

**Review 2**, on the new work commits `ff7bcfb7e` to `3c826d5dc` and the report `64f6be9db`. It
is in `2026-12-23-helper-path-run-review-2.md`.

- **Reproduced:**
  - red `ff7bcfb7e`, "missed lines [49]";
  - green `0cb7ff2ad`, 448 passed, 0 failed;
  - red `ec90b28e3`, "missed lines [59]";
  - final `3c826d5dc`, 448 passed, 0 failed, and `go test ./cmd/qa-path-run-import/` ok.
  - The tree stays at 0 findings.
- **Verdict:** conforming. The work has no open finding.
- **Finding 2:** accepted as recorded.
- **Findings 1, 3, 4 and 5:** resolved.
- **New finding (report, minor):** three places still said the rule credits "any earlier
  `sys.path` call": the Scope decision's table and in-class miss, and referral 2. All three now
  name `insert` and `append`. This report revision does not change the work, so no further review
  is owed.
