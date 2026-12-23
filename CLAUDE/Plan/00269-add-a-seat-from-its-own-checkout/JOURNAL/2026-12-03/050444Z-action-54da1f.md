## 05:04 · action · —

Review of Task 4.1 (subagent-reports/261203-qa-review-task41.md, 261203-task41-correctness-review.md) and its dispositions.

- Correctness 1 (important): S28's words named `ccy-teams seats add <team>` without `--host`, so a host seat not placed would send the person to an add that looks among the podman seats and issues a new one, leaving the host seat enrolled and lost; and "it offers to recover" is false headless. Fixed test first: `TestAddReportsAFailedPlacement` gained a host case (red), and `notPlaced` takes the seat's kind (the issuers carry it as `seatsOf`), naming `--host` for a host seat and "again at a terminal". SPEC-seat-add S28 says the same.
- QA 1 (blocking): Task 4.1 was ticked while decision 4.1-a is open. Task 4.1 is now "built, held open on 4.1-a". The `parkCommand` allowance's reason now names the lines that print the removed seat's real handle.
- QA 2: teamchat-admin's operator text outside the rule's trees (`admin/rotate.go`, `reissue.Command` printed by `health/view` and the engine's status) gives the same pipes. Added to decision 4.1-a and to GoProjectRules' "Not caught".
- QA 3 and correctness 4: the earlier entry's "four Go findings" listed three. Corrected: the sweep's four Go findings were seatadd's pipe and three in `hot` (`v2ParkNoAdmin`, `parkCommand`, the refusal built from them), plus one doc line.
- QA 4: the plan index row said Task 4.1 blocked on Plan 00265; updated.
- Correctness 2 (nit): the builder test's comment claimed "pending once", which the fake store's dedupe cannot show; reworded.
- Correctness 3 (nit): a quoted handle after `--handle` is not matched; no live case, left.
