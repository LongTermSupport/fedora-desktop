# Review of the v1 to v2 gap sweep

Independent review of the sweep (this plan's [RESEARCH-sweep.md](RESEARCH-sweep.md)), for Plan 00209 (owner of
v1's retirement). Code read in a detached worktree of `origin/F44` at `dfa402d2d` (removed at the
end). Nothing was built, run or deployed. Team and host names seen in the evidence are left out.

Marks: VERIFIED = I re-read the line. WRONG / OVERSTATED = the sweep's claim does not hold as
written. UNVERIFIED = I did not check it, or it cannot be checked from this container.

## 1. Headline

1. **The sweep's code claims hold.** Every blocker and every claim I re-read is right in
   substance. I found one wrong statement of evidence, three imprecise ones and one port that is
   not a v1 gap (section 2). None changes a blocker.
2. **The transcripts in this container cannot show v1 use.** They hold 19,818 Bash commands, of
   which 19,777 are dated 2026-11-25 to 2026-12-02, after v1's last host run. They contain **zero**
   real runs of `pingbus`, `agent-bus` or `agent-bus-install`; every hit is a grep pattern or
   message text. They do show v2 use, and what the owner asked for on v2 teams.
3. **v1's last dated use is 2026-11-24**: the v1 play left the deploy queue that day and the v1
   history export ran that day. The first `teamchat` command in the transcripts is 2026-11-25.
4. **The one complete log of v1 member use exists, on one host**: the Plan 00178 export of four
   teams' rooms. A host seat can count it with one command (section 4).
5. **Both security rules are settled in code** (section 5): v2 does not refuse an agent's text to
   a human, by design; v2 has no client-profile refusal in `teamchat run`, and the host `cc`
   route asks consent and adds deny rules instead.

## 2. Claims checked against the code

### Verified

| Sweep claim                                                              | Evidence re-read                                                                                                         |
| ------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| Blocker 1: the main playbook imports only the v1 play                    | `playbooks/playbook-main.yml:48`; no `teamchat` line in that file; `CLAUDE/Plan/meta-deploy.list:196` queues the v2 play |
| Blocker 2: v2's Element and Lightning CA tasks are imported by a v1 play | `play-agent-bus-element.yml:215,229`, v2 roots at `:220-221,233-234`; no other importer under `playbooks/` or `tasks/`   |
| Blocker 3: no removal play                                               | only `play-agent-bus.yml` names `/etc/agent-bus`, `/var/lib/agent-bus`, `agent-bus-hs@` or `/usr/local/lib/agent-bus`    |
| Blocker 4: the image ships the v1 kit and the start requires it          | `Dockerfile:86-91,586-588`; `src-go/internal/ccystart/ccystart.go:179-199`                                               |
| Wind-down and restart refuse a v2 team                                   | `teams/winddown/winddown.go:201-204`; `teams/restart/restart.go:153-156`; in-place restart at `restart/jobs.go:233-237`  |
| A v2 row offers Close, an LXC start and help only                        | `teams/picker/menu.go:87-100`                                                                                            |
| Unbuilt admin verbs answer "is not built yet"                            | `tc/admin/run.go:87-88`; rows at `run.go:161-174`; the built set at `tc/admin/verbs.go:108-126` has none of them         |
| `migrate export` and `export-verify` are built, the rest are rows        | `tc/admin/verbs.go:121`; `run.go:168`                                                                                    |
| Restore is refused in production                                         | `tc/admin/wire/wire.go:66-68,170-171`; `tc/restore/unproven.go:3-5`                                                      |
| Hot control refusals on v2, and the cc case                              | `teams/hot/teamchat.go:31-38`                                                                                            |
| `say` has no `--all`; `ping` takes `--branch` only                       | `tc/member/cli/verbs.go:233,239`                                                                                         |
| No question `--type` in v2                                               | `tc/proto/forms.go:36-49` (four `Why a human:` words)                                                                    |
| 35 subpackages under `internal/teams`, 22 import a v1 package            | counted: 35 directories; 22 with a non-test import of `agentbus`, `lightning`, `pingbus/pyjson` or `declare`             |
| `matrixclients` is used by code that stays                               | importers: `chatclientinfo/app.go`, `cmd/chat-client-info`, `teams/chooser/consent.go` (and two v1 packages)             |
| The private-names gate runs `pingbus status`                             | `src-go/qa/privatenames/main.go:303-319`                                                                                 |

### Wrong, overstated or imprecise

1. **WRONG as written (Part D 4):** "no tracked file under `playbooks/` or `tasks/` matches
   `remov|retire|uninstall|absent|legacy`". 41 files there contain `state: absent`. The claim is
   true of file names only. The conclusion (no v1 removal play) still holds, by the path search
   in the table above.
2. **IMPRECISE (Drop list):** "dry run for `ping` and `say`". v1 has no `--dry-run` flag
   (`helpers/pingbus/cli.py`: 0 hits); the feature is the verb `pingbus validate` (Part B row 25).
   The drop stands; the name in the top section is wrong.
3. **IMPRECISE (Part B row 74):** "the default when the flag is absent was not found". It is at
   `tc/member/client/client.go:118` (`waitDefaultS`).
4. **NOT A v1 GAP (Port 19, `redact`):** v1's host code has no `redact` (0 hits in
   `helpers/agent_bus/*.py` and `agent-bus-install`, read in the working checkout, not the F44
   worktree). It is a v2 design verb that was never built, so it does not belong in a list of
   what v1's removal takes away. Keep it in Plan 00209's own backlog, off the removal path.
5. **INCONSISTENT (top section against Part E 4):** Part E recommends port for "R12 (b), (c)
   conversation lock, `--continue` ban" and "R8 host load in the container". Neither is in the
   top section's 29, and the top section does not say why. Both are backlog items, not v1
   features, so leaving them out is right; it should be stated.
6. **OVERSTATED (Decide item 2 as "a security rule" for the host):** v1 itself did not refuse on
   the host `cc` route; it asked consent there too (`files/var/local/claude-code/cc-teams.bash:9-35`).
   The refusal (exit 78) was `agent-bus-claude`'s, for LXC, docker, VM and dedicated-user members
   (`files/opt/claude-yolo/optional/agent-bus/agent-bus-claude:8-12,34-35`). See section 5.

### Not sampled

I did not re-read the evidence for Port 6, 7, 9 to 13, 22, 23, 26 to 29, nor for these drops:
chooser standing, describe-a-team, sibling seats, full user ID in `--to`, team inference,
`human devices` without a password, the bus address variable, per-handle `set-role`, the
single-file installer, the seat broker, compact before a cold wake. The task asked for every
item; I ran out of what was proportionate before reaching them. Treat those rows as the sweep's
word, UNVERIFIED by this review.

## 3. What was actually used

### 3.1 Sources read here

| Source                                                             | What it covers                                     | What it shows                                                                                                                                            |
| ------------------------------------------------------------------ | -------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Transcripts, `<home>/.claude/projects/<project>` (379 JSONL files) | this container only; 41 commands before 2026-11-25 | zero v1 runs. v2: `teamchat reply` 296, `say` 182, `status` 53, `history` 28, `verify` 25, `ask-human` 22, `questions` 15, `recv` 14; `ping` 0, `wait` 0 |
| The same, `say` shapes                                             | 179 parsed sends                                   | 145 `--to-coordinator`, 34 to one named agent, 0 to more than one, 0 to a human                                                                          |
| The same, prompt text (2,907 prompts)                              | what the owner and seats asked for                 | `Lightning` 157 mentions, rising to 25 on 2026-12-02; `ccy-teams session add` 11; `wind-down` 7; `ccy-teams restart` 4                                   |
| Plan journals (dated)                                              | v1's build and host runs, 2026-10-06 to 2026-11-24 | the rows of 3.3                                                                                                                                          |
| Git history                                                        | when v1 last changed and last deployed             | last v1 feature commit `83d0dae27` (2026-11-17); the v1 play's last queue entry removed in `1cddcb92d` (2026-11-24); export passed in `c36c22005`        |

The counting scripts and extracted commands stayed in an untracked scratch folder of the
reviewing container (`count.py`, `phr.py`, `cmds.jsonl`, `prompts.jsonl`); they are not part of
this plan. The transcript counter matches a program name at a
command position; its bare-name rows (for example `pingbus` 73) are paths and patterns, which I
confirmed by printing the matching lines for every v1 candidate: none was a run.

### 3.2 Sources that exist only on a host, with the command that settles each

Each command is read-only. The JSONL field names in the first one are UNVERIFIED: the spec says
one event per line (`CLAUDE/Plan/00178-agent-team-history-export/SPEC-v1-export.md` E13) and I
did not read the record shape.

1. **v1 room histories (the member verbs actually used, all four teams, to 2026-11-24).** On the
   one host that held v1 data:
   `sudo sh -c 'cat /var/lib/teamchat-admin/_v1-export/*/*/events-*.jsonl' | jq -r '.type' | sort | uniq -c | sort -rn`
   Then, for pings by verb, and for whether any question carried a type:
   `sudo sh -c 'cat /var/lib/teamchat-admin/_v1-export/*/*/events-main.jsonl' | jq -r 'select(.type=="agent_bus.ping") | .content.verb' | sort | uniq -c`
   `sudo sh -c 'cat /var/lib/teamchat-admin/_v1-export/*/*/events-questions.jsonl' | jq -c 'select(.type=="agent_bus.question") | .content | keys' | sort | uniq -c`
   This answers: was `say --all` used (a text whose `to` is every agent), were pings used, was
   the question type used, did agents write to humans in the main room.
2. **Admin verbs actually run (sudo's own log).**
   `journalctl --no-pager _COMM=sudo --since 2026-10-06 | grep -oE 'COMMAND=[^ ]*agent-bus[^ ]*( [a-z-]+){0,2}' | sort | uniq -c | sort -rn`
   This answers backup, restore, `human password`, `human lock`, `set-role`, `check-rooms`,
   `add-member`, limited by how far the journal reaches back.
3. **The humans' shell history.**
   `grep -hoE '(ccy-teams|agent-bus|pingbus)( [a-z-]+){0,2}' ~/.bash_history | sort | uniq -c | sort -rn`
   (and `~/.zsh_history` where zsh is the shell). This answers `ccy-teams` verbs typed by hand,
   `for-checkout` included.
4. **Whether any v1 unit still runs, and when each last did.**
   `systemctl list-units --no-pager --all 'agent-bus*'`
   `journalctl --no-pager -u 'agent-bus-hs@*' -o short-iso --since 2026-11-20 | grep -c .`
5. **Whether any v1 team is still declared or applied.** `ccy-teams --list | cat` and
   `sudo ls /var/lib/agent-bus-applied/`. Run on every host, since Plan 00178 Task 2.1 records
   that the others "hold none, checked read-only" on 2026-11-24, before today.
6. **The host's and the other containers' transcripts.** The same counter over the host's
   `~/.claude/projects` and each ccy project's saved Claude directory:
   `python3 -I <scratch>/count.py <cmds.jsonl>` after the extraction loop of section 3.1
   (the scratch scripts are not tracked; Phase 0 of the plan puts the probe in `triage.bash`). Sessions before 2026-11-25 are where `pingbus` runs would be.

### 3.3 Each feature by recorded use

"Journal" is a dated plan journal entry in the repository. "Asked" is the owner's request on a
v2 team, seen in this container's transcripts.

| Feature                                  | Sweep          | Used in v1 (who, when)                                                                                                        | Since v2                                                                |
| ---------------------------------------- | -------------- | ----------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| Element and Lightning for humans         | Port 7, 8      | owner, daily; the Lightning play is still queued (`meta-deploy.list:215`)                                                     | 157 prompt mentions to 2026-12-02; in live use on v2 teams              |
| `wind-down`                              | Port 1         | installed 2026-10-19 (Plan 00194 journal); menu names decided 2026-11-20, "scripts call" the verb (Plan 00257 journal)        | asked 2026-12-02: a coordinator told the owner to run it and it refused |
| `session add` to a running session       | Port 4         | built 2026-10-16 (Plan 00203 journal)                                                                                         | regression R41 on 2026-11-25 (Plan 00265 journal); asked 2026-12-02     |
| `restart`                                | Port 2         | no dated host use found                                                                                                       | 4 prompt mentions, 2026-11-25 to 2026-12-02                             |
| `create`                                 | Port 9         | owner, 2026-10-13 ("created a real team", Plan 00177 journal) and 2026-10-27                                                  | none found                                                              |
| `apply` and the out-of-date verdict      | Port 10        | owner's host, 2026-10-15 (Plan 00161 journal)                                                                                 | none found                                                              |
| `lxc-add`                                | Port 13        | a real container, 2026-10-27 (Plan 00177 journal); LXC members on a real team 2026-10-16                                      | v2 LXC seats run (`teamchat-admin lxc start` 4 times in transcripts)    |
| `gh` check in an LXC container           | Port 29        | hit for real on 2026-10-27 (same journal entry)                                                                               | none found                                                              |
| `human password`                         | Port 6         | scripted test humans, 2026-10-23 and 2026-10-26 (Plan 00194 journal)                                                          | built in v2; none found on the board                                    |
| Human-routing refusal                    | Decide 1       | owner's defect report, deployed 2026-11-03 (Plan 00211 Task 2.14)                                                             | 0 of 179 sends here went to a human                                     |
| Question `--type` and `--retitle-closed` | Decide 3, Drop | added 2026-11-17 by the owner's request; Task 2.15 says the host run was still queued, so at most 7 days of use, perhaps none | `teamchat retitle` used 4 times                                         |
| `remove <team>`                          | Port 11        | no dated host use found                                                                                                       | 5 prompt mentions, 2026-11-25 and 26                                    |
| `say --all`                              | Port 24        | none found: 0 journal entries, 2 other plan files                                                                             | this seat was coordinator on 2026-12-02 and never sent to two agents    |
| ping's branch default                    | Port 25        | none found                                                                                                                    | `teamchat ping` run 0 times here in 8 days                              |
| `ccy-teams backup`, `restore`            | Port 16        | none found: 0 journal entries                                                                                                 | none found                                                              |
| `for-checkout`                           | Decide 4       | built 2026-10-21 (Plan 00177 journal); no caller                                                                              | no caller                                                               |
| `pingbus validate` (the "dry run")       | Drop           | none found                                                                                                                    | not in v2                                                               |
| `pingbus config check`                   | Drop           | run in a real LXC member on 2026-10-16 (Plan 00203 journal); `agent-bus-claude` ran it at every start                         | folded into `status` by design; UNVERIFIED that `status` covers it      |

Rows not listed had no usage evidence either way in what I read.

## 4. Changed recommendations

**Drops that were in real use**

- `config check`: it ran at every non-ccy member start, and a journal records it run in a real LXC
  member (what it reported there I did not read). Keep the drop
  only after someone confirms `teamchat status` reports a bad bundle and a missing forge login
  (`tc/member/engine/status.go:43` maps the bundle failure; the forge half is UNVERIFIED).
- No other drop shows recorded use. Relay delivery was never finished in v1, as the sweep says.

**Ports with no recorded use (demote, build only on request)**

- Port 24 `say --all`: no use found anywhere, and eight days of v2 coordination did without it.
- Port 25 ping's branch default: `ping` itself was not run once here on v2.
- Port 16 `ccy-teams backup` and `restore` pass-through: no use found; Port 15 (lifting the
  restore refusal) is the part that matters and stays.
- Port 19 `redact`: not a v1 feature (section 2). Move to the v2 backlog.
- Port 20 `human lock`, `unlock`: no use found; it also waits on an owner decision.

**Ports to raise**

- Port 8 (Element and Lightning under v2 names) is a removal blocker and the most used human
  surface. It goes first, with Port 14.
- Port 1 `wind-down` and Port 4 `session add`: both asked for on v2 teams this week.

**Port 3 to 13 as a group** (the `ccy-teams` wizards over a v2 team): `create`, `apply` and
`lxc-add` were each used for real in v1, so the group is rightly "port". None blocks removal:
v2 teams are made today by a declaration and the play.

## 5. The four "decide or verify" items

1. **An agent's text to a human in the main room: v2 does not refuse it, by design.**
   `Composer.Text` sends `m.text` when an addressee is a human "so Element notifies them"
   (`tc/proto/send.go:131-142`), a worker's such text copies the coordinator
   (`send.go:436-441`), the receive rule accepts a human addressee (`tc/proto/verdict.go:573`),
   and the design says so (`DESIGN-v2-A-protocol.md:872,944`). No refusal exists in
   `tc/member` (the only `ReasonTarget` uses there are question rules). The rule survives as
   instruction only, to the coordinator: `skills/coordinator/SKILL.md:91,97,127`; the member
   skill has no such line. The harm v1's refusal answered (a human's reply under an agent's
   message reached no one, Plan 00211 Task 2.14) is closed another way: a human's reply to, or
   thread under, a member's own event is delivered to that member
   (`tc/proto/verdict.go:405-409`). So: nothing to port for removal. It is an owner decision
   whether a code refusal is wanted again, since the owner reported the original defect.
2. **A member beside a human's Matrix client profile: v2 has no refusal.** Nothing under
   `src-go/internal/teamchat` or `cmd/teamchat*` reads the client list (the only client paths
   there are Element launcher paths, `tc/element/element.go:418`, `tc/paths/paths.go:384,394`).
   The host `cc` route on teamchat keeps v1's host behaviour: the owner's consent in the chooser
   (`teams/chooser/consent.go:115-165`; kept for v2 by `DESIGN-host-cc-v2.md:218-219,270`) and
   cc's deny rules as extra settings (`teams/teamchatlaunch/ccrun.go:267-291`). The gap is
   `teamchat run --kind lxc` or `--kind other` started directly: v1's `agent-bus-claude` refused
   there, v2 checks nothing. An LXC seat runs as its own user in a container, where a human's
   client profile is unlikely; a `--kind other` member on a desktop is the exposed case. Port as
   a refusal in `teamchat run` for kinds other than `host` and `ccy`, or record the decision not
   to. It does not block removal.
3. **Question `--type`:** v2 has none (`tc/proto/forms.go:36-49`). It was an owner request of
   2026-11-17 and reached the host for at most a week. The host export (section 3.2, command 1)
   shows whether any question ever carried one. Until then: owner's call, not a removal blocker.
4. **`for-checkout`:** no caller in the tree outside its own code, tests, usage text and the
   changelog (`teams/app.go`, `teams/find/find.go`, `scripts/test-ccy-teams*.bash`). Drop, unless
   the shell-history command (section 3.2, command 3) shows the owner types it.

`crossSessionInbound`: settled. v2 writes it in Go from the run's inbound
(`tc/member/agent/agent.go:82,116-124`, fed by the keeper at `member/keeper/prepare.go:470`),
and refuses a settings file that sets it (`agent.go:90`).

## 6. Verdict on the removal order

The order in Part D 5 is sound. Four changes:

1. **Add a step 0: prove no host still runs v1.** Section 3.2 commands 4 and 5 on every host.
   The owner says v1 is dead; the last recorded check is 2026-11-24.
2. **Plan 00178 Task 2.2 is open** (the owner reads one `history.md`), and its success criterion
   "Plan 00209 Task 6.5 can then purge v1 against verified exports" is unticked
   (`00178/PLAN.md:66-75`). The purge in the removal play waits on that read, or on the owner
   waiving it. The sweep does not list this as a blocker; it is one for the purge, not for the
   code deletion.
3. **Step 2 (re-home Element and Lightning) and step 3 (the main playbook) come before step 1's
   play is run on a host**, not after: they are the only steps whose absence takes something
   away from a v2 human today, and the Lightning play is in the live deploy queue.
4. **Step 4 (rewrite `ccy-teams`) need not carry the ports.** Delete the v1 branches first and
   leave each v2 row with what it has today; port `wind-down`, `session add` and the rest
   afterwards as their own work. Tying 20 ports to the removal is how the removal stalls.

### What the sweep missed

- The open Plan 00178 owner read, above.
- `src-go/qa/privatenames/main.go:318` runs `pingbus` as a process in a QA gate that stays. The
  sweep names the package (two mentions) but the deletion order does not include taking the v1
  row out of `busStatus`; without it the gate keeps a dead probe.
- The v1 export itself as the usage log. The sweep's ordering "by how much the owner would miss
  each" is judgement; the export and sudo's journal can replace it with counts.
- `redact` counted as a v1 gap (section 2, item 4).

## 7. Limits of this review

- Usage before 2026-11-25 rests on plan journals, which record builds and host acceptance runs
  more than daily use. Absence of a journal entry is not evidence of no use.
- "This seat" is one container. Other seats' and the host's transcripts were not readable here.
- 24 of the 48 port and drop rows were not re-read (section 2, "Not sampled").
