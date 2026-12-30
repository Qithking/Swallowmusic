package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// 随机按钮回归（真机反馈：播放窗 btnShuffle 点击无效）。
// 原型 main-v4.js 口径：点击 = shuffle ↔ order 切换，且激活态高亮（.cbtn.on）。
func TestShuffleButtonToggle(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	if !win.Exists("id:btnShuffle") {
		t.Fatal("播放控制行应存在 btnShuffle")
	}
	if st.mode.GetUntracked() == modeShuffle {
		t.Fatalf("初始不应为随机模式（mode=%d）", st.mode.GetUntracked())
	}

	// 点击 → 切到随机
	win.Press("id:btnShuffle")
	app.Settle()
	if st.mode.Get() != modeShuffle {
		t.Fatalf("点击随机按钮应切到 shuffle（mode=%d，期望 %d）", st.mode.Get(), modeShuffle)
	}
	if st.ps != nil && st.ps.Mode() != modeName(modeShuffle) {
		t.Fatalf("内核模式应为 shuffle，实际 %s", st.ps.Mode())
	}

	// 再点击 → 回落顺序
	win.Press("id:btnShuffle")
	app.Settle()
	if st.mode.Get() != 0 {
		t.Fatalf("随机态再点应回落 order（mode=%d）", st.mode.Get())
	}

	// 与模式钮联动：btnMode 循环到随机后，btnShuffle 单击应回落顺序
	win.Press("id:btnMode") // order→repeat
	app.Settle()
	win.Press("id:btnMode") // repeat→one
	app.Settle()
	win.Press("id:btnMode") // one→shuffle
	app.Settle()
	if st.mode.Get() != modeShuffle {
		t.Fatalf("btnMode 三次循环应到 shuffle（mode=%d）", st.mode.Get())
	}
	win.Press("id:btnShuffle")
	app.Settle()
	if st.mode.Get() != 0 {
		t.Fatalf("联动：随机态点 btnShuffle 应回落 order（mode=%d）", st.mode.Get())
	}
}
