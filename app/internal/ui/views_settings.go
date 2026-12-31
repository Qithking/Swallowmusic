package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"strconv"
	"strings"

	"swallowmusic/internal/appmodel"
	"swallowmusic/internal/hotkey"
	"swallowmusic/internal/storage"
)

// settingsView 是「设置」独立小窗（560×430）：外观组静态版（R13 ①）。
func settingsView(st Model) core.Node {
	touchPalette(st)
	hideSettings := func() {
		if st.Settings() != nil {
			st.Settings().Hide()
		}
	}

	return core.View{
		TestID: "settings-root",
		// R16 录制态：hkRecording 期间接住任意键（先于应用级绑定与控件）。
		Ref:       st.SetRootRefPtr(),
		Focusable: func() bool { return true },
		OnKeyDown: func(e core.KeyEvent) bool {
			if st.HkRecording().GetUntracked() == "" {
				return false
			}
			id := st.HkRecording().GetUntracked()
			if e.Key == "escape" {
				st.HkRecording().Set("")
				st.HkMsg().Set("已取消录制")
				return true
			}
			combo := hotkey.ComboFromEvent(e)
			if combo == "" {
				return true // 纯修饰键：继续等组合的最后一键
			}
			persist, err := st.Keys().Set(id, combo)
			st.HkRecording().Set("")
			if err != nil {
				st.HkMsg().Set("冲突：" + err.Error())
				return true
			}
			if st.SetSvc() != nil {
				st.SaveSetting("hotkeys", persist)
			}
			st.RebindHotkey(combo) // 新组合即时生效（R16 ②）
			label := ""
			for _, a := range st.Keys().Actions() {
				if a.ID == id {
					label = a.Label
				}
			}
			st.HkMsg().Set("已改绑「" + label + "」→ " + hotkeyLabel(st, combo))
			return true
		},
		Style: core.Style{
			Width:        core.Pt(appmodel.SetW),
			Height:       core.Pt(appmodel.SetH),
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
							trafficButton("btnSetClose", cTrafficRed, lucide.X(), hideSettings),
							trafficButton("btnSetMin", cTrafficYellow, lucide.Minus(), nil),
							trafficButton("btnSetNop", cTrafficGreen, lucide.Maximize2(), nil),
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
			settingsFoot(st, hideSettings),
		},
	}
}

// settingsNav 是五组导航（外观选中；其余组静态占位）。
func settingsNav(st Model) core.Node {
	item := func(testID, label string, svg *core.SVG, key string) core.Node {
		return base.Button{
			TestID:  testID,
			OnPress: func(core.PressEvent) { st.SetGroup().Set(key) },
			StyleFunc: func() core.Style {
				active := st.SetGroup().Get() == key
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
					if st.SetGroup().Get() == key {
						c = core.RGB(cAccentHi)
					}
					return core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: c}
				}},
				core.Text{Content: label, StyleFunc: func() core.Style {
					tc := colText2()
					fw := core.FontWeightMedium
					if st.SetGroup().Get() == key {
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
			item("navGeneral", "通用", lucide.SlidersHorizontal(), "general"), // R23（rev.9）：通用组置第 1 组（G1）
			item("navAppearance", "外观", lucide.Palette(), "appearance"),
			item("navAudio", "音频", lucide.Speaker(), "audio"),
			item("navLibrary", "音乐库", lucide.Folder(), "library"),
			item("navPlayback", "播放", lucide.Play(), "playback"),
			item("navHotkeys", "快捷键", lucide.Keyboard(), "hotkeys"),
			item("navAbout", "关于", lucide.Info(), "about"),
		},
	}
}

// settingsBody 是右侧可滚动设置区。
func settingsBody(st Model) core.Node {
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
						switch st.SetGroup().Get() {
						case "general":
							return settingsGeneral(st)
						case "library":
							return settingsLibrary(st)
						case "playback":
							return settingsPlayback(st)
						case "audio":
							return settingsAudio(st)
						case "hotkeys":
							return settingsHotkeys(st)
						case "about":
							return settingsAbout(st)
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

// settingsGeneral 通用组（R23/R24，rev.9：导航第 1 组，G1 用户确认）。
func settingsGeneral(st Model) core.Node {
	return groupCol("通用",
		settingsRow("开机启动", "系统登录后自动启动 SwallowMusic（R23；开关与系统登录项双向同步，macOS 仅安装版生效）", false,
			toggleSwitch("swLaunchAtLogin", func() bool { return st.CfgBool("launchAtLogin", false) }, func() {
				st.SaveSetting("launchAtLogin", !st.CfgBool("launchAtLogin", false))
				st.ApplyLaunchAtLogin() // 注册/注销系统登录项（R23 即时生效）
			})),
		settingsRow("托盘显示", "三选一，即时生效（R24）。当前播放歌曲＝「歌名 - 艺人名」循环滚动（macOS 菜单栏，最大 120px，未播放回退应用图标）；Windows/Linux 受系统托盘尺寸限制降级为音符图标 + 悬停提示完整歌名", true,
			microSeg("msegTrayDisplay", []string{"应用图标", "当前播放歌曲", "系统音乐图标"},
				func() int { return trayDisplayIdx(st.CfgString("trayDisplay", "app")) },
				func(i int) {
					st.SaveSetting("trayDisplay", []string{"app", "song", "music"}[i])
					st.ApplyTrayMode() // 重建托盘（R24 即时生效）
				})),
	)
}

// trayDisplayIdx 托盘显示设置 → 分段下标。
func trayDisplayIdx(s string) int {
	switch s {
	case "song":
		return 1
	case "music":
		return 2
	}
	return 0
}

// settingsAppearance 外观组（主题/取色/频谱/交替行/动效/支持磁吸）。
func settingsAppearance(st Model) core.Node {
	return groupCol("外观",
		settingsRow("主题", "浅色 / 深色 / 跟随系统（R13 ①）", false,
			microSeg("msegTheme", []string{"跟随系统", "浅色", "深色"}, func() int { return st.ThemeIdx() }, func(i int) {
				st.SaveSetting("theme", []string{"system", "light", "dark"}[i])
			})),
		settingsRow("封面取色强调", "当前行 / 进度 / 歌词高亮 / 时钟 / 频谱色阶用取色 accent，不铺底", false,
			toggleSwitch("swColorPick", func() bool { return st.CfgBool("colorPick", true) }, func() {
				v := !st.CfgBool("colorPick", true)
				st.SaveSetting("colorPick", v)
				st.ApplyColorPick(v) // R13 ①：取色强调即时生效（R02）
			})),
		settingsRow("频谱可视化", "常开 / 仅播放时 / 关闭（F1 同效；关闭可省 CPU/内存）", false,
			microSeg("msegSpectrum", []string{"开", "仅播放", "关"}, func() int { return st.SpecIdx() }, func(i int) {
				v := []string{"on", "play", "off"}[i]
				st.SaveSetting("spectrum", v)
				st.SpectrumMode().Set(v)
			})),
		settingsRow("交替行纹", "列表偶数行加底纹（§3.2）", false,
			toggleSwitch("swZebra", func() bool { return st.Zebra().Get() }, func() {
				v := !st.Zebra().GetUntracked()
				st.Zebra().Set(v)
				st.SaveSetting("zebra", v)
				st.RefreshQueue()
			})),
		settingsRow("动效", "关闭后：频谱停帧、LED 直切、无 marquee", false,
			toggleSwitch("swMotion", func() bool { return st.CfgBool("motion", true) }, func() {
				st.SaveSetting("motion", !st.CfgBool("motion", true))
			})),
		settingsRow("支持磁吸", "开启后可磁吸；关闭后磁吸/分离按钮隐藏且停用磁吸", true,
			toggleSwitch("swDockEnabled", func() bool { return st.DockMagnetOnUI() }, func() {
				v := !st.DockMagnetEnabled()
				if st.DockEnabled() != nil {
					st.DockEnabled().Set(v)
				}
				st.SaveSetting("dockEnabled", v)
			})),
	)
}

// settingsLibrary 音乐库组（R01/R14）：文件夹列表 + 添加 / 重扫 / 重建。耗时操作走后台任务（libBusy 非空时按钮置灰并显示进度文案），避免点击后界面无响应。
func settingsLibrary(st Model) core.Node {
	busy := func() bool {
		return st.LibBusy() != nil && st.LibBusy().Get() != ""
	}
	folRow := func(f storage.Folder) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Edges{Top: 6, Bottom: 6}}, Children: []core.Node{
			core.Icon{SVG: lucide.Folder(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: colText3()}},
			core.Text{Content: f.Path, Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: 11, Color: core.RGB(cText1)}, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle},
			base.Button{TestID: "folRemove", Disabled: busy, OnPress: func(core.PressEvent) {
				if st.Ls() != nil && !busy() {
					_ = st.Ls().RemoveFolder(f.ID)
					st.ReloadFolders()
					st.RefreshQueue()
				}
			}, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Hover: &core.Style{Background: core.RGB(cSurface2)}}, Children: []core.Node{iconNode(lucide.X(), 12, colText3())}},
		}}
	}
	list := core.View{Style: core.Style{Direction: core.Column, Gap: 2}, Children: []core.Node{
		core.Show{When: func() bool {
			return st.Folders() != nil && len(st.Folders().Get()) == 0
		}, Then: func(*core.Scope) core.Node {
			return core.Text{Content: "尚未添加音乐文件夹", Style: core.Style{FontSize: 11, Color: colText3(), Padding: core.Edges{Top: 4, Bottom: 4}}}
		}},
		core.Each(func() []storage.Folder {
			if st.Folders() == nil {
				return nil
			}
			return st.Folders().Get()
		}, func(f storage.Folder) int64 { return f.ID },
			func(_ *core.Scope, item func() storage.Folder, _ func() int) core.Node { return folRow(item()) }),
	}}
	return groupCol("音乐库",
		list,
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, Margin: core.Edges{Top: 8}}, Children: []core.Node{
			setBtnEx("btnAddFolder", "添加文件夹…", busy, func() {
				if st.Scope() == nil || st.Ls() == nil {
					return
				}
				st.Scope().PickDirectories(core.PickDirectoriesOptions{Title: "选择音乐文件夹", Multiple: true}, func(dirs []core.Directory, err error) {
					if err != nil {
						return
					}
					paths := make([]string, 0, len(dirs))
					for _, d := range dirs {
						if d.Path != "" {
							paths = append(paths, d.Path)
						}
					}
					st.AddFolderPaths(paths)
				})
			}),
			setBtnEx("btnRescan", "重新扫描", busy, func() { st.RescanAllAsync() }),
			setBtnEx("btnRebuildDB", "重建数据库", busy, func() { st.RebuildDBAsync() }),
		}},
		core.Show{When: busy, Then: func(*core.Scope) core.Node {
			return core.View{TestID: "libBusy", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Margin: core.Edges{Top: 10}}, Children: []core.Node{
				core.Text{ContentFunc: func() string {
					if st.LibBusy() == nil {
						return ""
					}
					return st.LibBusy().Get()
				}, Style: core.Style{FontSize: 11, Color: core.RGB(cAccentDeep)}},
			}}
		}},
	)
}

// settingsPlayback / settingsAudio / settingsHotkeys：占位（4-B.7c/d/e）。
func settingsPlayback(st Model) core.Node {
	return groupCol("播放",
		settingsRow("默认播放模式", "顺序 / 列表循环 / 单曲循环 / 随机（R04）", false,
			microSeg("msegDefaultMode", []string{"顺序", "循环", "单曲", "随机"}, func() int { return modeIdxName(st.CfgString("defaultMode", "order")) }, func(i int) {
				st.SaveSetting("defaultMode", []string{"order", "repeat", "one", "shuffle"}[i])
				st.SetMode(i) // 即时生效（R13 ①）
			})),
		settingsRow("关闭窗口时", "隐藏继续播放 / 最小化到托盘 / 退出（R11 ③）", false,
			microSeg("msegClose", []string{"隐藏", "托盘", "退出"}, func() int { return closeIdx(st.CfgString("closeBehavior", "hide")) }, func(i int) {
				st.SaveSetting("closeBehavior", []string{"hide", "tray", "quit"}[i])
			})),
		settingsRow("启动自动续播", "开启后启动时自动从上次位置继续播放；关闭时只恢复上次进度（R19）", true,
			toggleSwitch("swAutoPlay", func() bool { return st.CfgBool("autoPlay", false) }, func() {
				st.SaveSetting("autoPlay", !st.CfgBool("autoPlay", false))
			})),
	)
}

func settingsAudio(st Model) core.Node {
	return groupCol("音频",
		settingsRow("输出设备", "切换即时生效，当前曲目从原进度续播（R07 ③）", false,
			deviceSelect(st)),
		settingsRow("缓冲大小", "延迟与稳定性的折衷（R07）", false,
			microSeg("msegBuffer", []string{"256", "512", "1024"}, bufIdxFn(st), func(i int) {
				st.SaveSetting("buffer", []int{256, 512, 1024}[i])
				restart := func() {
					if st.Ps() != nil && st.Stream() != nil {
						if t, ok := st.Ps().Current(); ok {
							st.StartStreamAt(t, st.SeekPos()) // 缓冲即时生效并从原进度续播
						}
					}
				}
				if st.Scope() != nil {
					st.Scope().Post(restart) // 先刷新选中态，再重建输出流
				} else {
					restart()
				}
			})),
		settingsRow("Gapless", "曲间无缝衔接（R06 ②）", false,
			toggleSwitch("swGapless", func() bool { return st.CfgBool("gapless", true) }, func() {
				on := !st.CfgBool("gapless", true)
				st.SaveSetting("gapless", on)
				if st.Stream() != nil {
					st.Stream().SetGapless(on)
					if on {
						st.EnsureGaplessNext()
					} else {
						st.ClearPreload()
					}
				}
			})),
		settingsRow("bit-perfect", "原始采样率/位深直通（R06 ①，真机验证）", false,
			toggleSwitch("swBitPerfect", func() bool { return st.CfgBool("bitPerfect", true) }, func() {
				on := !st.CfgBool("bitPerfect", true)
				st.SaveSetting("bitPerfect", on)
				if st.Stream() != nil {
					st.UpdateBitInfo(st.Stream().SampleRate(), st.Stream().BitDepth(), st.Stream().Channels())
				}
			})),
		settingsRowFull("输出协商", "当前流实际输出格式（R06 ①）",
			core.Dynamic(func(_ *core.Scope) core.Node {
				return core.Text{TestID: "bitInfoText", ContentFunc: func() string {
					if st.BitInfo() == nil {
						return "未输出"
					}
					return st.BitInfo().Get()
				}, Style: core.Style{FontSize: 11, Color: colText2(), LineHeight: 16}}
			})),
	)
}

// deviceSelect 是「输出设备」下拉选择器（R07 ③）：选项 = 系统默认 + 系统设备列表；当前值随 device 设置与设备枚举实时刷新；选择后立即切换并从原进度续播。
func deviceSelect(st Model) core.Node {
	items := func() []base.SelectItem {
		out := []base.SelectItem{{Value: "", Title: "系统默认"}}
		if st.DevList() != nil {
			for _, d := range st.DevList().Get() {
				if d.ID == "" {
					continue
				}
				title := d.Name
				if title == "" {
					title = d.ID
				}
				if d.Default {
					title += "（默认）"
				}
				out = append(out, base.SelectItem{Value: d.ID, Title: title})
			}
		}
		return out
	}
	currentValue := func() *string {
		v := ""
		if st.SetSvc() != nil {
			v = st.SetSvc().String("device", "")
		}
		if v != "" && st.DevList() != nil {
			found := false
			for _, d := range st.DevList().Get() {
				if d.ID == v {
					found = true
					break
				}
			}
			if !found {
				v = ""
			}
		}
		return &v
	}
	label := func() string {
		st.CfgRev()
		v := ""
		if current := currentValue(); current != nil {
			v = *current
		}
		if v == "" {
			return "系统默认"
		}
		if st.DevList() != nil {
			for _, d := range st.DevList().Get() {
				if d.ID == v {
					if d.Name != "" {
						return d.Name
					}
					return d.ID
				}
			}
		}
		return "系统默认"
	}
	return base.Select{
		TestID: "selDevice",
		Label:  "输出设备",
		Items:  items,
		Value: func() *string {
			st.CfgRev()
			return currentValue()
		},
		OnChange: func(v *string) {
			if v == nil {
				return
			}
			st.SwitchAudioDevice(*v)
			st.BumpSetRev()
		},
		Offset: 4, Margin: 8,
		Style: core.Style{
			Width: core.Pt(190), Height: core.Pt(28),
			Padding:   core.Edges{Left: 10, Right: 8},
			Direction: core.Row, AlignItems: core.AlignCenter,
			Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
			CornerRadius: 8,
			Hover:        &core.Style{BorderColor: core.RGB(cBorderStrong)},
			FocusVisible: &core.Style{BorderColor: core.RGB(cAccent)},
		},
		Trigger: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{ContentFunc: label, Style: core.Style{FontSize: 11, Color: core.RGB(cText1), FlexGrow: 1}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail},
			iconNode(lucide.ChevronDown(), 12, colText3()),
		}},
		PopupStyle: core.Style{
			Background: core.RGB(cPanel), BorderWidth: 1, BorderColor: core.RGB(cBorder),
			CornerRadius: 8, Padding: core.All(4), Shadows: shadowL2(),
		},
		ListStyle: core.Style{Direction: core.Column, Gap: 1},
		ItemStyle: core.Style{
			Padding: core.Edges{Top: 6, Right: 8, Bottom: 6, Left: 8}, CornerRadius: 6,
			Hover:    &core.Style{Background: core.RGB(cSurface)},
			Selected: &core.Style{Background: colAccentSoft()},
			Focus:    &core.Style{Background: core.RGB(cSurface)},
		},
		RenderItem: func(e base.SelectEntry) core.Node {
			return core.Text{TestID: "selDevice-" + strconv.Itoa(e.Index), Content: e.Title, Style: core.Style{FontSize: 11, Color: core.RGB(cText1)}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail}
		},
	}
}

// bufIdxFn 缓冲档位下标。
func bufIdxFn(st Model) func() int {
	return func() int {
		switch st.CfgInt("buffer", 512) {
		case 256:
			return 0
		case 1024:
			return 2
		}
		return 1
	}
}

// settingsHotkeys R16 快捷键组：默认表列表 + 行内录制改绑 + 冲突提示 + 单行/全部恢复默认。录制键捕获挂在 settings-root 的 OnKeyDown（见 settingsView），Esc 取消。
func settingsHotkeys(st Model) core.Node {
	svc := st.Keys()
	rows := make([]core.Node, 0, len(svc.Actions())+2)
	rows = append(rows, core.Text{ContentFunc: func() string {
		if msg := st.HkMsg().Get(); msg != "" {
			return msg
		}
		if rec := st.HkRecording().Get(); rec != "" {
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
					st.HkMsg().Set("")
					if st.HkRecording().GetUntracked() == act.ID {
						st.HkRecording().Set("") // 再点同行 = 取消
					} else {
						st.HkRecording().Set(act.ID)
						st.SetRootRefPtr().Focus() // 焦点移到根，OnKeyDown 接录制键
					}
				},
				StyleFunc: func() core.Style {
					rec := st.HkRecording().Get() == act.ID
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
					if st.HkRecording().Get() == act.ID {
						return "按键…"
					}
					st.CfgRev()
					return hotkeyLabel(st, svc.ComboOf(act.ID))
				}, StyleFunc: func() core.Style {
					st.CfgRev()
					s := core.Style{FontSize: 11, FontFamily: core.FontMonospace, Color: colText2()}
					if svc.Customized(act.ID) {
						s.Color = core.RGB(cAccentHi)
					}
					if st.HkRecording().Get() == act.ID {
						s.Color = core.RGB(cAccentHi)
					}
					return s
				}}},
			},
			core.Show{When: func() bool { st.CfgRev(); return svc.Customized(act.ID) }, Then: func(*core.Scope) core.Node {
				return base.Button{TestID: "hkDef-" + act.ID, OnPress: func(core.PressEvent) {
					persist := svc.ResetOne(act.ID)
					if st.SetSvc() != nil {
						st.SaveSetting("hotkeys", persist)
					} else {
						st.BumpSetRev()
					}
					st.HkMsg().Set("已恢复默认：" + act.Label)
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
			if st.SetSvc() != nil {
				_ = st.SetSvc().Delete("hotkeys")
				st.SaveSetting("hotkeys", persist) // 空 map 落库，重启仍为空
			} else {
				st.BumpSetRev()
			}
			st.HkRecording().Set("")
			st.HkMsg().Set("已恢复全部默认快捷键")
		}),
	}})
	return groupCol("快捷键", rows...)
}

// hotkeyLabel 组合展示名：macOS 用 ⌃⌥⇧⌘ 符号（修饰序 ctrl/alt/shift/meta + 键名大写）；其余端用 Ctrl+Alt+Shift+Key 大写形。
func hotkeyLabel(st Model, combo string) string {
	if combo == "" {
		return "—"
	}
	parts := strings.Split(combo, "+")
	key := parts[len(parts)-1]
	mods := parts[:len(parts)-1]
	if st.Keys().IsApple() {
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
	return setBtnEx(testID, label, nil, onPress)
}

// setBtnEx 带禁用态的小按钮（disabled 非空时按状态置灰并拦截点击）。
func setBtnEx(testID, label string, disabled func() bool, onPress func()) core.Node {
	return base.Button{
		TestID:   testID,
		Disabled: disabled,
		OnPress: func(core.PressEvent) {
			if disabled != nil && disabled() {
				return
			}
			if onPress != nil {
				onPress()
			}
		},
		StyleFunc: func() core.Style {
			s := core.Style{
				Height: core.Pt(26), Padding: core.Edges{Left: 10, Right: 10}, CornerRadius: 8,
				Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover: &core.Style{BorderColor: core.RGB(cBorderStrong)},
			}
			if disabled != nil && disabled() {
				s.Opacity = core.Alpha(0.45)
				s.Hover = nil
			}
			return s
		},
		Children: []core.Node{core.Text{Content: label, Style: core.Style{FontSize: 11, Color: colText2()}, MaxLines: 1}},
	}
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

// settingsRowFull 是名称+说明在上、控件整行在下的设置行（用于长文本/宽控件）。
func settingsRowFull(name, desc string, control core.Node) core.Node {
	return core.View{
		Style: core.Style{Direction: core.Column, Gap: 6, Padding: core.Edges{Top: 9, Right: 2, Bottom: 9, Left: 2}},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Column, Gap: 1},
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
			control,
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
			TestID: testID + "-" + strconv.Itoa(i),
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
func settingsFoot(st Model, hide func()) core.Node {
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
				TestID:  "btnSetReset",
				OnPress: func(core.PressEvent) { st.ResetSettingsDefaults() },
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

// settingsAbout R21 关于组：应用卡片（图标/名称/当前版本/仓库钮）；+ 更新源分段（R22 ①）+ 更新版本分段（R22 ②）+ 检查更新（R22 ③）。
func settingsAbout(st Model) core.Node {
	card := core.View{
		TestID: "aboutCard",
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
			Padding: core.All(12), CornerRadius: 8, Margin: core.Edges{Bottom: 10},
			Background: core.RGB(cSurface), BorderWidth: 1, BorderColor: core.RGB(cBorder),
		},
		Children: []core.Node{
			core.View{Style: core.Style{
				Width: core.Pt(44), Height: core.Pt(44), FlexShrink: core.NoShrink, CornerRadius: 10, Overflow: core.Hidden,
				Background: colAccentSoft(), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			}, Children: []core.Node{
				core.Image{TestID: "aboutIcon", Source: core.ImageSource{Data: appIconPNG}, ResizeMode: core.Cover,
					Style: core.Style{Width: core.Pt(44), Height: core.Pt(44)}},
			}},
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column, Gap: 2}, Children: []core.Node{
				core.Text{Content: "SwallowMusic", Style: core.Style{FontSize: 15, FontWeight: core.FontWeightSemibold, Color: core.RGB(cText1)}},
				core.Text{TestID: "aboutVersion", ContentFunc: func() string { return "v" + st.CurrentAppVersion() },
					Style: core.Style{FontSize: 11, Color: colText2(), LineHeight: 15}},
			}},
			base.Button{TestID: "btnRepo", OnPress: func(core.PressEvent) {
				if st.Scope() != nil {
					st.Scope().OpenURL("https://github.com/"+appmodel.UpdateRepo, nil)
				}
			}, Style: core.Style{
				Width: core.Pt(26), Height: core.Pt(26), FlexShrink: core.NoShrink, CornerRadius: 6,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Hover: &core.Style{Background: core.RGB(cSurface2)},
			}, Children: []core.Node{iconNode(lucide.ExternalLink(), 13, colText3())}},
		},
	}
	return groupCol("关于",
		card,
		settingsRow("更新源", "GitHub 官网直连；或经 gh-proxy.com 镜像加速（R22 ①）", false,
			microSeg("msegUpdateSource", []string{"官网", "gh-proxy 镜像"}, func() int {
				if st.CfgString("updateSource", "github") == "ghproxy" {
					return 1
				}
				return 0
			}, func(i int) { st.SaveSetting("updateSource", []string{"github", "ghproxy"}[i]) })),
		settingsRow("更新版本", "稳定＝最新非预发布 Release；测试＝含 beta / rc 预发布（R22 ②）", false,
			microSeg("msegUpdateChannel", []string{"稳定", "测试"}, func() int {
				if st.CfgString("updateChannel", "stable") == "beta" {
					return 1
				}
				return 0
			}, func(i int) { st.SaveSetting("updateChannel", []string{"stable", "beta"}[i]) })),
		settingsRow("检查更新", "打开更新弹窗：检查 → 下载 → 安装并重启（R22 ③）", true,
			setBtn("btnCheckUpdate", "检查更新", func() { showUpdate(st, true) })),
	)
}
