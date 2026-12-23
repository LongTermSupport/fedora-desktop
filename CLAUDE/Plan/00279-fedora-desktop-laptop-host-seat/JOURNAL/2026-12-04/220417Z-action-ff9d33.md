## 22:04 · action · —

test_check_runs_the_script_with_check_and_never_yes asserted "-y" absent from the whole stub record, which also names the scratch directory test-lhs-<random>; F44 full QA run 47412399190 failed when the random part began with y (issue #560). The test now looks for the flag in the split args= line. Defended as a class by the semgrep rule test-short-token-absent-from-text (.semgrep/speech-to-text.yml), blocking through qa-speech-to-text-rules; CLAUDE/QA.md has the section.
