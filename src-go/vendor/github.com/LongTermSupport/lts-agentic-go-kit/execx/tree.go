package execx

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// treeGrace is how long reapTree waits for the processes it killed to be gone.
const treeGrace = 2 * time.Second

// reapTree ends root and everything it started, in whatever process group or session each
// descendant is. A kill of root's group alone misses a command root itself started in a group or
// session of its own; and root, killed by SIGKILL, cannot pass the kill on. So the tree is found
// first, from the parent links in /proc, and held still (SIGSTOP stops a process forking and is
// undone by the SIGKILL that follows) until no new descendant turns up; then every process found,
// and root's group, is killed. It returns once the processes it found are gone, or after
// treeGrace, and the error is that of the group kill, as exec.Cmd's Cancel reports it.
//
// A descendant whose parent already ended is a child of init and cannot be found by its parent:
// only a cgroup would reach it.
func reapTree(root int) error {
	found := map[int]bool{root: true}
	errs := []error{signalPid(root, syscall.SIGSTOP)} // a stopped root forks no more
	for range maxRounds {
		fresh := false
		kids, err := descendants(root)
		errs = append(errs, err)
		for _, p := range kids {
			if !found[p] {
				found[p] = true
				fresh = true
				errs = append(errs, signalPid(p, syscall.SIGSTOP))
			}
		}
		if !fresh {
			break
		}
	}
	errs = append(errs, signalPid(-root, syscall.SIGKILL))
	for p := range found {
		errs = append(errs, signalPid(p, syscall.SIGKILL))
	}
	waitGone(found)
	return errors.Join(errs...)
}

// signalPid sends sig to pid (a negative pid is a group). A process that has already ended is the
// goal of a kill and no failure of it; any other error is returned.
func signalPid(pid int, sig syscall.Signal) error {
	if err := syscall.Kill(pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

// endGroup kills the process group pgid and says whether it held a process: a command that ended
// with nothing left in its group is no leftover.
func endGroup(pgid int) (bool, error) {
	err := syscall.Kill(-pgid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return false, nil
	}
	return err == nil, err
}

// maxRounds bounds how often reapTree rescans for descendants forked since the last scan.
const maxRounds = 10

// waitGone waits until every pid has ended (a zombie is ended: it runs no more), at most
// treeGrace.
func waitGone(pids map[int]bool) {
	const step = 5 * time.Millisecond
	deadline := time.Now().Add(treeGrace)
	for time.Now().Before(deadline) {
		alive := false
		for p := range pids {
			if running(p) {
				alive = true
				break
			}
		}
		if !alive {
			return
		}
		time.Sleep(step)
	}
}

// running is whether pid is a process that has not ended. A zombie waits only to be reaped by its
// parent, but "Z" is the state of the thread-group leader, which its other threads outlive while
// they still hold its files, so only a zombie with no thread left has ended.
func running(pid int) bool {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return !errors.Is(err, os.ErrNotExist) // unread is not gone
	}
	st, ok := readStatus(string(data))
	return !ok || !st.ended()
}

// descendants is the pids below root, at every depth, read from /proc. A process that ended
// since the listing is skipped; any other failure to read one is returned with what was found.
func descendants(root int) ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	parents := make(map[int]int, len(entries))
	var errs []error
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		path := "/proc/" + e.Name() + "/status"
		info, err := os.Stat(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
			continue
		}
		if st, ok := readStatus(string(data)); ok {
			parents[pid] = st.ppid
		}
	}
	return descendantsIn(parents, root), errors.Join(errs...)
}

// descendantsIn is the pids below root in a table of each pid's parent.
func descendantsIn(parents map[int]int, root int) []int {
	var out []int
	frontier := []int{root}
	for len(frontier) > 0 {
		var next []int
		for pid, ppid := range parents {
			if pid != root && slices.Contains(frontier, ppid) {
				next = append(next, pid)
			}
		}
		out = append(out, next...)
		frontier = next
	}
	return out
}

// procStatus is what the reaper reads of a /proc/PID/status: the parent, the state letter and the
// number of threads.
type procStatus struct {
	ppid    int
	state   string
	threads int
}

// ended is whether the process has ended: gone to a zombie with no thread left.
func (s procStatus) ended() bool { return s.state == "Z" && s.threads == 1 }

// readStatus reads a /proc/PID/status text; it is not ok when the parent or the state is missing
// or unreadable. A missing thread count is read as one thread.
func readStatus(text string) (procStatus, bool) {
	st := procStatus{threads: 1}
	var haveParent, haveState bool
	for line := range strings.Lines(text) {
		key, value, found := strings.Cut(strings.TrimSpace(line), ":")
		value = strings.TrimSpace(value)
		if !found {
			continue
		}
		switch key {
		case "PPid":
			n, err := strconv.Atoi(value)
			if err != nil {
				return procStatus{}, false
			}
			st.ppid, haveParent = n, true
		case "State":
			if value != "" {
				st.state, haveState = value[:1], true
			}
		case "Threads":
			if n, err := strconv.Atoi(value); err == nil {
				st.threads = n
			}
		}
	}
	if !haveParent || !haveState {
		return procStatus{}, false
	}
	return st, true
}
