## 12:24 · action · —

Review fixes on 5d815bc7b (reports 261203-correctness-review-trust-forms.md and
261203-qa-review-trust-forms.md in subagent-reports/).

1. Correctness review, important: the host's empty credential helper (the reset gh auth
   setup-git writes before its helper) was named again under each entry's URL, so an org/name\*
   entry, scoped to the whole org/, emptied the gated helpers of every earlier entry in that
   organisation. Now scopedHelpers applies the host's resets itself and never names one again.
   Real-git G10 (org/\* with org/name\* in either order, and two name prefixes beside an exact
   entry) was red before, green after. Defence Before Fix: the class is "a reset named under a
   broader URL than the host wrote it"; it lives in one function, and G10 holds it; no detector
   can say it more generally.
2. qa-reviewer: the play now writes its derived entries as owner/\* (one form). gitx still reads
   org/ as org/\*, so a list written by an older run keeps its logins until the play runs again.
3. qa-reviewer, for the owner (recorded in PLAN.md, not decided): the other host fetches
   (FetchUpstream for run.bash's checkout gate, FetchAll for the watch list) still give a
   trusted https remote the host's logins behind the read-then-refuse check, so the Q14 race
   applies there too; the answer named the prompt's fetch.
