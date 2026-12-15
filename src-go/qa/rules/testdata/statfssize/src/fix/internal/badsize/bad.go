package badsize

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// freeKB is the defect of issue #657, as it stood in internal/wsi.
func freeKB(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize) / 1024, nil // want `project_statfs_block_size`
}

func reversed(st *syscall.Statfs_t) uint64 {
	return uint64(st.Bsize) * st.Bavail // want `project_statfs_block_size`
}

func sizeInVariable(st *syscall.Statfs_t) uint64 {
	size := uint64(st.Bsize)
	return st.Blocks * size // want `project_statfs_block_size`
}

func countInVariable(st *syscall.Statfs_t) uint64 {
	free := st.Bfree
	return free * 4096 // want `project_statfs_block_size`
}

func decimalUnit(st *syscall.Statfs_t) uint64 {
	return st.Bavail * 1000 // want `project_statfs_block_size`
}

func countAsBytes(st *syscall.Statfs_t) uint64 {
	return st.Bavail / 1024 // want `project_statfs_block_size`
}

func shifted(st *syscall.Statfs_t) uint64 {
	return st.Bavail << 12 // want `project_statfs_block_size`
}

func compound(st *syscall.Statfs_t) uint64 {
	n := st.Bavail
	n *= uint64(st.Bsize) // want `project_statfs_block_size`
	return n
}

func sizePassedIn(st *syscall.Statfs_t, blockSize uint64) uint64 {
	return st.Bavail * blockSize // want `project_statfs_block_size`
}

func xsysUnix(st *unix.Statfs_t) uint64 {
	return st.Blocks * uint64(st.Bsize) // want `project_statfs_block_size`
}
