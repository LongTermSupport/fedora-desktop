# R94 correctness review: f08302e80..ac34ccfa8

Scope: the Go under `src-go/` in the range (history window and `--shape`, the
`project_empty_page_end` rule and its sweep, `seats forget`, host cc seat records). Findings
already dispositioned in `261203-r81-review-disposition.md` are not repeated except where this
range changes them.

## 1. Medium: the questions-index backward build can now spin with no bound and no backoff

`src-go/internal/teamchat/member/teamsync/builder.go:266`

The sweep removed `len(page.Chunk) > 0` from `if page.End != "" { r.from = page.End; return nil }`.
The build loop (`builder.go:134`, `for !r.done`) has no page bound, and a `nil` error goes
straight back to `buildStep` with `delay = firstBackoff` and no wait. The rule's own doc
(`qa/rules/emptypageend.go`, "How to fix") says that a read with no page bound must refuse a page
whose end token is the token it was read from. `serverestore.roomEvents` and the v1 migration do
that, but the builder does not.

Failure: a homeserver that answers `{"chunk":[],"end":X}` with `X == from` (the shape the v1
migration's fixture models for a room's start, see `migrate/v1/fixture_test.go:152`) makes the
team's builder goroutine send `/messages` in a tight loop until the team ends. Before this range
the empty page ended the backward read.

Fix: in `buildBack`, return an error (one the backoff path retries, or one that ends the build)
when `page.End == r.from && len(page.Chunk) == 0`. Add a test that uses `emptyPageFirst` with
`end` equal to the `from` it was read from.

## 2. Low: the same class still has an instance, and the analyzer misses its `return` form

`src-go/internal/teamchat/admin/servecarry.go:202` and `src-go/qa/rules/emptypageend.go:79`

`newestEvent` reads one event backwards (`Limit: 1`, no type filter). It answers
`ClassFailed "room … has no event"` on an empty chunk without looking at `End`. That is the
same decision on an empty page that the sweep removed elsewhere: a page the server emptied (for
example, events hidden from the reader) with more beyond it reads as an empty room.

The analyzer cannot see this case, for these reasons:

- Its `IfStmt` branch flags only a body that is a lone `break`. An
  `if len(p.Chunk) == 0 { return … }` inside a backward read loop is the same defect.
- `isZero` matches only `0`, so `len(p.Chunk) < 1` escapes.
- A `for len(page.Chunk) > 0 {` loop condition escapes.

Fix: in `newestEvent`, read on from `End` when the chunk is empty and `End` is set (bounded).
Extend the rule to an empty-chunk test whose body returns or sets a done flag, while still
excluding forward reads, for example by requiring `Dir: matrix.Backward` in the enclosing read.
A related false positive: a forward read that breaks on an empty page (the head) is flagged even
though that is legitimate.

## 3. Low: a ts that steps back makes paging by `next_since_ms` drop or repeat items

`src-go/internal/teamchat/member/teamsync/history_window.go:69` (pageEnd) and `:98`

`pageEnd` and the `Window` doc ("no item is given twice") assume that the items, which are in
stream order, are sorted by `origin_server_ts`. `windowRead` stops at the first event older than
`--since` in stream order. The earlier review recorded the clock step-back for a single read.
Paging makes it worse.

Example: stream timestamps `[10,20,30,40,15]` with `--limit 2`. The first page gives 10 and 20,
with `next_since_ms=30`. The second page reads backwards, meets 15 (< 30) first and stops, so 30,
40 and 15 are never given, and the window record says `more:false`. With `[10,20,15,30]`, 20 is
given twice.

Fix: either have `window` detect a ts lower than its predecessor in `items` and fail loudly, or
page by a stream position (event ID or token) rather than by time. At minimum, drop the "no item
is given twice" claim from `records.Window`'s doc.

## 4. Low: the read loops without a page bound still loop on a token cycle

`src-go/internal/teamchat/admin/serverestore.go:546` and `src-go/internal/teamchat/migrate/v1/client.go:168`

Both now guard only `End == from`. A server alternating `A→B→A` with empty chunks loops for
ever. Before this range, the empty chunk ended both loops. The risk is low with a sane server,
but the rule's stated guarantee ("a server that does not move cannot hold it for ever") holds
only for a token that repeats immediately.

Fix: keep a set of seen tokens, or add a generous page cap.

## 5. Nit: a valid `--since` at the Unix epoch is refused with the wrong message

`src-go/internal/teamchat/member/cli/verbs.go:121` and `member/engine/serve.go:269`

`ParseTime` refuses `t.UnixMilli() <= 0`, so `--since 1970-01-01T00:00:00Z` fails the flag check.
That is fine. The engine, however, also treats `SinceMS == 0` with `UntilMS != 0` as
"`--until` needs `--since`". That can only happen for a hand-built request, so it is harmless.

Also, a `--since` later than now with no `--until` is refused as "`--until` ... ends at or after
it". The user gave no `--until`, so the message is confusing.

## 6. Nit/test gap: the window read's empty-page handling is still untested

`src-go/internal/teamchat/member/teamsync/history_window_test.go`

The disposition said that no test was possible because the fake never returns an empty page
with an end. `emptyPageFirst` (`heard_test.go`) now does exactly that and is used for the fill,
receipts and build. The history window, which is the originating instance, has no such test.

Fix: add `TestHistoryWindowReadsPastAnEmptyPage` using `w.emptyPageFirst(w.ids.Main)`.

## Checked, no finding

- `pageEnd` arithmetic. It always advances: a run that starts the page is given whole.
- `NextSinceMS` is the first item not given.
- Validation is consistent between the client and the engine (`maxWindow`, `msgWindow`).
- `omitempty` is safe on the wire because `SinceMS` is always > 0 when given.
- `seat.Store.Forget`: holds the lock, refuses when held, quarantines; `forgetEach` gives exits
  1 > 75 > 0.
- The `parseForget` override must repeat the team.
- Seat-record `Kind`/`Dir` validation and the `within` check against the resolved checkout.
  `SyncHostSession` resolves before both writing and reading.
- `fromSeatRecords` refuses a cc record for ccy explicitly.
- `isZero` now guards `constant.Int` (a float constant would have panicked in `Int64Val`).
- The removed empty-chunk stops in `heard.go`, `session.go` (`fill`), `sender.go`
  (`newerThan`), `notice.go` and `traffic.go` are all page-bounded.
