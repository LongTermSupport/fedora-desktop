"""Fixture for .semgrep/statvfs-size.yml (the gate's self-test).

Each "ruleid" line marks the line below it as the start of a finding; each "ok" line marks the
line below it as clean.
"""

import os


def wrong(path):
    st = os.statvfs(path)
    # ruleid: statvfs-block-size
    free = st.f_bavail * st.f_bsize
    # ruleid: statvfs-block-size
    total = st.f_bsize * st.f_blocks
    # ruleid: statvfs-block-size
    kib = os.statvfs(path).f_bfree * 4096 // 1024
    # ruleid: statvfs-block-size
    decimal = st.f_bavail * 1000
    # ruleid: statvfs-block-size
    as_bytes = st.f_bavail // 1024
    # ruleid: statvfs-block-size
    shifted = st.f_blocks << 12
    count = st.f_bavail
    # ruleid: statvfs-block-size
    held = count * st.f_bsize
    return free, total, kib, decimal, as_bytes, shifted, held


def sized_by(st, block_size):
    # ruleid: statvfs-block-size
    return st.f_bavail * block_size


def right(path):
    st = os.statvfs(path)
    # ok: statvfs-block-size
    free = st.f_bavail * st.f_frsize
    # ok: statvfs-block-size
    total = st.f_frsize * st.f_blocks
    # ok: statvfs-block-size
    kib = st.f_bavail * st.f_frsize // 1024
    # ok: statvfs-block-size
    share = st.f_bavail / st.f_blocks
    # ok: statvfs-block-size
    used = (st.f_blocks - st.f_bfree) * 100 // st.f_blocks
    # ok: statvfs-block-size
    half = st.f_bfree // 2
    size = st.f_frsize
    # ok: statvfs-block-size
    held = st.f_bavail * size
    # ok: statvfs-block-size
    buffer = bytearray(st.f_bsize)
    return free, total, kib, share, used, half, held, buffer


def right_alone(path):
    st = os.statvfs(path)
    # ok: statvfs-block-size
    return st.f_bavail * st.f_frsize // 1024


def right_share(path):
    st = os.statvfs(path)
    # ok: statvfs-block-size
    return (st.f_blocks - st.f_bavail) * 100 // st.f_blocks
