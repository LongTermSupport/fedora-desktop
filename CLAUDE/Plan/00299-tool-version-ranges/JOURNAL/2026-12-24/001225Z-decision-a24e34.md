## 00:12 · decision · — — What Task 2.2 settled so far

Task 2.1 is built and reviewed (`src-go/internal/toolrange`). Task 2.2 has the release reader, the
lock, update, rollback and status; the command, the plays and the probes are still to be built.

Decided while building, and agreed in the review:

- A rollback holds back the version it left on that host, or the next update would put it straight
  back. A hold never lapses by itself: the command gets a way to release one, and `status` shows
  each.
- A rollback is judged by the range file like an update is. It refuses a version on the `except`
  list, outside the range, or signed by a key that is not listed.
- A first lock made from today's pin names only the files a host installs. Those are compared with
  the signed sums. When they match, the signed entry replaces the pin's with nothing installed, and
  `update` says so once.
- Holds stay in force when the locked version is on the `except` list, so stepping down from a bad
  version never steps up to a held one.
- While an old version goes back on it is itself the pending entry, so a run cut short at that
  moment is seen by `status`.

Decided while building, not yet reviewed:

- ccy and teamchat change as one (design point 5). teamchat's row says it `follows` ccy. Both
  entries are pending together, the plays run once, and both are confirmed or both put back.
- The ccy entry in the lock records the teamchat version it goes with, so a rollback of ccy takes
  the pair back. Only the ccy version is held then: the next ccy may name the same teamchat again.
- A teamchat that is outside its range, excepted, held here or does not verify stops the whole
  update, and neither tool changes.
