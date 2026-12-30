package main

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"swallowmusic/internal/library"
)

// lyricView 是独立「歌词秀」副面板（300×520，浅蓝底 + 当前行居中高亮）。
func lyricView(cx *core.Scope, st *state) core.Node {
	hideLyric := func() {
		st.lyricOpen.Set(false)
		if st.lyric != nil {
			st.lyric.Hide()
		}
	}
	barBtn := func(testID string, svg *core.SVG, onPress func()) core.Node {
		return base.Button{
			TestID:  testID,
			OnPress: func(core.PressEvent) { onPress() },
			Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
			Style: core.Style{
				Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover:  &core.Style{Background: core.RGB(cSurface2)},
				Active: &core.Style{Opacity: core.Alpha(0.85)},
			},
			Children: []core.Node{
				core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: core.RGB(cIcon)}},
			},
		}
	}

	return core.View{
		TestID: "lyric-root",
		StyleFunc: func() core.Style {
			sz := st.segSizeOf(regionLyric)
			return core.Style{
				Width:        core.Pt(sz.X),
				Height:       core.Pt(sz.Y),
				Direction:    core.Column,
				Background:   core.RGB(cLqBg),
				BorderWidth:  1,
				BorderColor:  core.RGB(cBorder),
				CornerRadius: 14,
				Overflow:     core.Hidden,
			}
		},
		Children: []core.Node{
			// 标题栏：歌词名/作者 + 跟随态 + 圆点指示 + 关闭；整条可拖窗。
			core.View{
				TestID:  "barLyric",
				Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
				Style: bottomDivider(core.Style{
					Height: core.Pt(34), FlexShrink: core.NoShrink,
					Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7,
					Padding:    core.Edges{Left: 10, Right: 10},
					Background: core.RGB(cPanel),
				}, colHairline()),
				Children: []core.Node{
					core.Icon{
						TestID: "lqLogo",
						SVG:    swallowMark(), // 品牌燕形
						Style:  core.Style{Width: core.Pt(15), Height: core.Pt(13), Color: core.RGB(cAccent)},
					},
					core.Text{
						TestID: "lyricBarTitle",
						ContentFunc: func() string {
							return st.title.Get() + " / " + st.artist.Get()
						},
						Style: core.Style{
							FontSize: 11, FontWeight: core.FontWeightSemibold,
							Color: colText2(), LetterSpacing: 0.2,
						},
						MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
					},
					core.View{Style: core.Style{FlexGrow: 1}},
					// 跟随态徽标（静态「跟随中」；手滚后变「手动滚动」为原型交互，未落地）。
					core.View{
						TestID: "lqFollow",
						Style: core.Style{
							Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, FlexShrink: core.NoShrink,
						},
						Children: []core.Node{
							core.Icon{SVG: lucide.CornerDownLeft(), Style: core.Style{Width: core.Pt(11), Height: core.Pt(11), Color: core.RGB(cStateOk)}},
							core.Text{Content: "跟随中", Style: core.Style{FontSize: 10, Color: core.RGB(cStateOk)}, MaxLines: 1},
						},
					},
					core.Show{When: st.dockMagnetOnUI, Then: func(*core.Scope) core.Node {
						return base.Button{TestID: "btnDockLyric", OnPress: func(core.PressEvent) { st.toggleDockRegion(regionLyric) },
							Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
							StyleFunc: func() core.Style {
								s := core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Hover: &core.Style{Background: core.RGB(cSurface2)}, Active: &core.Style{Opacity: core.Alpha(0.85)}}
								if dockedState(st.dockGroups.Get(), regionLyric) {
									s.Background = colAccentSoft()
								}
								return s
							},
							Children: []core.Node{core.Icon{SVG: lucide.CircleDot(), StyleFunc: func() core.Style {
								c := core.RGB(cIcon)
								if dockedState(st.dockGroups.Get(), regionLyric) {
									c = core.RGB(cAccentHi)
								}
								return core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: c}
							}}}}
					}},
					barBtn("btnLyricClose", lucide.X(), hideLyric),
				},
			},
			core.View{
				TestID: "panelLyric",
				Style:  core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Direction: core.Column},
				Children: []core.Node{
					lyricMeta(st),
					lyricStage(st),
					lyricFoot(st),
				},
			},
		},
	}
}

// lyricMeta 是曲目信息三行（标题 / 作者 · 专辑 年份 / 歌词文件名）。
func lyricMeta(st *state) core.Node {
	return core.View{
		TestID: "lqMeta",
		Style: bottomDivider(core.Style{
			FlexShrink: core.NoShrink, MinHeight: core.Pt(52),
			Direction: core.Column, Gap: 2,
			Padding:    core.Edges{Top: 9, Right: 12, Bottom: 7, Left: 12},
			Background: core.Transparent,
		}, colLqHairline()),
		Children: []core.Node{
			core.Text{
				TestID:      "lqMetaTitle",
				ContentFunc: st.title.Get,
				Style:       core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1), LineHeight: 17},
				MaxLines:    1, EllipsizeMode: core.EllipsizeTail,
			},
			core.Text{
				TestID: "lqMetaSub",
				ContentFunc: func() string {
					return fmt.Sprintf("%s · %s %d", st.artist.Get(), st.album.Get(), st.year.Get())
				},
				Style:    core.Style{FontSize: 10, Color: colText3(), LineHeight: 15},
				MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
			},
			core.Text{
				TestID: "lqMetaFile",
				ContentFunc: func() string {
					return st.title.Get() + ".lrc"
				},
				Style:    core.Style{FontSize: 10, FontFamily: core.FontMonospace, Color: colText3(), LineHeight: 15},
				MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
			},
		},
	}
}

// lyricStage 是逐行歌词舞台：20 行 × 30pt，当前行（索引 7）居中高亮，
// 上下各 34pt 渐隐遮罩；点行 seek 与滚轮暂停跟随为原型交互，未在静态骨架落地。
// lyricStage 是逐行歌词舞台：core.Each 渲染当前曲目歌词，按 st.elapsed 高亮当前行（R10）。
// 上下各 34pt 渐隐遮罩；滚动跟随当前行居中留 NSGo ScrollTo 后续接入。
func lyricStage(st *state) core.Node {
	return core.View{
		TestID: "lqStage",
		Style: core.Style{
			FlexGrow: 1, MinHeight: core.Pt(0), Position: core.Relative, Direction: core.Column,
		},
		Children: []core.Node{
			core.Scroll{
				TestID:        "paneLyric",
				Ref:           &st.lyricRef,
				HideIndicator: true,
				ContentOffset: core.Point{Y: 31},
				Style:         core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
				Children: []core.Node{
					core.Each(
						func() []library.LRCLine { return st.lyricLines.Get() },
						func(l library.LRCLine) string { return strconv.Itoa(int(l.Time)) + "|" + l.Text },
						func(_ *core.Scope, item func() library.LRCLine, index func() int) core.Node {
							return lyricRow(st, item, index)
						},
					),
				},
			},
			core.View{
				Style: core.Style{
					Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0),
					Height: core.Pt(34), ZIndex: 2, PointerEvents: core.PointerEventsNone,
					Gradients: []core.Gradient{core.LinearGradient(180, core.RGB(cLqBg), core.RGBA(cLqBg, 0))},
				},
			},
			core.View{
				Style: core.Style{
					Position: core.Absolute, Bottom: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0),
					Height: core.Pt(34), ZIndex: 2, PointerEvents: core.PointerEventsNone,
					Gradients: []core.Gradient{core.LinearGradient(0, core.RGB(cLqBg), core.RGBA(cLqBg, 0))},
				},
			},
		},
	}
}

// lyricRow 画一行歌词：当前行 15px 粗体白字 + accent 渐变底 + 2px 左条；
// 已唱 @.26、下一行 @.5、未唱 @.38，随 st.elapsed 动态高亮。
func lyricRow(st *state, item func() library.LRCLine, index func() int) core.Node {
	cur := func() int { return library.CurrentIndex(st.lyricLines.Get(), st.elapsed.Get()) }
	return core.View{
		StyleFunc: func() core.Style {
			s := core.Style{
				Height: core.Pt(30), FlexShrink: core.NoShrink,
				Direction: core.Row, AlignItems: core.AlignCenter,
				Padding: core.Edges{Left: 12, Right: 12}, CornerRadius: 6,
			}
			if index() == cur() {
				s.Gradients = []core.Gradient{currentRowGradient()}
				s.Shadows = []core.BoxShadow{{Offset: core.Point{X: 2}, Color: core.RGB(cAccent), Inset: true}}
			}
			return s
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string { return item().Text },
				StyleFunc: func() core.Style {
					i, c := index(), cur()
					base := core.Style{FontSize: 12, Color: core.RGB(cLqText), Width: core.Pct(100), TextAlign: core.TextAlignCenter}
					switch {
					case i == c:
						base.FontSize, base.FontWeight, base.Color, base.Opacity = 15, core.FontWeightBold, core.RGB(0xFFFFFF), core.Alpha(1)
					case i < c:
						base.Opacity = core.Alpha(0.26)
					case i == c+1:
						base.Opacity = core.Alpha(0.5)
					default:
						base.Opacity = core.Alpha(0.38)
					}
					return base
				},
				MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
			},
		},
	}
}

// currentRowGradient 是当前行高亮底：accent-soft 到 82% 处透明。
func currentRowGradient() core.Gradient {
	return core.Gradient{
		Kind:  core.GradientLinear,
		Angle: 90,
		Stops: []core.ColorStop{
			{At: core.Pct(0), Color: colAccentSoft()},
			{At: core.Pct(82), Color: core.RGBA(cAccent, 0)},
			{At: core.Pct(100), Color: core.RGBA(cAccent, 0)},
		},
	}
}

// lyricFoot 是底栏：第 8 / 20 行 + 提示文案。
func lyricFoot(st *state) core.Node {
	return core.View{
		TestID: "lqFoot",
		Style: topDivider(core.Style{
			FlexShrink: core.NoShrink,
			Direction:  core.Row, AlignItems: core.AlignCenter, Gap: 6,
			Padding:    core.Edges{Top: 6, Right: 10, Bottom: 6, Left: 10},
			Background: core.Transparent,
		}, colLqHairline()),
		Children: []core.Node{
			iconNode(lucide.TextCursor(), 10, colText3()),
			core.Text{
				SpansFunc: func() []core.Span {
					n := len(st.lyricLines.Get())
					c := library.CurrentIndex(st.lyricLines.Get(), st.elapsed.Get()) + 1
					if c < 0 {
						c = 0
					}
					return []core.Span{
						{Content: "第 ", Style: core.Style{FontSize: 10, Color: colText3()}},
						{Content: fmt.Sprintf("%d", c), Style: core.Style{FontSize: 10, FontFamily: core.FontMonospace, FontWeight: core.FontWeightBold, Color: core.RGB(cAccentHi)}},
						{Content: fmt.Sprintf(" / %d 行", n), Style: core.Style{FontSize: 10, Color: colText3()}},
					}
				},
			},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Text{
				Content:  "点行 seek · 滚轮暂停跟随",
				Style:    core.Style{FontSize: 10, Color: colText3()},
				MaxLines: 1,
			},
		},
	}
}
