package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// R16 加固回归（BUG c_4at0th）：裸方向键用 KeyNotEditing 绑定——
// ① 默认（无输入聚焦）right 触发 seek；
// ② 聚焦文本输入（quickInput）时方向键是编辑键，让位输入，不 seek（KeyNotEditing 语义）；
// ③ 改绑 h6→k 后：k 生效、旧组合 right no-op（映射查表，无 stale 双触发）。
func TestArrowSeekNotEditing(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	fs := &fakeStream{pos: 10 * time.Second}
	st.stream = fs
	st.total.Set(60 * time.Second)

	// ① 默认焦点：right 正常 seek（±5s）
	app.Key("right")
	app.Settle()
	if fs.pos < 14*time.Second {
		t.Fatalf("right 未 seek pos=%v", fs.pos)
	}

	// ② 聚焦搜索输入：方向键让位文本编辑，不触发 seek
	win.Focus("id:quickInput")
	before := fs.pos
	app.Key("right")
	app.Key("left")
	app.Settle()
	if fs.pos != before {
		t.Fatalf("输入框聚焦时方向键应让位编辑，pos %v→%v", before, fs.pos)
	}
	// 输入框仍可打字（未吞字符键）
	win.Type("id:quickInput", "ab")
	app.Settle()
	if st.query.GetUntracked() == "" {
		t.Fatal("输入框打字失效")
	}

	// ③ 改绑 h6 → k：新组合生效，旧组合 right no-op（先移出输入焦点）。
	persist, err := st.keys.Set("h6", "k")
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, ok := persist["h6"]; !ok {
		t.Fatalf("持久化 map 应含 h6：%v", persist)
	}
	st.rebindHotkey(st.keys.ComboOf("h6"))
	app.Settle()
	win.Focus("id:quickClear") // 移到非输入 stop，恢复应用级按键
	fs.pos = 20 * time.Second
	app.Key("right")
	app.Settle()
	if fs.pos != 20*time.Second {
		t.Fatalf("改绑后旧组合 right 应 no-op，pos 变到 %v", fs.pos)
	}
	app.Key("k")
	app.Settle()
	if fs.pos < 24*time.Second {
		t.Fatalf("改绑后新组合 k 应 seek，pos=%v", fs.pos)
	}
}

// 默认表全链路触发抽查（h1 播停 / h9 模式循环 / h12 列表显隐 / h8 静音）。
// 无输入聚焦时（默认焦点 = 无/窗口）KeyNotEditing 与 KeyAuto 均放行。
func TestHotkeyDefaultsDispatch(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()

	was := st.playing.GetUntracked()
	app.Key("space")
	app.Settle()
	if st.playing.GetUntracked() == was {
		t.Fatalf("space 未切播停（仍 %v）", was)
	}
	m0 := st.mode.GetUntracked()
	app.Key("ctrl+shift+m")
	app.Settle()
	if st.mode.GetUntracked() == m0 {
		t.Fatalf("h9 未切模式（仍 %d）", m0)
	}
	l0 := st.listOpen.GetUntracked()
	app.Key("f2")
	app.Settle()
	if st.listOpen.GetUntracked() == l0 {
		t.Fatal("h12 未切列表显隐")
	}
	mu0 := st.muted.GetUntracked()
	app.Key("m")
	app.Settle()
	if st.muted.GetUntracked() == mu0 {
		t.Fatal("h8 未切静音")
	}
	// h11 f1 频谱三态循环 + 落库
	s0 := st.spectrumMode.GetUntracked()
	app.Key("f1")
	app.Settle()
	if st.spectrumMode.GetUntracked() == s0 {
		t.Fatalf("h11 未循环频谱态（仍 %s）", s0)
	}
	if st.setSvc.String("spectrum", "") == s0 {
		t.Fatal("h11 应落库")
	}
}
