#!/usr/bin/env bash
# Plan 00270 — extract.bash (Tasks 2.2 and 3.1): copy one repository group's trees, as they stand
# at one named fedora-desktop commit, into a local clone of the repository they move to, as ONE
# initial import commit (no history, owner decision Q2). It never pushes.
#
# Usage: ./CLAUDE/Plan/00270-go-repo-split/extract.bash GROUP COMMIT [--check]
#   GROUP is kit or teamchat; COMMIT is the fedora-desktop commit the trees are taken from.
#
# Runs anywhere this checkout and the network are (the host or a ccy container): it reads git
# objects and a GitHub clone, not machine state, so it calls neither host guard (R2). The
# private-names scan must have a term list to judge against, so a machine without one fails
# at that step rather than passing unchecked.
#
# IN ORDER, stopping at the first failure (plan_mode deploy):
#   1. resolve the commit; refuse one not on origin/F44, a GROUP_UNITS list that differs from the
#      group's rows of src-go/qa/rules/table.go at that commit, and a commit without the freeze
#      gate (src-go/extracted-trees.tsv). The kit also needs its rows there (Task 2.1); the
#      teamchat rows are written to the run folder instead, to land with the import (the table's
#      own rule: a row is added in the commit that extracts its tree, never ahead of it);
#   2. clone the group's repository into the split folder (untracked/split), or reuse a clone
#      there, and make a NEW local import branch from origin/main. A clone folder that is not its
#      own repository, clones another URL, is dirty, or already has the branch is refused;
#   3. build one git tree of the group's files at the commit, in the new repository's layout
#      (place_path in _extract-steps.inc.bash), from git objects only, never this work tree;
#   4. refuse an import of a fedora-desktop package outside the group and the groups it requires;
#   5. teamchat only: refuse a v1 package, a v1 parity test or a v1 name (PLAN.md Q4, Task 4.1);
#   6. the private-names scan (scripts/qa-private-names.bash tree) over that tree, and
#      gitleaks over the same tree unpacked; a finding, or a scan that checked nothing, stops
#      the run before any commit;
#   7. unpack the tree into the clone (refusing a destination path already there) and commit it
#      once, signed, the message naming the source commit;
#   8. write the report: what each check covered and what it found.
# --check is a dry run: steps 1, 3, 4, 5 and 6 run in full, an existing clone is checked but not
# fetched, and nothing is cloned, branched or committed.
# Module paths are NOT rewritten here: the go/ast rewrite tool (go-import-rewrite) does that.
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

PLAN_USAGE="usage: extract.bash GROUP COMMIT [--check] [-h|--help]  (GROUP: kit or teamchat; COMMIT: the fedora-desktop commit; --check: a dry run, nothing cloned or committed; -y is accepted and changes nothing, there is no prompt)"
plan_mode deploy
plan_parse_common_flags "$@"
if [[ "${#PLAN_REMAINING_ARGS[@]}" -ne 2 ]]; then
  printf '[FATAL] %s\n' "${PLAN_USAGE}" >&2
  exit 1
fi
GROUP="${PLAN_REMAINING_ARGS[0]}"
SOURCE_REV="${PLAN_REMAINING_ARGS[1]}"

SRC_MODULE="github.com/LongTermSupport/fedora-desktop/src-go"
BASE_REF="origin/F44"
FREEZE_LIST="src-go/extracted-trees.tsv"
SPLIT_DIR="${PLAN_REPO_ROOT}/untracked/split"

# Each group's units are exactly its rows of repoGroups in src-go/qa/rules/table.go (paths under
# src-go); resolve_source refuses the run when the list here and table.go at the source commit
# differ. IMPORT_GROUPS are the groups whose packages the trees may import (their own, and what
# the new repository requires). EXTRA_TREES are non-Go trees from the repository root; EXCLUDED
# are paths under the trees that stay in fedora-desktop.
case "${GROUP}" in
  kit)
    REPO_NAME="lts-agentic-go-kit"
    TABLE_GROUP="groupKit"
    IMPORT_GROUPS=(groupKit)
    IMPORT_BRANCH="ci/extract"
    FREEZE_ROWS_FIRST=1
    V1_CHECK=0
    GROUP_UNITS=(
      internal/clock internal/duration internal/execx internal/fsx internal/ghlogin internal/gitx
      internal/hostvars internal/reexec internal/shellword internal/stdinread internal/sudo
      internal/systemd internal/term internal/ttyecho internal/ui internal/fifotest
      internal/leakcheck internal/procend internal/testchild internal/testconn internal/unitsandbox
    )
    EXTRA_TREES=()
    EXCLUDED=()
    ;;
  teamchat)
    REPO_NAME="lts-agentic-teamchat"
    TABLE_GROUP="groupTeamchat"
    IMPORT_GROUPS=(groupTeamchat groupKit)
    IMPORT_BRANCH="ci/import"
    FREEZE_ROWS_FIRST=0
    V1_CHECK=1
    GROUP_UNITS=(cmd/teamchat cmd/teamchat-admin cmd/teamchat-loadgen internal/teamchat)
    # The plugin and skills, and the member kit's settings (lts-agentic-teamchat LAYOUT.md). The
    # v2 bus docs join once Plan 00282 Task 4.4 has split them out of the mixed v1/v2 agent-bus
    # docs into teamchat docs under docs/: build_tree takes each docs/teamchat-TOPIC.md there is.
    EXTRA_TREES=("files/opt/claude-yolo/optional/teamchat")
    EXCLUDED=("src-go/internal/teamchat/installplay")
    ;;
  *)
    printf '[FATAL] unknown group %s: %s\n' "${GROUP}" "${PLAN_USAGE}" >&2
    exit 1
    ;;
esac
REPO_URL="https://github.com/LongTermSupport/${REPO_NAME}.git"
CLONE="${SPLIT_DIR}/${REPO_NAME}"

plan_start_log auto
REPORT="${PLAN_RUN_DIR}/extract-report.md"
FREEZE_ROWS_FILE="${PLAN_RUN_DIR}/freeze-rows.tsv"
STAGE="${PLAN_RUN_DIR}/stage"
SOURCE_SHA=""
TREES=()
GROUP_TREE=""
GROUP_FILES=""
IMPORTS_CHECKED=""
V1_COVERAGE="not run (the ${GROUP} group carries no bus code)"
PN_COVERAGE=""
GL_COVERAGE=""
IMPORT_COMMIT=""

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_extract-steps.inc.bash
source "${PLAN_SCRIPT_DIR}/_extract-steps.inc.bash"

plan_deploy_leg "resolve ${SOURCE_REV}: on ${BASE_REF}, ${GROUP} units as table.go, freeze gate" resolve_source
plan_deploy_leg "a new ${IMPORT_BRANCH} in ${CLONE}" prepare_clone
plan_deploy_leg "build the ${GROUP} tree from git objects" build_tree
plan_deploy_leg "no import outside ${IMPORT_GROUPS[*]}" check_imports
plan_deploy_leg "no v1 package, parity test or name" check_v1
plan_deploy_leg "private-names scan over the ${GROUP} tree" scan_private_names
plan_deploy_leg "gitleaks over the ${GROUP} tree" scan_gitleaks
plan_deploy_leg "one import commit in the clone" import_into_clone
plan_deploy_leg "write the report" write_report
plan_finish
