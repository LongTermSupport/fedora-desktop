package proc

import "syscall"

// The runner owns process-group control: it is where a timeout ends a whole tree.
func Start() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

func End(pid int) error { return syscall.Kill(-pid, syscall.SIGKILL) }
