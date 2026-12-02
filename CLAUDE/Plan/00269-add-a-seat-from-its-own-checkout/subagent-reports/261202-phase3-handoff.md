# Plan 00269 Phase 3 handoff (fourth seat, before Task 3.1)

The worktree is `untracked/wt269`, detached at the tip of `ci/269-seat-add`. Phase 2 is done:
Tasks 2.4-2.6, then the review, filed as `261202-qa-review-phase2.md`. The review's open items are
under Delivery & Milestones in PLAN.md. This seat stops at its context budget, after surveying
Task 3.1 and before writing any of it. CCY_VERSION is 3.124.201.

## Task 3.1: what the survey found

- **The verb.** `member list` goes in `admin/run.go` `buildTable`, in the `member` group
  (ClassRoot). It is read-only: no team lock, no child, nothing written.
- **Wiring it into `member serve`.** `member serve`'s `list` already validates its request
  (`admin/memberserve.go`: `serveKeys[serveOpList]`, `serveArgs`). It then fails 1 with "needs
  member list". Wire it to the new verb instead of `memberVerb`, which takes the lock and runs a
  child.
- **Enrolment time.** The roster's `apply.Member` (`apply/files.go:73`) has `State` and `SinceMS`,
  which the roster reader already decodes. `SinceMS` is the time of the last state change. For an
  enrolled member that is its enrolment unless it was parked and returned. Decide whether that is
  good enough, and record the decision.
- **Last login.** Nothing local holds it. The roster has only `CredMS`, and `status.Member` has no
  time. Humans get theirs from the homeserver's admin API: device `last_seen_ts`
  (`matrix/admin.go:241`, read by `health/view/view.go` `signIns`). A member needs the same admin
  query, through the admin client the health path uses. This is the real work of the task.
  `fakehs` already answers `last_seen_ts` for its tests. If wiring that client into a read verb
  proves to need an owner decision, answer `null` (S29 allows null). Record in PLAN.md that the
  value is not yet read, and that Task 3.2's question then says "never signed in" wrongly.
- **The answer document.** Shape it as S29 gives it: each handle under the prefix with `state`,
  `enrolled_ms` and `last_login_ms` (ms, or null). Use the proto writer the other admin answers
  use, and put no secret in it.

## After 3.1

- **Task 3.2.** Build the classification (S30) and the question (S31-S33) in `seatadd`, over
  `SSHIssuer` and a `list` call. The same task fixes the review's items (2) and (3):
  - a bundle after a failed refresh must not be reported as "nothing was issued" (S28);
  - an issued-but-not-placed seat of a team on a route must be recovered over that route, not
    by a local reissue.
- **Task 3.3.** The reissue run over the route.
- **Phase 4.** Task 4.4 needs a real serving host and the owner. Before Task 4.2 copies D1's
  sudoers line into the docs, check its `""` form with `sudo -l` on a real host (review item 1).
