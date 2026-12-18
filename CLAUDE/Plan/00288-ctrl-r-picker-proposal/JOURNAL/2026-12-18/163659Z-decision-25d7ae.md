## 16:36 · decision · — — F44 push refused: stacked ci/ merge; re-land as one merge after the power-on

Landing not done; goal cleared for the wind-down. CI run 50335992518 on 14b2fd077 was
green in every full part, but the push to F44 was refused by qa-push-gate
(protected-move-not-merge-commit): 14b2fd077 was a merge stacked on the first ci/ merge
1ec304612, so its first parent is not F44's tip 1385c8dcf. Stacking to avoid a force
push was the wrong shape; the gate is right.

Next (after the home server is back, a new unit): a new ci/ branch at F44's tip, one
signed merge of plan-288-ctrl-r-picker (now aa8b04468, which carries the table rows
7bc3e672c), CI, then push that merge to F44. The old ci/plan-288-ctrl-r-picker (1ec304612,
14b2fd077) is not landed and goes through the daemon's delete route once the new merge
lands. The coordinator's wind-down (home server power-off) rules out starting that run now.
