package main

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// 测试基建：App() 经 openStorage 把库句柄存进包级 db，main() 退出时才关。
// Windows 上占用中的文件不可删，t.TempDir 的清理会在 RemoveAll swallowmusic.db 时报
// “used by another process”把通过的测试判负（CI TestVolumeSliderDrag 教训），
// 所以凡注入 dataDir 的测试都要在结束前显式释放句柄。
// 追加教训（CI TestDockClickDetachMovesSafeGap25）：同一个 t 里循环建多个 App 时，
// openStorage 会直接覆盖包级 db——上一轮的句柄成孤儿（结束时的清理只认最后一把），
// 进程结束前永不释放。故新建 state 之前也先释放残留句柄。

// newTestDataState 等价 &state{dataDir: tempDataDir(t)}，并保证包级库句柄
// 先清残留、测试结束时释放。本行先于 nsgotest.StartApp 注册，LIFO 清理时
// 应用已停、临时目录尚未删。
func newTestDataState(t *testing.T) *state {
	t.Helper()
	closeTestDB() // 同测试前一轮 App 的句柄已被 openStorage 覆盖，先确定性释放
	st := &state{dataDir: tempDataDir(t)}
	t.Cleanup(closeTestDB)
	return st
}

// tempDataDir 建临时数据目录；测试结束时 GC + 退避重试删除。
// 不用 t.TempDir：它在 testing 框架里立即 RemoveAll 且无重试，Windows 上句柄释放
// 滞后或杀软瞬时锁文件即误报（同 internal/storage.tempLibDir 的三轮循证结论：
// 句柄已由基建确定性关闭，最终仍删不动的锁源在进程外——runner 杀软/索引——
// 降级为日志告警，不作测试失败）。
func tempDataDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", strings.ReplaceAll(t.Name(), "/", "-")+"-")
	if err != nil {
		t.Fatalf("建临时目录: %v", err)
	}
	t.Cleanup(func() { removeTempDir(t, dir) })
	return dir
}

// removeTempDir 先 GC 再退避重试删除整个临时目录（窗口 ~3s），仍失败则降级告警。
func removeTempDir(t *testing.T, dir string) {
	t.Helper()
	runtime.GC()
	var rerr error
	for i := range 20 {
		if i > 0 {
			time.Sleep(150 * time.Millisecond)
		}
		if rerr = os.RemoveAll(dir); rerr == nil {
			return
		}
	}
	t.Logf("[环境告警] 临时数据目录清理失败（库句柄已由测试基建确定性关闭，疑为 runner 杀软/索引锁文件；目录 %s）: %v", dir, rerr)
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
