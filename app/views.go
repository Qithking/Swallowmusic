package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// mainView 是主窗（磁吸组合 frame0，03 #10/#16）：尺寸与布局随组合与方位动态变化。
func mainView(cx *core.Scope, st *state) core.Node {
	touchPalette(st)
	return core.View{
		TestID: "main-root",
		StyleFunc: func() core.Style {
			w, h, _ := st.mainLayoutSizeDir()
			return core.Style{
				Width: core.Pt(w), Height: core.Pt(h),
				Direction:  core.Column, // 统一标题栏恒在主窗最上方，下方为区域段 body
				Position:   core.Relative,
				Background: core.RGB(cWinBg), BorderWidth: 1,
				BorderColor: core.RGB(cBorder), CornerRadius: 14,
				Overflow: core.Hidden,
			}
		},
		OnFileDragEnter: func() { st.dropOver.Set(true) },
		OnFileDragLeave: func() { st.dropOver.Set(false) },
		OnFileDrop: func(uris []string) {
			st.dropOver.Set(false)
			paths := droppedPaths(uris)
			st.dropped.Set(paths)
			if len(paths) > 0 {
				st.intakeFiles(paths)
				st.syncFromPlayer()
			}
		},
		Children: []core.Node{
			statusHooks(st),
			core.Dynamic(func(cx *core.Scope) core.Node {
				w, h, dir := st.mainBodySizeDir()
				return core.View{
					Style:    core.Style{Width: core.Pt(w), Height: core.Pt(h), Direction: dir, FlexShrink: core.NoShrink},
					Children: st.mainRegionChildren(cx),
				}
			}),
			dropBanner(st),
			dropOverlay(st.dropOver.Get),
			clearConfirmDialog(cx, st),
		},
	}
}

// mainLayoutSizeDir 计算主窗尺寸（body 尺寸即主窗尺寸，根方向恒 Column；标题栏在播放列表组合上方）。
func (st *state) mainLayoutSizeDir() (core.Points, core.Points, core.FlexDirection) {
	w, h, _ := st.mainBodySizeDir()
	return w, h, core.Column
}

// mainBodySizeDir 计算 body（标题栏+播放列表组合，再按方位拼歌词）的尺寸与方向，与 mainRegionChildren 严格一致。
func (st *state) mainBodySizeDir() (core.Points, core.Points, core.FlexDirection) {
	g := st.dockGroups.Get()
	listIn := inMainGroup(g, regionList) && st.listOpen.Get()
	lyricIn := inMainGroup(g, regionLyric)
	nowS := st.segSizeOf(regionNow)
	lEdge := st.edgeOf(regionList)
	yEdge := st.edgeOf(regionLyric)
	listSide := listIn && (lEdge == "left" || lEdge == "right")
	lyricSide := yEdge == "left" || yEdge == "right"

	// 列表左右贴、歌词上下贴：播放+上下歌词保留为原竖列（宽不扩到列表），列表拼到该列外侧。
	if listSide && lyricIn && !lyricSide {
		ys := st.segSizeOf(regionLyric)
		pw, ph, _ := joinSize(nowS.X, nowS.Y, ys.X, ys.Y, yEdge)
		ls := st.segSizeOf(regionList)
		return joinSize(pw, ph+titleBarH, ls.X, ls.Y, lEdge)
	}

	w, h := nowS.X, nowS.Y
	dir := core.Column
	if listIn {
		ls := st.segSizeOf(regionList)
		w, h, dir = joinSize(w, h, ls.X, ls.Y, lEdge)
	}
	h += titleBarH
	if lyricIn {
		ys := st.segSizeOf(regionLyric)
		w, h, dir = joinSize(w, h, ys.X, ys.Y, yEdge)
	}
	return w, h, dir
}

// joinSize 计算 joinEdge 后的外轮廓尺寸与方向。
func joinSize(aw, ah, bw, bh core.Points, edge string) (core.Points, core.Points, core.FlexDirection) {
	if edge == "left" || edge == "right" {
		return aw + bw, max(ah, bh), core.Row
	}
	return max(aw, bw), ah + bh, core.Column
}

// dockNode 带自然尺寸的磁吸段/组合，便于 joinDockSeg 精确计算容器尺寸。
type dockNode struct {
	node core.Node
	w, h core.Points
}

// dockSegStyle 段样式：Row 容器内固定宽（高拉伸），Column 容器内固定高（宽拉伸）。
func dockSegStyle(dir core.FlexDirection, w, h core.Points) core.Style {
	s := core.Style{FlexShrink: core.NoShrink, Direction: core.Column, MinHeight: core.Pt(0), Position: core.Relative}
	if dir == core.Row {
		s.Width = core.Pt(w)
	} else {
		s.Height = core.Pt(h)
	}
	return s
}

// joinDockSeg 把 b 按 edge 贴到 a：right=Row[a,b] left=Row[b,a] bottom=Column[a,b] top=Column[b,a]。
func joinDockSeg(a, b dockNode, edge string) dockNode {
	w, h, dir := joinSize(a.w, a.h, b.w, b.h, edge)
	first, second := a.node, b.node
	if edge == "left" || edge == "top" {
		first, second = b.node, a.node
	}
	st := core.Style{Direction: dir, FlexShrink: core.NoShrink, MinHeight: core.Pt(0), MinWidth: core.Pt(0)}
	if dir == core.Row {
		st.Height = core.Pt(h)
	} else {
		st.Width = core.Pt(w)
	}
	return dockNode{node: core.View{Style: st, Children: []core.Node{first, second}}, w: w, h: h}
}

// mainRegionChildren 构建主窗 body：播放段 + 列表段 + 歌词段按方位嵌套（段尺寸取 segSizes 不重置）。
func (st *state) mainRegionChildren(cx *core.Scope) []core.Node {
	g := st.dockGroups.Get()
	listIn := inMainGroup(g, regionList) && st.listOpen.Get()
	lyricIn := inMainGroup(g, regionLyric)
	nowS := st.segSizeOf(regionNow)
	lEdge := st.edgeOf(regionList)
	yEdge0 := st.edgeOf(regionLyric)
	listSide := listIn && (lEdge == "left" || lEdge == "right")
	lyricSide := yEdge0 == "left" || yEdge0 == "right"

	// 列表左右贴、歌词上下贴：标题栏+（播放/上下歌词）成原竖列，列表按 lEdge 拼到该列外侧（歌词不横跨列表）。
	if listSide && lyricIn && !lyricSide {
		playSeg := dockNode{
			node: core.View{
				TestID:   "main-col",
				Style:    dockSegStyle(core.Column, nowS.X, nowS.Y),
				Children: []core.Node{panelNow(st)},
			},
			w: nowS.X, h: nowS.Y,
		}
		ys := st.segSizeOf(regionLyric)
		lyricSeg := dockNode{node: lyricColumn(st, yEdge0), w: ys.X, h: ys.Y}
		inner := joinDockSeg(playSeg, lyricSeg, yEdge0)
		colNode := dockNode{
			node: core.View{
				Style:    core.Style{Direction: core.Column, Width: core.Pt(inner.w), Height: core.Pt(inner.h + titleBarH), FlexShrink: core.NoShrink},
				Children: []core.Node{titleBar(cx, st), inner.node},
			},
			w: inner.w, h: inner.h + titleBarH,
		}
		ls := st.segSizeOf(regionList)
		listStyle := dockSegStyle(core.Row, ls.X, ls.Y)
		listStyle.ZIndex = 30
		listSeg := dockNode{
			node: core.View{
				TestID:       "list-dock-seg",
				Style:        listStyle,
				OnMouseEnter: func(core.MouseEvent) { st.seamListHover.Set(true) },
				OnMouseLeave: func(core.MouseEvent) { st.seamListHover.Set(false) },
				Children: []core.Node{
					seamBar(st, regionList, "undock-list", oppositeEdge(lEdge), st.seamListHover),
					panelList(cx, st),
				},
			},
			w: ls.X, h: ls.Y,
		}
		return []core.Node{joinDockSeg(colNode, listSeg, lEdge).node}
	}

	lDir := core.Column
	if listSide || (!listIn && lyricIn && lyricSide) {
		lDir = core.Row
	}

	playSeg := dockNode{
		node: core.View{
			TestID:   "main-col",
			Style:    dockSegStyle(lDir, nowS.X, nowS.Y),
			Children: []core.Node{panelNow(st)},
		},
		w: nowS.X, h: nowS.Y,
	}
	base := playSeg
	if listIn {
		ls := st.segSizeOf(regionList)
		listStyle := dockSegStyle(lDir, ls.X, ls.Y)
		listStyle.ZIndex = 30 // 高于兄弟播放段，保证跨缝分离钮不被后绘制段盖住
		listSeg := core.View{
			TestID:       "list-dock-seg",
			Style:        listStyle,
			OnMouseEnter: func(core.MouseEvent) { st.seamListHover.Set(true) },
			OnMouseLeave: func(core.MouseEvent) { st.seamListHover.Set(false) },
			Children: []core.Node{
				seamBar(st, regionList, "undock-list", oppositeEdge(lEdge), st.seamListHover),
				panelList(cx, st),
			},
		}
		base = joinDockSeg(playSeg, dockNode{node: listSeg, w: ls.X, h: ls.Y}, lEdge)
	}
	baseWithTitle := dockNode{
		node: core.View{
			Style:    core.Style{Direction: core.Column, Width: core.Pt(base.w), Height: core.Pt(base.h + titleBarH), FlexShrink: core.NoShrink},
			Children: []core.Node{titleBar(cx, st), base.node},
		},
		w: base.w, h: base.h + titleBarH,
	}
	if !lyricIn {
		return []core.Node{baseWithTitle.node}
	}
	yEdge := st.edgeOf(regionLyric)
	ys := st.segSizeOf(regionLyric)
	lyricSeg := dockNode{node: lyricColumn(st, yEdge), w: ys.X, h: ys.Y}
	return []core.Node{joinDockSeg(baseWithTitle, lyricSeg, yEdge).node}
}

// lyricColumn 歌词段（并入主窗或融入列表窗）：按所在容器方向定宽/高，分离钮在朝向宿主的缝上。
func lyricColumn(st *state, edge string) core.Node {
	dir := core.Column
	if edge == "left" || edge == "right" {
		dir = core.Row
	}
	seamSide := oppositeEdge(edge)
	ys := st.segSizeOf(regionLyric)
	s := dockSegStyle(dir, ys.X, ys.Y)
	s.ZIndex = 30 // 高于相邻兄弟段，歌词在左/上时分离钮伸出部分不被遮挡
	return core.View{
		TestID:       "lyric-column",
		Style:        s,
		OnMouseEnter: func(core.MouseEvent) { st.seamLyricHover.Set(true) },
		OnMouseLeave: func(core.MouseEvent) { st.seamLyricHover.Set(false) },
		Children: []core.Node{
			seamBar(st, regionLyric, "undock-lyric-seam", seamSide, st.seamLyricHover),
			core.View{
				TestID: "panelLyric",
				Style:  core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0), Direction: core.Column, Background: core.RGB(cLqBg)},
				Children: []core.Node{
					lyricMeta(st),
					lyricStage(st),
					lyricFoot(st),
				},
			},
		},
	}
}

// listView 是列表区域独立窗（分离态，03 #10）：自带标题栏 + panelList。并排态（list+lyric 同组且未并入主窗）：按 lyric.edge 动态组合（上下左右皆可）。listWindowLayout 列表窗当前布局外框尺寸与方向（与 listRegionChildren 拼接严格一致）。
func (st *state) listWindowLayout() (core.Points, core.Points, core.FlexDirection) {
	g := st.dockGroups.Get()
	lS := st.segSizeOf(regionList)
	if inLyricListGroup(g) && !inMainGroup(g, regionLyric) {
		yEdge := st.edgeOf(regionLyric)
		yS := st.segSizeOf(regionLyric)
		effY := yS
		if yEdge == "left" || yEdge == "right" {
			effY.Y = lS.Y
		} else {
			effY.X = lS.X
		}
		return joinSize(lS.X, lS.Y, effY.X, effY.Y, yEdge)
	}
	return lS.X, lS.Y, core.Column
}

func listView(cx *core.Scope, st *state) core.Node {
	touchPalette(st)
	return core.View{
		TestID: "list-root",
		StyleFunc: func() core.Style {
			w, h, dir := st.listWindowLayout()
			return core.Style{
				Width: core.Pt(w), Height: core.Pt(h),
				Direction: dir, Position: core.Relative,
				Background: core.RGB(cWinBg), BorderWidth: 1,
				BorderColor: core.RGB(cBorder), CornerRadius: 14, Overflow: core.Hidden,
			}
		},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			w, h, dir := st.listWindowLayout()
			return core.View{
				Style:    core.Style{Width: core.Pt(w), Height: core.Pt(h), Direction: dir, FlexShrink: core.NoShrink},
				Children: st.listRegionChildren(cx),
			}
		})},
	}
}

// listRegionChildren 列表窗内容：列表段 + 并排歌词段（按方位嵌套）。
func (st *state) listRegionChildren(cx *core.Scope) []core.Node {
	listSeg := core.View{
		TestID: "list-col",
		Style: core.Style{
			FlexGrow: 1, MinWidth: core.Pt(0),
			Direction: core.Column, MinHeight: core.Pt(0),
		},
		Children: []core.Node{
			core.View{
				TestID:  "barList",
				Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
				Style: bottomDivider(core.Style{
					Height: core.Pt(34), FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7,
					Padding: core.Edges{Left: 10, Right: 10}, Background: core.RGB(cPanel),
				}, colHairline()),
				Children: []core.Node{
					core.Icon{TestID: "listLogo", SVG: swallowMark(), Style: core.Style{Width: core.Pt(15), Height: core.Pt(13), Color: core.RGB(cAccent)}},
					core.Text{Content: "播放列表", Style: core.Style{FontSize: 11, FontWeight: core.FontWeightSemibold, Color: colText2()}},
					core.View{Style: core.Style{FlexGrow: 1}},
					pinButton("btnPinList", st.pinList, func() { st.togglePin("list") }),
					base.Button{TestID: "btnListWinClose", OnPress: func(core.PressEvent) { st.setListOpen(false) },
						Style:    core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Hover: &core.Style{Background: core.RGB(cSurface2)}},
						Children: []core.Node{core.Icon{SVG: lucide.X(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: core.RGB(cIcon)}}}},
				},
			},
			panelList(cx, st),
		},
	}
	lS := st.segSizeOf(regionList)
	if inLyricListGroup(st.dockGroups.Get()) && !inMainGroup(st.dockGroups.Get(), regionLyric) {
		yEdge := st.edgeOf(regionLyric)
		dir := core.Column
		if yEdge == "left" || yEdge == "right" {
			dir = core.Row
		}
		yS := st.segSizeOf(regionLyric)
		effY := yS
		if dir == core.Row {
			effY.Y = lS.Y
		} else {
			effY.X = lS.X
		}
		listSeg.Style = dockSegStyle(dir, lS.X, lS.Y)
		lNode := dockNode{node: listSeg, w: lS.X, h: lS.Y}
		yNode := dockNode{node: lyricColumn(st, yEdge), w: effY.X, h: effY.Y}
		return []core.Node{joinDockSeg(lNode, yNode, yEdge).node}
	}
	listSeg.Style = dockSegStyle(core.Column, lS.X, lS.Y)
	return []core.Node{listSeg}
}

// msgNotify 是工具条动作的窗内轻提示（复用 V2 提示条样式；st.msg 4s 自清）。
func msgNotify(st *state) core.Node {
	return core.View{
		TestID: "msg-bar",
		StyleFunc: func() core.Style {
			s := core.Style{
				Position: core.Absolute, Bottom: core.Pt(44), Left: core.Pt(12), Right: core.Pt(12),
				ZIndex: 52, Direction: core.Row, AlignItems: core.AlignCenter,
				Padding:    core.Edges{Top: 6, Right: 10, Bottom: 6, Left: 10},
				Background: core.RGB(cPanelRaised), BorderWidth: 1, BorderColor: colFocus(),
				CornerRadius: 8, Shadows: shadowL2(),
			}
			if st.msg.Get() == "" {
				s.Display = core.DisplayNone
			}
			return s
		},
		Children: []core.Node{
			core.Text{ContentFunc: func() string { return st.msg.Get() },
				Style: core.Style{FontSize: 11, Color: core.RGB(cText1)}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail},
		},
	}
}

// clearConfirmDialog 清空队列二次确认（R05 ③ 用户口径：需要用户确认）。
func clearConfirmDialog(cx *core.Scope, st *state) core.Node {
	return core.Show{When: st.confirmClear.Get, Then: func(c *core.Scope) core.Node {
		return core.View{
			TestID: "clear-dialog",
			Style: core.Style{
				Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), ZIndex: 60,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Background: core.RGBA(0x0F172A, 0.32),
			},
			Children: []core.Node{core.View{
				TestID: "clear-dialog-card",
				Style: core.Style{
					Width: core.Pt(300), Direction: core.Column, Gap: 10,
					Padding:    core.Edges{Top: 18, Right: 18, Bottom: 16, Left: 18},
					Background: core.RGB(cPanel), BorderWidth: 1, BorderColor: core.RGB(cBorderStrong),
					CornerRadius: 14, Shadows: shadowL3(),
				},
				Children: []core.Node{
					core.Text{TestID: "clear-dialog-title", Content: "清空整个播放队列？",
						Style: core.Style{FontSize: 14, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1)}},
					core.Text{TestID: "clear-dialog-body", Content: "清空后停止播放并显示空态，音乐库不受影响。",
						Style: core.Style{FontSize: 12, Color: colText2(), LineHeight: 18}},
					core.View{Style: core.Style{FlexGrow: 1}},
					core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Gap: 8},
						Children: []core.Node{
							base.Button{TestID: "clearCancel", OnPress: func(core.PressEvent) { st.confirmClear.Set(false) },
								Style: core.Style{
									Height: core.Pt(30), Padding: core.Edges{Left: 16, Right: 16}, CornerRadius: 8,
									Background: core.RGB(cPanelRaised), BorderWidth: 1, BorderColor: core.RGB(cBorder),
									Hover: &core.Style{BorderColor: core.RGB(cBorderStrong)},
								},
								Children: []core.Node{core.Text{Content: "取消", Style: core.Style{FontSize: 12, Color: core.RGB(cText1)}}}},
							base.Button{TestID: "clearConfirm",
								OnPress: func(core.PressEvent) { st.confirmClear.Set(false); st.clearQueueNow() },
								Style: core.Style{
									Height: core.Pt(30), Padding: core.Edges{Left: 16, Right: 16}, CornerRadius: 8,
									Background: core.RGB(cStateDanger),
									Hover:      &core.Style{Background: core.RGB(0xB03A34)},
								},
								Children: []core.Node{core.Text{Content: "清空队列", Style: core.Style{FontSize: 12, Color: core.RGB(0xFFFFFF)}}}},
						}},
				},
			}},
		}
	}}
}

// statusHooks 是 V4/V5/R14 的可观测状态文本（原型外的验证钩子）。绝对定位贴在左上角、整组透明度 0 且不接指针；不加 Overflow Hidden/DisplayNone；这样 nsgotest.Find 仍能读到文本与面积。
func statusHooks(st *state) core.Node {
	hookStyle := core.Style{FontSize: 9, LineHeight: 10, Color: core.RGB(cText1)}
	return core.View{
		TestID: "status-hooks",
		Style: core.Style{
			Position:      core.Absolute,
			Top:           core.Pt(0),
			Left:          core.Pt(0),
			ZIndex:        0,
			Direction:     core.Column,
			Gap:           1,
			Opacity:       core.Alpha(0),
			PointerEvents: core.PointerEventsNone,
		},
		Children: []core.Node{
			core.Text{TestID: "device-status", ContentFunc: st.devices.Get, Style: hookStyle},
			core.Text{TestID: "media-status", ContentFunc: func() string { return "系统命令: " + st.lastCmd.Get() }, Style: hookStyle},
			core.Text{TestID: "db-status", ContentFunc: func() string { return "SQLite: " + st.dbInfo.Get() }, Style: hookStyle},
		},
	}
}

// pinButton 是各窗口标题栏的置顶钮（点亮=浮于普通窗口之上）。
func pinButton(testID string, pin *core.Signal[bool], onPress func()) core.Node {
	on := func() bool { return pin != nil && pin.Get() }
	return base.Button{
		TestID:  testID,
		Hint:    "置顶窗口",
		OnPress: func(core.PressEvent) { onPress() },
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
		StyleFunc: func() core.Style {
			s := core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Hover: &core.Style{Background: core.RGB(cSurface2)}, Active: &core.Style{Opacity: core.Alpha(0.85)}}
			if on() {
				s.Background = colAccentSoft()
			}
			return s
		},
		Children: []core.Node{core.Icon{SVG: lucide.Pin(), StyleFunc: func() core.Style {
			c := core.RGB(cIcon)
			if on() {
				c = core.RGB(cAccentHi)
			}
			return core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: c}
		}}},
	}
}

// trafficButton 是窗口红绿灯圆钮（关闭/最小化/缩放），圆内嵌对应图标。
func trafficButton(testID string, c uint32, svg *core.SVG, onPress func()) core.Node {
	var press func(core.PressEvent)
	if onPress != nil {
		press = func(core.PressEvent) { onPress() }
	}
	return base.Button{
		TestID:  testID,
		OnPress: press,
		Style: core.Style{
			Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 999,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Background: core.RGB(c),
			Active:     &core.Style{Opacity: core.Alpha(0.8)},
		},
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
		Children: []core.Node{
			iconNode(svg, 7, core.RGBA(0x12161D, 0.58)),
		},
	}
}

// titleBar 是 34px 自绘标题栏（整条可拖窗，钮区排除；应用名绝对居中叠在右侧钮之上，与原型一致）。
func titleBar(cx *core.Scope, st *state) core.Node {
	tbBtn := func(testID string, svg *core.SVG, svgFunc func() *core.SVG, active func() bool, onPress func(core.PressEvent)) core.Node {
		style := func() core.Style {
			on := active != nil && active()
			s := core.Style{
				Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Hover:          &core.Style{Background: core.RGB(cSurface2)},
				Active:         &core.Style{Opacity: core.Alpha(0.85)},
			}
			if on {
				s.Background = colAccentSoft()
			}
			return s
		}
		iconColor := func() core.Color {
			if active != nil && active() {
				return core.RGB(cAccentHi)
			}
			return core.RGB(cIcon)
		}
		node := base.Button{
			TestID: testID,
			OnPress: func(e core.PressEvent) {
				if onPress != nil {
					onPress(e)
				}
			},
			StyleFunc: style,
			Desktop:   core.DesktopViewProps{WindowDrag: core.WindowDragOff},
			Children: []core.Node{
				core.Icon{
					SVG:     svg,
					SVGFunc: svgFunc,
					StyleFunc: func() core.Style {
						return core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: iconColor()}
					},
				},
			},
		}
		return node
	}

	hideMain := func() { st.hideRegions() }

	return core.View{
		TestID: "titlebar",
		Style: bottomDivider(core.Style{
			Height:     core.Pt(34),
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        8,
			Padding:    core.Edges{Left: 12, Right: 12},
			Background: core.RGB(cPanel),
			Position:   core.Relative,
		}, colHairline()),
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Children: []core.Node{
			tbBtn("btnSettings", lucide.Settings(), nil, nil, func(e core.PressEvent) { showMainMenu(cx, st, e.PagePosition) }),
			tbBtn("btnPanelToggle", nil, func() *core.SVG {
				if st.listOpen.Get() {
					return lucide.PanelBottomClose()
				}
				return lucide.PanelBottom()
			}, st.listOpen.Get, func(core.PressEvent) { st.setListOpen(!st.listOpen.GetUntracked()) }),
			tbBtn("btnLyricBar", nil, func() *core.SVG {
				if st.lyricOpen.Get() {
					return lucide.PanelRightClose()
				}
				return lucide.PanelRight()
			}, st.lyricOpen.Get, func(core.PressEvent) { toggleLyric(cx, st) }),
			core.Icon{TestID: "tbLogo", SVG: swallowMark(), Style: core.Style{Width: core.Pt(15), Height: core.Pt(13), Color: core.RGB(cAccent)}}, // 品牌燕形
			core.View{Style: core.Style{FlexGrow: 1}},
			core.View{TestID: "tbScan", Style: core.Style{Width: core.Pt(0), Height: core.Pt(0)}},
			pinButton("btnPinMain", st.pinMain, func() { st.togglePin("main") }),
			core.View{
				TestID: "tbTraffic",
				Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7},
				Children: []core.Node{
					trafficButton("tlClose", cTrafficRed, lucide.X(), func() { hideMain() }),
					trafficButton("tlMin", cTrafficYellow, lucide.Minus(), func() { hideMain() }),
					trafficButton("tlZoom", cTrafficGreen, lucide.Maximize2(), nil),
				},
			},
			// 应用名：绝对居中、不接指针（btnMenuMain 已删，左侧为齿轮/向下/向左钮）。
			core.View{
				Style: core.Style{
					Position:       core.Absolute,
					Top:            core.Pt(0),
					Right:          core.Pt(0),
					Bottom:         core.Pt(0),
					Left:           core.Pt(0),
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					PointerEvents:  core.PointerEventsNone,
					ZIndex:         2,
				},
				Children: []core.Node{
					core.Text{
						TestID:  "tbTitleText",
						Content: "SwallowMusic",
						Style: core.Style{
							FontSize:      11,
							FontWeight:    core.FontWeightSemibold,
							Color:         colText2(),
							LetterSpacing: 0.6,
							LineHeight:    16.5,
						},
					},
				},
			},
		},
	}
}

// panelNow 是播放区域：透明频谱背景 + 封面/信息/播控 + 进度行。
func panelNow(st *state) core.Node {
	return core.View{
		TestID: "panelNow",
		Style: core.Style{
			FlexShrink: core.NoShrink,
			Direction:  core.Column,
			Gap:        9,
			Padding:    core.Edges{Top: 12, Right: 12, Bottom: 11, Left: 12},
			Background: core.RGB(cPanel),
			Position:   core.Relative,
			Overflow:   core.Hidden,
		},
		Children: []core.Node{
			spectrumBackdrop(st),
			nowInfo(st),
			progRow(st),
		},
	}
}

// spectrumBackdrop 是铺满播放区域底层的透明频谱画布（原型 specMain：细柱 + 基线 + 峰值点）。
func spectrumBackdrop(st *state) core.Node {
	return core.View{
		TestID: "specBox",
		StyleFunc: func() core.Style {
			if mode := st.spectrumMode.Get(); mode == "off" || (mode == "play" && !st.playing.Get()) {
				return core.Style{Display: core.DisplayNone}
			}
			return core.Style{
				Position:      core.Absolute,
				Top:           core.Pt(0),
				Right:         core.Pt(0),
				Bottom:        core.Pt(0),
				Left:          core.Pt(0),
				ZIndex:        0,
				PointerEvents: core.PointerEventsNone,
			}
		},
		Children: []core.Node{
			core.Canvas{
				TestID: "specMain",
				Style:  core.Style{Width: core.Pct(100), Height: core.Pct(100)},
				Draw: func(d *core.Drawing, size core.Size) {
					drawSpectrum(d, size, st)
				},
			},
		},
	}
}

const specBarsMax = 96

// specSeed 是原型 seedFor 的 FNV-1a 变体（固定可复现）。
func specSeed(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h % 2147483647
}

// drawSpectrum 在 4Hz 假节拍下画近似包络（暂停冻结：暂停时 tick 不再推进 frame）。
func drawSpectrum(d *core.Drawing, size core.Size, st *state) {
	w, h := float32(size.Width), float32(size.Height)
	if w <= 0 || h <= 0 {
		return
	}
	frame := st.frame.Get()
	if !st.cfgBool("motion", true) {
		frame = 0 // 动效关闭：频谱停帧（静态包络）
	}
	_ = st.playing.Get()
	name := st.title.Get()

	n := int(math.Round(float64(w / 4.4)))
	if n < 44 {
		n = 44
	}
	if n > specBarsMax {
		n = specBarsMax
	}
	bw := float32(math.Floor(float64((w / float32(n)) * 0.58)))
	if bw < 1 {
		bw = 1
	}
	if bw > 2 {
		bw = 2
	}

	seed := specSeed(name + "|v4")
	bpm := float32(92 + int(specSeed(name)%76))
	energy := float32(1.0)
	state := seed
	rnd := func() float32 {
		state = (state*1103515245 + 12345) & 0x7fffffff
		return float32(state) / float32(0x7fffffff)
	}
	var phase, amp, wob [specBarsMax]float32
	for i := 0; i < specBarsMax; i++ {
		phase[i] = rnd() * 6.283
		amp[i] = energy * (0.35 + rnd()*0.65) * (1 - float32(i)/(float32(specBarsMax)*1.6))
		wob[i] = 0.5 + rnd()
	}

	base := h - 1
	areaH := base - 2
	slot := w / float32(n)
	beat := float32(frame) * 0.25 * (bpm / 60) * 6.2831855

	// 底部基线（TTPlayer 式 1px）。
	d.SetFillColor(core.RGBA(0x3C424E, 0.10)).FillRect(0, base, w, 1)

	ramp := accentRamp()
	grad := core.CanvasLinear(0, base, 0, base-areaH,
		core.GradientStop{Offset: 0, Color: core.RGB(ramp[0])},
		core.GradientStop{Offset: 0.45, Color: core.RGB(ramp[1])},
		core.GradientStop{Offset: 0.72, Color: core.RGB(ramp[2])},
		core.GradientStop{Offset: 0.90, Color: core.RGB(ramp[3])},
		core.GradientStop{Offset: 1, Color: core.RGB(ramp[4])},
	)
	vals := make([]float32, n)
	d.SetAlpha(0.14).SetFillGradient(grad)
	for i := 0; i < n; i++ {
		env := 0.5 + 0.5*float32(math.Sin(float64(beat*wob[i]+phase[i])))
		hi := 0.55 + 0.45*float32(math.Sin(float64(beat*2.7+phase[i]*1.7)))
		v := amp[i] * (env*0.72 + hi*0.28)
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		vals[i] = v
		bh := float32(math.Round(float64(v * areaH)))
		x := float32(math.Round(float64(float32(i)*slot + (slot-bw)/2)))
		if bh > 0 {
			d.FillRect(x, base-bh, bw, bh)
		}
	}
	d.SetAlpha(1)

	// 柱顶峰值保持小点（近似：略高于当前柱）。
	d.SetFillColor(core.RGBA(0x282E3A, 0.16))
	for i := 0; i < n; i++ {
		pv := vals[i] + 0.08
		if pv > 1 {
			pv = 1
		}
		py := base - float32(math.Round(float64(pv*areaH)))
		if py < base-1 {
			x := float32(math.Round(float64(float32(i)*slot + (slot-bw)/2)))
			d.FillRect(x, py, bw, 1)
		}
	}
}

// nowInfo 是封面 + 曲名/收藏 + 作者行 + 五圆钮/音量。
func nowInfo(st *state) core.Node {
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignStretch, Gap: 12,
			MinHeight: core.Pt(96), Position: core.Relative, ZIndex: 1,
		},
		Children: []core.Node{
			core.View{
				TestID: "coverBox",
				Style: core.Style{
					Width: core.Pt(96), Height: core.Pt(96), CornerRadius: 8, Overflow: core.Hidden,
					Gradients:   coverGradient(),
					BorderWidth: 1, BorderColor: core.RGBA(0x0F172A, 0.06),
					Shadows: []core.BoxShadow{{Offset: core.Point{Y: 6}, Blur: 18, Color: core.RGBA(0x000000, 0.22)}},
				},
				Children: []core.Node{
					core.Show{
						When: func() bool { return st.cover != nil && len(st.cover.Get()) > 0 },
						Then: func(*core.Scope) core.Node {
							return core.Image{
								TestID:     "coverImg",
								SourceFunc: func() core.ImageSource { return core.ImageSource{Data: st.cover.Get()} },
								ResizeMode: core.Cover,
								Style:      core.Style{Width: core.Pct(100), Height: core.Pct(100)},
							}
						},
					},
				},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column, Gap: 5},
				Children: []core.Node{
					// 第一行：曲名（marquee 位置）+ ♥ 收藏
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, MinWidth: core.Pt(0)},
						Children: []core.Node{
							core.View{
								TestID: "mqBox",
								Style:  core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Overflow: core.Hidden},
								Children: []core.Node{
									core.Text{
										TestID:      "mqText",
										ContentFunc: st.title.Get,
										Style: core.Style{
											FontSize: 15, FontWeight: core.FontWeightSemibold,
											Color: core.RGB(cText1), LetterSpacing: 0.2, LineHeight: 20,
										},
										MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
									},
								},
							},
							base.Button{
								TestID:  "btnFav",
								OnPress: func(core.PressEvent) { st.toggleCurrentFav() },
								StyleFunc: func() core.Style {
									s := core.Style{
										Width: core.Pt(28), Height: core.Pt(28), CornerRadius: 999,
										AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
										Hover: &core.Style{Background: core.RGB(cSurface2)},
									}
									if st.fav.Get() {
										s.Background = colAccentSoft()
									}
									return s
								},
								Children: []core.Node{
									core.Icon{
										SVG: lucide.Heart(),
										StyleFunc: func() core.Style {
											c := colText3()
											if st.fav.Get() {
												c = core.RGB(cAccentHi)
											}
											return core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: c}
										},
									},
								},
							},
						},
					},
					// 第二行：艺术家 · 专辑 · 年份（原型用 Span 分色；NSGo 无头模型不展开 Span.ContentFunc；这里用两个 Text 拼一行，颜色口径与原型一致）。
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinWidth: core.Pt(0)},
						Children: []core.Node{
							core.Text{
								TestID:      "niArtist",
								ContentFunc: st.artist.Get,
								Style:       core.Style{FontSize: 11, LineHeight: 15, Color: colText2()},
								MaxLines:    1, EllipsizeMode: core.EllipsizeTail,
							},
							core.Text{
								ContentFunc: func() string {
									return " · " + st.album.Get() + " · " + fmt.Sprintf("%d", st.year.Get())
								},
								Style:    core.Style{FontSize: 11, LineHeight: 15, Color: colText3()},
								MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
							},
						},
					},
					nowCtrl(st),
				},
			},
		},
	}
}

// nowCtrl 是播放控制行：随机 / 上一首 / 播放暂停 / 下一首 / 模式 + 音量。
func nowCtrl(st *state) core.Node {
	var volRef core.Ref
	// active 可选：钮处于激活态时显示 accent 底 + accent-hi 图标（原型 .cbtn.on）。
	circleBtn := func(testID string, svg *core.SVG, svgFunc func() *core.SVG, size core.Points, iconSize core.Points, bordered bool, onPress func(), active func() bool) core.Node {
		isOn := func() bool { return active != nil && active() }
		return base.Button{
			TestID: testID,
			OnPress: func(e core.PressEvent) {
				if onPress != nil {
					onPress()
				}
			},
			StyleFunc: func() core.Style {
				s := core.Style{
					Width: core.Pt(size), Height: core.Pt(size), CornerRadius: 999,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Hover:  &core.Style{Background: core.RGB(cSurface2)},
					Active: &core.Style{Opacity: core.Alpha(0.88)},
				}
				if bordered {
					s.BorderWidth = 1
					s.BorderColor = core.RGB(cBorder)
				}
				if isOn() {
					s.Background = colAccentSoft()
				}
				return s
			},
			Children: []core.Node{
				core.Icon{
					SVG: svg, SVGFunc: svgFunc,
					StyleFunc: func() core.Style {
						c := colText2()
						if isOn() {
							c = core.RGB(cAccentHi)
						}
						return core.Style{Width: core.Pt(iconSize), Height: core.Pt(iconSize), Color: c}
					},
				},
			},
		}
	}

	playBtn := base.Button{
		TestID: "play-pause",
		OnPress: func(core.PressEvent) {
			setPlaying(st, !st.playing.GetUntracked())
		},
		StyleFunc: func() core.Style {
			bg := core.RGB(cAccent)
			if st.playing.Get() {
				bg = core.RGB(cAccentHi)
			}
			return core.Style{
				Width: core.Pt(36), Height: core.Pt(36), CornerRadius: 999,
				Background:     bg,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Shadows:        []core.BoxShadow{{Offset: core.Point{Y: 4}, Blur: 14, Spread: -4, Color: core.RGBA(cAccent, 0.55)}},
				Hover:          &core.Style{Opacity: core.Alpha(0.92)},
				Active:         &core.Style{Opacity: core.Alpha(0.84)},
			}
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG {
					if st.playing.Get() {
						return lucide.Pause()
					}
					return lucide.Play()
				},
				StyleFunc: func() core.Style {
					c := core.RGB(0xFFFFFF)
					if st.playing.Get() {
						c = core.RGB(0x06251F)
					}
					return core.Style{Width: core.Pt(18), Height: core.Pt(18), Color: c}
				},
			},
		},
	}

	modeBtn := circleBtn("btnMode", nil, func() *core.SVG {
		m := st.mode.Get()
		if m < 0 || m >= len(fakeModes) {
			m = 0
		}
		return fakeModes[m].Icon()
	}, 30, 14, false, func() {
		setMode(st, (st.mode.GetUntracked()+1)%len(fakeModes))
	}, nil)

	volFill := core.View{
		TestID: "volFill",
		StyleFunc: func() core.Style {
			s := core.Style{Height: core.Pt(5), CornerRadius: 999}
			if st.muted.Get() {
				s.Width = core.Pct(0)
				s.Background = colText3()
			} else {
				s.Width = core.Pct(float32(st.volume.Get()))
				s.Gradients = accentFill()
			}
			return s
		},
	}

	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Margin: core.Edges{Top: 2}},
		Children: []core.Node{
			circleBtn("btnShuffle", lucide.Shuffle(), nil, 30, 14, false, func() {
				// 原型 main-v4.js：随机钮点击 = shuffle ↔ order 切换
				if st.mode.GetUntracked() == modeShuffle {
					setMode(st, 0)
				} else {
					setMode(st, modeShuffle)
				}
			}, func() bool { return st.mode.Get() == modeShuffle }),
			circleBtn("btnPrev", lucide.ChevronsLeft(), nil, 30, 14, true, func() { prevTrack(st) }, nil),
			playBtn,
			circleBtn("btnNext", lucide.ChevronsRight(), nil, 30, 14, true, func() { nextTrack(st) }, nil),
			modeBtn,
			core.View{
				TestID: "ncVol",
				Style:  core.Style{FlexGrow: 1, MinWidth: core.Pt(70), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, Margin: core.Edges{Left: 2}},
				Children: []core.Node{
					core.View{
						TestID: "volHit",
						Ref:    &volRef,
						OnPress: func(e core.PressEvent) {
							if st.ps == nil {
								return
							}
							if b, ok := volRef.Bounds(); ok && b.Size.Width > 0 {
								frac := float32(e.Position.X) / float32(b.Size.Width)
								frac = max(0, min(1, frac))
								_ = st.ps.SetVolume(int(frac * 100))
								if st.stream != nil {
									st.stream.SetVolume(frac)
									st.volume.Set(st.ps.Volume())
								}
								st.syncFromPlayer()
							}
						},
						OnPan: func(e core.PanEvent) {
							if st.ps == nil {
								return
							}
							if b, ok := volRef.Bounds(); ok && b.Size.Width > 0 {
								frac := float32(e.Position.X) / float32(b.Size.Width)
								frac = max(0, min(1, frac))
								if e.Phase == core.GestureEnded || e.Phase == core.GestureCancelled {
									_ = st.ps.SetVolume(int(frac * 100)) // 松手才落库（R03 ③）
								} else {
									st.ps.SetVolumeTransient(int(frac * 100)) // 拖动中不写库，防卡顿
								}
								st.volume.Set(st.ps.Volume())
								if st.stream != nil {
									st.stream.SetVolume(frac)
								}
							}
						},
						Style: core.Style{
							FlexGrow: 1, MinWidth: core.Pt(46), Height: core.Pt(18),
							Direction: core.Column, JustifyContent: core.JustifyCenter,
						},
						Children: []core.Node{
							core.View{
								TestID: "volBar",
								Style: core.Style{
									Height: core.Pt(5), CornerRadius: 999,
									Background: core.RGB(cSurface2), Overflow: core.Hidden,
									Shadows: []core.BoxShadow{{Inset: true, Spread: 1, Color: colHairline()}},
								},
								Children: []core.Node{volFill},
							},
						},
					},
					base.Button{
						TestID: "btnVolIcon",
						OnPress: func(core.PressEvent) {
							toggleMute(st)
						},
						Style: core.Style{
							Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 6,
							AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
							Hover: &core.Style{Background: core.RGB(cSurface2)},
						},
						Children: []core.Node{
							core.Icon{
								SVGFunc: func() *core.SVG {
									if st.muted.Get() {
										return lucide.VolumeX()
									}
									return lucide.Volume2()
								},
								StyleFunc: func() core.Style {
									c := colText2()
									if st.muted.Get() {
										c = core.RGB(cStateWarn)
									}
									return core.Style{Width: core.Pt(15), Height: core.Pt(15), Color: c}
								},
							},
						},
					},
				},
			},
		},
	}
}

// progRow 是进度行：当前时间 — 进度轨 — 总时长。
func progRow(st *state) core.Node {
	var progRef core.Ref
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9, Position: core.Relative, ZIndex: 1},
		Children: []core.Node{
			core.Text{TestID: "timeNow", ContentFunc: func() string { return clockText(st.elapsed.Get()) }, Style: mono10Text3()},
			core.View{
				TestID: "progHit",
				Ref:    &progRef,
				OnPress: func(e core.PressEvent) {
					if st.ps == nil {
						return
					}
					if b, ok := progRef.Bounds(); ok && b.Size.Width > 0 {
						frac := float32(e.Position.X) / float32(b.Size.Width)
						frac = max(0, min(1, frac))
						seekTo(st, time.Duration(float64(frac)*float64(st.total.Get())))
					}
				},
				OnPan: func(e core.PanEvent) {
					if st.ps == nil {
						return
					}
					b, ok := progRef.Bounds()
					if !ok || b.Size.Width <= 0 {
						return
					}
					frac := float32(e.Position.X) / float32(b.Size.Width)
					frac = max(0, min(1, frac))
					pos := time.Duration(float64(frac) * float64(st.total.Get()))
					if e.Phase == core.GestureEnded { // R03② 松手才提交跳转
						seekTo(st, pos)
						return
					}
					st.elapsed.Set(pos) // 拖动中仅预览
				},
				Style: core.Style{
					FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pt(18),
					Direction: core.Column, JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					core.View{
						TestID: "progress",
						Style: core.Style{
							Height: core.Pt(5), CornerRadius: 999,
							Background: core.RGB(cSurface2), Overflow: core.Hidden,
							Shadows: []core.BoxShadow{{Inset: true, Spread: 1, Color: colHairline()}},
						},
						Children: []core.Node{
							core.View{
								TestID: "progressFill",
								StyleFunc: func() core.Style {
									total := float64(st.total.Get())
									if total <= 0 {
										total = float64(fakeTotal)
									}
									frac := float32(float64(st.elapsed.Get()) / total)
									if frac < 0 {
										frac = 0
									}
									if frac > 1 {
										frac = 1
									}
									return core.Style{
										Width: core.Pct(frac * 100), Height: core.Pt(5), CornerRadius: 999,
										Gradients: accentFill(),
									}
								},
							},
						},
					},
				},
			},
			core.Text{TestID: "timeTotal", ContentFunc: func() string { return clockText(st.total.Get()) }, Style: mono10Text3()},
		},
	}
}

// panelList 是列表面板：tab 行 → 列头 → 曲目列表 → 底部工具条。
func panelList(cx *core.Scope, st *state) core.Node {
	return core.View{
		TestID: "panelList",
		Style: core.Style{
			FlexGrow: 1, MinHeight: core.Pt(0), Direction: core.Column, Gap: 7,
			Background: core.RGB(cWinBg),
			Padding:    core.Edges{Top: 9, Right: 12, Bottom: 10, Left: 12},
		},
		Children: []core.Node{
			tabsRow(st),
			listHead(st),
			listBody(cx, st),
			listTools(cx, st),
		},
	}
}

// tabsRow 是「我的收藏 / 音乐库 / 播放队列」+ 右侧汇总（7首 · 00:31:04 · 584.81MB）。
func tabsRow(st *state) core.Node {
	tab := func(testID, label, view string) core.Node {
		return base.Button{
			TestID:  testID,
			OnPress: func(core.PressEvent) { st.libView.Set(view); st.refreshQueue() },
			StyleFunc: func() core.Style {
				on := st.libView.Get() == view
				s := core.Style{
					Height: core.Pt(26), Padding: core.Edges{Left: 11, Right: 11}, CornerRadius: 999,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Hover: &core.Style{Background: core.RGB(cSurface2)},
				}
				if on {
					s.Background = core.RGB(cAccent)
					s.Hover = nil
				}
				return s
			},
			Children: []core.Node{
				core.Text{
					Content: label,
					StyleFunc: func() core.Style {
						ts := core.Style{FontSize: 11, Color: colText3()}
						if st.libView.Get() == view {
							ts.Color = core.RGB(0xFFFFFF)
							ts.FontWeight = core.FontWeightSemibold
						}
						return ts
					},
					MaxLines: 1,
				},
			},
		}
	}
	return core.View{
		TestID: "tabs",
		Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pt(26)},
		Children: []core.Node{
			tab("tabFav", "我的收藏", "fav"),
			tab("tabLibrary", "音乐库", "library"),
			tab("tabQueue", "播放队列", "queue"),
			core.View{Style: core.Style{FlexGrow: 1}},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					core.Text{TestID: "lmSum", ContentFunc: func() string { a, _ := queueSummary(st.queue.Get()); return a }, Style: mono10Text3()},
					core.Text{Content: "·", Style: core.Style{FontSize: 10, Color: core.RGBA(0x12161D, 0.21)}},
					core.Text{TestID: "lmSize", ContentFunc: func() string { _, b := queueSummary(st.queue.Get()); return b }, Style: mono10Text3()},
				},
			},
		},
	}
}

// listHead 是列头（点击排序，R01 ②）：# / 标题·艺术家 / 格式 / 时长。
func listHead(st *state) core.Node {
	th := func(testID, label, column string, width core.Points, flex bool, align core.TextAlign) core.Node {
		ts := core.Style{FontSize: 10, Color: colText3(), TextAlign: align}
		if flex {
			ts.FlexGrow = 1
			ts.MinWidth = core.Pt(0)
		} else {
			ts.Width = core.Pt(width)
		}
		return base.Button{
			TestID:  testID,
			OnPress: func(core.PressEvent) { st.setSort(column) },
			StyleFunc: func() core.Style {
				s := core.Style{
					Direction: core.Row, AlignItems: core.AlignCenter,
					Hover: &core.Style{Background: core.RGB(cSurface2)}, CornerRadius: 4,
				}
				s = s.Merge(ts)
				return s
			},
			Children: []core.Node{core.Text{
				ContentFunc: func() string {
					s := st.sort.Get()
					if s.Column != column {
						return label
					}
					if s.Desc {
						return label + " ↓"
					}
					return label + " ↑"
				},
				StyleFunc: func() core.Style {
					if st.sort.Get().Column == column {
						return core.Style{FontSize: 10, FontWeight: core.FontWeightSemibold, Color: core.RGB(cAccentHi), TextAlign: align}
					}
					return core.Style{FontSize: 10, Color: colText3(), TextAlign: align}
				},
				MaxLines: 1,
			}},
		}
	}
	return core.View{
		TestID: "listHead",
		Style: bottomDivider(core.Style{
			Height: core.Pt(22), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			Padding: core.Edges{Left: 6, Right: 8},
		}, colHairline()),
		Children: []core.Node{
			th("thTrack", "#", "track_no", 22, false, core.TextAlignCenter),
			th("thTitle", "标题 / 艺术家", "title", 0, true, core.TextAlignStart),
			th("thFmt", "格式", "bitrate_kbps", 52, false, core.TextAlignCenter),
			th("thDur", "时长", "duration_ms", 38, false, core.TextAlignEnd),
			core.View{TestID: "thAction", Style: core.Style{Width: core.Pt(24), Height: core.Pt(18), FlexShrink: core.NoShrink}},
		},
	}
}

// listBody 是带边框的曲目滚动区 + 隐藏空态卡。
func listBody(cx *core.Scope, st *state) core.Node {
	return core.View{
		TestID: "lBody",
		Style: core.Style{
			FlexGrow: 1, MinHeight: core.Pt(110), Position: core.Relative, Direction: core.Column,
		},
		Children: []core.Node{
			core.Scroll{
				TestID:        "listBody",
				HideIndicator: true,
				Style: core.Style{
					FlexGrow: 1, MinHeight: core.Pt(0),
					Background: core.RGB(cListBg), BorderWidth: 1, BorderColor: colHairline(),
					CornerRadius: 8, Padding: core.All(2),
				},
				Children: []core.Node{
					core.Each(
						func() []fakeTrack { return st.queue.Get() },
						func(t fakeTrack) string { return t.ID },
						func(_ *core.Scope, item func() fakeTrack, index func() int) core.Node {
							return queueRow(item, index, st)
						},
					),
				},
			},
			emptyState(),
		},
	}
}

// rowTitle 是列表行主标题：歌曲名 + 艺人名（无艺人时只显示歌曲名）。
func rowTitle(t fakeTrack) string {
	if t.Artist == "" {
		return t.Title
	}
	return fmt.Sprintf("%s - %s", t.Title, t.Artist)
}

// queueRow 是曲目双行条目（当前行用 4 根均衡器条 + accent 浅底 + 2px 左条）。行节点按曲目 id 复用（core.Each），所以所有随曲目/序号/播放态变化的内容都必须；通过 item()/index() 与 StyleFunc/ContentFunc/Show 响应式读取，避免闭包捕获旧值。
func queueRow(item func() fakeTrack, index func() int, st *state) core.Node {
	id := item().ID

	curFlag := func() bool { return item().CurrentSong }
	selFlag := func() bool { return st.libView.Get() == "queue" && st.selID != nil && st.selID.Get() == id }
	rowStyle := func() core.Style {
		cur := curFlag()
		sel := selFlag()
		row := core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			MinHeight: core.Pt(38), Padding: core.Edges{Top: 3, Right: 8, Bottom: 3, Left: 6},
			CornerRadius: 6,
		}
		if !cur && !sel && index()%2 == 1 && st.zebra != nil && st.zebra.Get() {
			row.Background = core.RGB(cListAlt)
		}
		if cur {
			if sel {
				row.Background = colAccentSoft()
			} else {
				row.Background = colAccentSoft12()
			}
			row.Shadows = []core.BoxShadow{{Offset: core.Point{X: 2}, Color: core.RGB(cAccent), Inset: true}}
			if sel {
				row.Shadows = append(row.Shadows, core.BoxShadow{Offset: core.Point{X: 2}, Color: core.RGB(0x5A6B86), Inset: true})
			}
		} else {
			if sel {
				row.Background = core.RGB(cListSel)
				row.Shadows = []core.BoxShadow{{Offset: core.Point{X: 2}, Color: core.RGB(0x5A6B86), Inset: true}}
			} else {
				row.Hover = &core.Style{Background: core.RGB(cListHover)}
			}
		}
		return row
	}

	// 当前行：4 根均衡器柱（原型 eq，静态高度仿截图）；其余显示序号。
	heights := []core.Points{6, 11, 8, 13}
	eq := make([]core.Node, 0, 4)
	for _, hh := range heights {
		eq = append(eq, core.View{
			Style: core.Style{Width: core.Pt(2.5), Height: core.Pt(hh), CornerRadius: 1, Background: core.RGB(cAccentHi)},
		})
	}
	num := core.View{
		Style: core.Style{Width: core.Pt(22), FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		Children: []core.Node{
			core.Show{
				When: curFlag,
				Then: func(*core.Scope) core.Node {
					return core.View{
						TestID: "row-eq",
						Style: core.Style{
							Width: core.Pt(22), Height: core.Pt(14), FlexShrink: core.NoShrink,
							Direction: core.Row, AlignItems: core.AlignEnd, JustifyContent: core.JustifyCenter, Gap: 1.5,
						},
						Children: eq,
					}
				},
				Else: func(*core.Scope) core.Node {
					return core.Text{
						ContentFunc: func() string { return fmt.Sprintf("%02d", index()+1) },
						Style: core.Style{
							Width: core.Pt(22), FlexShrink: core.NoShrink, FontSize: 11, FontFamily: core.FontMonospace,
							Color: colText3(), TextAlign: core.TextAlignCenter,
						},
					}
				},
			},
		},
	}

	titleLine := core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, MinWidth: core.Pt(0)},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string { return rowTitle(item()) },
				StyleFunc: func() core.Style {
					weight := core.FontWeightSemibold
					if curFlag() {
						weight = core.FontWeightBold
					}
					return core.Style{
						FontSize: 12, FontWeight: weight, Color: core.RGB(cText1), LineHeight: 18,
						FlexGrow: 1, MinWidth: core.Pt(0),
					}
				},
				MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
			},
			core.Show{When: func() bool { return item().Fav }, Then: func(*core.Scope) core.Node {
				return core.Icon{TestID: "rowFavMark-" + id, SVG: lucide.Heart(), Style: core.Style{Width: core.Pt(11), Height: core.Pt(11), FlexShrink: core.NoShrink, Color: core.RGB(cAccentHi)}}
			}},
		},
	}
	nm := core.View{
		Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column},
		Children: []core.Node{
			titleLine,
			core.Text{
				ContentFunc: func() string { return metaLine(item()) },
				Style: core.Style{
					FontSize: 10, Color: colText3(), LineHeight: 15,
				},
				MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
			},
		},
	}

	// 格式徽标：外层固定 52 宽居中，内层贴字描边（无取色值时只留弱文本）。
	badgeTextStyle := func() core.Style {
		s := core.Style{FontSize: 10, FontFamily: core.FontMonospace, LetterSpacing: 0.4}
		if c := item().BadgeColor; c != 0 {
			s.Color = core.RGB(c)
		} else {
			s.Color = colText3()
		}
		return s
	}
	badgeBoxStyle := func() core.Style {
		s := core.Style{
			Padding:      core.Edges{Top: 1, Right: 2, Bottom: 1, Left: 2},
			CornerRadius: 4, BorderWidth: 1, BorderColor: core.Transparent,
		}
		if c := item().BadgeColor; c != 0 {
			s.BorderColor = core.RGBA(c, 0.33)
		}
		return s
	}
	fm := core.View{
		Style: core.Style{Width: core.Pt(52), FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		Children: []core.Node{
			core.View{
				StyleFunc: badgeBoxStyle,
				Children: []core.Node{
					core.Text{ContentFunc: func() string { return item().Fmt }, StyleFunc: badgeTextStyle, MaxLines: 1},
				},
			},
		},
	}

	dur := core.Text{
		ContentFunc: func() string { return fmtDur(item().Dur) },
		Style: core.Style{
			Width: core.Pt(38), FlexShrink: core.NoShrink, FontSize: 11, FontFamily: core.FontMonospace,
			Color: colText3(), TextAlign: core.TextAlignEnd,
		},
	}

	// 操作列（时长之后）：音乐库=收藏，收藏/播放队列=删除。
	act := base.Button{
		TestID: "rowAct-" + id,
		OnPress: func(core.PressEvent) {
			if st.libView.GetUntracked() == "library" {
				st.toggleFavID(id)
			} else {
				st.removeID(id)
			}
		},
		StyleFunc: func() core.Style {
			s := core.Style{
				Width: core.Pt(24), Height: core.Pt(24), FlexShrink: core.NoShrink, CornerRadius: 6,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover: &core.Style{Background: core.RGB(cSurface2)},
			}
			if st.libView.Get() == "library" && item().Fav {
				s.Background = colAccentSoft()
			}
			return s
		},
		Children: []core.Node{core.Icon{
			SVGFunc: func() *core.SVG {
				if st.libView.Get() == "library" {
					return lucide.Heart()
				}
				return lucide.Trash()
			},
			StyleFunc: func() core.Style {
				c := colText3()
				if st.libView.Get() == "library" && item().Fav {
					c = core.RGB(cAccentHi)
				}
				return core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: c}
			},
		}},
	}

	return core.View{
		TestID: "row-" + id,
		// 选中行使用独立浅蓝底 + 灰蓝左条，不再用描边；播放行仍保留 accent 样式。selID 记录单击目标，供底部工具条移除/上移/下移明确作用对象。
		StyleFunc: rowStyle,
		OnPress: func(e core.PressEvent) {
			if st.ps == nil {
				return
			}
			if e.Clicks == 1 {
				if st.libView.GetUntracked() == "queue" {
					st.selID.Set(id) // 仅播放队列单击＝选中，不自动播（§4）
				} else {
					st.selID.Set("") // 其他页签的选中对工具条动作无效，不保留
				}
				return
			}
			if e.Clicks < 2 {
				return
			}
			if idNum, err := strconv.ParseInt(id, 10, 64); err == nil {
				_ = st.ps.PlayOrEnqueue(idNum)
				if st.libView.GetUntracked() == "queue" {
					st.selID.Set(id)
				} else {
					st.selID.Set("")
				}
				st.syncFromPlayer()
				publishNowPlaying(st.scope, st)
			}
		},
		Children: []core.Node{num, nm, fm, dur, act},
	}
}

// emptyState 是 R03/R05 空态卡（P3-2R 静态骨架不触发，保留结构供映射）。
func emptyState() core.Node {
	return core.View{
		TestID: "emptyState",
		Style: core.Style{
			Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
			Display: core.DisplayNone, Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Direction: core.Column, AlignItems: core.AlignCenter, Gap: 6,
					Padding:    core.Edges{Top: 22, Right: 30, Bottom: 22, Left: 30},
					Background: core.RGB(cPanel), BorderWidth: 1, BorderColor: core.RGB(cBorderStrong),
					BorderStyle: core.BorderDashed, CornerRadius: 10,
				},
				Children: []core.Node{
					core.View{TestID: "emptyIcon", Children: []core.Node{iconNode(lucide.ListMusic(), 24, colText3())}},
					core.Text{TestID: "emptyTitle", Content: "队列是空的", Style: core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1)}},
					core.Text{TestID: "emptySub", Content: "切到音乐库双击曲目，或把文件拖进来", Style: core.Style{FontSize: 10, Color: colText3(), TextAlign: core.TextAlignCenter}},
					base.Button{
						TestID: "btnGoLibrary",
						Style: core.Style{
							Height: core.Pt(24), Padding: core.Edges{Left: 10, Right: 10}, CornerRadius: 8,
							Background: core.RGB(cAccent), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
						},
						Children: []core.Node{core.Text{Content: "切到音乐库", Style: core.Style{FontSize: 11, FontWeight: core.FontWeightSemibold, Color: core.RGB(0xFFFFFF)}}},
					},
				},
			},
		},
	}
}

// listTools 是底部工具条：+ − ↑ ↓ list-x ｜ 快速搜索 ｜ 歌词开关。
func listTools(cx *core.Scope, st *state) core.Node {
	tbtn := func(testID string, svg *core.SVG, disabled func() bool, onPress func()) core.Node {
		return base.Button{
			TestID:   TestIDOr(testID),
			Disabled: disabled,
			OnPress: func(e core.PressEvent) {
				if onPress != nil {
					onPress()
				}
			},
			StyleFunc: func() core.Style {
				s := core.Style{
					Width: core.Pt(26), Height: core.Pt(26), FlexShrink: core.NoShrink, CornerRadius: 7,
					Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Hover:  &core.Style{Background: core.RGB(cSurface2), BorderColor: colFocus()},
					Active: &core.Style{Opacity: core.Alpha(0.88)},
				}
				if disabled() {
					s.Opacity = core.Alpha(0.38)
					s.Hover = nil
				}
				return s
			},
			Children: []core.Node{
				core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(13), Height: core.Pt(13), Color: colText2()}},
			},
		}
	}
	needSel := func() bool { return st.selID.Get() == "" }

	quickClear := base.Button{
		TestID:  "quickClear",
		OnPress: func(core.PressEvent) { st.query.Set("") },
		StyleFunc: func() core.Style {
			if st.query.Get() == "" {
				return core.Style{Display: core.DisplayNone}
			}
			return core.Style{
				Width: core.Pt(18), Height: core.Pt(18), CornerRadius: 999,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover: &core.Style{Background: core.RGB(cSurface2)},
			}
		},
		Children: []core.Node{
			iconNode(lucide.X(), 11, colText3()),
		},
	}

	lyricPill := base.Button{
		TestID:  "btnLyricPanel",
		OnPress: func(core.PressEvent) { toggleLyric(cx, st) },
		StyleFunc: func() core.Style {
			s := core.Style{
				Width: core.Pt(26), Height: core.Pt(26), FlexShrink: core.NoShrink, CornerRadius: 7,
				Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover: &core.Style{Background: core.RGB(cSurface2), BorderColor: colFocus()},
			}
			if st.lyricOpen.Get() {
				s.Background = colAccentSoft()
				s.BorderColor = colFocus()
				s.Hover = &core.Style{Background: colAccentSoft(), BorderColor: colFocus()}
			}
			return s
		},
		Children: []core.Node{
			core.Icon{
				SVG: lucide.TextAlignStart(),
				StyleFunc: func() core.Style {
					c := colText3()
					if st.lyricOpen.Get() {
						c = core.RGB(cAccentHi)
					}
					return core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: c}
				},
			},
		},
	}

	tabIs := func(view string) func() bool {
		return func() bool { return st.libView.Get() == view }
	}
	showOn := func(view string, node func() core.Node) core.Node {
		return core.Show{When: tabIs(view), Then: func(*core.Scope) core.Node { return node() }}
	}
	quickBox := core.View{
		TestID: "quickBox",
		Style: core.Style{
			FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pt(28), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
			Padding:    core.Edges{Left: 7, Right: 7},
			Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder), CornerRadius: 8,
		},
		Children: []core.Node{
			iconNode(lucide.Search(), 13, colText3()),
			core.Input{
				TestID:      "quickInput",
				Placeholder: "快速搜索（⌘F）",
				Value:       st.query.Get,
				Ref:         &st.searchRef, // h13 Ctrl+F/⌘F 聚焦目标
				OnChange:    func(text string) { st.query.Set(text); st.refreshQueue() },
				Style: core.Style{
					FlexGrow: 1, MinWidth: core.Pt(0), FontSize: 11,
					Color: core.RGB(cText1), PlaceholderColor: colText3(),
					Background: core.Transparent, Padding: core.All(0),
				},
			},
			quickClear,
		},
	}

	return core.View{
		TestID: "listTools",
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, Height: core.Pt(28), Padding: core.Edges{Top: 1},
		},
		Children: []core.Node{
			// 音乐库：添加收藏目录 + 重新扫描
			showOn("library", func() core.Node {
				b := tbtn("btnTbAdd", lucide.FolderPlus(), func() bool { return st.ls == nil }, func() { st.pickFolder() })
				if v, ok := b.(base.Button); ok {
					v.Hint = "添加收藏目录"
					return v
				}
				return b
			}),
			showOn("library", func() core.Node {
				return tbtn("btnTbRescan", lucide.RefreshCw(), func() bool { return st.ls == nil }, func() {
					st.rescanAll()
					st.notify("已重新扫描音乐库")
				})
			}),
			// 播放队列：上移 + 下移
			showOn("queue", func() core.Node { return tbtn("btnTbUp", lucide.ArrowUp(), needSel, func() { st.tbMoveSel(-1) }) }),
			showOn("queue", func() core.Node { return tbtn("btnTbDown", lucide.ArrowDown(), needSel, func() { st.tbMoveSel(1) }) }),
			// 所有 tab 公共：快速搜索 + 清空 + 歌词开关
			quickBox,
			tbtn("btnClearQueue", lucide.ListX(), func() bool { return st.queue.Get() == nil || len(st.queue.Get()) == 0 }, func() {
				// 清空当前 tab 列表 = 先弹确认（R05 ③ 用户口径）
				if st.libView.GetUntracked() == "queue" {
					st.confirmClear.Set(true)
				} else {
					st.clearQueueNow()
				}
			}),
			core.Text{TestID: "quickCount", Style: core.Style{Display: core.DisplayNone}},
			lyricPill,
		},
	}
}

// dropOverlay 是拖入文件遮罩（V2 钩子；原型 R05 样式：虚线框 + 中央卡）。
func dropOverlay(over func() bool) core.Node {
	return core.View{
		TestID: "drop-zone",
		StyleFunc: func() core.Style {
			if !over() {
				return core.Style{Display: core.DisplayNone}
			}
			return core.Style{
				Position: core.Absolute,
				Top:      core.Pt(12), Right: core.Pt(12), Bottom: core.Pt(12), Left: core.Pt(12),
				ZIndex:     60,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				CornerRadius: 18, BorderWidth: 2, BorderStyle: core.BorderDashed, BorderColor: core.RGB(cAccent),
				Background: core.RGBA(cBg, 0.55),
			}
		},
		Children: []core.Node{
			core.View{
				TestID: "dropCard",
				Style: core.Style{
					Direction: core.Column, AlignItems: core.AlignCenter, Gap: 5,
					Padding:    core.Edges{Top: 16, Right: 26, Bottom: 16, Left: 26},
					Background: core.RGB(cPanelRaised), BorderWidth: 1, BorderColor: colFocus(),
					CornerRadius: 10, Shadows: shadowL2(),
				},
				Children: []core.Node{
					core.Text{Content: "松开以加入队列", Style: core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1)}},
					core.Text{Content: "支持 MP3/AAC/ALAC/FLAC/WAV/AIFF/OGG/Opus", Style: core.Style{FontSize: 10, Color: colText3()}},
				},
			},
		},
	}
}

// dropBanner 是拖入完成后的顶部提示条（V2 可观测：路径列表；原型中为 toast，此处留在窗内）。
func dropBanner(st *state) core.Node {
	return core.View{
		TestID: "drop-list",
		StyleFunc: func() core.Style {
			base := core.Style{
				Position: core.Absolute, Top: core.Pt(40), Right: core.Pt(12), Left: core.Pt(12),
				ZIndex: 50, Direction: core.Column, Gap: 2,
				Padding:    core.Edges{Top: 7, Right: 10, Bottom: 7, Left: 10},
				Background: core.RGB(cPanelRaised), BorderWidth: 1, BorderColor: core.RGB(cBorder),
				CornerRadius: 10, Shadows: shadowL2(),
			}
			if len(st.dropped.Get()) == 0 {
				base.Display = core.DisplayNone
				return base
			}
			return base
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					n := len(st.dropped.Get())
					if n == 0 {
						return ""
					}
					return "已拖入 " + fmt.Sprintf("%d", n) + " 个文件"
				},
				Style: core.Style{FontSize: 11, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1)},
			},
			dropPathLine(st, 0),
			dropPathLine(st, 1),
			dropPathLine(st, 2),
		},
	}
}

func dropPathLine(st *state, idx int) core.Node {
	return core.Text{
		ContentFunc: func() string {
			cur := st.dropped.Get()
			if idx >= len(cur) {
				return ""
			}
			return shortHome(cur[idx])
		},
		Style:    core.Style{FontSize: 10, FontFamily: core.FontMonospace, Color: colText2()},
		MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
	}
}

// trayIcon 画菜单栏图标（swallow_music_icon.svg 完整版彩色图标，用户 2026-12-29 指定）。
func trayIcon(cx *core.Scope, st *state) core.Node {
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Width: core.Pt(30), Height: core.Pt(22),
		},
		Children: []core.Node{
			// 用户指定（2026-12-29 18:40）：托盘用 swallow_music_icon.svg 完整版图标（彩色）；内嵌 @3x PNG 缩至菜单栏高（保持纵横比）。
			core.Image{
				Source:         core.ImageSource{Data: trayMarkPNG},
				ElementsHidden: true,
				Style: core.Style{
					Width: core.Pt(20), Height: core.Pt(20),
				},
			},
		},
	}
}

// trayShape R24：按解析形态分派托盘内容（app=应用图标 / music=单色音符 / song=滚动文本）。
func trayShape(cx *core.Scope, st *state, kind string) core.Node {
	switch kind {
	case "song":
		return traySongView(cx, st)
	case "music":
		return trayMusicView(cx)
	}
	return trayIcon(cx, st)
}

// trayBarColor 菜单栏配色：View 内 cx.Dark() 报告菜单栏明暗（NSGo 文档口径）。
func trayBarColor(cx *core.Scope) core.Color {
	if cx.Dark() {
		return core.RGB(0xE6E6E6)
	}
	return core.RGB(0x4D4D4D)
}

// trayMusicView R24③：系统音乐图标（单色音符，随菜单栏明暗自适应，G4）。
func trayMusicView(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{
			Width: core.Pt(26), Height: core.Pt(22),
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{
			core.Icon{SVG: lucide.Music(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: trayBarColor(cx)}},
		},
	}
}

// traySongView R24②：「歌名 - 艺人名」文本窗 ≤120px（V4-2）。循环滚动＝双份文本 + 32px 间隔整体左移，滚过一份宽度即首尾对齐无缝衔接；偏移由 trayScroll 信号驱动（app.go startTrayLoop），暂停/不超出时偏移恒 0＝静止。
func traySongView(cx *core.Scope, st *state) core.Node {
	text := func() core.Node {
		return core.Text{
			ContentFunc: func() string { return st.trayText.Get() },
			MaxLines:    1,
			StyleFunc: func() core.Style {
				return core.Style{FontSize: 11, FontWeight: core.FontWeightMedium, Color: trayBarColor(cx)}
			},
		}
	}
	return core.View{
		TestID: "traySong",
		Style: core.Style{
			Width: core.Pt(trayTextWin + trayTextPad), Height: core.Pt(22),
			Padding:        core.Edges{Left: 6, Right: 6},
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyStart,
		},
		Children: []core.Node{
			core.View{
				// 文本窗：固定 120px 裁切，内容双份平移实现无缝循环。
				TestID: "traySongWin",
				Style:  core.Style{Width: core.Pt(trayTextWin), Height: core.Pt(16), Direction: core.Row, AlignItems: core.AlignCenter},
				Children: []core.Node{
					core.View{
						StyleFunc: func() core.Style {
							return core.Style{
								Direction:  core.Row,
								AlignItems: core.AlignCenter,
								Margin:     core.Edges{Left: core.Points(-st.trayScroll.Get())},
							}
						},
						Children: []core.Node{
							text(),
							core.View{Style: core.Style{Width: core.Pt(trayTextGap), FlexShrink: core.NoShrink}},
							text(),
						},
					},
				},
			},
		},
	}
}

// publishFake 用拖入的文件名换一条假元数据并重置进度。
func publishFake(cx *core.Scope, st *state, name string) {
	st.title.Set(strings.TrimSuffix(name, filepathExt(name)))
	st.elapsed.Set(0)
	publishNowPlaying(cx, st)
}

func filepathExt(p string) string {
	if i := strings.LastIndexByte(p, '.'); i >= 0 {
		return p[i:]
	}
	return ""
}

// TestIDOr 只是可读性占位（避免与字段名冲突的三目写法）。
func TestIDOr(s string) string { return s }

// seamBar 是磁吸缝上的「分离」钮（受支持磁吸开关控制显隐）：绝对定位跨缝，hover 淡入，seamEdge 定横竖排。
func seamBar(st *state, region, testID, seamEdge string, hover *core.Signal[bool]) core.Node {
	return core.Show{When: st.dockMagnetOnUI, Then: func(*core.Scope) core.Node {
		side := seamEdge == "left" || seamEdge == "right"
		return core.View{
			TestID: testID + "-seam",
			StyleFunc: func() core.Style {
				p := core.Style{Position: core.Absolute, ZIndex: 22, Opacity: core.Alpha(0),
					JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter,
					Transition: core.Transition{Duration: 150 * time.Millisecond, Properties: core.TransitionOpacity | core.TransitionTransform}}
				switch seamEdge {
				case "left":
					p.Top, p.Bottom, p.Left = core.Pt(0), core.Pt(0), core.Pt(-9)
					p.Width, p.Direction = core.Pt(18), core.Column
				case "right":
					p.Top, p.Bottom, p.Right = core.Pt(0), core.Pt(0), core.Pt(-9)
					p.Width, p.Direction = core.Pt(18), core.Column
				case "bottom":
					p.Bottom, p.Left, p.Right = core.Pt(-9), core.Pt(0), core.Pt(0)
					p.Height, p.Direction = core.Pt(18), core.Row
				default:
					p.Top, p.Left, p.Right = core.Pt(-9), core.Pt(0), core.Pt(0)
					p.Height, p.Direction = core.Pt(18), core.Row
				}
				if hover.Get() {
					p.Opacity = core.Alpha(1)
					p.Transform.Scale = 1
				} else {
					p.Transform.Scale = 0.86
				}
				return p
			},
			Children: []core.Node{seamBtn(st, region, testID, side)},
		}
	}}
}

func seamBtn(st *state, region, testID string, side bool) core.Node {
	dir := core.Row
	w, h := core.Pt(44), core.Pt(18)
	pad := core.Edges{Left: 7, Right: 7, Top: 1, Bottom: 1}
	label := []core.Node{core.Text{Content: "分离", Style: core.Style{FontSize: 8, Color: colText2()}}}
	if side {
		dir, w, h = core.Column, core.Pt(18), core.Pt(40)
		pad = core.Edges{Left: 1, Right: 1, Top: 7, Bottom: 7}
		label = []core.Node{
			core.Text{Content: "分", Style: core.Style{FontSize: 8, Color: colText2()}},
			core.Text{Content: "离", Style: core.Style{FontSize: 8, Color: colText2()}},
		}
	}
	return base.Button{TestID: testID, OnPress: func(core.PressEvent) { st.toggleDockRegion(region) },
		Style: core.Style{
			Width: w, Height: h, Padding: pad, CornerRadius: 99,
			Direction: dir, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 0,
			Background: core.RGB(cPanelRaised), BorderWidth: 1, BorderColor: core.RGB(cBorderStrong),
			Hover: &core.Style{Background: core.RGB(cSurface2), BorderColor: colFocus(), Color: core.RGB(cAccentHi)},
		},
		Children: label}
}
