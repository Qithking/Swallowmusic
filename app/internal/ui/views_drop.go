package ui

import (
	"fmt"
	"github.com/nsgo-dev/nsgo/core"
	"swallowmusic/internal/appmodel"
)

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
func dropBanner(st Model) core.Node {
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
			if len(st.Dropped().Get()) == 0 {
				base.Display = core.DisplayNone
				return base
			}
			return base
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					n := len(st.Dropped().Get())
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

func dropPathLine(st Model, idx int) core.Node {
	return core.Text{
		ContentFunc: func() string {
			cur := st.Dropped().Get()
			if idx >= len(cur) {
				return ""
			}
			return appmodel.ShortHome(cur[idx])
		},
		Style:    core.Style{FontSize: 10, FontFamily: core.FontMonospace, Color: colText2()},
		MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
	}
}
