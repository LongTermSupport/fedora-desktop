"""agents.slice's memory caps, worked from the machine's RAM and what it must keep.

Pure logic, no I/O. agents.slice holds every ccy and ccc container, and its MemoryMax is
also each container's default cap (the launcher reads it), so this one number sizes both.

The default keeps a reserve outside the slice: 16 GiB on a desktop, where GNOME Shell and
the owner's apps run beside the agents, and 2 GiB on a server, where only the system does.
`provisioning_profile` (environment/localhost/group_vars/desktop.yml) says which one a
machine is; a host sets its own reserve in place of the profile's with
ccy_agents_slice_reserve_mb. Where the RAM less that reserve is under 4 GiB, the cap is 4 GiB, or three
quarters of the RAM where that is less: one working container needs 4 GiB, and the host
still keeps a quarter. So the default never shrinks as the RAM grows.

A host running other work outside the slice (a database, LXC containers) declares it as an
extra reserve, which comes off the default, the fallback included. An explicit override
wins over everything. The play refuses a cap under the launcher's floor or over the RAM.
"""

from __future__ import annotations

from typing import NamedTuple

GIB_MB = 1024
RESERVE_MB = {"desktop": 16 * GIB_MB, "server": 2 * GIB_MB}
FALLBACK_MB = 4 * GIB_MB
THROTTLE_GAP_MB = GIB_MB


class Limits(NamedTuple):
    max_mb: int
    high_mb: int


def reserve_mb(profile: str, host_reserve_mb: int | None = None) -> int:
    """The MiB kept outside the slice: the host's own reserve when set, else its profile's."""
    if profile not in RESERVE_MB:
        raise ValueError(f"provisioning profile {profile!r} is neither 'desktop' nor 'server'")
    if host_reserve_mb is None:
        return RESERVE_MB[profile]
    if host_reserve_mb < 0:
        raise ValueError(f"ccy_agents_slice_reserve_mb is {host_reserve_mb}, not a MiB count")
    return host_reserve_mb


def high_mb(max_mb: int) -> int:
    """MemoryHigh: 1 GiB below the max, or a quarter below on a slice under 4 GiB."""
    return max_mb - min(THROTTLE_GAP_MB, max_mb // 4)


def default_max_mb(
    ram_mb: int, profile: str, extra_reserve_mb: int = 0, host_reserve_mb: int | None = None
) -> int:
    if ram_mb <= 0:
        raise ValueError(f"RAM of {ram_mb} MiB is not a machine's")
    if extra_reserve_mb < 0:
        raise ValueError(f"ccy_agents_slice_extra_reserve_mb is {extra_reserve_mb}, not a MiB count")
    fallback = min(ram_mb * 3 // 4, FALLBACK_MB)
    return max(ram_mb - reserve_mb(profile, host_reserve_mb), fallback) - extra_reserve_mb


def slice_limits(
    ram_mb: int,
    profile: str,
    extra_reserve_mb: int = 0,
    override_mb: int | None = None,
    reserve_mb: int | None = None,
) -> Limits:
    """MemoryMax and MemoryHigh in MiB: the override when one is set, else the default.

    `reserve_mb` is the host's own reserve (ccy_agents_slice_reserve_mb), in place of the
    profile's; None keeps the profile's.
    """
    if override_mb is not None:
        max_mb = override_mb
    else:
        max_mb = default_max_mb(ram_mb, profile, extra_reserve_mb, reserve_mb)
    return Limits(max_mb, high_mb(max_mb))
