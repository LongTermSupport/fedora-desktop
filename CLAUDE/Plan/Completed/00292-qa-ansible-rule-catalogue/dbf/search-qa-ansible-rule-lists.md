# Search: qa-ansible rule lists apart from the rules the scan reports

Independent search from the class description alone. The dispatch contained no rule or pattern. No detector or rule directory was opened and no linter was run.

Read: `src-go/qa/ansible/*.go` (non-test; report, run, walk, playux, sudoers, audience, playbooks and every rule file), `src-go/qa/cmd/qa-ansible/main.go`, `scripts/qa-ansible.bash`, `CLAUDE/QA.md` (gate row at line 190, rule sections 2570-3415).

## 1. Every check the scan can report, and how it is emitted

"ID in text" = finding text is `<file>:<line>: <rule-id>: <why>`. "No ID in text" = the ID, if any, is only in the stdout label `ERROR (label)` or the JSON message.

| # | Check | Emission | Slice | Source |
|---|---|---|---|---|
| 1 | fail-fast | no ID in text; label `fail-fast` | FailFast | run.go:207 |
| 2 | hygiene (shebang, exec bit) | no ID; label `hygiene` | Hygiene | playbooks.go:105 |
| 3 | self-ref var | no ID; label `self-ref var` | SelfRef | run.go:226 |
| 4 | scope (vars.scope, scope guard) | no ID; label `scope` | Scope | playbooks.go:228 |
| 5 | audience | no ID; label `audience`; stored in Scope | Scope | audience.go:167 |
| 6 | deprecated fact var | no ID; label `deprecated fact var` | FactVars | run.go:271 |
| 7 | guessed uid in runtime path | no ID; own label; stored in FactVars | FactVars | run.go:271 |
| 8 | regex-backref-escape | no ID in text; ID in label | RegexBackref | regexbackref.go:398 |
| 9 | regex-class-escape | no ID in text; ID in label | RegexEscape | regexescape.go:224 |
| 10 | root-umask | no ID in text; ID in label | RootUmask | rootumask.go:323 |
| 11 | sudoers-rule | no ID in text; ID in label | Sudoers | sudoers.go:732 |
| 12 | setting-checked-late | ID in text | PlayUX | playux.go:461 |
| 13 | vault-secret-by-hand | ID in text | PlayUX | playux.go:496, 562 |
| 14 | ansible-cli-without-chdir | ID in text | PlayUX | playux.go:604 |
| 15 | no-log-hides-failure | ID in text | PlayUX | playux.go:621 |
| 16 | probe-before-install | ID in text | PlayUX | playux.go:772 |
| 17 | module-built-for-running-kernel | ID in text | PlayUX | playux.go:539 |
| 18 | command-always-changed | ID in text | PlayUX | alwayschanged.go:59 |
| 19 | changed-when-on-success | ID in text | PlayUX | onsuccess.go:55 |
| 20 | scratch-always-changed | ID in text | PlayUX | scratchchanged.go:68 |
| 21 | pipx-name-not-canonical | ID in text | PlayUX | pipxname.go:47 |
| 22 | remote-dir-copy | ID in text | PlayUX | remotedircopy.go:50 |
| 23 | checkout-by-home-path | ID in text | PlayUX | checkouthome.go:32 |
| 24 | ccy-tree-from-checkout | ID in text | PlayUX | ccytree.go:36 |
| 25 | system-write-without-become | ID in text | PlayUX | systemwrite.go:95 |
| 26 | hardening-in-optional-play | ID in text | PlayUX | optionalhardening.go:127 |
| 27 | image-build-arg-volatile | ID in text | PlayUX | buildargvolatile.go:114, 118 |
| 28 | shell-snapshot-dropped-name | ID in text | PlayUX | snapshotdropped.go:219 |
| 29 | install-guard-trusts-record | ID in text | PlayUX | recordguard.go:401 |
| 30 | filter-list-unchecked | ID in text | PlayUX | filterlist.go:331 |
| 31 | duplicate-managed-block | ID in text | PlayUX | managedblock.go:87 |
| 32 | not parseable as YAML | no ID at all: `<file>:<line>: cannot be parsed as YAML, so ...` | PlayUX or the check's own slice | playux.go:660, alwayschanged.go:54, onsuccess.go:50, regexbackref.go:120, rootumask.go:114 (error returns: playux.go:836, optionalhardening.go:75) |

Totals: 31 named checks (11 outside PlayUX, 20 in PlayUX) and 1 finding with no ID (32). Rules 8-11 carry no ID in the finding text. A not-YAML finding suppresses the later PlayUX rules for that file (playux.go:875).

## 2. Hand enumerations, what each leaves out

### A. Pass line (report.go Summary, tick line)
Prose, no IDs: fail-fast; self-referential vars; deprecated `ansible_<fact>` vars; regex backreferences and letter escapes; root-umask; "settings checked first, asked for, Ansible CLIs run from the checkout, no_log failures readable" (rules 12-15); sudoers rules pinned and switchable; kernel hardening in always-run plays (26); scope+guard; shebang+exec.
Leaves out (17): guessed uid (7), probe-before-install (16), module-built-for-running-kernel (17), command-always-changed (18), changed-when-on-success (19), scratch-always-changed (20), pipx-name-not-canonical (21), remote-dir-copy (22), checkout-by-home-path (23), ccy-tree-from-checkout (24), system-write-without-become (25), image-build-arg-volatile (27), shell-snapshot-dropped-name (28), install-guard-trusts-record (29), filter-list-unchecked (30), duplicate-managed-block (31), and audience (5) unless "scope+guard" is read to cover it.
Names carried that no rule reports: none.

### B. Failure count line (report.go Summary, cross line)
Ten buckets: fail-fast, hygiene, self-ref var, scope/guard, deprecated fact var, regex backref, regex escape, root umask, play ux, sudoers rule. These are slices, not rules: 20 rules fall under "play ux" with no breakdown; audience is hidden in scope/guard; guessed uid in deprecated fact var. Names carried that no rule reports: none.

### C. `--help` text (run.go usageText)
Names every rule by ID except remote-dir-copy (22), ccy-tree-from-checkout (24), hardening-in-optional-play (26). Names nothing for audience (5) or the not-YAML finding (32). Names carried that no rule reports: none.

### D. JSON report (report.go JSON)
Check keys (`failFast, hygiene, selfRef, scope, factVars, regexBackref, regexEscape, rootUmask, playUx, sudoersRule`) are slices. Failure messages:
- PlayUX message: "play-ux: a setting checked late or demanded by hand, an Ansible CLI outside the checkout, a failure no_log hides, or a command that reports changed on every run". Covers rules 12, 13, 14, 15, 18; leaves out 15: 16, 17, 19-31 less none (that is 16, 17, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31). One string serves all 20 rules.
- FactVars message "top-level ansible_<fact> var (removed in ansible-core 2.24)" is also attached to guessed-uid findings (7), which are not fact variables.
- Scope message "scope: <why>" is also attached to audience findings (5).
- FailFast, SelfRef and FactVars messages carry no rule ID; regexBackref, regexEscape, rootUmask, playUx and sudoersRule messages start with their slice's ID.
Names carried that no rule reports: none ("play-ux" is a slice name, not a rule).

### E. Comments that list or count rules
- walk.go:1-9 package doc: "runs eight checks ... and the six play-UX rules". Lists error-hiding, shebang/exec, self-default, scope/guard, fact vars, guessed uids, regex backreference, root umask. Leaves out regex-class-escape (9), sudoers-rule (11), audience (5), 14 of the 20 PlayUX rules. "eight" and "six" match nothing the scan now runs.
- run.go:170 doc of Scan: "runs the eight checks" (same stale count).
- playux.go:644 doc of playUX: "the six rules' findings" (true for 12-17 only).
- playux.go:732 doc of judgeTasks: "runs the six rules" (same).
- playux.go:845-850 doc of scanPlayUX: names the six, command-always-changed, changed-when-on-success, install-guard-trusts-record, filter-list-unchecked, pipx-name-not-canonical, system-write-without-become, remote-dir-copy, checkout-by-home-path, then duplicate-managed-block, scratch-always-changed, image-build-arg-volatile. Leaves out ccy-tree-from-checkout (24, called at playux.go:874), hardening-in-optional-play (26, called at 873), shell-snapshot-dropped-name (28, called at 890).
- cmd/qa-ansible/main.go:1-5 package doc: error-hiding, hygiene, self-default, scope/guard, fact vars, guessed uids, regex backreference escapes, root umask. Leaves out regex-class-escape, sudoers-rule, audience, all 20 PlayUX rules.
- scripts/qa-ansible.bash header: fail-fast, hygiene, self-ref, scope, fact vars, regex backref, regex escape, root umask. Leaves out sudoers-rule, all 20 PlayUX rules, audience. Its jq line lists every slice key.
- Outside the stated scope, noted: src-go/CLAUDE.md qa/ansible paragraph says "the six play-UX rules of Plan 00230" and ends its list at root umask.
Names carried that no rule reports: none.

### F. CLAUDE/QA.md
- Gate row, line 190: names fail-fast, self-default, deprecated fact vars, guessed uid, regex-backref-escape, regex-class-escape, root-umask, all 20 PlayUX rules, shebang/exec hygiene. Leaves out sudoers-rule (11; its section at line 2751 says "Run by qa-ansible.bash"), vars.scope and scope guard (4), audience (5). Occurrences on that line: "sudoers" 0, "audience" 0. Names carried that no rule reports: none.
- Per-rule sections (lines 2570-3415) each name qa-ansible.bash. No heading section for scope or audience was found.

## 3. Matrix (x = left out; rules 12-15 are named in every list and not shown)

| Check | Pass line | Count line | --help | JSON msg | walk/Scan/main docs | scanPlayUX doc | QA.md row 190 |
|---|---|---|---|---|---|---|---|
| scope guard | . | . | . | . | . | n/a | x |
| audience | x | inside scope | x | inside scope | x | n/a | x |
| guessed uid | x | inside fact var | . | mislabelled | . | n/a | . |
| regex-class-escape | . | . | . | . | x | n/a | . |
| sudoers-rule | . | . | . | . | x | n/a | x |
| probe-before-install | x | play ux | . | x | six | . | . |
| module-built-for-running-kernel | x | play ux | . | x | six | . | . |
| command-always-changed | x | play ux | . | . | x | . | . |
| changed-when-on-success | x | play ux | . | x | x | . | . |
| scratch-always-changed | x | play ux | . | x | x | . | . |
| pipx-name-not-canonical | x | play ux | . | x | x | . | . |
| remote-dir-copy | x | play ux | x | x | x | . | . |
| checkout-by-home-path | x | play ux | . | x | x | . | . |
| ccy-tree-from-checkout | x | play ux | x | x | x | x | . |
| system-write-without-become | x | play ux | . | x | x | . | . |
| hardening-in-optional-play | . | play ux | x | x | x | x | . |
| image-build-arg-volatile | x | play ux | . | x | x | . | . |
| shell-snapshot-dropped-name | x | play ux | . | x | x | x | . |
| install-guard-trusts-record | x | play ux | . | x | x | . | . |
| filter-list-unchecked | x | play ux | . | x | x | . | . |
| duplicate-managed-block | x | play ux | . | x | x | . | . |

Mislabels: guessed uid reported as "top-level ansible_<fact> var"; audience as "scope:"; 20 PlayUX rules under one JSON message naming 5.
Stale counts: "eight checks" and "six play-UX rules" (walk.go, run.go, playux.go x3, src-go/CLAUDE.md).
Enumerations examined: 12 in scope (pass line, count line, usageText, JSON messages, walk.go doc, Scan doc, playUX doc, judgeTasks doc, scanPlayUX doc, main.go doc, wrapper header, QA.md row 190) plus src-go/CLAUDE.md. Every one that claims to list rules (all but the count line) leaves at least one out. None carries a name no rule reports.

## 4. Searches run

Text:
- `grep -n "func scan|append(f\.|f\.[A-Za-z]* = append"`: every place a finding enters the report (10 slices, emit lines).
- `grep -n 'rule[A-Za-z]* *= *"'` and `"[a-z]+(-[a-z]+)+: "`: the 20 rule ID constants and the ID-prefixed JSON messages.
- `grep -n "cannot be parsed as YAML"`: the ID-less not-YAML sites.
- `grep -n "sudoers-rule|ruleSystemWrite|ruleSnapshotDropped|ruleVaultByHand|ruleCLIChdir|ruleRunningKern"`: constants and the sudoers emit.
- `grep -n "six rules|eight|seven|Package"`: stale counts.
- QA.md: `grep -n "qa-ansible"`, heading search for sudoers-rule/scope/audience, per-term counts on line 190.

Reading: report.go, run.go, main.go, the wrapper, walk.go doc, scanPlayUX and reportPlayUX, the emit sites of sudoers, audience, playbooks, snapshot, systemwrite.

## 5. What each technique found that the other could not

Text search found: the complete set of rule ID constants and emit sites across 20 files (closure on "no further ID exists"); the five ID-less not-YAML sites; the zero counts of "sudoers" and "audience" in the roughly 6,000-character QA.md row, which reading would likely miss.

Reading found: that audience findings live in the Scope slice and guessed-uid in FactVars (so they are counted and worded as other rules); that rules 8-11 carry no ID in the finding text (an ID-prefix grep misses them); that scanPlayUX's doc omits three rules its body calls (doc against call list); that "eight" and "six" no longer match the call list; that one JSON PlayUX message serves 20 rules; that a not-YAML finding suppresses the later PlayUX rules for that file.
