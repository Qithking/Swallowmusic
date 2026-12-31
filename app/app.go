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
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"swallowmusic/internal/audio"
	"swallowmusic/internal/hotkey"
	"swallowmusic/internal/library"
	"swallowmusic/internal/player"
	"swallowmusic/internal/settings"
	"swallowmusic/internal/sleep"
	"swallowmusic/internal/storage"
	"swallowmusic/internal/theme"
	"swallowmusic/internal/update"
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
	updW    = 430 // R22 更新下载独立弹窗（原型 rev.8）：宽固定，高由内容自适应（FitContent）
	updH    = 340 // 初始帧高度（FitContent 首帧测量前的占位）
	updMaxH = 620 // 自适应高度的上限
	miniW   = 420
	miniH   = 146

	fakeTotal = 251 * time.Second // 初始曲目「夜航」时长 4:11
)

// db 是持久层句柄；main 退出前关闭。
var db *storage.DB

// state 是骨架共享状态：主窗 / 歌词窗 / 设置窗 / mini 面板读同一组 signal；这本身就是 V3「弹层与主界面状态同步」的验证点。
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
	volume  *core.Signal[int]
	query   *core.Signal[string]

	lyricOpen *core.Signal[bool]
	listOpen  *core.Signal[bool] // 列表面板显隐（R05/F2）

	seamListHover  *core.Signal[bool] // 列表合并缝 hover（原型：hover 外框出分离钮）
	seamLyricHover *core.Signal[bool] // 歌词合并缝 hover

	dropped  *core.Signal[[]string] // V2：拖入的音频路径
	dropOver *core.Signal[bool]     // V2：拖入悬停态（遮罩显隐）
	lastCmd  *core.Signal[string]   // V5：最近一次系统媒体命令
	devices  *core.Signal[string]   // V4：NSGo 枚举的设备摘要
	dbInfo   *core.Signal[string]   // R14 骨架：建库结果

	main     *desktop.Window
	mini     *desktop.Window
	lyric    *desktop.Window
	list     *desktop.Window // 列表区域独立窗（磁吸分离态，03 #10）
	settings *desktop.Window
	updWin   *desktop.Window // R22 更新下载独立弹窗

	upd       *update.Service      // R22 检查/下载/安装服务（seam 可注入测试）
	updPhase  *core.Signal[string] // idle/checking/latest/found/error/downloading/ready/installing
	updRel    *core.Signal[*update.Release]
	updAsset  *core.Signal[*update.Asset]
	updProg   *core.Signal[int]    // 下载百分比 0–100
	updBytes  *core.Signal[string] // "12.3 MB / 78.4 MB · 5.2 MB/s"
	updErr    *core.Signal[string] // 检查/下载失败原因
	updFile   string               // 已下载安装包路径（ready 态）
	updCancel context.CancelFunc   // 下载/检查取消句柄
	updGen    int                  // 检查/下载代次：旧协程结果回投时按代次丢弃（防重入串台）
	updSpawns []string             // 测试观测：Spawn 调用记录（假执行器写入）
	hotkv     *desktop.HotKey

	tray         *desktop.Tray         // R24：托盘句柄（按显示形态重建）
	trayMode     *core.Signal[string]  // R24：当前应用形态 app/song/music
	trayText     *core.Signal[string]  // R24：托盘文本「歌名 - 艺人名」（未播放为空）
	trayScroll   *core.Signal[float64] // R24：循环滚动偏移（px）
	trayLoopStop func()                // R24：滚动循环停止句柄（nil=未滚动）

	ps             *player.Service                     // 播放内核（4-A.5 接线）
	keys           *hotkey.Service                     // R16 快捷键映射服务
	hkRecording    *core.Signal[string]                // 录制中的动作 id（空 = 未录制）
	hkMsg          *core.Signal[string]                // 录制结果/冲突提示
	searchRef      core.Ref                            // 快速搜索框（h13 聚焦）
	setRootRef     core.Ref                            // 设置窗根（录制态 OnKeyDown 挂点）
	ls             *library.Service                    // 音乐库扫描
	queue          *core.Signal[[]fakeTrack]           // 队列视图模型（真库曲目渲染）
	lyricLines     *core.Signal[[]library.LRCLine]     // 当前曲目歌词行（R10）
	lyricTrackID   int64                               // 已加载歌词的曲目 id
	stream         streamSink                          // 流式播放（4-D.3；接口化便于 headless 注入假流）
	streamTrackID  int64                               // 当前流对应曲目
	preloadNextID  int64                               // Gapless 预取的下一曲 id（0 = 未预取）
	posSavedAt     time.Time                           // 上次流进度落库时间（节流，R14/R19）
	bitInfo        *core.Signal[string]                // 输出协商文案（R06 ①）
	devList        *core.Signal[[]audio.Device]        // 输出设备列表（R07 ① 响应式）
	coverData      []byte                              // 当前封面字节（R15）
	coverKey       string                              // 当前封面的取色缓存键（R02/R13）
	tokens         theme.ColorTokens                   // 当前曲目取色令牌（R02/R13）
	palette        *core.Signal[theme.ColorTokens]     // 取色令牌响应式：窗口根订阅后整树刷新
	colorCache     *storage.ColorCacheRepo             // R02/R13/R14 取色缓存
	lyricCache     *storage.LyricsCacheRepo            // R10/R14 歌词缓存
	npSeek         int64                               // seek/不连续跳转计数：强制 Now Playing 重发
	npLast         npKey                               // 上次 Now Playing 发布签名（防 4Hz 重发布抖动）
	cover          *core.Signal[[]byte]                // 封面字节响应式（播放窗封面渲染）
	coverTrackID   int64                               // 封面已读的曲目
	pinMain        *core.Signal[bool]                  // 主窗置顶
	pinList        *core.Signal[bool]                  // 列表窗置顶
	pinLyric       *core.Signal[bool]                  // 歌词窗置顶
	lyricRef       core.Ref                            // 歌词滚动引用（跟随当前行）
	libView        *core.Signal[string]                // 列表视图 queue/library/fav（R05）
	dockGroups     *core.Signal[[][]string]            // 四区域磁吸组合（03 #10/#16，ui_state 持久化）
	dockEdges      *core.Signal[map[string]string]     // 区域贴附方位（list/lyric → top/bottom/left/right，ui_state 持久化）
	segSizes       *core.Signal[map[string]core.Point] // 各区域段当前实际尺寸（now/list/lyric），合并保留高度不重置
	mainExpandEdge string                              // applyDock 时主窗沿该边扩展位置补偿（用完清空）
	listExpandEdge string                              // applyDock 时列表窗沿该边扩展位置补偿（用完清空）
	detachPlaces   []dockDetachPlace                   // 点击分离后被拆窗的一次性安全距离落位请求（用完清空）
	frames         map[string]desktop.WindowFrame      // 窗口几何事实源（拖拽/吸附用，headless Frame() 不可靠）
	watching       map[string]bool                     // 窗口拖拽跟踪态（左键按住 held / 按住期间已位移 moving）
	lastSeen       map[string]desktop.WindowFrame      // 观察上一拍几何
	dragKey        string                              // 兼容保留（接管拖拽已废）

	selID        *core.Signal[string]       // 列表选中行 id（工具条动作目标，R05）
	sort         *core.Signal[storage.Sort] // 列头排序（R01 ②，ui_state 持久化）
	msg          *core.Signal[string]       // 窗内轻提示（工具条结果）
	msgSeq       int                        // 提示去重复位计数
	confirmClear *core.Signal[bool]         // 清空队列确认弹窗开关（R05 ③）
	setSvc       *settings.Service          // 设置读写（R13）
	setRev       *core.Signal[int]          // 设置变更版本号（设置窗控件响应式刷新）
	spectrumMode *core.Signal[string]       // 频谱：on/play/off（R13，控绘制）
	zebra        *core.Signal[bool]         // 交替行纹（R13）
	dockEnabled  *core.Signal[bool]         // 支持磁吸开关（外观设置）
	libBusy      *core.Signal[string]       // 音乐库扫描/重建进行中提示（空=空闲）
	setGroup     *core.Signal[string]
	sleep        *sleep.Timer // 睡眠定时（R20）
	folders      *core.Signal[[]storage.Folder]

	dataDir string // 建库目录；空则取 storage.AppDataDir()（测试注入临时目录）
}

func main() {
	// V4（malgo 路径）：注意 nsgo 对 macOS/Windows/Linux 构建一律 CGO_ENABLED=0；打包版里这里会明确报「不可用」，由 NSGo 自带 purego 枚举兜底（App 里打印）。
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
	nsgo.Run(func(app *core.Scope) { App(app, st) }, nsgo.InstanceKey("main"))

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

	// 窗口布局：主窗 + 歌词窗（+10 间隙，顶对齐）居中为一组；设置小窗贴主窗右侧 18；mini 面板默认贴右上（macOS 菜单栏下方）。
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

	// 磁吸组合恢复（03 #10）：主窗初始尺寸按 dockGroups 与方位计算。
	st.loadDock()
	dk := st.dockGroups.GetUntracked()
	initW, initH, _ := st.mainLayoutSizeDir()

	// V1+V2：无边框主窗 420×660，整窗接系统文件拖入。
	st.main = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "SwallowMusic", Width: initW, Height: initH,
		Frame:       frame(mainX, mainY, initW, initH),
		Key:         "main",
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: 34,
		Constraints: desktop.WindowConstraints{NoResize: true},
	}, func(cx *core.Scope) core.Node { return mainView(cx, st) })
	st.applyFrame("main", frame(mainX, mainY, initW, initH))
	if st.main != nil {
		// 关闭行为口径（R11）：点关闭只隐藏，进程留在菜单栏。
		st.main.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			switch st.setSvc.String("closeBehavior", "hide") {
			case "quit":
				app.ExitApp()
			default:
				st.hideRegions() // 区域独立窗一并隐藏，播放继续（R11/03 #10）
			}
		})
	}

	// 歌词秀副窗（独立小窗 300×520，标题栏关闭钮只隐藏）；歌词并入主窗时初始隐藏。
	lyricShown := inMainGroup(dk, regionLyric) || inLyricListGroup(dk)
	st.lyricOpen.Set(lyricShown)
	lyricWinHidden := !lyricShown || inMainGroup(dk, regionLyric) || inLyricListGroup(dk)
	st.lyric = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "歌词秀", Width: lyricW, Height: lyricH,
		Frame:       frame(lyricX, mainY, lyricW, lyricH),
		Key:         "lyric",
		Hidden:      lyricWinHidden,
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: 34,
		Constraints: desktop.WindowConstraints{MinWidth: 240, MinHeight: 240},
	}, func(cx *core.Scope) core.Node { return lyricView(cx, st) })
	st.applyFrame("lyric", frame(lyricX, mainY, lyricW, lyricH))
	if st.lyric != nil {
		st.lyric.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			st.lyric.Hide()
			st.lyricOpen.Set(false)
		})
	}

	// 列表区域独立窗（03 #10 分离态；默认磁吸在主窗 → 初始隐藏）。
	listHidden := inMainGroup(dk, regionList)
	st.list = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "播放列表", Width: mainW, Height: soloListH,
		Frame:       frame(mainX, mainY+float64(mainH)+16, mainW, soloListH),
		Key:         "list",
		Hidden:      listHidden,
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: 34,
		Constraints: desktop.WindowConstraints{MinWidth: 360, MinHeight: 320},
	}, func(cx *core.Scope) core.Node { return listView(cx, st) })
	st.applyFrame("list", frame(mainX, mainY+float64(mainH)+16, mainW, soloListH))
	if st.list != nil {
		st.list.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			st.list.Hide()
			st.setListOpen(false) // 独立窗关闭=收起列表（F2 正交，03 #10）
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

	// R22 更新下载独立弹窗（宽 430，高度随内容自适应 FitContent，上限 updMaxH；初始隐藏；不参与磁吸，关闭=隐藏并取消进行中的检查/下载。rev.8：固定 340 高改为自适应）。
	st.upd = update.New(updateRepo)
	st.updPhase = core.NewSignal(app, "idle")
	st.updRel = core.NewSignal[*update.Release](app, nil)
	st.updAsset = core.NewSignal[*update.Asset](app, nil)
	st.updProg = core.NewSignal(app, 0)
	st.updBytes = core.NewSignal(app, "")
	st.updErr = core.NewSignal(app, "")
	updX := mainX + float64(mainW-updW)/2
	updY := mainY + 80
	st.updWin = desktop.OpenPanel(app, desktop.PanelOptions{
		Width: updW, Height: updMaxH, FitContent: true,
		Frame:       frame(updX, updY, updW, updH),
		Key:         "update",
		Transparent: true,
	}, func(cx *core.Scope) core.Node { return updateView(st) })
	if st.updWin != nil {
		st.updWin.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			st.cancelUpdateIO()
			if st.updPhase.GetUntracked() == "downloading" {
				st.updPhase.Set("found")
			}
			st.updWin.Hide()
		})
	}

	// V3：mini 面板（Panel 320×204），失焦隐藏。
	st.mini = desktop.OpenPanel(app, desktop.PanelOptions{
		Width: miniW, Height: miniH, HideOnBlur: true, Transparent: true,
		Frame: frame(miniX, oy+8, miniW, miniH),
	}, func(cx *core.Scope) core.Node { return miniView(cx, st) })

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

// setPlaying 切播放态并刷新系统播控。
func setPlaying(st *state, on bool) {
	if st.ps != nil {
		if on {
			_ = st.ps.Play()
			if st.stream != nil {
				_ = st.stream.Play()
			}
		} else {
			st.saveStreamPosition() // 暂停前回写真实流位置，Pause 落库才是当前位置（R14/R19）
			_ = st.ps.Pause()
			if st.stream != nil {
				st.stream.Pause()
			}
		}
		st.syncFromPlayer()
	} else {
		st.playing.Set(on)
	}
	publishNowPlaying(st.scope, st)
	st.updateTrayText() // R24：播放/暂停切换驱动托盘滚动启停与回退
}

// toggleLyric 显示/隐藏歌词秀副窗并同步标题栏按钮态。
func toggleLyric(cx *core.Scope, st *state) {
	open := !st.lyricOpen.GetUntracked()
	g := st.dockGroups.GetUntracked()
	st.lyricOpen.Set(open)
	if !open && (inMainGroup(g, regionLyric) || inLyricListGroup(g)) {
		st.detachRegion(regionLyric)
	}
	st.applyDock()
}

// setListOpen 列表显隐（F2）：只改列表显隐，组合守卫统一由 applyDock 处理。
func (st *state) setListOpen(open bool) {
	if st.listOpen.GetUntracked() == open {
		return
	}
	st.listOpen.Set(open)
	st.applyDock()
}

// showSettings 打开设置小窗并置前。
func showSettings(st *state) {
	if st.settings != nil {
		st.settings.Show()
		st.settings.Focus()
	}
}

// nextTrack / prevTrack 优先走播放内核，无内核时回退演示队列。
func nextTrack(st *state) {
	if st.ps != nil {
		st.clearPreload()
		_ = st.ps.Next()
		if st.stream != nil && st.ps.CurrentID() == st.streamTrackID {
			seekTo(st, 0) // 同曲（单曲循环/仅一首）：从头播
		} else {
			st.syncFromPlayer()
		}
		publishNowPlaying(st.scope, st)
		return
	}
	applyTrack(st, currentTrackIndex(st)+1)
}
func prevTrack(st *state) {
	if st.ps != nil {
		st.clearPreload()
		_ = st.ps.Prev()
		if st.stream != nil && st.ps.CurrentID() == st.streamTrackID {
			seekTo(st, 0)
		} else {
			st.syncFromPlayer()
		}
		publishNowPlaying(st.scope, st)
		return
	}
	applyTrack(st, currentTrackIndex(st)-1)
}

// applyTrack 把演示队列第 i 首写入状态并重置进度（回退路径）。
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

func currentTrackIndex(st *state) int {
	title := st.title.GetUntracked()
	for i, t := range queueTracks {
		if t.Title == title {
			return i
		}
	}
	return 0
}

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

// openStorage 打开数据目录下的库并迁移，返回一行状态文本（在引擎 goroutine 里调用）。dir 为空时取平台默认数据目录；测试可注入临时目录以免污染用户数据。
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

// streamSink 是 UI 层用到的流播放能力集（*audio.StreamPlayer 实现）。headless 测试无 PCM 输出，用假流注入此接口测进度链路。
type streamSink interface {
	Play() error
	Pause()
	Seek(d time.Duration) error
	Position() time.Duration
	Ended() bool
	SetVolume(v float32)
	SetMuted(m bool)
	SampleRate() int
	Channels() int
	BitDepth() int
	SetGapless(bool)
	SetNext(dec audio.Decoder, onAdvance func())
	ClearNext()
	Close()
}

// queueEqual 队列视图相等（长度 + 每项 ID/当前标记）。
func queueEqual(a, b []fakeTrack) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] { // 全字段值比较：显示字段变化必须触发重渲染（真机时长 0:00 教训）
			return false
		}
	}
	return true
}

// modeIndex/modeName 内核模式 ↔ fakeModes 下标。
func modeIndex(m string) int {
	switch m {
	case player.Repeat:
		return 1
	case player.One:
		return 2
	case player.Shuffle:
		return 3
	default:
		return 0
	}
}

func modeName(i int) string {
	switch i {
	case 1:
		return player.Repeat
	case 2:
		return player.One
	case 3:
		return player.Shuffle
	default:
		return player.Order
	}
}

// seedDemo 空库时把演示队列写入 storage 并入队（对齐定稿 R02）。
func (st *state) seedDemo() {
	if st.ps == nil || db == nil {
		return
	}
	tr := storage.NewTrackRepo(db)
	ts := make([]storage.Track, 0, len(queueTracks))
	for _, f := range queueTracks {
		ts = append(ts, storage.Track{
			Path: filepath.Join("/demo", f.File), Title: f.Title, Artist: f.Artist, Album: f.Album,
			Year: int64(f.Year), DurationMS: int64(f.Dur) * 1000, Format: strings.ToLower(f.Fmt),
			SampleRate: int64(f.SR), BitrateKbps: int64(f.Kbps), SizeBytes: int64(f.SizeMB * 1e6),
		})
	}
	if _, _, err := tr.UpsertBatch(ts); err != nil {
		return
	}
	_ = st.ps.SetQueue(idsByPaths(tr, ts))
}

// idsByPaths 按 path 从库取回 id（保持入参顺序）。
func idsByPaths(tr *storage.TrackRepo, ts []storage.Track) []int64 {
	list, err := tr.Query(storage.QuerySpec{View: storage.ViewLibrary})
	if err != nil {
		return nil
	}
	byPath := make(map[string]int64, len(list))
	for _, x := range list {
		byPath[x.Path] = x.ID
	}
	ids := make([]int64, 0, len(ts))
	for _, t := range ts {
		if id, ok := byPath[t.Path]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// intakeFiles 扫描拖入文件入库并入队（R05 拖拽入口）。
func (st *state) intakeFiles(paths []string) {
	if st.ps == nil || db == nil {
		return
	}
	tr := storage.NewTrackRepo(db)
	var ts []storage.Track
	for _, p := range paths {
		m, err := library.Scan(p)
		if err != nil {
			continue
		}
		ts = append(ts, storage.Track{
			Path: filepath.Clean(p), Title: m.Title, Artist: m.Artist, Album: m.Album,
			Year: int64(m.Year), DurationMS: m.DurationMS, Format: m.Format,
			SampleRate: m.SampleRate, BitDepth: m.BitDepth, BitrateKbps: m.BitrateKbps,
			SizeBytes: m.SizeBytes, CoverKind: m.CoverKind, CoverHash: m.CoverHash,
			LyricState: m.LyricState, MTimeMS: m.MTimeMS, IndexedAt: time.Now().UnixMilli(),
		})
	}
	if len(ts) == 0 {
		return
	}
	if _, _, err := tr.UpsertBatch(ts); err != nil {
		return
	}
	_ = st.ps.Enqueue(idsByPaths(tr, ts))
	if !st.ps.Playing() {
		_ = st.ps.Play()
	}
}

// syncFromPlayer 把内核状态同步到界面 signal。
func (st *state) syncFromPlayer() {
	if st.ps == nil {
		return
	}
	st.playing.Set(st.ps.Playing())
	st.mode.Set(modeIndex(st.ps.Mode()))
	st.muted.Set(st.ps.Muted())
	st.volume.Set(st.ps.Volume())
	if st.stream != nil { // 流式播放时位置以输出帧为准；ps.Position 只在假时钟路径推进
		st.elapsed.Set(st.stream.Position())
	} else {
		st.elapsed.Set(st.ps.Position())
	}
	if t, ok := st.ps.Current(); ok {
		st.title.Set(t.Title)
		st.artist.Set(t.Artist)
		st.album.Set(t.Album)
		st.year.Set(int(t.Year))
		st.total.Set(time.Duration(t.DurationMS) * time.Millisecond)
		if t.ID != st.lyricTrackID {
			st.lyricTrackID = t.ID
			st.loadLyric(t)
			st.loadCover(t)
			if t.ID != st.streamTrackID {
				// 从内核记录的位置起流：启动续播恢复上次进度（R19），普通切歌位置为 0。
				st.startStreamAt(t, st.ps.Position())
			}
		}
	}
	st.refreshQueue()
	st.updateTrayText() // R24：托盘文本随曲目/播放态同步
	if st.lyricOpen.GetUntracked() {
		if c := library.CurrentIndex(st.lyricLines.GetUntracked(), st.elapsed.GetUntracked()); c >= 0 {
			y := float32(c)*30 - 188
			if y < 0 {
				y = 0
			}
			st.lyricRef.ScrollTo(core.Point{Y: core.Points(y)}, true)
		}
	}
}

// pruneLyricCache 清掉失效曲目的歌词缓存（R10/R14，失败只记日志不阻断）。
func (st *state) pruneLyricCache() {
	if st.lyricCache == nil {
		return
	}
	if _, err := st.lyricCache.PruneStale(); err != nil {
		log.Printf("storage: %v", err)
	}
}

// loadLyric 经 LyricsCacheRepo 读歌词（R10）：命中且指纹一致用缓存，否则读文件并回写。
func (st *state) loadLyric(t storage.Track) {
	if st.lyricCache == nil {
		lines, _ := library.ReadLyric(t.Path)
		st.lyricLines.Set(lines)
		return
	}
	lrcPath := strings.TrimSuffix(t.Path, filepath.Ext(t.Path)) + ".lrc"
	fi, statErr := os.Stat(lrcPath)
	if statErr != nil {
		_ = st.lyricCache.Evict(t.ID)
		st.lyricLines.Set(nil)
		return
	}
	entry, err := st.lyricCache.Get(t.ID)
	if err != nil {
		log.Printf("storage: %v", err)
	} else if entry != nil && entry.Path == lrcPath && entry.MTimeMS == fi.ModTime().UnixMilli() &&
		entry.SizeBytes == fi.Size() && entry.Content != "" {
		st.lyricLines.Set(library.ParseLRC(entry.Content))
		return
	}
	raw, readErr := os.ReadFile(lrcPath)
	if readErr != nil {
		st.lyricLines.Set(nil)
		return
	}
	content := library.DecodeLRC(raw)
	enc := "UTF-8"
	if !utf8.Valid(raw) {
		enc = "GBK"
	}
	if putErr := st.lyricCache.Put(&storage.LyricCacheEntry{
		TrackID: t.ID, Path: lrcPath, MTimeMS: fi.ModTime().UnixMilli(),
		SizeBytes: fi.Size(), Encoding: enc, Content: content,
	}); putErr != nil {
		log.Printf("storage: %v", putErr)
	}
	st.lyricLines.Set(library.ParseLRC(content))
}

// loadCover 读封面字节并驱动取色（R02/R13）：优先 color_cache，未命中后台 MMCQ 后回主线程应用。
func (st *state) loadCover(t storage.Track) {
	data := library.CoverBytes(t.Path)
	st.coverData = data
	st.cover.Set(data)
	key := t.CoverHash
	if key == "" {
		key = theme.HashCover(data)
	}
	st.coverKey = key
	st.pickCover(data, key)
}

// pickCover 按「封面取色强调」设置取色：关或无封面回落基线；旧封面结果过期则丢弃。
func (st *state) pickCover(data []byte, key string) {
	if len(data) == 0 || !st.cfgBool("colorPick", true) {
		st.applyTokens(theme.DefaultTokens())
		return
	}
	if st.colorCache != nil {
		var tok theme.ColorTokens
		if ok, err := st.colorCache.GetInto(key, &tok); err == nil && ok {
			st.applyTokens(tok)
			return
		}
	}
	if st.scope == nil {
		st.applyTokens(theme.Palette(data))
		return
	}
	go func() {
		tok := theme.Palette(data)
		st.scope.Post(func() {
			if key != st.coverKey { // 已切到别的封面，丢弃过期结果
				return
			}
			st.applyTokens(tok)
			if st.colorCache != nil {
				if err := st.colorCache.Put(key, tok); err != nil {
					log.Printf("storage: %v", err)
				}
			}
		})
	}()
}

// applyTokens 热替换运行时 accent 并通知窗口重建（只在主线程调用）。
func (st *state) applyTokens(tok theme.ColorTokens) {
	st.tokens = tok
	applyPalette(tok)
	if st.palette != nil {
		st.palette.Set(tok)
	}
}

// applyColorPick 即时生效「封面取色强调」（R13 ①）：关→基线，开→按当前封面重取（R02）。
func (st *state) applyColorPick(on bool) {
	if !on {
		st.applyTokens(theme.DefaultTokens())
		return
	}
	st.pickCover(st.coverData, st.coverKey)
}

// touchPalette 让窗口根订阅取色令牌，取色变化时整树刷新（R02）。
func touchPalette(st *state) {
	if st != nil && st.palette != nil {
		st.palette.Get()
	}
}

// refreshQueue 从内核队列 + 库重建列表视图模型。
func (st *state) refreshQueue() {
	if st.ps == nil || db == nil {
		return
	}
	view := storage.ViewQueue
	switch st.libView.GetUntracked() {
	case "library":
		view = storage.ViewLibrary
	case "fav":
		view = storage.ViewFavs
	}
	spec := storage.QuerySpec{View: view, Search: st.query.GetUntracked()}
	if s := st.sort.GetUntracked(); s.Column != "" {
		spec.Sort = s
	} else if view == storage.ViewQueue {
		spec.Sort = storage.Sort{Column: "position"} // 队列默认按入队位置（R05）
	}
	list, err := storage.NewTrackRepo(db).Query(spec)
	if err != nil {
		return
	}
	cur := st.ps.CurrentID()
	favSet := map[int64]bool{}
	if ids, ferr := storage.NewFavRepo(db).List(); ferr == nil {
		for _, id := range ids {
			favSet[id] = true
		}
	}
	views := make([]fakeTrack, 0, len(list))
	for _, t := range list {
		views = append(views, viewTrack(t, t.ID == cur, favSet[t.ID]))
	}
	if st.libView.GetUntracked() != "queue" && st.selID.GetUntracked() != "" {
		st.selID.Set("") // 选中态只服务播放队列的上移/下移，其他页签不保留无效选中
	}
	st.queue.Set(views)
	if st.fav != nil && cur != 0 {
		st.fav.Set(favSet[cur])
	}
	// 选中行不在当前视图（被删/被滤）即清（工具条目标随之失效）
	if id := st.selID.GetUntracked(); id != "" {
		hit := false
		for _, v := range views {
			if v.ID == id {
				hit = true
				break
			}
		}
		if !hit {
			st.selID.Set("")
		}
	}
}

// setSort 列头排序：同键翻转方向，异键升序起（R01 ②）；落 ui_state 持久化。
func (st *state) setSort(column string) {
	cur := st.sort.GetUntracked()
	next := storage.Sort{Column: column}
	if cur.Column == column {
		next = storage.Sort{Column: column, Desc: !cur.Desc}
	}
	st.sort.Set(next)
	if db != nil {
		_ = storage.NewUiStateRepo(db).Set("listSort", next)
	}
	st.refreshQueue()
	label := map[string]string{"track_no": "曲目号", "title": "标题", "bitrate_kbps": "码率", "duration_ms": "时长"}[column]
	dir := "升序"
	if next.Desc {
		dir = "降序"
	}
	st.notify("按" + label + dir + "排列（R01 ②）")
}

// loadListSort 启动恢复排序（ui_state.listSort，非法键丢弃；R02/R14 界面状态持久化）。
func (st *state) loadListSort() {
	if db == nil {
		return
	}
	var s storage.Sort
	if err := storage.NewUiStateRepo(db).GetInto("listSort", &s); err != nil || s.Column == "" {
		return
	}
	ok := false
	for _, c := range storage.SortColumns() {
		if c == s.Column {
			ok = true
			break
		}
	}
	if ok {
		st.sort.Set(s)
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

// tbAdd 工具条「+」：当前视图全部可播曲目入队（队列视图=整库补入去重，R05 ①）。
func (st *state) tbAdd() {
	if st.ps == nil || db == nil {
		return
	}
	view := storage.ViewLibrary
	if st.libView.GetUntracked() == "fav" {
		view = storage.ViewFavs
	}
	list, err := storage.NewTrackRepo(db).Query(storage.QuerySpec{View: view})
	if err != nil {
		return
	}
	ids := make([]int64, 0, len(list))
	for _, t := range list {
		if !t.Stale && !t.Unsupported && t.DurationMS > 0 {
			ids = append(ids, t.ID)
		}
	}
	if len(ids) == 0 {
		st.notify("没有可加入的曲目：库为空或已全在队列")
		return
	}
	before := map[int64]bool{}
	for _, id := range st.ps.Queue() {
		before[id] = true
	}
	fresh := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !before[id] {
			fresh = append(fresh, id)
		}
	}
	if len(fresh) == 0 {
		st.notify("队列已包含全部可播放曲目")
		return
	}
	_ = st.ps.Enqueue(fresh)
	st.syncFromPlayer()
	st.refreshQueue()
	st.notify("已把 " + strconv.Itoa(len(fresh)) + " 首加入队列（R05 ①）")
}

// tbRemove 工具条「−」：从当前 tab 列表移除选中曲目（R05）。togglePin 切换窗口置顶（浮于普通窗口之上）。
func (st *state) togglePin(key string) {
	var sig *core.Signal[bool]
	switch key {
	case "main":
		sig = st.pinMain
	case "list":
		sig = st.pinList
	case "lyric":
		sig = st.pinLyric
	default:
		return
	}
	if sig == nil {
		return
	}
	on := !sig.GetUntracked()
	sig.Set(on)
	if w := st.windowOf(key); w != nil && w.Scope() != nil {
		level := desktop.WindowLevelNormal
		if on {
			level = desktop.WindowLevelFloating
		}
		desktop.SetWindowLevel(w.Scope(), level)
	}
	if on {
		st.notify("已置顶当前窗口")
	} else {
		st.notify("已取消置顶")
	}
}

// toggleCurrentFav 收藏/取消收藏当前播放曲目（写入 favs 表，R14）。
func (st *state) toggleCurrentFav() {
	if st.ps == nil || db == nil {
		st.fav.Set(!st.fav.GetUntracked())
		return
	}
	t, ok := st.ps.Current()
	if !ok {
		return
	}
	fav, err := storage.NewFavRepo(db).Toggle(t.ID)
	if err != nil {
		st.notify("收藏失败：" + err.Error())
		return
	}
	st.fav.Set(fav)
	if fav {
		st.notify("已收藏，可在「我的收藏」查看")
	} else {
		st.notify("已取消收藏")
	}
	st.refreshQueue()
}

// toggleFavID 按曲目 id 收藏/取消收藏（列表收藏操作列）。
func (st *state) toggleFavID(id string) {
	if db == nil {
		return
	}
	tid, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return
	}
	fav, err := storage.NewFavRepo(db).Toggle(tid)
	if err != nil {
		st.notify("收藏失败：" + err.Error())
		return
	}
	if st.ps != nil && st.ps.CurrentID() == tid {
		st.fav.Set(fav)
	}
	if fav {
		st.notify("已收藏")
	} else {
		st.notify("已取消收藏")
	}
	st.refreshQueue()
}

func (st *state) tbRemove() {
	id := st.selID.GetUntracked()
	if id == "" {
		st.notify("先单击选中一行，再移除")
		return
	}
	st.removeID(id)
}

// removeID 按 id 从当前视图移除（队列=出队，收藏=取消收藏，音乐库=移除曲目记录）。
func (st *state) removeID(id string) {
	tid, err := strconv.ParseInt(id, 10, 64)
	if err != nil || db == nil {
		return
	}
	view := st.libView.GetUntracked()
	if view == "queue" {
		if pos := indexOfID(st.ps.Queue(), tid); pos >= 0 {
			_ = st.ps.Remove(pos)
		}
		st.notify("已移出队列")
	} else if view == "fav" {
		_ = storage.NewFavRepo(db).Remove(tid)
		st.notify("已取消收藏（音乐库保留该曲目）")
	} else {
		if tid == st.ps.CurrentID() {
			st.notify("正在播放的曲目不能移除，先移出队列或播别的")
			return
		}
		if err := storage.NewTrackRepo(db).Remove(tid); err != nil {
			st.notify("移除失败：" + err.Error())
			return
		}
		st.notify("已从音乐库移除（文件仍在磁盘，重扫会回来）")
	}
	st.selID.Set("")
	st.syncFromPlayer()
	st.refreshQueue()
}

// tbMoveSel 工具条「↑/↓」：队列内移动选中行（R05 ②）。
func (st *state) tbMoveSel(delta int) {
	if st.ps == nil || st.libView.GetUntracked() != "queue" {
		st.notify("仅播放队列可调整顺序（R05 ②）")
		return
	}
	id := st.selID.GetUntracked()
	if id == "" {
		st.notify("先单击选中一行，再上移 / 下移")
		return
	}
	tid, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return
	}
	i := indexOfID(st.ps.Queue(), tid)
	if i < 0 {
		return
	}
	to := i + delta
	if to < 0 {
		st.notify("已经是第一首")
		return
	}
	if to >= st.ps.Len() {
		st.notify("已经是最后一首")
		return
	}
	// player.Move 语义=「移除后插入到 to」：目标直接 i±1（原型 JS 的 +2 是其 splice 锚点差异）
	_ = st.ps.Move(i, to)
	// 队列视图若仍按列排序（如标题/时长），上移下移只改播放顺序、界面行不会移动；用户看起来像按钮无效；移动后恢复队列默认顺序（position），让结果立即可见。
	resetSort := st.sort.GetUntracked().Column != ""
	if resetSort {
		st.sort.Set(storage.Sort{})
		if db != nil {
			_ = storage.NewUiStateRepo(db).Set("listSort", storage.Sort{})
		}
	}
	st.syncFromPlayer()
	st.refreshQueue()
	msg := "已上移，按新顺序播放（R05 ②）"
	if delta > 0 {
		msg = "已下移，按新顺序播放（R05 ②）"
	}
	if resetSort {
		msg = "已恢复队列顺序，" + msg
	}
	st.notify(msg)
}

// clearQueueNow 确认后清空当前 tab 对应列表（R05 ③）。
func (st *state) clearQueueNow() {
	if st.ps == nil || db == nil {
		return
	}
	switch st.libView.GetUntracked() {
	case "queue":
		_ = st.ps.Clear()
		st.stopStream() // 清空即停流（R05 ③）
		st.notify("队列已清空，播放已停止（R05 ③）")
	case "fav":
		ids, _ := storage.NewFavRepo(db).List()
		for _, id := range ids {
			_ = storage.NewFavRepo(db).Remove(id)
		}
		st.notify("已清空收藏列表（音乐库不受影响）")
	default: // library：清空=移除库内全部条目记录（文件不动）
		st.notify("音乐库不支持清空，请移除文件夹（设置·音乐库）")
		return
	}
	st.selID.Set("")
	st.syncFromPlayer()
	st.refreshQueue()
}

// pickFolder 添加音乐文件夹（系统目录选择器 → AddFolder+Rescan，R01）。
func (st *state) pickFolder() {
	if st.ls == nil || st.scope == nil {
		return
	}
	st.scope.PickDirectories(core.PickDirectoriesOptions{Multiple: true, Title: "选择音乐文件夹"}, func(dirs []core.Directory, err error) {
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
}

// indexOfID 队列内查曲目位置（-1=不在）。
func indexOfID(ids []int64, id int64) int {
	for i, v := range ids {
		if v == id {
			return i
		}
	}
	return -1
}

// setMode 切播放模式（走内核）。
func setMode(st *state, idx int) {
	if st.ps != nil {
		_ = st.ps.SetMode(modeName(idx))
		st.syncFromPlayer()
		return
	}
	st.mode.Set(idx % len(fakeModes))
}

// toggleMute 静音切换（走内核）。
func toggleMute(st *state) {
	if st.ps != nil {
		_ = st.ps.ToggleMute()
		if st.stream != nil {
			st.stream.SetMuted(st.ps.Muted())
		}
		st.syncFromPlayer()
		return
	}
	st.muted.Set(!st.muted.GetUntracked())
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

// cfgRev 在响应式渲染/求值中读取设置版本号，使控件随设置变更刷新。
func (st *state) cfgRev() {
	if st.setRev != nil {
		st.setRev.Get()
	}
}

// bumpSetRev 通知设置窗控件重新求值（写入设置后调用）。
func (st *state) bumpSetRev() {
	if st.setRev != nil {
		st.setRev.Set(st.setRev.GetUntracked() + 1)
	}
}

// cfgString/cfgBool/cfgInt 是设置窗响应式读取：读版本号信号 + 内存缓存取值。
func (st *state) cfgString(key, def string) string {
	st.cfgRev()
	if st.setSvc == nil {
		return def
	}
	return st.setSvc.String(key, def)
}

func (st *state) cfgBool(key string, def bool) bool {
	st.cfgRev()
	if st.setSvc == nil {
		return def
	}
	return st.setSvc.Bool(key, def)
}

func (st *state) cfgInt(key string, def int) int {
	st.cfgRev()
	if st.setSvc == nil {
		return def
	}
	return st.setSvc.Int(key, def)
}

// saveSetting 写入设置并通知设置窗控件刷新（R13 ① 即时生效）。
func (st *state) saveSetting(key string, v any) bool {
	ok := true
	if st.setSvc != nil {
		if err := st.setSvc.Set(key, v); err != nil {
			ok = false
		}
	}
	st.bumpSetRev()
	return ok
}

// themeIdx/specIdx 设置控件当前下标。
func themeIdx(st *state) int {
	switch st.cfgString("theme", "system") {
	case "light":
		return 1
	case "dark":
		return 2
	}
	return 0
}

func specIdx(st *state) int {
	switch st.spectrumMode.Get() {
	case "play":
		return 1
	case "off":
		return 2
	}
	return 0
}

// reloadFolders 从库刷新文件夹列表 signal。
func (st *state) reloadFolders() {
	if st.ls == nil {
		return
	}
	if fl, err := st.ls.Folders(); err == nil {
		st.folders.Set(fl)
	}
}

// rescanAll 重新扫描全部音乐库文件夹（R01 ④，同步版本；UI 入口走 rescanAllAsync）。
func (st *state) rescanAll() {
	if st.ls == nil {
		return
	}
	fl, err := st.ls.Folders()
	if err != nil {
		return
	}
	for _, f := range fl {
		_ = st.ls.Rescan(f.ID)
	}
	st.reloadFolders()
	st.refreshQueue()
}

// runLibraryTask 在后台线程执行耗时的音乐库操作（扫描/重建），完成后回主线程刷新界面。同一时刻只允许一个任务（libBusy 非空时忽略新请求），避免重复扫描与 UI 阻塞。
func (st *state) runLibraryTask(label string, fn func() string) {
	if st.libBusy != nil && st.libBusy.GetUntracked() != "" {
		return
	}
	if st.libBusy != nil {
		st.libBusy.Set(label)
	}
	finish := func(msg string) {
		if st.libBusy != nil {
			st.libBusy.Set("")
		}
		st.reloadFolders()
		st.refreshQueue()
		st.pruneLyricCache() // R10/R14：扫描/重建后清掉失效曲目的歌词缓存
		if msg != "" {
			st.notify(msg)
		}
	}
	if st.scope == nil {
		finish(fn())
		return
	}
	go func() {
		msg := fn()
		st.scope.Post(func() { finish(msg) })
	}()
}

// addFolderPaths 后台添加音乐文件夹并扫描入库（AddFolder 内部已含扫描，不重复 Rescan）。
func (st *state) addFolderPaths(paths []string) {
	if st.ls == nil || len(paths) == 0 {
		return
	}
	clean := make([]string, 0, len(paths))
	for _, p := range paths {
		if p != "" {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return
	}
	st.runLibraryTask("正在扫描音乐库…", func() string {
		n := 0
		for _, p := range clean {
			if _, err := st.ls.AddFolder(p); err == nil {
				n++
			}
		}
		if n > 0 {
			return "已添加 " + strconv.Itoa(n) + " 个文件夹并扫描入库（R01 ①）"
		}
		return ""
	})
}

// rescanAllAsync 后台重新扫描全部音乐库文件夹（UI 入口，不阻塞界面）。
func (st *state) rescanAllAsync() {
	if st.ls == nil {
		return
	}
	st.runLibraryTask("正在重新扫描音乐库…", func() string {
		fl, err := st.ls.Folders()
		if err != nil {
			return ""
		}
		for _, f := range fl {
			_ = st.ls.Rescan(f.ID)
		}
		return "重新扫描完成"
	})
}

// rebuildDBAsync 后台执行数据库完整性检查与损坏重建（R14 ②）。
func (st *state) rebuildDBAsync() {
	if db == nil {
		return
	}
	st.runLibraryTask("正在检查并重建数据库…", func() string {
		res, err := db.CheckAndRebuild()
		if err != nil {
			return "重建数据库失败：" + err.Error()
		}
		if res.Rebuilt {
			return "数据库已重建（原库已备份），音乐库需重新扫描"
		}
		return "数据库检查通过，无需重建"
	})
}

// resetSettingsDefaults 恢复全部默认设置（R13 ③）并即时同步到运行态。
func (st *state) resetSettingsDefaults() {
	if st.setSvc == nil {
		return
	}
	if err := st.setSvc.Reset(); err != nil {
		st.notify("恢复默认设置失败：" + err.Error())
		return
	}
	if st.keys != nil {
		st.keys.ResetAll()
	}
	if st.spectrumMode != nil {
		st.spectrumMode.Set(st.setSvc.String("spectrum", "on"))
	}
	if st.zebra != nil {
		st.zebra.Set(st.setSvc.Bool("zebra", true))
	}
	if st.dockEnabled != nil {
		st.dockEnabled.Set(st.setSvc.Bool("dockEnabled", true))
	}
	if st.hkRecording != nil {
		st.hkRecording.Set("")
	}
	if st.hkMsg != nil {
		st.hkMsg.Set("已恢复全部默认设置")
	}
	if st.ps != nil {
		_ = st.ps.SetMode(player.Mode(st.setSvc.String("defaultMode", "order")))
		st.syncFromPlayer()
		if st.stream != nil {
			st.stream.SetGapless(st.setSvc.Bool("gapless", true))
			if t, ok := st.ps.Current(); ok {
				st.startStreamAt(t, seekPos(st))
			}
		}
	}
	st.refreshQueue()
	st.applyDock()
	st.bumpSetRev()
	st.notify("已恢复全部默认设置")
}

// sleepAction 读设置的到点动作。
func sleepAction(st *state) sleep.Action {
	if st.setSvc != nil && st.setSvc.String("sleepAction", "pause") == "quit" {
		return sleep.Quit
	}
	return sleep.Pause
}

// R24（rev.9）托盘显示定制：三形态（应用图标 / 当前播放歌曲 / 系统音乐图标）。文本窗最大 120px（V4-2 修订）；超出窗内循环滚动（24px/s，与曲名跑马灯同速）；未播放回退应用图标（G6）；非 macOS 文本形态降级音符图标（G9，系统托盘仅图标尺寸）。
const (
	trayTextWin     = core.Points(120) // 文本窗宽（V4-2）
	trayTextPad     = core.Points(12)  // 左右内边距
	trayTextGap     = 32.0             // 无缝循环首尾间隔（px）
	trayScrollSpeed = 24.0             // px/s（原型 marquee 同速）
)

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
		View:    func(cx *core.Scope) core.Node { return trayShape(cx, st, kind) },
		Panel:   st.mini,
		Menu:    func() []desktop.MenuItem { return trayMenu(st) },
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

// 当前版本（与 app/nsgo.yaml 的 version 对齐；构建注入的 core.App().Version 优先）。
const fallbackAppVersion = "0.1.0"

// updateRepo 是 R22 检查更新的 GitHub 仓库（Release 发布走 .github/workflows/release.yml）。
const updateRepo = "Qithking/Swallowmusic"

func currentAppVersion() string {
	if v := strings.TrimSpace(core.App().Version); v != "" {
		return strings.TrimPrefix(v, "v")
	}
	return fallbackAppVersion
}

// isNewerVersion 判断 latest 是否比 current 新（按点分数字比较，忽略 v 前缀与非数字后缀）。
func isNewerVersion(latest, current string) bool {
	parse := func(v string) [3]int {
		var out [3]int
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		if i := strings.IndexAny(v, "-+ "); i >= 0 {
			v = v[:i]
		}
		for i, part := range strings.Split(v, ".") {
			if i >= len(out) {
				break
			}
			n, _ := strconv.Atoi(part)
			out[i] = n
		}
		return out
	}
	a, b := parse(latest), parse(current)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// updateSource/updateChannel 读持久化通道设置（R22 ①②，缺省 github/stable）。
func (st *state) updateSource() string {
	if st.setSvc == nil {
		return "github"
	}
	return st.setSvc.String("updateSource", "github")
}

func (st *state) updateChannel() string {
	if st.setSvc == nil {
		return "stable"
	}
	return st.setSvc.String("updateChannel", "stable")
}

// cancelUpdateIO 取消进行中的检查/下载（重复进入状态机时防串台）。
func (st *state) cancelUpdateIO() {
	if st.updCancel != nil {
		st.updCancel()
		st.updCancel = nil
	}
}

// checkUpdates 打开「软件更新」独立弹窗并自动检查（R22 ③；托盘与设置·关于同入口）。窗内提示与系统通知保留为弹窗外的辅助反馈（05 补充【2026-12-31】调整表 1）。
func (st *state) checkUpdates() { st.showUpdate(true) }

// runUpdateCheck 按「更新源 × 版本通道」检查 GitHub Release，迁移弹窗状态机。
func (st *state) runUpdateCheck() {
	if st.upd == nil {
		return
	}
	st.cancelUpdateIO()
	st.updProg.Set(0)
	st.updBytes.Set("")
	st.updErr.Set("")
	st.updPhase.Set("checking")
	st.notify("正在检查更新…")
	source, channel := st.updateSource(), st.updateChannel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	st.updCancel = cancel
	st.updGen++
	gen := st.updGen
	go func() {
		rel, err := st.upd.Latest(ctx, source, channel)
		if st.scope == nil {
			cancel()
			return
		}
		st.scope.Post(func() {
			cancel()
			if gen != st.updGen || st.updPhase.GetUntracked() != "checking" {
				return // 结果过期（用户已关窗/重新检查）
			}
			st.updCancel = nil
			if err != nil {
				st.updErr.Set(err.Error())
				st.updPhase.Set("error")
				st.notify("检查更新失败：" + err.Error())
				return
			}
			cur := currentAppVersion()
			st.updRel.Set(rel)
			if !isNewerVersion(rel.TagName, cur) {
				st.updPhase.Set("latest")
				st.notify("当前已是最新版本 v" + cur)
				return
			}
			st.updAsset.Set(st.upd.PickAsset(rel))
			st.updPhase.Set("found")
			st.notify("发现新版本 " + rel.TagName)
			_ = st.scope.ShowNotification(core.Notification{
				ID:    "swallowmusic.update",
				Title: "发现新版本 " + rel.TagName,
				Body:  "当前版本 v" + cur + "，可在更新窗口下载并安装。",
			}, nil)
		})
	}()
}

// startUpdateDownload 下载选中的安装包（R22 ③ 下载态）：进度节流刷新、可取消；完成后按仓库提供的 .sha256 校验（无校验文件则跳过）。
func (st *state) startUpdateDownload() {
	asset := st.updAsset.Get()
	if st.upd == nil || asset == nil {
		st.updErr.Set("未找到当前平台的安装包，可在 Release 页面手动下载")
		st.updPhase.Set("error")
		return
	}
	st.cancelUpdateIO()
	ctx, cancel := context.WithCancel(context.Background())
	st.updCancel = cancel
	st.updFile = ""
	st.updProg.Set(0)
	st.updBytes.Set("0 MB / " + update.FormatMB(asset.Size) + " MB")
	st.updPhase.Set("downloading")
	source := st.updateSource()
	start := time.Now()
	st.updGen++
	gen := st.updGen
	go func() {
		var lastPost time.Time
		path, _, err := st.upd.Download(ctx, source, asset.BrowserDownloadURL, asset.Name, func(done, total int64) {
			if time.Since(lastPost) < 120*time.Millisecond && done != total {
				return // 节流：≈8Hz 刷新进度
			}
			lastPost = time.Now()
			mb := float64(done) / 1024 / 1024
			sec := time.Since(start).Seconds()
			var speed float64
			if sec > 0 {
				speed = mb / sec
			}
			st.scope.Post(func() {
				if gen != st.updGen || st.updPhase.GetUntracked() != "downloading" {
					return
				}
				pct := 0
				if total > 0 {
					pct = int(min(100, done*100/total))
				}
				st.updProg.Set(pct)
				st.updBytes.Set(fmt.Sprintf("%s MB / %s MB · %.1f MB/s", update.FormatMB(done), update.FormatMB(total), speed))
			})
		})
		if err == nil {
			checked, ok, verr := st.upd.VerifySha256(ctx, source, asset.BrowserDownloadURL, path)
			if verr != nil {
				_ = os.Remove(path)
				err = fmt.Errorf("校验失败：%w", verr)
			} else if checked && !ok {
				_ = os.Remove(path)
				err = errors.New("SHA-256 校验不通过")
			}
		}
		if st.scope == nil {
			cancel()
			return
		}
		st.scope.Post(func() {
			cancel()
			if gen != st.updGen {
				return // 新一轮检查/下载已开始，旧结果作废（不清新句柄/不改状态）
			}
			st.updCancel = nil
			if st.updPhase.GetUntracked() != "downloading" {
				return // 用户已取消/关窗
			}
			if err != nil {
				st.updErr.Set(err.Error())
				st.updPhase.Set("error")
				st.notify("下载失败：" + err.Error())
				return
			}
			st.updFile = path
			st.updProg.Set(100)
			st.updPhase.Set("ready")
		})
	}()
}

// installUpdate 安装并重启（R22 ③）：macOS 替换 .app 后 open 重启；Windows 拉起安装器；Linux AppImage 自替换；deb 等需管理员权限形态降级为提示并打开安装包位置（V3 口径）。
func (st *state) installUpdate() {
	asset, path := st.updAsset.Get(), st.updFile
	if st.upd == nil || asset == nil || path == "" {
		st.updErr.Set("安装包缺失，请重新下载")
		st.updPhase.Set("error")
		return
	}
	st.updPhase.Set("installing")
	source := st.updateSource()
	go func() {
		msg, err := st.upd.Install(context.Background(), source, asset, path)
		if st.scope == nil {
			return
		}
		st.scope.Post(func() {
			var manual *update.NeedsManualError
			switch {
			case err == nil:
				// 安装成功：新实例已由安装流程拉起，本进程退出（R22 ③）。
				st.notify(msg)
				st.scope.ExitApp()
			case errors.As(err, &manual):
				st.notify(manual.Error())
				st.scope.RevealFile(manual.Path, func(error) {})
				if st.updWin != nil {
					st.updWin.Hide()
				}
				st.updPhase.Set("idle")
			default:
				st.updErr.Set(err.Error())
				st.updPhase.Set("ready") // 保持就绪可重试安装
				st.notify("安装失败：" + err.Error())
			}
		})
	}()
}

// sleepMenu 托盘「睡眠定时」子菜单（R20 仅预设档位 + 关闭）。
func sleepMenu(st *state) []core.MenuItem {
	items := make([]core.MenuItem, 0, len(sleep.Presets)+2)
	for _, m := range sleep.Presets {
		m := m
		items = append(items, core.MenuItem{Label: fmt.Sprintf("%d 分钟", m), OnSelect: func() { _ = st.sleep.Set(m, sleepAction(st)) }})
	}
	items = append(items, core.MenuItem{Separator: true}, core.MenuItem{Label: "关闭", OnSelect: func() { st.sleep.Cancel() }})
	return items
}

// seekTo 绝对跳转（R03 ②）：内核与流双写，UI 即时跟随。
func seekTo(st *state, pos time.Duration) {
	if st.ps == nil {
		return
	}
	pos = max(0, min(pos, st.total.Get()))
	_ = st.ps.Seek(pos)
	if st.stream != nil {
		st.clearPreload() // 预取下一曲若尚未播到边界，由 Seek 内部回退，稍后 tick 重新预取
		_ = st.stream.Seek(pos)
	}
	st.syncFromPlayer()
	st.npSeek++ // 进度不连续：强制重发 Now Playing 位置
	publishNowPlaying(st.scope, st)
}

// saveStreamPosition 把流式播放的真实进度回写内核并落库（R14/R19）。
func (st *state) saveStreamPosition() {
	if st.ps == nil || st.stream == nil {
		return
	}
	_ = st.ps.Seek(st.stream.Position())
	st.posSavedAt = time.Now()
}

// seekPos 当前真实播放位置：流式以输出帧为准（ps.Position 假时钟路径才推进）。
func seekPos(st *state) time.Duration {
	if st.stream != nil {
		return st.stream.Position()
	}
	return st.ps.Position()
}

// seekBy 相对跳转（R16 方向键 seek / R03）。
func seekBy(st *state, d time.Duration) {
	if st.ps == nil {
		return
	}
	seekTo(st, seekPos(st)+d)
}

// setVolumeBy 相对调音量（R16 上下键 / R03 ③）。
func setVolumeBy(st *state, delta int) {
	if st.ps == nil {
		return
	}
	_ = st.ps.SetVolume(st.ps.Volume() + delta)
	if st.stream != nil {
		st.stream.SetVolume(float32(st.ps.Volume()) / 100)
	}
	st.syncFromPlayer()
}

// openStream 建流式输出（测试可替换以注入假流验证设备切换/缓冲等参数）。
var openStream = func(cx *core.Scope, dec audio.Decoder, opts audio.StreamOptions) (streamSink, error) {
	return audio.NewStreamPlayerWith(cx, dec, opts)
}

// startStream 为真实音频文件建流式播放器并出流；无文件（demo 虚拟路径）则回退假时钟。
func (st *state) startStream(t storage.Track) {
	st.startStreamAt(t, 0)
}

// startStreamAt 从指定进度起流（R07 ③ 设备切换续播 / 恢复进度）。
func (st *state) startStreamAt(t storage.Track, pos time.Duration) {
	st.stopStream()
	if st.scope == nil {
		return
	}
	if _, err := os.Stat(t.Path); err != nil {
		return // demo 曲目无真实文件，不建流
	}
	dec, err := audio.Open(t.Path)
	if err != nil {
		return
	}
	var opts audio.StreamOptions
	if st.setSvc != nil {
		opts.Device = st.setSvc.String("device", "")
		opts.Latency = bufferLatency(st.setSvc.Int("buffer", 512), dec.SampleRate())
	}
	// 输出流必须归 app 根作用域所有：从行/按钮回调里起播时，避免被切 tab、分离窗口时的视图作用域销毁连带关闭。
	var sp streamSink
	open := func() {
		st.scope.Run(func() { sp, err = openStream(st.scope, dec, opts) })
	}
	open()
	if err != nil && opts.Device != "" {
		// 记忆的设备已不可用（拔出/改名）：回退系统默认设备重建（R07 ②）
		opts.Device = ""
		open()
		if err == nil && st.setSvc != nil {
			st.saveSetting("device", "")
		}
	}
	if err != nil {
		_ = dec.Close()
		return
	}
	st.stream = sp
	st.streamTrackID = t.ID
	st.preloadNextID = 0
	sp.SetGapless(st.gaplessOn())
	sp.SetVolume(float32(st.ps.Volume()) / 100)
	sp.SetMuted(st.ps.Muted())
	if pos > 0 {
		_ = sp.Seek(pos)
		_ = st.ps.Seek(pos)
	}
	if st.playing.GetUntracked() {
		_ = sp.Play()
	}
	st.updateBitInfo(dec.SampleRate(), dec.BitDepth(), dec.Channels())
	st.ensureGaplessNext()
}

// stopStream 关闭当前流。
func (st *state) stopStream() {
	if st.stream != nil {
		st.stream.Close()
		st.stream = nil
		st.streamTrackID = 0
	}
	st.preloadNextID = 0
}

// gaplessOn 读 Gapless 开关（默认开，R06 ②）。
func (st *state) gaplessOn() bool {
	return st.setSvc == nil || st.setSvc.Bool("gapless", true)
}

// bufferLatency 把缓冲帧数换算成输出延迟提示（R07 ③）。
func bufferLatency(frames, sampleRate int) time.Duration {
	if frames <= 0 || sampleRate <= 0 {
		return 0
	}
	return time.Duration(frames) * time.Second / time.Duration(sampleRate)
}

// updateBitInfo 更新设置·音频组显示的输出协商值（R06 ①）。
func (st *state) updateBitInfo(sr, bits, ch int) {
	if st.bitInfo == nil {
		return
	}
	if sr <= 0 {
		st.bitInfo.Set("未输出")
		return
	}
	bp := "bit-perfect 开"
	if st.setSvc != nil && !st.setSvc.Bool("bitPerfect", true) {
		bp = "bit-perfect 关"
	}
	st.bitInfo.Set(fmt.Sprintf("源 %d Hz / %d bit / %d 声道 → 输出 %d Hz / Float32 / %d 声道（%s）", sr, bits, ch, sr, ch, bp))
}

// clearPreload 丢弃尚未使用的 Gapless 下一曲预取。
func (st *state) clearPreload() {
	if st.stream != nil {
		st.stream.ClearNext()
	}
	st.preloadNextID = 0
}

// ensureGaplessNext Gapless 预取：当前曲目播放中预开下一曲解码器喂同一输出流（R06 ②）。采样率/声道不一致时无法同流无缝，留给到点后的普通切歌。
func (st *state) ensureGaplessNext() {
	if st.ps == nil || st.stream == nil || st.preloadNextID != 0 || !st.gaplessOn() {
		return
	}
	if !st.ps.Playing() {
		return
	}
	next, ok := st.ps.PeekNext()
	if !ok || next.Path == "" {
		return
	}
	if _, err := os.Stat(next.Path); err != nil {
		return
	}
	dec, err := audio.Open(next.Path)
	if err != nil {
		return
	}
	if dec.SampleRate() != st.stream.SampleRate() || dec.Channels() != st.stream.Channels() {
		_ = dec.Close()
		return
	}
	nextID := next.ID
	st.preloadNextID = nextID
	st.stream.SetNext(dec, func() { st.onGaplessAdvance(nextID) })
}

// onGaplessAdvance Gapless 无缝切轨回调（预取协程）→ 主线程同步内核与界面，不重建输出流。
func (st *state) onGaplessAdvance(id int64) {
	if st.scope == nil {
		return
	}
	st.scope.Post(func() {
		if st.ps == nil || st.stream == nil || st.preloadNextID != id {
			return
		}
		_ = st.ps.Next()
		if t, ok := st.ps.Current(); ok && t.ID == id {
			st.streamTrackID = id // 流已无缝进入下一曲，阻止 syncFromPlayer 重建流
			st.updateBitInfo(st.stream.SampleRate(), st.stream.BitDepth(), st.stream.Channels())
		}
		st.preloadNextID = 0
		st.elapsed.Set(0)
		st.syncFromPlayer()
		st.ensureGaplessNext()
		publishNowPlaying(st.scope, st)
	})
}

// switchAudioDevice 切换输出设备并从原进度续播（R07 ③）。
func switchAudioDevice(st *state, id string) {
	if st.setSvc != nil {
		st.saveSetting("device", id)
	}
	if st.scope != nil {
		_ = audio.Switch(st.scope, id)
	}
	if st.ps == nil || st.stream == nil {
		return
	}
	t, ok := st.ps.Current()
	if !ok || st.streamTrackID != t.ID {
		return
	}
	pos := seekPos(st)
	st.startStreamAt(t, pos)
}
