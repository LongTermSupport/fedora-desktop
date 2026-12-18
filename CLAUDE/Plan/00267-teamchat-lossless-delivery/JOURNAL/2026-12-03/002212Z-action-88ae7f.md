## 00:22 · action · —

Phase 5 review fixes, red then green.

- `TestStatusSentFindsTheSendsTeam` (engine): red at first, `status <id>` over two teams without
  `--team` answered the ambiguous-team usage error (exit 64); green once `sendStateOfAnyTeam`
  asks each held team and passes one refusing the id as not found or not this member's.
- `TestSendStatesTakeTheKitsJudged` (teamsync): red at first, a peer judged with kit 1 but no
  receipt showed `unconfirmable` with no kit; green once the judged kits of coordinators and
  workers join the receipts' kits.
- `TestRedeliverOfADropWhoseBounceIsOwed` and `TestARedeliveredItemsProofOwesItsDeliveredReceipt`
  pass on first run: they pin behaviour the review read as sound but no test held.
- help status's `dropped` definition reworded to what is counted.
