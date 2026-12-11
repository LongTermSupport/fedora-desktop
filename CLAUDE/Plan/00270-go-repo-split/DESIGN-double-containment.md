# Plan 00270 design: ccy in an LXC seat (issue #441)

Design only. The build is Phase 5 of [PLAN.md](PLAN.md), after the ccy repository exists.
This replaces the earlier "contained mode" design. That name is dropped: it implied the
podman sessions are not contained, which is wrong, and a mode that is only the LXC
wrapper's containment is not one ccy is responsible for.

## The owner's direction (9 Dec, verbatim)

> ok - that is not a good name. It implies the other mode is not contained which is clearly
> wrong / for LXC containers, i think we can : - run podman in the LXC for double containment
> \- I think we should explore this - use cc mode and then its clear its not contained, but is
> relying on the LXC wrapper for containment - the LXC being something it is not responsible
> for / calling it contained is very confusing

> I know for a fact docker works inside LXC as I use it a lot

## The two options

**A. Double containment.** A seat is an LXC container that runs rootless podman, and ccy runs
in it normally and unchanged: podman starts the session container, the network policy,
supervisor, registry and restore are the ccy code that runs on a host today. The LXC is a
second wall around the first.

**B. Plain cc mode.** ccy starts Claude Code directly in the LXC with no podman. ccy provides
no sandbox; the LXC wrapper is the only one, and the mode is named so that is plain
(proposed flag: `--lxc-wrapped`, never a word that says "contained").

Option A is explored first. B is the fallback when A cannot meet a requirement below.

## Option A: rootless podman inside an LXC seat

What changes is the LXC seat's configuration, not ccy. Seats are privileged containers today
(`docs/agent-bus-lxc-members.md` documents that a seat with an `lxc.idmap` is refused), so the agent user is an ordinary, non-root account
in a container whose root is the host's root. The session runs one level further in, as the
mapped user of a rootless podman container.

### What the LXC needs (each item is host-proved, not assumed)

| Need                      | Setting / content                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | Why                                                                                                     |
| ------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| Nesting                   | the nesting keys written into the seat's config: `lxc.mount.auto = proc:rw sys:rw cgroup:rw` (relaxes the LXC's confinement enough for a nested runtime to mount; it makes `/proc` and `/sys` writable inside the seat, which is a real loosening for a privileged seat and part of what the host proof must show is acceptable), plus the `/dev/fuse` device and mount for fuse-overlayfs. LXC's `nesting.conf` include is not used: it sets an AppArmor profile that a Fedora LXC built without AppArmor refuses to start with. On an SELinux host, confirm the label the container runs under allows it. | podman mounts and creates namespaces inside the container                                               |
| User namespaces           | `user.max_user_namespaces` above 0 (the Docker-in-LXC play already asserts it); the agent user in the template has an `/etc/subuid` and `/etc/subgid` range                                                                                                                                                                                                                                                                                                                                                                                                                                                 | rootless podman maps its container users onto that range                                                |
| subuid range and the host | the container is privileged, so its uids are the host's uids: pick a range **no host account's range overlaps**. A nested uid that equals a host uid is a host uid.                                                                                                                                                                                                                                                                                                                                                                                                                                         | an overlap would let nested root own a host user's files                                                |
| `newuidmap` / `newgidmap` | the setuid helpers (shadow-utils) in the template; the inventory manifest names them                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | rootless podman cannot map more than one id without them                                                |
| Storage driver            | native overlay (kernel supports it in a user namespace); `fuse-overlayfs` with `/dev/fuse` (a device rule and a bind of the node) as the fallback. The container's rootfs must support xattrs: a rootfs that is itself an overlay filesystem needs the fallback or another backing.                                                                                                                                                                                                                                                                                                                         | the image store needs a copy-on-write driver                                                            |
| cgroup delegation         | cgroup v2: the container's systemd delegates `cpu`, `memory` and `pids` to the agent user's slice (`Delegate=` on `user@.service`, default); the LXC gives the container its own cgroup subtree                                                                                                                                                                                                                                                                                                                                                                                                             | ccy sets memory and pids limits on the session container; limits that cannot be set must fail, not skip |
| Rootless networking       | `pasta` (or `slirp4netns`, which also needs `/dev/net/tun`), and `netavark` for named networks                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | the session container's network                                                                         |
| Lingering                 | `loginctl enable-linger` for the agent user, set by the seat's play                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | the user manager, tmux and the restore unit must run with nobody logged in                              |

How our LXC plays would set it (none of this exists yet: three LXC plays exist,
`play-lxc-install-config.yml`, `play-lxcfreeze.yml` and `play-docker-in-lxc-support.yml`, and
none writes a nesting include): the host-side LXC config play would write the
`nesting.conf` include and the device rule into the seat's config; the seat's provisioning (the agent-bus install path)
creates the subuid and subgid range, installs the inventory, and enables lingering. Every
step is a play task; none is a manual change in a running container.

### The network policy

ccy's policy does not run inside the session container. It runs beside it and writes nft rules
into the container's network namespace through `podman unshare nsenter -t <pid> -n nft -f -`,
then reads the rules back and refuses to start if they are not what it wrote
(`internal/netpolicy`). Nested, the same call runs in the LXC against the inner container's
namespace, as the agent user, so it holds if three things hold: `nft` is in the template, the
kernel's `nf_tables` is available to the LXC, and the unshare reaches the inner namespace's
owning user namespace. The host proof checks all three. If any fails, ccy refuses to start
(it already does when `nft` is missing).

The host can add an **outer** layer: an nftables table the host-side LXC play writes on the
seat's veth, which every nested packet must also cross. It is optional defence in depth, not a
replacement: the inner policy stays authoritative for what the session may reach, and the
outer table stops a nested root from lifting it. Two tables must not drift: both are
generated from the one allow-list.

### What already works unchanged, and so needs no design

- **"Already contained" proof.** The old design needed three checks (kernel, namespaces, a
  host-vouched read-only mount) to be sure yolo is never switched on for a plain host. Under
  A the session runs in a podman container exactly as on a host, so yolo's switch is the
  one ccy has today and there is nothing new to prove.
- **The launcher seam** (`podman` or `contained`): not needed. ccy has one runner.
- **Supervisor, hooks daemon, registry, restore, teams and seat verbs:** the shared code runs
  as on a host. The seat verbs reach the seat through `lxc-attach` (the second transport
  `teams/lxcsession` already provides); once there, they run the same `ccy-sessions` verbs.
- **Tool inventory:** the Dockerfile still builds the session image, so the LXC template
  needs only podman, `nft`, shadow-utils' helpers and the ccy launcher's own needs.

### Restore order

1. The host's `lxc@<name>.service` starts the container (Plan 00266 Task C.2).
2. The container's systemd starts the agent user's manager (lingering).
3. The user's restore unit reads the registry in the user's home and starts each session
   container by conversation id (#431).

The host never restores inside the seat: it checks the seat came back and reports it if not.
Rootless containers do not come back by themselves after a boot, so step 3 is ccy's, as it is
on a host.

### Risks, named

- **Privileged container.** Under A the agent user is not root in the container, and the
  session is a further level in. A privileged LXC is weaker than an unprivileged one; A does
  not change that, and an unprivileged seat (an `lxc.idmap`) stays out of scope.
- **Overlay on overlay.** A rootfs on an overlay filesystem cannot host native overlay.
- **Nested limits.** A cgroup limit set in the inner container is bounded by the LXC's own.
- **Docker, not asked for.** The owner knows Docker works in an LXC; Plan 00127 (dormant)
  recorded that it did not on this host and was never triaged. A is about podman, which is
  ccy's engine, so Docker is not needed here, but the proof below also tells Plan 00127 what
  the host does.

## Option B: plain cc mode, relying on the LXC

ccy starts Claude Code in the LXC with no podman. ccy provides no sandbox, so the seat is
only as contained as its LXC. Because yolo (permissions skipped) must never switch on for a
plain host, B keeps the proof of the old design: it requires **all** of the kernel's container
marker, the non-identity uid map, and a host-written read-only mount whose content names the
container; with no environment variable or flag able to skip a check. A failed proof refuses
with the check and what it read. B needs the launcher seam, the proof, and a second set of
tests, and the supervisor, network policy and restore are all re-worked for a session that
is not a podman container. The network policy can only be the host-side veth table.

## Comparison

|                  | A: podman in the LXC                             | B: plain cc mode                                                 |
| ---------------- | ------------------------------------------------ | ---------------------------------------------------------------- |
| Code in ccy      | none new: ccy runs unchanged                     | a launcher seam, a proof, a second runner, a second network path |
| Isolation        | two walls (podman, LXC)                          | one wall (the LXC)                                               |
| Yolo safety      | the existing podman switch                       | a new proof that must never be wrong                             |
| Network policy   | ccy's own, plus an optional host table           | the host table only                                              |
| Provisioning     | more LXC config (the table above)                | less                                                             |
| Failure mode     | the seat's config is wrong: ccy refuses to start | the proof is wrong: yolo on a wall that is not there             |
| Needs host proof | yes (the table's items)                          | yes (the proof, the veth table)                                  |

## Recommendation

A, provided the host proof passes every row of the table. A moves the work out of ccy and
into LXC provisioning, which is where the needed facts live, and it removes the part of the
old design that could fail dangerously (the proof that switches yolo on). B is kept only if
a row of the table cannot be met, and then it is named for what it is.

## The host proof

A throwaway LXC that runs ccy: created with the config above, an agent user with a subuid
range, ccy installed, then `ccy` started in it, checking in order: podman runs a container;
the storage driver is the intended one; the memory and pids limits are applied; the network
policy's read-back matches and an address in a refused range cannot be reached while an
allow-listed one answers; the restore unit resumes a session after the container restarts.
It is queued in `meta-deploy.list` for the laptop host seat to run; I do not run it.

## Migration and what changes for podman-based ccy users

Unchanged from the earlier design except where it names the proof or the seam (both gone under
A): throwaway seat first, the five declared seats next, the running seat last with its
conversation id and identity carried across (#431), rollback per seat by setting the seat's
declaration back and running `meta-deploy.bash`. Podman-based ccy users see nothing change.
