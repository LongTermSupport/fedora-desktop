## 06:12 · decision · —

SPEC-n2e NT2 and SPEC-n3 EN3 / n3c-D19 amended for Plan 00265 R94 (the coordinator's decision under fail-fast): `notice.LatestOwn` refuses at its page cap (`ErrPageCap`), `Disconnected` turns it into a `Why` and posts nothing, and EN3's close of an attempted end re-sends by its recorded txn at the cap rather than failing the take for ever. Tests red first; the register entry R94 in Plan 00265 holds the detail.
