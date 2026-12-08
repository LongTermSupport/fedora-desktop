## 17:45 · action · —

Q84 exemption proven both ways, and Task 1.1 / 1.2 done.

Guard, one glob (error_hiding_blocker options.exclude_paths: .semgrep/*.bash), daemon restarted from the main checkout:
- ALLOWED: an Edit adding four lines holding the banned text to .semgrep/bash-conventions.bash went through.
- STILL BLOCKED: a Write of a new bash file outside .semgrep (a plain `umount /mnt 2>/dev/null` line followed by the banned text) was denied by R-ERROR-HIDING.

Rule, measured red then green on the same fixture file:
- Old pattern against the four new enclosed-form fixture lines: semgrep --test failed, "missed lines" for all four ($(... ), a for-loop $(... ), a `; echo` tail, a `|| :` inside $( )), no incorrect lines.
- Widened pattern `\|\|[ \t]*(true|:)[ \t]*($|[);&|#])`: 24/24 pass.

Still to do: Phase 2 and 3 sites (8 live), then CI with the rule blocking.
