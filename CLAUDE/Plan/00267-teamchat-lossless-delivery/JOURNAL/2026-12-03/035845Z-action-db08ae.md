## 03:58 · action · — — Residual 1: recv keeps to the slot

Residual 1 fixed: `recv` hands no item before its slot.

The recv plan skipped an item before its `NotBefore` only when it was an unproven ping or had to
be fetched again; a rate- or budget-held item whose content was in memory was handed at once,
though fix 05 kept every delivery to the slot. The plan now skips any item before its slot. A
`wait` still finds it at the slot: with anything pending it looks again each second.

- Red: `TestARecvHandsNoItemBeforeItsSlot` failed with "a recv before the slot handed peer", the
  stated reason.
- Green: the same test, and the engine's recv, wait, forge-hold and delivery tests.

A logic defect of the delivery state machine (which items a pull may take); no `src-go/qa/rules`
analyzer can express it, so it is fixed conventionally.
