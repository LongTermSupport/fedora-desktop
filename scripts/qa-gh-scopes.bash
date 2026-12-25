#!/usr/bin/env bash
# qa-gh-scopes.bash — the rules gh-scope-outside-ssot and owner-question-number
# (.semgrep/gh-scopes.yml).
#
# vars/github-required-scopes.yml is the one statement of which scopes a gh token needs, and
# helpers/github_scopes/ is the one implementation of how scopes imply one another. This gate
# finds every other place a GitHub OAuth scope is named. The rule's reasoning, and how to fix a
# finding, are in CLAUDE/QA.md under "gh-scope-outside-ssot".
#
# It also finds a decision cited by the number of a question in a private room, which a reader of
# this public repository cannot open: CLAUDE/QA.md, "owner-question-number".
#
# Each rule is proven against .semgrep/gh-scopes.fixture on every run. qa-changed runs this gate
# whole (check gh-scopes) when the rule, the fixture, this wrapper or the tool change, or when
# any of them is deleted; scripts/qa-routing.tsv has the rows.
#
# The tool is Go (src-go/qa/ghscopes, command src-go/qa/cmd/qa-gh-scopes); semgrep stays the
# engine. lib/go-tool.bash builds it into a private directory under the cache and runs it, so the
# exit code reaches the caller. Specification: CLAUDE/Plan/00192-.../SPEC-qa-gh-scopes.md.
#
# Exit: 0 clean, 1 findings or a rule self-test failure, 2 semgrep missing or broken, or a handed
# file that was not scanned.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-gh-scopes --scripts "$SCRIPT_DIR" "$@"
