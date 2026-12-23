## 18:41 · action · — — Security review 5 fixed

Security review 5 fixed (subagent-reports/261201-sec-r5fix.md). B1: every prompt status ignores
submodule work trees, and CommitAll refuses an index holding a gitlink (the sweep found add runs
the submodule's filter). B2: no host fetch, clone or ls-remote reaches a remote that is not https
or ssh (explicit check plus protocol.file/http.allow=never). S1: one .git walk per prompt draw.
N1-N3 fixed (N3's first draw after a standalone re-source cannot be closed). The rule
project_git_unhardened was extended first and proved red on gitx. Open for the owner: whether
the unattended prompt fetch may use the host's credentials for an https or ssh remote the
checkout names (options in the report, A recommended).
