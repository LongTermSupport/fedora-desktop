# qa-reviewer: Plan 00282 triage fixes and meta-deploy prune, effd39184..337c39ac5

The reviewer is read-only. This file holds its reply as returned, then what was done with each
finding.

## Reply

**Verdict**: FIX-BEFORE-MERGE

Should fix:

1. Entries were pruned, but the plans waiting on them were not updated. The pruned
   `play-claude-yolo.yml` and `play-teamchat.yml` carried the Plan 00273 and 00274 descriptions;
   00273 Task 1.4 still says "host run queued", 00274 waits on a run that has happened. AgentNotes
   says an entry is removed "in the commit that records the result". Fix: note the pass in each
   owning plan.
2. The `changed-plays` fault was noted in the plan but never logged as an issue or plan (Dogfood
   rule). Fix: file an issue and cite it.
3. 00276 was pruned with its result unknown; a run that ended "installs on the next run" is still
   owed. The real defect is a PASS that cannot tell installed from deferred. Fix: keep the entry
   until the install is confirmed; log the fault.
4. The new test does not cover `probe-usage.bash` (the WARN cause and the pipefail wrappers).
   Fix: add a stub case where a read fails, expecting failure.

Nits: stub timestamps were 2025 while `--since` is 2026-11-20; one long description line in
`meta-deploy.list`.

Checked and clean: the find under sudo -n returns 0 with no v1; jq strftime is UTC; no raw
journal line reaches the report; 11 entries pruned; anonymisation; journal format; the WARN
sweep found only the two probes.

## Resolution

1. Fixed: 00273 Task 1.4, 00274 Task 1.7 and 00265's live-proof paragraph note the 3 Dec pass.
2. Not filed here: the seat has no brief to file issues; reported to the coordinator to log,
   with the 00276 PASS-cannot-tell fault (item 3).
3. Fixed: the 00276 entry is back in the list, its description asking for the run's
   "==> LIGHTNING" line; 00276 Task 2.1 says so.
4. Fixed: `test-probe-state.bash` now runs `probe-usage.bash` too, including a failing sudo-log
   read that must fail the probe and name its cause; red against the original probes.

Nits fixed: 2026 epochs; the line is re-wrapped.
