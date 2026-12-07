#!/usr/bin/env bash
# Plan 00270 — extract.bash (Task 2.2): copy one repository group's Go packages, as they stand at
# one named fedora-desktop commit, into a local clone of the repository they move to, as ONE
# initial import commit (no history, owner decision Q2). It never pushes.
#
# Usage: ./CLAUDE/Plan/00270-go-repo-split/extract.bash kit <fedora-desktop-commit>
#
# Runs anywhere this checkout and the network are (the host or a ccy container): it reads git
# objects and a GitHub clone, not machine state, so it calls neither host guard (R2).
#
# IN ORDER, stopping at the first failure (plan_mode deploy):
#   1. resolve the commit, and check every kit unit exists in it;
#   2. clone LongTermSupport/lts-agentic-go-kit into untracked/split/lts-agentic-go-kit/ on a
#      fresh `ci/extract` from origin/main; an existing clone is refused when dirty, else
#      fetched and put on origin/main by `checkout -B`;
#   3. build one git tree of the kit units at the commit, in the kit repository's layout (its
#      Plan 00001 Task 2.3: each package at the module root, the test helpers under
#      testkit/<name>), from git objects only, never this work tree;
#   4. refuse an import of a fedora-desktop package outside the kit group, naming the file;
#   5. the private-names scan (scripts/qa-private-names.bash tree) over that tree, and
#      gitleaks over the same tree unpacked; either finding stops the run before any commit;
#   6. unpack the tree into the clone (refusing a destination path already there) and commit it
#      once, the message naming the source commit.
# Module paths are NOT rewritten here: the go/ast rewrite tool does that (Task 2.3).
set -euo pipefail
scriptDir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
repoRoot="${scriptDir}"
while [[ "${repoRoot}" != "/" ]] && [[ ! -e "${repoRoot}/ansible.cfg" ]]; do
  if [[ -e "${repoRoot}/.git" ]]; then
    printf '[FATAL] no ansible.cfg between %s and the repo root %s\n' "${scriptDir}" "${repoRoot}" >&2
    exit 1
  fi
  repoRoot="$(dirname "${repoRoot}")"
done
[[ -e "${repoRoot}/ansible.cfg" ]] || { printf '[FATAL] no ansible.cfg above %s\n' "${scriptDir}" >&2; exit 1; }
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../_planlib.inc.bash
source "${repoRoot}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${BASH_SOURCE[0]}"

PLAN_USAGE="usage: extract.bash kit <fedora-desktop-commit> [-h|--help]"
plan_mode deploy
plan_parse_common_flags "$@"
if [[ "${#PLAN_REMAINING_ARGS[@]}" -ne 2 ]] || [[ "${PLAN_REMAINING_ARGS[0]}" != "kit" ]]; then
  printf '[FATAL] %s (only the kit group is extracted by this script so far)\n' "${PLAN_USAGE}" >&2
  exit 1
fi
SOURCE_REV="${PLAN_REMAINING_ARGS[1]}"

SRC_MODULE="github.com/LongTermSupport/fedora-desktop/src-go"
KIT_URL="https://github.com/LongTermSupport/lts-agentic-go-kit.git"
KIT_BRANCH="ci/extract"
SPLIT_DIR="${PLAN_REPO_ROOT}/untracked/split"
CLONE="${SPLIT_DIR}/lts-agentic-go-kit"

# The kit group: every groupKit row of repoGroups in src-go/qa/rules/table.go, as
# "<path under src-go> <path in the kit repository>".
KIT_UNITS=(
  "internal/clock clock"
  "internal/duration duration"
  "internal/execx execx"
  "internal/fsx fsx"
  "internal/ghlogin ghlogin"
  "internal/gitx gitx"
  "internal/hostvars hostvars"
  "internal/reexec reexec"
  "internal/shellword shellword"
  "internal/stdinread stdinread"
  "internal/sudo sudo"
  "internal/systemd systemd"
  "internal/term term"
  "internal/ttyecho ttyecho"
  "internal/ui ui"
  "internal/fifotest testkit/fifotest"
  "internal/leakcheck testkit/leakcheck"
  "internal/procend testkit/procend"
  "internal/testchild testkit/testchild"
  "internal/testconn testkit/testconn"
  "internal/unitsandbox testkit/unitsandbox"
)

plan_start_log auto
REPORT="${PLAN_RUN_DIR}/extract-report.md"
STAGE="${PLAN_RUN_DIR}/stage"
SOURCE_SHA=""
KIT_TREE=""

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_extract-steps.inc.bash
source "${PLAN_SCRIPT_DIR}/_extract-steps.inc.bash"

plan_deploy_leg "resolve ${SOURCE_REV} and check the kit units exist in it" resolve_source
plan_deploy_leg "fresh ${KIT_BRANCH} in ${CLONE}" prepare_clone
plan_deploy_leg "build the kit tree from git objects" build_tree
plan_deploy_leg "no import outside the kit group" check_imports
plan_deploy_leg "private-names scan over the kit tree" scan_private_names
plan_deploy_leg "gitleaks over the kit tree" scan_gitleaks
plan_deploy_leg "one import commit in the clone" import_into_clone
plan_deploy_leg "write the report" write_report
plan_finish
