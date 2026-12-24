## 22:19 · decision · — — the review is answered in the plan

The QA seat reviewed the draft at ed976688e and asked for six changes before Task 2.1. All six are
in `PLAN.md`: the key is a dedicated release key checked on the host, with its id in the lock; an
`except` list lets `update` step down from a bad release; each tool is probed before the lock is
committed; the pin-floor test is kept and aimed at the range's lower bound; a test holds the lock's
teamchat to the one the ccy release names; the self-update only reads the lock.

R1 and R3 stand as recommended. R2 changed: a scheduled canary tries the newest release, and the
gate on a change uses the last version the canary passed.

One line of the table narrows a check: `src-go`'s teamchat module held inside the range instead of
equal to the pin. That needs the owner's yes by name (Task 2.4).
