#!/usr/bin/env bash
# deploy-upstream.bash — builds clean upstream main and installs it as upstream-local, beside
# lts-local (issue #474). It is deploy.bash --variant upstream: a meta-deploy.list entry takes
# no words, so this is the entry's name for it. Same flags (--check, -y). See deploy.bash.
set -euo pipefail
scriptDir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
exec "${scriptDir}/deploy.bash" --variant upstream "$@"
