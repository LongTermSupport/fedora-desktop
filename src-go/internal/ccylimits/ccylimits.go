// Package ccylimits is the limit set every container ccy runs is started with, the Go copy of
// files/var/local/claude-yolo/lib/container-limits.bash (TestTheLibrarysValues holds the two
// together): the ccy launcher's Go front and ccc use it. Why each limit, and its overrides:
// docs/ccy.md, "Container limits".
//
//   - L1. The pids limit: CCY_PIDS_LIMIT, a whole number from 256 to 32768, else 16384.
//   - L2. The memory limit: CCY_MEMORY_MAX (bytes, or a number with k, m or g); else the
//     slice's MemoryMax, so a lone container may fill the slice and the one host_vars setting
//     the play writes it from (SliceSetting) sets both, for every launch path, the restore
//     unit's included. A slice unit with no MemoryMax=<n>M is refused naming the play (the
//     slice would cap nothing). A cap under the 2 GiB floor is raised to it and one over the
//     machine's RAM used as it is, each with a warning naming its setting (Limits.Warning):
//     the slice still caps every container together, so neither is unsafe to launch, and a
//     ballooning VM's RAM moves under a fixed cap (issue #524); a MemTotal that cannot be read
//     skips only the check against the RAM, with its warning. It cannot be turned off. --memory-reservation is 2 GiB below, or half the cap
//     where that is less: on cgroup v2 crun writes it to memory.low, a reclaim protection and
//     not a throttle, which inside agents.slice (no MemoryLow of its own) protects nothing; the
//     throttle is the slice's MemoryHigh.
//   - L3. The slice: every container runs in the user unit agents.slice, which caps all of them
//     together; a host without its unit file is refused, naming the play that installs it.
package ccylimits

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
)

// The bounds, held to the library's by TestTheLibrarysValues.
const (
	PidsEnv     = "CCY_PIDS_LIMIT"
	PidsDefault = 16384
	PidsMin     = 256
	PidsMax     = 32768

	MemoryEnv = "CCY_MEMORY_MAX"
	// FloorMiB is the smallest cap a container may have: room for a session on a 4 GiB host.
	FloorMiB = 2048
	// SoftGapMiB is how far below the cap --memory-reservation (memory.low) is, at most.
	SoftGapMiB = 2048

	// Slice is the user slice every ccy container runs in.
	Slice = "agents.slice"
	// Play installs the slice's unit.
	Play = "playbooks/imports/play-claude-yolo.yml"
	// SliceSetting is the host_vars setting the play writes the slice's MemoryMax from.
	SliceSetting = "ccy_agents_slice_memory_max_mb"
)

const (
	kibPerMiB = 1024
	kibPerGiB = 1024 * 1024
	bytesKiB  = 1024
)

var (
	pidsForm   = regexp.MustCompile(`^[1-9][0-9]{0,4}$`)
	memoryForm = regexp.MustCompile(`^([1-9][0-9]{0,11})([bkmgBKMG]?)$`)
	// sliceMaxForm is the MemoryMax line the play's agents.slice template writes.
	sliceMaxForm = regexp.MustCompile(`^MemoryMax=([1-9][0-9]{0,8})M$`)
)

// Limits is one settled limit set.
type Limits struct {
	Pids      string
	MemoryMiB int
	// Warning is a limit used though it is out of its bounds, for stderr; "" for none.
	Warning string
}

// Refused is a limit the library refuses, with its reason and, when a call failed, its cause.
type Refused struct {
	Why   string
	Cause error
}

func (r *Refused) Error() string { return r.Why }

// Unwrap is the failed call behind the refusal, if any.
func (r *Refused) Unwrap() error { return r.Cause }

// Run is `run --rm` with the whole limit set, then flags: the argv of every container ccy runs.
func (l Limits) Run(flags ...string) []string {
	return append([]string{
		"run", "--rm", "--cgroup-parent", Slice, "--pids-limit", l.Pids,
		"--memory", strconv.Itoa(l.MemoryMiB) + "m",
		"--memory-reservation", strconv.Itoa(l.MemoryMiB-min(SoftGapMiB, l.MemoryMiB/2)) + "m",
	}, flags...)
}

// Pids is L1: the pids limit value settles to, and false where the library refuses it.
func Pids(value string) (string, bool) {
	if value == "" {
		return strconv.Itoa(PidsDefault), true
	}
	if !pidsForm.MatchString(value) {
		return "", false
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < PidsMin || n > PidsMax {
		return "", false
	}
	return value, true
}

// MemoryMiB is L2: the cap in MiB for the override (empty for none) on a machine whose
// /proc/meminfo is meminfo and whose agents.slice unit is slice, and a warning for stderr ("" for
// none). A cap over the RAM is used as it is (it caps nothing until the RAM grows, as a
// ballooning VM's does), and one under the floor is raised to it; each is warned of, never
// refused, since the slice still caps every container together (issue #524).
func MemoryMiB(override string, meminfo, slice []byte) (int, string, error) {
	total, ok := memTotalKiB(meminfo)
	mib, warning, err := memoryMiB(override, total, slice)
	if ok || err != nil {
		return mib, warning, err
	}
	return mib, strings.TrimSpace(noMemTotal + " " + warning), nil
}

// noMemTotal is the warning for a machine whose RAM is not known: the cap is still set (issue
// #524), only its check against the RAM is skipped.
const noMemTotal = "could not read MemTotal from /proc/meminfo, so a container's memory cap is not checked against this machine's RAM; the agents slice still caps every container together."

// memoryMiB is MemoryMiB for a machine of totalKiB of RAM, 0 for not known.
func memoryMiB(override string, total int, slice []byte) (int, string, error) {
	if override == "" {
		return sliceMaxMiB(slice, total)
	}
	m := memoryForm.FindStringSubmatch(override)
	if m == nil {
		return 0, "", &Refused{Why: fmt.Sprintf("%s=%s is not a memory cap: bytes, or a number with k, m or g, from %dm to %s; it cannot be turned off (docs/ccy.md, \"Container limits\")",
			MemoryEnv, override, FloorMiB, ramText(total))}
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, "", &Refused{Why: fmt.Sprintf("%s=%s is not a number: %v", MemoryEnv, override, err)}
	}
	var kib int
	switch m[2] {
	case "", "b", "B":
		kib = n / bytesKiB
	case "k", "K":
		kib = n
	case "m", "M":
		kib = n * kibPerMiB
	default:
		kib = n * kibPerGiB
	}
	mib, warning := bounded(kib/kibPerMiB, total, MemoryEnv+"="+override, "Set "+MemoryEnv+" within them, or unset it")
	return mib, warning, nil
}

// bounded is mib held to the floor, and the warning when it is under the floor or over the
// machine's totalKiB of RAM (0 for not known: then only the floor is checked); what names the
// value and fix how to set it within the bounds.
func bounded(mib, totalKiB int, what, fix string) (int, string) {
	if mib >= FloorMiB && (totalKiB == 0 || mib*kibPerMiB <= totalKiB) {
		return mib, ""
	}
	warning := fmt.Sprintf("%s is %d MiB, outside a container's memory cap's bounds: from the %d MiB floor to %s. ",
		what, mib, FloorMiB, ramText(totalKiB))
	if mib < FloorMiB {
		warning += fmt.Sprintf("Each container is capped at the %d MiB floor instead", FloorMiB)
		mib = FloorMiB
	} else {
		warning += "It is used as it is: a cap over the RAM caps nothing until the RAM grows (a VM's RAM can move)"
	}
	return mib, warning + ". " + fix + " (docs/ccy.md, \"Container limits\")"
}

// sliceMaxMiB is the slice unit's MemoryMax in MiB, the last line in the play's form (systemd
// reads the last), held to the floor, and a warning where it is under the floor or over the
// machine's totalKiB of RAM.
func sliceMaxMiB(slice []byte, totalKiB int) (int, string, error) {
	mib := 0
	s := bufio.NewScanner(bytes.NewReader(slice))
	for s.Scan() {
		if m := sliceMaxForm.FindStringSubmatch(s.Text()); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil {
				return 0, "", &Refused{Why: fmt.Sprintf("%s's MemoryMax=%sM is not a number: %v", Slice, m[1], err)}
			}
			mib = n
		}
	}
	if mib == 0 {
		return 0, "", &Refused{Why: fmt.Sprintf("%s has no MemoryMax=<MiB>M line, so it caps nothing and a container's default memory cap has no value. Deploy it with %s, then launch again (or set %s on this host)", Slice, Play, MemoryEnv)}
	}
	mib, warning := bounded(mib, totalKiB, Slice+"'s MemoryMax",
		"Set "+SliceSetting+" in this host's host_vars to the MiB all ccy containers together may use and run "+Play)
	return mib, warning, nil
}

// ramText names the machine's RAM in a message: its size, or that it is not known.
func ramText(totalKiB int) string {
	if totalKiB == 0 {
		return "this machine's RAM (not known)"
	}
	return fmt.Sprintf("this machine's %d MiB of RAM", totalKiB/kibPerMiB)
}

// memTotalKiB is MemTotal from /proc/meminfo, in KiB.
func memTotalKiB(meminfo []byte) (int, bool) {
	s := bufio.NewScanner(bytes.NewReader(meminfo))
	for s.Scan() {
		f := bytes.Fields(s.Bytes())
		if len(f) >= 2 && string(f[0]) == "MemTotal:" {
			n, err := strconv.Atoi(string(f[1]))
			return n, err == nil && n > 0
		}
	}
	return 0, false
}

// SliceUnit is where the play installs the slice's unit: the user's systemd directory.
func SliceUnit(getenv func(string) string) string {
	config := getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(getenv("HOME"), ".config")
	}
	return filepath.Join(config, "systemd", "user", Slice)
}

// Settle is L1 to L3 for the environment getenv reads, on a machine whose /proc/meminfo is
// meminfo. A refusal is a *Refused.
func Settle(getenv func(string) string, meminfo []byte) (Limits, error) {
	pids, ok := Pids(getenv(PidsEnv))
	if !ok {
		return Limits{}, &Refused{Why: fmt.Sprintf("%s=%s is not a pids limit: a whole number from %d to %d", PidsEnv, getenv(PidsEnv), PidsMin, PidsMax)}
	}
	unit := SliceUnit(getenv)
	slice, err := readRegular(unit)
	if err != nil {
		if !fsx.Absent(err) {
			return Limits{}, &Refused{Why: fmt.Sprintf("could not read %s (%s): %v. It is where every ccy container's memory cap is read from; fix the cause, then launch again", Slice, unit, err), Cause: err}
		}
		return Limits{}, &Refused{Why: fmt.Sprintf("%s is not installed (%s is missing): every ccy container runs in it, so that all of them together cannot take the host's memory. Deploy it with %s, then launch again", Slice, unit, Play)}
	}
	memory, warning, err := MemoryMiB(getenv(MemoryEnv), meminfo, slice)
	if err != nil {
		return Limits{}, err
	}
	return Limits{Pids: pids, MemoryMiB: memory, Warning: warning}, nil
}

// readRegular is the content of path, which must be a regular file.
func readRegular(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return os.ReadFile(path)
}
