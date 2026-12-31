package main

import "github.com/nsgo-dev/nsgo/core"

// miniView 是 mini 面板。19:45 原型改版：mini ＝ 主面板「播放面板」。直接复用 panelNow(st)——主窗与 mini 共享同一组 state signal，R12「实时同步」天然成立。
func miniView(cx *core.Scope, st *state) core.Node {
	_ = cx
	touchPalette(st)
	return core.View{
		TestID: "mini-root",
		Style: core.Style{
			Width: core.Pt(miniW), Height: core.Pt(miniH),
			Direction:   core.Column,
			Background:  core.RGB(cPanel),
			BorderWidth: 1, BorderColor: core.RGB(cBorder),
			CornerRadius: 16,
			Overflow:     core.Hidden,
		},
		Children: []core.Node{panelNow(st)},
	}
}
