package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// setPlatformFrame 模拟 OS 原生拖动后平台报告的窗口几何（只改平台读回，不写 st.frames）。
func setPlatformFrame(app *nsgotest.App, title string, x, y, w, h core.Points) {
	mv := reflect.ValueOf(app).MethodByName("SetWindowEnvironment")
	cbType := mv.Type().In(1)
	cb := reflect.MakeFunc(cbType, func(args []reflect.Value) []reflect.Value {
		wf := args[0].Elem().FieldByName("WindowFrame")
		setP := func(name string, v core.Points) {
			fv := wf.FieldByName(name)
			fv.Set(reflect.ValueOf(v).Convert(fv.Type()))
		}
		setP("X", x)
		setP("Y", y)
		setP("Width", w)
		setP("Height", h)
		wf.FieldByName("Move").SetBool(true)
		return nil
	})
	mv.Call([]reflect.Value{reflect.ValueOf(title), cb})
}

func newSnapLoopApp(t *testing.T) (*state, *nsgotest.App) {
	t.Helper()
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	return st, app
}

// dragWindowGesture 按真实用户手势驱动窗口拖拽：标题栏按下左键 → 平台原生几何分步移动 →
// （可选）松手前停顿检查 → 松开左键 → 观察器步进。松手后给足步进，不因测试时序偏袒新旧实现。
func dragWindowGesture(t *testing.T, st *state, app *nsgotest.App, key string, targetX, targetY core.Points, pauseBeforeRelease bool, onPaused func()) {
	t.Helper()
	barByKey := map[string][3]string{
		"main":  {"main-root", "titlebar", "SwallowMusic"},
		"list":  {"list-root", "barList", "播放列表"},
		"lyric": {"lyric-root", "barLyric", "歌词秀"},
	}[key]
	barID, title := barByKey[1], barByKey[2]
	w := st.windowOf(key)
	_ = core.MouseButtonHeld(w.Scope(), core.MouseButtonLeft) // 惰性开启平台按键追踪
	app.Settle()

	var surf *nsgotest.Surface
	for _, s := range app.Surfaces() {
		if findID(s, barByKey[0]) != nil {
			surf = s
			break
		}
	}
	if surf == nil {
		t.Fatalf("%s 独立窗不可见，无法模拟拖拽", key)
	}

	cur := st.watchFrame(key)
	width, height := cur.Width, cur.Height
	if width == 0 {
		width = mainW
	}
	if height == 0 {
		height = soloListH
	}
	x0, y0 := cur.X, cur.Y
	setPlatformFrame(app, title, x0, y0, width, height)
	st.frames[key] = desktop.WindowFrame{X: x0, Y: y0, Width: width, Height: height, Move: true}
	st.dockWatchTick()

	surf.MouseDown(barID, core.MouseButtonLeft)
	app.Settle()
	st.dockWatchTick()

	const steps = 5
	for i := 1; i <= steps; i++ {
		x := x0 + (targetX-x0)*core.Points(i)/steps
		y := y0 + (targetY-y0)*core.Points(i)/steps
		setPlatformFrame(app, title, x, y, width, height)
		st.dockWatchTick()
	}
	if pauseBeforeRelease {
		for i := 0; i < 5; i++ {
			st.dockWatchTick()
		}
		if onPaused != nil {
			onPaused()
		}
	}

	surf.MouseUp(barID, core.MouseButtonLeft)
	app.Settle()
	for i := 0; i < 4; i++ {
		st.dockWatchTick()
	}
	app.Settle()
}

// S1（H1）：主窗挪动位置后，列表拖贴主窗新位置 → ① 主+列 磁吸成功。
func TestDockDragListToMovedMain(t *testing.T) {
	st, app := newSnapLoopApp(t)
	st.toggleDockRegion(regionList) // 分离列表为独立窗
	app.Settle()

	// 用户把主窗拖到 (100,100) 放定（平台几何在 100,100）
	setPlatformFrame(app, "SwallowMusic", 100, 100, mainW, soloNowH)
	// 主窗只接受上下磁吸：列表拖到主窗下方
	dragWindowGesture(t, st, app, "list", 100, 100+soloNowH+15, false, nil)

	g := st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionList) || inMainGroup(g, regionLyric) {
		t.Fatalf("列表贴已移动主窗新位置应磁吸为 ① 主+列：groups=%v", g)
	}
}

// S2（H2）：分离列表后立刻快速拖去贴主窗并松手（不等待 1s）→ ① 主+列 磁吸成功。
func TestDockDragQuickSnapAfterDetach(t *testing.T) {
	st, app := newSnapLoopApp(t)
	st.toggleDockRegion(regionList) // 触发 markAppMove
	app.Settle()

	mf := st.currentFrame("main")
	dragWindowGesture(t, st, app, "list", mf.X, mf.Y+mf.Height+12, false, nil)

	if !inMainGroup(st.dockGroups.GetUntracked(), regionList) {
		t.Fatalf("分离后快速拖列表贴主窗应磁吸（不被免疫窗吞掉）：groups=%v", st.dockGroups.GetUntracked())
	}
}

// S3（H3）：拖主窗去贴已放好的独立列表窗 → ① 主+列 磁吸成功（列表并入主窗）。
func TestDockDragMainToList(t *testing.T) {
	st, app := newSnapLoopApp(t)
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	setPlatformFrame(app, "播放列表", 600, 200, mainW, soloListH)
	st.frames["list"] = desktop.WindowFrame{X: 600, Y: 200, Width: mainW, Height: soloListH, Move: true}
	st.dockWatchTick()

	// 主窗下缘拖到列表上缘外 15px（主窗只接受上下磁吸）
	dragWindowGesture(t, st, app, "main", 600, 200-soloNowH-15, false, nil)
	g := st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionList) || inMainGroup(g, regionLyric) {
		t.Fatalf("拖主窗贴独立列表窗松手应磁吸为 ① 主+列：groups=%v", g)
	}
}

// S4（H4）：720 宽并排窗右缘贴主窗左缘 → ④ 整组并入主窗（完整 a）。
func TestDockDragPairedRightEdgeToMainLeft(t *testing.T) {
	st, app := newSnapLoopApp(t)
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.setGroups([][]string{{regionNow}, {regionList, regionLyric}})
	app.Settle()
	mf := st.currentFrame("main")
	setPlatformFrame(app, "SwallowMusic", mf.X, mf.Y, mf.Width, mf.Height)
	// 并排组整组吸主窗只接受上下：拖到主窗下方
	dragWindowGesture(t, st, app, "list", mf.X, mf.Y+mf.Height+15, false, nil)

	g := st.dockGroups.GetUntracked()
	if len(g) != 1 || !inMainGroup(g, regionList) || !inMainGroup(g, regionLyric) {
		t.Fatalf("720 宽并排窗右缘贴主窗左缘应整组磁吸为 a：groups=%v", g)
	}
}

// S5（H5）：按住拖列表贴到主窗旁但未松手，中途停顿多拍不得提前磁吸；松手后才磁吸（释放才判、过程零干预）。
func TestDockDragNoSnapBeforeRelease(t *testing.T) {
	st, app := newSnapLoopApp(t)
	st.toggleDockRegion(regionList) // 列表独立
	app.Settle()
	mf := st.currentFrame("main")
	dragWindowGesture(t, st, app, "list", mf.X, mf.Y+mf.Height+15, true, func() {
		if inMainGroup(st.dockGroups.GetUntracked(), regionList) {
			t.Fatalf("未松手仅停顿就提前磁吸了：groups=%v", st.dockGroups.GetUntracked())
		}
	})

	if !inMainGroup(st.dockGroups.GetUntracked(), regionList) {
		t.Fatalf("松手后列表贴主窗应磁吸：groups=%v", st.dockGroups.GetUntracked())
	}
}

// TestDockDragTimerLoop 验证真实 AfterFunc(120ms) 定时器驱动链路（不手动调 dockWatchTick）。
func TestDockDragTimerLoop(t *testing.T) {
	st, app := newSnapLoopApp(t)
	st.toggleDockRegion(regionList) // 分离列表为独立窗
	app.Settle()
	app.Advance(150 * time.Millisecond)

	ls := func() *nsgotest.Surface {
		for _, s := range app.Surfaces() {
			if findID(s, "list-root") != nil {
				return s
			}
		}
		return nil
	}()
	if ls == nil {
		t.Fatal("列表独立窗应可见")
	}

	mf := st.currentFrame("main")
	start := st.currentFrame("list")
	ls.MouseDown("id:barList", core.MouseButtonLeft)
	app.Settle()
	targetY := mf.Y + mf.Height + 16
	for i := 1; i <= 4; i++ {
		x := start.X + (mf.X-start.X)*core.Points(i)/4
		y := start.Y + (targetY-start.Y)*core.Points(i)/4
		setPlatformFrame(app, "播放列表", x, y, mainW, soloListH)
		app.Advance(130 * time.Millisecond) // 由 watchDock 的 AfterFunc 自动跑 dockWatchTick
	}
	if inMainGroup(st.dockGroups.GetUntracked(), regionList) {
		t.Fatal("定时器循环下未松手不得提前磁吸")
	}
	ls.MouseUp("id:barList", core.MouseButtonLeft)
	app.Settle()
	app.Advance(130 * time.Millisecond)
	app.Settle()
	if !inMainGroup(st.dockGroups.GetUntracked(), regionList) {
		t.Fatalf("定时器自动循环下松手后应磁吸列表：%v", st.dockGroups.GetUntracked())
	}
}
