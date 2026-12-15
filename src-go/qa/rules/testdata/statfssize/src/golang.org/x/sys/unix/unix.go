// Package unix stands in for golang.org/x/sys/unix: its Statfs_t has the same block fields.
package unix

type Statfs_t struct {
	Bsize  int64
	Frsize int64
	Blocks uint64
	Bfree  uint64
	Bavail uint64
}

func Statfs(path string, st *Statfs_t) error { return nil }
