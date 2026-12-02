# qa-reviewer, third pass on the trusted-remotes change (#471)

Reviewed: the branch at 325257e33 plus the fact-check's PLAN.md fix, against 39cc960aa (the
commit 83f57be0f was built on). Verdict: **PASS WITH NITS**, no blockers. The race where a
container rewrites `http.<url>.sslVerify` between the gate's read and git's own was excluded
from the review as the owner's open decision.

## Findings and what was done

1. **SHOULD, cookie jar.** A checkout could set `http.saveCookies=true` and
   `http.cookieFile=<host file>`, and the host's https fetch (any remote, trusted or not) would
   overwrite that file. **Fixed:** `hardening` pins `http.cookieFile` empty and
   `http.saveCookies` false, both join `hostHTTPKeys` (the host's own values stand, a URL-scoped
   one from the checkout refuses the fetch). Tests: H1 (real git, red then green) and H3.
2. **SHOULD, missing list.** An absent `/etc/git-trusted-remotes` set no `problem`, so a fetch
   that lost its login said nothing about the list (the meta-deploy order rebuilds the gitx
   users before the play writes it, and a consumer install never writes it). **Fixed:**
   `trustedRemotes.missing`; `noted()` names the absent file and the play on a failed fetch; the
   gate stays quiet (G6 unchanged). Test: T5 (red then green).
3. **NIT, inherited configuration.** Measured on git 2.47.3: `GIT_CONFIG_PARAMETERS` is read
   after `GIT_CONFIG_COUNT`, so an inherited value outranked every hardening pair
   (`core.fsmonitor`, `http.sslVerify` and the rest), more than a nit. **Fixed:** `configEnv`
   (`GIT_CONFIG_PARAMETERS`) is unset for every git. `GIT_CONFIG_GLOBAL` and
   `GIT_CONFIG_SYSTEM` stay: they name the host's own files, which the package trusts, and the
   real tests isolate through them. Test: H5 (real git, with a control showing plain git takes
   the value; red then green).
4. **NIT, meta-deploy entry.** **Fixed:** the entry now describes the https pins and refusals,
   the missing-list message, and expects git-prompt-git and git-prompt-fetch to be rebuilt.
5. **NIT, prefix form.** **Fixed:** `TestRealGitCredentialScope` now trusts an owner prefix
   (`https://example.com/team/`) and checks a sibling owner (`/teamx/`) gets no login.
6. **Plan hygiene.** The fact-check report and the PLAN.md fix are committed with this round.

The `.netrc` residual named in the review is not a checkout's choice (curl reads the host
user's own `~/.netrc`), so it is not recorded as an open decision.

## Gates run

- `go test ./internal/gitx/ ./internal/promptfetch/ ./internal/promptgit/ -count=1`: pass.
- `golangci-lint run` on those packages: no issues.
- `ansible-playbook --syntax-check`: not runnable in the container (no vault password file,
  #426); CI or the host runs it.
