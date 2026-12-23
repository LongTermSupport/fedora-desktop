## 17:01 · decision · —

The owner settled the plan's four open choices on 5 Dec at 17:01Z, answering the coordinator's
question with option 1, "take them all" (verified as the owner's own post). Verbatim: "1".

- A, a full receipt queue: delivery stops loudly until it drains, rather than lose a receipt
  (as built).
- B, going back to an older teamchat: no rollback across a store format change; an older
  version refuses a newer store with its message (as built).
- C, gaps: a worker reads its own rooms' history over a gap itself, instead of asking its
  coordinator. This is the one new piece of work; it is built in the teamchat repository after
  the split.
- D, the read-receipts position: kept in memory and rebuilt after a restart (as built), so the
  store's format is unchanged.
