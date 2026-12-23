## 20:03 · decision · —

Third qa-reviewer pass on the trusted-remotes change (#471): PASS WITH NITS, no blockers.

1. Cookie jar closed (http.cookieFile empty, http.saveCookies false; URL-scoped forms refused),
   rather than left as an owner decision: it is the same class as the pinned http keys, and
   pinning costs nothing a host relies on (the host's own values still stand).
2. Inherited GIT_CONFIG_PARAMETERS is unset: measured, git reads it after GIT_CONFIG_COUNT, so
   it outranked every hardening pair. GIT_CONFIG_GLOBAL and GIT_CONFIG_SYSTEM are kept: they
   name the host's own files, trusted by design, and the real-git tests isolate through them.
3. An absent trusted list stays quiet in the gate but is named, with the play, in a failed
   fetch's error.

Defence Before Fix: like the review-5 fixes, these are omissions from an override list; no
detector can express "a key that should be outranked is missing", so the class is held by the
real-git tests (H1, H5) and the unit tests (H3, T5).

qa-changed's failing test-ccy-env-local-dist and test-ccy-teams-command fail the same way at
39cc960aa, the commit this branch was built on (one env-local case, the same ccy-teams cases),
so they are not this branch's; not fixed here.
