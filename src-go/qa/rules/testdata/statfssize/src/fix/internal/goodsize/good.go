package goodsize

import (
	"math"
	"math/big"
	"math/bits"
	"syscall"

	"golang.org/x/sys/unix"
)

// The wide forms, sized by the fragment size, and a big ratio of two counts.
func bigFree(st *syscall.Statfs_t) *big.Int {
	return new(big.Int).Mul(new(big.Int).SetUint64(st.Bavail), big.NewInt(st.Frsize))
}

func bigShare(st *syscall.Statfs_t) *big.Int {
	return new(big.Int).Quo(new(big.Int).SetUint64(st.Bavail), new(big.Int).SetUint64(st.Blocks))
}

func wideFree(st *syscall.Statfs_t) (uint64, uint64) {
	return bits.Mul64(st.Bavail, uint64(st.Frsize))
}

// The forms of internal/diskspace and internal/vmtest: sized by the fragment size.
func free(st *syscall.Statfs_t) (uint64, uint64) {
	size := uint64(st.Frsize)
	return st.Blocks * size, st.Bavail * size
}

func freeKB(st *syscall.Statfs_t) uint64 {
	return st.Bavail * uint64(st.Frsize) / 1024
}

func freeOf(st *syscall.Statfs_t) int64 {
	blocks := int64(st.Bavail)
	if blocks > math.MaxInt64/st.Frsize {
		return math.MaxInt64
	}
	return blocks * st.Frsize
}

// A ratio of two counts has no unit, so no size enters it.
func usedPercent(st *syscall.Statfs_t) uint64 {
	return (st.Blocks - st.Bavail) * 100 / st.Blocks
}

func half(st *syscall.Statfs_t) uint64 {
	return st.Bfree / 2
}

// Bsize is the right number for an I/O buffer.
func buffer(st *syscall.Statfs_t) []byte {
	return make([]byte, st.Bsize)
}

// A file's own block count (stat, not statfs) is in 512-byte units.
func fileBytes(info *syscall.Stat_t) int64 {
	return info.Blocks * 512
}

func xsysUnix(st *unix.Statfs_t) uint64 {
	return st.Blocks * uint64(st.Frsize)
}
