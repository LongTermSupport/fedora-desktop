## 06:58 · action · —

Decision 4.1-a part (c) built (worker w269c, from the handoff 261203-41a-handoff.md).

- `ccy-teams seats renew <team> [--host]` (`internal/teams/seatadd/renew.go`, RN1-RN6 in its
  doc): the working directory checkout's pool seats of the kind, read through the launch's own
  `PoolState` (role, holder) with each seat's last conversation; held seats never renewed
  (headless 78, at a terminal not offered); free ones asked in words or all; each reissued
  through the add's Issuer (sudo here, `member serve` over served_by) and placed with
  `placeissued.Place`. Red: the tests did not build (no `Adder.Seats`, no `RenewCmd`); green after.
  App-level test through the real seats reader.
- `teamchat seat handle --user U --team T --checkout DIR` (`member/guest/handle.go`): the
  handle of the LXC seat place-lxc placed for the checkout, found by matching every key a seat
  number makes. None is not-found, several ambiguous (open question for the owner).
- `reissue.Command`/`Usage` replaced by `reissue.Fix` (by the handle's kind) and
  `reissue.LXCPipe`; rotate-ca's help and stderr, the health view and a member's status name
  them. stdout of rotate-ca stays the handles (a script's payload).
- Rule: the `reissue.command` allowance and the LXC doc's allowed.tsv row are removed; the gate
  passes over the tree. Defence Before Fix for the class "a handle to type hidden in quotes":
  the shape test red on 2 new cases (`--handle "<handle>"`, `--handle '$v'`), the shape regex
  takes an optional quote, a `$(...)` stays clean; fixture lines added in reissuetext.
- ccy 3.124.500 / container 2.84.500.
