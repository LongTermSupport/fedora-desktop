#!/usr/bin/env bash
# qa-prompt-git.bash — the host-prompt-git-unhardened rule (.semgrep/prompt-git.yml; Plan 00266
# review 4, issue #445).
#
# A shell prompt runs git in whatever directory the shell is in, so in a checkout a container
# mounts and writes, a plain git there starts the programs that checkout's .git/config names, on
# the host. This gate finds a prompt given a git that is not hardened, in every file git would
# publish. The rule's reasoning, and how to fix a finding, are in CLAUDE/QA.md under
# "host-prompt-git-unhardened".
#
# The rule is proven against .semgrep/prompt-git.fixture on every run. qa-changed runs this gate
# whole (check prompt-git); scripts/qa-routing.tsv has the rows.
#
# The tool is Go (src-go/qa/cmd/qa-prompt-git, the engine of src-go/qa/ghscopes run with its
# PromptGit spec); semgrep stays the engine. lib/go-tool.bash builds it into a private
# directory under the cache and runs it, so the exit code reaches the caller.
#
# Exit: 0 clean, 1 findings or a rule self-test failure, 2 semgrep missing or broken, or a handed
# file that was not scanned.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-prompt-git --scripts "$SCRIPT_DIR" "$@"
