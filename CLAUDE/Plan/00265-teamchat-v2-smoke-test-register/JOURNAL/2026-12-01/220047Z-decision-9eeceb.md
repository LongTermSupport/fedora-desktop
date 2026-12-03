## 22:00 · decision · — — R8 U5 not built; R43 needs the owner

R8 U5 decided not built: `whoami --json` listing the coordinator procedure's path and sha256 has
no reader (R44 replaced the note's own `whoami` step with `teamchat status`; the hooks-daemon has
no teamchat reader yet), and it would change two versioned contracts (`whoami`'s and
`status.json`'s, which holds no kit path). Reopen when a reader is named.

R43 rechecked and moved to "needs the owner": `8a3b4af01` (3.124.43 on both sides) is still in
`origin/F44..origin/v2-smoke`, and every way to spare it judges fewer merges than today, which is
narrowing a QA gate (CLAUDE.md, Defence Before Fix: the owner's decision). Options (a) keep, (b)
allowlist that one named merge, (c) CI skips back-merges; (b) recommended.
