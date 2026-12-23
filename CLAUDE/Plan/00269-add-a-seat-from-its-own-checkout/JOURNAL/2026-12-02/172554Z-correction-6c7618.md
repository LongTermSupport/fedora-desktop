## 17:25 · correction · 17:16

Correction to 171645Z-finding: it said a go/analysis rule cannot tell "a caller branches on
this" from text. That is wrong: a branch on an error's words is a `strings.Contains` /
`HasPrefix` / `==` over `x.Error()` or a carried message, which an analyzer can find (the
qa-reviewer, Phase 1 review). What is true: no caller branched on member add's words before
this change (seatadd only reported them; host/lxc's join branches on `ErrRetired`), so this
path held no instance of that class; the defect fixed here was the missing typed outcome. A
module sweep for the symptom finds one production instance elsewhere,
`internal/reclaim/containers.go` matching podman's "permission denied". The analyzer and that
instance are outside Phase 1's scope as the plan set it; raised with the coordinator for a
decision, not silently dropped.

Review fixes: the decision table's race row now matches S25 (a refusal by any state of the
asked handle, with why a `claimed` handle is not abandoned); a failed document that carries a
bundle is never parsed for its error object; SPEC-n2d CV3's document shape names the `error`
member.
