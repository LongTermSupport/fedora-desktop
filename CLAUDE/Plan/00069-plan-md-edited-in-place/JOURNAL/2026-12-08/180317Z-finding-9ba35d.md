## 18:03 · finding · —

Task 2.2/2.3 result: red/green on the real repository, and what could not be reproduced.

D26 reproduced. Plan 00068's PLAN.md at the commit before the D26/D27/D28 fix (Task 6.5 ticked over an open child, line 1229) is flagged by the gate; the fixed version is clean. D27 (a correction applied to one of two siblings) and D28 (a parent still marked in progress whose children are all parked) are NOT reproducible by these two checks: D27 is an inconsistency between sibling icons, and D28 is an in-progress parent over parked children, which the stated-state rule deliberately leaves alone. Encoding them needs a different check (siblings of one parent sharing one state; an in-progress parent with no child still open) and is left as a follow-up decision, so the third success criterion stays open.

Live findings on the real repo after scoping (12 before dropping Cancelled/009 and rewording this plan's own Task 2.2, which named the word it forbids; 7 after, in 6 plans). The remaining findings are in plans other teams own, and each needs its owner's call between ticking the child, re-opening the parent, or marking the child with the blocked icon, so none was edited here:
- 00048 Task 1.0 (child at line 67, a host verification)
- 00089 Task 1.1 (child at line 109, a host rebuild)
- 00109 Task 5.4 (children at lines 233, 237, 241, host checks)
- 00254 Task 3.1 (children at lines 128-137)
- 00266 Task B.4 (children at lines 269, 289, 298) and Task B.8 (child at line 351)
- 022 Task 1.2 (children at lines 154, 166, 168)
The gate is therefore red on the real repository until those owners resolve them; that is the finding, not a defect of the gate.
