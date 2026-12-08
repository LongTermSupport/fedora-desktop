## 19:42 · finding · — — Task 1.4 left a test of the removed image Python gate

Task 1.4 (4a03b3926, the ccy image drops the v1 kit) removed the Dockerfile's
`/usr/bin/python3 >= (3, 11)` build gate along with the pingbus zipapp it guarded, but left
`tests.helpers.pingbus.test_bundle` asserting that gate exists. Diff-mode QA on the ci/ branch
did not run that test (a Dockerfile change routes to no Python test that reads it), so the
full helper suite on F44 has failed on it since the merge 2a3bc97a3.

The test is removed, not rewritten: the image ships no pingbus, so there is no interpreter
minimum left for the image to hold. The bundle's own tests stay until Phase 4 removes
helpers/pingbus. The Dockerfile's refusal of a context still holding optional/agent-bus/ is
the image's v1 guard now.
