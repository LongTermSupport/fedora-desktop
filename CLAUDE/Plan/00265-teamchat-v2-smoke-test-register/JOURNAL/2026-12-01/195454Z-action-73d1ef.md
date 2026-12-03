## 19:54 · action · —

R13 and R16 fixed on v2-smoke, test first, each its own commit. R13 (11d769b85): a restore dry run now says, for a running session, what the next restore would do were it gone; red then green in internal/sessions; no rule (the class cannot be told from a deliberate skip). R16: history gives an unchecked reference `unproven` (proto.TrustUnproven), never `external`; new rule project_trust_class_unproven, red on its fixture and on the real tree (teamsync/verbs.go:398 only), green after the fix; ccy 3.124.148, container 2.84.124. Report: subagent-reports/261201-r13-r16.md.
