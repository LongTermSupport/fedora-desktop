package fsx

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
)

// ErrNotPlain is a name in an untrusted directory that is not what the caller opens: a link, a
// FIFO, a device, or a file swapped between the check of the name and the open.
var ErrNotPlain = errors.New("not a plain file or directory")

// notPlainError is ErrNotPlain with the name and what was found there.
type notPlainError struct{ msg string }

func (e *notPlainError) Error() string        { return e.msg }
func (e *notPlainError) Is(target error) bool { return target == ErrNotPlain }

// OpenRegularIn opens name, a regular file under root, for reading, refusing anything else there
// (ErrNotPlain); absent is fs.ErrNotExist. root is a directory another party writes, such as a
// checkout a container writes, so the name may change at any moment: the open is O_NONBLOCK (a
// FIFO's open would otherwise wait for a writer for ever, rule project_root_read_blocks), and
// what is judged is the file opened, which must be the one the name's Lstat saw (an os.Root
// follows a link inside it at the last name).
func OpenRegularIn(root *os.Root, name string) (*os.File, error) {
	return openIn(root, name, 0, "regular file", fs.FileMode.IsRegular)
}

// OpenDirIn is OpenRegularIn for a directory.
func OpenDirIn(root *os.Root, name string) (*os.File, error) {
	return openIn(root, name, syscall.O_DIRECTORY, "directory", fs.FileMode.IsDir)
}

func openIn(root *os.Root, name string, flag int, wanted string, want func(fs.FileMode) bool) (*os.File, error) {
	named, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !want(named.Mode()) {
		return nil, &notPlainError{fmt.Sprintf("%s/%s is a %s, not a %s", root.Name(), name, typeName(named.Mode()), wanted)}
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|flag, 0)
	if errors.Is(err, syscall.ENOTDIR) {
		return nil, &notPlainError{fmt.Sprintf("%s/%s changed while it was opened, so it is not read", root.Name(), name)}
	}
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	if !want(opened.Mode()) || !os.SameFile(named, opened) {
		return nil, errors.Join(&notPlainError{fmt.Sprintf("%s/%s changed while it was opened, so it is not read", root.Name(), name)}, f.Close())
	}
	return f, nil
}

// typeName is what a refusal calls a file's type.
func typeName(m fs.FileMode) string {
	switch {
	case m&fs.ModeSymlink != 0:
		return "link"
	case m&fs.ModeNamedPipe != 0:
		return "FIFO"
	case m.IsDir():
		return "directory"
	case m.IsRegular():
		return "regular file"
	}
	return "special file (" + m.Type().String() + ")"
}

// ReadRegularIn is the bytes of name, a regular file under root, opened by OpenRegularIn.
func ReadRegularIn(root *os.Root, name string) (data []byte, err error) {
	f, err := OpenRegularIn(root, name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return io.ReadAll(f)
}
