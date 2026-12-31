package appcore

import (
	"fmt"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"runtime"
	"time"
)

// npKey Now Playing 发布签名。NSGo 对任何一次 SetNowPlaying 都按新发布处理；（重注册 9 个媒体控制目标 + XPC 重写信息中心 + 释放并重解码封面）；假时钟 4Hz 无条件重发会周期性占用主线程——音量拖动卡顿的主因。系统会在两次发布之间自行推进进度显示（NSGo 文档口径），故仅签名变化才重发。
type npKey struct {
	title, artist, album string
	track                int64 // 当前曲目 id（同名不同曲也区分）
	total                time.Duration
	rate                 float32
	cover                int   // 封面字节长度（随切曲变化）
	seek                 int64 // seek/跳过类不连续跳转，强制重发
}

// publishNowPlaying 发布当前曲目元数据（R15 首日路径）。签名未变则跳过。
func publishNowPlaying(app *core.Scope, st *state) {
	if app == nil || !app.Env().CanShowNowPlaying() {
		return
	}
	rate := float32(0)
	if st.playing.GetUntracked() {
		rate = 1
	}
	total := st.total.GetUntracked()
	if total <= 0 {
		total = fakeTotal
	}
	k := npKey{title: st.title.GetUntracked(), artist: st.artist.GetUntracked(), album: st.album.GetUntracked(), total: total, rate: rate, cover: len(st.coverData), seek: st.npSeek}
	if st.ps != nil {
		k.track = st.ps.CurrentID()
	}
	if k == st.npLast {
		return // 进度由系统外推，无需重发（防 4Hz 重注册+封面重解码）
	}
	st.npLast = k
	np := core.NowPlaying{
		Title:    st.title.GetUntracked(),
		Artist:   st.artist.GetUntracked(),
		Album:    st.album.GetUntracked(),
		Duration: total,
		Position: st.elapsed.GetUntracked(),
		Rate:     rate,
		Commands: []core.MediaCommandKind{
			core.MediaPlay, core.MediaPause, core.MediaTogglePlayPause, core.MediaStop,
			core.MediaNext, core.MediaPrevious, core.MediaSeek, core.MediaSkipForward, core.MediaSkipBackward,
		},
	}
	if len(st.coverData) > 0 {
		np.Artwork = &core.ImageSource{Data: st.coverData}
	}
	app.SetNowPlaying(np)
}

// mediaCommandLabel 给系统命令一个可读名。
func mediaCommandLabel(cmd core.MediaCommand) string {
	switch cmd.Kind {
	case core.MediaPlay:
		return "Play"
	case core.MediaPause:
		return "Pause"
	case core.MediaTogglePlayPause:
		return "Toggle Play/Pause"
	case core.MediaStop:
		return "Stop"
	case core.MediaNext:
		return "Next"
	case core.MediaPrevious:
		return "Previous"
	case core.MediaSeek:
		return "Seek → " + clockText(cmd.Position)
	case core.MediaSkipForward:
		return "Skip +15s"
	case core.MediaSkipBackward:
		return "Skip -15s"
	default:
		return fmt.Sprintf("Command(%d)", cmd.Kind)
	}
}

// notify 窗内轻提示（复用 dropBanner 位置；4s 自动隐）。
func (st *state) notify(text string) {
	st.msgSeq++
	if st.msg != nil {
		st.msg.Set(text)
	}
	if st.scope == nil || st.msg == nil {
		return
	}
	seq := st.msgSeq
	st.scope.AfterFunc(4*time.Second, func() {
		if st.msgSeq == seq && st.msg.GetUntracked() == text {
			st.msg.Set("")
		}
	})
}

// showMainMenu 在 at 处弹出主菜单（19:45 原型：齿轮触发，并入原 btnMenuMain 职责）。能接的动作已接（歌词/设置/mini/清空）；视图切换、扫描、收起面板、睡眠定时随 4-B/4-C 落地。
func showMainMenu(cx *core.Scope, st *state, at core.Point) {
	lyricOpen := st.lyricOpen.GetUntracked()
	empty := st.ps == nil || st.ps.Len() == 0
	items := []core.MenuItem{
		{Label: "切到音乐库", OnSelect: func() { st.libView.Set("library"); st.refreshQueue() }},
		{Label: "歌词秀面板", Checkable: true, Checked: lyricOpen, OnSelect: func() { toggleLyric(cx, st) }},
		{Label: "设置…", OnSelect: func() { showSettings(st) }},
		{Separator: true},
		{Label: "添加文件夹…", OnSelect: func() {
			if st.ls == nil {
				return
			}
			cx.PickDirectories(core.PickDirectoriesOptions{Multiple: true, Title: "选择音乐文件夹"}, func(dirs []core.Directory, err error) {
				if err != nil {
					return
				}
				paths := make([]string, 0, len(dirs))
				for _, d := range dirs {
					if d.Path != "" {
						paths = append(paths, d.Path)
					}
				}
				st.addFolderPaths(paths)
			})
		}},
		{Label: "重新扫描", OnSelect: func() { st.rescanAllAsync() }},
		{Label: "睡眠定时", Items: []core.MenuItem{ // R20 待 4-C
			{Label: "15 分钟"}, {Label: "30 分钟"}, {Label: "45 分钟"},
			{Label: "60 分钟"}, {Label: "90 分钟"}, {Separator: true}, {Label: "关闭"},
		}},
		{Separator: true},
		{Label: "收起/展开列表面板（F2）", OnSelect: func() { st.setListOpen(!st.listOpen.GetUntracked()) }},
		{Label: "打开 mini 面板", OnSelect: func() {
			if st.mini != nil {
				st.mini.Show()
				st.mini.Focus()
			}
		}},
		{Separator: true},
		{Label: "清空队列", Disabled: empty, OnSelect: func() {
			if st.ps != nil {
				_ = st.ps.Clear()
				st.syncFromPlayer()
				publishNowPlaying(cx, st)
			}
		}},
	}
	cx.PopupMenu(items, at, nil)
}

// trayKind 纯函数：设置形态 + 是否有当前曲目 + 是否 macOS → 实际渲染形态。
func trayKind(mode string, hasTrack, darwin bool) string {
	switch mode {
	case "song":
		if !hasTrack {
			return "app" // G6：未播放回退应用图标
		}
		if !darwin {
			return "music" // G9：Win/Linux 降级音符图标
		}
		return "song"
	case "music":
		return "music"
	}
	return "app"
}

// trayKindNow 结合当前设置/曲目/平台解析渲染形态。
func (st *state) trayKindNow() string {
	return trayKind(st.cfgString("trayDisplay", "app"), st.trayText.GetUntracked() != "", runtime.GOOS == "darwin")
}

// applyTrayMode 按设置重建托盘（R24 即时生效；左键 mini 面板、右键菜单不变）。
func (st *state) applyTrayMode() {
	kind := st.trayKindNow()
	if st.tray != nil && st.trayMode.GetUntracked() == kind {
		return
	}
	st.stopTrayLoop()
	if st.tray != nil {
		st.tray.Remove()
		st.tray = nil
	}
	st.trayMode.Set(kind)
	width := core.Points(30)
	switch kind {
	case "song":
		width = trayTextWin + trayTextPad
	case "music":
		width = core.Points(26)
	}
	st.tray = desktop.NewTray(st.scope, desktop.TrayOptions{
		Tooltip: st.trayTooltip(),
		Width:   width,
		View: func(cx *core.Scope) core.Node {
			if st.trayView != nil {
				return st.trayView(cx, st, kind)
			}
			return defaultTrayView(cx)
		},
		Panel: st.mini,
		Menu:  func() []desktop.MenuItem { return trayMenu(st) },
	})
	st.syncTrayLoop()
}

func (st *state) trayTooltip() string {
	if txt := st.trayText.GetUntracked(); txt != "" {
		return "SwallowMusic · " + txt
	}
	return "SwallowMusic"
}

// updateTrayText 同步「歌名 - 艺人名」文本与 Tooltip；起播/停止切换文本↔图标回退。
func (st *state) updateTrayText() {
	txt := ""
	if st.ps != nil {
		if t, ok := st.ps.Current(); ok {
			txt = t.Title
			if t.Artist != "" {
				txt += " - " + t.Artist
			}
		}
	} else if ti := st.title.GetUntracked(); ti != "" { // 假数据路径（无内核）
		txt = ti
		if a := st.artist.GetUntracked(); a != "" {
			txt += " - " + a
		}
	}
	if txt != st.trayText.GetUntracked() {
		st.trayText.Set(txt)
		if st.tray != nil {
			st.tray.SetTooltip(st.trayTooltip())
		}
	}
	if st.tray != nil && st.trayMode.GetUntracked() != st.trayKindNow() {
		st.applyTrayMode() // 未播放↔播放：文本窗与应用图标互回退（G6）
		return
	}
	st.syncTrayLoop()
}

// trayTextWidth 量当前文本宽（平台文本引擎，字号 11 与视图一致）。
func (st *state) trayTextWidth() float64 {
	if st.scope == nil {
		return 0
	}
	return float64(st.scope.MeasureText(st.trayText.GetUntracked(), core.Font{Size: 11}).Width)
}

// syncTrayLoop 仅 song 形态 + 播放中 + 文本超出 120px 时循环滚动（G5：不超出静止、暂停静止）。
func (st *state) syncTrayLoop() {
	if st.trayMode.GetUntracked() == "song" && st.playing.GetUntracked() && st.trayTextWidth() > float64(trayTextWin) {
		st.startTrayLoop()
		return
	}
	st.stopTrayLoop()
}

func (st *state) startTrayLoop() {
	if st.trayLoopStop != nil || st.scope == nil {
		return
	}
	var stop func() bool
	var step func()
	step = func() {
		loop := st.trayTextWidth() + trayTextGap
		off := st.trayScroll.GetUntracked() + trayScrollSpeed*0.06
		for loop > 0 && off >= loop {
			off -= loop
		}
		st.trayScroll.Set(off)
		stop = st.scope.AfterFunc(60*time.Millisecond, step)
	}
	stop = st.scope.AfterFunc(60*time.Millisecond, step)
	st.trayLoopStop = func() {
		if stop != nil {
			stop()
		}
		st.trayLoopStop = nil
	}
}

func (st *state) stopTrayLoop() {
	if st.trayLoopStop != nil {
		st.trayLoopStop()
	}
	st.trayScroll.Set(0)
}

// applyLaunchAtLogin R23：注册/注销系统登录项（NSGo 原生：macOS SMAppService / Windows Run 键 / Linux XDG autostart）。
func (st *state) applyLaunchAtLogin() {
	if st.scope == nil {
		return
	}
	desktop.SetLaunchAtLogin(st.scope, st.cfgBool("launchAtLogin", false))
}

// trayMenu 托盘/菜单栏右键菜单：播放/暂停（合并为同一开关项）、上一首、下一首；睡眠定时、显示主界面、设置、检查更新、退出。
func trayMenu(st *state) []desktop.MenuItem {
	playing := st.playing.GetUntracked()
	toggleLabel := "播放"
	if playing {
		toggleLabel = "暂停"
	}
	return []desktop.MenuItem{
		{Label: toggleLabel, OnSelect: func() { setPlaying(st, !st.playing.GetUntracked()) }},
		{Label: "上一首", OnSelect: func() { prevTrack(st) }},
		{Label: "下一首", OnSelect: func() { nextTrack(st) }},
		{Separator: true},
		{Label: "睡眠定时", Items: sleepMenu(st)},
		{Separator: true},
		{Label: "显示主界面", OnSelect: func() { st.showRegions() }},
		{Label: "设置…", OnSelect: func() { showSettings(st) }},
		{Label: "检查更新", OnSelect: func() { st.checkUpdates() }},
		{Separator: true},
		{Label: "退出", Role: desktop.MenuQuit},
	}
}

// defaultTrayView 是托盘视图未注入时的兜底（正常路径由 ui.Build 注入）。
func defaultTrayView(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{
			Width: core.Pt(26), Height: core.Pt(22),
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{
			core.Icon{SVG: lucide.Music(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: core.RGB(0x4D4D4D)}},
		},
	}
}
