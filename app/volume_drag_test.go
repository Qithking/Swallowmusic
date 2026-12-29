package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// 音量滑条命中区回归测试：拖动 volHit（含细条上下余量）应改变音量（R03 ③）。
func TestVolumeSliderDrag(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	if st.ps == nil {
		t.Fatal("ps 未初始化")
	}
	vb := win.Find("id:volHit")
	t.Logf("volBar frame=%+v", vb.Frame)

	_ = st.ps.SetVolume(60)
	app.Settle()
	start := st.ps.Volume()
	fillBefore := win.Find("id:volFill").Frame.Size.Width

	// 相对视图中心向左拖 12→20pt（>DefaultPanSlop=10 应激活 pan）
	// 真机症状复现：指针落在 5pt 细条下方几像素（Y=12 > 条高5），命中不到 volBar
	win.DragAt("id:volHit", core.Point{X: 35, Y: 12}, core.Point{X: -12, Y: 0}, core.Point{X: -20, Y: 0})
	app.Settle()
	end := st.ps.Volume()

	t.Logf("volume %d → %d", start, end)
	if end == start {
		t.Fatalf("拖动后音量未变")
	}
	fillAfter := win.Find("id:volFill").Frame.Size.Width
	t.Logf("volFill 宽度 %.1f → %.1f", fillBefore, fillAfter)
	if !(fillAfter < fillBefore) {
		t.Fatalf("音量降低但 volFill 未缩短：%.1f → %.1f", fillBefore, fillAfter)
	}
}
