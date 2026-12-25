package badgroup

import (
	"os"
	"syscall"
)

// A group-wide kill outside the runner reaches only the one group it names (issue 610).
func killGroup(pid int) error {
	return syscall.Kill(-pid, syscall.SIGKILL) // want `syscall\.Kill of a process group outside qakit/proc`
}

func killGroupOfCmd(p *os.Process) error {
	return syscall.Kill(-p.Pid, syscall.SIGTERM) // want `syscall\.Kill of a process group outside qakit/proc`
}

// A group of its own for a child, or a session of its own, is a group the runner's reaper
// never hears of.
func ownGroup() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true} // want `SysProcAttr\.Setpgid outside qakit/proc`
}

func ownSession() *syscall.SysProcAttr {
	a := &syscall.SysProcAttr{}
	a.Setsid = true // want `SysProcAttr\.Setsid outside qakit/proc`
	return a
}

func joinOther(pgid int) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pgid: pgid} // want `SysProcAttr\.Pgid outside qakit/proc`
}

func detach() error {
	_, err := syscall.Setsid() // want `syscall\.Setsid outside qakit/proc`
	return err
}

func regroup(pid int) error {
	return syscall.Setpgid(pid, pid) // want `syscall\.Setpgid outside qakit/proc`
}

// Clean: a signal to one process, and a probe of liveness, name no group.
func signalOne(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}

func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

func other() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
