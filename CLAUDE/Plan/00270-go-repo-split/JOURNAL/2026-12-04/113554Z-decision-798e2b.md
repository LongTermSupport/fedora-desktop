## 11:35 · decision · Q1 — Q1 decided 2026-12-02: lts-agentic names, go-qa-ci a QA library only

Recorded late, on the restart of 2026-12-04: the Q1 decision of 2026-12-02, which reached
OWNER-QUESTIONS.md (commits 7bf5436d5 and a62667d77) and no journal entry.

The owner, in the team's questions room: "lts-agentic as prefix so its consistently lts
prefixed. use go-qa-ci", then, correcting the coordinator's first reading: "when i said use
go-qa-ci - i mean INSTALL AND USE THE GO-QA-CI library - it is a QA and CI library that is
first party. it is NOT somewhere to put random helpers".

Applied:

- The three repositories were created public and empty: LongTermSupport/lts-agentic-go-kit,
  lts-agentic-teamchat and lts-agentic-ccy. The plan's kit/teamchat/ccy repository
  placeholders now name them; kit, teamchat and ccy stay as INVENTORY.md's group names.
- Every new repository installs and uses go-qa-ci for its QA and CI. The shared leaves get
  their own repository (lts-agentic-go-kit), not go-qa-ci.
- Q3 (shared gates) stays open. Its recommendation, upstream the generic rules and gates into
  go-qa-ci, predates this ruling; the plan now marks every place it would put rules, gates or
  plumbing into go-qa-ci as colliding with Q1 until the owner answers Q3 (PLAN.md Task 1.4,
  INVENTORY.md's qa table, CI.md's dependencies row).
