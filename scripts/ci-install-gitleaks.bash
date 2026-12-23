#!/usr/bin/env bash
# ci-install-gitleaks.bash VERSION — install gitleaks at VERSION (the GITLEAKS pin of
# .qa-versions) into /usr/local/bin on a GitHub Actions runner, for both jobs of
# .github/workflows/qa.yml that run scripts/qa-gitleaks.bash. The archive is checked against
# the sha256 pinned below for the runner's architecture (the release API's digest for that
# asset) before it is unpacked; the digests belong to the GITLEAKS pin, so a version bump
# fails here until they are bumped with it. The host gets gitleaks from
# playbooks/imports/play-python.yml and the ccy image from .claude/ccy/Dockerfile, at the
# same digests.
set -euo pipefail

version="${1:?usage: ci-install-gitleaks.bash VERSION}"
case "$(uname -m)" in
    x86_64) arch=x64; sha=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb ;;
    aarch64) arch=arm64; sha=e4a487ee7ccd7d3a7f7ec08657610aa3606637dab924210b3aee62570fb4b080 ;;
    *) echo "ci-install-gitleaks: no gitleaks build pinned for $(uname -m)" >&2; exit 1 ;;
esac
archive="gitleaks_${version}_linux_${arch}.tar.gz"
dir="$(mktemp -d)"
"$(dirname "${BASH_SOURCE[0]}")/ci-fetch.bash" "https://github.com/gitleaks/gitleaks/releases/download/v${version}/${archive}" "${dir}/${archive}"
echo "${sha}  ${dir}/${archive}" | sha256sum -c -
tar -xzf "${dir}/${archive}" -C "${dir}" gitleaks
sudo install -m 0755 "${dir}/gitleaks" /usr/local/bin/gitleaks
gitleaks version
