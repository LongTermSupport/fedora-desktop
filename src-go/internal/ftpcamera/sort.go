package ftpcamera

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

// The media taxonomy, mirroring the photo library: extension to class (E18, E20).
var mediaClass = map[string]string{extJPG: classPhoto, extJPEG: classPhoto, extARW: classPhoto, "mp4": "video", "mov": "video"}

// classPhoto is the media class whose date is the shutter press (E20).
const classPhoto = "photo"

const (
	photoDir = "photos"
	videoDir = "videos"
)

func classDir(class string) string {
	if class == classPhoto {
		return photoDir
	}
	return videoDir
}

// typeDir is the extension upper-cased, ARW being RAW (E21).
func typeDir(ext string) string {
	if t := strings.ToUpper(ext); t != "ARW" {
		return t
	}
	return "RAW"
}

func extOf(path string) string { return strings.TrimPrefix(filepath.Ext(path), ".") }

// classOf is a file's media class, "" for anything else.
func classOf(path string) string { return mediaClass[strings.ToLower(extOf(path))] }

// exifDate is the capture date as YYYY/MM/DD, "" when the file has none (E20), and how the run
// ended when it failed. exiftool exits 0 for a file with none of the tags; a date it printed
// before failing is still the file's.
func (c *cli) exifDate(ctx context.Context, path, class string) (string, error) {
	tags := []string{"-CreateDate", "-MediaCreateDate"}
	if class == classPhoto {
		tags = []string{"-DateTimeOriginal", "-CreateDate"}
	}
	args := append(append([]string{exifShort, "-d", "%Y/%m/%d"}, tags...), path)
	res, err := c.env.Runner.Run(ctx, execx.Cmd{Name: exiftoolBin, Args: args})
	for line := range strings.SplitSeq(string(res.Stdout), "\n") {
		if strings.TrimSpace(line) != "" {
			return line, err
		}
	}
	return "", err
}

// noteDate says how exiftool failed on name's date, whether or not it printed one first.
func (c *cli) noteDate(name string, err error) {
	c.err.f("  note: the EXIF date of %s was not read properly: %v\n", name, err)
}

// sizeText is a file's size in bytes, or "?" when it is gone, or "? (reason)" when it cannot be
// looked at.
func sizeText(path string) string {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "?"
	}
	if err != nil {
		return "? (" + err.Error() + ")"
	}
	return strconv.FormatInt(info.Size(), 10)
}

// isRegular is whether path is a regular file now (an arrival the camera's retry already moved
// is not). A path that cannot be looked at is the error, which is not "no".
func isRegular(path string) (bool, error) {
	info, found, err := lookAt(path)
	if err != nil || !found {
		return false, err
	}
	return info.Mode().IsRegular(), nil
}

// isDir is whether path is a directory; a path that cannot be looked at is the error.
func isDir(path string) (bool, error) {
	info, found, err := lookAt(path)
	if err != nil || !found {
		return false, err
	}
	return info.IsDir(), nil
}

// needUpload refuses a run whose upload directory is not there, or cannot be looked at.
func (c *cli) needUpload() error {
	ok, err := isDir(c.upload)
	if err != nil {
		return c.failErr("%v", err)
	}
	if !ok {
		return c.failErr("Upload directory not found: %s", c.upload)
	}
	return nil
}

// lookAt is path's info and whether anything is there (a name above it being a file is
// nothing there); the error when it cannot be looked at.
func lookAt(path string) (info fs.FileInfo, found bool, err error) {
	info, err = os.Stat(path)
	if fsx.Absent(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("%s cannot be looked at: %w", path, err)
	}
	return info, true, nil
}

// collision is a move refused because the library already holds a file of the same name
// (E21, B24): identical when its bytes are the upload's (a camera re-send), else a different
// shot under a recycled number.
type collision struct {
	rel       string
	identical bool
}

func (e *collision) Error() string {
	if e.identical {
		return "already in the library as " + e.rel
	}
	return e.rel + " is a different file of the same name"
}

// compareChunk is how much of each file the duplicate check holds at once.
const compareChunk = 64 * 1024

// sameBytes is whether two files hold the same bytes: different sizes are not, and equal
// sizes are compared a chunk at a time, so a large video is never read whole.
func sameBytes(a, b string) (bool, error) {
	fa, err := os.Open(a)
	if err != nil {
		return false, fmt.Errorf("open %s: %w", a, err)
	}
	defer closeQuietly(fa)
	fb, err := os.Open(b)
	if err != nil {
		return false, fmt.Errorf("open %s: %w", b, err)
	}
	defer closeQuietly(fb)
	ia, err := fa.Stat()
	if err != nil {
		return false, fmt.Errorf("read %s: %w", a, err)
	}
	ib, err := fb.Stat()
	if err != nil {
		return false, fmt.Errorf("read %s: %w", b, err)
	}
	if ia.Size() != ib.Size() {
		return false, nil
	}
	same, err := sameReaders(fa, fb)
	if err != nil {
		return false, fmt.Errorf("compare %s with %s: %w", a, b, err)
	}
	return same, nil
}

// sameReaders is whether a and b yield the same bytes, read a chunk at a time.
func sameReaders(a, b io.Reader) (bool, error) {
	ba, bb := make([]byte, compareChunk), make([]byte, compareChunk)
	for {
		na, errA := io.ReadFull(a, ba)
		if errA != nil && !errors.Is(errA, io.EOF) && !errors.Is(errA, io.ErrUnexpectedEOF) {
			return false, errA
		}
		nb, errB := io.ReadFull(b, bb)
		if errB != nil && !errors.Is(errB, io.EOF) && !errors.Is(errB, io.ErrUnexpectedEOF) {
			return false, errB
		}
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return false, nil
		}
		if na < compareChunk {
			return true, nil
		}
	}
}

// moveAsRoot files path into dest, as root (E21). A file of the same name already there is
// never replaced (B24): the move is refused with a *collision.
func (c *cli) moveAsRoot(ctx context.Context, path, dest string) error {
	target := filepath.Join(dest, filepath.Base(path))
	if _, statErr := os.Lstat(target); statErr == nil {
		same, err := sameBytes(path, target)
		if err != nil {
			return err
		}
		return &collision{rel: c.rel(target), identical: same}
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return fmt.Errorf("check %s: %w", c.rel(target), statErr)
	}
	if err := c.asRoot(ctx, "mkdir", "-p", dest); err != nil {
		return err
	}
	return c.asRoot(ctx, "mv", path, dest+"/")
}

// sweepEmptyDirs removes the directories left empty under the upload directory (E22).
func (c *cli) sweepEmptyDirs(ctx context.Context) error {
	res, err := c.rootCapture(ctx, "find", c.upload, "-mindepth", "1", "-type", "d", "-empty", "-delete")
	if err != nil {
		return c.failErr("could not remove the empty directories under %s: %s", c.upload, failureText(res, err))
	}
	return nil
}

// failureText is what a failed command said, or the error when it said nothing.
func failureText(res execx.Result, err error) string {
	if s := strings.TrimSpace(string(res.Stderr)); s != "" {
		return s
	}
	return err.Error()
}

type sortTally struct{ moved, skipped, truncated, dups, refused int }

// errRefused is a pass that completed with files refused for a name already in the library
// (E21): reported, exit 1, but not a pass that stopped.
var errRefused = errors.New("files refused for a name already in the library")

// sortPass sorts the upload root (E17-E22).
func (c *cli) sortPass(ctx context.Context) error {
	if err := c.needUpload(); err != nil {
		return err
	}
	if err := c.needOnPath(exiftoolBin, "exiftool not found — run play-photography.yml first"); err != nil {
		return err
	}
	c.out.f("%sSorting uploads by EXIF date...%s\n", c.out.b, c.out.n)
	entries, err := os.ReadDir(c.upload)
	if err != nil {
		return c.failErr("could not read %s: %v", c.upload, err)
	}
	var tally sortTally
	for _, e := range entries {
		if !e.Type().IsRegular() || classOf(e.Name()) == "" {
			continue
		}
		if err := c.sortListed(ctx, filepath.Join(c.upload, e.Name()), &tally); err != nil {
			return err
		}
	}
	if err := c.sweepEmptyDirs(ctx); err != nil {
		return err
	}
	o := c.out
	o.f("\n")
	if tally.truncated > 0 {
		o.f("%s%s%d file(s) were TRUNCATED in transfer and left in place.%s\n", o.r, o.b, tally.truncated, o.n)
		o.f("  These are fragments, not photos — the link dropped the data\n")
		o.f("  connection mid-transfer and the FTP server could not tell that\n")
		o.f("  from a normal end-of-file. They were NOT added to the library.\n\n")
		c.warnWeakLink(fmt.Sprintf("%d file(s) arrived truncated during this session", tally.truncated))
	}
	o.f("%sSort complete:%s %s%d%s moved, %s%d%s skipped", o.b, o.n, o.c, tally.moved, o.n, o.c, tally.skipped, o.n)
	if tally.dups > 0 {
		o.f(", %s%d%s duplicate(s)", o.c, tally.dups, o.n)
	}
	if tally.refused > 0 {
		o.f(", %s%d%s refused", o.r, tally.refused, o.n)
	}
	o.f("\n")
	if tally.refused > 0 {
		c.err.f("ERROR: %d file(s) left in place: a different file of the same name is already in the library — rename the upload, then sort again\n", tally.refused)
		return errRefused
	}
	return nil
}

func (c *cli) sortListed(ctx context.Context, path string, tally *sortTally) error {
	name := filepath.Base(path)
	v, why := completeness(ctx, c.env.Runner, c.onPath, path)
	if v == truncated {
		c.err.f("  %spartial%s  %s  (truncated at %s bytes — left in place)%s\n", c.err.r, c.err.n, name, sizeText(path), checkFailure(why))
		tally.truncated++
		return nil
	}
	if why != nil {
		c.err.f("  note: %s could not be checked for completeness: %v\n", name, why)
	}
	class := classOf(path)
	date, dateErr := c.exifDate(ctx, path, class)
	reason := "no EXIF date"
	if dateErr != nil {
		c.noteDate(name, dateErr)
		reason = "EXIF date not read"
	}
	if date == "" {
		c.out.f("  %sskip%s  %s  (%s)\n", c.out.y, c.out.n, name, reason)
		tally.skipped++
		return nil
	}
	rel := classDir(class) + "/" + date + "/" + typeDir(extOf(path))
	err := c.moveAsRoot(ctx, path, filepath.Join(c.upload, rel))
	if taken, ok := errors.AsType[*collision](err); ok && taken != nil {
		if taken.identical {
			c.out.f("  %sdup%s  %s  (%s — left in place)\n", c.out.y, c.out.n, name, taken.Error())
			tally.dups++
			return nil
		}
		c.err.f("  %sfail%s  %s  (%s — left in place)\n", c.err.r, c.err.n, name, taken.Error())
		tally.refused++
		return nil
	}
	if err != nil {
		return c.failErr("could not move %s: %v", name, err)
	}
	c.out.f("  %smove%s  %s  → %s/\n", c.out.g, c.out.n, name, rel)
	tally.moved++
	return nil
}
