package main

import (
	"os/exec"
	"syscall"
)

func init() {
	bindReader = func(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} }
}
