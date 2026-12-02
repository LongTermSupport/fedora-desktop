## 17:44 · action · —

Task 2.1 green.

- `apply.MemberRequest` gains `Next` and `Avoid`; `nextFree` chooses the lowest number under the
  prefix that the roster keeps for no handle, in any state, not the probe and not avoided, in
  the run that holds the team lock; at most `apply.MaxAvoid` (64) seat parts, each a valid
  seat part; no free number is a refusal naming the prefix. A named seat beside next, or avoid
  without next, is refused before any write.
- n2d-D15 kept: `pendingNext` makes a pending add numbered under the prefix on a seat not avoided
  the same verb asked again, so a `next` after a crash finishes that seat with a working
  credential; an avoided pending seat is rolled forward as before.
- `teamchat-admin member add --seat next [--avoid 1,2]`: root takes `next` and `--avoid` (only
  with next, distinct seat parts, comma-separated); the child's request carries `seat: "next"`
  and an optional `avoid` array (`optionalArgKeys`); root's `asked` holds the child's answer to a
  numbered handle under the prefix whose seat part was not avoided.
- `seatadd`: the local issue asks `--seat next --avoid <the pool's seat parts>`; `freeHandle`,
  the S25 retry and `ErrTakenEachTime` are gone (no race is left to retry); the document's handle
  is read alone (`issuedHandle`, the bundle never decoded) and must be under the prefix and not
  avoided, else nothing is placed (S22). The notes no longer print the seat number or handle
  before the issue (S34 in part: the final note and the launch line are Task 2.5's).
- Specs: SPEC-n2d MO4, MO5, n2d-D15 and n2d-D21 amended; SPEC-seat-add S20 and S25 and the
  race row of the decision table say what was built.
- `apply`, `admin`, `admin/wire`, `seatadd`, `teams`, `teams/chooser` pass; `go vet` and
  golangci-lint on the four touched packages clean. None of them is in the ccy image's source
  paths, so no version bump.
