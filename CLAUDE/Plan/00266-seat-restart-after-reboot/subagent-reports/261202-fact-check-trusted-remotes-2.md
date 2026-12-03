# Fact check 2: trusted remotes, PLAN.md lines 102-19 diff (worktree 325257e33)

## REFUTED

R1. "Its review's fixes (ccy 3.124.202): ... https runs verified, unproxied (`http.proxy` and
`remote.origin.proxy` pinned) ... `remote.<name>.proxy` refuses the fetch".
The proxy half is not in 3.124.202. `docs/ccy-changelog.md:20-24` puts the `remote.<name>.proxy`
refusal and the `remote.origin.proxy` pin in 3.124.213. The 3.124.202 entry (`:26-38`) names only
URL-scoped `http.*` verification, proxy or resolve, and the CA. `claude-yolo:17` has
`CCY_VERSION="3.124.213"`. Change: say "ccy 3.124.202 and 3.124.213", or give the proxy items 3.124.213.

## Table

| #   | Claim                                                                                                     | Verdict                                 | Evidence                                                                |
| --- | --------------------------------------------------------------------------------------------------------- | --------------------------------------- | ----------------------------------------------------------------------- |
| 1   | gate judges where ssh really connects (`-p`, `-l`, `-o HostName/Port/User`)                               | VERIFIED                                | `trusted.go:231-282` sshOverrides, used at `:282`; changelog `:28-30`   |
| 2   | `ssh.github.com:443` is `github.com`                                                                      | VERIFIED                                | `trusted.go:200-204`                                                    |
| 3   | https verified, unproxied, unresolved unless host config says otherwise                                   | VERIFIED                                | `harden.go:95-97`, hostHTTP `:111-122`                                  |
| 4   | `http.proxy` and `remote.origin.proxy` pinned                                                             | VERIFIED (ccy 3.124.213, see R1)        | `harden.go:96,100,117`                                                  |
| 5   | checkout's URL-scoped `http.*`, own CA, or `remote.<name>.proxy` refuses the fetch                        | VERIFIED (proxy part is 3.124.213)      | `harden.go:128-144`, `remote.go:120-125`, `trusted_test.go:161-168`     |
| 6   | `GIT_SSL_*` and curl-trace variables removed                                                              | VERIFIED                                | `harden.go:152`, unset at `:220,223`                                    |
| 7   | refusal is a read before git's own, so a container rewriting `http.<url>.sslVerify` in between still wins | VERIFIED                                | `harden.go:37-39` says the same, "open to the owner"                    |
| 8   | git ranks longer URL match above every scope; nothing at command scope outranks it                        | VERIFIED as the code's own claim        | `harden.go:37-38,125-126`; git behaviour not run here                   |
| 9   | same race as the filter residual                                                                          | VERIFIED                                | `harden.go:35-37`                                                       |
| 10  | bad list trusts only the built-in remote                                                                  | VERIFIED                                | `trusted.go:79-80,99`; changelog `:35-37`                               |
| 11  | bad list is said in every refusal and failed fetch                                                        | VERIFIED (comment)                      | `trusted.go:80`; changelog `:36`                                        |
| 12  | verb that reaches no remote never reads the list                                                          | VERIFIED                                | `remote.go:126` reads it only in checkedRemote; `harden.go:390` comment |
| 13  | play derives default list from `github_accounts`                                                          | VERIFIED                                | `play-git-configure-and-tools.yml:273-289`                              |
| 14  | play asserts each `git_trusted_remotes` entry's form                                                      | VERIFIED                                | `play-git-configure-and-tools.yml:317-329`                              |
| 15  | ccy 3.124.202 exists and covers the ssh/https/bad-list work                                               | VERIFIED (current version is 3.124.213) | `docs/ccy-changelog.md:26-38`; `claude-yolo:17`                         |
| 16  | "give the host's https logins to no checkout a container mounts (ssh keys only)" as an alternative        | UNVERIFIABLE-HERE (design opinion)      | none                                                                    |

## Note (not a refutation)

`harden.go:98-99` comment says origin's proxy is pinned and "any other remote's" refused. The
code also refuses a checkout's own `remote.origin.proxy`: `mitmHTTPKey` returns true for it
(`trusted_test.go:166`, `remote.go:121`). The pin only matters for non-repository scopes.
