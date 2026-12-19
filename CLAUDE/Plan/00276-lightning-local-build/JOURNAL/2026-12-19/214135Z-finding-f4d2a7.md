## 21:41 · finding · #703 — deploy.bash --check pinned at the entry point

A review of the #703 fix found every new test reached `llb_check_legs` through the harness and none
ran `deploy.bash --check`, so a `deploy.bash` whose `--check` path went back to the old loop of
read-only probes would have passed them all. `test_build_cycle.py` now runs `deploy.bash --check`
itself in the fake layout (the library copy there gains the harness's overrides): a ref missing the
upstream floor is refused with the real run's words and a non-zero exit, and a good ref runs every
gate. With the old probe loop put back in a working copy both tests failed (exit 0, "all legs OK"
on the refused ref); on the real code they pass. The memory and disk reads stay stubbed: unstubbed,
they read host_vars through ansible and this machine's memory and disk, which is the real host.
