# shellcheck shell=bash
# _extract-steps.inc.bash — the legs of extract.bash (Plan 00270 Task 2.2), sourced by it after
# its variables are set: SOURCE_REV, SRC_MODULE, KIT_URL, KIT_BRANCH, SPLIT_DIR, CLONE,
# KIT_UNITS, REPORT and STAGE in, SOURCE_SHA and KIT_TREE out. Kept in their own file so the
# legs, run by name through plan_deploy_leg, are seen as used (PlanScriptStandards.md).

resolve_source() {
  local unit src
  SOURCE_SHA="$(git -C "${PLAN_REPO_ROOT}" rev-parse --verify --end-of-options "${SOURCE_REV}^{commit}")"
  for unit in "${KIT_UNITS[@]}"; do
    src="${unit%% *}"
    if ! git -C "${PLAN_REPO_ROOT}" cat-file -e "${SOURCE_SHA}:src-go/${src}"; then
      printf '[FATAL] src-go/%s does not exist at %s: the kit list here is out of date with table.go\n' "${src}" "${SOURCE_SHA}" >&2
      return 1
    fi
  done
  printf 'source commit: %s\n' "${SOURCE_SHA}"
}

prepare_clone() {
  local dirty
  if [[ ! -e "${CLONE}" ]]; then
    mkdir -p "${SPLIT_DIR}"
    git clone --quiet "${KIT_URL}" "${CLONE}"
  else
    dirty="$(git -C "${CLONE}" status --porcelain --untracked-files=all)"
    if [[ -n "${dirty}" ]]; then
      printf '[FATAL] %s exists and is dirty; commit, move or remove it by hand first:\n%s\n' "${CLONE}" "${dirty}" >&2
      return 1
    fi
    git -C "${CLONE}" fetch --quiet origin
  fi
  git -C "${CLONE}" checkout --quiet -B "${KIT_BRANCH}" origin/main
  printf 'clone: %s on %s at %s\n' "${CLONE}" "${KIT_BRANCH}" "$(git -C "${CLONE}" rev-parse HEAD)"
}

build_tree() {
  local index="${PLAN_RUN_DIR}/kit.index" unit src dest
  GIT_INDEX_FILE="${index}" git -C "${PLAN_REPO_ROOT}" read-tree --empty
  for unit in "${KIT_UNITS[@]}"; do
    src="${unit%% *}"
    dest="${unit#* }"
    GIT_INDEX_FILE="${index}" git -C "${PLAN_REPO_ROOT}" read-tree --prefix="${dest}/" "${SOURCE_SHA}:src-go/${src}"
  done
  KIT_TREE="$(GIT_INDEX_FILE="${index}" git -C "${PLAN_REPO_ROOT}" write-tree)"
  mkdir -p "${STAGE}"
  git -C "${PLAN_REPO_ROOT}" archive --format=tar "${KIT_TREE}" | tar -x -f - --directory="${STAGE}"
  printf 'kit tree %s: %s files\n' "${KIT_TREE}" "$(git -C "${PLAN_REPO_ROOT}" ls-tree -r --name-only "${KIT_TREE}" | wc -l)"
}

# check_imports fails on any quoted fedora-desktop package path in a copied Go file that is not
# a kit unit or a package below one.
check_imports() {
  local hits line file path rel unit ok bad=0
  hits="$(grep -rnoE --include='*.go' '"github\.com/LongTermSupport/fedora-desktop[^"]*"' "${STAGE}")" || [[ $? -eq 1 ]]
  while IFS= read -r line; do
    [[ -n "${line}" ]] || continue
    file="${line%%:*}"
    path="${line#*:*:\"}"
    path="${path%\"}"
    rel="${path#"${SRC_MODULE}"/}"
    ok=0
    if [[ "${rel}" != "${path}" ]]; then
      for unit in "${KIT_UNITS[@]}"; do
        unit="${unit%% *}"
        if [[ "${rel}" == "${unit}" || "${rel}" == "${unit}/"* ]]; then
          ok=1
          break
        fi
      done
    fi
    if [[ "${ok}" -eq 0 ]]; then
      printf '[ESCAPE] %s imports %s, which is not in the kit group\n' "${file#"${STAGE}"/}" "${path}" >&2
      bad=1
    fi
  done <<<"${hits}"
  if [[ "${bad}" -ne 0 ]]; then
    printf '[FATAL] the kit group imports outside itself (above); cut the edge in fedora-desktop first (Plan 00270 Task 1.2)\n' >&2
    return 1
  fi
  printf 'imports: every fedora-desktop import stays inside the kit group\n'
}

scan_private_names() {
  env --chdir="${PLAN_REPO_ROOT}" ./scripts/qa-private-names.bash tree "${KIT_TREE}"
}

scan_gitleaks() {
  command -v gitleaks >/dev/null || {
    printf '[FATAL] gitleaks is not installed: on the host run ./playbooks/imports/play-python.yml; in a ccy container, ccy --rebuild\n' >&2
    return 1
  }
  gitleaks dir "${STAGE}" --redact --no-banner --no-color --exit-code 3
}

import_into_clone() {
  local unit dest
  for unit in "${KIT_UNITS[@]}"; do
    dest="${unit#* }"
    if [[ -e "${CLONE}/${dest}" ]]; then
      printf '[FATAL] %s already exists in the kit repository; this script makes the initial import only\n' "${dest}" >&2
      return 1
    fi
  done
  git -C "${PLAN_REPO_ROOT}" archive --format=tar "${KIT_TREE}" | tar -x -f - --directory="${CLONE}"
  git -C "${CLONE}" add --all
  git -C "${CLONE}" commit --quiet --file=- <<EOF
Import the kit packages from fedora-desktop ${SOURCE_SHA}

One clean import with no history (fedora-desktop Plan 00270 Task 2.2, owner decision Q2): the
kit group's packages exactly as they stand at fedora-desktop commit ${SOURCE_SHA}, each
src-go/internal/<pkg> at <pkg>, the test helpers at testkit/<pkg>. The import paths still name
${SRC_MODULE}; the go/ast rewrite follows (this repository's Plan 00001 Task 2.4).
EOF
  printf 'committed %s on %s in %s (not pushed)\n' "$(git -C "${CLONE}" rev-parse HEAD)" "${KIT_BRANCH}" "${CLONE}"
}

write_report() {
  {
    printf '# extract.bash kit\n\n'
    printf -- '- source commit: %s\n' "${SOURCE_SHA}"
    printf -- '- kit tree: %s (%s files)\n' "${KIT_TREE}" "$(git -C "${PLAN_REPO_ROOT}" ls-tree -r --name-only "${KIT_TREE}" | wc -l)"
    printf -- '- clone: %s, branch %s, commit %s (not pushed)\n' "${CLONE}" "${KIT_BRANCH}" "$(git -C "${CLONE}" rev-parse HEAD)"
    printf -- '- imports outside the kit group: none; private-names scan: clean; gitleaks: clean\n'
  } >"${REPORT}"
}
