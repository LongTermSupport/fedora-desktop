# Fact check 261202: 00270-go-repo-split

Scope: the diff adds text only to OWNER-QUESTIONS.md (Q1 DECIDED). PLAN.md itself is not in the diff.

| #   | Claim                                                           | Verdict           | Evidence                                                                                                     |
| --- | --------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------ |
| 1   | "MIT like this repository" (carried in the changed Q1 item)     | VERIFIED          | /workspace/LICENSE line 1 reads "MIT License"                                                                |
| 2   | Created `LongTermSupport/lts-agentic-ccy` public and empty      | VERIFIED          | `gh repo view`: visibility PUBLIC, isEmpty true, created 2026-12-02                                          |
| 3   | Created `LongTermSupport/lts-agentic-teamchat` public and empty | VERIFIED          | `gh repo view`: PUBLIC, isEmpty true, created 2026-12-02                                                     |
| 4   | Created `LongTermSupport/lts-agentic-go-kit` public and empty   | VERIFIED          | `gh repo view`: PUBLIC, isEmpty true, created 2026-12-02                                                     |
| 5   | Owner quotes dated 2026-12-02 in the team's questions room      | UNVERIFIABLE-HERE | The chat room is not in the repository. A reading of the questions-room log or the owner would settle it.    |
| 6   | "A go-qa-ci seat for the team is requested"                     | UNVERIFIABLE-HERE | No request record found in the plan folder. The seat request would be in the pingbus or the team room.       |
| 7   | go-qa-ci is a first-party QA and CI library (owner's words)     | UNVERIFIABLE-HERE | An owner ruling. The plan's CI.md and INVENTORY.md mention go-qa-ci, but a mention does not prove ownership. |

## REFUTED

None. One inconsistency for the plan: the unchanged recommendation text in the same item still names `lts-go-kit`. The created repository is `lts-agentic-go-kit`. The DECIDED note covers it, but the stale recommendation could mislead a reader.

Totals: 7 claims, 4 verified, 0 refuted, 3 unverifiable.
