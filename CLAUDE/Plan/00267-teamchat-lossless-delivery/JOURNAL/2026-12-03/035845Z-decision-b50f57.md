## 03:58 · decision · — — Residual 3: recorded receipts keyed by event

Residual 3 fixed: a `recorded` receipt is deduped by the answer's event, in a new store list.

Fix 08 skipped an on-time answer from an addressee the ping already counted as answered. That
also skipped a second, distinct answer (an on-time `done` delivered as an item, then an `ack`),
which got no recorded receipt; and a late answer read again was owed its receipt twice
(finding F9).

Decision: a new top-level store list, `recorded`, of `{of, ping}` (the answer's event id and its
ping's), written in the store's usual way for an added list: omitted when empty (`omitempty`),
so a store written before it decodes unchanged and one with none is byte-identical; `v` stays 1;
each entry checked on read (two event ids, each answer once); a row in the list caps
(`capRecorded` 512, `sizeRecorded` 112), which fits the file cap's slack (the caps' sum stays
under 19 x 256 KiB; `TestStoreFullFitsTheFileCap`). Why these choices:

- Not a field of the ping: a ping entry is 3 KiB and 16 addressees of 128 bytes fill most of
  it, so it has no room for a list of event ids.

- It never refuses a write: past 512 the oldest entry goes, so the worst case is a receipt owed
  twice for an answer read again after it went, a duplicate and never a loss. A full list that
  refused would have refused the batch.

- It is pruned with the outbox (`PruneRecorded` in `pruneOutbox`): an answer to a ping that has
  left owes nothing, as `oweRecorded` finds no ping.

- An older link reading a store a newer one wrote with entries in this list refuses it
  (`DisallowUnknownFields`); that is the open owner question #24, and the list is empty, so
  absent, in every store that has no recorded answer to keep.

- A store written before this change holds no entries: an ack recorded and posted then, read
  again after the upgrade, owes its receipt once more (a duplicate).

- Red: `TestASecondDistinctAnswerOwesItsRecordedReceipt` failed with "owed (none), want 51 ...
  recorded"; `TestALateAnswersRecordedReceiptIsNotOwedAgainWhenReadAgain` with "owed 50 ...
  recorded, want none".

- Green: both, the state tests of the list (`recorded_test.go`), and the existing restart test.

A logic defect (a dedupe keyed on the wrong identity); no `src-go/qa/rules` analyzer can express
it, so it is fixed conventionally.
