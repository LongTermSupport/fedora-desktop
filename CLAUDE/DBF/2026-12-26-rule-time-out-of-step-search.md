# Independent search: a semgrep rule whose time grows faster than the file (issue #771)

Made at `4b3d44901` by a separate agent that was told the class and the hazard and was kept out of the
new test and of the branch's later commits. It searched by text and by reading and ran nothing, so
"likely" is a judgement. The measurements that followed are in the report,
[2026-12-26-rule-time-out-of-step.md](2026-12-26-rule-time-out-of-step.md).

**Not searched:** `secret-screen.yml`. The brief kept the searcher out of every file with a
secret-like name, and this rule file has one. It is measured in the report.

## Verdict per rule file

| File (`.semgrep/*.yml`) | Verdict: rule and line, reason                                                                                                                                                                                                               |
| ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| arch-pin                | No: the expressions of `arch-pinned-artefact` (24) stay on one line.                                                                                                                                                                         |
| argv-leak               | No: `secret-in-argv` (29) spans continuations, lists and docstrings only; the Ansible rule (80) is per key and line.                                                                                                                         |
| bash-conventions        | **Yes**: `loop-stdin-swallowed-by-ssh` (987, line 993). Unsure: `ccy-host-checkout-path-by-name` (835), `plan-kept-repo-by-directory` (1373), `qa-suite-cd-then-git` (1424), `ccy-unattended-refusal-status` (373). The rest: line or block. |
| boot-hold               | No: both (23, 66) stop at the next `[Unit]`.                                                                                                                                                                                                 |
| exit-count              | **Yes**: `exit-count-read-as-code` (31) pairs definitions with the rest of the module.                                                                                                                                                       |
| find-race               | No: 26 and 66 span one continued command or list.                                                                                                                                                                                            |
| gh-poll                 | No: 17, 60 and 100 are bound to a line or a continuation.                                                                                                                                                                                    |
| gh-scopes               | No: 21 and 67 are line expressions.                                                                                                                                                                                                          |
| hook-handlers           | Unsure: `hook-regex-over-raw-command` (122; 183 to 205 join imports with calls). No: 25, 227, 265.                                                                                                                                           |
| notice-stack            | No: 24 stops at the next `[Unit]`.                                                                                                                                                                                                           |
| path-run-import         | **Yes**: `path-run-import-unbootstrapped` (26) has a leading `...` at module level (38 to 41).                                                                                                                                               |
| place-issued-token      | No: 19 is capped at 15 lines.                                                                                                                                                                                                                |
| probe-exit              | No: 18 uses local statement shapes.                                                                                                                                                                                                          |
| prompt-git              | No: 16 is bound to a line.                                                                                                                                                                                                                   |
| ready-wait              | No: 26 and 98 stay inside one function or loop.                                                                                                                                                                                              |
| speech-to-text          | **Yes**: `completion-published-before-cleanup` (316) and `test-deadline-under-ten-steps` (148). Unsure: `stream-stand-in-not-a-text-stream` (206). No: the other rules.                                                                      |
| statvfs-size            | **Yes**: `statvfs-block-size` (30).                                                                                                                                                                                                          |
| stdin-wait              | No: 24 is flat patterns.                                                                                                                                                                                                                     |
| temp-exclusive          | No for the file's size: 40 to 162 are bound to a line or capped. Line 47 has nested repeats that one long line could make slow.                                                                                                              |
| walk-open               | **Yes**: `walk-opens-non-regular-file` (35). No: 221.                                                                                                                                                                                        |

## The likely rules, most concern first

1. `walk-open` 35: the sanitizers use `pattern: $X`. Lines 147 to 182 pair every expression with
   every early-exit `if`, and the condition's filters sit beside `pattern-inside`.
2. `exit-count` 31: a `pattern-inside` over two definitions (47 to 86), with the filter on the
   tool's name outside it.
3. `speech-to-text` 316: `pattern: $CLEAN` matches everything after a `with` block.
4. `statvfs-size` 30: lines 94 to 103 take every assignment that reads an attribute, with the rest
   of its scope, before the attribute's name is judged.
5. `speech-to-text` 148: every call with a keyword argument, times what follows it, times loops and
   sleeps.
6. `path-run-import` 26: one range for each statement before the block, each checked against the
   imports.
7. `bash-conventions` 993: every function that holds `ssh` scans the rest of the file.

Unsure: `bash-conventions` 839 (each bare `<<` word looks for its end), 1373, 1424 and 373 (unbounded
scans from anchors that are probably rare); `hook-handlers` 122 and `speech-to-text` 206 (joins that
grow only if both sides do).

## What each technique found

- **Text search only:** the `$CLEAN` pattern, which matches everything and which the reading had
  underrated.
- **Reading only:** the pairing in `exit-count`, `statvfs-size` and `test-deadline-under-ten-steps`,
  and the leading `...` in `path-run-import`. The text search only marked them as using
  `pattern-inside`. Reading also cleared many expressions the text search had marked.

Forms looked for: a `pattern-inside` over two definitions or over a definition and the rest of the
module; a filter beside a `pattern-inside`; a pattern that matches everything, in a taint rule or an
ordinary one; a leading or trailing `...`; a lazy expression over several lines; nested repeats.

Commands: `git ls-tree` over `.semgrep/`, `git show` of the 20 rule files above through `awk`, and a
last pass that marked the forms listed here.
