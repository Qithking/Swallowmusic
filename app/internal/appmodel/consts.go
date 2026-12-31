// Package appmodel 存放 appcore 与 ui 共用的常量、演示曲目模型与纯格式化函数。
package appmodel

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// 窗口与面板尺寸（原型 rev.6.5 口径）。
const (
	MainW   = 420
	MainH   = 660
	LyricW  = 300
	LyricH  = 520
	SetW    = 560
	SetH    = 430
	UpdW    = 430 // R22 更新下载独立弹窗（原型 rev.8）：宽固定，高由内容自适应（FitContent）
	UpdH    = 340 // 初始帧高度（FitContent 首帧测量前的占位）
	UpdMaxH = 620 // 自适应高度的上限
	MiniW   = 420
	MiniH   = 146

	FakeTotal = 251 * time.Second // 初始曲目「夜航」时长 4:11
)

// 区域 id（对齐原型 dock.js ORDER）。
const (
	RegionNow   = "now"
	RegionList  = "list"
	RegionLyric = "lyric"
)

// 独立/组合窗口尺寸（合并主窗沿用 420×660；播放区独高=34 标题栏+146 面板+边距）。
const (
	TitleBarH   = 34
	SoloNowH    = 182
	SoloListH   = 520
	DockedWideW = MainW + LyricW // 歌词并入的右列组合总宽 720
)

// 拖窗吸附参数（安全距离阈值 20px / OVERLAP=56 重叠量；分离位移 = SnapDist + 5）。
const (
	SnapDist      = 20
	SnapOverlap   = 56
	DetachSafeGap = SnapDist + 5
	DockGap       = 10           // 并排组（列表|歌词）贴靠间隙
	DetachDist    = SnapDist * 2 // 并排组拆组阈值：被拖开超此间距即解散
)

// R24（rev.9）托盘显示定制：三形态（应用图标 / 当前播放歌曲 / 系统音乐图标）。文本窗最大 120px（V4-2 修订）；超出窗内循环滚动（24px/s，与曲名跑马灯同速）；未播放回退应用图标（G6）；非 macOS 文本形态降级音符图标（G9，系统托盘仅图标尺寸）。
const (
	TrayTextWin     = core.Points(120) // 文本窗宽（V4-2）
	TrayTextPad     = core.Points(12)  // 左右内边距
	TrayTextGap     = 32.0             // 无缝循环首尾间隔（px）
	TrayScrollSpeed = 24.0             // px/s（原型 marquee 同速）
)

// ColListSel 列表选中行底色（与原型 #DCE6F5 对齐；ui 渲染与 appcore 测试断言共用同一来源）。
const ColListSel = 0xDCE6F5

const UpdateRepo = "Qithking/Swallowmusic"
