## 20:33 · action · —

## Phase 2: Tasks 2.1 and 2.2, test first

- 2.2 bounce selection, `proto/bounce.go`: `Bouncer.Bounce(v, purpose, unheard)` and the raw
  `to` reader `RawTo`. Only addressees bounce: the decoded or raw `to` for an agent, the
  mentions for a human; the coordinator bounces what names nobody readably, a human's `@room`,
  every loss in the questions room and a post UH1 calls unheard (not-addressed only: a human's
  `type`/`empty` post is bounced by a member it mentions, with its own reason). Never an
  outsider, the admin, a receipt, or anything but a drop or those ignores.
  Red: `TestBounceSelection`, `TestRawTo` did not build (undefined Bouncer, RawTo). A second red
  in teamsync: an empty human post to me came back with no bounce, because UH1 counts `empty`
  as unheard and the first version handed every unheard post to the coordinator; fixed in
  proto, with two cases added to its table.
- 2.1 drop ledger, `member/state/store.go`: `drops` (cap 256, entry 320 bytes) and `outgoing`
  (cap 128, entry 1200 bytes: a receipt to every id one may name), both omitempty so a store an
  older link wrote still reads, and an empty list present in the file is refused by the round
  trip. `AddDrop` is once per event; a full ledger forgets its oldest drop whose bounce is not
  owed and refuses (FullError `drops`) when every entry owes one. Every owed drop must have its
  bounce queued (a store rule), so the drop and its receipt are written together.
  `AddOutgoing` refuses when full and is once per (item, state, reason); `OutgoingPosted` takes
  a receipt out and settles a bounced drop. `Outgoing.Txn` is a hash of item, state and reason,
  so a retry or a restart re-sends with the same transaction id. The file cap is 17 x 256 KiB:
  the caps' sum with the two lists rounds up to it (the test's 4 MiB pin moved with it).
  Red: `store_drops_test.go` did not build (undefined Drop, Outgoing, AddDrop...).
- Wiring: `team.Batch.Drops`/`Bounces`, filled by teamsync's `take` (`sess.bounce`) for a drop
  and for an ignore; written by the engine's `apply` (`applyDrops`) in the batch's one write,
  a drop already ledgered adding nothing. A bounce past a full queue refuses the whole batch,
  which is fetched and judged again. Red: `TestPersistWritesTheDropLedgerAndRefusesWhenFull`
  (the store's drops were empty), `TestAnAddressedDropIsLedgeredWithItsBounce` (no Drops field).
- Test tooling: `storeLeaves` now reads a tag's name without `,omitempty`, and `floor_ids`'
  row is keyed by its name.

Green: go test over proto, member/state, member/engine, member/teamsync, member/team.
golangci-lint over the same packages. The full Go gate does not run on this arm64 container
(issue #426).

Open decisions recorded in PLAN.md: the human bounce's reply form, what is not ledgered, an
older link cannot read a store with drops, and a ledger of owed bounces stalls the sync.
