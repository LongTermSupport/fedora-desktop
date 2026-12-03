## 20:47 · finding · —

Phase 6's sweep found a real loss: a coordinator's demotion (QS9) took the questions room's
pending items out with a log line and no bounce (DESIGN A row 48). Defence Before Fix: rule
project_pending_loss_unsettled, red on its fixture (3) and on the real tree (questionswrite.go,
the defect; recv.go copies.remove, whose callers bounced first). The demotion test was red
("in the ledger false, owed false"), then the fix: applyQuestions bounces each dropped item
role-changed; copies.remove became copies.drop, which bounces before it removes. The teamsync
half of the sweep is TestEveryDropAndIgnoreSiteAsksForItsBounce. Tasks 6.1-6.3's end-to-end
tests are written in member/wiring and handed to the next seat to run (report 261201-phase6.md).
