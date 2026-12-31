package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"swallowmusic/internal/appmodel"
)

// Shell 是界面层创建的窗口句柄集合，交回 appcore 存入状态。
type Shell struct {
	Main     *desktop.Window
	Mini     *desktop.Window
	Lyric    *desktop.Window
	List     *desktop.Window
	Settings *desktop.Window
	UpdWin   *desktop.Window
}

// Build 创建主窗/歌词窗/列表窗/设置窗/更新弹窗/mini 面板，并按磁吸组合恢复初始几何。
func Build(app *core.Scope, st Model) Shell {
	var mainWin, lyricWin, listWin, settingsWin, updWin, miniWin *desktop.Window

	// 窗口布局：主窗 + 歌词窗（+10 间隙，顶对齐）居中为一组；设置小窗贴主窗右侧 18；mini 面板默认贴右上（macOS 菜单栏下方）。
	vf := visibleFrame(app)
	vw, vh := float64(vf.Size.Width), float64(vf.Size.Height)
	ox, oy := float64(vf.Origin.X), float64(vf.Origin.Y)
	const (
		groupGap = 10.0
		edgeGap  = 12.0
	)
	groupW := appmodel.MainW + groupGap + appmodel.LyricW
	mainX := ox + (vw-groupW)/2
	if mainX < ox+edgeGap {
		mainX = ox + edgeGap
	}
	mainY := oy + (vh-appmodel.MainH)/2
	if mainY < oy+edgeGap {
		mainY = oy + edgeGap
	}
	lyricX := mainX + appmodel.MainW + groupGap
	setX := mainX + appmodel.MainW + 18
	if setX+appmodel.SetW > ox+vw-8 {
		setX = ox + vw - appmodel.SetW - 8
	}
	if setX < ox+8 {
		setX = ox + 8
	}
	miniX := ox + vw - appmodel.MiniW - 16
	if miniX < ox+8 {
		miniX = ox + 8
	}
	frame := func(x, y float64, w, h core.Points) desktop.WindowFrame {
		return desktop.WindowFrame{X: core.Points(x), Y: core.Points(y), Move: true, Width: w, Height: h}
	}

	// 磁吸组合恢复（03 #10）：主窗初始尺寸按 dockGroups 与方位计算。
	st.LoadDock()
	dk := st.DockGroups().GetUntracked()
	initW, initH, _ := st.MainLayoutSizeDir()

	// V1+V2：无边框主窗 420×660，整窗接系统文件拖入。
	mainWin = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "SwallowMusic", Width: initW, Height: initH,
		Frame:       frame(mainX, mainY, initW, initH),
		Key:         "main",
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: appmodel.TitleBarH,
		Constraints: desktop.WindowConstraints{NoResize: true},
	}, func(cx *core.Scope) core.Node { return mainView(cx, st) })
	st.ApplyFrame("main", frame(mainX, mainY, initW, initH))
	if mainWin != nil {
		// 关闭行为口径（R11）：点关闭只隐藏，进程留在菜单栏。
		mainWin.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			switch st.SetSvc().String("closeBehavior", "hide") {
			case "quit":
				app.ExitApp()
			default:
				st.HideRegions() // 区域独立窗一并隐藏，播放继续（R11/03 #10）
			}
		})
	}

	// 歌词秀副窗（独立小窗 300×520，标题栏关闭钮只隐藏）；歌词并入主窗时初始隐藏。
	lyricShown := appmodel.InMainGroup(dk, appmodel.RegionLyric) || appmodel.InLyricListGroup(dk)
	st.LyricOpen().Set(lyricShown)
	lyricWinHidden := !lyricShown || appmodel.InMainGroup(dk, appmodel.RegionLyric) || appmodel.InLyricListGroup(dk)
	lyricWin = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "歌词秀", Width: appmodel.LyricW, Height: appmodel.LyricH,
		Frame:       frame(lyricX, mainY, appmodel.LyricW, appmodel.LyricH),
		Key:         "lyric",
		Hidden:      lyricWinHidden,
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: appmodel.TitleBarH,
		Constraints: desktop.WindowConstraints{MinWidth: 240, MinHeight: 240},
	}, func(cx *core.Scope) core.Node { return lyricView(cx, st) })
	st.ApplyFrame("lyric", frame(lyricX, mainY, appmodel.LyricW, appmodel.LyricH))
	if lyricWin != nil {
		lyricWin.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			lyricWin.Hide()
			st.LyricOpen().Set(false)
		})
	}

	// 列表区域独立窗（03 #10 分离态；默认磁吸在主窗 → 初始隐藏）。
	listHidden := appmodel.InMainGroup(dk, appmodel.RegionList)
	listWin = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "播放列表", Width: appmodel.MainW, Height: appmodel.SoloListH,
		Frame:       frame(mainX, mainY+float64(appmodel.MainH)+16, appmodel.MainW, appmodel.SoloListH),
		Key:         "list",
		Hidden:      listHidden,
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: appmodel.TitleBarH,
		Constraints: desktop.WindowConstraints{MinWidth: 360, MinHeight: 320},
	}, func(cx *core.Scope) core.Node { return listView(cx, st) })
	st.ApplyFrame("list", frame(mainX, mainY+float64(appmodel.MainH)+16, appmodel.MainW, appmodel.SoloListH))
	if listWin != nil {
		listWin.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			listWin.Hide()
			st.SetListOpen(false) // 独立窗关闭=收起列表（F2 正交，03 #10）
		})
	}

	// 设置小窗（R13；独立 560×430，初始隐藏，由标题栏齿轮打开）。
	settingsWin = desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "设置", Width: appmodel.SetW, Height: appmodel.SetH,
		Frame:       frame(setX, mainY, appmodel.SetW, appmodel.SetH),
		Key:         "settings",
		Hidden:      true,
		Transparent: true,
		TitleBar:    desktop.TitleBarHidden, TitleBarHeight: appmodel.TitleBarH,
		Constraints: desktop.WindowConstraints{NoResize: true},
	}, func(cx *core.Scope) core.Node { return settingsView(st) })
	if settingsWin != nil {
		settingsWin.OnClosing(app, func(c *desktop.WindowClosing) { c.Cancel(); settingsWin.Hide() })
	}

	// R22 更新下载独立弹窗（宽 430，高度随内容自适应 FitContent，上限 appmodel.UpdMaxH；初始隐藏；不参与磁吸，关闭=隐藏并取消进行中的检查/下载。rev.8：固定 340 高改为自适应）。
	updX := mainX + float64(appmodel.MainW-appmodel.UpdW)/2
	updY := mainY + 80
	updWin = desktop.OpenPanel(app, desktop.PanelOptions{
		Width: appmodel.UpdW, Height: appmodel.UpdMaxH, FitContent: true,
		Frame:       frame(updX, updY, appmodel.UpdW, appmodel.UpdH),
		Key:         "update",
		Transparent: true,
	}, func(cx *core.Scope) core.Node { return updateView(st) })
	if updWin != nil {
		updWin.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			st.CancelUpdateIO()
			if st.UpdPhase().GetUntracked() == "downloading" {
				st.UpdPhase().Set("found")
			}
			updWin.Hide()
		})
	}

	// V3：mini 面板（Panel 320×204），失焦隐藏。
	miniWin = desktop.OpenPanel(app, desktop.PanelOptions{
		Width: appmodel.MiniW, Height: appmodel.MiniH, HideOnBlur: true, Transparent: true,
		Frame: frame(miniX, oy+8, appmodel.MiniW, appmodel.MiniH),
	}, func(cx *core.Scope) core.Node { return miniView(cx, st) })

	st.SetTrayView(func(cx *core.Scope, m appmodel.TrayModel, kind string) core.Node { return trayShape(cx, m, kind) })
	st.SetShowUpdate(func(auto bool) { showUpdate(st, auto) })
	return Shell{Main: mainWin, Mini: miniWin, Lyric: lyricWin, List: listWin, Settings: settingsWin, UpdWin: updWin}
}

// visibleFrame 取当前显示器可用区域；无显示信息时退回 1440×900 虚拟桌面。
func visibleFrame(cx *core.Scope) core.Bounds {
	vf := cx.Env().Display().VisibleFrame
	if vf.Size.Width <= 0 || vf.Size.Height <= 0 {
		return core.Bounds{Origin: core.Point{X: 0, Y: 0}, Size: core.Size{Width: 1440, Height: 900}}
	}
	return vf
}
