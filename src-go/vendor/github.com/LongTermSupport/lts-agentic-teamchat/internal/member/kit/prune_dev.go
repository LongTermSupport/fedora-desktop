package kit

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// deviceOf is the device number of the file system path is on; tests replace it.
var deviceOf = func(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("looking at %s: %w", path, err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("no device number for %s on this system", path)
	}
	return st.Dev, nil
}

// sameDevice is nil when the kit directory and everything below it are on the root's device: a
// mount point inside a kit is never removed through.
func sameDevice(root, kit string) error {
	want, err := deviceOf(root)
	if err != nil {
		return err
	}
	return filepath.WalkDir(kit, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		dev, err := deviceOf(path)
		if err != nil {
			return err
		}
		if dev != want {
			return fmt.Errorf("%s is on another device than the kit root %s (a mount point)", path, root)
		}
		return nil
	})
}
