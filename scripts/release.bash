#!/usr/bin/env bash
# Make a release: a signed tag <fedora-major>.<minor>.<patch> on a release branch F<major>
# (Plan 00153). The major comes from the branch name (F44 gives 44); the owner chooses minor
# or patch. Agents never run this: a release is the owner's call.
#
# Two steps, because the release branch is protected (changes reach it only by pull request):
#
#   release.bash prepare first|minor|patch [--yes] [--dry-run]
#       On a clean F<major> that matches its remote and whose CI passed, writes the changelog
#       entry (the commit subjects since the last tag, for the owner to edit), commits it
#       signed on branch release-<version>, pushes the branch and opens a pull request.
#       `first` is the major's first release (<major>.0.0) and is refused once any exists.
#
#   release.bash tag <version> [--yes] [--dry-run]
#       After that pull request is merged (with a merge commit) and F<major> is pulled: signs
#       the annotated tag on the signed `Release <version>` commit, not on GitHub's merge
#       commit (the self-update trusts only owner-signed commits), pushes it and creates the
#       GitHub Release from the changelog entry. Refused if the release commit is unsigned or
#       its CI did not pass. If the Release step fails after the tag is pushed, run it again:
#       it finishes the Release.
#
# Signatures are checked against the owner's own signing key (git's user.signingkey, with
# user.email as the principal), so no allowed-signers file has to exist on this machine.
#
# Rules and the self-update that consumes the tags:
# CLAUDE/Plan/00153-release-tags-fedora-major-semver/
#
# EXIT CODES: 0 done; 1 refused (the message says why); 64 usage error.
set -euo pipefail

# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/probe.bash
source "$(dirname "${BASH_SOURCE[0]}")/lib/probe.bash"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/checked-top.bash
source "$(dirname "${BASH_SOURCE[0]}")/lib/checked-top.bash"

usage() {
    cat >&2 <<'USAGE'
usage: scripts/release.bash prepare first|minor|patch [--yes] [--dry-run]
       scripts/release.bash tag <major>.<minor>.<patch> [--yes] [--dry-run]
       scripts/release.bash -h|--help
USAGE
}

refuse() {
    printf '[REFUSED] %s\n' "$*" >&2
    exit 1
}

die_usage() {
    printf '[USAGE] %s\n' "$*" >&2
    usage
    exit 64
}

assume_yes=0 dry_run=0 positional=()
for arg in "$@"; do
    case "${arg}" in
        -h | --help)
            usage
            exit 0
            ;;
        --yes) assume_yes=1 ;;
        --dry-run) dry_run=1 ;;
        -*) die_usage "unknown option ${arg}" ;;
        *) positional+=("${arg}") ;;
    esac
done

# In a copy inside another checkout git would commit and tag there, so such a copy is refused.
cd "$(dirname "${BASH_SOURCE[0]}")/.."
top="$(checked_top release.bash)" || exit 1

step="${positional[0]:-}"
argument="${positional[1]:-}"
case "${step}" in
    prepare)
        case "${argument}" in
            first | minor | patch) ;;
            *) die_usage "prepare takes first, minor or patch (major follows the Fedora release)" ;;
        esac
        ;;
    tag)
        [[ "${argument}" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] \
            || die_usage "tag takes a version like 44.1.0"
        ;;
    *) die_usage "the first argument is prepare or tag" ;;
esac

# confirm PROMPT: ask the owner, re-asking on a typo (three tries); --yes answers for them.
confirm() {
    local answer attempt
    [[ "${assume_yes}" -eq 1 ]] && return 0
    [[ -t 0 ]] || refuse "needs a terminal to confirm (or pass --yes)"
    for attempt in 1 2 3; do
        read -r -p "$1 [y/n] " answer || refuse "no answer (end of input)"
        case "${answer}" in
            y | Y | yes) return 0 ;;
            n | N | no) refuse "stopped at the owner's request" ;;
            *) printf 'please answer y or n (try %d of 3)\n' "${attempt}" >&2 ;;
        esac
    done
    refuse "no valid answer"
}

# ci_green SHA: at least one finished run for the commit passed, and none failed or is running.
# The workflow's unfiltered listing is read and the commit matched here: GitHub answers a
# filtered one (gh run list --commit) from an index that can lag by hours (issue #491).
ci_green() {
    local runs
    runs="$(gh run list --workflow qa.yml --limit 300 --json headSha,status,conclusion)"
    python3 - "${runs}" "$1" <<'PY'
import json
import sys

runs = [r for r in json.loads(sys.argv[1]) if r["headSha"] == sys.argv[2]]
if any(r["status"] != "completed" for r in runs):
    sys.exit(1)
if any(r["conclusion"] not in ("success", "cancelled", "skipped") for r in runs):
    sys.exit(1)
sys.exit(0 if any(r["conclusion"] == "success" for r in runs) else 1)
PY
}

signersFile="" entryFile="" releaseBranch="" restoreChangelog=() branch=""

# On any exit: remove the temp files and, if `prepare` stopped before its commit (while
# restoreChangelog holds the command that puts the changelog back), put the tree back as it
# was (the changelog restored, the release branch removed).
cleanup() {
    rm -f -- ${signersFile:+"${signersFile}"} ${entryFile:+"${entryFile}"}
    if ((${#restoreChangelog[@]} > 0)); then
        "${restoreChangelog[@]}"
        git -C "${top}" switch --quiet "${branch}"
        git -C "${top}" branch --quiet -d "${releaseBranch}"
    fi
}
trap cleanup EXIT

# signed_git ARGS...: git, verifying signatures against the owner's own signing key.
signed_git() {
    if [[ -z "${signersFile}" ]]; then
        local key email
        key="$(git -C "${top}" config --default '' --get user.signingkey)"
        email="$(git -C "${top}" config --default '' --get user.email)"
        [[ -n "${key}" && -n "${email}" ]] || refuse "git user.signingkey and user.email must both be set; releases are signed"
        key="${key#key::}"
        if [[ -r "${key}" ]]; then
            key="$(cut -d' ' -f1,2 "${key}")"
        fi
        signersFile="$(mktemp)"
        printf '%s %s\n' "${email}" "${key}" >"${signersFile}"
    fi
    git -C "${top}" -c "gpg.ssh.allowedSignersFile=${signersFile}" "$@"
}

[[ -z "$(git -C "${top}" status --porcelain)" ]] || refuse "the working tree is not clean"

branch="$(git -C "${top}" branch --show-current)"
[[ "${branch}" =~ ^F([0-9]+)$ ]] || refuse "releases are made on a branch named F<major> (this is '${branch}')"
major="${BASH_REMATCH[1]}"

git -C "${top}" fetch --quiet origin "${branch}" --tags
[[ "$(git -C "${top}" rev-list --count "HEAD..origin/${branch}")" -eq 0 ]] \
    || refuse "${branch} is behind origin/${branch}; pull first"
[[ "$(git -C "${top}" rev-list --count "origin/${branch}..HEAD")" -eq 0 ]] \
    || refuse "${branch} is ahead of origin/${branch}; changes reach it by pull request"

# release_tags: this major's release tags, oldest first. Anything else under <major>.* (a
# release candidate, say) is not a release and is ignored, as the self-update ignores it.
release_tags() {
    git -C "${top}" tag --list "${major}.*" \
        | grep -E "^${major}\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\$" \
        | sort -t. -k2,2n -k3,3n || [[ $? -eq 1 ]]
}

if [[ "${step}" == "prepare" ]]; then
    last="$(release_tags | tail -n 1)"
    if [[ "${argument}" == "first" ]]; then
        [[ -z "${last}" ]] || refuse "a release already exists for ${major} (${last}); use minor or patch"
        version="${major}.0.0"
    else
        [[ -n "${last}" ]] || refuse "no release yet for ${major}; make the first with: prepare first"
        IFS=. read -r _ minor patch <<<"${last}"
        if [[ "${argument}" == "minor" ]]; then
            version="${major}.$((minor + 1)).0"
        else
            version="${major}.${minor}.$((patch + 1))"
        fi
    fi
    releaseBranch="release-${version}"
    if probe_ok 1 git -C "${top}" show-ref --quiet "refs/heads/${releaseBranch}" "refs/remotes/origin/${releaseBranch}"; then refuse "branch ${releaseBranch} already exists; finish or delete it first"; fi

    ci_green "$(git -C "${top}" rev-parse HEAD)" || refuse "CI has not passed on $(git -C "${top}" rev-parse --short HEAD) (passed, finished, no failures)"

    if [[ "${dry_run}" -eq 1 ]]; then
        printf 'would prepare release %s (last release: %s)\n' "${version}" "${last:-none}"
        exit 0
    fi

    entryFile="$(mktemp)"
    {
        printf '## %s - %s\n\n' "${version}" "$(date -u +%F)"
        if [[ -z "${last}" ]]; then
            printf -- '- First release for Fedora %s.\n' "${major}"
        else
            git -C "${top}" log --no-merges --format='- %s' "${last}..HEAD"
        fi
    } >"${entryFile}"

    # cat-file gives 128 both for "no such file" and a git that failed: only git's own words for
    # the first mean the changelog is new, so cleanup removes it instead of checking it out.
    # Asked before the tree changes, so a failed git stops here with nothing to undo; asked in
    # cleanup, its stop would end the EXIT trap before the changelog is restored and the release
    # branch removed (issue #719). Setting restoreChangelog arms cleanup: from here until the
    # commit exists, any stop puts the tree back.
    undo=(rm -f CHANGELOG.md)
    if probe_ok 128 -e "fatal: path 'CHANGELOG\.md' (does not exist in|exists on disk, but not in) '[^']*'" \
        git -C "${top}" cat-file -e "${branch}:CHANGELOG.md"; then
        undo=(git -C "${top}" checkout --quiet "${branch}" -- CHANGELOG.md)
    fi
    restoreChangelog=("${undo[@]}")
    git -C "${top}" switch --quiet -c "${releaseBranch}"
    if [[ ! -f CHANGELOG.md ]]; then echo '# Changelog' >CHANGELOG.md; fi
    newFile="$(mktemp)"
    awk -v entry="${entryFile}" 'NR == 1 { print; print ""; while ((getline line < entry) > 0) print line; print ""; next } NR == 2 && $0 == "" { next } { print }' \
        CHANGELOG.md >"${newFile}"
    mv "${newFile}" CHANGELOG.md

    if [[ "${assume_yes}" -eq 0 ]]; then
        read -r -a editor <<<"${EDITOR:-vi}"
        "${editor[@]}" CHANGELOG.md
    fi
    confirm "Commit the changelog as 'Release ${version}', push ${releaseBranch} and open the pull request?"

    git -C "${top}" add CHANGELOG.md
    git -C "${top}" commit --quiet -S -m "Release ${version}"
    restoreChangelog=()
    QA_PUSH_GATE_EXEMPT="release commit: CI judges the release pull request" git -C "${top}" push --quiet -u origin "${releaseBranch}" \
        || refuse "pushing ${releaseBranch} failed; the release commit is on that branch locally, push it and open the pull request by hand"
    gh pr create --base "${branch}" --head "${releaseBranch}" --title "chore(release): ${version}" \
        --body "Changelog entry for ${version}. Merge with a merge commit, then run: scripts/release.bash tag ${version}" \
        || refuse "opening the pull request failed; ${releaseBranch} is pushed, open it by hand"
    printf 'merge the pull request with a merge commit, then:\n  git switch %s && git pull --ff-only && scripts/release.bash tag %s\n' "${branch}" "${version}"
    exit 0
fi

# step: tag
version="${argument}"
[[ "${version%%.*}" == "${major}" ]] || refuse "${version} belongs on branch F${version%%.*}; this is ${branch}"

releaseCommit="$(git -C "${top}" log --fixed-strings --grep="Release ${version}" --format='%H %s' "origin/${branch}" \
    | awk -v want="Release ${version}" '{ sha = $1; $1 = ""; sub(/^ /, ""); if ($0 == want) { print sha; exit } }')"
[[ -n "${releaseCommit}" ]] || refuse "no commit 'Release ${version}' on ${branch}; run prepare and merge its pull request first"
signed_git verify-commit "${releaseCommit}" || refuse "the release commit ${releaseCommit:0:12} is not validly signed by your signing key"
ci_green "${releaseCommit}" || refuse "CI has not passed on the release commit ${releaseCommit:0:12}"

inTree="$(git -C "${top}" ls-tree --name-only "${releaseCommit}" -- CHANGELOG.md)"
[[ -n "${inTree}" ]] || refuse "CHANGELOG.md is missing at the release commit"
changelog="$(git -C "${top}" show "${releaseCommit}:CHANGELOG.md")"
notes="$(awk -v h="## ${version} " 'index($0, h) == 1 { f = 1; next } /^## / { f = 0 } f' <<<"${changelog}")"
[[ -n "${notes}" ]] || refuse "CHANGELOG.md at the release commit has no entry for ${version}"

tagExists=0
if [[ -n "$(git -C "${top}" tag --list "${version}")" ]]; then
    tagExists=1
    [[ "$(git -C "${top}" rev-parse "${version}^{commit}")" == "${releaseCommit}" ]] \
        || refuse "tag ${version} already exists on a different commit; a release tag is never moved"
    # Only ls-remote's 2 is "not on origin", and only gh's own "release not found" is no
    # release; any other failure stops with the probe's words (issue #719).
    probe_ok 2 git -C "${top}" ls-remote --exit-code --tags origin "refs/tags/${version}" >/dev/null \
        || refuse "tag ${version} is in this checkout but was never pushed; delete it and run again"
    existing=""
    if probe_capture existing 1 -e "release not found" gh release view "${version}"; then
        refuse "release ${version} already exists: ${existing%%$'\n'*}"
    fi
fi

if [[ "${dry_run}" -eq 1 ]]; then
    if [[ "${tagExists}" -eq 1 ]]; then
        printf 'would create the GitHub Release for the existing tag %s\n' "${version}"
    else
        printf 'would tag %s on %s, push it and create the GitHub Release\n' "${version}" "${releaseCommit:0:12}"
    fi
    exit 0
fi

confirm "Publish release ${version} (commit ${releaseCommit:0:12})?"

if [[ "${tagExists}" -eq 0 ]]; then
    git -C "${top}" tag -s -m "Release ${version}" "${version}" "${releaseCommit}"
    signed_git verify-tag "${version}" || {
        git -C "${top}" tag -d "${version}" >&2
        refuse "the new tag did not verify (is the signing key configured?)"
    }
    git -C "${top}" push --quiet origin "refs/tags/${version}" || {
        git -C "${top}" tag -d "${version}" >&2
        refuse "pushing the tag failed; the local tag was removed, nothing is published"
    }
fi
gh release create "${version}" --verify-tag --title "${version}" --notes "${notes}" \
    || refuse "the tag ${version} is pushed but the GitHub Release failed; run this command again to finish it"
printf 'released %s\n' "${version}"
