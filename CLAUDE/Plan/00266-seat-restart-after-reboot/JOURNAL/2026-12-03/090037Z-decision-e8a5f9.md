## 09:00 · decision · —

Review of the F44 6bbab2fb8 merge and the ruling commit (reports `261203-f44-merge-correctness-review.md`, `261203-f44-merge-qa-review.md`). Disposition:

- Correctness 1 (medium), fixed: `bySeats` passed a cc registry record's run directory as the checkout, so a restore of a cc session that ran below its checkout's top found none of its seats' records. It now calls `ForSeatsIn(launcher, CheckoutOf(rec), rec.Dir, ...)`. Test `TestStartPlanResumesAHostSessionOfASubdirectoryByItsSeats`, red first ("no session record in <checkout>/sub holds h1@alpha").
- Correctness 3 (low), fixed: the session-record fallback of `ForSeatsIn` and `TranscriptOf` built a cc transcript folder from the unresolved checkout. Both now use the path with its links resolved (`hostDir`). Test `TestAHostTranscriptIsFoundThroughALinkedCheckout`, red first (the folder named after the link). Class "a cc transcript folder named from a path whose links are not resolved": no detector, since telling a resolved path from an unresolved one is data flow through strings no rule here can follow. Swept by hand: the other `transcript.Dir` callers take a seat record's dir (resolved when written) or a registry record's Dir (cc's start directory, the git top that cc-project-dir gives, which git returns resolved; not checked on a host).
- Correctness 5 (low), fixed: the fake `SyncHostSeats` recorded the launcher itself, so the cc-run test's launcher assertion could not fail. The fake no longer records one; the test now holds that the ccy `SyncSeats` seam is not used. app.go's wiring of `SyncSessionIn(KindCC, ...)` stays untested past the seam (recorded in PLAN B.4).
- Correctness 6 (low) and the QA nit, fixed: `TestASeatRecordWithAWrongLauncherIsRefused`, each row wrong in one field, with a control row that is read (both keys, ccy named, unknown launcher, no, relative or outside directory).
- Correctness 2 (medium): `seats conversation` query and `--set` work at the checkout's top only. Recorded in PLAN B.4 as known; not built here.
- Correctness 4 and 7: coordinator questions in PLAN B.4 (a plain cc launch with no seat record now asks the session records and can refuse; older readers refuse a `launcher` record).
- QA 1: PLAN.md status line and B.4 updated. QA 2: `seats conversation` usage names cc and the other-launcher and both-launchers refusals. QA 3: the subdirectory gap is in PLAN B.4. QA 4 is correctness 2. Changelog nit: the 3.124.518 entry now says a failed sync fails a clean claude exit.

Versions unchanged (3.124.518, 2.84.518): no image source changed.
