package checkoutfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
)

// The rest of what the host launcher does to its checkout's files by name (Plan 00266 review
// finding 10): each through an os.Root of the checkout, so a link a container put at the name is
// acted on as the link it is, and a linked directory that leaves the checkout is refused by the
// root, never followed.
//
//   - C4. RemoveFile removes a file, or a link as a link; absent is no error, a directory is
//     refused.
//   - C5. RemoveTree removes a directory and everything under it; a link inside it, or at it, is
//     removed as a link.
//   - C6. RemoveEmptyDir removes an empty directory; a link, a file or a directory with entries is
//     an error.
//   - C7. CountDirs is how many directories a directory holds, links not counted; absent is 0, a
//     link at the name is refused.
//   - C8. PrivateModes clears group and other permission bits on every file and directory under a
//     directory, links neither followed nor changed; a link at the name is refused.

// RemoveFile is C4.
func RemoveFile(checkout, rel string) error {
	return inRoot(checkout, rel, func(root *os.Root, rel string) error {
		info, err := root.Lstat(rel)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case info.IsDir():
			return errors.New("is a directory, not a file; remove it")
		}
		return root.Remove(rel)
	})
}

// RemoveTree is C5.
func RemoveTree(checkout, rel string) error {
	return inRoot(checkout, rel, func(root *os.Root, rel string) error {
		return root.RemoveAll(rel)
	})
}

// RemoveEmptyDir is C6.
func RemoveEmptyDir(checkout, rel string) error {
	return inRoot(checkout, rel, func(root *os.Root, rel string) error {
		info, err := root.Lstat(rel)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("is not a directory (%s)", info.Mode().Type())
		}
		return root.Remove(rel)
	})
}

// CountDirs is C7.
func CountDirs(checkout, rel string) (n int, err error) {
	err = inRoot(checkout, rel, func(root *os.Root, rel string) error {
		entries, err := readDirNoLink(root, rel)
		for _, entry := range entries {
			if entry.IsDir() {
				n++
			}
		}
		return err
	})
	return n, err
}

// PrivateModes is C8: the number of files and directories changed.
func PrivateModes(checkout, rel string) (n int, err error) {
	err = inRoot(checkout, rel, func(root *os.Root, rel string) error {
		if _, err := readDirNoLink(root, rel); err != nil {
			return err
		}
		if _, err := root.Lstat(rel); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fs.WalkDir(root.FS(), rel, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || (!entry.IsDir() && !entry.Type().IsRegular()) {
				return err
			}
			info, err := entry.Info()
			if err != nil || info.Mode()&0o077 == 0 {
				return err
			}
			n++
			return root.Chmod(name, info.Mode()&(fs.ModePerm|fs.ModeSetuid|fs.ModeSticky)&^0o077)
		})
	})
	return n, err
}

// readDirNoLink is rel's entries: none when absent, an error when a link or anything but a
// directory is at rel.
func readDirNoLink(root *os.Root, rel string) ([]fs.DirEntry, error) {
	info, err := root.Lstat(rel)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case info.Mode()&fs.ModeSymlink != 0:
		return nil, errors.New("is a link, which a container session can put there; ccy acts on it only as a plain directory, so remove the link")
	case !info.IsDir():
		return nil, fmt.Errorf("is not a directory (%s)", info.Mode().Type())
	}
	return fs.ReadDir(root.FS(), rel)
}

// inRoot runs act on rel through an os.Root of checkout, its error naming the checkout file.
func inRoot(checkout, rel string, act func(root *os.Root, rel string) error) (err error) {
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return err
	}
	defer closeRoot(root, &err)
	rel = path.Clean(rel)
	if err := act(root, rel); err != nil {
		return fmt.Errorf("%s/%s: %w", checkout, rel, err)
	}
	return nil
}
