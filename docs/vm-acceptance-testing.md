# VM Acceptance Testing

Fresh-install lifecycle acceptance testing for this repo's provisioning, run
against local virtual machines. A freshly installed Fedora guest is snapshotted
once as a **base**, every test run boots a throwaway overlay on top of it,
provisions it with `run.bash`, and returns a machine-readable verdict. The
design and its reasoning live in the plan folder
(`CLAUDE/Plan/Completed/00110-vm-lifecycle-acceptance-testing/DESIGN.md`); this page is
the operator's view.

## What is in place

| Piece                                | Where                                                    | Job                                                                                                                                             |
| ------------------------------------ | -------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| Host CLI (`vmtest`)                  | `src-go/cmd/vmtest`, `src-go/internal/vmtest`            | Fetches and builds bases, runs and judges scenarios, keeps members; a Go binary the lab play builds into `~/.local/bin/vmtest`                  |
| Scenario manifest                    | `vars/vm-test-scenarios.yml`                             | The bases, the scenarios, which base each scenario needs, guest sizing, freshness backstops                                                     |
| Manifest parser and check accounting | `helpers/vmtest/scenarios.py`                            | Validates the manifest; derives the bridge allowlist and the disjoint host-only list; decides `pass`/`fail`/`error` from a run's check counters |
| Upstream signal parsers              | `helpers/vmtest/upstream.py`                             | Parses `COMPOSE_ID`, `.treeinfo`, `releases.json`, Bodhi and `repomd.xml` into a media identity and a revision                                  |
| Freshness policy                     | `helpers/vmtest/freshness.py`                            | Decides `current`, `refresh`, `reinstall` or `unknown` for a base, failing closed per signal                                                    |
| Upstream probe                       | `helpers/vmtest/probe_upstream.py`                       | Reads the signals live and prints `VMTEST-FRESHNESS-*` marker lines                                                                             |
| Manifest validator                   | `helpers/vmtest/validate_manifest.py`                    | Thin executor the playbook and the QA gate both call                                                                                            |
| Lab playbook                         | `playbooks/imports/optional/common/play-vm-test-lab.yml` | Installs the rootless libvirt/QEMU stack, enables linger, creates the lab tree, renders the manifest and allowlist, deploys the bridge          |
| QA gate                              | `scripts/qa-vmtest-manifest.bash`                        | Rejects a malformed manifest on every `./scripts/qa-all.bash` run                                                                               |
| Bridge spool I/O                     | `helpers/vmtest/spool.py`                                | Symlink-safe, read-once access to the shared spool; the request grammar and deny list                                                           |
| Bridge watcher                       | `helpers/vmtest/bridge_watcher.py`                       | One activation: validates every pending request in order, answers each, dispatches accepted ones                                                |
| Bridge run scope                     | `helpers/vmtest/bridge_run.py`                           | Runs the accepted verb, keeps the heartbeat fresh, archives the run, writes the signed finished response                                        |
| Response contract                    | `helpers/vmtest/verdict.py`                              | The response state machine, HMAC signing, the heartbeat document and its assessment                                                             |
| Container-side requester             | `scripts/vmtest-request.bash`                            | Writes a request, waits, maps the answer to a distinct exit code; never claims to verify the signature                                          |

The play deploys everything the lab runs from: the CLI (built from the checkout,
so the play installs the Go toolchain first), the guest scripts, the
two VM kickstarts, the manifest and the bridge. The three bases (`server-fast`,
`server-full`, `desktop`) are built on the host by `vmtest build-base`, never
by the play.

## Deploying the lab

Optional and rootless. Run on the host, never in a CCY container:

```bash
./playbooks/imports/optional/common/play-vm-test-lab.yml
# or, with the plan's gated wrapper and run log:
./CLAUDE/Plan/Completed/00110-vm-lifecycle-acceptance-testing/deploy.bash
```

The play refuses to proceed unless `/dev/kvm` is openable read-write by the
user. Fedora's systemd udev rule ships it `0666`, so no group membership or
re-login is needed; the assertion is there for a host where that is not so.

What lands:

- packages: `libvirt-daemon-kvm`, `libvirt-client`, `virt-install`, `qemu-kvm`, `qemu-img`, the UEFI firmware
  (`edk2-ovmf` on x86_64, `edk2-aarch64` on aarch64; any other host architecture fails),
  `guestfs-tools`, `virtiofsd`, `cloud-utils`, `xorriso`, `osinfo-db`, `lorax`,
  `swtpm`, `swtpm-tools`, `passt` (the guest's SSH port forward) and
  `distribution-gpg-keys` (names only, no pinned versions), but never
  `libvirt-daemon-config-network`, the system libvirt's NAT network the rootless lab does not use;
- `loginctl enable-linger` for the user, so the user's systemd manager survives
  a logout;
- `~/.local/share/vmtest/{images,bases,runs}`;
- `~/.local/share/vmtest/scenarios.json`, the manifest as the helpers read it;
- `~/.local/share/vmtest/scenarios.allowlist`, one bridge-reachable scenario id
  per line. A scenario is runnable only once its guest script has declared a
  `planned` check count in the manifest; until then the file is absent rather
  than empty;
- `~/.local/share/vmtest/scenarios.host-only`, the disjoint list of scenarios a
  human runs at the host CLI and the bridge is never offered — those that handle
  a real credential. Absent rather than empty when there are none. The bridge
  does not read this file: it refuses a `host_only` scenario from the manifest
  itself, so the refusal does not depend on a generated list being correct;
- the bridge: the spool under `untracked/vmtest-bridge/` in the checkout, the
  per-checkout policy and signing key under `~/.config/vmtest-bridge/<slug>/`,
  the audit log and lock under `~/.local/state/vmtest-bridge/<slug>/`, and the
  `vmtest-bridge@<slug>.path` and `vmtest-bridge-heartbeat@<slug>.timer` user
  units, enabled. `<slug>` is `systemd-escape --path <checkout>`.

## Building a base and running a scenario

Everything below is the deployed `vmtest` CLI, rootless, on the host:

```bash
vmtest fetch server-fast          # download + verify the Cloud Base image (signed CHECKSUM, GPG, sha256)
vmtest build-base server-fast     # boot it once, upgrade, clean, flatten, write base.json
vmtest build-base server-full     # Anaconda from the Server tree via the verified netinst ISO, then the same
vmtest run server-fast-provision  # the lifecycle; exit 0 only on verdict pass
vmtest run server-full-provision  # the same checks on the Anaconda-installed base
vmtest run server-fast-provision --commit <40-hex>   # a specific pushed commit
```

### Members: a guest another script drives

`run` destroys its guest when the scenario ends. A **member** is a guest from a
server base that stays up for another script to drive, then is removed by it
(Plan 00161's acceptance uses one as its `vm` agent-bus member):

```bash
vmtest ensure-base server-fast          # build if absent, rebuild if the freshness gate refuses it; else nothing
vmtest member-up <name> server-fast     # gate, overlay under members/<name>/, boot on passt, wait for SSH
vmtest member-ssh <name> '<command>'    # as the cloud user (passwordless sudo), lab key, stdin passed through
vmtest member-down <name>               # destroy, undefine, remove members/<name>/; nothing there is no error
```

A failed or interrupted (Ctrl-C) `member-up` removes its guest and overlay,
prints the last lines of `console.log` with its error, and keeps
`members/<name>/` with that log until `member-down`. Members are never swept:
the script that made one removes it, on its own way out and first if an
interrupted run left it.

Every wait for a booted guest to answer SSH is bounded by
`VMTEST_SSH_WAIT_TIMEOUT` seconds (default 600, up to 86400); on a busy host,
raise it for the call, e.g. `VMTEST_SSH_WAIT_TIMEOUT=1200 vmtest member-up …`.

#### Members on networks of their own

Each member sits on its own passt network, so two members cannot reach each
other. A **link** joins two members' NICs: a pair of loopback UDP sockets that
libvirt's `udp` interface connects, with no libvirt network, bridge, host
interface or root. A member takes up to four, after its passt NIC:

```bash
vmtest link-up <link>                       # two loopback UDP ports, recorded under links/<link>/
vmtest member-up <name> server-fast --link <link>:a [--link <other>:b] [--ram-mib N]
vmtest member-address <name>                # host, SSH port, user, lab key, and each NIC's MAC
vmtest member-ssh --as <user> <name> '<command>'   # as another login user; default is the cloud user
vmtest link-down <link>                     # refused while a member holds an end of it
vmtest lab-network <name>                   # the subnet host_vars vm_test_lab_networks gives <name>
```

`link-up` starts nothing; each end (`a` or `b`) belongs to one member at a time,
recorded in `members/<name>/links` with the NIC's MAC until `member-down`. The
lab sets no addresses on a link: a scenario sets them over ssh, picking each NIC
by the MAC `member-up` and `member-address` print. The subnets are the owner's, never
the lab's: the host_vars mapping `vm_test_lab_networks` (see
`localhost.yml.dist`), checked by the lab play against each other and the host's
routes and written into `lab.env`. `--ram-mib` gives a member
less than its base's memory (768 MiB up to the base's); `member-up` and `run`
refuse a guest that, with every running lab guest, would pass 75% of the host's
memory. That libvirt accepts the `udp` interface in a session is shown only by
the first `member-up --link` on a host; the design and its options are in
[Plan 00246's VM-lab report](../CLAUDE/Plan/00246-agent-bus-v2-landing-and-cross-network/subagent-reports/261109-vmlab-multinet-design-opus.md).

A `full` base is installed by `fedora-install/ks-vm-server.cfg`, a VM-only,
non-interactive Fedora Server kickstart: Anaconda runs in cmdline mode on the
serial console from the one install tree the manifest names, creates the lab's
`fedora` user with the lab key, and powers off; the builder then boots the
result for the same upgrade, cleanup and snapshot as the fast base. The
deployed copy of the kickstart is what is rendered, and it is part of the
base's recipe digest. The install domain boots the installer kernel directly,
which the Secure Boot firmware refuses, so it runs with that firmware feature
off; runs of the resulting base boot through shim with the default firmware.

`fetch` locates the artefact by `releases.json`'s structured fields, downloads
it conditionally, fetches the signed `Fedora-<Variant>-<label>-<arch>-CHECKSUM`
from beside it, verifies the clearsignature against the Fedora release key from
`distribution-gpg-keys` (a hard failure, not best-effort), and requires the
sha256 to agree with both the CHECKSUM and `releases.json`.

Every guest is the host's architecture, x86_64 or aarch64 (vmtest names it from the host and
fails on any other): the probe reads that architecture's trees and images, and the installer
and the installed kernel write their console to its serial device (`ttyS0` on x86_64,
`ttyAMA0` on aarch64, the kickstarts' `@SERIAL_CONSOLE@`). virt-install picks the machine type
and the UEFI firmware for the architecture itself.

`build-base` seeds a build disk from the image, boots it with the lab's own SSH
key injected through cloud-init (then disables cloud-init for good), upgrades
every package, records the updates-repo revision **the guest saw** and the
mirror that served it, runs the in-guest cleanup (DNF cache, cloud-init
instance state, SSH host keys, machine-id, journal, histories, fstrim), powers
off, and moves the flat disk into `bases/<name>/base.qcow2` read-only next to
its `base.json`. That record is re-validated on every read and its identity is
recomputed from its own fields, so a copied or edited record is refused.

`run` is fail-closed at every step:

1. the scenario must be runnable and on a **deployed** enumeration — the
   allowlist for an ordinary scenario, the host-only list for one that handles a
   real credential;
2. the base it names must exist, and its disk's size and mtime must match the
   record;
3. the commit to provision is the branch tip **on the remote** (`git ls-remote`), never the checkout, unless `--commit` names a pushed one;
4. the freshness gate runs the live probe and applies the policy: `current` or
   `refresh` proceed, `reinstall` or `unknown` refuse and name the fix;
5. a copy-on-write overlay is created on the read-only base, the guest boots
   with a passt port forward to its SSH, `run.bash` is fetched raw at the
   pinned commit and run headless with no GitHub identity and a per-run random
   vault password that decrypts nothing;
6. the in-guest acceptance script declares its planned check count first,
   runs every check, and prints evidence (boot id, machine id, kernel, the
   guest-seen updates revision);
7. the guest is destroyed, the transcript judged, and
   `runs/<run-id>/response.json` written. A passing run's overlay is removed;
   a non-passing run keeps its overlay and console log for diagnosis.

The verdict is three-valued. `pass` needs every check green, the count equal
to the plan, at least one check passed, skips under the scenario's cap, a
`PLAY RECAP` with work done, and a boot id. `fail` means the product ran and
did not hold (`run.bash` exited non-zero, or a check failed). `error` means the
harness could not complete, and names a stage: `provision`, `assert`,
`collect`. A run that died after four green checks of thirteen is `error`, not
`pass`.

### The desktop base and scenario

`vmtest build-base desktop` installs the repo's own installer **shape** —
netinst Anaconda deploying the Workstation Live filesystem via `liveimg`,
btrfs subvolumes under LUKS2 — from `fedora-install/ks-vm-desktop.cfg`, a
VM-only kickstart that is not the shipped `ks.cfg` (which prompts a human on
tty6). The Live ISO is attached as a second CD-ROM and found by content in
`%pre`; the netinst's volume label pins the installer's stage-2 medium so its
initrd cannot boot the Live squashfs by mistake. The LUKS passphrase is a
throwaway generated by the builder and kept `0600` beside the base; every
boot of the base is unlocked by driving it in over the guest's serial socket
(`helpers/vmtest/serial_console.py`), which also tees the console into the
run's log and names a stall at the prompt (`failure.stage: boot`, the console
excerpt inline) rather than reporting a timeout. That needs `plymouth.enable=0`
on the kernel line, so the base boots without `rhgb quiet`.

`vmtest run desktop-fresh-install` boots an overlay with a local VNC display,
unlocks it, and hands `run.bash` to a session runner that the kickstart's GDM
autologin launches through a GNOME autostart entry: the provisioning run
therefore executes **inside the real session**, inheriting its environment.
When `run.bash` returns, the run does what it tells a user to do — reboots the
guest (a harness step in the transcript), unlocks it again and waits for the
autologin session to be back on seat0 — because GNOME only loads the
extensions the play installed when a new session starts. The guest checks then
speak to that session's GNOME Shell (a local, active Wayland session; the
session bus; every extension the repo deploys `State: ACTIVE`).
The run collects the session environment and its diff against a transient
user unit, and a `virsh screenshot` of the framebuffer, as evidence only. The
response lists the divergences from a real install: `luks-unlock-automated`,
`plymouth-disabled`, `gdm-autologin-enabled-by-harness`,
`session-runner-autostart`, plus the throwaway vault password and the lab key.

### The consumer install scenario

`desktop-consumer-install` (Plan 00228) proves the install for someone who does not write
code. Its manifest entry says `audience: consumer` (the default is `developer`), which
only a desktop scenario with no `run_env` and no `host_only` may say. `./run.bash --consumer` refuses headless, so the CLI does not hand it to the session runner: it waits
for the autologin session, clones the public repository over HTTPS and pins it at the run's
commit (run.bash's own `git pull --ff-only` then changes nothing), and runs `~/run.bash --consumer` at a terminal the guest's sshd allocates (`ssh -tt`), with the session's bus
and display variables. The driver (`src-go/internal/vmtest/attend.go`) answers each
question when its prompt appears: at the optional-app menu, the numbers of the scenario's
`optional_plays` (found by the label the menu gives each play; a pick the menu does not
offer ends the run as a fail), Enter on the re-run, and nothing else. `optional_plays` is
allowed only on a consumer scenario; a headless one uses `RUN_BASH_OPTIONAL_PLAYBOOKS` in
`run_env`. A
password or GitHub credential prompt ends the run at once as a fail. A question it does
not know (the output stops at a line ending in `:`, `?`, `]`, `)` or `>`) ends the run as a
fail once nothing more is printed for 60 seconds, and the transcript quotes its last lines;
a long silent step after a finished line is not affected. It then runs
`~/Projects/fedora-desktop/run.bash` again, as the update a consumer runs, keeping its
output in `/var/lib/vmtest/rerun.log`, and reboots. The checker,
`guest-acceptance-desktop-consumer-install.bash`, asserts no SSH key and no `gh` login, an
HTTPS origin, no NOPASSWD block from this repo, the everyday apps and Go present, the
developer tools absent, speech-to-text set up (the panel extension ACTIVE, faster-whisper
importable, its commands installed) with `post-processing-offered` false, and every `PLAY RECAP` of the second run `changed=0 failed=0`.
The response adds the divergences `run-bash-attended-over-ssh-terminal`,
`checkout-pinned-by-harness` and `lab-sudoers-nopasswd` (the lab user's own passwordless
sudo, so no password is ever asked).

### The installed-ccy scenario

`desktop-ccy-consistency` (Plan 00287) proves what the install left of ccy, with no Claude
login and no session. It provisions the desktop base like `desktop-fresh-install` (the main
playbook includes `play-claude-yolo.yml`, so the guest installs the pinned ccy release and the
play builds the image), with no reboot. `guest-acceptance-desktop-ccy-consistency.bash` then
asserts that `/var/local/claude-yolo/claude-yolo` is an executable ELF, `claude-yolo.bash`
parses, every lib the pin names (`ccy_libs`) and the checkout record are in place,
`claude-yolo --version` prints the tag in `files/usr/local/share/ccy/ccy-release.pin` and
`--help` runs, that the Dockerfile's `claude-yolo-version` label equals the launcher's
`REQUIRED_CONTAINER_VERSION`, and that `claude-yolo:latest` exists, carries that version, the
pinned release tag (`ccy-version`), the installed Dockerfile's hash and the release's source
commit as labels, and runs `/bin/true` with no network. The checkout's own
ccy tree is not judged: hosts install ccy from the pinned release. The scenario is
bridge-reachable. It does not cover Lightning's start check (Plan 00276's `start-check.bash`
runs on the host): the installed Lightning is a Qt and Rust flatpak build that takes a long time (hundreds of build steps),
and a throwaway guest would repeat it every run.

### The negative scenarios

Three scenarios exist to go red on purpose, so the harness is known to be able
to fail. Each must produce `verdict: fail` at stage `provision`:

| Scenario                         | What it sets                                          | What it proves                                      |
| -------------------------------- | ----------------------------------------------------- | --------------------------------------------------- |
| `server-main-playbook-fails`     | `RUN_BASH_PROVISIONING_PROFILE=not-a-profile`         | a failed play in `playbook-main.yml` propagates out |
| `server-optional-playbook-fails` | `RUN_BASH_OPTIONAL_PLAYBOOKS=play-nvidia.yml`         | a failed optional play propagates out               |
| `server-optional-play-missing`   | `RUN_BASH_OPTIONAL_PLAYBOOKS=play-does-not-exist.yml` | argument validation refuses before anything runs    |

A scenario's `run_env` in the manifest is a closed allowlist of `run.bash`'s
non-secret knobs; nothing secret-bearing can be set from a scenario.

### Scenarios that need a second boot

`reboot_before_checks: true` in the manifest reboots the guest between
`run.bash` and the checker. It is the **scenario's** decision — the profile
supplies only the mechanics of getting the guest back, a LUKS prompt and an
autologin session for a desktop, plain SSH for a server. A desktop-profile
scenario must state it either way: being judged before or after a fresh session
decides what its checks can see at all, and both answers look like a run that
worked.

A scenario that has to set something up before that boot ships
`guest-prepare-<scenario-id>.bash` beside its checker. The fixture runs in the
guest, declares **no** checks — the transcript allows exactly one planned count
— and records what it saw for the checker to judge afterwards. A non-zero exit
aborts the run: a half-applied fixture leaves the checker judging a guest nobody
set up. `qa-vmtest-manifest.bash` refuses a fixture whose scenario does not
declare the reboot, since the harness would deploy it and never run it.

| Scenario                           | Second boot for                                                                              |
| ---------------------------------- | -------------------------------------------------------------------------------------------- |
| `desktop-fresh-install`            | GNOME loads extensions at session start, so the shell that installed them never sees them    |
| `server-host-health-kernel-change` | a status document collected under one kernel, read by a login shell running a different one  |
| `desktop-consumer-install`         | the restart the consumer install asks for at its end, so the machine is judged as it is used |

`server-host-health-kernel-change` is Plan 00109's server drift-reporting route
end to end. Its fixture collects a status document on a clean guest, captures
what a login shell says (nothing, if the route is right), makes a unit fail so
the boot-scoped section has a finding, collects again, then installs a second
kernel and points the next boot at it. On the far side the checker asserts the
report names the boot mismatch, presents the previous boot's fault as *not
checked* rather than as a current one, and that an `scp` through the guest's own
`sshd` still completes now that the report has something to say. This is the one
claim a host run cannot make on demand: it needs a kernel update to arrive
first, where a guest can simply be given one.

The plan's `acceptance.bash` runs all six scenarios in turn (the four server
fast legs, `server-full-provision` and `desktop-fresh-install`) and asserts
each verdict.

### `server-github-token` — the one scenario with a real credential

Every other scenario runs `RUN_BASH_GITHUB_ACCOUNTS=none`, so no PAT and no SSH
passphrase ever exists in the guest. That makes the "no secret bytes" and
"nothing was left behind" criteria vacuous there: a green grep passes because
the thing it searches for was never supplied. `server-github-token` supplies
both, and then asserts they are gone.

It is **`host_only`**, so it is absent from the bridge allowlist and a
sandboxed agent cannot name it. Three independent gates enforce that: the
watcher rejects an id that is not on the allowlist; `bridge_run` refuses a
`host_only` scenario read from the manifest, before dispatch, failing closed if
the manifest cannot be read; and the host CLI requires credential options the
bridge's hardcoded argv cannot carry.

```bash
vmtest run server-github-token \
  --github-account <throwaway-gh-user> \
  --github-token-file /run/secrets/gh-token \
  --github-ssh-passphrase-file /run/secrets/ssh-pass
```

Use a **dedicated throwaway GitHub account**, never a real one. The PAT needs
every scope in `vars/github-required-scopes.yml`; that list already covers the
login-key upload the run makes. Both files must be `0600`
or `0400` and non-empty; the CLI refuses otherwise, since a secret that cannot
be read cannot be redacted from the transcript afterwards either. Revoke the
PAT when the run is done.

Secrets travel by `scp` into guest `tmpfs` and are named to `run.bash` by
**path**, never by value — so they are absent from the guest's argv and from
cloud-init `user-data`, which the metadata service would serve forever.

Its checker is `guest-acceptance-server-github-token.bash`, not the shared
server one, whose `github_accounts: {}` assertion is definitionally false when
an identity is configured. To check that no secret bytes survived, the checker
has to know the bytes: the host hands them back in a `0600` needles file, the
checker reads them and unlinks it before its first scan, and a needles file
still present at the end fails the run.

Artefacts stay **off the shared mount**, under
`~/.local/share/vmtest/runs/<run-id>/`. Before the run is judged, the
transcript and console log are redacted and then re-verified against the
supplied secrets; a residual match aborts rather than publishing.

## Asking the lab from inside the sandbox

A CCY container cannot reach the hypervisor, and must not be able to run
anything on the host. The bridge is a file spool inside the bind-mounted
checkout, watched by a `systemd --user` path unit on the host; the container
writes a request, the host answers with a signed response, and nothing else
crosses.

```bash
./scripts/vmtest-request.bash list-scenarios
./scripts/vmtest-request.bash run-scenario server-fast-provision
./scripts/vmtest-request.bash run-scenario server-fast-provision --timeout 5400
```

Exit `0` only on a finished `pass`. Every other outcome is a distinct non-zero
code with its reason on stderr: `1` fail, `2` error (with the stage), `3`
rejected (with the check that refused it), `4` no answer at all, `5` bridge not
running (stale or absent heartbeat), `6` bridge wedged (a unit is failed or the
path unit is not active; the remedy line is printed), `7` the host run process
died mid-run, `8` the response was malformed or its shape unknown, `64` usage. The requester reads the heartbeat **before** it
writes, so a dead bridge is reported as dead, never as a timeout.

### Verbs

Five verbs and nothing else. `run-scenario <id>` (the id must be on the
**deployed** allowlist), `list-scenarios`, `lab-status`, `refresh-base server|desktop|all`, `abort-run`. Of these, `lab-status` and `abort-run` are
in the verb set but not yet implemented by the run scope, so the shipped
policy denies them (a request is rejected by policy, never answered "not
implemented"); `refresh-base` ships allowed, so an agent whose run is refused for a stale base can ask for the rebuild. A hardcoded deny list (`exec`, `shell`,
`bash`, `run`, `eval`, `ansible`, …) is checked before the verb set. No verb
takes a path, a command or free text; `run-scenario`'s argument must match
`^[a-z][a-z0-9_-]*$` **and** be in the allowlist the playbook rendered.

The host policy, `~/.config/vmtest-bridge/<slug>/policy`, holds one
`MODE_<verb>=auto|deny` line per verb. A missing file, a missing line or an
unrecognised value is `deny`. `refresh-base` ships allowed; set
`vm_test_bridge_modes` for the host to change the defaults and re-run the
play.

### The spool

```
untracked/vmtest-bridge/
├── tmp/          the container stages a request here, then renames it into requests/
├── requests/     <UTC stamp>-<verb>-<16 hex nonce>.json   e.g. 20260913T114500Z-run-scenario-0123456789abcdef.json
├── processing/   claimed by the watcher (atomic rename) before it is answered
├── responses/    <request name>.response.json — signed by the host
├── archive/      <run-id>/{transcript.log,response.json,console.log} for a run
├── quarantine/   every refused request file, never deleted silently
└── diagnostics/  bridge-heartbeat.json, written every minute by the timer
```

A request body is exactly `{"verb": …, "argument": … | null, "nonce": …}`, with
the nonce equal to the one in the file name. The watcher judges the bytes it
read once, not the file, so swapping the file after the read changes nothing.
Every directory is reached by a component-wise no-follow walk and pinned as a
descriptor: a spool directory replaced by a symlink is **refused** (logged off
the mount, nothing written anywhere), which is a different outcome from a
request being **rejected** (answered, and the file quarantined).

### The response

```json
{
  "schema": 1,
  "request": "20260913T114500Z-run-scenario-0123456789abcdef.json",
  "verb": "run-scenario",
  "argument": "server-fast-provision",
  "state": "accepted | running | finished | rejected",
  "verdict": null,
  "run_id": "20260913T114500Z-server-fast-provision",
  "accepted_at": "…", "started_at": null, "heartbeat_at": "…", "finished_at": null,
  "checks": { "planned": 13, "total": null, "passed": null, "failed": null, "skipped": null },
  "failure": null,
  "evidence": { "transcript": "untracked/vmtest-bridge/archive/<run-id>/transcript.log", "base": { "kind": "fast", "name": "server-fast-44" } },
  "signature": { "alg": "hmac-sha256", "nonce": "0123456789abcdef", "value": "…" }
}
```

`verdict` stays `null` until `state` is `finished`, so a reader that skips the
state check gets a falsy value. `accepted` is written **before** the run is
dispatched and `rejected` for every refusal, so silence is never an outcome;
`heartbeat_at` is refreshed every minute while running, so a run whose host
process died is detectable. `failure.stage` names where a non-pass happened:
`freshness | allowlist | base | clone | boot | ssh | provision | assert | collect | harness | aborted`.

`harness` means the lab itself is wrong, not the product: a guest checker or fixture sent into
the guest is not the copy the commit under test carries (the lab was not redeployed since the
commit changed it). The run is refused before anything boots when the host can see it, and
fails before the script runs otherwise; the reason names both hashes. Re-run
`play-vm-test-lab.yml` on the host. A passing run's `evidence.acceptance_script_sha256` is the
hash of the checker that judged it.

The signature is an HMAC over the body **and the request nonce**, keyed by
`~/.config/vmtest-bridge/<slug>/response.key`, which never leaves the host.
The container therefore cannot verify it and does not pretend to; the
requester says so and prints the host command:

```bash
vmtest verify <run-id>     # on the host: VMTEST-VERIFY <run-id> signature=ok|bad …
```

The off-mount audit log, `~/.local/state/vmtest-bridge/<slug>/service.log`, is
the verdict of record; both tools print its path.

### Liveness and the remedy

`diagnostics/bridge-heartbeat.json` carries the wall clock, both units'
`ActiveState`/`Result`, the run in flight and the remedy as a literal string.
A failed unit is **reported, not repaired**: a limit that was hit is a defect
worth seeing. Rate limiting is the watcher's (ten answers per minute, the
eleventh is answered `rejected: rate-limited`), because systemd's own limits
put a unit into `failed` silently. If the heartbeat says wedged, run the line
it prints:

```bash
systemctl --user reset-failed vmtest-bridge@<slug>.path vmtest-bridge@<slug>.service && systemctl --user start vmtest-bridge@<slug>.path
```

The plan's `selftest-bridge.bash` and `selftest-liveness.bash` exercise every
rejection path, the hostile-spool refusal, the rate limit and the wedged
report against the live bridge, and clean up after themselves.

## Has upstream moved?

The freshness probe answers that directly, from any checkout with network
access:

```bash
python3 -c 'import json, sys, yaml; json.dump(yaml.safe_load(open("vars/vm-test-scenarios.yml")), sys.stdout)' > /tmp/manifest.json
python3 -m helpers.vmtest.probe_upstream --fedora-version 44 --arch "$(uname -m)" --manifest /tmp/manifest.json
```

It prints one marker per fact:

```
VMTEST-FRESHNESS-COMPOSE-ID Fedora-44-20260422.1
VMTEST-FRESHNESS-REVISION 1789172543
VMTEST-FRESHNESS-BODHI F44 current
VMTEST-FRESHNESS-TREE Everything build_timestamp=1776865868
VMTEST-FRESHNESS-TREE-CHECKSUM Everything images/install.img c2571f26…
VMTEST-FRESHNESS-ARTEFACT desktop-44 Fedora-Workstation-Live-44-1.7.x86_64.iso 1620295f… label=44-1.7
VMTEST-FRESHNESS-DONE unreadable=0
```

Two facts drive two different decisions and are never pooled:

- the **artefact identity** (compose label, artefact hashes, and the install
  tree's installer hashes for an Anaconda base) answers "is the base built from
  the currently published media?" and drives a **reinstall**;
- the **package revision** (the updates repo's `repomd.xml` `<revision>`)
  answers "are the packages on top of it current?" and drives a **refresh**.

A signal that cannot be read prints `VMTEST-FRESHNESS-UNREADABLE` with the URL
and the error, the rest still print, and the exit status is non-zero. The
policy never substitutes a guess: an unreadable identity blocks the lab, and an
unreadable revision falls back to a time-to-live backstop with the verdict
stamped `degraded`.

For a GA release the identity signals are correctly inert (the F44 install tree
has not moved since compose), so the reinstall trigger fires on a Fedora version
change or the rebuild backstop, and the check's value is proving that the media
and the branch still agree.

## Keeping a base fresh without a refresh boot

Every run performs the product's own package upgrade on its overlay, and the
transcript records whether that transaction changed anything and which
updates revision the **guest** saw. Judged against the revision the probe read
from the canonical host, the run's `evidence.refresh.state` is one of:

| State        | Meaning                                                                                      | What happens                                                           |
| ------------ | -------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| `current`    | the guest had caught up with the probe and the upgrade changed nothing                       | a **passing** run advances `base.json` to that revision; no extra boot |
| `stale`      | the guest had caught up and the upgrade changed packages                                     | the run says so; refresh with `vmtest refresh-base <base-key>`         |
| `incomplete` | the guest's mirror was behind the probe, so nothing was checked against the current revision | nothing is certified; the base stays as it was                         |
| `unknown`    | the transcript did not carry the upgrade result or a revision                                | nothing is certified                                                   |

A refresh is a rebuild from the published artefacts: a fast base is re-imported
from its image (minutes), a full base is reinstalled from its verified media
(the same Anaconda run as `build-base`). The overlay of a provisioned run is
never flattened into a base: a base is a fresh install plus updates, and a
provisioned system is not one.

## Nightly report and retention

`vmtest-nightly.timer` runs `vmtest nightly` at 03:30: a deep freshness report,
then the retention sweep. Neither rebuilds anything.

```bash
vmtest freshness-status          # one probe; one line per built base into ~/.local/share/vmtest/freshness-status.txt
vmtest freshness-status --deep   # the same, re-hashing every base disk against its record (the nightly form)
vmtest sweep                     # apply the retention policy; every eviction goes to ~/.local/share/vmtest/retention.log
vmtest prune-runs                # dry run: each run's overlay that may go, its size and why, the bases, the total
vmtest prune-runs --yes          # remove those overlays (logged to retention.log first); --older-than DAYS, default 7
```

A run checks a base's size and mtime against its record before booting it and
refuses a mismatch; only the deep pass reads the whole disk and compares the
hash, so the status line says which (`integrity=quick|deep`).

`freshness-status` exits with the worst verdict it found, so a base that needs
a rebuild shows up as the nightly unit failing in `systemctl --user list-units --failed`, not as an unattended rebuild on a workstation. The
sweep never removes a run directory: a run's transcript, console,
`response.json` and signature are small, and they are the evidence plans cite.
Nothing in vmtest removes a run directory; delete one yourself when it is no
longer wanted. The sweep removes only disk images. A passing run past the newest ten loses its
overlay (`*.qcow2`) if it still holds one (a pass's teardown normally removes
it), printed as `VMTEST-EVICTED run-overlay <run-id> <files>`; a run that did
not pass is left for `prune-runs` (its overlay and console are the diagnosis).
A leftover fast-base build directory loses its disk and keeps its console log
(`VMTEST-EVICTED build-disk <name> <files>`); a desktop one is kept whole. A
removal that fails stops the sweep, naming what it had removed. It bounds `quarantine/` and
`responses/` on the shared mount to their newest two hundred entries, through
the same pinned descriptors the watcher uses.

A kept run's overlay can be up to the 20 GiB guest disk, so kept runs fill the
disk. `prune-runs` removes only the overlays (`runs/<run-id>/*.qcow2`), never a
run's logs, response or check results, and never a base: an overlay may go once
its run passed, a later run of the same scenario passed, or it is older than
seven days. A run whose guest libvirt still lists, or that holds its
`run.lock` (taken from the moment its directory exists to the end of its
teardown), is reported live and left. The nightly timer does not prune; a run
that fails says how big an overlay it kept and that `prune-runs` removes it.

Before anything else, `vmtest run` refuses when the lab's filesystem has less
than 22 GiB free (a 20 GiB guest disk and a 2 GiB margin), as does `vmtest member-up`, which boots the same overlay, and a base build
(`build-base`, or `ensure-base` and `refresh-base` when they build) less than
26 GiB (the same and 4 GiB of install media); the refusal names both figures
and what `vmtest prune-runs` would free. Later, before every run and every base
build, the CLI also refuses when the disk cannot carry the step by the base's
own size (an overlay may grow to the base's size; a rebuild holds two bases
until the rename; two gigabytes of headroom on top) or when the guest's RAM
exceeds three quarters of the host's. It never cleans up and continues.

## The manifest

`vars/vm-test-scenarios.yml` is the single tracked source. Each base declares
its kind (`fast` is imported from a published Cloud image and never runs
Anaconda; `full` is an Anaconda install), its one install tree, the published
artefacts it is built from (selected by `releases.json`'s structured fields plus
a filename prefix and suffix, never a full filename that embeds a compose label),
and its guest sizing. Each scenario names the base it requires, and a request
whose base is absent is an error, never a substitution. Base names carry the
Fedora version from `vars/fedora-version.yml`, e.g. `server-fast-44`.

Edit it and run `./scripts/qa-all.bash`; the manifest gate rejects unknown keys,
orphan bases, ids the bridge could never accept, and a skip cap that would let a
run pass having asserted nothing.
