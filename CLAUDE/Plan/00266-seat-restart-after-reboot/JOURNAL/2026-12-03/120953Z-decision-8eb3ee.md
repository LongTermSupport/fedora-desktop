## 12:09 · decision · —

Task A.7's residual owner question settled by the seat, at the coordinator's direction (an engineering call, not the owner's).

(a) The hooks daemon under .claude/hooks-daemon/ is not pinned; issue #508. Each hook sources init.sh, execs the relay binary under untracked/bin/ when present, and starts the daemon from a venv under untracked/. Measured on one checkout with a warm cache: the tree outside .git and untracked/ is 9,285 files (126 MB), the venvs 10,908 files (about 227 MB); sha256 over both took 314 ms plus 510 ms, on top of the 1.7 s sub-folder walk, and the approval keeps the content it showed, so its record would grow by about 350 MB per checkout. Git object ids (git ls-files -s, the tree hash) were rejected as unsound: the index is in the same container-writable checkout, so it can name blobs the working files no longer match, and running git there on the host runs that checkout's config (#445's open git half). Deciding fact: the hooks reach the daemon through unix sockets under untracked/ (read from the hook programs, not exercised on a host), which a process in a container mounting the checkout can create and answer, so no pin of file content closes this class.

(b) The pin is judged once, before claude starts: a covered file changed during a session is not caught (claude and both status lines read again), nor a CLAUDE.md in a nested checkout, nor imports above the checkout or through a link; issue #507. A cc --teams restore refusing until approved is the owner's Q11.

No code change; PLAN.md's owner question becomes a known-limits item, docs/ccy.md names both issues.
