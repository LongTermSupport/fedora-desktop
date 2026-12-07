## 16:15 · action · — — Task 1.2: transcript moves to teamchat

Task 1.2, edge two: `internal/transcript` moved to `internal/teamchat/transcript`, group teamchat
(it imports only `execx`; ccy keeps importing it, which the order allows). The guest's
`transcript` ratchet row and the package's own unit row are gone (the `internal/teamchat` prefix
row now covers it). Followed by the 29 importers, the project rule `project_transcript_launcher`'s
package path and its fixture tree, the ccy routing row in `qa-routing.tsv`, and INVENTORY.md's row.
No behaviour change.

Found on the way: a diff-mode `qa-changed` of any `src-go/` change fails four `qa/cmd/qa-js` tests
on a checkout with no `extensions/node_modules` (no playbook installs it); logged as issue 548.
The same run's `hooks-path` check reports `core.hooksPath` unset in this worktree, so the git hooks
do not run on commits made here.
