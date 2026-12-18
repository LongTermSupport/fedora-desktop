#!/usr/bin/env bash
# Print the staged files that change the ccy program and so demand a CCY_VERSION bump.
# Usage: ccy-staged.bash LAUNCHER LIB_DIR HELPER_DIR FILE...   (run from the repository root)
#
# The program judged here is the bash launcher, its libraries and ccy's one-key agent. The Go
# front is not built from this repository: ccy ships it from its own release.
set -euo pipefail

launcher=$1 lib_dir=$2 helper_dir=$3
shift 3

for file in "$@"; do
    case "$file" in
    "$launcher" | "$lib_dir"/*.bash | "$helper_dir"/*.py) echo "$file" ;;
    esac
done
