#!/usr/bin/bash
# guest-acceptance-desktop-ccy-consistency.bash — the assertion set for the
# desktop-ccy-consistency scenario (Plan 00287), run INSIDE the guest after run.bash has
# provisioned it. Same contract as guest-acceptance-desktop.bash:
#
#   VMTEST-CHECK-PLANNED <n>                declared BEFORE the first check
#   VMTEST-CHECK pass|fail|skip <name> [detail]
#   VMTEST-EVIDENCE <key>=<value>
#   VMTEST-CHECKS-DONE total=N passed=N failed=N skipped=N
#
# What it judges is the installed ccy, with no Claude login and no session: the pieces
# play-claude-yolo.yml lays down must be the one pinned release and agree with each other.
# The Go front is an ELF; the bash launcher, its libs and the checkout record are in place;
# the front reports the pinned release; the Dockerfile's version label is the container
# version the launcher requires; and the image the play built carries that version, the
# Dockerfile's hash and the release's source commit, and starts a trivial command. The
# checkout's own ccy tree is not judged: hosts install ccy from the pinned release.
#
# Inputs (environment, set by the host over SSH):
#   VMTEST_COMMIT       the 40-hex commit the guest was told to provision from
set -uo pipefail

PLANNED=13
readonly PLANNED
REPO="${HOME}/Projects/fedora-desktop"
readonly REPO
CCY_DIR=/var/local/claude-yolo
BUILD_CONTEXT=/opt/claude-yolo
IMAGE=claude-yolo:latest
PIN="${REPO}/files/usr/local/share/ccy/ccy-release.pin"
readonly CCY_DIR BUILD_CONTEXT IMAGE PIN

total=0
passed=0
failed=0
skipped=0

check() {
    local status="${1:?}" name="${2:?}" detail="${3:-}"
    total=$((total + 1))
    case "${status}" in
        pass) passed=$((passed + 1)) ;;
        fail) failed=$((failed + 1)) ;;
        skip) skipped=$((skipped + 1)) ;;
        *)
            echo "ERROR: check status must be pass|fail|skip, got ${status}" >&2
            exit 70
            ;;
    esac
    detail="$(printf '%s' "${detail}" | tr '\n' ' ')"
    if [[ -n "${detail}" ]]; then
        printf 'VMTEST-CHECK %s %s %s\n' "${status}" "${name}" "${detail}"
    else
        printf 'VMTEST-CHECK %s %s\n' "${status}" "${name}"
    fi
}

evidence() {
    printf 'VMTEST-EVIDENCE %s=%s\n' "${1:?}" "$(printf '%s' "${2-}" | tr '\n' ' ')"
}

# equal <name> <what> <got> <want> — pass when both are non-empty and the same string.
equal() {
    local name="${1:?}" what="${2:?}" got="${3-}" want="${4-}"
    if [[ -n "${got}" && "${got}" == "${want}" ]]; then
        check pass "${name}" "${got}"
    else
        check fail "${name}" "${what}: got '${got}', want '${want}'"
    fi
}

# label <image-label> — one label of the installed image, empty when there is none.
label() {
    podman image inspect --format "{{index .Labels \"${1:?}\"}}" "${IMAGE}" 2>&1
}

printf 'VMTEST-CHECK-PLANNED %d\n' "${PLANNED}"

pin_version="$(awk -F': *' '$1 == "ccy_version" {print $2}' "${PIN}")"
pin_commit="$(awk -F': *' '$1 == "ccy_source_commit" {print $2}' "${PIN}")"
evidence pin-version "${pin_version}"
evidence pin-source-commit "${pin_commit}"

# ── the installed pieces ────────────────────────────────────────────────────
front="${CCY_DIR}/claude-yolo"
magic="$(head -c 4 "${front}" | od -An -c | tr -d ' ')"
if [[ -x "${front}" && "${magic}" == '177ELF' ]]; then
    check pass ccy-front-is-elf
else
    check fail ccy-front-is-elf "${front} is not an executable ELF (first bytes: ${magic:-unreadable})"
fi

launcher="${CCY_DIR}/claude-yolo.bash"
launcher_error=""
if launcher_error="$(bash -n "${launcher}" 2>&1)"; then
    check pass ccy-bash-launcher-parses
else
    check fail ccy-bash-launcher-parses "${launcher}: ${launcher_error}"
fi

# The libs the pin names (ccy_libs), every one of them: the play installs exactly that list.
pin_libs="$(awk '/^ccy_libs:/ {in_list = 1; next} in_list && /^[^ ]/ {exit} in_list && $1 == "-" {print $2}' "${PIN}")"
missing=""
lib_count=0
for lib in ${pin_libs}; do
    lib_count=$((lib_count + 1))
    [[ -r "${CCY_DIR}/lib/${lib}" ]] || missing+="${lib} "
done
if [[ "${lib_count}" -gt 0 && -z "${missing}" ]]; then
    check pass ccy-libs-present "${lib_count} libs of the pin"
else
    check fail ccy-libs-present "${lib_count} libs in the pin; missing under ${CCY_DIR}/lib: ${missing:-none listed}"
fi

equal ccy-checkout-record "${CCY_DIR}/checkout" "$(cat "${CCY_DIR}/checkout")" "${REPO}"

# The release front answers --version itself with the tag alone (v0.1.14), as the pin spells it.
version_output="$("${front}" --version 2>&1)"
evidence front-version "${version_output}"
equal ccy-front-reports-pinned-release "claude-yolo --version vs the pin's ccy_version" "${version_output}" "${pin_version}"

help_status=0
help_output="$("${front}" --help 2>&1)" || help_status=$?
if [[ "${help_status}" -eq 0 ]]; then
    check pass ccy-help-runs
else
    check fail ccy-help-runs "claude-yolo --help exited ${help_status}: ${help_output}"
fi

# ── the container version the pieces agree on ───────────────────────────────
required="$(awk -F'"' '/^REQUIRED_CONTAINER_VERSION=/ {print $2; exit}' "${launcher}")"
evidence required-container-version "${required}"
dockerfile_version="$(awk -F'"' '/^LABEL claude-yolo-version=/ {print $2; exit}' "${BUILD_CONTEXT}/Dockerfile")"
equal dockerfile-label-is-required-version "Dockerfile LABEL claude-yolo-version vs the launcher's required version" \
    "${dockerfile_version}" "${required}"

# ── the image the play built ────────────────────────────────────────────────
inspect_output=""
if inspect_output="$(podman image inspect "${IMAGE}" 2>&1)"; then
    check pass image-present "${IMAGE}"
else
    check fail image-present "${IMAGE} is not in the guest's podman storage: ${inspect_output}"
fi

equal image-version-label "image label claude-yolo-version vs the launcher's required version" \
    "$(label claude-yolo-version)" "${required}"
equal image-release-label "image label ccy-version vs the pin's ccy_version" \
    "$(label ccy-version)" "${pin_version}"
equal image-source-commit-label "image label ccy-image-source-commit vs the pinned release's commit" \
    "$(label ccy-image-source-commit)" "${pin_commit}"

dockerfile_hash="$(md5sum "${BUILD_CONTEXT}/Dockerfile" | cut -c1-16)"
equal image-dockerfile-hash-label "image label claude-yolo-dockerfile-hash vs the installed Dockerfile's hash" \
    "$(label claude-yolo-dockerfile-hash)" "${dockerfile_hash}"

run_output=""
if run_output="$(podman run --rm --network=none --entrypoint /bin/true "${IMAGE}" 2>&1)"; then
    check pass image-starts
else
    check fail image-starts "podman run of ${IMAGE} failed: ${run_output}"
fi

printf 'VMTEST-CHECKS-DONE total=%d passed=%d failed=%d skipped=%d\n' "${total}" "${passed}" "${failed}" "${skipped}"
[[ "${failed}" -eq 0 ]]
