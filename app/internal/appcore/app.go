// appcore 是应用的状态与业务核心：信号状态、播放内核接线、磁吸窗口布局、
// 托盘/快捷键/Now Playing/更新等系统能力，以及把界面壳装配起来的 App 入口。
//
// 界面在 internal/ui（经 ui.Model 契约解耦），共享常量/演示数据在 internal/appmodel。
// 运行：cd app && GOPROXY=https://goproxy.cn,direct ~/go/bin/nsgo dev
package appcore

import (
	"bytes"
	"context"
	"fmt"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"os"
	"runtime"
	"slices"
	"swallowmusic/internal/audio"
	"swallowmusic/internal/hotkey"
	"swallowmusic/internal/library"
	"swallowmusic/internal/player"
	"swallowmusic/internal/settings"
	"swallowmusic/internal/sleep"
	"swallowmusic/internal/storage"
	"swallowmusic/internal/theme"
	"swallowmusic/internal/ui"
	"swallowmusic/internal/update"
	"time"
)

// App 是应用壳：托盘常驻 + 无边框主窗/歌词副窗/设置小窗 + mini 面板 + 全局快捷键 + Now Playing + 打开方式。
func App(app *core.Scope, st *state) {
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit) // 关主窗后仍常驻菜单栏（R11）
	st.scope = app

	st.playing = core.NewSignal(app, true)
	st.title = core.NewSignal(app, "夜航")
	st.artist = core.NewSignal(app, "陈屿")
	st.album = core.NewSignal(app, "潮间带")
	st.year = core.NewSignal(app, 2023)
	st.total = core.NewSignal(app, fakeTotal)
	st.frame = core.NewSignal(app, 0)
	st.elapsed = core.NewSignal(app, 76*time.Second)
	st.fav = core.NewSignal(app, false) // 定稿 R02 截图：当前曲目未点亮收藏
	st.cover = core.NewSignalFunc(app, []byte(nil), bytes.Equal)
	st.palette = core.NewSignal(app, theme.DefaultTokens())
	st.pinMain = core.NewSignal(app, false)
	st.pinList = core.NewSignal(app, false)
	st.pinLyric = core.NewSignal(app, false)
	st.trayMode = core.NewSignal(app, "")
	st.trayText = core.NewSignal(app, "")
	st.trayScroll = core.NewSignal(app, 0.0)
	st.mode = core.NewSignal(app, 0)
	st.muted = core.NewSignal(app, false)
	st.volume = core.NewSignal(app, 100)
	st.query = core.NewSignal(app, "")
	st.libView = core.NewSignal(app, "queue")
	st.spectrumMode = core.NewSignal(app, "on")
	st.zebra = core.NewSignal(app, true)
	st.dockEnabled = core.NewSignal(app, true)
	st.setGroup = core.NewSignal(app, "appearance")
	st.setRev = core.NewSignal(app, 0)
	st.libBusy = core.NewSignal(app, "")
	st.folders = core.NewSignalFunc(app, []storage.Folder(nil), func(a, b []storage.Folder) bool { return len(a) == len(b) })
	st.lyricOpen = core.NewSignal(app, false) // 初始只显示主窗+列表合并，歌词窗不显示
	st.listOpen = core.NewSignal(app, true)
	st.segSizes = core.NewSignalFunc(app, defaultSegSizes(), func(a, b map[string]core.Point) bool {
		for _, k := range []string{regionNow, regionList, regionLyric} {
			if a[k] != b[k] {
				return false
			}
		}
		return true
	})
	st.seamListHover = core.NewSignal(app, false)
	st.seamLyricHover = core.NewSignal(app, false)
	st.dropped = core.NewSignalFunc(app, []string(nil), slices.Equal[[]string])
	st.dropOver = core.NewSignal(app, false)
	st.lastCmd = core.NewSignal(app, "无")
	st.devices = core.NewSignal(app, "枚举中…")
	st.dbInfo = core.NewSignal(app, "初始化中…")
	st.sleep = sleep.New(func(a sleep.Action) {
		if a == sleep.Quit {
			app.ExitApp()
		} else {
			setPlaying(st, false)
		}
	})
	st.keys = hotkey.New(runtime.GOOS == "darwin")
	st.hkRecording = core.NewSignal(app, "")
	st.hkMsg = core.NewSignal(app, "")
	st.dockGroups = core.NewSignalFunc(app, defaultGroups(), func(a, b [][]string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if len(a[i]) != len(b[i]) {
				return false
			}
			for j := range a[i] {
				if a[i][j] != b[i][j] {
					return false
				}
			}
		}
		return true
	})
	st.dockEdges = core.NewSignalFunc(app, defaultEdges(), func(a, b map[string]string) bool {
		if len(a) != len(b) {
			return false
		}
		for k, v := range a {
			if b[k] != v {
				return false
			}
		}
		return true
	})
	st.selID = core.NewSignal(app, "")
	st.sort = core.NewSignal(app, storage.Sort{})
	st.msg = core.NewSignal(app, "")
	st.confirmClear = core.NewSignal(app, false)
	st.bitInfo = core.NewSignal(app, "未输出")
	st.devList = core.NewSignalFunc(app, []audio.Device(nil), func(a, b []audio.Device) bool { return slices.Equal(a, b) })
	st.queue = core.NewSignalFunc(app, []fakeTrack(nil), queueEqual)
	st.lyricLines = core.NewSignalFunc(app, []library.LRCLine(nil), func(a, b []library.LRCLine) bool { return false })

	// R14：打开平台数据目录下的库并建表，恢复/播种播放状态（同步，首帧即有数据）。
	info := openStorage(st.dataDir)
	st.dbInfo.Set(info)
	if db != nil {
		st.ps = player.New(db)
		st.ls = library.NewService(db)
		st.setSvc = settings.New(db)
		st.colorCache = storage.NewColorCacheRepo(db)
		st.lyricCache = storage.NewLyricsCacheRepo(db)
		st.pruneLyricCache() // R10/R14：启动清掉失效曲目的歌词缓存
		// R16：从 settings("hotkeys") 恢复自定义映射（actionID → 组合）。
		var hk map[string]string
		if err := st.setSvc.GetInto("hotkeys", &hk); err != nil || hk == nil {
			hk = map[string]string{}
		}
		st.keys.UseCustom(hk)
		st.spectrumMode.Set(st.setSvc.String("spectrum", "on"))
		st.zebra.Set(st.setSvc.Bool("zebra", true))
		st.dockEnabled.Set(st.setSvc.Bool("dockEnabled", true))
		st.loadListSort() // R01 ②：列头排序跨启动保持（ui_state）
		if fl, err := st.ls.Folders(); err == nil {
			st.folders.Set(fl)
		}
		if err := st.ps.Boot(); err != nil {
			fmt.Fprintf(os.Stderr, "[R14] 恢复播放状态: %v\n", err)
		}
		if st.ps.Len() == 0 {
			st.seedDemo() // 空库：载入演示队列（对齐定稿 R02）
		} else if st.setSvc.Bool("autoPlay", false) {
			_ = st.ps.Play() // R19 启动自动续播（仅在设置开启时；进度恢复始终执行）
		}
		if dm := st.setSvc.String("defaultMode", "order"); dm != "order" && st.ps.Mode() == player.Order {
			_ = st.ps.SetMode(player.Mode(dm)) // R04 默认模式（无历史时）
		}
		st.syncFromPlayer()
	}
	// R14/R19：退出时把流式播放的真实进度落库（播放中的周期落库见 tick）。
	app.OnQuit(func(context.Context) { st.saveStreamPosition() })

	// V4 兜底路径：NSGo purego 枚举（打包版实际用的就是这条）。
	devs := audio.Devices(app)
	summary := fmt.Sprintf("输出设备 %d 个", len(devs))
	if len(devs) > 0 {
		summary += "，首个: " + devs[0].Name
	}
	st.devices.Set(summary)
	fmt.Printf("[V4][NSGo] %s\n", summary)
	st.devList.Set(devs)
	// R07 ②：设备变化监听（拔出当前设备自动回退默认并续播）。
	audio.OnChange(app, func(list []audio.Device) {
		st.devList.Set(list)
		if st.setSvc == nil || st.ps == nil {
			return
		}
		cur := st.setSvc.String("device", "")
		if cur == "" {
			return
		}
		for _, d := range list {
			if d.ID == cur {
				return
			}
		}
		st.saveSetting("device", "")
		if t, ok := st.ps.Current(); ok && st.stream != nil && st.streamTrackID == t.ID {
			st.startStreamAt(t, seekPos(st))
		}
		st.dbInfo.Set("输出设备已拔出，已回退系统默认设备")
	})

	// R22 更新服务与响应式信号（窗口壳由 ui.Build 创建）。
	st.upd = update.New(updateRepo)
	st.updPhase = core.NewSignal(app, "idle")
	st.updRel = core.NewSignal[*update.Release](app, nil)
	st.updAsset = core.NewSignal[*update.Asset](app, nil)
	st.updProg = core.NewSignal(app, 0)
	st.updBytes = core.NewSignal(app, "")
	st.updErr = core.NewSignal(app, "")

	sh := ui.Build(app, st)
	st.main, st.mini, st.lyric, st.list, st.settings, st.updWin = sh.Main, sh.Mini, sh.Lyric, sh.List, sh.Settings, sh.UpdWin

	// 启动即按磁吸组合校准三窗几何（app.go 初始帧为近似值）。
	st.applyDock()
	// 原生拖窗 + 静止检测的磁吸观察（03 #10：区域窗拖近主窗松手并入）。
	st.startDockWatch()

	// V3/R24：菜单栏托盘。左键弹 mini 面板，右键出菜单；显示形态按 设置·通用 三选。
	st.applyTrayMode()
	// R23：启动读系统登录项状态回写设置（开关与系统双向同步，G2）。
	desktop.LaunchAtLogin(app, func(on bool) {
		if st.setSvc == nil {
			return
		}
		if st.setSvc.Bool("launchAtLogin", false) != on {
			_ = st.setSvc.Set("launchAtLogin", on)
			st.bumpSetRev()
		}
	})

	// 全局快捷键（R16 前置）：ctrl+alt+space 切 mini 面板。
	st.hotkv = desktop.RegisterHotKey(app, miniKey, func() { st.mini.Toggle() })
	app.Effect(func() {
		switch st.hotkv.State() {
		case core.HotKeyRegistered:
			fmt.Println("[V3] 全局快捷键", miniKey, "已注册")
		case core.HotKeyTaken:
			fmt.Println("[V3] 全局快捷键", miniKey, "被其它应用占用")
		case core.HotKeyUnsupported:
			fmt.Println("[V3] 全局快捷键", miniKey, "本平台/会话不可用")
		}
	})

	// 程序坞图标点击（关到托盘后再点）唤回主窗。
	desktop.OnReopen(app, func() { st.showRegions() })

	// R18「打开方式」：路径入横幅（与拖拽同视觉）+ 走 intakeFiles 入库入队并起播。
	desktop.OnOpenFiles(app, func(paths []string) {
		fmt.Printf("[R18] OnOpenFiles 收到 %d 个路径: %v\n", len(paths), paths)
		appendDropped(app, st, paths)
		app.Post(func() {
			st.intakeFiles(paths)
			st.syncFromPlayer()
		})
	})

	// V5：媒体键/系统播控命令 → 打日志 + 同步状态。
	app.OnMediaCommand(func(cmd core.MediaCommand) {
		label := mediaCommandLabel(cmd)
		fmt.Printf("[V5] 系统媒体命令: %s\n", label)
		st.lastCmd.Set(label)
		switch cmd.Kind {
		case core.MediaPlay:
			setPlaying(st, true)
		case core.MediaPause:
			setPlaying(st, false)
		case core.MediaTogglePlayPause:
			setPlaying(st, !st.playing.Get())
		case core.MediaStop:
			setPlaying(st, false)
			st.elapsed.Set(0)
			app.ClearNowPlaying()
			st.npLast = npKey{} // 清空后下次发布必须重走全流程
		case core.MediaNext:
			nextTrack(st)
		case core.MediaPrevious:
			prevTrack(st)
		case core.MediaSeek:
			st.elapsed.Set(max(0, min(cmd.Position, st.total.Get())))
			st.npSeek++
			publishNowPlaying(app, st)
		case core.MediaSkipForward:
			st.elapsed.Set(min(st.total.Get(), st.elapsed.Get()+15*time.Second))
			st.npSeek++
			publishNowPlaying(app, st)
		case core.MediaSkipBackward:
			st.elapsed.Set(max(0, st.elapsed.Get()-15*time.Second))
			st.npSeek++
			publishNowPlaying(app, st)
		}
	})

	// 假时钟：4Hz 推频谱动画（仅播放时），播放时推进假进度并发布 Now Playing（≤250ms 刷新口径）。
	var tick func()
	tick = func() {
		if app.Disposed() {
			return
		}
		if st.ps != nil {
			if st.ps.Playing() {
				st.frame.Update(func(n int) int { return n + 1 })
				if st.stream != nil {
					if st.stream.Ended() {
						_ = st.ps.Next()
						if t, ok := st.ps.Current(); ok {
							st.startStream(t)
						}
					} else {
						st.elapsed.Set(st.stream.Position())
						// R14/R19：流模式内核进度不推进，周期（约 1s）把真实流进度回写落库。
						if st.posSavedAt.IsZero() || time.Since(st.posSavedAt) >= time.Second {
							st.saveStreamPosition()
						}
						st.ensureGaplessNext()
					}
				} else {
					_ = st.ps.Tick(250 * time.Millisecond)
				}
				st.syncFromPlayer()
				publishNowPlaying(app, st)
			}
		} else if st.playing.GetUntracked() {
			st.frame.Update(func(n int) int { return n + 1 })
			total := st.total.GetUntracked()
			if total <= 0 {
				total = fakeTotal
			}
			next := st.elapsed.GetUntracked() + 250*time.Millisecond
			if next >= total {
				next = 0
			}
			st.elapsed.Set(next)
			publishNowPlaying(app, st)
		}
		app.AfterFunc(250*time.Millisecond, tick)
	}
	app.AfterFunc(250*time.Millisecond, tick)

	// R16 应用内快捷键：默认表+自定义组合全量绑定（hotkey 服务查表分发，改绑即换映射）。
	hotkey.BindAll(app, st.keys, func(id string) { runHotkey(app, st, id) })

	// V5：启动即发布一条假曲目，让控制中心立刻能看到（验证发布通路）。
	publishNowPlaying(app, st)
}

// runHotkey R16 动作分发（h1–h14 → 现有函数；别名经 AllCombos 归入所属动作）。
func runHotkey(app *core.Scope, st *state, id string) {
	switch id {
	case "h1":
		setPlaying(st, !st.playing.GetUntracked())
	case "h2":
		prevTrack(st)
	case "h3":
		nextTrack(st)
	case "h4":
		setVolumeBy(st, 5)
	case "h5":
		setVolumeBy(st, -5)
	case "h6":
		seekBy(st, 5*time.Second)
	case "h7":
		seekBy(st, -5*time.Second)
	case "h8":
		toggleMute(st)
	case "h9":
		setMode(st, (st.mode.GetUntracked()+1)%len(fakeModes))
	case "h10":
		toggleLyric(app, st)
	case "h11":
		cycleSpectrum(app, st)
	case "h12":
		st.setListOpen(!st.listOpen.GetUntracked())
	case "h13":
		st.searchRef.Focus() // 搜索框为 core.Input，Ref.Focus 可停靠
	case "h14":
		st.showRegions()
	}
}

// rebindHotkey 改绑后为新组合补绑定（旧组合的绑定查映射自动失效，无 stale 触发）。
func (st *state) rebindHotkey(combo string) {
	if st.scope != nil && st.keys != nil {
		hotkey.BindCombo(st.scope, st.keys, combo, func(id string) { runHotkey(st.scope, st, id) })
	}
}

// cycleSpectrum F1 三态：on → play → off → on（与设置·外观同信号，落库持久）。
func cycleSpectrum(app *core.Scope, st *state) {
	next := map[string]string{"on": "play", "play": "off", "off": "on"}[st.spectrumMode.GetUntracked()]
	if next == "" {
		next = "on"
	}
	st.spectrumMode.Set(next)
	if st.setSvc != nil {
		st.saveSetting("spectrum", next)
	}
	_ = app
}

// visibleFrame 取当前显示器可用区域；无显示信息时退回 1440×900 虚拟桌面。
func visibleFrame(cx *core.Scope) core.Bounds {
	vf := cx.Env().Display().VisibleFrame
	if vf.Size.Width <= 0 || vf.Size.Height <= 0 {
		return core.Bounds{Origin: core.Point{X: 0, Y: 0}, Size: core.Size{Width: 1440, Height: 900}}
	}
	return vf
}

// Run 是应用装配入口：初始化状态、构建界面壳并接入系统服务。
func Run(app *core.Scope) { App(app, &state{}) }

// CloseDB 关闭持久层句柄（main 退出前调用）。
func CloseDB() {
	if db != nil {
		_ = db.Close()
		db = nil
	}
}
