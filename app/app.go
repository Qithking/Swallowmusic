// Command SwallowMusic —— P3-2R 静态骨架（rev.6.5 原型 + 假数据）。
//
// 这份 main 用 NSGo 复刻定稿原型的浅色界面（主窗 / 歌词秀副窗 / 设置小窗 / mini 面板），
// 并保留首日 V1–V5 能力验证钩子：
//
//	V1 无边框主窗 420×660（自绘 34px 标题栏 + 播放区 + 播放队列）
//	V2 系统文件拖入：core.View.OnFileDrop 拿 file: URL 列表，渲染到 drop-list 并在窗内提示
//	V3 菜单栏托盘 desktop.NewTray：左键 mini 面板（320×204 Panel），右键菜单 播放/暂停/显示主界面/退出
//	V4 启动打印输出设备数量与首个设备名（RSS 需人工运行后量）
//	V5 Now Playing：SetNowPlaying 发假曲目 + OnMediaCommand 媒体键回调打日志
//	另加全局快捷键 ctrl+alt+space 切 mini 面板（R16 前置验证）
//
// 运行：cd app && GOPROXY=https://goproxy.cn,direct ~/go/bin/nsgo dev
package main

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"swallowmusic/internal/audio"
	"swallowmusic/internal/storage"
)

// 窗口与面板尺寸（原型 rev.6.5 口径）。
const (
	miniKey = "ctrl+alt+space" // 切换 mini 面板的全局快捷键（R16 默认表 showMiniPanel）
	mainW   = 420
	mainH   = 660
	lyricW  = 300
	lyricH  = 520
	setW    = 560
	setH    = 430
	miniW   = 320
	miniH   = 204

	fakeTotal = 251 * time.Second // 初始曲目「夜航」时长 4:11
)

// db 是持久层句柄；main 退出前关闭。
var db *storage.DB

// state 是骨架共享状态：主窗 / 歌词窗 / 设置窗 / mini 面板读同一组 signal，
// 这本身就是 V3「弹层与主界面状态同步」的验证点。
type state struct {
	scope   *core.Scope
	playing *core.Signal[bool]
	title   *core.Signal[string]
	artist  *core.Signal[string]
	album   *core.Signal[string]
	year    *core.Signal[int]
	total   *core.Signal[time.Duration]
	frame   *core.Signal[int] // 频谱动画节拍（暂停即冻结）
	elapsed *core.Signal[time.Duration]
	fav     *core.Signal[bool]
	mode    *core.Signal[int] // fakeModes 索引
	muted   *core.Signal[bool]
	query   *core.Signal[string]

	lyricOpen *core.Signal[bool]

	dropped  *core.Signal[[]string] // V2：拖入的音频路径
	dropOver *core.Signal[bool]     // V2：拖入悬停态（遮罩显隐）
	lastCmd  *core.Signal[string]   // V5：最近一次系统媒体命令
	devices  *core.Signal[string]   // V4：NSGo 枚举的设备摘要
	dbInfo   *core.Signal[string]   // R14 骨架：建库结果

	main     *desktop.Window
	mini     *desktop.Window
	lyric    *desktop.Window
	settings *desktop.Window
	hotkv    *desktop.HotKey

	dataDir string // 建库目录；空则取 storage.AppDataDir()（测试注入临时目录）
}

func main() {
	// V4（malgo 路径）：注意 nsgo 对 macOS/Windows/Linux 构建一律 CGO_ENABLED=0，
	// 打包版里这里会明确报「不可用」，由 NSGo 自带 purego 枚举兜底（App 里打印）。
	names, err := audio.EnumerateDevices()
	if err != nil {
		fmt.Printf("[V4] malgo 输出设备枚举: %v\n", err)
	} else {
		first := "（无）"
		if len(names) > 0 {
			first = names[0]
		}
		fmt.Printf("[V4] malgo 输出设备 %d 个，首个: %q\n", len(names), first)
	}

	st := &state{}
	nsgo.Run(func(app *core.Scope) { App(app, st) })

	if db != nil {
		if err := db.Close(); err != nil {
			log.Printf("storage: 关闭数据库: %v", err)
		}
	}
}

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
	st.mode = core.NewSignal(app, 0)
	st.muted = core.NewSignal(app, false)
	st.query = core.NewSignal(app, "")
	st.lyricOpen = core.NewSignal(app, true)
	st.dropped = core.NewSignalFunc(app, []string(nil), slices.Equal[[]string])
	st.dropOver = core.NewSignal(app, false)
	st.lastCmd = core.NewSignal(app, "无")
	st.devices = core.NewSignal(app, "枚举中…")
	st.dbInfo = core.NewSignal(app, "初始化中…")

	// R14 骨架：打开平台数据目录下的 swallowmusic.db 并建十张表。
	go func() {
		info := openStorage(st.dataDir)
		app.Post(func() { st.dbInfo.Set(info) })
	}()

	// V4 兜底路径：NSGo purego 枚举（打包版实际用的就是这条）。
	devs := audio.Devices(app)
	summary := fmt.Sprintf("输出设备 %d 个", len(devs))
	if len(devs) > 0 {
		summary += "，首个: " + devs[0].Name
	}
	st.devices.Set(summary)
	fmt.Printf("[V4][NSGo] %s\n", summary)

	// 窗口布局：主窗 + 歌词窗（+10 间隙，顶对齐）居中为一组；设置小窗贴主窗右侧 18；
	// mini 面板默认贴右上（macOS 菜单栏下方）。
	vf := visibleFrame(app)
	vw, vh := float64(vf.Size.Width), float64(vf.Size.Height)
	ox, oy := float64(vf.Origin.X), float64(vf.Origin.Y)
	const (
		groupGap = 10.0
		edgeGap  = 12.0
	)
	groupW := mainW + groupGap + lyricW
	mainX := ox + (vw-groupW)/2
	if mainX < ox+edgeGap {
		mainX = ox + edgeGap
	}
	mainY := oy + (vh-mainH)/2
	if mainY < oy+edgeGap {
		mainY = oy + edgeGap
	}
	lyricX := mainX + mainW + groupGap
	setX := mainX + mainW + 18
	if setX+setW > ox+vw-8 {
		setX = ox + vw - setW - 8
	}
	if setX < ox+8 {
		setX = ox + 8
	}
	miniX := ox + vw - miniW - 16
	if miniX < ox+8 {
		miniX = ox + 8
	}
	frame := func(x, y float64, w, h core.Points) desktop.WindowFrame {
		return desktop.WindowFrame{X: core.Points(x), Y: core.Points(y), Move: true, Width: w, Height: h}
	}

	// V1+V2：无边框主窗 420×660，整窗接系统文件拖入。
	st.main = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "SwallowMusic", Width: mainW, Height: mainH,
		Frame:       frame(mainX, mainY, mainW, mainH),
		Key:         "main",
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: 34,
		Constraints: desktop.WindowConstraints{NoResize: true},
	}, func(cx *core.Scope) core.Node { return mainView(cx, st) })
	if st.main != nil {
		// 关闭行为口径（R11）：点关闭只隐藏，进程留在菜单栏。
		st.main.OnClosing(app, func(c *desktop.WindowClosing) { c.Cancel(); st.main.Hide() })
	}

	// 歌词秀副窗（独立小窗 300×520，标题栏关闭钮只隐藏）。
	st.lyric = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "歌词秀", Width: lyricW, Height: lyricH,
		Frame:       frame(lyricX, mainY, lyricW, lyricH),
		Key:         "lyric",
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: 34,
		Constraints: desktop.WindowConstraints{NoResize: true},
	}, func(cx *core.Scope) core.Node { return lyricView(cx, st) })
	if st.lyric != nil {
		st.lyric.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			st.lyric.Hide()
			st.lyricOpen.Set(false)
		})
	}

	// 设置小窗（R13；独立 560×430，初始隐藏，由标题栏齿轮打开）。
	st.settings = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "设置", Width: setW, Height: setH,
		Frame:       frame(setX, mainY, setW, setH),
		Key:         "settings",
		Hidden:      true,
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: 34,
		Constraints: desktop.WindowConstraints{NoResize: true},
	}, func(cx *core.Scope) core.Node { return settingsView(st) })
	if st.settings != nil {
		st.settings.OnClosing(app, func(c *desktop.WindowClosing) { c.Cancel(); st.settings.Hide() })
	}

	// V3：mini 面板（Panel 320×204），失焦隐藏。
	st.mini = desktop.OpenPanel(app, desktop.PanelOptions{
		Width: miniW, Height: miniH, HideOnBlur: true, Transparent: true,
		Frame: frame(miniX, oy+8, miniW, miniH),
	}, func(cx *core.Scope) core.Node { return miniView(cx, st) })

	// V3：菜单栏托盘。左键弹 mini 面板，右键出菜单。
	desktop.NewTray(app, desktop.TrayOptions{
		Tooltip: "SwallowMusic",
		Width:   30,
		View:    func(cx *core.Scope) core.Node { return trayIcon(cx, st) },
		Panel:   st.mini,
		Menu: func() []desktop.MenuItem {
			playing := st.playing.GetUntracked()
			return []desktop.MenuItem{
				{Label: "播放", Disabled: playing, OnSelect: func() { setPlaying(st, true) }},
				{Label: "暂停", Disabled: !playing, OnSelect: func() { setPlaying(st, false) }},
				{Label: "显示主界面", OnSelect: func() {
					if st.main != nil {
						st.main.Show()
						st.main.Focus()
					}
				}},
				{Separator: true},
				{Label: "退出", Role: desktop.MenuQuit},
			}
		},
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
	desktop.OnReopen(app, func() {
		if st.main != nil {
			st.main.Show()
			st.main.Focus()
		}
	})

	// R18 入口验证：「打开方式」交给的绝对路径（只打印，不入库不播）。
	desktop.OnOpenFiles(app, func(paths []string) {
		fmt.Printf("[R18] OnOpenFiles 收到 %d 个路径: %v\n", len(paths), paths)
		appendDropped(app, st, paths)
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
		case core.MediaNext:
			nextTrack(st)
		case core.MediaPrevious:
			prevTrack(st)
		case core.MediaSeek:
			st.elapsed.Set(max(0, min(cmd.Position, st.total.Get())))
			publishNowPlaying(app, st)
		case core.MediaSkipForward:
			st.elapsed.Set(min(st.total.Get(), st.elapsed.Get()+15*time.Second))
			publishNowPlaying(app, st)
		case core.MediaSkipBackward:
			st.elapsed.Set(max(0, st.elapsed.Get()-15*time.Second))
			publishNowPlaying(app, st)
		}
	})

	// 假时钟：4Hz 推频谱动画（仅播放时），播放时推进假进度并发布 Now Playing（≤250ms 刷新口径）。
	var tick func()
	tick = func() {
		if app.Disposed() {
			return
		}
		if st.playing.GetUntracked() {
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

	// V5：启动即发布一条假曲目，让控制中心立刻能看到（验证发布通路）。
	publishNowPlaying(app, st)
}

// visibleFrame 取当前显示器可用区域；无显示信息时退回 1440×900 虚拟桌面。
func visibleFrame(cx *core.Scope) core.Bounds {
	vf := cx.Env().Display().VisibleFrame
	if vf.Size.Width <= 0 || vf.Size.Height <= 0 {
		return core.Bounds{Origin: core.Point{X: 0, Y: 0}, Size: core.Size{Width: 1440, Height: 900}}
	}
	return vf
}

// setPlaying 切播放态并刷新系统播控。
func setPlaying(st *state, on bool) {
	st.playing.Set(on)
	publishNowPlaying(st.scope, st)
}

// toggleLyric 显示/隐藏歌词秀副窗并同步标题栏按钮态。
func toggleLyric(cx *core.Scope, st *state) {
	open := !st.lyricOpen.GetUntracked()
	st.lyricOpen.Set(open)
	if st.lyric == nil {
		return
	}
	if open {
		st.lyric.Show()
	} else {
		st.lyric.Hide()
	}
}

// showSettings 打开设置小窗并置前。
func showSettings(st *state) {
	if st.settings != nil {
		st.settings.Show()
		st.settings.Focus()
	}
}

// applyTrack 把队列第 i 首（取模）写入当前曲目状态并重置进度。
func applyTrack(st *state, i int) {
	if len(queueTracks) == 0 {
		return
	}
	i = ((i % len(queueTracks)) + len(queueTracks)) % len(queueTracks)
	t := queueTracks[i]
	st.title.Set(t.Title)
	st.artist.Set(t.Artist)
	st.album.Set(t.Album)
	st.year.Set(t.Year)
	st.total.Set(time.Duration(t.Dur) * time.Second)
	st.elapsed.Set(0)
	publishNowPlaying(st.scope, st)
}

// nextTrack / prevTrack 在假队列中切换上一首 / 下一首（静态骨架不重排列表）。
func nextTrack(st *state) { applyTrack(st, currentTrackIndex(st)+1) }
func prevTrack(st *state) { applyTrack(st, currentTrackIndex(st)-1) }

func currentTrackIndex(st *state) int {
	title := st.title.GetUntracked()
	for i, t := range queueTracks {
		if t.Title == title {
			return i
		}
	}
	return 0
}

// publishNowPlaying 发布当前假曲目元数据（R15 首日路径）。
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
	app.SetNowPlaying(core.NowPlaying{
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
	})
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

// appendDropped 把绝对路径并入已拖入列表（去重，保序）。
func appendDropped(app *core.Scope, st *state, paths []string) {
	app.Post(func() {
		cur := st.dropped.Get()
		for _, p := range paths {
			if !slices.Contains(cur, p) {
				cur = append(cur, p)
			}
		}
		st.dropped.Set(cur)
	})
}

// openStorage 打开数据目录下的库并迁移，返回一行状态文本（在引擎 goroutine 里调用）。
// dir 为空时取平台默认数据目录；测试可注入临时目录以免污染用户数据。
func openStorage(dir string) string {
	if dir == "" {
		dir = storage.AppDataDir()
	}
	handle, err := storage.Open(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[R14] 打开 SQLite 失败: %v\n", err)
		return "打开失败: " + err.Error()
	}
	db = handle
	v, err := handle.SchemaVersion()
	if err != nil {
		return "版本读取失败: " + err.Error()
	}
	fmt.Printf("[R14] SQLite 就绪: %s (schema_version=%d)\n", handle.Path(), v)
	return fmt.Sprintf("%s · v%d", filepath.Base(handle.Path()), v)
}

// clockText 把时长写成 m:ss。
func clockText(d time.Duration) string {
	total := int(d.Seconds())
	if total < 0 {
		total = 0
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

// droppedPaths 把 OnFileDrop 的 file: URL 转成绝对路径（V2 的验收物）。
func droppedPaths(uris []string) []string {
	out := make([]string, 0, len(uris))
	for _, u := range uris {
		parsed, err := url.Parse(u)
		if err == nil && parsed.Scheme == "file" {
			p, err := url.PathUnescape(parsed.Path)
			if err == nil && p != "" {
				out = append(out, p)
				continue
			}
		}
		out = append(out, u) // web 的 blob: 等原样显示
	}
	return out
}

func baseName(p string) string { return filepath.Base(p) }

func shortHome(p string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rel, ok := strings.CutPrefix(p, home); ok {
			return "~" + rel
		}
	}
	return p
}
