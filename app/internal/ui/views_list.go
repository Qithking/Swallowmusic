package ui

import (
	"fmt"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"strconv"
	"swallowmusic/internal/appmodel"
)

// panelList 是列表面板：tab 行 → 列头 → 曲目列表 → 底部工具条。
func panelList(cx *core.Scope, st Model) core.Node {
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
func tabsRow(st Model) core.Node {
	tab := func(testID, label, view string) core.Node {
		return base.Button{
			TestID:  testID,
			OnPress: func(core.PressEvent) { st.LibView().Set(view); st.RefreshQueue() },
			StyleFunc: func() core.Style {
				on := st.LibView().Get() == view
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
						if st.LibView().Get() == view {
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
					core.Text{TestID: "lmSum", ContentFunc: func() string { a, _ := appmodel.QueueSummary(st.Queue().Get()); return a }, Style: mono10Text3()},
					core.Text{Content: "·", Style: core.Style{FontSize: 10, Color: core.RGBA(0x12161D, 0.21)}},
					core.Text{TestID: "lmSize", ContentFunc: func() string { _, b := appmodel.QueueSummary(st.Queue().Get()); return b }, Style: mono10Text3()},
				},
			},
		},
	}
}

// listHead 是列头（点击排序，R01 ②）：# / 标题·艺术家 / 格式 / 时长。
func listHead(st Model) core.Node {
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
			OnPress: func(core.PressEvent) { st.SetSort(column) },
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
					s := st.Sort().Get()
					if s.Column != column {
						return label
					}
					if s.Desc {
						return label + " ↓"
					}
					return label + " ↑"
				},
				StyleFunc: func() core.Style {
					if st.Sort().Get().Column == column {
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
func listBody(cx *core.Scope, st Model) core.Node {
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
						func() []appmodel.FakeTrack { return st.Queue().Get() },
						func(t appmodel.FakeTrack) string { return t.ID },
						func(_ *core.Scope, item func() appmodel.FakeTrack, index func() int) core.Node {
							return queueRow(item, index, st)
						},
					),
				},
			},
			emptyState(),
		},
	}
}

// queueRow 是曲目双行条目（当前行用 4 根均衡器条 + accent 浅底 + 2px 左条）。行节点按曲目 id 复用（core.Each），所以所有随曲目/序号/播放态变化的内容都必须；通过 item()/index() 与 StyleFunc/ContentFunc/Show 响应式读取，避免闭包捕获旧值。
func queueRow(item func() appmodel.FakeTrack, index func() int, st Model) core.Node {
	id := item().ID

	curFlag := func() bool { return item().CurrentSong }
	selFlag := func() bool { return st.LibView().Get() == "queue" && st.SelID() != nil && st.SelID().Get() == id }
	rowStyle := func() core.Style {
		cur := curFlag()
		sel := selFlag()
		row := core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			MinHeight: core.Pt(38), Padding: core.Edges{Top: 3, Right: 8, Bottom: 3, Left: 6},
			CornerRadius: 6,
		}
		if !cur && !sel && index()%2 == 1 && st.Zebra() != nil && st.Zebra().Get() {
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
				ContentFunc: func() string { return appmodel.RowTitle(item()) },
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
				ContentFunc: func() string { return appmodel.MetaLine(item()) },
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
		ContentFunc: func() string { return appmodel.FmtDur(item().Dur) },
		Style: core.Style{
			Width: core.Pt(38), FlexShrink: core.NoShrink, FontSize: 11, FontFamily: core.FontMonospace,
			Color: colText3(), TextAlign: core.TextAlignEnd,
		},
	}

	// 操作列（时长之后）：音乐库=收藏，收藏/播放队列=删除。
	act := base.Button{
		TestID: "rowAct-" + id,
		OnPress: func(core.PressEvent) {
			if st.LibView().GetUntracked() == "library" {
				st.ToggleFavID(id)
			} else {
				st.RemoveID(id)
			}
		},
		StyleFunc: func() core.Style {
			s := core.Style{
				Width: core.Pt(24), Height: core.Pt(24), FlexShrink: core.NoShrink, CornerRadius: 6,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover: &core.Style{Background: core.RGB(cSurface2)},
			}
			if st.LibView().Get() == "library" && item().Fav {
				s.Background = colAccentSoft()
			}
			return s
		},
		Children: []core.Node{core.Icon{
			SVGFunc: func() *core.SVG {
				if st.LibView().Get() == "library" {
					return lucide.Heart()
				}
				return lucide.Trash()
			},
			StyleFunc: func() core.Style {
				c := colText3()
				if st.LibView().Get() == "library" && item().Fav {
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
			if st.Ps() == nil {
				return
			}
			if e.Clicks == 1 {
				if st.LibView().GetUntracked() == "queue" {
					st.SelID().Set(id) // 仅播放队列单击＝选中，不自动播（§4）
				} else {
					st.SelID().Set("") // 其他页签的选中对工具条动作无效，不保留
				}
				return
			}
			if e.Clicks < 2 {
				return
			}
			if idNum, err := strconv.ParseInt(id, 10, 64); err == nil {
				_ = st.Ps().PlayOrEnqueue(idNum)
				if st.LibView().GetUntracked() == "queue" {
					st.SelID().Set(id)
				} else {
					st.SelID().Set("")
				}
				st.SyncFromPlayer()
				st.PublishNowPlaying(st.Scope())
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
func listTools(cx *core.Scope, st Model) core.Node {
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
	needSel := func() bool { return st.SelID().Get() == "" }

	quickClear := base.Button{
		TestID:  "quickClear",
		OnPress: func(core.PressEvent) { st.Query().Set("") },
		StyleFunc: func() core.Style {
			if st.Query().Get() == "" {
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
		OnPress: func(core.PressEvent) { st.ToggleLyric(cx) },
		StyleFunc: func() core.Style {
			s := core.Style{
				Width: core.Pt(26), Height: core.Pt(26), FlexShrink: core.NoShrink, CornerRadius: 7,
				Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover: &core.Style{Background: core.RGB(cSurface2), BorderColor: colFocus()},
			}
			if st.LyricOpen().Get() {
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
					if st.LyricOpen().Get() {
						c = core.RGB(cAccentHi)
					}
					return core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: c}
				},
			},
		},
	}

	tabIs := func(view string) func() bool {
		return func() bool { return st.LibView().Get() == view }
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
				Value:       st.Query().Get,
				Ref:         st.SearchRefAddr(), // h13 Ctrl+F/⌘F 聚焦目标
				OnChange:    func(text string) { st.Query().Set(text); st.RefreshQueue() },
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
				b := tbtn("btnTbAdd", lucide.FolderPlus(), func() bool { return st.Ls() == nil }, func() { st.PickFolder() })
				if v, ok := b.(base.Button); ok {
					v.Hint = "添加收藏目录"
					return v
				}
				return b
			}),
			showOn("library", func() core.Node {
				return tbtn("btnTbRescan", lucide.RefreshCw(), func() bool { return st.Ls() == nil }, func() {
					st.RescanAll()
					st.Notify("已重新扫描音乐库")
				})
			}),
			// 播放队列：上移 + 下移
			showOn("queue", func() core.Node { return tbtn("btnTbUp", lucide.ArrowUp(), needSel, func() { st.TbMoveSel(-1) }) }),
			showOn("queue", func() core.Node { return tbtn("btnTbDown", lucide.ArrowDown(), needSel, func() { st.TbMoveSel(1) }) }),
			// 所有 tab 公共：快速搜索 + 清空 + 歌词开关
			quickBox,
			tbtn("btnClearQueue", lucide.ListX(), func() bool { return st.Queue().Get() == nil || len(st.Queue().Get()) == 0 }, func() {
				// 清空当前 tab 列表 = 先弹确认（R05 ③ 用户口径）
				if st.LibView().GetUntracked() == "queue" {
					st.ConfirmClear().Set(true)
				} else {
					st.ClearQueueNow()
				}
			}),
			core.Text{TestID: "quickCount", Style: core.Style{Display: core.DisplayNone}},
			lyricPill,
		},
	}
}
