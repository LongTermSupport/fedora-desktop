#!/usr/bin/env bash
# ci-fetch.bash URL FILE — download URL to FILE on a GitHub Actions runner: the one place the CI
# install steps (.github/workflows/qa.yml, scripts/ci-install-gitleaks.bash) set how a download
# is retried and bounded (issue #687; rule ci-fetch-unbounded in .semgrep/gh-poll.yml).
#
# A transient network fault (an SSL timeout, a reset, a 5xx) is retried, each try is bounded in
# time, and a fetch that never answers fails after five retries instead of holding the job. Every
# caller checks the pinned sha256 of FILE afterwards, so a retried download is verified exactly as
# the first would be, and curl rewrites FILE whole on each try, so a partial file cannot pass.
set -euo pipefail

url="${1:?usage: ci-fetch.bash URL FILE}"
file="${2:?usage: ci-fetch.bash URL FILE}"
curl -fsSL --retry 5 --retry-all-errors --retry-delay 3 --connect-timeout 20 --max-time 300 -o "${file}" "${url}"
