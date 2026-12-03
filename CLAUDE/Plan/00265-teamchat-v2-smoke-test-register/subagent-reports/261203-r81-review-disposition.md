# R81 and R87 reviews: disposition

The range reviewed: 8bdd4ac7f..173cd84c8. Reports: `261203-r81-correctness-review.md`
(general-purpose, the diff only) and `261203-r81-qa-review.md` (qa-reviewer).

## Fixed

- **A page could end inside a millisecond, so paging by `next_since_ms` repeated or stalled**
  (both reviews). `pageEnd` moves a cut back to the start of its run of one time; a run that
  starts the page is given whole, past `--limit`. Test
  `TestHistoryWindowPagesNeverSplitAMillisecond`, red first (`a b b c b c ...`).
- **An empty page with an end token ended the window as if complete** (correctness 2). The
  window read now stops only on a missing end token, bounded by its page limit. No test: the
  fake homeserver never returns such a page, and whether Tuwunel does is unchecked.
- **An event with no `origin_server_ts` read as the epoch and ended the window** (correctness
  4). It is now an error. Test `TestAnEventWithNoTimeIsRefused`, red first.
- **The window record did not say what it left out** (QA 2). `left_out` counts the window's
  events that do not read as their sender's; changelog and register say "messages", not every
  event. Test `TestHistoryWindowCountsWhatItLeavesOut`, red first.
- **The flags were taught in the member skill** (QA 1): not moved. The coordinator skill is
  capped too (24,576 bytes, 8 to spare; the kit test failed at 25,126 with the paragraph added),
  and the member skill must name every record kind, so the short line stays in the member skill
  and `teamchat help history` carries the full text. Moving it needs a cut elsewhere or a raised
  cap: the coordinator's (owner's) call, reported.
- **`DESIGN-v2-B-member.md` described the old `history`** (QA 3): its row now names the room
  read, the window and `--shape`.
- Nits: the plan and register no longer cite the ci branch; the R87 entry names `ccSessions`.

## Not fixed, reported

- **The empty-page stop is a class** (correctness 2): `session.go` `fill`, `heard.go` and
  `builder.go` stop on an empty chunk too. Defence Before Fix would want a detector and a sweep
  of the three; that is pre-existing code outside this item, and leaving instances is the
  owner's call. Reported to the coordinator.
- **Clock steps back** (correctness 3): the read stops at the first event older than `--since`,
  so a homeserver clock that stepped back could hide in-window events. Low; recorded.
- **Last allowed page** (correctness 5): a window that ends exactly at the page bound is
  refused as too far back. Low; the refusal is loud, never a silent truncation.
- **Test gaps** for a parked coordinator and shape paging (correctness 6): the role check uses
  `Roster.Coordinator`, which already excludes a parked member.
