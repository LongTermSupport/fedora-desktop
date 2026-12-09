# Fact check: Task 2.4 and Task 4.1 status notes (uncommitted PLAN.md diff)

## REFUTED

None.

## Qualified (wording, not refuted)

1. The plan cites "journal entry `c780175fdb54`". That string is the commit id of the branch tip, not
   an entry name. The entry is `JOURNAL/2026-12-09/182610Z-finding-07f19a.md`, added by that commit.
   Plan change: cite the entry by its file name, as the kit and teamchat claim in the same bullet does.
2. The pin file and its git history show only v0.1.20. They do not show v0.1.19, so the "v0.1.19 then
   v0.1.20" ordering is not settled by this tree's pin history (see claim 5).
3. The Done note puts `8442a25` after "v0.1.19 and then v0.1.20", so it can read as belonging to either
   release. It is v0.1.20's commit (claim 4). Plan change: "released as v0.1.19 and then as v0.1.20
   (`8442a25`)".
4. The journal entry reports one wording fault in the ccy `HANDOVER.md` derivation sentence. The fault
   changes no row and was sent to the owning seat. The plan says "exact" and omits the fault, so the
   claim holds for the table but not for the document's prose.

## Claims

| #   | Claim                                                                                                       | Verdict                                     | Evidence                                                                                                                                                                                                                                                                                                                                                                                                                         |
| --- | ----------------------------------------------------------------------------------------------------------- | ------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | The ccy `HANDOVER.md` is verified, 2265 rows exact, against `lts-agentic-ccy` at `1fe7834`                  | VERIFIED                                    | `git fetch origin ci/270-task41-handover-check` succeeded. The entry `182610Z-finding-07f19a.md` on `origin/ci/270-task41-handover-check` says: "HANDOVER.md (Plan 00001 Task 2.3, main 1fe7834) is exact. Its table has 2265 rows", each row checked against git. It also says the checker was proven able to fail.                                                                                                             |
| 2   | The evidence is in a journal entry on branch `ci/270-task41-handover-check` and it is "not yet merged here" | VERIFIED                                    | `git ls-remote origin` shows `refs/heads/ci/270-task41-handover-check` at `c780175fdb54f7a1a577baa117a9196a5266ec23`. `git show --stat` of that commit adds only the one journal file. `git grep c780175fdb54` finds no copy in this tree except the PLAN.md text, so it is unmerged here. See qualification 1.                                                                                                                  |
| 3   | The Task 2.4 note about the ccy handover "following its import (Task 4.1)" is now met                       | VERIFIED                                    | The journal entry's last paragraph says so in nearly the same words: "Task 2.4's note that the ccy repository's handover follows its import (Task 4.1) is now met."                                                                                                                                                                                                                                                              |
| 4   | The re-import is released as ccy v0.1.20, commit `8442a25`                                                  | VERIFIED                                    | `files/usr/local/share/ccy/ccy-release.pin` has `ccy_version: v0.1.20` and `ccy_source_commit: 8442a257246aae62a3d0287a86a46676be27396d`. Its release-tag link also ends `.../tag/v0.1.20`. `git cat-file -t 8442a25` finds no object here, as expected, because the commit lives in the ccy repository.                                                                                                                         |
| 5   | The re-import was also released as ccy v0.1.19, before v0.1.20                                              | VERIFIED via the earlier report, with a gap | The earlier report `subagent-reports/261209-fact-check-pin-0119.md` verified in the ccy clone that `v0.1.19` resolves to `395c56a3fd49...`. In this tree `git log -S'v0.1.19' -- files/usr/local/share/ccy/ccy-release.pin` finds nothing: the pin never held v0.1.19 in a commit. Only `57b524cfc` introduces v0.1.20. The order (0.1.19 then 0.1.20) follows the version numbers. I did not re-read the ccy repository's tags. |
| 6   | Task 4.1's Done note now says the ccy `HANDOVER.md` is verified (Task 2.4)                                  | VERIFIED                                    | The Task 2.4 line in the diff states the verification (claims 1 to 3), and the Task 4.1 Done note points to it.                                                                                                                                                                                                                                                                                                                  |

## Counts

6 claims: 5 verified, 0 refuted, 1 verified with a gap (the v0.1.19 ordering rests on the earlier report, not on this tree's pin history).

## Not changed by the diff, but seen

The unchanged text says the re-import is `96ab8a7`. The journal calls the re-import commit "raw commit 491f1cb". The plan may mean a merge or landed commit. Neither id is checkable in this tree, so this is UNVERIFIABLE-HERE. Compare the ids in the ccy clone.
