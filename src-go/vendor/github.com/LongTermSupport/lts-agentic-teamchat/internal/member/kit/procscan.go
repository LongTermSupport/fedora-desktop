package kit

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// procReadCap is the most of one /proc file ScanUses reads; a longer file is an error.
const procReadCap = 1 << 20

// ScanUses finds the running processes that name a kit of the kit root: a process whose environment
// value, command-line word, working directory, executable or open file is a kit's directory or a
// path below it, wherever in the word the kit root sits. proc is a /proc tree. A process
// that exits while it is read is skipped, since its absence is the answer; any other failure to look
// fails the whole scan, because a scan that could not look must not read as "nothing uses it".
func ScanUses(proc fs.FS, root string) ([]Use, error) {
	entries, err := fs.ReadDir(proc, ".")
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	var uses []Use
	for _, e := range entries {
		pid, convErr := strconv.Atoi(e.Name())
		if convErr != nil || pid < 0 {
			continue
		}
		kits, gone, scanErr := kitsOfProcess(proc, e.Name(), root)
		if scanErr != nil {
			return nil, scanErr
		}
		if gone {
			continue
		}
		for k := range kits {
			uses = append(uses, Use{PID: pid, Kit: k})
		}
	}
	slices.SortFunc(uses, func(a, b Use) int {
		return cmp.Or(cmp.Compare(a.PID, b.PID), cmp.Compare(a.Kit, b.Kit))
	})
	return uses, nil
}

// kitsOfProcess is the kits of root that process pid's environment and command line name; gone
// when the process exited while it was read.
func kitsOfProcess(proc fs.FS, pid, root string) (kits map[string]bool, gone bool, err error) {
	kits = map[string]bool{}
	for _, file := range []string{"environ", "cmdline"} {
		data, readErr := readCapped(proc, pid+"/"+file)
		if isGone(readErr) {
			return nil, true, nil
		}
		if readErr != nil {
			return nil, false, readErr
		}
		kitsIn(root, string(data), kits)
	}
	if linkErr := linkKits(proc, pid, root, kits); linkErr != nil {
		return nil, false, linkErr
	}
	return kits, false, nil
}

// isGone reports an error that says the process or file is no longer there.
func isGone(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}

// linkKits adds the kits named by the process's cwd, exe and open files. A link that is gone
// contributes nothing; one that cannot be read is an error.
func linkKits(proc fs.FS, pid, root string, kits map[string]bool) error {
	for _, name := range []string{"cwd", "exe"} {
		if err := linkKit(proc, pid+"/"+name, root, kits); err != nil {
			return err
		}
	}
	dir := pid + "/fd"
	fds, err := fs.ReadDir(proc, dir)
	if isGone(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", dir, err)
	}
	for _, fd := range fds {
		if err := linkKit(proc, dir+"/"+fd.Name(), root, kits); err != nil {
			return err
		}
	}
	return nil
}

// linkKit adds the kit that the symlink name points into, if any.
func linkKit(proc fs.FS, name, root string, kits map[string]bool) error {
	target, err := fs.ReadLink(proc, name)
	if isGone(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if rest, ok := strings.CutPrefix(strings.TrimSuffix(target, " (deleted)"), root+"/"); ok {
		if k, ok := kitElement(rest); ok {
			kits[k] = true
		}
	}
	return nil
}

// readCapped reads a file of the proc tree, and errors, naming it, when it is longer than the cap.
func readCapped(proc fs.FS, name string) ([]byte, error) {
	f, err := proc.Open(name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(f, procReadCap+1))
	closeErr := f.Close()
	if readErr != nil {
		return nil, fmt.Errorf("read %s: %w", name, readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close %s: %w", name, closeErr)
	}
	if len(data) > procReadCap {
		return nil, fmt.Errorf("read %s: longer than %d bytes", name, procReadCap)
	}
	return data, nil
}

// kitsIn adds every kit that data names: each place root+"/" occurs, however it is embedded in a
// word or a list, names the element after it.
func kitsIn(root, data string, kits map[string]bool) {
	needle := root + "/"
	for {
		_, rest, found := strings.Cut(data, needle)
		if !found {
			return
		}
		if k, ok := kitElement(skipSameDirSegments(rest)); ok {
			kits[k] = true
		}
		data = rest
	}
}

// skipSameDirSegments drops the leading '/' and "./" segments of rest, which are the same
// directory to the kernel: root//digest and root/./digest name root/digest. A ".." is not skipped.
func skipSameDirSegments(rest string) string {
	for {
		if r, ok := strings.CutPrefix(rest, "/"); ok {
			rest = r
		} else if r, ok := strings.CutPrefix(rest, "./"); ok {
			rest = r
		} else {
			return rest
		}
	}
}

// kitElement is the digest kit that begins rest, the text after root+"/": its leading run of digest
// characters, whatever follows it (a '/', a quote, a space, "&&"), so a kit named at the end of a
// shell string or of quoted text is still named. Text that does not begin with a digest names no
// kit: the current link and a kit being assembled ("<digest>.assembling") are not digest kits.
func kitElement(rest string) (string, bool) {
	n := 0
	for n < len(rest) && n < maxDigestLen && isHexLower(rest[n]) {
		n++
	}
	if _, err := paths.ParseDigest(rest[:n]); err != nil {
		return "", false
	}
	if strings.HasPrefix(rest[n:], ".assembling") {
		return "", false
	}
	return rest[:n], true
}

// maxDigestLen is the longest a digest is (SHA-256, in hex).
const maxDigestLen = 64

// isHexLower is whether c is a lowercase hex digit, the characters of a digest.
func isHexLower(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' }
