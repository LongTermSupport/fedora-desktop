**Verdict: fix first**

## QA review: Plan 00271 Task 2.6, `teamchat permalink`

The verb itself is sound. I found no route that turns a wrong room or an unknown id into a link. The blockers are in how it ships and what its text claims.

### Must-fix

1. **The change carries no ccy or container version bump, and the version files in the tree go backwards.** `files/var/local/claude-yolo/image-source-paths:27,36,41,48,49` lists `member/engine`, `kit`, `records`, `wire` and `wiring` as sources the image's builder stage compiles. This diff changes all five, plus the plugin skills, which also ship in the image (Task 4.1 says so). It needs a new `CCY_VERSION`, a matching container LABEL and `REQUIRED_CONTAINER_VERSION`, and a changelog entry. The pre-commit hook `scripts/git-hooks/lib/ccy-image-staged.bash` will refuse the commit as scoped.
   - **Hazard:** the uncommitted copies of `Dockerfile`, `claude-yolo` and `docs/ccy-changelog.md` (marked "other work") lower HEAD's 3.124.168 / 2.84.140 to 3.124.165 / 2.84.139, and drop the changelog entries for 3.124.166 to 3.124.168.
   - **Failure:** if the bump is staged from those copies, or they go in with this commit, the versions regress. `qa-ccy-version-base` refuses that at merge into F44.
   - **Fix:** bump from HEAD's numbers (3.124.169 / 2.84.141, or later), add the changelog entry for this verb, and do not stage the regressed copies.

### Should-fix

2. **The texts promise "sent", but only part of what a member sends has a record.**
   - Where: `engine/permalink.go:17`, `cli/verbs.go:289`, `kit/coordinator.txt:116-117` and its plugin copy.
   - Why: `storedRoom` finds a send only through `s.SentOf`. `trackSent` (`engine/sender.go:466-487`) records only text and pings, only in main (`recordPosted`, `sender.go:431-435`), and only those naming at least one agent other than this member.
   - **Failure:** a coordinator runs `teamchat permalink` on its own `report` (for example a digest part), on a `say` addressed only to humans, or on its own thread post. It gets exit 23 "holds no record", although the skill told it this works. The fallback in the refusal is correct, so no wrong link results.
   - **Fix:** narrow the wording to "a message delivered to it, dropped, or a say or ping it sent in main to an agent", or record more sends.

3. **A room the roster no longer names gets exit 23 `not-found`, whose meaning is wrong for it.**
   - Where: `engine/permalink.go:65` (template at `:19`).
   - Why: the exit table (`exits/exits.go:160`) says exit 23 means "the event or question named does not exist", with the next step "check the id". Here the event exists; its room is gone. That matches exit 22's row exactly (`exits.go:159`: "a room is missing or not trusted", next step "run status; tell a human").
   - **Failure:** an agent acting on exit 23's class re-checks a correct id instead of reporting a missing room.
   - **Fix:** use `CodeUntrusted`, or argue the choice in the plan.
   - The unknown-id refusal (`:58`) has a milder form of the same mismatch: the id may well exist. Its message does name the next step, so that one is a nit.

4. **The tests miss three of the record paths the code branches on.**
   - What is tested: `TestPermalinkLinksEachRecordInItsRoom` covers Ledger, Dropped and Sent; `TestPermalinkIsTheDigestsLink` covers a question root.
   - What is not:
     - the `s.Pending` branch (`permalink.go:76-78`)
     - the folded-human-post branch, `x.Attachment(id)` (`permalink.go:97-99`), which the code comment at `:23-24` promises
     - a record in the reports room (the default branch of `shownRoomID`, `status.go:445-446`)
   - **Failure:** if the Pending lookup is deleted, or Attachment is checked on the wrong id, every test stays green, and a pending item gives `not-found`.
   - **Fix:** add one row per branch.
   - There is also no test that `--team` naming a team other than the message's refuses, rather than linking into that team's room. The code handles it correctly: `storedRoom` reads only the named team's store.

5. **PLAN.md says the verb covers more than it does.**
   - Where: `PLAN.md:95-96`.
   - What it says: the task is ticked as printing the link of "a message this member can see".
   - What is built: the link of a message this member holds a record of. A `teamchat history` row with `for_me: false` is visible but refused with exit 23.
   - **Fix:** reword the ticked task to match what is built, or record the narrowing in the journal.
   - The author's report has the same problem (`subagent-reports/261202-link-verb.md:17`, "exit 4x"; see nit 6).

### Nits

6. **The exit numbers in the test comments are wrong.** `permalink_test.go:76,113,125` say "4x not-found" and `:92` says "7x not-ready". The real exits are 23 (`not-found`) and 20 (`not-ready`), per `exits.go:68,71`. The report repeats "4x" at line 17.
7. **`coordinatesQuestion` re-reads the index by hand instead of reusing `indexView`** (`permalink.go:95-108` against `questionsverbs.go:771-778`). It also walks numbers 1 to `Next()-1` one at a time, rather than asking the index whether the id is a question root.
8. **The coordinator's question lookup can give a misleading refusal.** It goes through `tm.Questions`. If the roster is verified but the questions room is not yet set in the team's state, that returns `msgQRole` ("this member is not the coordinator … posts nothing in questions"; `teamsync/questions_compose.go:57-58`). Then `permalink` of an unknown id names a posting role as the cause. The `roster.Rooms.Questions == ""` guard at `permalink.go:91` covers most of this window, not all.
9. **The trims that make room in the skill lose some meaning.**
   - `skill.txt:8` "brings its messages to and from them" no longer says the teams' messages reach the session.
   - `skill.txt:94` drops "which cannot confirm".
   - The skill is at 8190 of its 8192 bytes, so the next addition has to trim first. The author's report already says so.
10. **`project_room_default`:** `shownRoomID` maps every room other than main and questions to reports, with no refusal by name. That is safe only because the store validates rooms against `storeRooms` (`state/store.go:139`). The rule's guidance is a switch with a default that refuses by name (`GoProjectRules.md:1810-1812`). The analyzer does not flag a switch, so this is not a violation.

### Checked and clean

- **Link form:** `matrixLink` (`digest.go:225-250`) builds `https://matrix.to/#/<room>/<event>?via=<server>`. Every byte outside letters, digits and ``-._~!$&'()*+,;=:@`` is percent-encoded. Literal cases in `digest_test.go:120-131` include `/ ? # %` and a space. The `via` comes from `paths.ServerName(t)`, the same value status and the digest use (`status.go:257,386`, `digest.go:148`).
- **Wrong room or unknown id:** the room comes only from this member's own record, whose room values the store validates. Main's id comes from the seat; a side room's from the verified roster. An unverified roster gives `not-ready` (exit 20); a dropped room or an unknown id gives `not-found`. Another team's id under `--team` is not found. Ids containing `~` (timeouts) are refused at the CLI by `checkEvent`.
- **The tests run the production path:** they go through `w.request(OpPermalink)` into `Serve`. Swapping main and questions turns test 1 red. `qLink` is built from literals, so a broken prefix turns `TestPermalinkIsTheDigestsLink` red.
- **Exit codes and record kind:** the codes used are in the exit table. The `permalink` record kind is in `records.Kinds`, `records_test.go`, the skill, and the coordinator text.
- **Kit and plugin copies:** each kit text and its plugin copy are byte-identical (`cmp`).
- **Coordinator text:** consistent with "build any other link yourself".
- **Public repo:** only test fixtures appear (`ops`, `alpha`, `alpha.test`, `repo.2`). No hosts, users, paths, real room or event ids, or team names.
- **Refusal messages** name their cause and the next step (`project_refusal_reason_text`).

### Mechanical gates

- **`qa-all.bash`, `go test`, `golangci-lint`, `go vet`:** not run, as you instructed (the one heavy Go slot is in use). The author reports them green; I have not verified that.
- **`plan-qa --sweep`:** no findings for 00271.
- **Ansible syntax check:** not applicable; no playbook changed.

Files cited:
- /workspace/src-go/internal/teamchat/member/engine/permalink.go
- /workspace/src-go/internal/teamchat/member/engine/permalink_test.go
- /workspace/src-go/internal/teamchat/member/engine/sender.go
- /workspace/src-go/internal/teamchat/member/exits/exits.go
- /workspace/src-go/internal/teamchat/member/kit/skill.txt
- /workspace/src-go/internal/teamchat/member/kit/coordinator.txt
- /workspace/files/var/local/claude-yolo/image-source-paths
- /workspace/CLAUDE/Plan/00271-teamchat-linked-digest/PLAN.md
- /workspace/CLAUDE/Plan/00271-teamchat-linked-digest/subagent-reports/261202-link-verb.md