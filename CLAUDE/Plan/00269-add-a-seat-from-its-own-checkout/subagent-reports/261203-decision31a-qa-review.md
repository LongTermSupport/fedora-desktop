# Decision 3.1-a: qa-reviewer (db057f5bd)

Verdict: pass with nits. Nothing was blocking.

The reviewer checked these and found them clean: the version bumps (3.124.580, 2.84.580, the
changelog, `internal/duration` in `image-source-paths`), how the view's clock is wired, the strict
decoding at the record, the wire and the client, fail-fast, leftover `last_login_ms` (now only in
history), plan and spec drift (PLAN.md, S29, S31, M54a), the deploy queue (both plays already
listed) and public safety.

Findings and how each was resolved:

1. **A homeserver that never answers `last_active_ago` reads the same as a quiet member.**
   Fixed: the Tuwunel check is now Task 4.6, a checkbox in PLAN.md, due before Task 4.4.
2. **No test follows the field from the view into the record the tick writes.** Fixed:
   `health.TestAMembersLastActivityReachesTheRecord`.
3. **A time before the epoch was dropped without a word.** Fixed: the view now refuses it
   (`TestALastActivityBeforeTheEpochIsAnError`, red first, then green).
