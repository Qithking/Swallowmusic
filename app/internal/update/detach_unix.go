//go:build darwin || linux

package update

import "syscall"

// detachAttr 让子进程脱离本进程会话（新会话 + 进程组），应用退出后仍存活。
func detachAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
