## 10:23 · decision · —

Correction to the decision entry of 10:21Z today, item 2. That entry says Plan 00269's owner-approved `notOurs` list moves with teamchat's help table. It does not: none of its five entries is a teamchat command (`src-go/internal/helpcheck/helpcheck_test.go`). The list splits instead:

- the four ccy entries (cc-claude, ccc, ccy-start-claude, claude-yolo) move with ccy's table to lts-agentic-ccy;
- git-prompt-git is a desktop command that stays, so it stays in fedora-desktop's table;
- teamchat's table takes none.

The rest of that decision stands. Found by a fact check of the entry before commit.
