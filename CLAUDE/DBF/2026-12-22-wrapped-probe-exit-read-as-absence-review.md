# Conformance review: a wrapped probe's exit read as absence (issue #719, part 2)

Reviewer: conformance reviewer, against SPEC.md 1.1.0 sections 3, 4, 7, 8. Final commit
`ab1cc8048`; defence `a9f8d9f7d`; widened `e946c72b9`; scope decision `4ccc556fc`; fix `dc0671f6d`.

## Reproduction (own detached worktree, removed afterwards)

The rule is not in `rules.All()`, so the project entry point cannot show it by design. The rule was
run alone as `go vet -vettool` through a scratch `unitchecker.Main(rules.ExitFoldedToAbsence)`
built in my own worktree (the driver runs only `All()`).

- **Red, `a9f8d9f7d`:** `go test ./rules -run TestExitFoldedToAbsence` passes (every `// want` met).
  Real tree: 4 reports, `sysupdate.go:236:6` (the originating `userTool`), `sysupdate.go:255:5`,
  `qa/changed/ahead.go:40:6`, `qa/privatenames/publicrepos.go:113:5`. Reproduced.
- **Red, widened, `e946c72b9`:** fixture test passes; real tree 3 in `src-go`
  (`tripwire.go:549:7`, `sysupdate.go:236`, `:255`). The qa module was not re-vetted at this commit.
- **Final, `ab1cc8048`:** the rule alone reports 1 (`tripwire.go:549:7`) in `src-go` and 0 in
  `src-go/qa`. `qa/rules`, `qa/changed`, `qa/privatenames`, `sysupdate`, `ftpcamera`, `rclonerc`
  tests pass. The rule appears in neither `table.go` nor `rules_test.go`: it is not loaded by the
  entry point, so a green entry-point run proves nothing about it.
- **Entry point `./scripts/qa-changed.bash --base origin/F44`: not run by me, unverified.** Host
  load average was 32 and another `qa-changed` run held the lock; a run would in any case only show
  that nothing regressed, not that the rule ran. The report's own entry-point claim (go-qa passed,
  `qa-js` failed on missing `extensions/node_modules`) rests on the report alone.

## Verdict

The work within the practitioner's authority conforms in shape (rule, red commits, search,
scope decision, fixes, tests). Not conformant yet on two points (findings 1 and 2). The rule is
correctly left unblocking while one instance is referred.

## Findings, by severity

1. **The sweep and the search covered Go only; the class is not Go-specific (3.1, 3.4). About
   the work and the report.** The class sentence names a probe, an exit status and its carrier, not
   a language. The searcher's class text is "In first-party Go (`src-go/`...)", and the report's
   Sweep scope says "no bash, Python or YAML instance was in the search", which is true only
   because none was searched. The project has Ansible and bash that read `rc` as presence (for
   example `playbooks/imports/play-nvm-install.yml:71` `when: nvm_in_bashrc.rc != 0`, and
   `play-AB-dnf-upgrade.yml:144` which already guards on stdout text). I have not triaged them; I
   only show that the pattern is expressible there. Clause 3.4: "Entire codebase means everywhere
   the pattern can occur"; the report must either search bash, Python and YAML for the class by two
   techniques (CLAUDE.md names semgrep rules for those) or state, with a confirmed sentence, why
   the hazard cannot arise there. Resolve: run that search, record the instances and either fix them
   under a semgrep rule or record the undefended part as a toolchain gap or owner referral.
2. **The rule is not blocking and not resolvable through the toolchain (3.5, 3.6). About the work,
   correctly recorded.** Section 4 allows this ("leaves the [Rule] unmerged rather than merged in a
   weakened form"). The report's Permanence section says so plainly. Consequence to keep visible:
   3.5's entry-point demonstration and 3.6's resolution through the toolchain's listing are not made,
   because an unregistered rule is not listed. The catalogue section exists at
   `CLAUDE/GoProjectRules.md` (`### project_exit_folded_to_absence`). Resolve: register it once
   `tripwire.go:549` is gone, then run the entry point and show the rule in the 97-rule count.
3. **Exact-code part (findings 2, 4, 5) is labelled a "toolchain gap" under clause 3.2, but the
   stated reason is false-positive cost, which is the section 4 bullet (3.1, 3.2, 4). About the
   report.** Clause 3.2 reserves the gap for a language with no extensible or practical bespoke
   detector; the project owns a Go rule host and already wrote this rule. A rule flagging an exact
   code with a negative path and no stderr test is expressible (the fixes themselves introduce that
   shape, `quietNo`); the report says it would flag sound `getent` 2 and `podman exists` 1 sites.
   The referral (Decisions item 2) quotes the right section 4 bullet and the three instances are
   fixed, so authority is respected. Resolve: drop the "toolchain gap" label for this part and
   present it only as the section 4 narrower-than-the-search referral, or write the reason a
   bespoke detector is impractical.
4. **The handed-on exclusion ships inside the rule though the practitioner says the sentence cannot
   be written (3.3 Part B, 4). About the work and the report, mitigated.** "Doubt is Suppression"
   and it is referred (item 3), with no search instance behind it, and the rule is unmerged, so
   nothing is hidden. The cost is that the count of 5 depends on it; the first run reported 7 more
   sites, each read and found to return the exit as a failure. Resolve: the owner decides, or
   replace the blanket exclusion with the narrower one that names the reporting calls.
5. **Sweep claim "each examined individually" for finding 9 is not backed (3.4). About the
   report, low.** Row (9) says its test was "not seen red". Clause 3.4 only requires the hazard fix,
   so this is a record point: the report should say plainly that this instance had no red proof.
6. **The report states that `TestAProbeWhoseCarrierFailsIsAFailureNotASkip` failed at
   `e946c72b9` with a quoted message. The commits do not carry that red state (the test is
   added in `dc0671f6d`).** About the report, low; I did not reproduce it. Resolve: say it was
   observed in the working tree before the fix, not recoverable from a commit.

## What I checked and found sound

- Quotations: the 3.1 step 3 sentence, the 3.2 gap sentence, the 3.3 Part B decision sentence and
  the section 4 bullets quoted (known instance as unfixed; narrower than the search; uncertainty is
  an escalation trigger; instance in code not permitted to change) match SPEC.md verbatim.
- Scope decision written in its own commit before the sweep, restates the class, places all 8
  search findings (caught, in-class missed, none outside), and says per part of the class sentence
  whether the rule detects it, with fixtures `beyondexit` kept for the misses.
- Search before the rule, two techniques with what each alone found; reconciled in the search's
  favour (finding 6 widened the rule in a commit of its own, `e946c72b9`).
- Referral of `tripwire.go:549` quotes the section 4 bullets, gives count 1 found, 0 fixed, 1
  remaining, what stopped it (`src-go/extracted-trees.tsv` lists `src-go/internal/lightning`) and
  what to try next. The instance is not suppressed, baselined or narrowed away.
- Fixes `dc0671f6d` address the hazard (a distinct probe status, or a quiet exit 1, any other exit is
  an error) with reproducing tests; original defect fixed after the red commits.
- No `All()`, `table.go` or `extracted-trees.tsv` change in the diff, and `foldabsence.go` untouched.
