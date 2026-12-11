## 14:15 · decision · — — Tasks 3.2 and 4.2 done: release signatures verified

Tasks 3.2 and 4.2 ticked. The coordinator relayed that the infra repository's Plan 00219 Tasks 2.2-2.5 made both release keys (teamchat: `release` environment secret, tag policy `v*`; ccy: its own repository secret) and that the signers files were checked against the vaulted public halves (infra repository `f4da5b85c`).

Checked by hand rather than taken on word: `ssh-keygen -Y verify` (namespace `file`, principal `release`, each repository's `release-signers`) accepts `sha256sums.txt.sig` of teamchat `v0.1.12` and of ccy `v0.1.16`, and the two keys differ. The ccy tarball `ccy-0.1.16.tar.gz` matches its sha256 line and contains a `VERSION` file reading `0.1.16`. `ccy-release-key.bash` is therefore no longer needed.

Left open: Task 4.3 stays with its own branches; Task 4.1 needs a check of the freeze rows and the import state in this repository before it can be ticked.
