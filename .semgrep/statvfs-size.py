"""Fixture for .semgrep/statvfs-size.yml (the gate's self-test).

Each "ruleid" line marks the line below it as the start of a finding; each "ok" line marks the
line below it as clean.
"""

import operator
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


def other_spellings(path):
    st = os.statvfs(path)
    free = st.f_bavail
    # ruleid: statvfs-block-size
    free *= st.f_bsize
    total = st.f_blocks
    # ruleid: statvfs-block-size
    total <<= 12
    # ruleid: statvfs-block-size
    named = getattr(st, "f_bavail") * st.f_bsize
    # ruleid: statvfs-block-size
    indexed = st[4] * st[0]
    # ruleid: statvfs-block-size
    direct = os.statvfs(path)[2] * 4096
    return free, total, named, indexed, direct


def held_spellings(path):
    st = os.statvfs(path)
    by_index = st[4]
    by_getattr = getattr(st, "f_bfree")
    # ruleid: statvfs-block-size
    one = by_index * st.f_bsize
    # ruleid: statvfs-block-size
    two = by_getattr * 4096
    # ok: statvfs-block-size
    three = by_index * st.f_frsize
    return one, two, three


def right_spellings(path):
    st = os.statvfs(path)
    free = st.f_bavail
    # ok: statvfs-block-size
    free *= st.f_frsize
    # ok: statvfs-block-size
    named = getattr(st, "f_bavail") * getattr(st, "f_frsize")
    # ok: statvfs-block-size
    indexed = st[4] * st[1]
    # ok: statvfs-block-size
    share = st[4] / st[2]
    sizes = [512, 4096]
    # ok: statvfs-block-size
    unrelated = sizes[1] * 4096
    return free, named, indexed, share, unrelated


def unpacked(path):
    _, frsize, blocks, *_ = os.statvfs(path)
    # ruleid: statvfs-block-size
    wrong = blocks * 4096
    # ok: statvfs-block-size
    right = blocks * frsize
    return wrong, right


def unpacked_from_name(path):
    st = os.statvfs(path)
    bsize, frsize, blocks, bfree, bavail = st[:5]
    # ruleid: statvfs-block-size
    wrong = bavail * bsize
    # ok: statvfs-block-size
    right = bavail * frsize
    # ok: statvfs-block-size
    share = bavail / blocks
    return wrong, right, share


def walrus(path):
    st = os.statvfs(path)
    if (n := st.f_bavail) > 0:
        # ruleid: statvfs-block-size
        return n * st.f_bsize
    return 0


def by_function(path):
    st = os.statvfs(path)
    # ruleid: statvfs-block-size
    one = operator.mul(st.f_bavail, st.f_bsize)
    # ruleid: statvfs-block-size
    two = st.f_bfree.__mul__(4096)
    # ok: statvfs-block-size
    three = operator.mul(st.f_bavail, st.f_frsize)
    count = st.f_bfree
    # ruleid: statvfs-block-size
    four = operator.imul(count, 4096)
    # ruleid: statvfs-block-size
    five = int.__mul__(count, st.f_bsize)
    return one, two, three, four, five


def unpacked_size_renamed(path):
    _, frsize, blocks, *_ = os.statvfs(path)
    size = frsize
    # ok: statvfs-block-size
    return blocks * size


def more_than_one_name(path):
    # A value followed through more than one name is beyond this rule (the one wider rule Plan
    # 00290 referred): these lines record what it gets wrong there.
    _, frsize, blocks, *_ = os.statvfs(path)
    size = frsize
    other = size
    # todook: statvfs-block-size
    one = blocks * other
    scaled = frsize * 1
    # todook: statvfs-block-size
    two = blocks * scaled
    count = blocks
    held = count
    # todoruleid: statvfs-block-size
    three = held * 4096
    return one, two, three


def between(path):
    st = os.statvfs(path)
    size = st.f_frsize
    # ruleid: statvfs-block-size
    wrong = st.f_bfree * st.f_bsize
    # ok: statvfs-block-size
    right = st.f_bavail * size
    return wrong, right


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
