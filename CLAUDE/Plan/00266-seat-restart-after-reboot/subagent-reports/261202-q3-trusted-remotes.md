# Review 5, owner question 3: the host's logins reach only the host's trusted remotes

Source: the owner's answer of 2 Dec 18:34Z on #471 ("the fetch has to use logins or it wont
work? but yes lets harden this system where we can. Also if there's anything we can do to make
it faster that woudl be good"), taken by the coordinator as option 2.

## The trusted set

**Rule:** the host's git logins (ssh keys and agent, credential helpers) are used only for a
remote listed in `/etc/git-trusted-remotes`, plus this repository's own ssh remote.

- The file is root-owned (0644), written by `play-git-configure-and-tools.yml` from the host_vars
  list `git_trusted_remotes` (example in `localhost.yml.dist`). A container mounts checkouts, never
  `/etc`, and the login user cannot write it, so no container can extend it.
- Entry forms: `https://host/path`, `ssh://[user@]host[:port]/path`, `[user@]host:path`; a
  trailing `/` makes a prefix (every repository under it). Anything else (`http://`, `file://`,
  a local path, a remote helper, a `..` segment, a space or control character, an IPv6 host) is an
  error, and no git that reaches a remote runs. A missing file is an empty list.
- Built in: `git@github.com:LongTermSupport/fedora-desktop(.git)` and the `ssh://` forms, on
  `github.com` or a per-account alias `github.com-<alias>` (play-github-cli-multi.yml's
  convention), because run.bash's checkout gate fetches this checkout before any play has
  written the list.

Why this rule and not the alternatives: `~/.gitconfig` is the host's too, but it can include
other files and holds no list of remotes today; a play-written file is one place, exact, and
needs no parsing of git's config. Trust-on-first-use was rejected: a container can set the URL
before the host's first fetch.

## Where it is enforced

In git's own run, not in a read before it (the container can rewrite `.git/config` between
the two; this is the same rule review 2's S3 set for the hardening):

- **ssh**: `core.sshCommand` (command scope) is a POSIX shell gate. git hands it ssh's
  arguments; the gate reads the port, host and remote command (`git-upload-pack '<path>'`,
  which `--upload-pack` fixes) and runs the real ssh only for a trusted remote, each field
  matched on its own; any `..` in the path is refused. `GIT_SSH_COMMAND` and `GIT_SSH` are
  removed from git's environment (each would replace the gate) and `GIT_SSH_VARIANT=ssh` fixes
  the argument form. URL rewrites the checkout sets (`url.*.insteadOf`) are judged after git
  applies them.
- **https**: the helpers are reset in the command scope and the host's own named again only
  under `credential.<trusted URL>.helper`; git matches that against the URL of the request (host
  and whole path segments; `..` normalised away), so another https remote gets no login. A
  host helper scoped to a URL is kept only where it and the trusted URL meet.
- Every gitx git gets the gate, so the checkout gate's fetch, the release check, vmtest's
  `ls-remote` and the watchlist's clones are covered as well as the prompt fetch (they are all
  public https, or this repository over ssh).

Proved on real git: `TestRealGitSSHGate` (trusted, port, prefix, another repository, another
port, another user, `..`, a checkout `insteadOf` rewrite), `TestRealGitCredentialScope`,
`TestRealGitBuiltinTrust`.

## Defence Before Fix

Class: a host process using the host's logins for a remote a checkout's config chooses. It is
inside `project_git_unhardened`'s ground (gitx is the only git runner and every remote verb
already goes through `checkedRemote`), but the rule did not catch the instance: the prompt fetch
appended `GIT_SSH_COMMAND=` after `command`, which outranked any ssh command the seam set. The
rule now flags, in gitx outside `command`, a constant that assigns `GIT_SSH_COMMAND`, `GIT_SSH` or
`GIT_SSH_VARIANT`, or is a `-c` pair of `core.sshCommand` or a `credential.*` key. Red: the
original `promptfetch.go:36`, and the fixtures. Green: the tree; the sweep found no other
instance.

## Speed

Measured on a full clone of this repository over https (195 remote refs), no-op fetch, eight
runs each, milliseconds:

| run                             | times                           | median |
| ------------------------------- | ------------------------------- | ------ |
| `git fetch --quiet` (plain)     | 640 630 459 889 517 498 504 485 | 508    |
| git-prompt-fetch, before        | 445 445 429 418 446 452 440 425 | 443    |
| `--no-tags`                     | 473 482 468 574 650 526 430 433 | 477    |
| `--no-show-forced-updates`      | 466 481 415 421 447 431 463 433 | 440    |
| all flags, skipping negotiation | 431 451 434 447 450 458 431 460 | 449    |
| one branch only (`origin F44`)  | 424 460 427 473 467 475         | 464    |
| git-prompt-fetch, after         | 446 424 473 453 504 447 433 408 | 447    |
| after, untrusted ssh remote     | 22                              | 22     |

A git trace puts about 400 ms of the 420 ms in the transport (TLS, ref advertisement and
negotiation with GitHub); the wrapper's own work is about 20 ms. No flag gives a measurable gain,
so none was added. bash-git-prompt already skips the fetch while `FETCH_HEAD` is under five
minutes old. What changed: a remote that is not trusted over ssh is refused in about 20 ms with
no network, and the run is bounded (`FetchBound`, four minutes) so a stuck remote cannot leave
fetches piling up. ssh could not be measured here (no keys in the container); ssh connection
reuse (`ControlMaster`) is the one candidate gain left, unmeasured, so not built.

## Residuals

- curl's `.netrc` is read by git for any https host; a host with a `~/.netrc` gives its
  entries to an untrusted remote on that host. `http.<url>.cookieFile` and client certificates
  of the checkout's naming are not closed either.
- An ssh entry's path is matched as git writes it: `host:srv/r` and `host:/srv/r` are different
  entries.
- Only tests set `Git.localRemotes`, which bypasses the gate.
