# meta-deploy no-prompt change: the reviewer's three must-fixes (#466)

This follows the qa-reviewer's verdict "fix first" on the change that makes every meta-deploy
unit run with stdin from `/dev/null`. It fixes the three must-fixes and nothing else. Following
the owner's words on #466, no gate, checker or lint was added. The only new code is in
meta-deploy's own test suite.

## 1 and 2: one table-driven case covers every run site and `RUN_BASH_HEADLESS=0`

The old case in `scripts/test-meta-deploy.bash` covered only a script entry and a plan's
`deploy.bash`. The new case replaces it with one case and a table:

- **The reader:** every unit is the same small script. It prints `HEADLESS=${RUN_BASH_HEADLESS-unset}`,
  then tries to `read` stdin and prints `UNIT READ ...` or `UNIT GOT EOF`.
- **The list:** a script entry, a playbook entry, `changed-plays` (through the run.bash
  stand-in) and the plan `00006-asks`, which has a triage, a deploy and an acceptance.
- **The input:** meta-deploy's own stdin gets twenty lines of `typed`.
- **The check:** for each of the 7 rows, the unit's capture log must hold both `UNIT GOT EOF`
  and `HEADLESS=0`. The rows are script entry, playbook entry, changed-plays, triage before,
  deploy, triage after and acceptance.

**Red, then green.** Each mutation went into a scratch copy of the tree and was removed
afterwards. The tracked file was never changed for the proof.

| Mutation in `meta-deploy.bash`            | Rows that failed                            |
| ----------------------------------------- | ------------------------------------------- |
| `RUN_BASH_HEADLESS=0` removed from export | all 7 ("RUN_BASH_HEADLESS is not 0")        |
| `</dev/null` removed, single-unit site    | script entry, playbook entry, changed-plays |
| `</dev/null` removed, triage before       | triage before                               |
| `</dev/null` removed, deploy              | deploy                                      |
| `</dev/null` removed, triage after        | triage after                                |
| `</dev/null` removed, acceptance          | acceptance                                  |

The single-unit site is one line, and it runs all three entry kinds.

With the code unchanged, the whole suite passes (`passed: 40`), and `shellcheck -x` is clean on
every changed bash file.

## 3: the claim "a prompt fails at once"

That claim was wrong. With stdin from `/dev/null`:

- a bash `read` gets end of input, and its script decides what that means;
- an Ansible `pause:` gets an empty answer, and the play carries on with it
  (`play-basic-configs.yml` takes its default that way);
- a prompt that opens `/dev/tty` itself still waits.

So the closed stdin stops a hang, but it does not stop a wrong answer. That is why authors must
read what an entry runs. The rule now says this in one place only: the meta-deploy section of
`CLAUDE/AgentNotes.md`. The other copies that restated the claim now point there instead:

- the header of `CLAUDE/Plan/meta-deploy.list`
- the comment in `CLAUDE/Plan/meta-deploy.bash`
- the header of `r79-private-names.bash`

CLAUDE.md, PlanWorkflow and the 00257 script never made the claim, so they are unchanged. The
earlier subagent report and the journals keep the old wording, because they record history.

## Not done (nits, out of scope)

- Nit 4: the sudo wording ("prime it once" / "opens the terminal itself") is unchanged.
- Nit 5: the stray Plan 00274 comment in the list is still there.
- Nit 6: the journals are append-only, so they were not touched.

## QA

- `qa-changed.bash` was run after checking that no other run was active. It passed with exit 0
  on 5 changed files, the meta-deploy suite included. The diff touched neither Go nor a
  playbook, so the known environment failures (go-qa, ansible-syntax) were not triggered.
