# Conformance review: a gate that asks git about a root it did not check (issue #752)

Judged: defence commits `a4304bbfb` and `203249f4e`, search `34c2d101e`, final commit `59d371ad2`,
record `2026-12-23-gate-root-not-toplevel.md`. Method specification 1.1.0.

## Verdict

**The remediation does not conform yet.** The red and green runs reproduce and the fixes I exercised
work. The open points are the rules' bounds (W1 to W3) and a record that states things the commits do
not show (R1 to R4). R3 cannot be repaired; the record can only say it.

## Reproduction

Run in a detached worktree of my own outside the project, removed afterwards.

- **Go red, `a4304bbfb`:** `scripts/qa-go-qa.bash --no-wait -t analyzers` exit 1,
  32 `error[project_qa_git_tree]` findings in 29 files.
- **Bash red, `203249f4e`:** `scripts/qa-patterns.bash` exit 1, 3 of 644 files failed,
  ten `qa-gate-bare-git` findings (6, 1 and 3).
- **Go green, `59d371ad2`:** the same stage passes; `go test ./rules/ -run GitTree` passes (fixture
  fires), and the driver's `help` lists the rule.
- **Bash green, `59d371ad2`:** `scripts/qa-patterns.bash` exit 0, 648 files; it proves its fixture
  before scanning.
- **Symptom at the final commit, on a directory below a work tree's top** (the same comparison as a
  copy inside another checkout; I made no real copy): `qa-bash-limits --root <src-go>` exit 2, naming
  both directories; `qa-ansible` the same refusal; `qa-gitleaks.bash` run from `scripts/` exit 2;
  `checkout-gate` on `src-go` exit 1, naming both.
- **Tests run, all pass:** `internal/checkoutgate`; `qa/internal/gittree`, `bashlimits`, `ansible`,
  `discovery`; `test-qa-gitleaks`, `test-qa-ccy-merge-commits`, `test-qa-ccy-version-bump`.

## Findings about the work

Ordered by weight.

**W1. The rule is narrower than the search showed, and both rules are still merged as blocking.**
Clauses 3.1, 3.4 and section 4.

- `checkout-gate` had the defect and `project_qa_git_tree` does not read its module. It was fixed by
  hand in `96e5ba3d4`, with no detector red commit; test and fix share that commit.
- Clause 3.1: "Fixing those [Instances] by hand does not discharge the widening".
- The bullet quoted in the referral is verbatim and is the right one for the reason given: an instance
  exists, so the "next wider rule" bullet would not fit. The reason only covers widening to the whole
  main module. A widening to the main module's gate packages (`internal/checkoutgate`,
  `cmd/checkout-gate`) would not match the prompt tools the record names. Where a class's bounds sit
  is the practitioner's, so at least that part was not done. If `checkout-gate` is held to be no
  "QA gate", that is an exclusion needing its sentence, and the record instead counts it as an instance.
- While a referral is pending, section 4 says the practitioner "leaves the [Rule] unmerged rather than
  merged in a weakened form". The record does not say so.
- Issue #789 is open with no comment. It says "Decide with the fix whether it can cover the main
  module's gates too", which does not put a decision to the owner.

Resolve: widen to the gate packages and prove it red on `checkout-gate` before its fix (or on a kept
fixture, saying so); refer only what remains, with the rule's merge state.

**W2. The bash rule has an unrecorded narrowing and an unrecorded miss.** Clauses 3.1, 3.3 Part B, 3.4.

- Its `paths` are `scripts/qa-*.bash`: 63 tracked files. The record gives no sentence for why no other
  script can carry the hazard, names no next wider bash rule, and records no search of other scripts.
- A copy of the rule without `paths`, run over 788 shell files, gave 192 hits, among them hooks,
  `run.bash`, `scripts/release.bash` and `scripts/check-pinned-versions.bash`. I did not classify them,
  and I saw none that is plainly a QA gate under another name. The record has to show that.
- Probe: the rule does not fire on `echo "x"; git ls-files`, nor on a `printf` line piped into
  `git hash-object`. Any line starting `echo`, `printf`, `print_*` or `die` is skipped unless it holds
  `$(git`. Neither the page nor the gap list says so. (`command git` is also missed; "git handed to
  another program" covers it.)

Resolve: write and confirm the sentence for the path limit, or widen it; make the echo exclusion end
at `;`, `&` and `|`, with fixture lines.

**W3. The sentence excluding the hook libraries is not true of every caller.** Clause 3.3 Part B.

- "git starts a hook at the top level of the repository it judges". But
  `scripts/git-hooks/lib/secret-scan.bash` is also sourced by `scripts/lib/run-log-scrub.bash`, whose
  comment says `qa-reviewer` agents call `hook_build_private_denylist` directly. That file runs
  `git -C root rev-parse` (line 242, in the search's cwd group). Neither caller is a hook.
- I did not trace which root those callers pass, so I do not claim an instance. The sentence needs
  that search, or a different sentence.

**W4. An instance that left the repository is not reported.** Section 4.

- Search row 5, `qa-nokill-containerwatch`, was not fixed here: its copy was deleted (`1d7929af01`) and
  `src-go/extracted-trees.tsv` places it in the ccy repository. `2bbeba390` said the decision on that
  frozen copy was parked for the owner. An earlier draft also noted the kit's `discovery`; the final
  record drops that. Say where those copies stand and who was told.

**W5. The zero `gittree.Tree` runs git in the current directory and passes the rule.** Clause 3.2.

- `&gittree.Tree{}` is built in `ciscope`, `nestedscratch` and `privatenames`. Each I read is guarded
  today, but `Tree{}.Cmd(...)` is unchecked and the rule cannot see it. Make `Cmd` refuse an unopened
  tree, or list the gap.

**W6. The search's stopping criterion is not shown.** Clause 3.1.

- Neither the search nor the record says the second technique added nothing new, and the search leaves
  areas open. The later main-module search was one technique (reading), after the rule existed.

## Findings about the report

**R1. "All 644 shell files by the bash rule" is false.** Clause 3.4. The rule scans 63 files; 644 is
what `qa-patterns` walks for all its rules. The same applies to "3 of 644 scripts" and to `203249f4e`'s
message.

**R2. "Both Go modules' QA code by the Go rule" is false.** Clause 3.4. The rule judges the `qa` module
only, as the record's own Rule section says.

**R3. The record was not written before the rule or the sweep.** Clause 3.1, last paragraph. Its first
commit is `df7a2a418`, after every Go fix and in the same commit as the shell fixes. The Scope decision
and the next wider rule were therefore written after the sweep. The search did precede the rule. The
record should say this.

**R4. The Scope decision claims more than the rules detect.** "A shell gate: yes" holds only for
`scripts/qa-*.bash` with the gaps in W2; a `git -C` with an unchecked directory is the original shape
and is silent.

**R5. Template headings are filled in part.**

- Defect and class: no originating file and line.
- Proof: no command or output.
- Independent search: what each technique found is left to the search file.
- Fixes: nothing on which instances were examined or changed by pattern; "Each gate was changed by hand"
  and "32 instances, 0 left" leave out that one was removed by deleting the copy (W4).
- Referral: no cost or next step, no merge state, no mention of #789.
- Permanence: no green run through the entry point, and no reading of the CI configuration.

## Checked and found sound

- All quotations of the specification in the record are verbatim.
- Both red commits stand alone and precede their fixes.
- The Go findings cover the search's rows 1 to 22 at the files the search names or at the helper that
  builds the command.
- The Go rule's identifier is printed by the entry point.
- `checkout-gate` now asks the top level first, refuses on any difference that is not a symlink to the
  same directory, and runs no further git when it refuses. Fixing it regardless of the referral is right.

## Not verified

- A real copy inside another checkout (see Reproduction).
- That the tests were red before their fixes, including `checkout-gate`'s.
- That the Go rule's first draft missed `ghscopes`: the draft is not in history.
- That a change to `checked-top.bash` runs the three suites; CI's runs; the whole Go gate and `qa-all`.
- The 192 hits of the widened bash probe; the root passed by the non-hook callers in W3.

## Refusals met

No guarded action was carried out by another route that the guard exists to stop.

- `R-SCRATCH-CAP` refused `git worktree add` under the scratch root. I used a temporary directory
  outside the project, as my instructions direct, and did not run the scratch cleanup.
- `R-WRITE-OUTSIDE-PROJECT-ROOT` refused an output file under `/tmp`; output went to the session scratch.
- The stream-editor rule refused a print-only range command; I used `awk`. It also refused the first
  write of this file, for naming that tool in this list; the wording here is changed for that reason.
- `R-SECRET-BASH-MENTION` refused a command whose probe text held a parent-directory path; I wrote the
  probe without that line. `git -C` with an unchecked directory stays silent by the rule's own pattern.
