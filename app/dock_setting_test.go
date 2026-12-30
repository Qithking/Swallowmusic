package main

import (
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/settings"
)

func TestSettingsDockEnabledSwitchAndDefault(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()

	if v, ok := settings.Defaults()["dockEnabled"]; !ok || v != true {
		t.Fatalf("settings.Defaults 应含 dockEnabled=true，得 %v", settings.Defaults()["dockEnabled"])
	}
	if !st.dockMagnetEnabled() || !st.setSvc.Bool("dockEnabled", true) {
		t.Fatal("支持磁吸默认应开启")
	}
	ssurf := app.Surface("id:settings-root")
	if findID(ssurf, "swDockEnabled") == nil {
		t.Fatal("设置·外观下应显示支持磁吸开关 swDockEnabled")
	}
	ssurf.Press("id:swDockEnabled")
	app.Settle()
	if st.dockMagnetEnabled() || st.setSvc.Bool("dockEnabled", true) {
		t.Fatal("点击支持磁吸开关后应关闭并持久化 false")
	}
	ssurf.Press("id:swDockEnabled")
	app.Settle()
	if !st.dockMagnetEnabled() || !st.setSvc.Bool("dockEnabled", false) {
		t.Fatal("再次点击支持磁吸开关后应恢复开启并持久化 true")
	}
}

func TestDockMagnetSwitchOffDisablesButtonsAndSnap(t *testing.T) {
	st, app := newSnapLoopApp(t)
	win := app.Surface("index:0")

	// 主界面磁吸按钮 btnDockNow 已移除；置顶钮 btnPinMain 常显（与磁吸开关无关）
	if findID(win, "btnDockNow") != nil {
		t.Fatal("主界面不应再显示磁吸按钮 btnDockNow")
	}
	if findID(win, "btnPinMain") == nil {
		t.Fatal("主窗标题栏应显示置顶钮 btnPinMain")
	}
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	lsurf := surfaceOf(app, "lyric-root")
	if lsurf == nil {
		t.Fatal("独立歌词窗应可见")
	}
	if findID(lsurf, "btnDockLyric") != nil {
		t.Fatal("歌词窗磁吸钮 btnDockLyric 已移除")
	}
	if findID(lsurf, "btnPinLyric") == nil {
		t.Fatal("歌词窗标题栏应显示置顶钮 btnPinLyric")
	}
	if findID(lsurf, "lqFollow") != nil {
		t.Fatal("歌词窗标题栏不应再显示跟随中 lqFollow")
	}
	if findID(win, "undock-list") == nil {
		t.Fatal("开启态主窗内列表缝应显示分离按钮 undock-list")
	}

	// 关闭开关：按钮全隐藏、现有组合不自动拆动、拖拽与磁吸相关调用全部停用
	gBeforeOff := st.dockGroups.GetUntracked()
	app.Surface("id:settings-root").Press("id:swDockEnabled")
	app.Settle()
	if !reflect.DeepEqual(st.dockGroups.GetUntracked(), gBeforeOff) {
		t.Fatalf("关闭支持磁吸不应自动改变现有组合：前 %v 后 %v", gBeforeOff, st.dockGroups.GetUntracked())
	}
	if findID(win, "undock-list") != nil {
		t.Fatal("关闭后分离按钮 undock-list 不应显示")
	}
	if findID(lsurf, "btnDockLyric") != nil {
		t.Fatal("歌词磁吸钮 btnDockLyric 始终不应显示")
	}
	if findID(lsurf, "btnPinLyric") == nil {
		t.Fatal("关闭磁吸不影响歌词窗置顶钮 btnPinLyric")
	}

	mf := st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: lyricW, Height: lyricH}
	if st.snapRelease("lyric") {
		t.Fatal("关闭后拖拽松手不得磁吸")
	}

	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.applyDock()
	app.Settle()
	ilistSurf := surfaceOf(app, "list-root")
	if ilistSurf == nil || findID(ilistSurf, "btnDockListWin") != nil {
		t.Fatal("独立列表窗磁吸钮 btnDockListWin 已移除")
	}
	if ilistSurf == nil || findID(ilistSurf, "btnPinList") == nil {
		t.Fatal("独立列表窗标题栏应显示置顶钮 btnPinList")
	}
	lyricSurf2 := surfaceOf(app, "lyric-root")
	if lyricSurf2 == nil || findID(lyricSurf2, "btnDockLyric") != nil {
		t.Fatal("独立歌词窗磁吸钮 btnDockLyric 已移除")
	}
	for _, r := range []string{regionNow, regionList, regionLyric} {
		gBefore := st.dockGroups.GetUntracked()
		st.toggleDockRegion(r)
		app.Settle()
		if !reflect.DeepEqual(st.dockGroups.GetUntracked(), gBefore) {
			t.Fatalf("关闭后磁吸相关动作 %s 不应生效：%v → %v", r, gBefore, st.dockGroups.GetUntracked())
		}
	}

	// 重新开启后按钮恢复显示、磁吸恢复可用
	app.Surface("id:settings-root").Press("id:swDockEnabled")
	app.Settle()
	if !st.dockMagnetEnabled() || !st.setSvc.Bool("dockEnabled", false) {
		t.Fatal("重新开启后支持磁吸应为开启并已持久化")
	}
	st.setGroups(defaultGroups())
	st.applyDock()
	app.Settle()
	if findID(win, "undock-list") == nil {
		t.Fatal("重新开启后缝上分离钮应恢复显示")
	}
	if findID(win, "btnDockNow") != nil {
		t.Fatal("主界面磁吸按钮在任何开关状态下都不显示")
	}
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.applyDock()
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: lyricW, Height: lyricH}
	if !st.snapRelease("lyric") {
		t.Fatal("重新开启后拖拽松手磁吸应恢复可用")
	}
}

func TestDockSnapSafeDistance20(t *testing.T) {
	mainF := desktop.WindowFrame{X: 100, Y: 100, Width: 420, Height: 660}
	if s, ok := computeSnap(desktop.WindowFrame{X: 540, Y: 120}, mainF, 300, 520); !ok || s.Edge != "right" {
		t.Fatalf("安全距离改为 20px 后，右缘间距 20px 应命中 right：%+v ok=%v", s, ok)
	}
	if _, ok := computeSnap(desktop.WindowFrame{X: 541, Y: 120}, mainF, 300, 520); ok {
		t.Fatal("安全距离改为 20px 后，右缘间距 21px 不应命中")
	}
	if s, ok := computeSnap(desktop.WindowFrame{X: 200, Y: 780}, mainF, 300, 520); !ok || s.Edge != "bottom" {
		t.Fatalf("下缘间距 20px 应命中 bottom：%+v ok=%v", s, ok)
	}
	if _, ok := computeSnap(desktop.WindowFrame{X: 200, Y: 781}, mainF, 300, 520); ok {
		t.Fatal("下缘间距 21px 不应命中（阈值应为 20px）")
	}
}

func TestDockClickDetachMovesSafeGap25(t *testing.T) {
	newDockedApp := func(t *testing.T) (*state, *nsgotest.App, *nsgotest.Surface) {
		st, app := newSnapLoopApp(t)
		return st, app, app.Surface("index:0")
	}

	t.Run("歌词在主窗左侧：向左水平平移25px到主窗外侧", func(t *testing.T) {
		st, app, win := newDockedApp(t)
		st.listOpen.Set(true)
		st.lyricOpen.Set(true)
		st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "left"})
		st.setGroups([][]string{{regionNow, regionList, regionLyric}})
		st.applyDock()
		app.Settle()
		if findID(win, "undock-lyric-seam") == nil {
			t.Fatal("歌词左列缝分离钮 undock-lyric-seam 应存在")
		}
		mf0 := st.currentFrame("main")
		win.Press("id:undock-lyric-seam")
		app.Settle()

		g := st.dockGroups.GetUntracked()
		if inMainGroup(g, regionLyric) || groupOf(g, regionLyric) < 0 || len(g[groupOf(g, regionLyric)]) != 1 {
			t.Fatalf("点歌词分离钮后歌词应拆为独立组：%v", g)
		}
		mf1 := st.currentFrame("main")
		yf := st.currentFrame("lyric")
		if !st.lyricOpen.GetUntracked() {
			t.Fatal("分离后独立歌词窗应保持可见")
		}
		if mf0.X-yf.X != 25 {
			t.Fatalf("歌词在左应从其当前位置向左平移 25px（20+5）：前 X=%v 后 X=%v", mf0.X, yf.X)
		}
		if mf1.X-(yf.X+yf.Width) != 25 {
			t.Fatalf("分离后歌词右缘与主窗左缘间距应为 25px（安全距离20px外）：yf=%+v mf1=%+v", yf, mf1)
		}
		if yf.Y != mf0.Y {
			t.Fatalf("向左分离只水平平移，Y 不应变化：前 Y=%v 后 Y=%v", mf0.Y, yf.Y)
		}
		if mf1.X+mf1.Width != mf0.X+mf0.Width {
			t.Fatalf("拆左侧歌词后主窗右缘（播放/列表内容）不应左跳：前右缘 %v 后右缘 %v", mf0.X+mf0.Width, mf1.X+mf1.Width)
		}

		// 一次性落位：后续 applyDock 不得把已分离窗口反复摆回
		beforeReapply := st.currentFrame("lyric")
		st.applyDock()
		app.Settle()
		if after := st.currentFrame("lyric"); after.X != beforeReapply.X || after.Y != beforeReapply.Y {
			t.Fatalf("落位只生效一次，后续 applyDock 不应重摆歌词窗：前 %+v 后 %+v", beforeReapply, after)
		}
	})

	t.Run("歌词在主窗右侧：向右移到主窗右侧25px间距处", func(t *testing.T) {
		st, app, win := newDockedApp(t)
		st.listOpen.Set(true)
		st.lyricOpen.Set(true)
		st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "right"})
		st.setGroups([][]string{{regionNow, regionList, regionLyric}})
		st.applyDock()
		app.Settle()
		mf0 := st.currentFrame("main")
		win.Press("id:undock-lyric-seam")
		app.Settle()
		if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
			t.Fatal("点分离钮后歌词不应留在主窗")
		}
		mf1 := st.currentFrame("main")
		yf := st.currentFrame("lyric")
		if yf.X-(mf1.X+mf1.Width) != 25 || yf.Y != mf0.Y {
			t.Fatalf("右侧分离后歌词应在主窗右缘外 25px 且 Y 不变：yf=%+v mf1=%+v mf0=%+v", yf, mf1, mf0)
		}
		if mf1.X != mf0.X {
			t.Fatalf("拆右侧歌词后主窗左缘不应变化：前 %v 后 %v", mf0.X, mf1.X)
		}
	})

	t.Run("列表在上/在下：沿竖向落到主窗外侧25px处且无关歌词窗不动", func(t *testing.T) {
		for _, edge := range []string{"top", "bottom"} {
			st, app, win := newDockedApp(t)
			st.listOpen.Set(true)
			st.lyricOpen.Set(true)
			st.dockEdges.Set(map[string]string{regionList: edge, regionLyric: "bottom"})
			st.setGroups([][]string{{regionNow, regionList}, {regionLyric}})
			st.applyDock()
			app.Settle()
			mf0 := st.currentFrame("main")
			y0 := st.currentFrame("lyric")
			if findID(win, "undock-list") == nil {
				t.Fatalf("edge=%s 列表缝分离钮应存在", edge)
			}
			win.Press("id:undock-list")
			app.Settle()
			if inMainGroup(st.dockGroups.GetUntracked(), regionList) {
				t.Fatalf("edge=%s 点分离后列表不应留在主窗", edge)
			}
			mf1 := st.currentFrame("main")
			lf := st.currentFrame("list")
			if edge == "top" {
				if mf1.Y-(lf.Y+lf.Height) != 25 || lf.X != mf1.X {
					t.Fatalf("列表在上分离后应在主窗上方 25px 处：lf=%+v mf1=%+v", lf, mf1)
				}
				if mf1.Y+mf1.Height != mf0.Y+mf0.Height {
					t.Fatalf("列表在上分离后主窗底缘不应变化：前 %v 后 %v", mf0.Y+mf0.Height, mf1.Y+mf1.Height)
				}
			} else {
				if lf.Y-(mf1.Y+mf1.Height) != 25 || lf.X != mf1.X {
					t.Fatalf("列表在下分离后应在主窗下方 25px 处：lf=%+v mf1=%+v", lf, mf1)
				}
				if mf1.Y != mf0.Y {
					t.Fatalf("列表在下分离后主窗顶缘不应变化：前 %v 后 %v", mf0.Y, mf1.Y)
				}
			}
			if y1 := st.currentFrame("lyric"); y1.X != y0.X || y1.Y != y0.Y {
				t.Fatalf("分离列表不应挪动无关的独立歌词窗：前 %+v 后 %+v", y0, y1)
			}
		}
	})
}
