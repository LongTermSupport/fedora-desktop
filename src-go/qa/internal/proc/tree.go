package proc

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// reapTree ends root and everything it started, in whatever process group or session each
// descendant is (issue 610). A kill of root's group alone misses a command root itself started
// through this runner, which put that command in a group of its own; and root, killed by SIGKILL,
// cannot pass the kill on. So the tree is found first, from the parent links in /proc, and held
// still (SIGSTOP stops a process forking and is undone by the SIGKILL that follows) until no
// new descendant turns up; then every process found, and root's group, is killed. It returns
// once the processes it found are gone, or after killGrace, and the error is that of the group
// kill, as exec.Cmd's Cancel reports it.
//
// A descendant whose parent already ended is a child of init and cannot be found by its parent:
// only a cgroup would reach it, and QA does not run in one.
func reapTree(root int) error {
	found := map[int]bool{root: true}
	errs := []error{signal(root, syscall.SIGSTOP)} // a stopped root forks no more
	for range maxRounds {
		fresh := false
		for _, p := range descendants(root) {
			if !found[p] {
				found[p] = true
				fresh = true
				errs = append(errs, signal(p, syscall.SIGSTOP))
			}
		}
		if !fresh {
			break
		}
	}
	errs = append(errs, signal(-root, syscall.SIGKILL))
	for p := range found {
		errs = append(errs, signal(p, syscall.SIGKILL))
	}
	waitGone(found)
	return errors.Join(errs...)
}

// signal sends sig to pid (a negative pid is a group). A process that has already ended is the
// goal of a kill and no failure of it; any other error is returned.
func signal(pid int, sig syscall.Signal) error {
	if err := syscall.Kill(pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

// maxRounds bounds how often reapTree rescans for descendants forked since the last scan.
const maxRounds = 10

// waitGone waits until every pid has ended (a zombie is ended: it runs no more), at most killGrace.
func waitGone(pids map[int]bool) {
	const step = 5 * time.Millisecond
	deadline := time.Now().Add(killGrace)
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

// running is whether pid is a process that has not ended: a zombie, waiting only to be reaped by
// its parent, is not.
func running(pid int) bool {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return !errors.Is(err, os.ErrNotExist) // unread is not gone
	}
	stat := string(data)
	i := strings.LastIndexByte(stat, ')')
	return i < 0 || !strings.HasPrefix(strings.TrimSpace(stat[i+1:]), "Z")
}

// descendants is the pids below root, at every depth, read from /proc.
func descendants(root int) []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	parents := make(map[int]int, len(entries))
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		data, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue // ended since the listing
		}
		if ppid, ok := parentOf(string(data)); ok {
			parents[pid] = ppid
		}
	}
	return descendantsIn(parents, root)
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

// parentOf is the parent pid in a /proc/PID/stat line: the second field after the command name,
// which is in parentheses and may itself hold spaces and parentheses, so it is read after the
// last closing one.
func parentOf(stat string) (int, bool) {
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return 0, false
	}
	fields := strings.Fields(stat[i+1:])
	if len(fields) < 2 {
		return 0, false
	}
	ppid, err := strconv.Atoi(fields[1])
	return ppid, err == nil
}
