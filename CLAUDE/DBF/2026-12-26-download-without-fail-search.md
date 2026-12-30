# Independent search: downloads that are run or installed without `--fail` (issue #798)

Tree searched: F44 as it stood before the rule and before any fix; line numbers are of that tree.
No detector, gate or test was run, and nothing was downloaded.

**Class:** a `curl` whose output is run, sourced, unpacked or installed, and which is not told to
fail on an HTTP error.

**Independence notes**

- The dispatch gave the class and the hazard only, not a rule. No rule existed yet.
- Not opened: the two folders that hold detector rules.
- One exposure: some searches printed lines of `tests/fixtures/` and a comment that names an
  unrelated CI rule. Neither is about downloads.

**Techniques:** text search surfaced every instance; reading each hit settled its options and what
is done with its output. Reading alone found the group "with the option, in a pipe without
`pipefail`".

## Instances: 13

| Place                                       | What is fetched, then                        |
| ------------------------------------------- | -------------------------------------------- |
| `playbooks/imports/play-nvm-install.yml:31` | nvm's installer, piped to bash               |
| `playbooks/imports/play-python.yml:435`     | pyenv's installer, piped to bash             |
| `README.md:45`                              | `run.bash`, sourced (a command people copy)  |
| `README.md:78`                              | the same                                     |
| `docs/README.md:172`                        | the same                                     |
| `docs/installation.md:44`                   | the same                                     |
| `docs/installation.md:97`                   | the same                                     |
| `docs/containerization.md:582`              | an archive, unpacked and installed (example) |
| five places in code owned by other projects | reported to their owners                     |

## Unsure: 1

One place in code owned by another project: a file that is parsed and never run. Reported to its
owner with the five above.

## With the option, in a pipe without `pipefail`: 3

Three places in code owned by another project. The curl has the option, so they are outside the
class as worded; reported to the owner.

## Judged sound

- **The option, then a checksum:** the container images' downloads, `ci-fetch.bash` and its callers,
  `ccy-test-release-pin.bash`.
- **The option:** rustup, cargo-binstall, `run.bash`'s own download, `uv`, the network-install
  script, the VM lab's Go code, the headless-install document.
- **`wget`**, which fails on an HTTP error by itself: the Qobuz and markless plays, one line of
  `docs/installation.md`.
- **Another client that fails by itself:** Ansible's `get_url`, `uri` and `unarchive`, package
  managers given a URL, Python's `urllib`.
- **An answer that is read and never run:** `qnap-finder`, the token usage probe, `nord`, `wsi`, the
  Go version lookup, plan probes.

## Two further techniques, after the conformance review asked for them

The rule had found one instance the search above did not list, so its two techniques shared a blind
spot. These two ran over the tree with the fixes in it, without the rule: each is a listing by `git grep`, read by a person.

**Third, from the missing option.** Every published line that names curl and shows no option to fail
on that line, whatever is done with its output: 660 lines. Read in two parts: whole for the lines
outside plan folders and records; for plan folders, those that hold a curl command and not only the
name. A second listing took the lines where the only `-f` belongs to another command, or stands
behind an option's value. Found that the first two had not: one,
`CLAUDE/Plan/Completed/00097-lightweight-agent-browser-engine/research/candidate-chromium-headless-shell-playwright.md:63`.
It is the one the rule had found.

**Fourth, from the other end.** Every published line that runs, unpacks or installs something: a pipe
into a shell, a shell given a substitution, `tar`, `unzip`, `dpkg`, `rpm`, `gpg` for a keyring,
`chmod` to a mode that runs, Ansible's `unarchive`. 625 lines, each file's source traced back where
the line does not show it. It needs no mention of curl, so it would see a download by any client or
name. Found: the same places, and none the three before it had missed. The search ends here.

## Searches

- curl and wget as words, over the published files.
- Clients held in a variable or an array, and functions that wrap a download.
- Ansible's download modules; HTTP calls in Python, Go and JavaScript; package managers given a
  URL; a Dockerfile's `ADD` of a URL; `gh release download` and `skopeo`.
