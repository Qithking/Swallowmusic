package ui

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"swallowmusic/internal/appmodel"
	"swallowmusic/internal/update"
)

// showUpdate 打开「软件更新」独立弹窗（R22 ③）；auto=true 立即检查。
func showUpdate(st Model, auto bool) {
	if st.UpdWin() != nil {
		st.UpdWin().Show()
		st.UpdWin().Focus()
	}
	if auto {
		st.RunUpdateCheck()
	}
}

// updateView 是更新弹窗内容：标题栏 + 信息头 + 状态机主体（idle→checking→found|latest|error→downloading→ready→installing），与原型 rev.7 #updateWin 对齐。
func updateView(st Model) core.Node {
	hide := func() {
		st.CancelUpdateIO()
		if st.UpdPhase() != nil && st.UpdPhase().GetUntracked() == "downloading" {
			st.UpdPhase().Set("found")
		}
		if st.UpdWin() != nil {
			st.UpdWin().Hide()
		}
	}
	return core.View{
		TestID: "update-root",
		Style: core.Style{
			// rev.8：高度不设固定值，由内容自适应（弹窗面板 FitContent，上限 appmodel.UpdMaxH）。
			Width:      core.Pt(appmodel.UpdW),
			Direction:  core.Column,
			Background: core.RGB(cWinBg), BorderWidth: 1, BorderColor: core.RGB(cBorder),
			CornerRadius: 14, Overflow: core.Hidden,
		},
		Children: []core.Node{
			// 标题栏：下载图标 + 居中「软件更新」 + 三色圆点（红=关闭，整条可拖）。
			core.View{
				TestID:  "updTitlebar",
				Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
				Style: bottomDivider(core.Style{
					Height: core.Pt(34), FlexShrink: core.NoShrink, Position: core.Relative,
					Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
					Padding:    core.Edges{Left: 12, Right: 12},
					Background: core.RGB(cPanel),
				}, colHairline()),
				Children: []core.Node{
					core.Icon{
						TestID: "updLogo",
						SVG:    lucide.Download(),
						Style:  core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: core.RGB(cAccent)},
					},
					core.View{Style: core.Style{FlexGrow: 1}},
					core.View{
						TestID: "updTraffic",
						Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7},
						Children: []core.Node{
							trafficButton("btnUpdClose", cTrafficRed, lucide.X(), hide),
							trafficButton("btnUpdMin", cTrafficYellow, lucide.Minus(), nil),
							trafficButton("btnUpdNop", cTrafficGreen, lucide.Maximize2(), nil),
						},
					},
					core.View{
						Style: core.Style{
							Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
							Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
							PointerEvents: core.PointerEventsNone,
						},
						Children: []core.Node{
							core.Text{
								Content: "软件更新",
								Style: core.Style{
									FontSize: 12, FontWeight: core.FontWeightSemibold, Color: colText2(), LetterSpacing: 0.2,
								},
							},
						},
					},
				},
			},
			core.Scroll{
				TestID:        "updBody",
				HideIndicator: true,
				Style:         core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Padding: core.Edges{Top: 14, Right: 16, Bottom: 14, Left: 16}},
				Children: []core.Node{
					updInfoRow(st),
					core.Dynamic(func(_ *core.Scope) core.Node { return updPhaseBlock(st) }),
				},
			},
		},
	}
}

// updInfoRow 是弹窗信息头：应用图标 + 名称/当前版本 + 更新源/通道徽标（R21 联动展示）。
func updInfoRow(st Model) core.Node {
	srcBadge := func() string {
		if st.CfgString("updateSource", "github") == "ghproxy" {
			return "gh-proxy.com 镜像"
		}
		return "GitHub 官网"
	}
	chBadge := func() string {
		if st.CfgString("updateChannel", "stable") == "beta" {
			return "测试通道"
		}
		return "稳定通道"
	}
	return core.View{
		TestID: "updInfo",
		Style: bottomDivider(core.Style{
			FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
			Padding: core.Edges{Bottom: 10},
		}, colHairline()),
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width: core.Pt(34), Height: core.Pt(34), FlexShrink: core.NoShrink, CornerRadius: 8, Overflow: core.Hidden,
					Background: colAccentSoft(), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					core.Image{TestID: "updAppIcon", Source: core.ImageSource{Data: appIconPNG}, ResizeMode: core.Cover,
						Style: core.Style{Width: core.Pt(34), Height: core.Pt(34)}},
				},
			},
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column, Gap: 1}, Children: []core.Node{
				core.Text{Content: "SwallowMusic", Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1)}},
				core.Text{TestID: "updCurVer", ContentFunc: func() string { return "当前版本 v" + st.CurrentAppVersion() }, Style: core.Style{FontSize: 11, Color: colText2()}},
			}},
			updBadge("updSrcBadge", lucide.Globe(), func() string { return srcBadge() }, false),
			updBadge("updChBadge", lucide.CircleDot(), func() string { return chBadge() }, func() bool {
				return st.CfgString("updateChannel", "stable") == "beta"
			}()),
		},
	}
}

// updBadge 是徽标（通道态：稳定=ok 色，测试=warn 色）。
func updBadge(testID string, svg *core.SVG, text func() string, warn bool) core.Node {
	fg := core.RGB(cAccentDeep)
	bg := colAccentSoft12()
	if warn {
		fg = core.RGB(cStateWarn)
		bg = core.RGBA(cStateWarn, 0.08)
	}
	return core.View{
		TestID: testID,
		Style: core.Style{
			FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4,
			Padding: core.Edges{Top: 3, Right: 8, Bottom: 3, Left: 8}, CornerRadius: 999, Background: bg,
		},
		Children: []core.Node{
			core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), Color: fg}},
			core.Text{TestID: testID + "-text", ContentFunc: text, Style: core.Style{FontSize: 10, Color: fg}, MaxLines: 1},
		},
	}
}

// updPhaseBlock 按状态机阶段渲染主体（与原型 update.js render() 同构）。
func updPhaseBlock(st Model) core.Node {
	phase := st.UpdPhase().Get()
	switch phase {
	case "checking":
		return updBlock("正在检查更新…", "按当前更新源与版本通道请求 GitHub Release（超时 10s）",
			core.Text{TestID: "updChecking", Content: "检查中…", Style: core.Style{FontSize: 11, Color: colText3()}})
	case "latest":
		return updBlock("已是最新版本", "当前版本即该通道最新 Release",
			updBtn("btnUpdCheck", "重新检查", false, func() { st.RunUpdateCheck() }),
			updBtn("btnUpdLater", "关闭", false, func() { st.CancelUpdateIO(); st.UpdWin().Hide() }))
	case "error":
		return updBlock("检查更新失败", "",
			core.Text{TestID: "updErrText", ContentFunc: func() string { return st.UpdErr().Get() }, Style: core.Style{FontSize: 11, Color: core.RGB(cStateDanger), LineHeight: 16}},
			updBtn("btnUpdCheck", "重试", true, func() { st.RunUpdateCheck() }),
			updBtn("btnUpdLater", "关闭", false, func() { st.UpdWin().Hide() }))
	case "found":
		return updFound(st)
	case "downloading":
		return updDownloading(st)
	case "ready":
		return updBlock("下载完成", "安装包已就绪（SHA-256 校验通过；仓库未提供校验文件时跳过）",
			updBtn("btnUpdInstall", "安装并重启", true, func() { st.InstallUpdate() }))
	case "installing":
		return updBlock("正在安装…", "安装流程已拉起，应用即将退出并重启", nil)
	default: // idle
		return updBlock("检查更新", "从当前更新源查询所选通道的最新 Release",
			updBtn("btnUpdCheck", "检查更新", true, func() { st.RunUpdateCheck() }))
	}
}

// updFound 是新版本卡片：版本名 + 发布日期/大小/通道 + 更新说明摘要 + 下载钮。
func updFound(st Model) core.Node {
	rel := st.UpdRel().Get()
	name, meta, notes := "", "", ""
	if rel != nil {
		name = strings.TrimSpace(rel.Name)
		if name == "" {
			name = rel.TagName
		}
		date := rel.PublishedAt
		if len(date) >= 10 {
			date = date[:10]
		}
		size := "—"
		if a := st.UpdAsset().Get(); a != nil && a.Size > 0 {
			size = update.FormatMB(a.Size) + " MB"
		}
		meta = date + " · 安装包 " + size + " · " + channelLabel(st)
		notes = releaseNotes(rel.Body)
	}
	rows := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			core.Text{TestID: "updRelName", Content: name, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1)}},
			updBadge("updNewBadge", lucide.Package(), func() string { return "新版本" }, false),
		}},
		core.Text{TestID: "updRelMeta", Content: meta, Style: core.Style{FontSize: 10, Color: colText3(), Margin: core.Edges{Top: 3}}},
	}
	if notes != "" {
		rows = append(rows, core.Scroll{
			TestID: "updRelNotes",
			Style: core.Style{
				// rev.8：版本更新内容 150px 封顶，超出滚动。
				MaxHeight: core.Pt(150), FlexShrink: core.NoShrink, Margin: core.Edges{Top: 6},
				Padding:    core.Edges{Top: 8, Right: 10, Bottom: 8, Left: 10},
				Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder), CornerRadius: 8,
			},
			Children: []core.Node{
				core.Text{Content: notes, Style: core.Style{FontSize: 11, Color: colText2(), LineHeight: 16}},
			},
		})
	}
	download := updBtn("btnUpdDownload", "下载更新", true, func() { st.StartUpdateDownload() })
	if st.UpdAsset().Get() == nil {
		download = updBtnDisabled("btnUpdDownload", "未找到本平台安装包")
	}
	rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 8, Margin: core.Edges{Top: 10}}, Children: []core.Node{
		download,
		updBtn("btnUpdLater", "稍后", false, func() { st.UpdWin().Hide() }),
	}})
	return core.View{Style: core.Style{Direction: core.Column, Gap: 2, Margin: core.Edges{Top: 12}}, Children: rows}
}

// updDownloading 是下载态：进度条 + 百分比 + 字节/速率 + 取消。
func updDownloading(st Model) core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: 8, Margin: core.Edges{Top: 12}}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			core.Text{Content: "正在下载安装包", Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1), FlexGrow: 1}},
			core.Text{TestID: "updProgPct", ContentFunc: func() string { return strconv.Itoa(min(100, max(0, st.UpdProg().Get()))) + "%" }, Style: core.Style{FontSize: 11, Color: core.RGB(cAccentHi), FontWeight: core.FontWeightSemibold}},
		}},
		core.View{
			TestID: "updProgBar",
			Style: core.Style{
				Height: core.Pt(6), FlexShrink: core.NoShrink, CornerRadius: 999,
				Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder), Overflow: core.Hidden,
			},
			Children: []core.Node{
				core.View{StyleFunc: func() core.Style {
					return core.Style{Width: core.Pct(float32(st.UpdProg().Get())), Height: core.Pct(100), Background: core.RGB(cAccent)}
				}},
			},
		},
		core.Text{TestID: "updBytesText", ContentFunc: func() string { return st.UpdBytes().Get() }, Style: core.Style{FontSize: 10, Color: colText3()}},
		core.View{Style: core.Style{Direction: core.Row, Gap: 8, Margin: core.Edges{Top: 4}}, Children: []core.Node{
			updBtn("btnUpdCancel", "取消下载", false, func() {
				st.CancelUpdateIO()
				st.UpdPhase().Set("found")
			}),
		}},
	}}
}

// updBlock 是「标题 + 说明 + 按钮行」通用块（nil 按钮跳过）。
func updBlock(title, desc string, extra ...core.Node) core.Node {
	rows := []core.Node{
		core.Text{Content: title, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1)}},
	}
	if desc != "" {
		rows = append(rows, core.Text{Content: desc, Style: core.Style{FontSize: 11, Color: colText2(), LineHeight: 16}})
	}
	acts := []core.Node{}
	for _, n := range extra {
		if n != nil {
			acts = append(acts, n)
		}
	}
	if len(acts) > 0 {
		rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 8, Margin: core.Edges{Top: 10}}, Children: acts})
	}
	return core.View{Style: core.Style{Direction: core.Column, Gap: 4, Margin: core.Edges{Top: 12}}, Children: rows}
}

// updBtn 是弹窗内按钮（primary=accent 实心）。
func updBtn(testID, label string, primary bool, onPress func()) core.Node {
	return base.Button{
		TestID: testID,
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		StyleFunc: func() core.Style {
			s := core.Style{
				Height: core.Pt(26), Padding: core.Edges{Left: 12, Right: 12}, CornerRadius: 8,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			}
			if primary {
				s.Background = core.RGB(cAccent)
				s.BorderWidth = 1
				s.BorderColor = core.Transparent
				s.Hover = &core.Style{Opacity: core.Alpha(0.92)}
				s.Active = &core.Style{Opacity: core.Alpha(0.84)}
			} else {
				s.Background = core.RGB(cSurface)
				s.BorderWidth = 1
				s.BorderColor = core.RGB(cBorder)
				s.Hover = &core.Style{BorderColor: core.RGB(cBorderStrong)}
			}
			return s
		},
		Children: []core.Node{
			core.Text{Content: label, Style: core.Style{FontSize: 11, FontWeight: core.FontWeightMedium, Color: updBtnColor(primary)}, MaxLines: 1},
		},
	}
}

// updBtnDisabled 是禁用态按钮（无本平台安装包）。
func updBtnDisabled(testID, label string) core.Node {
	return base.Button{
		TestID:   testID,
		Disabled: func() bool { return true },
		Style: core.Style{
			Height: core.Pt(26), Padding: core.Edges{Left: 12, Right: 12}, CornerRadius: 8,
			Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
			Opacity:    core.Alpha(0.45),
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{core.Text{Content: label, Style: core.Style{FontSize: 11, Color: colText3()}, MaxLines: 1}},
	}
}

func updBtnColor(primary bool) core.Color {
	if primary {
		return core.RGB(0xFFFFFF)
	}
	return colText2()
}

// channelLabel 是当前版本通道的展示名。
func channelLabel(st Model) string {
	if st.CfgString("updateChannel", "stable") == "beta" {
		return "测试通道"
	}
	return "稳定通道"
}

// releaseNotes 取 Release body 全文（rev.8：更新说明框 150px 封顶 + 滚动，不再截首行）；统一换行符并限长 4000 rune 兜底（真实 body 极少超此量级）。
func releaseNotes(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.TrimSpace(body)
	if r := []rune(body); len(r) > 4000 {
		return string(r[:4000]) + "…"
	}
	return body
}
