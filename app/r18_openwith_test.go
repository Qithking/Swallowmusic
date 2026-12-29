package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// r18Wav 生成 0.25s 16bit 单声道 WAV（intakeFiles→library.Scan 可识别）。
func r18Wav(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sr, data := 8000, 2000 // 0.25s
	w := func(s string) { _, _ = f.WriteString(s) }
	u32 := func(v uint32) { _ = binary.Write(f, binary.LittleEndian, v) }
	u16 := func(v uint16) { _ = binary.Write(f, binary.LittleEndian, v) }
	w("RIFF")
	u32(uint32(36 + data*2))
	w("WAVEfmt ")
	u32(16)
	u16(1)
	u16(1)
	u32(uint32(sr))
	u32(uint32(sr * 2))
	u16(2)
	u16(16)
	w("data")
	u32(uint32(data * 2))
	for i := 0; i < data; i++ {
		u16(uint16(i%256) * 8)
	}
}

// R18 回归：「打开方式」路径 → intakeFiles 入库入队 + 无当前曲目时起播 + 横幅可见。
// 与 desktop.OnOpenFiles 回调体同链路（appendDropped + intakeFiles + syncFromPlayer）。
func TestOpenWithEnqueuesAndPlays(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	if st.ps == nil || db == nil {
		t.Fatal("ps/db 未初始化")
	}
	dir := t.TempDir()
	a := filepath.Join(dir, "r18-a.wav")
	b := filepath.Join(dir, "r18-b.wav")
	r18Wav(t, a)
	r18Wav(t, b)

	paths := []string{a, b}
	n0 := st.ps.Len() // 启动可能带入队/假数据，断言用增量
	appendDropped(st.scope, st, paths)
	app.Post(func() {
		st.intakeFiles(paths)
		st.syncFromPlayer()
	})
	app.Settle()

	// 队列增量 2（R18 验收①：入队）
	if got := st.ps.Len(); got != n0+2 {
		t.Fatalf("队列长度=%d 应为 %d", got, n0+2)
	}
	if cur, ok := st.ps.Current(); ok && n0 == 0 && filepath.Clean(cur.Path) != a {
		t.Fatalf("空态起播当前项应为首个打开的文件，得 %v", cur.Path)
	}
	// 打开后必为播放态（R18 验收①：并播放；未播则起播，已播则保持）
	if !st.ps.Playing() {
		t.Fatal("打开方式后应处于播放态")
	}
	// 横幅信号与拖拽入口共享（视觉一致）
	if got := st.dropped.Get(); len(got) != 2 {
		t.Fatalf("dropped 横幅=%d 条应为 2", len(got))
	}
	// 重复打开同文件：入队去重由横幅承担，队列允许重复入队（R05① 口径），不炸即可
	appendDropped(st.scope, st, paths)
	app.Settle()
	if got := st.dropped.Get(); len(got) != 2 {
		t.Fatalf("重复打开后横幅应去重保持 2，得 %d", len(got))
	}
	_ = time.Second
}
