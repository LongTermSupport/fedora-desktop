# R94 reviews: disposition

The range reviewed: f08302e80..ac34ccfa8. Reports: `261203-r94-correctness-review.md`
(general-purpose, the diff only) and `261203-r94-qa-review.md` (qa-reviewer).

## Fixed

- **The questions build could spin on a page that does not move** (correctness 1, medium).
  `buildBack` has no page bound; it now refuses a page whose end is the token it was read from.
  Test `TestQX1ABuildRefusesAPageThatDoesNotMove`, red first.
- **The rule was narrower than the class** (QA 1, correctness 2). It now also flags an `if` that
  breaks or returns on an empty chunk, alone or among `||` terms (`== 0`, `< 1`, `<= 0`), in a
  function that does not name `Forward`. Fixture red first on the two new shapes. Its new
  instance, the carry's `newestEvent`, reads past empty pages (at most 10), test
  `TestNewestEventReadsPastAnEmptyPage`, red first.
- **The original reader had no test, nor a red proof** (QA 2, correctness 6).
  `TestHistoryWindowReadsPastAnEmptyPage`; the rule run over `809201399`'s `history_window.go`
  through `-overlay`.
- **A reviewer's stop line opened the R81 QA report** (QA 5): removed.

## Not fixed, reported

- **The rule's remaining limit** (QA 1): a stop carried through a variable is not followed. Left
  for the owner to accept or not; recorded in the catalogue and REGISTER R94.
- **Reads that end quietly at their page cap** (QA 3): `ReadReceipts` (10 pages, newest first,
  so only the oldest receipts are lost) and `LatestOwn`. Refusing there would stop a busy reports
  room's receipts altogether; the owner's or coordinator's call, recorded in REGISTER R94.
- **Times not rising in stream order** (correctness 3) and **token cycles** (correctness 4): low,
  recorded here; neither seen on a real server.
- **Bisection at `6fde2e4c4`** (QA 4): the rule count test was one short until `ac34ccfa8`;
  history is not rewritten.
- **The member skill's cut facts** (QA 6) and **Issue: TBF** (QA 7): R81's, carried in its
  handoff; nothing filed by this seat.
- Nit 5 (correctness): a `--since` later than now with no `--until` gives a confusing message;
  not changed.
