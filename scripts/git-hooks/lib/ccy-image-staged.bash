#!/usr/bin/env bash
# Print the staged files the ccy image is built from whose change demands a container version bump.
# Usage: ccy-image-staged.bash CONTEXT FILE...   (run from the repository root; CONTEXT is the
# directory holding the Dockerfile)
#
# Read from the staged tree, so a file the image starts using is guarded without anyone listing it
# here: every repo file the Dockerfile's COPY lines take from either build-context root (a --from
# copy takes from a build stage, not the repo), and every file the git pathspecs of the staged
# image-source-paths match: the source the builder stage builds from, its Go. The play keys the builder stage on that same list and the stage takes its
# source by it, so the change that rebuilds the image is the change that needs the bump (issue
# 285): any change to such a file counts, a comment or a blank line included, while a copied file
# counts for a changed line that is not blank or a code comment. A commit that could change what the stage builds from (a src-go file, the Dockerfile,
# the list) is first held to lib/ccy-image-source-paths.bash: a list that is not its
# output stops the commit ([CCY-IMAGE-SOURCES]). Listed by hand: the Dockerfile and the fzf and
# teamchat release pins the play copies into the context. The files under the copied optional/
# that never reach the context: the v1 kit (optional/agent-bus/, Plan 00282) and the frozen
# teamchat kit files (optional/teamchat/: the image takes its kit from the pinned release, Plan
# 00270). scripts/test-ccy-container-version-hook.bash checks all of this against the real play
# and the real Dockerfile.
set -euo pipefail

context=$1
shift
lib=$(cd "${BASH_SOURCE[0]%/*}" && pwd)
dockerfile=$context/Dockerfile
list=$context/image-source-paths
paths=("$dockerfile" vars/fzf-pin.yml files/usr/local/share/teamchat/teamchat-release.pin)
# Whether a file is staged is what ls-files prints, its own failure stopping the hook: cat-file -e
# gives the same 128 for "not in the index" and for a git that cannot answer.
built=$'\n' staged_dockerfile=$(git ls-files -- "$dockerfile")
if [[ -n "$staged_dockerfile" ]]; then
    staged=$(git show ":$dockerfile")
    # Captured, so errexit sees awk's status (#295); split on newlines so none is no element.
    source_text=$(awk '
        $1 == "COPY" {
            from = 0; n = 0
            for (i = 2; i <= NF; i++) {
                if ($i ~ /^--from=/) from = 1
                else if ($i !~ /^--/) args[++n] = $i
            }
            if (!from) for (i = 1; i < n; i++) { s = args[i]; sub(/\/$/, "", s); print s }
        }' <<<"$staged")
    ! IFS=$'\n' read -r -d '' -a sources <<<"$source_text"
    for src in "${sources[@]}"; do paths+=("$context/$src" "files/opt/claude-yolo/$src"); done
    listed="" staged_list=$(git ls-files -- "$list")
    if [[ -n "$staged_list" ]]; then listed=$(git show ":$list"); fi
    for file in "$@"; do
        case "$file" in
        src-go/* | "$dockerfile" | "$list")
            # Judged on the staged tree, as the commit will hold it: a partly staged change or an
            # untracked file in the working tree must not decide what the list should be.
            index=$(mktemp -d)
            trap 'rm -rf "$index"' EXIT
            git ls-files -z -- src-go "$dockerfile" | git checkout-index -z --stdin --prefix="$index/"
            wanted=$(cd "$index" && "$lib/ccy-image-source-paths.bash" "$context")
            if [ "$wanted" != "$listed" ]; then
                echo "COMMIT REJECTED [CCY-IMAGE-SOURCES]: $list is not the source the ccy-builder stage builds from; regenerate it with scripts/git-hooks/lib/ccy-image-source-paths.bash $context >$list and stage it (CLAUDE/QA.md#ccy-image-sources)." >&2
                exit 1
            fi
            break
            ;;
        esac
    done
    if [ -n "$listed" ]; then
        mapfile -t specs <<<"$listed"
        # Against the base the pre-commit hook named (issues #298, #570): the protected line's tip
        # the commit contains, so the whole branch's image changes are judged, not this commit's alone.
        built+=$(git diff --cached --name-only --diff-filter=ACDMRT ${CCY_BASE:+"$CCY_BASE"} -- "${specs[@]}")$'\n'
    fi
fi

copied=()
for file in "$@"; do
    case "$file" in
    files/opt/claude-yolo/optional/agent-bus/* | files/opt/claude-yolo/optional/teamchat/*) continue ;;
    esac
    # The build key moves on any change to the source, so any change to it needs the bump.
    if [[ "$built" == *$'\n'"$file"$'\n'* ]]; then
        echo "$file"
        continue
    fi
    for path in "${paths[@]}"; do
        if [ "$file" = "$path" ] || [[ "$file" == "$path/"* ]]; then
            copied+=("$file")
            continue 2
        fi
    done
done
if [ ${#copied[@]} -gt 0 ]; then "$lib/ccy-image-copied-changed.bash" "${copied[@]}"; fi
