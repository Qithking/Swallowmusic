package main

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"strings"

	"swallowmusic/internal/hotkey"
	"swallowmusic/internal/storage"
)

// settingsView 是「设置」独立小窗（560×430）：外观组静态版（R13 ①）。
func settingsView(st *state) core.Node {
	hideSettings := func() {
		if st.settings != nil {
			st.settings.Hide()
		}
	}

	traffic := func(testID string, c uint32, onPress func()) core.Node {
		var press func(core.PressEvent)
		if onPress != nil {
			press = func(core.PressEvent) { onPress() }
		}
		return base.Button{
			TestID:  testID,
			OnPress: press,
			Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
			Style: core.Style{
				Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 999,
				Background: core.RGB(c),
				Active:     &core.Style{Opacity: core.Alpha(0.8)},
			},
		}
	}

	return core.View{
		TestID: "settings-root",
		// R16 录制态：hkRecording 期间接住任意键（先于应用级绑定与控件）。
		Ref:       &st.setRootRef,
		Focusable: func() bool { return true },
		OnKeyDown: func(e core.KeyEvent) bool {
			if st.hkRecording.GetUntracked() == "" {
				return false
			}
			id := st.hkRecording.GetUntracked()
			if e.Key == "escape" {
				st.hkRecording.Set("")
				st.hkMsg.Set("已取消录制")
				return true
			}
			combo := hotkey.ComboFromEvent(e)
			if combo == "" {
				return true // 纯修饰键：继续等组合的最后一键
			}
			persist, err := st.keys.Set(id, combo)
			st.hkRecording.Set("")
			if err != nil {
				st.hkMsg.Set("冲突：" + err.Error())
				return true
			}
			if st.setSvc != nil {
				_ = st.setSvc.Set("hotkeys", persist)
			}
			st.rebindHotkey(combo) // 新组合即时生效（R16 ②）
			label := ""
			for _, a := range st.keys.Actions() {
				if a.ID == id {
					label = a.Label
				}
			}
			st.hkMsg.Set("已改绑「" + label + "」→ " + hotkeyLabel(st, combo))
			return true
		},
		Style: core.Style{
			Width:        core.Pt(setW),
			Height:       core.Pt(setH),
			Direction:    core.Column,
			Background:   core.RGB(cWinBg),
			BorderWidth:  1,
			BorderColor:  core.RGB(cBorder),
			CornerRadius: 14,
			Overflow:     core.Hidden,
		},
		Children: []core.Node{
			// 标题栏：齿轮 + 居中「设置」 + 右侧三色圆点（macOS 口径）；整条可拖窗。
			core.View{
				TestID:  "setTitlebar",
				Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
				Style: bottomDivider(core.Style{
					Height: core.Pt(34), FlexShrink: core.NoShrink, Position: core.Relative,
					Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
					Padding:    core.Edges{Left: 12, Right: 12},
					Background: core.RGB(cPanel),
				}, colHairline()),
				Children: []core.Node{
					core.Icon{
						TestID: "setLogo",
						SVG:    lucide.Settings(),
						Style:  core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: core.RGB(cAccent)},
					},
					core.View{Style: core.Style{FlexGrow: 1}},
					core.View{
						TestID: "setTraffic",
						Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7},
						Children: []core.Node{
							traffic("btnSetClose", cTrafficRed, hideSettings),
							traffic("btnSetMin", cTrafficYellow, nil),
							traffic("btnSetNop", cTrafficGreen, nil),
						},
					},
					// 非 macOS 的右上关闭钮（原型 setActions；macOS 基线隐藏）。
					core.View{
						TestID: "setActions",
						Style:  core.Style{Display: core.DisplayNone, Direction: core.Row, Gap: 2},
						Children: []core.Node{
							base.Button{
								TestID:  "btnSetClose2",
								OnPress: func(core.PressEvent) { hideSettings() },
								Style:   core.Style{Width: core.Pt(34), Height: core.Pt(26), CornerRadius: 6, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
								Children: []core.Node{
									iconNode(lucide.X(), 12, core.RGB(cIcon)),
								},
							},
						},
					},
					// 标题绝对居中，不接指针。
					core.View{
						Style: core.Style{
							Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
							Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
							PointerEvents: core.PointerEventsNone,
						},
						Children: []core.Node{
							core.Text{
								Content: "设置",
								Style: core.Style{
									FontSize: 12, FontWeight: core.FontWeightSemibold, Color: colText2(), LetterSpacing: 0.2,
								},
							},
						},
					},
				},
			},
			// 主体：左侧分组导航 + 右侧设置项。
			core.View{
				Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Direction: core.Row},
				Children: []core.Node{
					settingsNav(st),
					settingsBody(st),
				},
			},
			settingsFoot(hideSettings),
		},
	}
}

// settingsNav 是五组导航（外观选中；其余组静态占位）。
func settingsNav(st *state) core.Node {
	item := func(testID, label string, svg *core.SVG, key string) core.Node {
		return base.Button{
			TestID:  testID,
			OnPress: func(core.PressEvent) { st.setGroup.Set(key) },
			StyleFunc: func() core.Style {
				active := st.setGroup.Get() == key
				s := core.Style{
					Height: core.Pt(32), FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
					Padding: core.Edges{Left: 10, Right: 10}, CornerRadius: 8,
					Hover: &core.Style{Background: core.RGB(cSurface)},
				}
				if active {
					s.Background = colAccentSoft()
					s.Shadows = []core.BoxShadow{{Offset: core.Point{X: 2}, Color: core.RGB(cAccent), Inset: true}}
					s.Hover = nil
				}
				return s
			},
			Children: []core.Node{
				core.Icon{SVG: svg, StyleFunc: func() core.Style {
					c := colText3()
					if st.setGroup.Get() == key {
						c = core.RGB(cAccentHi)
					}
					return core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: c}
				}},
				core.Text{Content: label, StyleFunc: func() core.Style {
					tc := colText2()
					fw := core.FontWeightMedium
					if st.setGroup.Get() == key {
						tc = core.RGB(cText1)
						fw = core.FontWeightSemibold
					}
					return core.Style{FontSize: 12, FontWeight: fw, Color: tc}
				}, MaxLines: 1},
			},
		}
	}
	return core.View{
		TestID: "setNav",
		Style: rightDivider(core.Style{
			Width: core.Pt(148), FlexShrink: core.NoShrink,
			Direction: core.Column, Gap: 3,
			Padding:    core.Edges{Top: 10, Right: 8, Bottom: 10, Left: 8},
			Background: core.RGB(cPanel),
		}, colHairline()),
		Children: []core.Node{
			item("navAppearance", "外观", lucide.Palette(), "appearance"),
			item("navAudio", "音频", lucide.Speaker(), "audio"),
			item("navLibrary", "音乐库", lucide.Folder(), "library"),
			item("navPlayback", "播放", lucide.Play(), "playback"),
			item("navHotkeys", "快捷键", lucide.Keyboard(), "hotkeys"),
		},
	}
}

// settingsBody 是右侧可滚动设置区。
func settingsBody(st *state) core.Node {
	return core.View{
		TestID: "setBodyWrap",
		Style:  core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0)},
		Children: []core.Node{
			core.Scroll{
				TestID:        "setBody",
				HideIndicator: true,
				Style:         core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Padding: core.Edges{Top: 14, Right: 18, Bottom: 14, Left: 18}},
				Children: []core.Node{
					core.Dynamic(func(_ *core.Scope) core.Node {
						switch st.setGroup.Get() {
						case "library":
							return settingsLibrary(st)
						case "playback":
							return settingsPlayback(st)
						case "audio":
							return settingsAudio(st)
						case "hotkeys":
							return settingsHotkeys(st)
						default:
							return settingsAppearance(st)
						}
					}),
				},
			},
		},
	}
}

// groupCol 包一层组内容（标题 + 行，列布局）。
func groupCol(title string, rows ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: append([]core.Node{
		core.Text{Content: title, Style: core.Style{FontSize: 10, FontWeight: core.FontWeightBold, LetterSpacing: 1.4, Color: colText3(), Margin: core.Edges{Top: 4, Bottom: 8}}},
	}, rows...)}
}

// settingsAppearance 外观组（主题/取色/频谱/交替行/动效/支持磁吸）。
func settingsAppearance(st *state) core.Node {
	return groupCol("外观",
		settingsRow("主题", "浅色 / 深色 / 跟随系统（R13 ①）", false,
			microSeg("msegTheme", []string{"跟随系统", "浅色", "深色"}, func() int { return themeIdx(st) }, func(i int) { st.setSvc.Set("theme", []string{"system", "light", "dark"}[i]) })),
		settingsRow("封面取色强调", "当前行 / 进度 / 歌词高亮 / 时钟 / 频谱色阶用取色 accent，不铺底", false,
			toggleSwitch("swColorPick", func() bool { return st.setSvc.Bool("colorPick", true) }, func() { st.setSvc.Set("colorPick", !st.setSvc.Bool("colorPick", true)) })),
		settingsRow("频谱可视化", "常开 / 仅播放时 / 关闭（F1 同效；关闭可省 CPU/内存）", false,
			microSeg("msegSpectrum", []string{"开", "仅播放", "关"}, func() int { return specIdx(st) }, func(i int) {
				v := []string{"on", "play", "off"}[i]
				st.setSvc.Set("spectrum", v)
				st.spectrumMode.Set(v)
			})),
		settingsRow("交替行纹", "列表偶数行加底纹（§3.2）", false,
			toggleSwitch("swZebra", func() bool { return st.zebra.Get() }, func() { v := !st.zebra.GetUntracked(); st.zebra.Set(v); st.setSvc.Set("zebra", v); st.refreshQueue() })),
		settingsRow("动效", "关闭后：频谱停帧、LED 直切、无 marquee", false,
			toggleSwitch("swMotion", func() bool { return st.setSvc.Bool("motion", true) }, func() { st.setSvc.Set("motion", !st.setSvc.Bool("motion", true)) })),
		settingsRow("支持磁吸", "开启后可磁吸；关闭后磁吸/分离按钮隐藏且停用磁吸", true,
			toggleSwitch("swDockEnabled", func() bool { return st.dockMagnetOnUI() }, func() {
				v := !st.dockMagnetEnabled()
				if st.dockEnabled != nil {
					st.dockEnabled.Set(v)
				}
				if st.setSvc != nil {
					_ = st.setSvc.Set("dockEnabled", v)
				}
			})),
	)
}

// settingsLibrary 音乐库组（R01/R14）：文件夹列表 + 添加 / 重扫 / 重建。
func settingsLibrary(st *state) core.Node {
	folRow := func(f storage.Folder) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Edges{Top: 6, Bottom: 6}}, Children: []core.Node{
			core.Icon{SVG: lucide.Folder(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: colText3()}},
			core.Text{Content: f.Path, Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: 11, Color: core.RGB(cText1)}, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle},
			base.Button{TestID: "folRemove", OnPress: func(core.PressEvent) {
				if st.ls != nil {
					_ = st.ls.RemoveFolder(f.ID)
					st.reloadFolders()
					st.refreshQueue()
				}
			}, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Hover: &core.Style{Background: core.RGB(cSurface2)}}, Children: []core.Node{iconNode(lucide.X(), 12, colText3())}},
		}}
	}
	list := core.View{Style: core.Style{Direction: core.Column, Gap: 2}, Children: []core.Node{
		core.Each(func() []storage.Folder { return st.folders.Get() }, func(f storage.Folder) int64 { return f.ID },
			func(_ *core.Scope, item func() storage.Folder, _ func() int) core.Node { return folRow(item()) }),
	}}
	return groupCol("音乐库",
		list,
		core.View{Style: core.Style{Direction: core.Row, Gap: 8, Margin: core.Edges{Top: 8}}, Children: []core.Node{
			setBtn("btnAddFolder", "添加文件夹…", func() {
				if st.scope == nil || st.ls == nil {
					return
				}
				st.scope.PickDirectories(core.PickDirectoriesOptions{Title: "选择音乐文件夹", Multiple: true}, func(dirs []core.Directory, err error) {
					if err != nil {
						return
					}
					for _, d := range dirs {
						if d.Path != "" {
							_, _ = st.ls.AddFolder(d.Path)
						}
					}
					st.reloadFolders()
					st.refreshQueue()
				})
			}),
			setBtn("btnRescan", "重新扫描", func() { st.rescanAll() }),
			setBtn("btnRebuildDB", "重建数据库", func() {
				if db != nil {
					_, _ = db.CheckAndRebuild()
					st.reloadFolders()
					st.refreshQueue()
				}
			}),
		}},
	)
}

// settingsPlayback / settingsAudio / settingsHotkeys：占位（4-B.7c/d/e）。
func settingsPlayback(st *state) core.Node {
	return groupCol("播放",
		settingsRow("默认播放模式", "顺序 / 列表循环 / 单曲循环 / 随机（R04）", false, microSeg("msegDefaultMode", []string{"顺序", "循环", "单曲", "随机"}, func() int { return modeIdxName(st.setSvc.String("defaultMode", "order")) }, func(i int) { st.setSvc.Set("defaultMode", []string{"order", "repeat", "one", "shuffle"}[i]) })),
		settingsRow("关闭窗口时", "隐藏继续播放 / 最小化到托盘 / 退出（R11 ③）", false, microSeg("msegClose", []string{"隐藏", "托盘", "退出"}, func() int { return closeIdx(st.setSvc.String("closeBehavior", "hide")) }, func(i int) { st.setSvc.Set("closeBehavior", []string{"hide", "tray", "quit"}[i]) })),
		settingsRow("自动播放", "启动时自动从上次位置继续播放（R19）", true, toggleSwitch("swAutoPlay", func() bool { return st.setSvc.Bool("autoPlay", false) }, func() { v := !st.setSvc.Bool("autoPlay", false); st.setSvc.Set("autoPlay", v) })),
	)
}

func settingsAudio(st *state) core.Node {
	var devBtns []core.Node
	if st.devList != nil {
		for _, d := range st.devList.Get() {
			d := d
			devBtns = append(devBtns, setBtn("dev-"+d.ID, d.Name, func() {
				switchAudioDevice(st, d.ID)
			}))
		}
	}
	if len(devBtns) == 0 {
		devBtns = append(devBtns, core.Text{Content: "无可用输出设备", Style: core.Style{FontSize: 11, Color: colText3()}})
	}
	return groupCol("音频",
		settingsRow("输出设备", "切换即时生效，当前曲目从原进度续播（R07 ③）", false,
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6, JustifyContent: core.JustifyEnd}, Children: devBtns}),
		settingsRow("缓冲大小", "延迟与稳定性的折衷（R07）", false,
			microSeg("msegBuffer", []string{"256", "512", "1024"}, bufIdxFn(st), func(i int) {
				_ = st.setSvc.Set("buffer", []int{256, 512, 1024}[i])
				if st.ps != nil && st.stream != nil {
					if t, ok := st.ps.Current(); ok {
						st.startStreamAt(t, seekPos(st)) // 缓冲即时生效并从原进度续播
					}
				}
			})),
		settingsRow("Gapless", "曲间无缝衔接（R06 ②）", false,
			toggleSwitch("swGapless", func() bool { return st.setSvc.Bool("gapless", true) }, func() {
				on := !st.setSvc.Bool("gapless", true)
				_ = st.setSvc.Set("gapless", on)
				if st.stream != nil {
					st.stream.SetGapless(on)
					if on {
						st.ensureGaplessNext()
					} else {
						st.clearPreload()
					}
				}
			})),
		settingsRow("bit-perfect", "原始采样率/位深直通（R06 ①，真机验证）", false,
			toggleSwitch("swBitPerfect", func() bool { return st.setSvc.Bool("bitPerfect", true) }, func() {
				_ = st.setSvc.Set("bitPerfect", !st.setSvc.Bool("bitPerfect", true))
				if st.stream != nil {
					st.updateBitInfo(st.stream.SampleRate(), st.stream.BitDepth(), st.stream.Channels())
				}
			})),
		settingsRow("输出协商", "当前流实际输出格式（R06 ①）", true,
			core.Dynamic(func(_ *core.Scope) core.Node {
				return core.Text{Content: st.bitInfo.Get(), Style: core.Style{FontSize: 11, Color: colText2(), LineHeight: 15}}
			})),
	)
}

// bufIdxFn 缓冲档位下标。
func bufIdxFn(st *state) func() int {
	return func() int {
		switch st.setSvc.Int("buffer", 512) {
		case 256:
			return 0
		case 1024:
			return 2
		}
		return 1
	}
}

// settingsHotkeys R16 快捷键组：默认表列表 + 行内录制改绑 + 冲突提示 + 单行/全部恢复默认。
// 录制键捕获挂在 settings-root 的 OnKeyDown（见 settingsView），Esc 取消。
func settingsHotkeys(st *state) core.Node {
	svc := st.keys
	rows := make([]core.Node, 0, len(svc.Actions())+2)
	rows = append(rows, core.Text{ContentFunc: func() string {
		if msg := st.hkMsg.Get(); msg != "" {
			return msg
		}
		if rec := st.hkRecording.Get(); rec != "" {
			return "录制中：按下新组合键（Esc 取消）"
		}
		return "点击组合键开始录制；改绑即时生效并保存（R16 ②）"
	}, Style: core.Style{FontSize: 10, Color: colText3(), LineHeight: 14, Margin: core.Edges{Bottom: 4}}})
	for _, a := range svc.Actions() {
		act := a
		rows = append(rows, core.View{Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
			Padding: core.Edges{Top: 6, Bottom: 6},
		}, Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column, Gap: 1}, Children: []core.Node{
				core.Text{Content: act.Label, Style: core.Style{FontSize: 12, Color: core.RGB(cText1)}},
			}},
			base.Button{TestID: "hk-" + act.ID,
				OnPress: func(core.PressEvent) {
					st.hkMsg.Set("")
					if st.hkRecording.GetUntracked() == act.ID {
						st.hkRecording.Set("") // 再点同行 = 取消
					} else {
						st.hkRecording.Set(act.ID)
						st.setRootRef.Focus() // 焦点移到根，OnKeyDown 接录制键
					}
				},
				StyleFunc: func() core.Style {
					rec := st.hkRecording.Get() == act.ID
					base := core.Style{
						Height: core.Pt(22), CornerRadius: 6, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
						Padding:    core.Edges{Left: 8, Right: 8},
						Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
						Hover: &core.Style{BorderColor: core.RGB(cAccentHi)},
					}
					if rec {
						base.BorderColor = core.RGB(cAccent)
						base.Background = colAccentSoft12()
					}
					return base
				},
				Children: []core.Node{core.Text{ContentFunc: func() string {
					if st.hkRecording.Get() == act.ID {
						return "按键…"
					}
					return hotkeyLabel(st, svc.ComboOf(act.ID))
				}, StyleFunc: func() core.Style {
					s := core.Style{FontSize: 11, FontFamily: core.FontMonospace, Color: colText2()}
					if svc.Customized(act.ID) {
						s.Color = core.RGB(cAccentHi)
					}
					if st.hkRecording.Get() == act.ID {
						s.Color = core.RGB(cAccentHi)
					}
					return s
				}}},
			},
			core.Show{When: func() bool { return svc.Customized(act.ID) }, Then: func(*core.Scope) core.Node {
				return base.Button{TestID: "hkDef-" + act.ID, OnPress: func(core.PressEvent) {
					persist := svc.ResetOne(act.ID)
					_ = st.setSvc.Set("hotkeys", persist)
					st.hkMsg.Set("已恢复默认：" + act.Label)
				}, Style: core.Style{
					Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 6,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Hover: &core.Style{Background: core.RGB(cSurface2)},
				}, Children: []core.Node{iconNode(lucide.RotateCcw(), 11, colText3())}}
			}},
		}})
	}
	rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Margin: core.Edges{Top: 6}}, Children: []core.Node{
		setBtn("hkResetAll", "全部恢复默认", func() {
			persist := svc.ResetAll()
			_ = st.setSvc.Delete("hotkeys")
			_ = st.setSvc.Set("hotkeys", persist) // 空 map 落库，重启仍为空
			st.hkRecording.Set("")
			st.hkMsg.Set("已恢复全部默认快捷键")
		}),
	}})
	return groupCol("快捷键", rows...)
}

// hotkeyLabel 组合展示名：macOS 用 ⌃⌥⇧⌘ 符号（修饰序 ctrl/alt/shift/meta + 键名大写），
// 其余端用 Ctrl+Alt+Shift+Key 大写形。
func hotkeyLabel(st *state, combo string) string {
	if combo == "" {
		return "—"
	}
	parts := strings.Split(combo, "+")
	key := parts[len(parts)-1]
	mods := parts[:len(parts)-1]
	if st.keys.IsApple() {
		sym := map[string]string{"ctrl": "⌃", "alt": "⌥", "shift": "⇧", "meta": "⌘"}
		var b strings.Builder
		for _, m := range mods {
			b.WriteString(sym[m])
		}
		b.WriteString(strings.ToUpper(key))
		return b.String()
	}
	for i, m := range mods {
		mods[i] = strings.ToUpper(m[:1]) + m[1:]
	}
	mods = append(mods, strings.ToUpper(key))
	return strings.Join(mods, "+")
}

// setBtn 设置内的小按钮。
func setBtn(testID, label string, onPress func()) core.Node {
	return base.Button{TestID: testID, OnPress: func(core.PressEvent) {
		if onPress != nil {
			onPress()
		}
	}, Style: core.Style{
		Height: core.Pt(26), Padding: core.Edges{Left: 10, Right: 10}, CornerRadius: 8,
		Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		Hover: &core.Style{BorderColor: core.RGB(cBorderStrong)},
	}, Children: []core.Node{core.Text{Content: label, Style: core.Style{FontSize: 11, Color: colText2()}, MaxLines: 1}}}
}

func modeIdxName(m string) int {
	switch m {
	case "repeat":
		return 1
	case "one":
		return 2
	case "shuffle":
		return 3
	}
	return 0
}

func closeIdx(c string) int {
	switch c {
	case "tray":
		return 1
	case "quit":
		return 2
	}
	return 0
}

// settingsRow 是「名称 + 说明 | 控件」一行；末行无底边。
func settingsRow(name, desc string, last bool, control core.Node) core.Node {
	s := core.Style{
		Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14,
		Padding: core.Edges{Top: 9, Right: 2, Bottom: 9, Left: 2},
	}
	if !last {
		s = bottomDivider(s, colHairline())
	}
	return core.View{
		Style: s,
		Children: []core.Node{
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column, Gap: 1},
				Children: []core.Node{
					core.Text{
						Content: name,
						Style:   core.Style{FontSize: 12, FontWeight: core.FontWeightMedium, Color: core.RGB(cText1), LineHeight: 16},
					},
					core.Text{
						Content: desc,
						Style:   core.Style{FontSize: 10, Color: colText3(), LineHeight: 14},
					},
				},
			},
			core.View{
				Style:    core.Style{FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{control},
			},
		},
	}
}

// toggleSwitch 是 36×20 的开关（静态 ON 外观）。
func toggleSwitch(testID string, on func() bool, onPress func()) core.Node {
	return base.Button{
		TestID: testID,
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		StyleFunc: func() core.Style {
			s := core.Style{
				Width: core.Pt(36), Height: core.Pt(20), FlexShrink: core.NoShrink, CornerRadius: 999,
				BorderWidth: 1, BorderColor: core.Transparent, Position: core.Relative,
			}
			if on != nil && on() {
				s.Background = core.RGB(cAccent)
			} else {
				s.Background = core.RGB(cSurface2)
			}
			return s
		},
		Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				left := core.Pt(2)
				if on != nil && on() {
					left = core.Pt(18)
				}
				return core.Style{Position: core.Absolute, Left: left, Top: core.Pt(2), Width: core.Pt(14), Height: core.Pt(14), CornerRadius: 999, Background: core.RGB(0xFFFFFF), Shadows: []core.BoxShadow{{Offset: core.Point{Y: 1}, Blur: 3, Color: core.RGBA(0x000000, 0.35)}}}
			}},
		},
	}
}

// microSeg 是分段选择器（静态选中项 activeIdx）。
func microSeg(testID string, opts []string, active func() int, onPress func(int)) core.Node {
	items := make([]core.Node, 0, len(opts))
	for i, label := range opts {
		i := i
		items = append(items, base.Button{
			OnPress: func(core.PressEvent) {
				if onPress != nil {
					onPress(i)
				}
			},
			StyleFunc: func() core.Style {
				s := core.Style{Padding: core.Edges{Top: 2, Right: 8, Bottom: 2, Left: 8}, CornerRadius: 5}
				if active != nil && active() == i {
					s.Background = core.RGB(cAccent)
				}
				return s
			},
			Children: []core.Node{
				core.Text{Content: label, StyleFunc: func() core.Style {
					ts := core.Style{FontSize: 10, Color: colText3()}
					if active != nil && active() == i {
						ts.Color = core.RGB(0xFFFFFF)
						ts.FontWeight = core.FontWeightSemibold
					}
					return ts
				}, MaxLines: 1},
			},
		})
	}
	return core.View{
		TestID: testID,
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 2,
			Padding: core.All(2), CornerRadius: 8,
			Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
		},
		Children: items,
	}
}

// settingsFoot 是底栏：提示 + 恢复默认 + 保存并关闭。
func settingsFoot(hide func()) core.Node {
	return core.View{
		Style: topDivider(core.Style{
			FlexShrink: core.NoShrink,
			Direction:  core.Row, AlignItems: core.AlignCenter, Gap: 8,
			Padding:    core.Edges{Top: 9, Right: 14, Bottom: 9, Left: 14},
			Background: core.RGB(cPanel),
		}, colHairline()),
		Children: []core.Node{
			core.Text{
				Content:  "改动即时生效并持久化（R13 ① / R14）",
				Style:    core.Style{FontSize: 10, Color: colText3()},
				MaxLines: 1,
			},
			core.View{Style: core.Style{FlexGrow: 1}},
			base.Button{
				TestID: "btnSetReset",
				Style: core.Style{
					Height: core.Pt(24), Padding: core.Edges{Left: 10, Right: 10}, CornerRadius: 8,
					Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Hover: &core.Style{BorderColor: core.RGB(cBorderStrong)},
				},
				Children: []core.Node{
					core.Text{Content: "恢复默认", Style: core.Style{FontSize: 11, Color: colText2()}, MaxLines: 1},
				},
			},
			base.Button{
				TestID:  "btnSetSave",
				OnPress: func(core.PressEvent) { hide() },
				Style: core.Style{
					Height: core.Pt(24), Padding: core.Edges{Left: 10, Right: 10}, CornerRadius: 8,
					Background: core.RGB(cAccent), BorderWidth: 1, BorderColor: core.Transparent,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Hover:  &core.Style{Opacity: core.Alpha(0.92)},
					Active: &core.Style{Opacity: core.Alpha(0.84)},
				},
				Children: []core.Node{
					core.Text{Content: "保存并关闭", Style: core.Style{FontSize: 11, FontWeight: core.FontWeightSemibold, Color: core.RGB(0xFFFFFF)}, MaxLines: 1},
				},
			},
		},
	}
}
