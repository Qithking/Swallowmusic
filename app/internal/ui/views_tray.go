package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"strings"
	"swallowmusic/internal/appmodel"
)

// trayIcon 画菜单栏图标（swallow_music_icon.svg 完整版彩色图标，用户 2026-12-29 指定）。
// trayModel 是托盘渲染所需的状态子集（与 appmodel.TrayModel 同构）。
type trayModel interface {
	TrayText() *core.Signal[string]
	TrayScroll() *core.Signal[float64]
}

func trayIcon(cx *core.Scope, st trayModel) core.Node {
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
func trayShape(cx *core.Scope, st trayModel, kind string) core.Node {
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
func traySongView(cx *core.Scope, st trayModel) core.Node {
	text := func() core.Node {
		return core.Text{
			ContentFunc: func() string { return st.TrayText().Get() },
			MaxLines:    1,
			StyleFunc: func() core.Style {
				return core.Style{FontSize: 11, FontWeight: core.FontWeightMedium, Color: trayBarColor(cx)}
			},
		}
	}
	return core.View{
		TestID: "traySong",
		Style: core.Style{
			Width: core.Pt(appmodel.TrayTextWin + appmodel.TrayTextPad), Height: core.Pt(22),
			Padding:        core.Edges{Left: 6, Right: 6},
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyStart,
		},
		Children: []core.Node{
			core.View{
				// 文本窗：固定 120px 裁切，内容双份平移实现无缝循环。
				TestID: "traySongWin",
				Style:  core.Style{Width: core.Pt(appmodel.TrayTextWin), Height: core.Pt(16), Direction: core.Row, AlignItems: core.AlignCenter},
				Children: []core.Node{
					core.View{
						StyleFunc: func() core.Style {
							return core.Style{
								Direction:  core.Row,
								AlignItems: core.AlignCenter,
								Margin:     core.Edges{Left: core.Points(-st.TrayScroll().Get())},
							}
						},
						Children: []core.Node{
							text(),
							core.View{Style: core.Style{Width: core.Pt(appmodel.TrayTextGap), FlexShrink: core.NoShrink}},
							text(),
						},
					},
				},
			},
		},
	}
}

// publishFake 用拖入的文件名换一条假元数据并重置进度。
func publishFake(cx *core.Scope, st Model, name string) {
	st.Title().Set(strings.TrimSuffix(name, filepathExt(name)))
	st.Elapsed().Set(0)
	st.PublishNowPlaying(cx)
}
