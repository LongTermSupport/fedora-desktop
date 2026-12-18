## 00:07 · action · —

# Tasks 5.1 (link half) and 5.3: green

Green: `teamsync.Team.SendStates` (own send by id from main, or each own send in main's last page; receipts to self from the reports room's last page, latest per (send, sender) by `at`; awaiting for a sender seen with a kit, else unconfirmable) and `engine.sendState` (`status.sent` in `Serve`: one team by id, every held team or `--team` for `--all-open`).

Task 5.3 red then green: `TestKitsSeenAreRemembered` (teamsync) and `TestStatusShowsEachMembersKit` (engine) failed to build (`Notices().Kits` and `records.Member.Kit` undefined); then `team.Notices.Kits`, `teamsync/kits.go` (`noteKit` after each judge of a sync and of the reports faults), the member record's `kit` (own kit for self). The kit package's `TestTheSkillNamesWhatTheBinaryHas` was red on the skill missing `dropped` and `send-state`; the skill now names both verbs, and fits its 8192-byte cap after three passages were tightened.
