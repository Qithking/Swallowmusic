package appcore

import (
	"context"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"swallowmusic/internal/appmodel"
	"swallowmusic/internal/audio"
	"swallowmusic/internal/hotkey"
	"swallowmusic/internal/library"
	"swallowmusic/internal/player"
	"swallowmusic/internal/settings"
	"swallowmusic/internal/sleep"
	"swallowmusic/internal/storage"
	"swallowmusic/internal/theme"
	"swallowmusic/internal/update"
	"time"
)

// miniKey 切换 mini 面板的全局快捷键（R16 默认表 showMiniPanel）。
const miniKey = "ctrl+alt+space"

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

	trayView     func(cx *core.Scope, m appmodel.TrayModel, kind string) core.Node // 由 ui.Build 注入托盘视图
	showUpdateFn func(auto bool)                                                   // 由 ui.Build 注入更新弹窗开关
}
