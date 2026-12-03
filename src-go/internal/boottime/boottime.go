// Package boottime is the one reader of when this boot began: the btime line of the kernel's
// stat file (/proc/stat), in Unix seconds.
//
//   - B1: the answer is the btime line's value.
//   - B2: a file that cannot be read, has no btime line, or a btime that is not a positive whole
//     number is an error naming the file; no boot time is ever guessed.
package boottime

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Kernel is the kernel's stat file.
const Kernel = "/proc/stat"

// ReadMS is Read in Unix milliseconds, the unit of a seat's hold time (since_ms).
func ReadMS(path string) (int64, error) {
	start, err := Read(path)
	return start * 1000, err
}

// Read is the boot's start, in Unix seconds, from the stat file at path.
func Read(path string) (int64, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return 0, fmt.Errorf("the boot time: %w", err)
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if value, found := strings.CutPrefix(line, "btime "); found {
			start, convErr := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if convErr != nil || start <= 0 {
				return 0, fmt.Errorf("the boot time: btime %q in %s is not a time", value, path)
			}
			return start, nil
		}
	}
	return 0, fmt.Errorf("the boot time: %s has no btime line", path)
}
