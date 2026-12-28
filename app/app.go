// Command SwallowMusic —— 首日能力验证样张（06 文档第六节 V1–V5）。
//
// 这份 main 只验证 NSGo 能否画出/接到我们要的能力，不做 R01–R20 业务：
//
//	V1 无边框主窗 420×660 深色占位播放区（标题/假进度条/频谱动画条，#16161a + #2dd4bf）
//	V2 系统文件拖入：core.View.OnFileDrop 拿 file: URL 列表，渲染到界面
//	V3 菜单栏托盘 desktop.NewTray：左键 mini 面板（320×204 Panel），右键菜单 播放/暂停/退出
//	V4 启动打印输出设备数量与首个设备名（RSS 需人工运行后量）
//	V5 Now Playing：cx.SetNowPlaying 发假曲目 + cx.OnMediaCommand 媒体键回调打日志
//	另加全局快捷键 ctrl+alt+space 切 mini 面板（R16 前置验证）
//
// 运行：cd app && GOPROXY=https://goproxy.cn,direct ~/go/bin/nsgo dev
package main

import (
	"fmt"
	"log"
	"math"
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

// 深色基调（原型口径）：背景 #16161a、表面 #1f1f26、强调青绿 #2dd4bf；圆角 6/8/999。
const (
	colorBG      = 0x16161a
	colorSurface = 0x1f1f26
	colorAccent  = 0x2dd4bf
	colorText    = 0xe8e8ec
	colorMuted   = 0x8b8b96
)

const (
	miniKey   = "ctrl+alt+space"  // 切换 mini 面板的全局快捷键（R16 默认表 showMiniPanel）
	fakeTotal = 222 * time.Second // 假曲目时长：Midnight Express 3:42
	barCount  = 12                // 频谱占位条数
)

// db 是持久层句柄；main 退出前关闭。
var db *storage.DB

// state 是样张共享状态：主窗 / mini 面板 / 托盘菜单读同一组 signal，
// 这本身就是 V3「弹层与主界面状态同步」的验证点。
type state struct {
	playing *core.Signal[bool]
	title   *core.Signal[string]
	artist  *core.Signal[string]
	album   *core.Signal[string]
	frame   *core.Signal[int] // 频谱动画节拍
	elapsed *core.Signal[time.Duration]
	dropped *core.Signal[[]string] // V2：拖入的音频路径
	lastCmd *core.Signal[string]   // V5：最近一次系统媒体命令
	devices *core.Signal[string]   // V4：NSGo 枚举的设备摘要
	dbInfo  *core.Signal[string]   // R14 骨架：建库结果

	main  *desktop.Window
	mini  *desktop.Window
	hotkv *desktop.HotKey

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

// App 是应用壳：托盘常驻 + 无边框主窗 + mini 面板 + 全局快捷键 + Now Playing + 打开方式。
func App(app *core.Scope, st *state) {
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit) // 关主窗后仍常驻菜单栏（R11）

	st.playing = core.NewSignal(app, false)
	st.title = core.NewSignal(app, "首日验证样张")
	st.artist = core.NewSignal(app, "SwallowMusic")
	st.album = core.NewSignal(app, "骨架占位")
	st.frame = core.NewSignal(app, 0)
	st.elapsed = core.NewSignal(app, time.Duration(0))
	st.dropped = core.NewSignalFunc(app, []string(nil), slices.Equal[[]string])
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

	// V1+V2：无边框主窗，整窗接系统文件拖入。
	st.main = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "SwallowMusic", Width: 420, Height: 660,
		TitleBar:       desktop.TitleBarHidden,
		TitleBarHeight: 44,
		Constraints:    desktop.WindowConstraints{NoResize: true},
	}, func(cx *core.Scope) core.Node { return mainView(cx, st) })
	if st.main != nil {
		// 关闭行为口径（R11）：点关闭只隐藏，进程留在菜单栏。
		st.main.OnClosing(app, func(c *desktop.WindowClosing) { c.Cancel(); st.main.Hide() })
	}

	// V3：mini 面板（Panel，约 320×204），失焦隐藏。
	st.mini = desktop.OpenPanel(app, desktop.PanelOptions{Width: 320, Height: 204, HideOnBlur: true},
		func(cx *core.Scope) core.Node { return miniView(cx, st) })

	// V3：菜单栏托盘。左键弹 mini 面板，右键出菜单。
	desktop.NewTray(app, desktop.TrayOptions{
		Tooltip: "SwallowMusic",
		Width:   30,
		View:    func(cx *core.Scope) core.Node { return trayIcon(cx, st) },
		Panel:   st.mini,
		Menu: func() []desktop.MenuItem {
			playing := st.playing.GetUntracked()
			return []desktop.MenuItem{
				{Label: "播放", Disabled: playing, OnSelect: func() { setPlaying(app, st, true) }},
				{Label: "暂停", Disabled: !playing, OnSelect: func() { setPlaying(app, st, false) }},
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
			setPlaying(app, st, true)
		case core.MediaPause:
			setPlaying(app, st, false)
		case core.MediaTogglePlayPause:
			setPlaying(app, st, !st.playing.Get())
		case core.MediaStop:
			setPlaying(app, st, false)
			st.elapsed.Set(0)
			app.ClearNowPlaying()
		case core.MediaNext, core.MediaPrevious:
			st.elapsed.Set(0)
			publishNowPlaying(app, st)
		case core.MediaSeek:
			st.elapsed.Set(max(0, min(cmd.Position, fakeTotal)))
			publishNowPlaying(app, st)
		case core.MediaSkipForward:
			st.elapsed.Set(min(fakeTotal, st.elapsed.Get()+15*time.Second))
			publishNowPlaying(app, st)
		case core.MediaSkipBackward:
			st.elapsed.Set(max(0, st.elapsed.Get()-15*time.Second))
			publishNowPlaying(app, st)
		}
	})

	// 假时钟：4Hz 推频谱动画，播放时推进假进度并发布 Now Playing（≤250ms 刷新口径）。
	var tick func()
	tick = func() {
		if app.Disposed() {
			return
		}
		st.frame.Update(func(n int) int { return n + 1 })
		if st.playing.GetUntracked() {
			next := st.elapsed.GetUntracked() + 250*time.Millisecond
			if next >= fakeTotal {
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

// setPlaying 切播放态并刷新系统播控。
func setPlaying(app *core.Scope, st *state, on bool) {
	st.playing.Set(on)
	publishNowPlaying(app, st)
}

// publishNowPlaying 发布假曲目元数据（R15 首日路径）。
func publishNowPlaying(app *core.Scope, st *state) {
	if !app.Env().CanShowNowPlaying() {
		return
	}
	rate := float32(0)
	if st.playing.GetUntracked() {
		rate = 1
	}
	app.SetNowPlaying(core.NowPlaying{
		Title:    "首日验证样张",
		Artist:   "SwallowMusic",
		Album:    "骨架占位",
		Duration: fakeTotal,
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

// barHeight 是第 i 根频谱占位条在节拍 f 下的高度（pt）。
func barHeight(f, i int) core.Points {
	v := 10 + 20*math.Abs(math.Sin(float64(f+i)*0.7)) + 8*math.Abs(math.Cos(float64(f*2+i)*1.3))
	return core.Points(math.Round(v))
}
