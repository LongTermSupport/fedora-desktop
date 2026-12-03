## 21:17 · action · —

Task 3.2, first half: a stale item on replay is delivered marked late; a waiting verb bounces
`expired`. The forge retry is not built yet.

Red, before the code: `TestAStaleItemOnReplayIsDeliveredLate` and `TestALateEntrySaysSo` did not
compile (`Judge.Replayed`, `Verdict.Late`, `Entry.Late`, `lateLine` undefined), nor did the
store and teamsync tests (`Pending.Late`); the deliver golden `peer-late` was missing.

Built:

- `proto.Judge.Replayed`, set by teamsync for each event of history the link reads again (the
  same predicate that already gives replay a flood window of its own).
- Rule 10 and the human path: a stale item judged on replay is delivered with `Verdict.Late`.
  A ping whose verb expects an answer (`Verbs[...].ExpectsAnswer`) is dropped `expired`
  instead, a bounce reason since Phase 1: its sender has had the TIMEOUT. Judged live, a stale
  item is still a `stale` drop.
- `Pending.late` (never on a TIMEOUT), `Entry.Late` and its line after `restored:`:
  "late: older than its age limit when read again from history; see its sent time, it may be
  out of date".

Also in this commit, from Task 3.1: the `held back:` line said "not delivered; read them with";
held items are now delivered, so it says "delivered later, or read with", the same length, so
no size bound moves. The envelope corpus, the template list in `corpus_test.go` and the deliver
golden were rewritten with `-update`.
