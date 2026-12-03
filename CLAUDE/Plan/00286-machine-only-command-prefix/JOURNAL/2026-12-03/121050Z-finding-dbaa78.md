## 12:10 · finding · — — plan filed, inventory and reviews

Plan filed from the coordinator's brief of the owner's 3 Dec request ("binaries not intended
for humans" get the `_ccy` etc prefix). Prior decision found: #484 (owner, 2 Dec, `_ccy-`
for machine-facing ccy commands) and Plan 00280's rule; no other prefix decision in plans,
CLAUDE/\*.md, docs or issues (`gh issue list --state all --search prefix`).

Inventory method: a sub-agent read every src-go/cmd entry, files/home/.local/bin,
files/usr/local/{bin,sbin}, the ccy image's Dockerfile and the plays' install tasks, and
grepped for each command's callers (inventory.md). Two reviews (independent general-purpose,
qa-reviewer) found the detector's install routes incomplete, a miscount (29 per install
location, not 28), a Defence Before Fix ordering slip, and callers in open shells and the
loaded GNOME extension that a same-run removal would break; all applied (subagent-reports/).

Found while designing: the Go tool skips directories that start with `_`, so a
`src-go/cmd/_name` would drop out of `./...`, vet, lint and helpcheck silently. The `_` name
must exist only at install time.
