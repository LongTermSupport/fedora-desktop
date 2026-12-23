## 16:57 · decision · — — land in fedora-desktop, extract later

The owner asked whether the incoming tooling should land in fedora-desktop or go straight to the extracted ccy and teamchat repositories, and hoped extraction would be minimal. Answered from Plan 00262's measurements: those repositories are empty (no code, CI, releases or install path), ccy is the most coupled part (`ccy-teams` uses teamchat's internal packages; the launcher is still wired to v1), and the split needs a shared base module, a public teamchat API, release builds and play pins first, after the v2 cut-over and v1 removal.

Decision recommended to the owner, standing unless they choose otherwise: each item lands in fedora-desktop, placed inside the ccy or teamchat code it belongs to (no new coupling to the rest of the repository), so it moves with that code when Plan 00262 splits it. The split itself waits on the owner's decisions D1-D7 in Plan 00262.
