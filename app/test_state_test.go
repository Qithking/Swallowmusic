package main

import (
	"runtime"
	"testing"
)

// 测试基建：App() 经 openStorage 把库句柄存进包级 db，main() 退出时才关。
// Windows 上占用中的文件不可删，t.TempDir 的清理会在 RemoveAll swallowmusic.db 时报
// “used by another process”把通过的测试判负（CI TestVolumeSliderDrag 教训），
// 所以凡注入 dataDir 的测试都要在结束前显式释放句柄。

// newTestDataState 等价 &state{dataDir: t.TempDir()}，并登记测试结束时的库句柄释放。
// 在本行先于 nsgotest.StartApp 注册，LIFO 清理时应用已停、TempDir 尚未删。
func newTestDataState(t *testing.T) *state {
	t.Helper()
	st := &state{dataDir: t.TempDir()}
	t.Cleanup(closeTestDB)
	return st
}

// closeTestDB 释放包级库句柄；同目录双 App 的“模拟重启”场景也可中途调用。
// runtime.GC 兜底：modernc 驱动里出错连接的 FD 可能压到 GC 才真正释放。
func closeTestDB() {
	if db != nil {
		_ = db.Close()
		db = nil
	}
	runtime.GC()
}
