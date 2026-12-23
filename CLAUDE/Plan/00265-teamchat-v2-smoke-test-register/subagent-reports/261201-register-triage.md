# Plan 00265: register triage, 1 Dec

A read-and-record pass over every REGISTER.md entry that was open or not proven fixed. It checks
each against the code and plans at `v2-smoke` (5118bca18) and F44 (49d119aa5). Nothing was built
or run. The issue states come from `gh issue list`. Each verdict is one of:

- **(a) built elsewhere:** the work shipped under another row or plan. The State now says where,
  and that the live proof is still owed.
- **(b) still open:** the next step and its size.
- **(c) needs the owner:** with the reason.

Rows that were already "fixed, live proof owed" did not move. They are listed at the end of
PLAN.md's "Open work, by size".

## (a) Built elsewhere: 6 rows

| Row | Where                                                                                                                                                                                                                                                                                                                   | Commit                                                      |
| --- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------- |
| R8  | The `teamchat:coordinator` skill (R44), named by the coordinator frame line `member/hooktext/hooktext.go:36`. Section 4 is the style (`member/kit/coordinator.txt:84-98`) and section 6 the lifecycle (`:142-161`). `close` retitles the first post (`questionsverbs.go:508-530`). Status digests come from Plan 00271. | R44 b58317073 (F44); ddbc96b63 (F44 7d4e7f16d)              |
| R19 | The human settle: 3 s, capped at 10 s (`member/engine/coalesce.go:18-27`, `:56-77`), Plan 00267 Task 7.5                                                                                                                                                                                                                | 8e0e0fea0 (also on F44)                                     |
| R21 | `help status` defines each count (`member/cli/statusnotes.go:9-19`) and `teamchat dropped` lists drops (Plan 00267 Tasks 5.2 and 5.3)                                                                                                                                                                                   | 7bb8a7051                                                   |
| R35 | Lightning's rail preset (`src-go/internal/lightning/lightning.go:473-476`), with R20                                                                                                                                                                                                                                    | 41b22d4be                                                   |
| R40 | The push gate refuses a `ci/` branch not started at a line's tip (`src-go/qa/pushgate/cibranch.go`). This predates the row, but did not run here because there were no hooks (R84).                                                                                                                                     | 2124977f1                                                   |
| R70 | Plan 00267's drop ledger, bounces, receipts, `status '<id>'`, and receipts riding in the next delivery                                                                                                                                                                                                                  | 9b1012812, 54d9f0bde, 7bb8a7051, 0e672173e; proof 8eed2f83b |

Still owed for these: live proof. R8 also keeps R44's U5 and U6 (small) and U2 (the owner's
word on a path). R19 keeps #424's typing-aware hold.

## (b) Still open: 26 rows

The next step for each row is in its State line. PLAN.md orders them by size:

- **Small:** R33, R88, R83, R32, R28, R14 (residue), R27, R24, R8 (residue), R43.
- **Medium:** R84 with R52, R75, R90 residue (#444), R89 residue, R25, R81, R85, R86, R26 with
  R53, R29.
- **Large or owned by another plan:**
  - R87.
  - R91: Plan 00269 Task 2.6.
  - R56: Plans 00268 and 00276.
  - R73: Plan 00146.
  - R30 and R74: Plan 00270.

The 26 rows are R14, R24, R25, R26, R27, R28, R29, R30, R32, R33, R43, R52, R53, R56, R73, R74,
R75, R81, R83, R84, R85, R86, R87, R88, R89 and R91.

What the code showed for each:

- **R24:** the sender's forge check still refuses a commit the forge has not indexed with
  `msgProvenance` (`member/engine/send.go:558-566`). Plan 00267's forge hold (Task 3.2a) helps
  only the receiver.
- **R27:** the single message `msgServerRefused` is unchanged (`send.go:54`).
- **R28:** an edit is listed as its own unattached entry (`proto/questions_fold.go:342-346`),
  and `plainReply` (`:318-325`) removes only the original's entry.
- **R32:** with stdin at a terminal, `close` reads no note (`member/client/questions.go:79-88`,
  in place since ce05b2df1). A silent pipe still waits 60 s and then fails with 64.
- **R33:** the coordinator skill says markdown is rendered (`coordinator.txt:86`). The skeleton
  does not say so (`questions.go:34-41`).
- **R83:** the notice text is unchanged (`internal/stdinread/stdinread.go:241-246`).
- **R88:** `secondWarning` calls `signalProjects`, and through it `checkProjects`
  (`sessions/reboot.go:187`, `routes.go:290`).
- **R84:** nothing in `src-go/qa`, `scripts/` or the project's handlers checks
  `core.hooksPath`. The cause (the play's `repo_path`) is fixed.
- **R81:** `history` takes only `--room` and `--limit` (`member/cli/verbs.go:280-282`).
- **R75:** R92 now drops dead teams. `seats forget` does not exist.
- **R26:** #426 is still open, and no commit since references it.

## (c) Needs the owner: 4 rows

- **R38 and R66:** the fix is to add the rule fixtures to `lint_on_edit`'s `exclude_paths`
  (`.claude/hooks-daemon.yaml:226`). That narrows a guard, which is the owner's call under
  Defence Before Fix.
- **R79:** two owner steps remain. The owner runs meta-deploy, whose script asks for names at
  the terminal, and decides the redaction route for the append-only journal hits.
- **R22:** the estate's re-pin (L5) depends on which keys the datacentre trusts (R31, the
  owner's A10).

## Not moved

- **R9:** decided, no change.
- **R31:** resolved for home.
- **R36:** waits on the hooks seat's guard paths. The owner's answer is in.
- The rows that are fixed with live proof owed are unchanged.
- PLAN.md's task lines 2.2, 3.2 and 3.3 are now 🔄. Task 2.3 names its live check.
