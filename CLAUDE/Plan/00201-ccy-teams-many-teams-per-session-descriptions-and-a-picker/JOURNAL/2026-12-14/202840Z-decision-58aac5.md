## 20:28 · decision · — — D1 and M1 retired with ccy-teams' Go tree (Plan 00270 Unit T)

Acceptance legs D1 (`ccy-teams --list` shows each team's description) and M1 (ccy's launch
block names both teams, seats and descriptions) retired, with the m7_check.py commands only
they used: `expect-list-row`, `expect-block`, `hot-marks` and `membership-dirs`. Each read
ccy-teams' Go source (the board's table.go, choose.go, hot.go, the membership package) from
this checkout, and that tree left this repository under Plan 00270 Unit T; ccy-teams is now
built and tested in ccy's own repository. The legs and commands that judge something still in
this repository (the pingbus helpers, statusline.go, the bus, the session records) stay;
test_m7_check.py passes 57 of 57.
