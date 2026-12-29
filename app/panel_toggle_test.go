package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// 列表面板显隐回归测试（R05/F2）：点 btnPanelToggle 后 panelList 应消失/再现。
func TestPanelListToggle(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	if !st.listOpen.Get() {
		t.Fatal("初始列表面板应为展开")
	}
	if !win.Exists("id:panelList") {
		t.Fatal("展开态应存在 panelList")
	}
	win.Press("id:btnPanelToggle")
	app.Settle()
	if win.Exists("id:panelList") {
		t.Fatal("收起后 panelList 不应存在")
	}
	win.Press("id:btnPanelToggle")
	app.Settle()
	if !win.Exists("id:panelList") {
		t.Fatal("再展开后 panelList 应恢复")
	}
}
