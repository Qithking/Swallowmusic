package main

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// mainView 是 V1 主窗 + V2 拖入的界面（深色占位播放区）。
func mainView(cx *core.Scope, st *state) core.Node {
	dropOver := core.NewSignal(cx, false)
	return core.View{
		TestID: "main-root",
		Style: core.Style{
			FlexGrow: 1, Direction: core.Column, Padding: core.Symmetric(16, 18), Gap: 14,
			Background: core.RGB(colorBG), Color: core.RGB(colorText),
		},
		// V2：整窗接收系统文件管理器拖入的音频文件。
		OnFileDragEnter: func() { dropOver.Set(true) },
		OnFileDragLeave: func() { dropOver.Set(false) },
		OnFileDrop: func(uris []string) {
			dropOver.Set(false)
			paths := droppedPaths(uris)
			st.dropped.Set(paths)
			if len(paths) > 0 {
				publishFake(cx, st, baseName(paths[0]))
			}
		},
		Children: []core.Node{
			titleBar(cx, st),
			trackHeader(cx, st),
			progressBar(cx, st),
			spectrumRow(cx, st),
			dropList(cx, st, dropOver.Get),
			statusFooter(cx, st),
		},
	}
}

// titleBar 是自绘标题栏（V1 无边框窗口必须自己拖窗）。
func titleBar(cx *core.Scope, st *state) core.Node {
	return core.View{
		Style:   core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Height: core.Pt(28)},
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Children: []core.Node{
			dot(colorAccent, 10),
			core.Text{Content: "SwallowMusic · 首日验证样张", Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: core.RGB(colorText)}},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Text{ContentFunc: func() string {
				if st.playing.Get() {
					return "播放中"
				}
				return "已暂停"
			}, Style: core.Style{FontSize: 11, Color: core.RGB(colorMuted)}},
		},
	}
}

// trackHeader 是假曲目名 + 封面占位。
func trackHeader(cx *core.Scope, st *state) core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12},
		Children: []core.Node{
			core.View{
				TestID: "cover",
				Style: core.Style{Width: core.Pt(64), Height: core.Pt(64), CornerRadius: 8,
					Gradients:  []core.Gradient{core.LinearGradient(135, core.RGB(colorAccent), core.RGB(0x0e7490))},
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
				Children: []core.Node{core.Icon{SVG: lucide.Music(), Style: core.Style{Width: core.Pt(26), Height: core.Pt(26), Color: core.RGB(colorBG)}}},
			},
			core.View{Style: core.Style{FlexGrow: 1, Direction: core.Column, Gap: 3}, Children: []core.Node{
				core.Text{TestID: "title", ContentFunc: st.title.Get, Style: core.Style{FontSize: 16, FontWeight: core.FontWeightBold, Color: core.RGB(colorText)}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail},
				core.Text{TestID: "artist", ContentFunc: func() string { return st.artist.Get() + " · " + st.album.Get() }, Style: core.Style{FontSize: 12, Color: core.RGB(colorMuted)}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail},
			}},
		},
	}
}

// progressBar 是假进度条。
func progressBar(cx *core.Scope, st *state) core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: 6}, Children: []core.Node{
		core.View{TestID: "progress-track", Style: core.Style{Height: core.Pt(6), CornerRadius: 999, Background: core.RGB(colorSurface), Overflow: core.Hidden},
			Children: []core.Node{core.View{TestID: "progress-fill", StyleFunc: func() core.Style {
				frac := float32(float64(st.elapsed.Get()) / float64(fakeTotal))
				return core.Style{Width: core.Pct(100 * frac), Height: core.Pt(6), CornerRadius: 999, Background: core.RGB(colorAccent)}
			}}}},
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
			core.Text{TestID: "clock", ContentFunc: func() string { return clockText(st.elapsed.Get()) }, Style: smallMuted()},
			core.Text{Content: clockText(fakeTotal), Style: smallMuted()},
		}},
	}}
}

// transportRow 是占位播放钮组（上一首/播放暂停/下一首）。
func transportRow(cx *core.Scope, st *state) core.Node {
	iconBtn := func(svg *core.SVG, testID string, onPress func()) core.Node {
		return base.Button{TestID: testID, OnPress: func(core.PressEvent) { onPress() },
			Style: core.Style{Width: core.Pt(44), Height: core.Pt(44), CornerRadius: 999, Background: core.RGB(colorSurface),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Active: &core.Style{Background: core.RGBA(colorAccent, 0.25)}},
			Children: []core.Node{core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(18), Height: core.Pt(18), Color: core.RGB(colorText)}}}}
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 14}, Children: []core.Node{
		iconBtn(lucide.SkipBack(), "prev", func() { st.elapsed.Set(0); publishNowPlaying(cx, st) }),
		base.Button{TestID: "play-pause",
			OnPress: func(core.PressEvent) { setPlaying(cx, st, !st.playing.Get()) },
			Style: core.Style{Width: core.Pt(56), Height: core.Pt(56), CornerRadius: 999, Background: core.RGB(colorAccent),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Active: &core.Style{Opacity: core.Alpha(0.85)}},
			Children: []core.Node{core.Icon{SVGFunc: func() *core.SVG {
				if st.playing.Get() {
					return lucide.Pause()
				}
				return lucide.Play()
			}, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), Color: core.RGB(colorBG)}}}},
		iconBtn(lucide.SkipForward(), "next", func() { st.elapsed.Set(0); publishNowPlaying(cx, st) }),
	}}
}

// spectrumRow 是频谱占位动画条（V1 的动画能力证明）。
func spectrumRow(cx *core.Scope, st *state) core.Node {
	bars := make([]core.Node, 0, barCount)
	for i := range barCount {
		i := i
		bars = append(bars, core.View{StyleFunc: func() core.Style {
			h := core.Pt(4)
			if st.playing.Get() {
				h = core.Pt(barHeight(st.frame.Get(), i))
			}
			return core.Style{Width: core.Pt(14), Height: h, CornerRadius: 6,
				Background: core.RGBA(colorAccent, 0.85)}
		}})
	}
	return core.View{TestID: "spectrum", Style: core.Style{Height: core.Pt(44), Direction: core.Row, AlignItems: core.AlignEnd, JustifyContent: core.JustifySpaceBetween, Padding: core.Edges{Right: 6, Left: 6}},
		Children: bars}
}

// dropList 显示 V2 拖入的路径列表（只验证拿得到路径）。
func dropList(cx *core.Scope, st *state, over func() bool) core.Node {
	return core.View{TestID: "drop-zone", StyleFunc: func() core.Style {
		s := core.Style{FlexGrow: 1, Direction: core.Column, Gap: 6, Padding: core.All(10), CornerRadius: 8,
			Background: core.RGB(colorSurface), BorderWidth: 1, BorderStyle: core.BorderDashed, BorderColor: core.RGBA(colorMuted, 0.5)}
		if over() {
			s.BorderColor = core.RGB(colorAccent)
		}
		return s
	}, Children: []core.Node{
		core.Text{ContentFunc: func() string {
			n := len(st.dropped.Get())
			if n == 0 {
				return "把音频文件拖进来（V2 验证）"
			}
			return "拖入 " + itoa(n) + " 个文件："
		}, Style: smallMuted()},
		core.Scroll{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			core.View{TestID: "drop-list", Style: core.Style{Direction: core.Column, Gap: 4}, Children: func() []core.Node {
				var rows []core.Node
				for _, p := range st.dropped.Get() {
					rows = append(rows, core.Text{Content: shortHome(p), Style: core.Style{FontSize: 11, Color: core.RGB(colorText)}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail})
				}
				if rows == nil {
					rows = append(rows, core.Text{Content: "…支持 mp3 / flac / m4a / wav…", Style: smallMuted()})
				}
				return rows
			}()},
		}},
	}}
}

// statusFooter 汇总 V4/V5 与持久层骨架状态。
func statusFooter(cx *core.Scope, st *state) core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
		transportRow(cx, st),
		core.Text{TestID: "device-status", ContentFunc: st.devices.Get, Style: smallMuted()},
		core.Text{TestID: "media-status", ContentFunc: func() string { return "系统命令: " + st.lastCmd.Get() }, Style: smallMuted()},
		core.Text{TestID: "db-status", ContentFunc: func() string { return "SQLite: " + st.dbInfo.Get() }, Style: smallMuted()},
	}}
}

// miniView 是 V3 的 mini 面板（约 320×204），与主窗共享同一组 signal。
func miniView(cx *core.Scope, st *state) core.Node {
	return core.View{TestID: "mini-root", Style: core.Style{Width: core.Pt(320), Height: core.Pt(204), Direction: core.Column,
		Padding: core.Symmetric(14, 16), Gap: 10, Background: core.RGB(colorBG), Color: core.RGB(colorText)},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
				dot(colorAccent, 8),
				core.Text{Content: "SwallowMusic mini", Style: core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold}},
				core.View{Style: core.Style{FlexGrow: 1}},
				core.Text{Content: miniKey, Style: smallMuted()},
			}},
			core.Text{TestID: "mini-title", ContentFunc: st.title.Get, Style: core.Style{FontSize: 14, FontWeight: core.FontWeightBold}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail},
			core.View{TestID: "mini-progress", Style: core.Style{Height: core.Pt(4), CornerRadius: 999, Background: core.RGB(colorSurface), Overflow: core.Hidden},
				Children: []core.Node{core.View{StyleFunc: func() core.Style {
					return core.Style{Width: core.Pct(100 * float32(float64(st.elapsed.Get())/float64(fakeTotal))), Height: core.Pt(4), CornerRadius: 999, Background: core.RGB(colorAccent)}
				}}}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				core.Text{TestID: "mini-clock", ContentFunc: func() string { return clockText(st.elapsed.Get()) + " / " + clockText(fakeTotal) }, Style: smallMuted()},
				core.View{Style: core.Style{FlexGrow: 1}},
				base.Button{TestID: "mini-play", OnPress: func(core.PressEvent) { setPlaying(cx, st, !st.playing.Get()) },
					Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), CornerRadius: 999, Background: core.RGB(colorAccent),
						AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
					Children: []core.Node{core.Icon{SVGFunc: func() *core.SVG {
						if st.playing.Get() {
							return lucide.Pause()
						}
						return lucide.Play()
					}, Style: core.Style{Width: core.Pt(18), Height: core.Pt(18), Color: core.RGB(colorBG)}}}},
				base.Button{TestID: "mini-open", OnPress: func(core.PressEvent) {
					if st.main != nil {
						st.main.Show()
						st.main.Focus()
					}
				}, Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), CornerRadius: 999, Background: core.RGB(colorSurface),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
					Children: []core.Node{core.Icon{SVG: lucide.ListMusic(), Style: core.Style{Width: core.Pt(18), Height: core.Pt(18), Color: core.RGB(colorText)}}}},
			}},
		}}
}

// trayIcon 画菜单栏图标（模板色跟随菜单栏明暗）。
func trayIcon(cx *core.Scope, st *state) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Width: core.Pt(30), Height: core.Pt(22)},
		Children: []core.Node{core.Icon{SVG: lucide.Music(), StyleFunc: func() core.Style {
			c := core.RGB(0x000000)
			if cx.Dark() {
				c = core.RGB(0xffffff)
			}
			return core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: c}
		}}}}
}

// publishFake 用拖入的文件名换一条假元数据（让 V2 与 V5 串起来看效果）。
func publishFake(cx *core.Scope, st *state, name string) {
	st.title.Set(strings.TrimSuffix(name, filepathExt(name)))
	publishNowPlaying(cx, st)
}

func filepathExt(p string) string {
	if i := strings.LastIndexByte(p, '.'); i >= 0 {
		return p[i:]
	}
	return ""
}

func dot(color uint32, size core.Points) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: 999, Background: core.RGB(color)}}
}

func smallMuted() core.Style {
	return core.Style{FontSize: 11, Color: core.RGB(colorMuted)}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	b = append(b, digits...)
	return string(b)
}
