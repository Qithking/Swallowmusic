package main

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// miniView 是 320×204 的 mini 播放面板（托盘/菜单栏下拉，macOS 布局）。
func miniView(cx *core.Scope, st *state) core.Node {
	showMain := func() {
		if st.main != nil {
			st.main.Show()
			st.main.Focus()
		}
	}

	// 进度/音量占比（0..1）。
	progressFrac := func() float32 {
		total := float64(st.total.Get())
		if total <= 0 {
			return 0
		}
		f := float32(float64(st.elapsed.Get()) / total)
		if f < 0 {
			f = 0
		}
		if f > 1 {
			f = 1
		}
		return f
	}
	volFrac := func() float32 {
		if st.muted.Get() {
			return 0
		}
		return 0.62
	}

	// 小圆钮（上一曲 / 下一曲）。
	circleBtn := func(testID string, svg *core.SVG, size core.Points, iconSize core.Points, onPress func()) core.Node {
		return base.Button{
			TestID: testID,
			OnPress: func(core.PressEvent) {
				if onPress != nil {
					onPress()
				}
			},
			Style: core.Style{
				Width: core.Pt(26), Height: core.Pt(26), FlexShrink: core.NoShrink, CornerRadius: 999,
				Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover:  &core.Style{BorderColor: core.RGB(cBorderStrong)},
				Active: &core.Style{Opacity: core.Alpha(0.86)},
			},
			Children: []core.Node{
				core.Icon{
					SVG:   svg,
					Style: core.Style{Width: core.Pt(iconSize), Height: core.Pt(iconSize), Color: colText2()},
				},
			},
		}
	}

	modeLabel := func() string {
		m := st.mode.Get()
		if m < 0 || m >= len(fakeModes) {
			m = 0
		}
		return fakeModes[m].Label
	}

	// 播放/暂停主钮：32×32 实心 accent 圆 + 白图标。
	playBtn := base.Button{
		TestID: "mini-play",
		OnPress: func(core.PressEvent) {
			setPlaying(st, !st.playing.GetUntracked())
		},
		Style: core.Style{
			Width: core.Pt(32), Height: core.Pt(32), FlexShrink: core.NoShrink, CornerRadius: 999,
			Background: core.RGB(cAccent),
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Shadows: []core.BoxShadow{{Offset: core.Point{Y: 4}, Blur: 14, Spread: -4, Color: core.RGBA(cAccent, 0.55)}},
			Hover:   &core.Style{Opacity: core.Alpha(0.92)},
			Active:  &core.Style{Opacity: core.Alpha(0.84)},
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG {
					if st.playing.Get() {
						return lucide.Pause()
					}
					return lucide.Play()
				},
				Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: core.RGB(0xFFFFFF)},
			},
		},
	}

	// 进度/音量槽：4pt 高，填充 accent，圆点 10pt 白底 accent 边。
	miniGroove := func(testID string, frac func() float32, width core.Points, flexGrow bool) core.Node {
		s := core.Style{
			Height: core.Pt(4), CornerRadius: 999, Position: core.Relative,
			Background: core.RGB(cSurface2),
		}
		if flexGrow {
			s.FlexGrow = 1
			s.MinWidth = core.Pt(0)
		} else {
			s.Width = core.Pt(width)
			s.FlexShrink = core.NoShrink
		}
		return core.View{
			TestID: testID,
			Style:  s,
			Children: []core.Node{
				core.View{
					TestID: testID + "-fill",
					StyleFunc: func() core.Style {
						c := core.RGB(cAccent)
						if st.muted.Get() {
							c = colText3()
						}
						return core.Style{
							Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0),
							Width: core.Pct(frac() * 100), CornerRadius: 999, Background: c,
						}
					},
				},
				core.View{
					TestID: testID + "-knob",
					StyleFunc: func() core.Style {
						return core.Style{
							Position: core.Absolute, Top: core.Pt(-3),
							Left: core.Pct(frac() * 100), Margin: core.Edges{Left: -5},
							Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 999,
							Background: core.RGB(0xFFFFFF), BorderWidth: 2, BorderColor: core.RGB(cAccent),
							Shadows: []core.BoxShadow{{Offset: core.Point{Y: 1}, Blur: 4, Color: core.RGBA(0x000000, 0.4)}},
						}
					},
				},
			},
		}
	}

	// 模式小钮：非顺序模式时高亮（accent-soft + focus 边 + accent-hi 图标）。
	modeBtn := base.Button{
		TestID: "miniMode",
		OnPress: func(core.PressEvent) {
			st.mode.Set((st.mode.GetUntracked() + 1) % len(fakeModes))
		},
		StyleFunc: func() core.Style {
			s := core.Style{
				Width: core.Pt(26), Height: core.Pt(26), FlexShrink: core.NoShrink, CornerRadius: 999,
				Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover: &core.Style{BorderColor: core.RGB(cBorderStrong)},
			}
			if st.mode.Get() != 0 {
				s.Background = colAccentSoft()
				s.BorderColor = colFocus()
			}
			return s
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG {
					m := st.mode.Get()
					if m < 0 || m >= len(fakeModes) {
						m = 0
					}
					return fakeModes[m].Icon()
				},
				StyleFunc: func() core.Style {
					c := colText2()
					if st.mode.Get() != 0 {
						c = core.RGB(cAccentHi)
					}
					return core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: c}
				},
			},
		},
	}

	volIcon := base.Button{
		TestID: "miniVolIcon",
		OnPress: func(core.PressEvent) {
			st.muted.Set(!st.muted.GetUntracked())
		},
		Style: core.Style{
			Width: core.Pt(26), Height: core.Pt(26), FlexShrink: core.NoShrink, CornerRadius: 999,
			Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Hover:  &core.Style{BorderColor: core.RGB(cBorderStrong)},
			Active: &core.Style{Opacity: core.Alpha(0.86)},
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
					return core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: c}
				},
			},
		},
	}

	return core.View{
		TestID: "mini-root",
		Style: core.Style{
			Width: core.Pt(miniW), Height: core.Pt(miniH),
			Direction: core.Column, Gap: 7,
			Padding:     core.All(12),
			Background:  core.RGB(cPanelRaised),
			BorderWidth: 1, BorderColor: core.RGB(cBorder),
			CornerRadius: 16,
			Overflow:     core.Hidden,
		},
		Children: []core.Node{
			// 头部：52 封面 + 曲名/副行 + 模式徽标。
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9, MinWidth: core.Pt(0)},
				Children: []core.Node{
					core.View{
						Style: core.Style{
							Width: core.Pt(52), Height: core.Pt(52), FlexShrink: core.NoShrink, CornerRadius: 8, Overflow: core.Hidden,
							Gradients: coverGradient(),
						},
					},
					core.View{
						TestID: "mini-title",
						Style:  core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column},
						Children: []core.Node{
							core.Text{
								TestID:      "miniTitleText",
								ContentFunc: st.title.Get,
								Style:       core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1), LineHeight: 16},
								MaxLines:    1, EllipsizeMode: core.EllipsizeTail,
							},
							core.Text{
								ContentFunc: func() string {
									return st.artist.Get() + " — " + st.album.Get()
								},
								Style:    core.Style{FontSize: 10, Color: colText3(), LineHeight: 16},
								MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
							},
						},
					},
					core.View{
						TestID: "miniModeBadge",
						Style: core.Style{
							FlexShrink: core.NoShrink, Padding: core.Edges{Top: 1, Right: 7, Bottom: 1, Left: 7},
							CornerRadius: 999, Background: colAccentSoft(),
						},
						Children: []core.Node{
							core.Text{
								ContentFunc: modeLabel,
								Style:       core.Style{FontSize: 10, Color: core.RGB(cAccentHi), LineHeight: 14},
								MaxLines:    1,
							},
						},
					},
				},
			},
			// 进度条：当前时间 — 槽 — 总时长。
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string { return clockText(st.elapsed.Get()) },
						Style:       core.Style{FontSize: 10, FontFamily: core.FontMonospace, Color: colText3(), LineHeight: 15},
					},
					miniGroove("mini-progress", progressFrac, 0, true),
					core.Text{
						ContentFunc: func() string { return clockText(st.total.Get()) },
						Style:       core.Style{FontSize: 10, FontFamily: core.FontMonospace, Color: colText3(), LineHeight: 15},
					},
				},
			},
			// 控制行：上一曲 / 播放暂停 / 下一曲 / 模式 + 弹簧 + 音量图标/滑槽。
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					circleBtn("miniPrev", lucide.ChevronsLeft(), 26, 12, func() { prevTrack(st) }),
					playBtn,
					circleBtn("miniNext", lucide.ChevronsRight(), 26, 12, func() { nextTrack(st) }),
					modeBtn,
					core.View{Style: core.Style{FlexGrow: 1}},
					volIcon,
					miniGroove("miniVolTrack", volFrac, 66, false),
				},
			},
			// 底栏：显示主界面 + 模式名。
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween},
				Children: []core.Node{
					base.Button{
						TestID:  "mini-open",
						OnPress: func(core.PressEvent) { showMain() },
						Style: core.Style{
							Height: core.Pt(24), Padding: core.Edges{Left: 10, Right: 10}, CornerRadius: 8,
							Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
							Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5,
							Hover:  &core.Style{BorderColor: core.RGB(cBorderStrong)},
							Active: &core.Style{Opacity: core.Alpha(0.86)},
						},
						Children: []core.Node{
							iconNode(lucide.Copy(), 11, colText2()),
							core.Text{Content: "显示主界面", Style: core.Style{FontSize: 11, Color: colText2()}, MaxLines: 1},
						},
					},
					core.Text{
						TestID:      "miniModeLabel",
						ContentFunc: modeLabel,
						Style:       core.Style{FontSize: 10, FontFamily: core.FontMonospace, Color: colText3()},
						MaxLines:    1,
					},
				},
			},
		},
	}
}
