## 14:40 · action · —

Issue #562 (DBF). Class: a menu offering an action its executor refuses. The triage's "may be"
list and the planner's `check` kept separate rules, so they drifted. Detector:
TestTriageOffersExactlyWhatThePlannerAccepts runs `plan` on every action for every item of a
store holding each state, and holds the offered set equal to the accepted set. RED on the old
code with 14 mismatches: the issue's own (items owned outside both ranges offered remove and
reown), and two more of the same class: images and volumes a stopped container uses offered
remove, and HELD items offered remove and reown. Fix: one predicate, `refusal`, used by `check`
and by the triage's `offer`, which narrows each menu; an item left with leave alone is proposed
LEAVE with the reason. GREEN. The planner's remove of such items is not built: rootless podman
cannot remove a layer it cannot map, and re-owning owners outside the old range is a separate,
deliberate step.
