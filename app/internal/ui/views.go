package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"strings"
	"swallowmusic/internal/appmodel"
	"time"
)

// mainView 是主窗（磁吸组合 frame0，03 #10/#16）：尺寸与布局随组合与方位动态变化。
func mainView(cx *core.Scope, st Model) core.Node {
	touchPalette(st)
	return core.View{
		TestID: "main-root",
		StyleFunc: func() core.Style {
			w, h, _ := st.MainLayoutSizeDir()
			return core.Style{
				Width: core.Pt(w), Height: core.Pt(h),
				Direction:  core.Column, // 统一标题栏恒在主窗最上方，下方为区域段 body
				Position:   core.Relative,
				Background: core.RGB(cWinBg), BorderWidth: 1,
				BorderColor: core.RGB(cBorder), CornerRadius: 14,
				Overflow: core.Hidden,
			}
		},
		OnFileDragEnter: func() { st.DropOver().Set(true) },
		OnFileDragLeave: func() { st.DropOver().Set(false) },
		OnFileDrop: func(uris []string) {
			st.DropOver().Set(false)
			paths := appmodel.DroppedPaths(uris)
			st.Dropped().Set(paths)
			if len(paths) > 0 {
				st.IntakeFiles(paths)
				st.SyncFromPlayer()
			}
		},
		Children: []core.Node{
			statusHooks(st),
			core.Dynamic(func(cx *core.Scope) core.Node {
				w, h, dir := st.MainBodySizeDir()
				return core.View{
					Style:    core.Style{Width: core.Pt(w), Height: core.Pt(h), Direction: dir, FlexShrink: core.NoShrink},
					Children: mainRegionChildren(st, cx),
				}
			}),
			dropBanner(st),
			dropOverlay(st.DropOver().Get),
			clearConfirmDialog(cx, st),
		},
	}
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
	w, h, dir := appmodel.JoinSize(a.w, a.h, b.w, b.h, edge)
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
func mainRegionChildren(st Model, cx *core.Scope) []core.Node {
	g := st.DockGroups().Get()
	listIn := appmodel.InMainGroup(g, appmodel.RegionList) && st.ListOpen().Get()
	lyricIn := appmodel.InMainGroup(g, appmodel.RegionLyric)
	nowS := st.SegSizeOf(appmodel.RegionNow)
	lEdge := st.EdgeOf(appmodel.RegionList)
	yEdge0 := st.EdgeOf(appmodel.RegionLyric)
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
		ys := st.SegSizeOf(appmodel.RegionLyric)
		lyricSeg := dockNode{node: lyricColumn(st, yEdge0), w: ys.X, h: ys.Y}
		inner := joinDockSeg(playSeg, lyricSeg, yEdge0)
		colNode := dockNode{
			node: core.View{
				Style:    core.Style{Direction: core.Column, Width: core.Pt(inner.w), Height: core.Pt(inner.h + appmodel.TitleBarH), FlexShrink: core.NoShrink},
				Children: []core.Node{titleBar(cx, st), inner.node},
			},
			w: inner.w, h: inner.h + appmodel.TitleBarH,
		}
		ls := st.SegSizeOf(appmodel.RegionList)
		listStyle := dockSegStyle(core.Row, ls.X, ls.Y)
		listStyle.ZIndex = 30
		listSeg := dockNode{
			node: core.View{
				TestID:       "list-dock-seg",
				Style:        listStyle,
				OnMouseEnter: func(core.MouseEvent) { st.SeamListHover().Set(true) },
				OnMouseLeave: func(core.MouseEvent) { st.SeamListHover().Set(false) },
				Children: []core.Node{
					seamBar(st, appmodel.RegionList, "undock-list", appmodel.OppositeEdge(lEdge), st.SeamListHover()),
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
		ls := st.SegSizeOf(appmodel.RegionList)
		listStyle := dockSegStyle(lDir, ls.X, ls.Y)
		listStyle.ZIndex = 30 // 高于兄弟播放段，保证跨缝分离钮不被后绘制段盖住
		listSeg := core.View{
			TestID:       "list-dock-seg",
			Style:        listStyle,
			OnMouseEnter: func(core.MouseEvent) { st.SeamListHover().Set(true) },
			OnMouseLeave: func(core.MouseEvent) { st.SeamListHover().Set(false) },
			Children: []core.Node{
				seamBar(st, appmodel.RegionList, "undock-list", appmodel.OppositeEdge(lEdge), st.SeamListHover()),
				panelList(cx, st),
			},
		}
		base = joinDockSeg(playSeg, dockNode{node: listSeg, w: ls.X, h: ls.Y}, lEdge)
	}
	baseWithTitle := dockNode{
		node: core.View{
			Style:    core.Style{Direction: core.Column, Width: core.Pt(base.w), Height: core.Pt(base.h + appmodel.TitleBarH), FlexShrink: core.NoShrink},
			Children: []core.Node{titleBar(cx, st), base.node},
		},
		w: base.w, h: base.h + appmodel.TitleBarH,
	}
	if !lyricIn {
		return []core.Node{baseWithTitle.node}
	}
	yEdge := st.EdgeOf(appmodel.RegionLyric)
	ys := st.SegSizeOf(appmodel.RegionLyric)
	lyricSeg := dockNode{node: lyricColumn(st, yEdge), w: ys.X, h: ys.Y}
	return []core.Node{joinDockSeg(baseWithTitle, lyricSeg, yEdge).node}
}

// lyricColumn 歌词段（并入主窗或融入列表窗）：按所在容器方向定宽/高，分离钮在朝向宿主的缝上。
func lyricColumn(st Model, edge string) core.Node {
	dir := core.Column
	if edge == "left" || edge == "right" {
		dir = core.Row
	}
	seamSide := appmodel.OppositeEdge(edge)
	ys := st.SegSizeOf(appmodel.RegionLyric)
	s := dockSegStyle(dir, ys.X, ys.Y)
	s.ZIndex = 30 // 高于相邻兄弟段，歌词在左/上时分离钮伸出部分不被遮挡
	return core.View{
		TestID:       "lyric-column",
		Style:        s,
		OnMouseEnter: func(core.MouseEvent) { st.SeamLyricHover().Set(true) },
		OnMouseLeave: func(core.MouseEvent) { st.SeamLyricHover().Set(false) },
		Children: []core.Node{
			seamBar(st, appmodel.RegionLyric, "undock-lyric-seam", seamSide, st.SeamLyricHover()),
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

func listView(cx *core.Scope, st Model) core.Node {
	touchPalette(st)
	return core.View{
		TestID: "list-root",
		StyleFunc: func() core.Style {
			w, h, dir := st.ListWindowLayout()
			return core.Style{
				Width: core.Pt(w), Height: core.Pt(h),
				Direction: dir, Position: core.Relative,
				Background: core.RGB(cWinBg), BorderWidth: 1,
				BorderColor: core.RGB(cBorder), CornerRadius: 14, Overflow: core.Hidden,
			}
		},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			w, h, dir := st.ListWindowLayout()
			return core.View{
				Style:    core.Style{Width: core.Pt(w), Height: core.Pt(h), Direction: dir, FlexShrink: core.NoShrink},
				Children: listRegionChildren(st, cx),
			}
		})},
	}
}

// listRegionChildren 列表窗内容：列表段 + 并排歌词段（按方位嵌套）。
func listRegionChildren(st Model, cx *core.Scope) []core.Node {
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
					pinButton("btnPinList", st.PinList(), func() { st.TogglePin("list") }),
					base.Button{TestID: "btnListWinClose", OnPress: func(core.PressEvent) { st.SetListOpen(false) },
						Style:    core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Hover: &core.Style{Background: core.RGB(cSurface2)}},
						Children: []core.Node{core.Icon{SVG: lucide.X(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: core.RGB(cIcon)}}}},
				},
			},
			panelList(cx, st),
		},
	}
	lS := st.SegSizeOf(appmodel.RegionList)
	if appmodel.InLyricListGroup(st.DockGroups().Get()) && !appmodel.InMainGroup(st.DockGroups().Get(), appmodel.RegionLyric) {
		yEdge := st.EdgeOf(appmodel.RegionLyric)
		dir := core.Column
		if yEdge == "left" || yEdge == "right" {
			dir = core.Row
		}
		yS := st.SegSizeOf(appmodel.RegionLyric)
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

// msgNotify 是工具条动作的窗内轻提示（复用 V2 提示条样式；st.Msg() 4s 自清）。
func msgNotify(st Model) core.Node {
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
			if st.Msg().Get() == "" {
				s.Display = core.DisplayNone
			}
			return s
		},
		Children: []core.Node{
			core.Text{ContentFunc: func() string { return st.Msg().Get() },
				Style: core.Style{FontSize: 11, Color: core.RGB(cText1)}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail},
		},
	}
}

// clearConfirmDialog 清空队列二次确认（R05 ③ 用户口径：需要用户确认）。
func clearConfirmDialog(cx *core.Scope, st Model) core.Node {
	return core.Show{When: st.ConfirmClear().Get, Then: func(c *core.Scope) core.Node {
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
							base.Button{TestID: "clearCancel", OnPress: func(core.PressEvent) { st.ConfirmClear().Set(false) },
								Style: core.Style{
									Height: core.Pt(30), Padding: core.Edges{Left: 16, Right: 16}, CornerRadius: 8,
									Background: core.RGB(cPanelRaised), BorderWidth: 1, BorderColor: core.RGB(cBorder),
									Hover: &core.Style{BorderColor: core.RGB(cBorderStrong)},
								},
								Children: []core.Node{core.Text{Content: "取消", Style: core.Style{FontSize: 12, Color: core.RGB(cText1)}}}},
							base.Button{TestID: "clearConfirm",
								OnPress: func(core.PressEvent) { st.ConfirmClear().Set(false); st.ClearQueueNow() },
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
func statusHooks(st Model) core.Node {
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
			core.Text{TestID: "device-status", ContentFunc: st.Devices().Get, Style: hookStyle},
			core.Text{TestID: "media-status", ContentFunc: func() string { return "系统命令: " + st.LastCmd().Get() }, Style: hookStyle},
			core.Text{TestID: "db-status", ContentFunc: func() string { return "SQLite: " + st.DbInfo().Get() }, Style: hookStyle},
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
func titleBar(cx *core.Scope, st Model) core.Node {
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

	hideMain := func() { st.HideRegions() }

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
			tbBtn("btnSettings", lucide.Settings(), nil, nil, func(e core.PressEvent) { st.ShowMainMenu(cx, e.PagePosition) }),
			tbBtn("btnPanelToggle", nil, func() *core.SVG {
				if st.ListOpen().Get() {
					return lucide.PanelBottomClose()
				}
				return lucide.PanelBottom()
			}, st.ListOpen().Get, func(core.PressEvent) { st.SetListOpen(!st.ListOpen().GetUntracked()) }),
			tbBtn("btnLyricBar", nil, func() *core.SVG {
				if st.LyricOpen().Get() {
					return lucide.PanelRightClose()
				}
				return lucide.PanelRight()
			}, st.LyricOpen().Get, func(core.PressEvent) { st.ToggleLyric(cx) }),
			core.Icon{TestID: "tbLogo", SVG: swallowMark(), Style: core.Style{Width: core.Pt(15), Height: core.Pt(13), Color: core.RGB(cAccent)}}, // 品牌燕形
			core.View{Style: core.Style{FlexGrow: 1}},
			core.View{TestID: "tbScan", Style: core.Style{Width: core.Pt(0), Height: core.Pt(0)}},
			pinButton("btnPinMain", st.PinMain(), func() { st.TogglePin("main") }),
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

func filepathExt(p string) string {
	if i := strings.LastIndexByte(p, '.'); i >= 0 {
		return p[i:]
	}
	return ""
}

// TestIDOr 只是可读性占位（避免与字段名冲突的三目写法）。
func TestIDOr(s string) string { return s }

// seamBar 是磁吸缝上的「分离」钮（受支持磁吸开关控制显隐）：绝对定位跨缝，hover 淡入，seamEdge 定横竖排。
func seamBar(st Model, region, testID, seamEdge string, hover *core.Signal[bool]) core.Node {
	return core.Show{When: st.DockMagnetOnUI, Then: func(*core.Scope) core.Node {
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

func seamBtn(st Model, region, testID string, side bool) core.Node {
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
	return base.Button{TestID: testID, OnPress: func(core.PressEvent) { st.ToggleDockRegion(region) },
		Style: core.Style{
			Width: w, Height: h, Padding: pad, CornerRadius: 99,
			Direction: dir, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 0,
			Background: core.RGB(cPanelRaised), BorderWidth: 1, BorderColor: core.RGB(cBorderStrong),
			Hover: &core.Style{Background: core.RGB(cSurface2), BorderColor: colFocus(), Color: core.RGB(cAccentHi)},
		},
		Children: label}
}
