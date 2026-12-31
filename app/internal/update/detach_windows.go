//go:build windows

package update

import "syscall"

// detachAttr Windows：DETACHED_PROCESS + CREATE_NEW_PROCESS_GROUP，
// 安装器进程不随本应用退出而终止。
func detachAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200}
}
