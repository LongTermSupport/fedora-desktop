# Correctness review: matrix.ReadPages and its readers (6be3bb318..d38b2b22d, src-go)

Scope: `matrix/pages.go`, the `senders` filter (`matrix/member.go`, `fakehs/rooms.go`), the readers
moved onto `ReadPages`, the gap line and its plumbing, and `qa/rules/messagesloop.go`. Read only; no
tests run.

## Findings

### F1 (high): receipts are consumed from the cursor before anyone keeps them, so a failed apply loses them for good

`member/teamsync/heard.go:72-81` (ReadReceipts) moves `t.heardAt` (`at.back`, `at.backDone`, `at.fwd`)
forward inside the read. The callers apply the result only afterwards:

- `member/teamsync/heard.go:256-258` (readHeard): `t.cfg.Receipts.Heard(...)` can fail (the engine's
  store write). The log line says "read again in 20s", but the next tick reads forward from the
  advanced `at.fwd`, so those receipts are never read again.
- `member/engine/sentstatus.go:144-157` (teamSent): `e.change` failing after `ReadReceipts` has the
  same effect.

Before this change, every tick re-read the whole window from the head, so a failed apply recovered
by itself. Now it does not: the sent rows stay open, the tick's `since` is unchanged, no restart is
triggered (`sinceMS < at.backSince` is false), and the receipt is lost until the link restarts.

Fix: keep the cursor change pending and commit it only once the consumer has kept the receipts (for
example, return the new position and let the caller commit it after `Heard` or `change` succeeds).
The alternative is to re-read from the old position on any failure.

### F2 (high, the same class as F1): the backward catch-up's receipts are dropped when the forward read then fails

`member/teamsync/heard.go:72-80`. `r.back` commits `at.back` and `at.backDone` and returns `older`. If
`r.forward` then errors (a network error, ctx cancelled, `errNoForwardEnd`), ReadReceipts returns
`nil, err`. The `older` receipts are discarded, and the back read is already marked as done or
advanced, so they are never read again. The forward half correctly leaves `at.fwd` unchanged on an
error; the back half does not.

### F3 (medium): the `sent` verb now gives a partial answer silently where it used to refuse

`heard.go` with `sentstatus.go:144`. `teamSent` asks with `since` set to the oldest picked row. This
can be older than the tick's `OpenSent` bound (picked rows include fetched or closed ones), so every
verb call takes the restart branch (`sinceMS < at.backSince`, heard.go:63). That branch discards the
progress, and the read goes back from the head for at most 10 pages. If more than 1,000
message-type events lie past the bound, the back read hits its cap, keeps its place and returns
part of the receipts without an error. `receiptRecords` then reports the unread receipts as
`ReceiptNone`, as if the answer were whole.

Before this change, the R94 refusal `msgHeardFar` covered this case. This is the "partial answered
as whole" class the change set out to remove. The tick that follows raises `backSince` again, so
alternating verb and tick calls restart the catch-up over and over.

### F4 (medium-low): the gap line can name a history command the engine refuses

`member/teamsync/session.go:630-651` (gapSpan) clamps `since` to 0 when main's floor has no time
(`s.floor.MS == 0`, for example a store with no floor yet) while `until` is greater than 0. The
merged span (`engine/deliver.go` `gapSpan.with`) keeps `sinceMS` at 0, and `proto/delivery.go`
gapLine then prints `--since 0 --until X`. `client.historyArgs` passes that through, and
`engine/serve.go:269` refuses `SinceMS == 0 && UntilMS != 0` with msgWindow. The coordinator is
handed a command that fails.

Fix: either treat an unknown floor as an unknown span (return 0,0 so the generic line is printed),
or have gapLine fall back to the generic line when `since` is 0.

### F5 (low): a forward cursor kept across a homeserver restore can skip receipts

`heard.go` keeps `at.fwd` for the link's life. Tokens are event counts (fakehs and Tuwunel). After a
`Snapshot` or `RestoreTo` restore to an older state, the kept token is past the new head. Forward
reads then return nothing until the room's count passes the old token, and receipts posted in that
stretch are never read. The cursor is reset only on a room change or a lower `since`.

### F6 (low, rule false negatives): `project_messages_loop` misses some loop shapes

These shapes go unflagged in `qa/rules/messagesloop.go:65-90`:

- (a) A page read in a named helper function that a loop calls (`for { p, err := readOne(ctx, from); ... from = p.End }`). Only the same function body is inspected.
- (b) A FuncLit declared outside the loop and called in it, when that closure carries the token
  (`step := func() { p, _ := c.Messages(..., req); req.From = p.End }; for ... { step() }`). It has
  the same shape as the allowed PerRoom fixture.
- (c) A method value (`m := c.Messages; for { m(...) }`): `call.Fun` is an Ident, so `readsPage`
  returns false.

There is also a minor false positive: a Messages call in a `for` statement's Init runs once but is
flagged, because the whole ForStmt is inspected at depth+1. The doc already names recursion and goto
as limits; (a) to (c) are not named.

## Checked and found correct

- ReadPages' stop, cap and stuck logic, and pageNext against fakehs/Tuwunel token semantics. Empty
  backward pages carry no end in fakehs, so the read ends. A forward head returns `req.From`.
- readHead plus a back read from "" plus a forward read from head: an event that lands in between
  is read twice in one call and deduplicated by `seen`. None is missed under the
  exclude-the-named-event semantics.
- fill, windowRead, traffic.readRoom, newestRaw and roomEvents keep their old stop and cap
  behaviour. fill now returns ErrPageStuck where the old loop spun to its cap and called it a gap.
  traffic's `most` goes through `cmp.Or`, so it is never NoPageCap by accident.
- notice.LatestOwn with `senders`: it is bounded more tightly than before and still refuses at
  the cap.
- Recovery (`engine/sender.go` ownSince): all tried sends and the anchor are `proto.MessageType`, so
  the type filter cannot hide the anchor. `SinceMS` is validated as positive (store.go:570), so the
  time bound is real. The cap is now a failure, never a duplicate post. The remaining
  duplicate-post window is a server clock more than 1h behind the member's, which is accepted by
  design.
- heardMu: one mutex covers the whole cursor read and update. `at` points at the field, so
  reassigning `t.heardAt` is safe.
- The gap span merge (`with`): the first gap sets the span, later gaps widen it, any gap without
  times makes the span unknown, and `sent` and `drop` reset it.
