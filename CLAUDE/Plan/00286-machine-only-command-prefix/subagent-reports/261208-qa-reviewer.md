# qa-reviewer on the first phase (8 Dec), with what was done about each finding

Reviewed `git diff origin/F44...HEAD` at the ccy-family commit. Verdict: fix before merge. No
caller of either old name is left that would break at run time. The version bumps agree
(3.124.712, container 2.84.709), the changelog and the `meta-deploy.list` description are
present, and nothing private leaks. The five changed bash suites, `qa-docs`, `qa-ansible`,
`qa-bash-limits` and the Go tests passed for the reviewer.

## Should fix

1. Suite isolation no longer hid the renamed command: `gates.ShippedCommands` took names from
   `scripts/go-binary-suites.tsv`, which keys on the source directory (`ccy-token-usable`), so
   a host's `~/.local/bin/_ccy-token-usable` stayed visible to QA suites. **Fixed**:
   `ShippedCommands` also reads every host row of `src-go/command-classes.tsv`, by installed
   name.
2. The plan described a gate that was not built (a templated dest needing a row naming its
   play and task), and the `COVERAGE` line gave no count of what the gate dropped. **Fixed**:
   the Detector section describes the gate as built, and the `COVERAGE` line counts the dests
   in a templated directory and says `shell`/`command` tasks are not read.

## Nits

3. `shell:`/`command:` routes are not read (the v1 `agent-bus-install` links `agent-bus`,
   `pingbus` and `agent-bus-claude` that way). **Said** in the `COVERAGE` line and the plan;
   those links go with Plan 00282.
4. The plan cited `tasks/teamchat-build-go-commands.yml`, which does not exist. **Fixed**.
5. `src-go/CLAUDE.md` said every binary lands at its old path. **Fixed**: it names the
   `_<family>-` exception.
6. The row `image:/usr/local/bin/$name` stands for four links without naming them. Left: the
   Dockerfile's loop names them, and the row is HUMAN (refusal shims an agent might type).
