## 00:35 · decision · — — Task 7.1 does not land with this pin

Task 7.1 does not land with the pin of ccy v0.1.73. The proof run of the Lightning build it depends
on has no result yet, and the pin does not wait for it. The merge of `lightning-default-client`
into the pin's branch is reverted there; that branch keeps the work. To land it later: merge the
branch into the line, and revert the revert if the line already holds it.

Open meanwhile: the pinned ccy release already opens a Matrix team that names no client in
Lightning, while this repository's plays still default to the other client. A host whose team names
its client is not affected.
