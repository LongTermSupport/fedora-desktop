package kit

import (
	"cmp"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
)

// ScanUsesAtEverySpelling is ScanUses over every spelling of root: the cleaned path and, when it
// differs, the path with its links resolved, because a process may name a kit by either. root must
// be absolute and must resolve. The uses are merged without duplicates, by pid then kit.
func ScanUsesAtEverySpelling(proc fs.FS, root string) ([]Use, error) {
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("the kit root %q must be an absolute path", root)
	}
	clean := filepath.Clean(root)
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return nil, fmt.Errorf("resolving the kit root %s: %w", clean, err)
	}
	spellings := []string{clean}
	if resolved != clean {
		spellings = append(spellings, resolved)
	}
	var all []Use
	for _, s := range spellings {
		uses, err := ScanUses(proc, s)
		if err != nil {
			return nil, err
		}
		all = append(all, uses...)
	}
	slices.SortFunc(all, func(a, b Use) int {
		return cmp.Or(cmp.Compare(a.PID, b.PID), cmp.Compare(a.Kit, b.Kit))
	})
	return slices.Compact(all), nil
}
