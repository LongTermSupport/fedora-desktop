# shellcheck shell=bash
# _extract-steps.inc.bash — the legs of extract.bash (Plan 00270 Tasks 2.2 and 4.1), sourced by it
# after its variables are set: GROUP, SOURCE_REV, SRC_MODULE, NEW_MODULE, KIT_MODULE, REPO_URL,
# REPO_NAME, IMPORT_BRANCH, BASE_REF, FREEZE_LIST, CLONE, KIT_UNITS, DORMANT_V1,
# CCY_PUBLIC, CCY_FILE_TREES, CCY_EXCLUDED, CCY_QA_UNITS, CCY_QA_PRESENT, TEAMCHAT_UNITS,
# TEAMCHAT_EXCLUDED, TEAMCHAT_PLUGIN, REPORT, IMPORT_MAP, FREEZE_ROWS_FILE and STAGE in; SOURCE_SHA, UNITS, ALLOW_PREFIX, ALLOW_EXACT, TREE, FILE_COUNT, IMPORTS_CHECKED,
# PN_COVERAGE, GL_COVERAGE and IMPORT_COMMIT out. Kept in their own file so the legs, run by name
# through plan_deploy_leg, are seen as used (PlanScriptStandards.md). Every leg runs under
# `set -e` (plan_deploy_leg), so any failing command stops the run.
#
# UNITS holds "<path in fedora-desktop> <path in the new repository>" pairs, a tree or a file
# each. A Go unit's source is under src-go/; its import path is SRC_MODULE/<path under src-go>.

unset GIT_DIR GIT_WORK_TREE

# src_git runs git on this checkout, clone_git on the clone (GIT_DIR rather than git -C: the
# secret_file_guard cannot place a -C on a variable, hooks-daemon issue 474).
# In a linked worktree the .git entry is a file naming the git directory, so it is read when it
# is one: the assumed directory made every step fail with no message there.
src_git_dir() {
  local entry="${PLAN_REPO_ROOT}/.git" line
  if [[ -f "${entry}" ]]; then
    read -r line <"${entry}"
    printf '%s\n' "${line#gitdir: }"
  else
    printf '%s\n' "${entry}"
  fi
}
src_git() {
  local dir
  dir="$(src_git_dir)"
  GIT_DIR="${dir}" GIT_WORK_TREE="${PLAN_REPO_ROOT}" git "$@"
}
clone_git() { GIT_DIR="${CLONE}/.git" GIT_WORK_TREE="${CLONE}" git "$@"; }

# table_rows GROUPCONST prints the units table.go at the source commit puts in that group
# (groupKit, groupCcy, groupStaysV1, ...), one per line, sorted.
table_rows() {
  local wanted="$1" table rows
  table="$(src_git show "${SOURCE_SHA}:src-go/qa/rules/table.go")"
  rows="$(grep -oE "\\{unit: \"[^\"]+\", group: ${wanted}\\}" <<<"${table}")" || [[ $? -eq 1 ]]
  rows="${rows//\{unit: \"/}"
  rows="${rows//\", group: ${wanted}\}/}"
  if [[ -n "${rows}" ]]; then
    sort <<<"${rows}"
  fi
}

# other_rows prints every table.go unit outside groupCcy and groupStaysV1.
other_rows() {
  local table rows line
  table="$(src_git show "${SOURCE_SHA}:src-go/qa/rules/table.go")"
  rows="$(grep -oE '\{unit: "[^"]+", group: group[A-Za-z0-9]+\}' <<<"${table}")"
  while IFS= read -r line; do
    case "${line}" in
      *"group: groupCcy}" | *"group: groupStaysV1}") ;;
      *)
        line="${line#\{unit: \"}"
        printf '%s\n' "${line%%\"*}"
        ;;
    esac
  done <<<"${rows}"
}

# teamchat_api prints table.go's teamchatAPI list: the teamchat packages another group may import.
teamchat_api() {
  local table block
  table="$(src_git show "${SOURCE_SHA}:src-go/qa/rules/table.go")"
  block="$(awk '/^var teamchatAPI = /,/^}/' <<<"${table}")"
  # awk, not grep: the list is empty once teamchat's code has left this repository (the
  # extraction of teamchat's tree), and grep's no-match exit status ended the run with no message.
  awk -F'"' '/"internal\/teamchat/ {print $2}' <<<"${block}"
}

# same_list NAME LISTED TABLED fails, showing the difference, when the two sorted lists differ.
same_list() {
  local name="$1" listed="$2" tabled="$3"
  if [[ -z "${tabled}" ]]; then
    printf '[FATAL] src-go/qa/rules/table.go at %s has no %s row\n' "${SOURCE_SHA}" "${name}" >&2
    return 1
  fi
  if [[ "${listed}" != "${tabled}" ]]; then
    printf '[FATAL] the %s list in extract.bash differs from table.go at %s (< extract.bash, > table.go):\n' "${name}" "${SOURCE_SHA}" >&2
    diff <(printf '%s\n' "${listed}") <(printf '%s\n' "${tabled}") >&2 || [[ $? -eq 1 ]]
    return 1
  fi
}

kit_units() {
  local unit listed freeze rows
  listed="$(for unit in "${KIT_UNITS[@]}"; do printf '%s\n' "${unit%% *}"; done | sort)"
  same_list groupKit "${listed}" "$(table_rows groupKit)"
  for unit in "${KIT_UNITS[@]}"; do
    UNITS+=("src-go/${unit%% *} ${unit#* }")
    ALLOW_PREFIX+=("src-go/${unit%% *}")
  done
  # The freeze gate (Task 2.1) must hold the kit's row before the extraction.
  if ! src_git cat-file -e "${SOURCE_SHA}:${FREEZE_LIST}"; then
    printf '[FATAL] %s does not exist at %s: the freeze gate (Plan 00270 Task 2.1) comes first\n' "${FREEZE_LIST}" "${SOURCE_SHA}" >&2
    return 1
  fi
  freeze="$(src_git show "${SOURCE_SHA}:${FREEZE_LIST}")"
  rows="$(grep -vE '^[[:space:]]*(#|$)' <<<"${freeze}")" || [[ $? -eq 1 ]]
  if [[ "${rows}" != *"${REPO_NAME}"* ]]; then
    printf '[FATAL] %s at %s has no row naming %s: add the freeze-gate row (Plan 00270 Task 2.1) first\n' "${FREEZE_LIST}" "${SOURCE_SHA}" "${REPO_NAME}" >&2
    return 1
  fi
}

# ccy_go_unit UNIT adds one ccy Go unit: CCY_PUBLIC at the module root, any other at its path
# under src-go/ (internal/<x>, cmd/<x>; the dormant v1 group at its own internal/<x>). It fails
# when a row of another group lies under the unit.
ccy_go_unit() {
  local unit="$1" dest="$1" pub other others
  others="$(other_rows)"
  while IFS= read -r other; do
    if [[ "${other}" == "${unit}/"* ]]; then
      printf '[FATAL] %s is in another group but lies under the ccy unit %s (table.go at %s)\n' "${other}" "${unit}" "${SOURCE_SHA}" >&2
      return 1
    fi
  done <<<"${others}"
  for pub in "${CCY_PUBLIC[@]}"; do
    if [[ "${unit}" == "${pub}" ]]; then
      dest="${unit#internal/}"
    fi
  done
  UNITS+=("src-go/${unit} ${dest}")
  ALLOW_PREFIX+=("src-go/${unit}")
}

# ccy_units lays ccy out: its Go units (ccy_go_unit), the QA units at qa/<x>, and the file trees
# and docs/ccy*.md at their own paths. ccy may import kit units, the plumbing the ccy qa module
# holds, and teamchat's published API.
ccy_units() {
  local unit listed ccy doc docs api
  listed="$(printf '%s\n' "${DORMANT_V1[@]}" | sort)"
  same_list groupStaysV1 "${listed}" "$(table_rows groupStaysV1)"
  ccy="$(table_rows groupCcy)"
  if [[ -z "${ccy}" ]]; then
    printf '[FATAL] src-go/qa/rules/table.go at %s has no groupCcy row\n' "${SOURCE_SHA}" >&2
    return 1
  fi
  while IFS= read -r unit; do
    ccy_go_unit "${unit}"
  done <<<"${ccy}"
  for unit in "${DORMANT_V1[@]}"; do
    ccy_go_unit "${unit}"
  done
  for unit in "${CCY_QA_UNITS[@]}"; do
    UNITS+=("src-go/${unit} ${unit}")
    ALLOW_PREFIX+=("src-go/${unit}")
  done
  for unit in "${CCY_QA_PRESENT[@]}"; do
    ALLOW_PREFIX+=("src-go/${unit}")
  done
  for unit in "${KIT_UNITS[@]}"; do
    ALLOW_PREFIX+=("src-go/${unit%% *}")
  done
  api="$(teamchat_api)"
  while IFS= read -r unit; do
    if [[ -n "${unit}" ]]; then
      ALLOW_EXACT+=("src-go/${unit}")
    fi
  done <<<"${api}"
  for unit in "${CCY_FILE_TREES[@]}"; do
    UNITS+=("${unit} ${unit}")
  done
  docs="$(src_git ls-tree --name-only "${SOURCE_SHA}:docs")"
  while IFS= read -r doc; do
    if [[ "${doc}" == "ccy"*".md" ]]; then
      UNITS+=("docs/${doc} docs/${doc}")
    fi
  done <<<"${docs}"
}

# teamchat_units lays teamchat out by its Plan 00001 LAYOUT.md: every Go package under
# internal/teamchat (a directory holding a .go file outside testdata) is a unit of its own, at
# the module root for a teamchatAPI package and under internal/ for any other; the commands at
# cmd/, the plugin tree at plugin/, each docs/teamchat-*.md at its own path. TEAMCHAT_EXCLUDED
# stays here. A package's other files go with it (build_tree places each file by its longest
# unit). teamchat may import kit units.
teamchat_units() {
  local listed unit api names line dir dest docs doc ex skip
  local -A public=() seen=()
  listed="$(printf '%s\n' "${TEAMCHAT_UNITS[@]}" | sort)"
  same_list groupTeamchat "${listed}" "$(table_rows groupTeamchat)"
  api="$(teamchat_api)"
  if [[ -z "${api}" ]]; then
    printf '[FATAL] no teamchatAPI list in src-go/qa/rules/table.go at %s\n' "${SOURCE_SHA}" >&2
    return 1
  fi
  while IFS= read -r line; do
    public["${line}"]=1
  done <<<"${api}"
  names="$(src_git ls-tree -r --name-only "${SOURCE_SHA}" -- src-go/internal/teamchat/)"
  while IFS= read -r line; do
    [[ "${line}" == *.go && "/${line}/" != */testdata/* ]] || continue
    dir="$(dirname "${line#src-go/}")"
    [[ -z "${seen[${dir}]+x}" ]] || continue
    seen["${dir}"]=1
    skip=0
    for ex in "${TEAMCHAT_EXCLUDED[@]}"; do
      if [[ "${dir}" == "${ex}" || "${dir}" == "${ex}/"* ]]; then
        skip=1
      fi
    done
    [[ "${skip}" -eq 0 ]] || continue
    if [[ "${dir}" == "internal/teamchat" ]]; then
      printf '[FATAL] src-go/internal/teamchat holds Go files of its own at %s; LAYOUT.md has no place for a root package\n' "${SOURCE_SHA}" >&2
      return 1
    fi
    dest="internal/${dir#internal/teamchat/}"
    if [[ -n "${public[${dir}]+x}" ]]; then
      dest="${dir#internal/teamchat/}"
    fi
    UNITS+=("src-go/${dir} ${dest}")
    ALLOW_EXACT+=("src-go/${dir}")
  done <<<"${names}"
  for line in "${!public[@]}"; do
    if [[ -z "${seen[${line}]+x}" ]]; then
      printf '[FATAL] teamchatAPI names %s, which is no Go package at %s\n' "${line}" "${SOURCE_SHA}" >&2
      return 1
    fi
  done
  for unit in "${TEAMCHAT_UNITS[@]}"; do
    if [[ "${unit}" == cmd/* ]]; then
      UNITS+=("src-go/${unit} ${unit}")
      ALLOW_PREFIX+=("src-go/${unit}")
    fi
  done
  UNITS+=("${TEAMCHAT_PLUGIN} plugin")
  docs="$(src_git ls-tree --name-only "${SOURCE_SHA}:docs")"
  while IFS= read -r doc; do
    if [[ "${doc}" == "teamchat-"*".md" ]]; then
      UNITS+=("docs/${doc} docs/${doc}")
    fi
  done <<<"${docs}"
  for unit in "${KIT_UNITS[@]}"; do
    ALLOW_PREFIX+=("src-go/${unit%% *}")
  done
}

resolve_source() {
  local unit
  SOURCE_SHA="$(src_git rev-parse --verify --end-of-options "${SOURCE_REV}^{commit}")"
  if ! src_git merge-base --is-ancestor "${SOURCE_SHA}" "${BASE_REF}"; then
    printf '[FATAL] %s is not on %s: the import must name a commit everyone can look up (fetch, or merge it to F44 first)\n' "${SOURCE_SHA}" "${BASE_REF}" >&2
    return 1
  fi
  case "${GROUP}" in
    kit) kit_units ;;
    teamchat) teamchat_units ;;
    ccy) ccy_units ;;
  esac
  for unit in "${UNITS[@]}"; do
    if ! src_git cat-file -e "${SOURCE_SHA}:${unit%% *}"; then
      printf '[FATAL] %s is a %s unit but does not exist at %s\n' "${unit%% *}" "${GROUP}" "${SOURCE_SHA}" >&2
      return 1
    fi
  done
  printf 'source commit: %s (on %s; %s %s units, as table.go names them)\n' "${SOURCE_SHA}" "${BASE_REF}" "${#UNITS[@]}" "${GROUP}"
}

# check_existing_clone refuses a clone folder that is not a git repository of its own (no .git
# of its own), that clones another repository, that is dirty, or that already has the import
# branch (checking it out again would drop an import commit made before).
check_existing_clone() {
  local origin dirty
  if [[ ! -e "${CLONE}/.git" ]]; then
    printf '[FATAL] %s exists but is not a git repository of its own; move or remove it by hand\n' "${CLONE}" >&2
    return 1
  fi
  origin="$(clone_git remote get-url origin)"
  if [[ "${origin}" != "${REPO_URL}" ]]; then
    printf '[FATAL] %s clones %s, not %s\n' "${CLONE}" "${origin}" "${REPO_URL}" >&2
    return 1
  fi
  dirty="$(clone_git status --porcelain --untracked-files=all)"
  if [[ -n "${dirty}" ]]; then
    printf '[FATAL] %s is dirty; commit, move or remove it by hand first:\n%s\n' "${CLONE}" "${dirty}" >&2
    return 1
  fi
  if clone_git rev-parse --verify --quiet "refs/heads/${IMPORT_BRANCH}" >/dev/null; then
    printf '[FATAL] %s already has a local %s (an earlier import?); this script never replaces it. Push or rename it by hand first.\n' "${CLONE}" "${IMPORT_BRANCH}" >&2
    return 1
  fi
}

prepare_clone() {
  local dest=""
  if [[ -e "${CLONE}" ]]; then
    check_existing_clone
    if [[ "${PLAN_CHECK}" -eq 1 ]]; then
      printf 'clone: %s is usable (--check: not fetched, no branch made)\n' "${CLONE}"
      return 0
    fi
    clone_git fetch --quiet origin
  else
    if [[ "${PLAN_CHECK}" -eq 1 ]]; then
      printf 'clone: %s would be cloned from %s (--check: not cloned)\n' "${CLONE}" "${REPO_URL}"
      return 0
    fi
    # plan_git_cache names the same path as CLONE, outside the checkout (extract.bash). It is
    # assigned before git runs: failing inside git's own arguments it would hand git an empty
    # destination, which set -e does not stop.
    if ! dest="$(plan_git_cache "${REPO_NAME}")" || ! git clone --quiet "${REPO_URL}" "${dest}"; then
      return 1
    fi
  fi
  if [[ -n "${BASE_COMMIT}" ]]; then
    clone_git rev-parse --verify --quiet "${BASE_COMMIT}^{commit}" >/dev/null
    clone_git merge-base --is-ancestor "${BASE_COMMIT}" origin/main
    clone_git checkout --quiet -b "${IMPORT_BRANCH}" "${BASE_COMMIT}"
  else
    clone_git checkout --quiet -b "${IMPORT_BRANCH}" origin/main
  fi
  printf 'clone: %s on a new %s at %s\n' "${CLONE}" "${IMPORT_BRANCH}" "$(clone_git rev-parse HEAD)"
}

# build_tree reads each unit into one index at its destination (a tree by read-tree, a file by
# its blob), drops the excluded trees, and unpacks the result into STAGE for the scans.
# teamchat_index fills INDEX from the teamchat trees file by file, each at its longest unit
# (a package's testdata and other files go with it, a nested package to its own place); a file
# under TEAMCHAT_EXCLUDED is left out, any other file no unit holds, a non-file entry, or two
# files landing on one path stop the run. It writes the freeze-gate rows as well.
teamchat_index() {
  local index="$1" placed="${PLAN_RUN_DIR}/teamchat.index-info" listing meta path mode type sha
  local unit src best dest dupes ex skip
  local -a trees=()
  for unit in "${TEAMCHAT_UNITS[@]}"; do
    trees+=("src-go/${unit}")
  done
  trees+=("${TEAMCHAT_PLUGIN}")
  for unit in "${UNITS[@]}"; do
    if [[ "${unit%% *}" == docs/* ]]; then
      trees+=("${unit%% *}")
    fi
  done
  listing="$(src_git ls-tree -r "${SOURCE_SHA}" -- "${trees[@]}")"
  : >"${placed}"
  while IFS=$'\t' read -r meta path; do
    read -r mode type sha <<<"${meta}"
    if [[ "${type}" != blob ]]; then
      printf '[FATAL] %s is a %s, not a file; this script copies files only\n' "${path}" "${type}" >&2
      return 1
    fi
    skip=0
    for ex in "${TEAMCHAT_EXCLUDED[@]}"; do
      if [[ "${path}" == "src-go/${ex}/"* ]]; then
        skip=1
      fi
    done
    [[ "${skip}" -eq 0 ]] || continue
    best=""
    for unit in "${UNITS[@]}"; do
      src="${unit%% *}"
      if [[ ("${path}" == "${src}" || "${path}" == "${src}/"*) && "${#src}" -gt "${#best}" ]]; then
        best="${src}"
        dest="${unit#* }"
      fi
    done
    if [[ -z "${best}" ]]; then
      printf '[FATAL] %s lies in no teamchat unit, so it has no place in the layout (LAYOUT.md)\n' "${path}" >&2
      return 1
    fi
    printf '%s %s\t%s%s\n' "${mode}" "${sha}" "${dest}" "${path#"${best}"}" >>"${placed}"
  done <<<"${listing}"
  dupes="$(cut -f2 "${placed}" | sort | uniq -d)"
  if [[ -n "${dupes}" ]]; then
    printf '[FATAL] two source files land at the same path:\n%s\n' "${dupes}" >&2
    return 1
  fi
  GIT_INDEX_FILE="${index}" src_git update-index --index-info <"${placed}"
  write_freeze_rows "${trees[@]}"
}

# write_freeze_rows TREE... writes the rows src-go/extracted-trees.tsv takes for these trees, to
# land in the fedora-desktop commit that records the import (never ahead of it): a tree holding
# an excluded path is listed by its entries, apart from that path.
write_freeze_rows() {
  local tree child children ex inside
  : >"${FREEZE_ROWS_FILE}"
  for tree in "$@"; do
    inside=0
    for ex in "${TEAMCHAT_EXCLUDED[@]}"; do
      if [[ "src-go/${ex}" == "${tree}/"* ]]; then
        inside=1
      fi
    done
    if [[ "${inside}" -eq 0 ]]; then
      printf '%s\t%s\n' "${tree}" "${NEW_MODULE}" >>"${FREEZE_ROWS_FILE}"
      continue
    fi
    children="$(src_git ls-tree --name-only "${SOURCE_SHA}" -- "${tree}/")"
    while IFS= read -r child; do
      inside=0
      for ex in "${TEAMCHAT_EXCLUDED[@]}"; do
        if [[ "${child}" == "src-go/${ex}" ]]; then
          inside=1
        fi
      done
      if [[ "${inside}" -eq 0 ]]; then
        printf '%s\t%s\n' "${child}" "${NEW_MODULE}" >>"${FREEZE_ROWS_FILE}"
      fi
    done <<<"${children}"
  done
  printf 'freeze-gate rows for the import commit: %s (%s rows)\n' "${FREEZE_ROWS_FILE}" "$(grep -c '' "${FREEZE_ROWS_FILE}")"
}

build_tree() {
  local index="${PLAN_RUN_DIR}/tree.index" unit src dest entry names excluded blob
  GIT_INDEX_FILE="${index}" src_git read-tree --empty
  if [[ "${GROUP}" == "teamchat" ]]; then
    teamchat_index "${index}"
  fi
  for unit in "${UNITS[@]}"; do
    [[ "${GROUP}" != "teamchat" ]] || break
    src="${unit%% *}"
    dest="${unit#* }"
    if [[ "$(src_git cat-file -t "${SOURCE_SHA}:${src}")" == "tree" ]]; then
      GIT_INDEX_FILE="${index}" src_git read-tree --prefix="${dest}/" "${SOURCE_SHA}:${src}"
    else
      entry="$(src_git ls-tree "${SOURCE_SHA}" -- "${src}")"
      blob="$(src_git rev-parse "${SOURCE_SHA}:${src}")"
      GIT_INDEX_FILE="${index}" src_git update-index --add --cacheinfo "${entry%% *},${blob},${dest}"
    fi
  done
  if [[ "${GROUP}" == "ccy" ]]; then
    for excluded in "${CCY_EXCLUDED[@]}"; do
      GIT_INDEX_FILE="${index}" src_git rm --cached -r --quiet -- "${excluded}"
    done
  fi
  TREE="$(GIT_INDEX_FILE="${index}" src_git write-tree)"
  names="$(src_git ls-tree -r --name-only "${TREE}")"
  FILE_COUNT="$(grep -c '' <<<"${names}")"
  mkdir -p "${STAGE}"
  src_git archive --format=tar --output="${PLAN_RUN_DIR}/tree.tar" "${TREE}"
  tar -x -f "${PLAN_RUN_DIR}/tree.tar" -C "${STAGE}"
  printf '%s tree %s: %s files from %s units\n' "${GROUP}" "${TREE}" "${FILE_COUNT}" "${#UNITS[@]}"
}

# import_allowed REPOPATH succeeds when the tree carries that package, or it is one the group may
# import from elsewhere (ALLOW_PREFIX with its subpackages, ALLOW_EXACT alone).
import_allowed() {
  local path="$1" allowed
  for allowed in "${ALLOW_PREFIX[@]}"; do
    if [[ "${path}" == "${allowed}" || "${path}" == "${allowed}/"* ]]; then
      return 0
    fi
  done
  for allowed in "${ALLOW_EXACT[@]}"; do
    if [[ "${path}" == "${allowed}" ]]; then
      return 0
    fi
  done
  return 1
}

# check_imports fails on any quoted fedora-desktop package path in a copied Go file that the
# group neither carries nor may import (import_allowed).
check_imports() {
  local hits line file path rel bad=0
  IMPORTS_CHECKED=0
  hits="$(grep -rnoE --include='*.go' '"github\.com/LongTermSupport/fedora-desktop[^"]*"' "${STAGE}")" || [[ $? -eq 1 ]]
  while IFS= read -r line; do
    [[ -n "${line}" ]] || continue
    IMPORTS_CHECKED=$((IMPORTS_CHECKED + 1))
    file="${line%%:*}"
    path="${line#*:*:\"}"
    path="${path%\"}"
    rel="${path#"${SRC_MODULE}"/}"
    if [[ "${rel}" == "${path}" ]] || ! import_allowed "src-go/${rel}"; then
      printf '[ESCAPE] %s imports %s, which the %s tree does not carry and may not import\n' "${file#"${STAGE}"/}" "${path}" "${GROUP}" >&2
      bad=1
    fi
  done <<<"${hits}"
  if [[ "${bad}" -ne 0 ]]; then
    printf '[FATAL] the %s tree imports outside what it may (above); cut the edge in fedora-desktop first (Plan 00270 Task 1.2)\n' "${GROUP}" >&2
    return 1
  fi
  printf 'imports: %s quoted fedora-desktop import paths checked, every one carried or allowed\n' "${IMPORTS_CHECKED}"
}

# scan_private_names passes only on the tool's own coverage line naming a non-empty term list
# and no finding: a scan that learned no terms says SKIPPED and exits 0, which is not a pass.
scan_private_names() {
  local out="${PLAN_RUN_DIR}/private-names.out" text
  if ! env --chdir="${PLAN_REPO_ROOT}" ./scripts/qa-private-names.bash tree "${TREE}" >"${out}" 2>&1; then
    cat "${out}" >&2
    printf '[FATAL] the private-names scan failed or found a name (above)\n' >&2
    return 1
  fi
  text="$(cat "${out}")"
  printf '%s\n' "${text}"
  PN_COVERAGE="$(grep -E '^private-names: .* scanned against [1-9][0-9]* terms, 0 finding\(s\)$' <<<"${text}")" || [[ $? -eq 1 ]]
  if [[ -z "${PN_COVERAGE}" ]]; then
    printf '[FATAL] the private-names scan checked nothing (no term list here?): run this where the list is built, a ccy container or the host after play-git-hooks-security.yml\n' >&2
    return 1
  fi
}

scan_gitleaks() {
  local out="${PLAN_RUN_DIR}/gitleaks.out" text scanned config
  command -v gitleaks >/dev/null || {
    printf '[FATAL] gitleaks is not installed: on the host run ./playbooks/imports/play-python.yml; in a ccy container, ccy --rebuild\n' >&2
    return 1
  }
  # The new repository's own secret scan (go-qa-ci's secret-scan.sh) refuses a gitleaks
  # configuration, so the tree may carry none and is scanned with the default rules alone: a
  # fake value in a test is written so they do not fire.
  for config in .gitleaks.toml .gitleaksignore; do
    if [[ -e "${STAGE}/${config}" ]]; then
      printf '[FATAL] the %s tree carries %s, which the new repository'"'"'s secret scan refuses\n' "${GROUP}" "${config}" >&2
      return 1
    fi
  done
  if ! env -u GITLEAKS_CONFIG -u GITLEAKS_CONFIG_TOML gitleaks dir "${STAGE}" --redact --no-banner --no-color --exit-code 3 >"${out}" 2>&1; then
    cat "${out}" >&2
    printf '[FATAL] gitleaks failed or found a secret in the %s tree (above)\n' "${GROUP}" >&2
    return 1
  fi
  text="$(cat "${out}")"
  printf '%s\n' "${text}"
  scanned="$(grep -oE 'scanned ~[0-9]+ bytes[^)]*\)' <<<"${text}")" || [[ $? -eq 1 ]]
  if [[ -z "${scanned}" || "${text}" != *"no leaks found"* ]]; then
    printf '[FATAL] gitleaks exited 0 without saying what it scanned and that it found nothing\n' >&2
    return 1
  fi
  GL_COVERAGE="${scanned} over the ${FILE_COUNT} files of the ${GROUP} tree, no leaks found"
}

import_into_clone() {
  local unit dest raw
  if [[ "${PLAN_CHECK}" -eq 1 ]]; then
    IMPORT_COMMIT="none (--check: nothing committed)"
    printf 'import: skipped (--check)\n'
    return 0
  fi
  for unit in "${UNITS[@]}"; do
    dest="${unit#* }"
    if [[ -n "${BASE_COMMIT}" ]]; then
      if [[ -e "${CLONE}/${dest}" ]]; then
        clone_git rm -r --quiet -- "${dest}"
      fi
    elif [[ -e "${CLONE}/${dest}" ]]; then
      printf '[FATAL] %s already exists in %s; without --base this script makes the initial import only\n' "${dest}" "${REPO_NAME}" >&2
      return 1
    fi
  done
  tar -x -f "${PLAN_RUN_DIR}/tree.tar" -C "${CLONE}"
  clone_git add --all
  clone_git commit --quiet --gpg-sign --file=- <<EOF
Import the ${GROUP} code from fedora-desktop ${SOURCE_SHA}

One clean import with no history (fedora-desktop Plan 00270, owner decision Q2): the ${GROUP}
group exactly as it stands at fedora-desktop commit ${SOURCE_SHA}, laid out as that plan's
extract.bash lays it (${#UNITS[@]} units, ${FILE_COUNT} files). The import paths still name
${SRC_MODULE}; the go/ast rewrite (go-import-rewrite) follows in its own commit.
EOF
  raw="$(clone_git cat-file commit HEAD)"
  if [[ "${raw}" != *$'\ngpgsig '* ]]; then
    printf '[FATAL] the import commit in %s carries no signature\n' "${CLONE}" >&2
    return 1
  fi
  IMPORT_COMMIT="$(clone_git rev-parse HEAD)"
  printf 'committed %s (signed) on %s in %s (not pushed)\n' "${IMPORT_COMMIT}" "${IMPORT_BRANCH}" "${CLONE}"
}

# write_import_map writes OLD=NEW for each Go unit the tree carries (into NEW_MODULE) and, for
# ccy, each kit unit (into KIT_MODULE) and the qa plumbing the ccy qa module holds. teamchat's
# packages are mapped once its layout is released (Task 3.1), so the report names them instead.
write_import_map() {
  local unit src dest
  : >"${IMPORT_MAP}"
  for unit in "${UNITS[@]}"; do
    src="${unit%% *}"
    dest="${unit#* }"
    if [[ "${src}" == src-go/* ]]; then
      printf '%s/%s=%s/%s\n' "${SRC_MODULE}" "${src#src-go/}" "${NEW_MODULE}" "${dest}" >>"${IMPORT_MAP}"
    fi
  done
  if [[ "${GROUP}" != "kit" ]]; then
    for unit in "${KIT_UNITS[@]}"; do
      printf '%s/%s=%s/%s\n' "${SRC_MODULE}" "${unit%% *}" "${KIT_MODULE}" "${unit#* }" >>"${IMPORT_MAP}"
    done
  fi
  if [[ "${GROUP}" == "ccy" ]]; then
    for unit in "${CCY_QA_PRESENT[@]}"; do
      printf '%s/%s=%s/%s\n' "${SRC_MODULE}" "${unit}" "${NEW_MODULE}" "${unit}" >>"${IMPORT_MAP}"
    done
  fi
}

write_report() {
  local title="extract.bash ${GROUP}"
  write_import_map
  if [[ "${PLAN_CHECK}" -eq 1 ]]; then
    title="${title} --check (dry run: nothing cloned or committed)"
  fi
  {
    printf '# %s\n\n' "${title}"
    printf -- '- source commit: %s (on %s)\n' "${SOURCE_SHA}" "${BASE_REF}"
    printf -- '- units: %s, from the table.go rows of the %s group at the source commit\n' "${#UNITS[@]}" "${GROUP}"
    if [[ "${GROUP}" == "ccy" ]]; then
      printf -- '- dormant v1 group carried (D5): %s\n' "${DORMANT_V1[*]}"
      printf -- '- left out: %s\n' "${CCY_EXCLUDED[*]}"
      printf -- '- not mapped yet: the %s teamchat API packages, mapped once teamchat v0.1.0 fixes their layout\n' "${#ALLOW_EXACT[@]}"
    fi
    if [[ "${GROUP}" == "teamchat" ]]; then
      printf -- '- left out: %s\n' "${TEAMCHAT_EXCLUDED[*]}"
      printf -- '- dormant v1 carried as it is (the owner, PLAN.md Q4 note): internal/teamchat/migrate/v1, internal/teamchat/v1names\n'
      printf -- '- freeze-gate rows to land with the import: %s (%s rows)\n' "${FREEZE_ROWS_FILE}" "$(grep -c '' "${FREEZE_ROWS_FILE}")"
    fi
    printf -- '- tree: %s (%s files)\n' "${TREE}" "${FILE_COUNT}"
    printf -- '- imports: %s quoted fedora-desktop import paths checked, none outside what the tree carries or may import\n' "${IMPORTS_CHECKED}"
    printf -- '- private-names: %s\n' "${PN_COVERAGE#private-names: }"
    printf -- '- gitleaks: %s\n' "${GL_COVERAGE}"
    printf -- '- clone: %s, branch %s, import commit %s (not pushed)\n' "${CLONE}" "${IMPORT_BRANCH}" "${IMPORT_COMMIT}"
    printf -- '- import map: %s (%s rows)\n' "${IMPORT_MAP}" "$(grep -c '' "${IMPORT_MAP}")"
  } >"${REPORT}"
  cat "${REPORT}"
}
