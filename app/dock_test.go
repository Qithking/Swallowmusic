package main

import (
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/storage"
)

// 磁吸状态机纯函数回归（03 #10/#16 模型）。
func TestDockNormGroups(t *testing.T) {
	// 含 now 的组=主窗组合（成员按 list→lyric 稳定序）置首；now 不重复出现。
	g := normGroups([][]string{{"lyric"}, {"list", "now", "bogus"}})
	if len(g) != 2 || g[0][0] != regionNow {
		t.Fatalf("now 组未置首：%v", g)
	}
	if len(g[0]) != 2 || g[0][1] != regionList {
		t.Fatalf("list 随 now 组并入主窗：%v", g)
	}
	if !inMainGroup(g, regionList) || inMainGroup(g, regionLyric) {
		t.Fatalf("成员归属错：%v", g)
	}
	total := 0
	for _, grp := range g {
		total += len(grp)
	}
	if total != 3 {
		t.Fatalf("去重失败（应 3 区）：%v", g)
	}
	// list/lyric 同组归一保序
	m := normGroups([][]string{{"now", "lyric", "list"}})
	if len(m) != 1 || m[0][1] != regionList || m[0][2] != regionLyric {
		t.Fatalf("合并组应稳定序 list→lyric：%v", m)
	}
	if !inMainGroup(m, regionLyric) || !inMainGroup(m, regionList) {
		t.Fatal("三区磁吸应都在主窗组合")
	}
	// 空输入也必须只有 now
	e := normGroups(nil)
	if len(e) != 1 || len(e[0]) != 1 || e[0][0] != regionNow {
		t.Fatalf("空归一异常：%v", e)
	}
}

// 磁吸规则修正（2026-12-29 用户口径）：歌词只吸附「列表」——
// lyric 与 now 同组而 list 不在该组 = 非法，归一时把 lyric 摘出为独立组；
// [list,lyric] 并排组合合法且统一规范为左列表右歌词的稳定序。
func TestDockNormGroupsLyricNeedsList(t *testing.T) {
	// 非法：now+lyric 一组、list 独立 → lyric 摘出
	g := normGroups([][]string{{regionNow, regionLyric}, {regionList}})
	if inMainGroup(g, regionLyric) {
		t.Fatalf("lyric 不得脱离 list 单独并入 now 组：%v", g)
	}
	if !inMainGroup(g, regionNow) || groupOf(g, regionList) == 0 && len(g[0]) > 1 {
		t.Fatalf("now/list 归属应保持：%v", g)
	}
	if groupOf(g, regionLyric) < 0 {
		t.Fatalf("lyric 不得丢失：%v", g)
	}
	// 合法并排：[now] + [list,lyric]
	p := normGroups([][]string{{regionNow}, {regionList, regionLyric}})
	if len(p) != 2 || len(p[1]) != 2 || p[1][0] != regionList || p[1][1] != regionLyric {
		t.Fatalf("并排组应保留且左列表右歌词：%v", p)
	}
	// 乱序输入也收敛为 list→lyric
	q := normGroups([][]string{{regionNow}, {regionLyric, regionList}})
	if len(q) != 2 || q[1][0] != regionList || q[1][1] != regionLyric {
		t.Fatalf("并排组应规范为 list→lyric：%v", q)
	}
	// 全合并仍合法
	a := normGroups([][]string{{regionNow, regionList, regionLyric}})
	if len(a) != 1 || len(a[0]) != 3 {
		t.Fatalf("三区全合并合法：%v", a)
	}
}

// 磁吸 E2E：默认播放+列表合并（660 高）；now 钮全部磁吸→主窗 720 宽含 lyric-column；
// 再点→三区独立（list-root 窗 + 主窗缩 196 高）；dockGroups 落 ui_state。
func TestDockRegions(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	// 默认 [["now","list"],["lyric"]]：panelList 在主窗；歌词独立；初始歌词窗不显示。
	g := st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionList) || inMainGroup(g, regionLyric) {
		t.Fatalf("默认为：默认组合应为播放+列表合并、歌词独立，得 %v", g)
	}
	if st.lyricOpen.GetUntracked() {
		t.Fatal("初始歌词窗应不显示（lyricOpen=false）")
	}
	if findID(win, "panelList") == nil {
		t.Fatal("默认主窗应含 panelList")
	}
	if findID(win, "lyric-column") != nil {
		t.Fatal("默认主窗不应含 lyric-column")
	}
	if w0, h0 := rootSize(win); w0 != mainW || h0 != mainH {
		t.Fatalf("默认主窗应 420×660，得 %v×%v", w0, h0)
	}

	// now 钮：全部磁吸 → 主窗加宽含歌词列 + 歌词独立窗隐藏。
	win.Press("id:btnDockNow")
	app.Settle()
	if len(st.dockGroups.GetUntracked()) != 1 {
		t.Fatalf("应合并为一组：%v", st.dockGroups.GetUntracked())
	}
	if w0, _ := rootSize(win); w0 != dockedWideW {
		t.Fatalf("三区磁吸主窗应 720 宽，得 %v", w0)
	}
	if findID(win, "lyric-column") == nil {
		t.Fatal("三区磁吸应现 lyric-column 右列（加宽不加高，03 #16）")
	}
	// 合并态歌词独立窗应隐藏（lyricOpen 在 toggle 中控制）。

	// 再点：全部独立 → 主窗只剩播放区（420×196），list-root 独立窗可见。
	win.Press("id:btnDockNow")
	app.Settle()
	if n := len(st.dockGroups.GetUntracked()); n != 3 {
		t.Fatalf("全部独立应为 3 组，得 %d：%v", n, st.dockGroups.GetUntracked())
	}
	if w0, h0 := rootSize(win); w0 != mainW || h0 != soloNowH {
		t.Fatalf("独立播放区应 420×196，得 %v×%v", w0, h0)
	}
	if findID(win, "panelList") != nil {
		t.Fatal("列表已分离，主窗不应含 panelList")
	}
	// 列表独立窗（st.list 表面）应出现且自带标题栏（03 #10）
	found := false
	for _, s := range app.Surfaces() {
		if findID(s, "list-root") != nil {
			found = true
			if findID(s, "barList") == nil {
				t.Fatal("列表独立窗应带自有标题栏")
			}
			break
		}
	}
	if !found {
		t.Fatal("全部独立态应出现列表独立窗")
	}

	// 回到默认合并态验证缝上分离钮：undock-list 分离列表。
	st.setGroups(defaultGroups())
	app.Settle()
	if findID(win, "undock-list") == nil {
		t.Fatal("列表并入态应现缝上分离钮（03 #10）")
	}
	if lf := findID(win, "undock-list"); lf.Frame.Size.Width <= 0 {
		t.Fatal("分离钮应有尺寸")
	}
	win.Press("id:undock-list")
	app.Settle()
	if inMainGroup(st.dockGroups.GetUntracked(), regionList) {
		t.Fatal("点分离钮后列表应回独立窗")
	}
	if _, h0 := rootSize(win); h0 != soloNowH {
		t.Fatalf("分离后主窗应缩至播放区高，得 %v", h0)
	}
	foundList := false
	for _, s := range app.Surfaces() {
		if findID(s, "list-root") != nil {
			foundList = true
			break
		}
	}
	if !foundList {
		t.Fatal("分离后列表独立窗应可见")
	}

	// 持久化 + 重启恢复
	var saved [][]string
	if err := storage.NewUiStateRepo(db).GetInto("dockGroups", &saved); err != nil || len(saved) != 3 {
		t.Fatalf("dockGroups 应持久化为 3 组：%v err=%v", saved, err)
	}

	// 用户规则（2026-12-29）：三区全独立时歌词不得单独吸播放窗——
	// 点 lyric 钮应并入**列表窗组合**；播放+列表同组时才并主窗。
	st.toggleDockRegion(regionLyric)
	app.Settle()
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("now/list 分离时 lyric 不应并入主窗")
	}
	if !inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("lyric 应并入列表窗组合：%v", st.dockGroups.GetUntracked())
	}
	// 再点分离
	st.toggleDockRegion(regionLyric)
	app.Settle()
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) || inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatal("再点应分离回独立窗")
	}
}

// 吸附规则（2026-12-29 用户口径，拖拽路径）：
// · 列表独立窗 → 只吸主窗（并排组拖任一侧视同整组）；
// · 歌词独立窗 → 列表在主窗时吸主窗；列表独立时吸列表窗成并排组；
// · 歌词不得脱离列表单独吸主窗。
func TestDockSnapRulesDrag(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()

	dragNear := func(key, targetKey string) {
		mf := st.currentFrame(targetKey)
		f := desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
		st.frames[key] = f
		st.snapRelease(key)
	}

	// 全独立：歌词拖到列表窗右缘 → 并排组 [list,lyric]
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	dragNear("lyric", "list")
	if !inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("歌词拖近独立列表窗应成并排组：%v", st.dockGroups.GetUntracked())
	}
	// 并排组拖列表近主窗下方 → 整组并入主窗（主窗只接受上下）
	mf := st.currentFrame("main")
	f := desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 20, Width: mainW, Height: soloListH}
	st.frames["list"] = f
	st.snapRelease("list")
	if len(st.dockGroups.GetUntracked()) != 1 {
		t.Fatalf("并排组拖列表近主窗应整组并入：%v", st.dockGroups.GetUntracked())
	}
	// 回全独立；并排后拖歌词近主窗 → 同样整组并入
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	dragNear("lyric", "list")
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 20, Width: lyricW, Height: lyricH}
	st.snapRelease("lyric")
	if len(st.dockGroups.GetUntracked()) != 1 {
		t.Fatalf("并排组拖歌词近主窗应整组并入：%v", st.dockGroups.GetUntracked())
	}
	// 全独立：歌词拖到主窗边 → 不得吸（列表不在主窗）
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	st.snapRelease("lyric")
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("now/list 分离时歌词不得单独吸主窗")
	}
	// 默认态（列表在主窗）：歌词拖到主窗边 → 吸主窗成 a 态
	st.setGroups(defaultGroups())
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	st.snapRelease("lyric")
	if len(st.dockGroups.GetUntracked()) != 1 || !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("列表在主窗时歌词应吸主窗：%v", st.dockGroups.GetUntracked())
	}
}

// 按钮矩阵（与拖拽同规）：磁吸钮/分离钮按当前组合切换语义。
func TestDockButtonMatrix(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()

	// 全独立 → 点歌词钮 → 并排组；再点 → 分离
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	st.toggleDockRegion(regionLyric)
	app.Settle()
	if !inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("全独立点歌词钮应吸列表成并排：%v", st.dockGroups.GetUntracked())
	}
	st.toggleDockRegion(regionLyric)
	app.Settle()
	if inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("并排态点歌词钮应分离：%v", st.dockGroups.GetUntracked())
	}
	// 并排态点列表钮 → 拆出列表回全独立
	st.toggleDockRegion(regionLyric) // 再成并排
	app.Settle()
	st.toggleDockRegion(regionList)
	app.Settle()
	if inLyricListGroup(st.dockGroups.GetUntracked()) || inMainGroup(st.dockGroups.GetUntracked(), regionList) {
		t.Fatalf("并排态点列表钮应拆出列表：%v", st.dockGroups.GetUntracked())
	}
	// 全独立 → 点列表钮 → 并入主窗（默认态）
	st.toggleDockRegion(regionList)
	app.Settle()
	if !inMainGroup(st.dockGroups.GetUntracked(), regionList) || inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("全独立点列表钮应并入主窗：%v", st.dockGroups.GetUntracked())
	}
	// 全合并 → 点列表分离钮 → 拆出列表（歌词随之回独立）
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	app.Settle()
	st.toggleDockRegion(regionList)
	app.Settle()
	if inMainGroup(st.dockGroups.GetUntracked(), regionList) || inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("全合并拆列表后 list/lyric 均不应留主窗：%v", st.dockGroups.GetUntracked())
	}
	// 全合并 → 点歌词分离钮 → 歌词独立、播放+列表保留
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	app.Settle()
	st.toggleDockRegion(regionLyric)
	app.Settle()
	g := st.dockGroups.GetUntracked()
	if inMainGroup(g, regionLyric) || !inMainGroup(g, regionList) {
		t.Fatalf("全合并拆歌词应回默认态：%v", g)
	}
}

// 四形态几何（用户规则 2026-12-29 #19 + 窗口独立口径：磁吸只改尺寸，不挪位置）：
// · e 全独立：主窗 420×196；列表窗 420 宽、位置保持初始；歌词窗位置保持初始；
// · d 并排：主窗 420×196；列表窗加宽 720 含歌词右列、位置不变；歌词窗隐藏；
// · b 默认（播放+列表）：主窗 420×660；
// · a 全合并：主窗 720×660。
func TestDockLayoutForms(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()

	lf0 := st.currentFrame("list")
	y0 := st.currentFrame("lyric")
	mf0 := st.currentFrame("main")

	// e 全独立
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	mf := st.currentFrame("main")
	if mf.Width != mainW || mf.Height != soloNowH {
		t.Fatalf("全独立主窗应 420×196，得 %v×%v", mf.Width, mf.Height)
	}
	lf := st.currentFrame("list")
	if lf.Width != mainW || lf.Height != soloListH {
		t.Fatalf("全独立列表窗应 420×520，得 %v×%v", lf.Width, lf.Height)
	}
	if lf.X != lf0.X || lf.Y != lf0.Y {
		t.Fatalf("全独立列表窗位置应保持初始 %+v，得 %+v", lf0, lf)
	}
	// d 并排：列表窗加宽 720、位置不变；歌词窗隐藏（frames 记录不变）
	st.setGroups([][]string{{regionNow}, {regionList, regionLyric}})
	app.Settle()
	lf = st.currentFrame("list")
	if lf.Width != dockedWideW || lf.Height != soloListH {
		t.Fatalf("并排列表窗应 720×520，得 %v×%v", lf.Width, lf.Height)
	}
	if lf.X != lf0.X || lf.Y != lf0.Y {
		t.Fatalf("e↔d 切换列表窗位置应零挪动：%+v → %+v", lf0, lf)
	}
	y1 := st.currentFrame("lyric")
	if y1.X != y0.X || y1.Y != y0.Y {
		t.Fatalf("e↔d 切换歌词窗应零挪动：%+v → %+v", y0, y1)
	}
	// b 默认
	st.setGroups(defaultGroups())
	app.Settle()
	mf = st.currentFrame("main")
	if mf.Width != mainW || mf.Height != mainH {
		t.Fatalf("默认主窗应 420×660，得 %v×%v", mf.Width, mf.Height)
	}
	if mf.X != mf0.X || mf.Y != mf0.Y {
		t.Fatalf("默认主窗位置应保持：%+v → %+v", mf0, mf)
	}
	// a 全合并
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	app.Settle()
	mf = st.currentFrame("main")
	if mf.Width != dockedWideW || mf.Height != mainH {
		t.Fatalf("全合并主窗应 720×660，得 %v×%v", mf.Width, mf.Height)
	}
}

// 分离/组合切换时歌词窗零挪动（用户口径：歌词窗口不要有任何动作）。
func TestDockLyricNoForcedMove(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()

	// 默认态 → 分离列表：歌词窗不得移动
	y0 := st.currentFrame("lyric")
	st.toggleDockRegion(regionList)
	app.Settle()
	y1 := st.currentFrame("lyric")
	if y1.X != y0.X || y1.Y != y0.Y {
		t.Fatalf("分离列表时歌词窗被牵连移动：%+v → %+v", y0, y1)
	}
	// 全合并 → 拆歌词：歌词窗不得移动
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	app.Settle()
	y2 := st.currentFrame("lyric")
	st.toggleDockRegion(regionLyric)
	app.Settle()
	y3 := st.currentFrame("lyric")
	if y3.X != y2.X || y3.Y != y2.Y {
		t.Fatalf("拆歌词时歌词窗被移动：%+v → %+v", y2, y3)
	}
	// 全独立 → 点歌词钮成并排：歌词窗不得移动
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	y4 := st.currentFrame("lyric")
	st.toggleDockRegion(regionLyric)
	app.Settle()
	y5 := st.currentFrame("lyric")
	if y5.X != y4.X || y5.Y != y4.Y {
		t.Fatalf("点歌词钮成并排时歌词窗被移动：%+v → %+v", y4, y5)
	}
}

// 列表拖近独立歌词窗 → 成并排组（对称吸附路径，用户口径：两窗支持磁吸）。
// #19：吸附后列表窗加宽 720 承载歌词列，歌词独立窗隐藏。
func TestDockListSnapToLyric(t *testing.T) {
	st, app := newSnapLoopApp(t)
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()

	yf := st.currentFrame("lyric")
	// 列表拖到歌词窗右缘 gap=10（远离主窗，只检验列表↔歌词路径）
	dragWindowGesture(t, st, app, "list", yf.X+yf.Width+dockGap, yf.Y, false, nil)
	if !inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("列表拖近歌词窗应成并排组：%v", st.dockGroups.GetUntracked())
	}
	if w := st.currentFrame("list").Width; w != dockedWideW {
		t.Fatalf("并排态列表窗应加宽 720，得 %v", w)
	}
	// 反例：列表拖远 → 不成组
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	dragWindowGesture(t, st, app, "list", 40, 760, false, nil)
	if inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("列表拖远不应成并排组：%v", st.dockGroups.GetUntracked())
	}
}

// 并排双窗分离钮 E2E（用户规则 2026-12-29）：d 态下 list/lyric 独立窗标题栏磁吸钮
// 点击均拆回全独立；e 态点歌词钮吸列表成并排；主窗 btnDockNow d→a→e。
func TestDockPairButtonsE2E(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	surfaceOf := func(rootID string) *nsgotest.Surface {
		for _, s := range app.Surfaces() {
			if findID(s, rootID) != nil {
				return s
			}
		}
		return nil
	}

	// d 态：点列表窗磁吸钮 → 拆出列表
	st.setGroups([][]string{{regionNow}, {regionList, regionLyric}})
	app.Settle()
	if ls := surfaceOf("list-root"); ls == nil {
		t.Fatal("并排态列表窗应可见")
	} else {
		ls.Press("id:btnDockListWin")
		app.Settle()
	}
	if inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("点列表窗钮应拆出列表：%v", st.dockGroups.GetUntracked())
	}

	// d 态：点歌词窗磁吸钮 → 拆出歌词
	st.setGroups([][]string{{regionNow}, {regionList, regionLyric}})
	app.Settle()
	if ys := surfaceOf("lyric-root"); ys == nil {
		t.Fatal("并排态歌词窗应可见")
	} else {
		ys.Press("id:btnDockLyric")
		app.Settle()
	}
	if inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("点歌词窗钮应拆出歌词：%v", st.dockGroups.GetUntracked())
	}

	// e 态：点歌词窗钮 → 吸列表成并排
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	if ys := surfaceOf("lyric-root"); ys != nil {
		ys.Press("id:btnDockLyric")
		app.Settle()
	}
	if !inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("e 态点歌词钮应吸列表：%v", st.dockGroups.GetUntracked())
	}

	// 主窗 btnDockNow：d → a（全合并）→ e（全独立）
	win.Press("id:btnDockNow")
	app.Settle()
	if len(st.dockGroups.GetUntracked()) != 1 {
		t.Fatalf("d 态主窗钮应全合并：%v", st.dockGroups.GetUntracked())
	}
	win.Press("id:btnDockNow")
	app.Settle()
	if len(st.dockGroups.GetUntracked()) != 3 {
		t.Fatalf("a 态主窗钮应全分离：%v", st.dockGroups.GetUntracked())
	}
}

// F2 正交（03 #10）：合并态收起列表 → 主窗缩到播放区高；展开恢复 660。
func TestDockListToggleOrthogonal(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	st.setListOpen(false)
	app.Settle()
	if _, h0 := rootSize(win); h0 != soloNowH {
		t.Fatalf("合并态收起列表主窗应缩至 %v，得 %v", soloNowH, h0)
	}
	st.setListOpen(true)
	app.Settle()
	if _, h0 := rootSize(win); h0 != mainH {
		t.Fatalf("展开应恢复 %v，得 %v", mainH, h0)
	}
}

// rootSize 主窗渲染树尺寸（headless 的 Window.Frame 不可靠，用视图框代替）。
func rootSize(win *nsgotest.Surface) (core.Points, core.Points) {
	v := findID(win, "main-root")
	if v == nil {
		return 0, 0
	}
	return core.Points(v.Frame.Size.Width), core.Points(v.Frame.Size.Height)
}

// findID 按 TestID 找已挂载节点。QueryMounted 而非 Exists/Find：headless 视口
// 不随 SetFrame 扩缩，磁吸加宽后的右列会落在视口外被判「不可见」。
func findID(s *nsgotest.Surface, id string) *nsgotest.View {
	if vs := s.QueryMounted("id:" + id); len(vs) > 0 {
		return vs[0]
	}
	return nil
}

// 吸附纯函数（原型 SNAP=24 / OVERLAP=56 口径）。
func TestComputeSnap(t *testing.T) {
	m := desktop.WindowFrame{X: 100, Y: 100, Width: 420, Height: 660}
	// 右缘外 20px、垂直重叠 520 → 命中 right
	if s, ok := computeSnap(desktop.WindowFrame{X: 540, Y: 120}, m, 300, 520); !ok || s.Edge != "right" {
		t.Fatalf("右缘 20px 应命中 right：%+v ok=%v", s, ok)
	}
	// 右缘外 30px（>SNAP）→ 不命中
	if _, ok := computeSnap(desktop.WindowFrame{X: 550, Y: 120}, m, 300, 520); ok {
		t.Fatal("30px 超出吸附阈值不应命中")
	}
	// 距离够近但垂直重叠不足 56 → 不命中（主窗底 760，被拖顶 710 → 重叠 50）
	if _, ok := computeSnap(desktop.WindowFrame{X: 540, Y: 710}, m, 300, 520); ok {
		t.Fatal("重叠不足不应命中")
	}
	// 下方 20px、水平重叠 300 → bottom
	if s, ok := computeSnap(desktop.WindowFrame{X: 200, Y: 780}, m, 420, 520); !ok || s.Edge != "bottom" {
		t.Fatalf("下缘应命中 bottom：%+v ok=%v", s, ok)
	}
	// 左侧命中（右缘 -210+300=90，距主窗左缘 100 差 10px）
	if s, ok := computeSnap(desktop.WindowFrame{X: -210, Y: 150}, m, 300, 520); !ok || s.Edge != "left" {
		t.Fatalf("左缘应命中 left：%+v ok=%v", s, ok)
	}
	// 上方命中（底边 80，距主窗顶 100 差 20px，水平重叠 320）
	if s, ok := computeSnap(desktop.WindowFrame{X: 120, Y: -440}, m, 420, 520); !ok || s.Edge != "top" {
		t.Fatalf("上缘应命中 top：%+v ok=%v", s, ok)
	}
}

// 拖窗磁吸 E2E（方案 B 接管拖拽）：分离歌词窗 → pan 靠近主窗右缘 → 指示线 + 松手并入。
func TestDockDragSnap(t *testing.T) {
	st, app := newSnapLoopApp(t)
	win := app.Surface("index:0")
	st.lyricOpen.Set(true) // 显示独立歌词窗以拖窗吸附
	st.applyDock()
	app.Settle()
	mf := st.currentFrame("main")

	// 拖歌词贴主窗右缘 gap=20：拖动及停顿过程不得判定，松手后并入
	dragWindowGesture(t, st, app, "lyric", mf.X+mf.Width+20, mf.Y+10, true, func() {
		if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
			t.Fatal("移动/停顿过程中不得判定（释放才判，用户口径）")
		}
	})
	if !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("拖近松手应磁吸并入：%v", st.dockGroups.GetUntracked())
	}
	if w0, _ := rootSize(win); w0 != dockedWideW {
		t.Fatalf("并入后主窗应 720 宽，得 %v", w0)
	}

	// 反例：拆回独立后向右远离拖 → 松手不并入，保持释放位置
	st.toggleDockRegion(regionLyric)
	app.Settle()
	beforeX := st.watchFrame("lyric").X
	dragWindowGesture(t, st, app, "lyric", beforeX+320, st.watchFrame("lyric").Y, false, nil)
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("向右远离拖拽不应并入")
	}
	if nf := st.currentFrame("lyric"); nf.X < beforeX+250 {
		t.Fatalf("远离拖后应停在释放位：beforeX=%v got %+v", beforeX, nf)
	}
}

// 用户规则回归（2026-12-29 真机反馈）：
// ① 分离摆位 90px 明显远离；② 拖列表窗不得带动歌词窗并入；
// ③ 播放与列表不同组时，拖歌词到主窗边不得吸附。
func TestDockUserRules(t *testing.T) {
	st, app := newSnapLoopApp(t)

	// ① 分离列表：列表窗位置保持初始（不重排），只显示。
	lfBefore := st.currentFrame("list")
	st.toggleDockRegion(regionList)
	app.Settle()
	lf := st.currentFrame("list")
	if lf.X != lfBefore.X || lf.Y != lfBefore.Y {
		t.Fatalf("分离列表窗位置应保持 %+v，得 %+v", lfBefore, lf)
	}

	// ② 把列表窗拖到主窗下方 gap20 → 松手并入主窗，歌词窗不受牵连。
	mf := st.currentFrame("main")
	dragWindowGesture(t, st, app, "list", mf.X, mf.Y+mf.Height+20, false, nil)
	g := st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionList) {
		t.Fatalf("列表拖近主窗松手应并入：%v", g)
	}
	if inMainGroup(g, regionLyric) || inLyricListGroup(g) {
		t.Fatalf("列表并入不得带动歌词并入：%v", g)
	}

	// ③ 播放+列表同主窗、歌词独立：拖歌词近主窗 → 允许并主窗成全合并（②）。
	st.setGroups(defaultGroups())
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf2 := st.currentFrame("main")
	// 列表已在主窗：歌词贴主窗右侧（保持原方向）
	dragWindowGesture(t, st, app, "lyric", mf2.X+mf2.Width+15, mf2.Y+10, false, nil)
	if !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("播放+列表同组时歌词拖近应可并入主窗：%v", st.dockGroups.GetUntracked())
	}

	// ③b 全独立：歌词拖到主窗边不得吸附；拖到列表窗边吸附成并排组（③）。
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf3 := st.currentFrame("main")
	dragWindowGesture(t, st, app, "lyric", mf3.X, mf3.Y-lyricH-10, false, nil)
	g = st.dockGroups.GetUntracked()
	if inMainGroup(g, regionLyric) || inLyricListGroup(g) {
		t.Fatalf("全独立时歌词不得单独吸主窗：%v", g)
	}
	// 歌词拖到独立列表窗右侧 → 成并排组（列表窗接受 4 方向）
	lf3 := st.currentFrame("list")
	dragWindowGesture(t, st, app, "lyric", lf3.X+lf3.Width+10, lf3.Y+10, false, nil)
	if !inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("歌词拖近独立列表窗应并入列表组合：%v", st.dockGroups.GetUntracked())
	}
}

// 缝上「分离」钮按原型 .seam：hover 组合外框才淡入（Opacity 0→1），平时不可见。
func TestDockSeamHoverReveal(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	seam := findID(win, "undock-list-seam")
	if seam == nil {
		t.Fatal("默认合并态应有缝上分离钮容器")
	}
	if got := seam.Style.Opacity; got != 0 {
		t.Fatalf("未 hover 时分离钮应透明，得 opacity %v", got)
	}
	win.Hover("id:panelList")
	app.Settle()
	if got := findID(win, "undock-list-seam").Style.Opacity; got != 1 {
		t.Fatalf("hover 后分离钮应显现，得 opacity %v", got)
	}
}

// 分离钮位置：横排（列表段顶边中点）与竖排（歌词列左边缘中点），对齐原型 .seam / .f-body.has-side .seam。
func TestDockSeamPosition(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	app.Settle()

	seg := findID(win, "list-dock-seg")
	listWrap := findID(win, "undock-list-seam")
	listBtn := findID(win, "undock-list")
	if seg == nil || listWrap == nil || listBtn == nil {
		t.Fatal("列表段或横排分离钮缺失")
	}
	if listWrap.Frame.Origin.Y != -9 {
		t.Fatalf("横排分离钮应跨列表段顶边（-9）：got %v", listWrap.Frame.Origin.Y)
	}
	if want := core.Points((seg.Frame.Size.Width - listBtn.Frame.Size.Width) / 2); listBtn.Frame.Origin.X != want {
		t.Fatalf("横排分离钮应水平居中：got X=%v want %v", listBtn.Frame.Origin.X, want)
	}

	col := findID(win, "lyric-column")
	lyricWrap := findID(win, "undock-lyric-seam-seam")
	lyricBtn := findID(win, "undock-lyric-seam")
	if col == nil || lyricWrap == nil || lyricBtn == nil {
		t.Fatal("歌词列或竖排分离钮缺失")
	}
	if lyricWrap.Frame.Origin.X != -9 {
		t.Fatalf("竖排分离钮应跨歌词列左缘（-9）：got %v", lyricWrap.Frame.Origin.X)
	}
	if want := core.Points((col.Frame.Size.Height - lyricBtn.Frame.Size.Height) / 2); lyricBtn.Frame.Origin.Y != want {
		t.Fatalf("竖排分离钮应垂直居中：got Y=%v want %v", lyricBtn.Frame.Origin.Y, want)
	}
}

// 磁吸白名单（用户 2026-12-29 口径 03 #21）：只支持
// ①主+列（b）②主+列+歌（a）③列+歌并排（d）④(列+歌)整组吸主窗（d→a）；
// 严禁出现「主窗只有播放、歌词右列裸贴」（无可见列表的主+歌）；
// 歌词显隐开关只改显隐，绝不擅自触发磁吸。
func TestDockWhitelistNoBareLyricOnMain(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	assertLegal := func(tag string) {
		app.Settle()
		if findID(win, "lyric-column") == nil {
			return
		}
		if findID(win, "list-dock-seg") == nil || !st.listOpen.GetUntracked() {
			t.Fatalf("%s：歌词右列不得脱离可见列表裸贴主窗", tag)
		}
		if w, h := rootSize(win); w != dockedWideW || h != mainH {
			t.Fatalf("%s：歌词并入主窗应为完整三合一 720×660，得 %v×%v", tag, w, h)
		}
	}
	assertFullA := func(tag string) {
		assertLegal(tag)
		g := st.dockGroups.GetUntracked()
		if len(g) != 1 || findID(win, "lyric-column") == nil || findID(win, "list-dock-seg") == nil {
			t.Fatalf("%s：应为完整 ② 全合并形态：g=%v", tag, g)
		}
	}

	// 复现截图根因①：收起列表后开歌词 → 只显示独立歌词窗，不吸进主窗、无裸贴
	st.setGroups(defaultGroups())
	st.lyricOpen.Set(false)
	st.setListOpen(true)
	app.Settle()
	st.setListOpen(false)
	app.Settle()
	toggleLyric(st.scope, st)
	assertLegal("收起列表后开歌词")
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("歌词开关只显示歌词，不得触发磁吸并入主窗：%v", st.dockGroups.GetUntracked())
	}
	st.setListOpen(true)
	assertLegal("展开列表后歌词仍独立")

	// 歌词开关关：a 态点关 → 拆出并隐藏，回到 b（主+列表），再开 → 独立窗显示不擅自吸回
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	assertFullA("setGroups a")
	toggleLyric(st.scope, st)
	assertLegal("a 态关歌词")
	g := st.dockGroups.GetUntracked()
	if inMainGroup(g, regionLyric) || findID(win, "lyric-column") != nil || st.lyricOpen.GetUntracked() {
		t.Fatalf("关歌词后不得残留主窗歌词右列：g=%v lyricOpen=%v", g, st.lyricOpen.GetUntracked())
	}
	if findID(win, "list-dock-seg") == nil || !inMainGroup(g, regionList) {
		t.Fatalf("关歌词后应保留列表磁吸 b：%v", g)
	}
	toggleLyric(st.scope, st)
	assertLegal("b 态再开歌词")
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("再开歌词只显示独立窗，不得自动磁吸：%v", st.dockGroups.GetUntracked())
	}

	// 全合并态收起列表 → 歌词回独立小窗（继续显示、不裸贴主窗），主窗纯播放 182 高
	st.lyricOpen.Set(true)
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	assertFullA("再入 a")
	st.setListOpen(false)
	assertLegal("a 态收起列表")
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("收起列表后歌词不得留在主窗裸贴")
	}
	if _, h := rootSize(win); h != soloNowH {
		t.Fatalf("收起列表主窗应 %v 高，得 %v", soloNowH, h)
	}

	// 绕过 setListOpen 直接把列表标记关掉，再设 a 组 → setGroups 守卫强制展开列表
	st.listOpen.Set(false)
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	assertFullA("setGroups 守卫补列表展开")

	// now 钮在列表收起态做全部磁吸 → 完整 a
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(false)
	st.toggleDockRegion(regionNow)
	assertFullA("now 钮全部磁吸")

	// b 态点歌词磁吸钮 → 磁吸成完整 a（不得无响应）
	st.setGroups(defaultGroups())
	st.lyricOpen.Set(false)
	app.Settle()
	st.toggleDockRegion(regionLyric)
	assertFullA("b 态点歌词磁吸钮")

	// 收起列表后拖拽歌词吸主窗 → 同样补全列表展开成完整 a
	st.setGroups(defaultGroups())
	st.listOpen.Set(true)
	app.Settle()
	st.listOpen.Set(false)
	mf := st.currentFrame("main")
	// 列表已在主窗：歌词贴主窗右侧
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	st.snapRelease("lyric")
	assertFullA("拖歌词吸主窗补列表展开")

	// ① 主+列：拖列表近主窗 → b；③ 列表+歌词并排 → d；④ (列+歌)整组吸主窗 → a
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: mainW, Height: soloListH}
	st.snapRelease("list")
	if !inMainGroup(st.dockGroups.GetUntracked(), regionList) || inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("① 列表吸主窗应为 b：%v", st.dockGroups.GetUntracked())
	}
	assertLegal("① 主+列")

	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	app.Settle()
	st.toggleDockRegion(regionLyric)
	g = st.dockGroups.GetUntracked()
	if !inLyricListGroup(g) || inMainGroup(g, regionLyric) {
		t.Fatalf("③ 列表+歌词应成并排组：%v", g)
	}
	assertLegal("③ 列表+歌词")

	mf = st.currentFrame("main")
	// 并排组整组吸主窗只接受上下：拖到主窗下方
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: dockedWideW, Height: soloListH}
	st.snapRelease("list")
	assertFullA("④ 并排组整组吸主窗")
}

func surfaceOf(app *nsgotest.App, testID string) *nsgotest.Surface {
	for _, s := range app.Surfaces() {
		if findID(s, testID) != nil {
			return s
		}
	}
	return nil
}

func TestDockEdgesWhitelistAndPersistence(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()

	if got := st.edgeOf(regionList); got != "bottom" {
		t.Fatalf("默认 list 方位应为 bottom，得 %s", got)
	}
	for _, e := range []string{"left", "right", "bad"} {
		st.setEdge(regionList, e)
		if got := st.edgeOf(regionList); got != "bottom" {
			t.Fatalf("list 方位不允许 %s，得 %s", e, got)
		}
	}
	st.setEdge(regionList, "top")
	if got := st.edgeOf(regionList); got != "top" {
		t.Fatalf("list 应可设 top，得 %s", got)
	}
	for _, e := range []string{"top", "bottom", "left", "right"} {
		st.setEdge(regionLyric, e)
		if got := st.edgeOf(regionLyric); got != e {
			t.Fatalf("lyric 应允许 %s，得 %s", e, got)
		}
	}
	st.setEdge(regionLyric, "left")
	st.loadDock()
	if st.edgeOf(regionList) != "top" || st.edgeOf(regionLyric) != "left" {
		t.Fatalf("loadDock 应恢复持久化方位：list=%s lyric=%s", st.edgeOf(regionList), st.edgeOf(regionLyric))
	}

	_ = storage.NewUiStateRepo(db).Set("dockEdges", map[string]string{"list": "left", "lyric": "bad", "extra": "top"})
	st.loadDock()
	if st.edgeOf(regionList) != "bottom" || st.edgeOf(regionLyric) != "right" {
		t.Fatalf("脏数据应回落默认方位：list=%s lyric=%s", st.edgeOf(regionList), st.edgeOf(regionLyric))
	}
}

func TestDockFourDirectionLayout(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	st.listOpen.Set(true)
	st.lyricOpen.Set(true)

	for _, tc := range []struct {
		le, ye                         string
		w, h                           core.Points
		lyricX, lyricY, lyricW, lyricH core.Points
	}{
		{"bottom", "right", 720, 660, 420, 0, 300, 660},
		{"bottom", "left", 720, 660, 0, 0, 300, 660},
		{"bottom", "bottom", 420, 1180, 0, 660, 420, 520},
		{"bottom", "top", 420, 1180, 0, 0, 420, 520},
		{"top", "right", 720, 660, 420, 0, 300, 660},
	} {
		st.dockEdges.Set(map[string]string{regionList: tc.le, regionLyric: tc.ye})
		st.setGroups([][]string{{regionNow, regionList, regionLyric}})
		st.applyDock()
		app.Settle()
		if rw, rh := rootSize(win); rw != tc.w || rh != tc.h {
			t.Fatalf("list=%s lyric=%s 主窗根尺寸应 %v×%v，得 %v×%v", tc.le, tc.ye, tc.w, tc.h, rw, rh)
		}
		if fw, fh := st.currentFrame("main").Width, st.currentFrame("main").Height; fw != tc.w || fh != tc.h {
			t.Fatalf("list=%s lyric=%s 原生主窗帧应 %v×%v，得 %v×%v", tc.le, tc.ye, tc.w, tc.h, fw, fh)
		}
		yc := findID(win, "lyric-column")
		if yc == nil || yc.Frame.Origin.X != tc.lyricX || yc.Frame.Origin.Y != tc.lyricY ||
			yc.Frame.Size.Width != tc.lyricW || yc.Frame.Size.Height != tc.lyricH {
			t.Fatalf("list=%s lyric=%s 歌词段位置尺寸不符：%+v", tc.le, tc.ye, yc)
		}
	}

	st.dockEdges.Set(map[string]string{regionList: "top", regionLyric: "right"})
	st.setGroups([][]string{{regionNow, regionList}})
	st.applyDock()
	app.Settle()

	for _, tc := range []struct {
		ye             string
		w, h           core.Points
		lx, ly, yx, yy core.Points
	}{
		{"right", 720, 520, 0, 0, 420, 0},
		{"left", 720, 520, 300, 0, 0, 0},
		{"top", 420, 1040, 0, 520, 0, 0},
		{"bottom", 420, 1040, 0, 0, 0, 520},
	} {
		st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: tc.ye})
		lw, lh, _ := joinSize(core.Points(mainW), core.Points(soloListH), core.Points(lyricW), core.Points(lyricH), tc.ye)
		st.listSize.Set(core.Point{X: lw, Y: lh})
		st.setGroups([][]string{{regionNow}, {regionList, regionLyric}})
		st.applyDock()
		app.Settle()
		lsurf := surfaceOf(app, "list-root")
		if lsurf == nil {
			t.Fatalf("lyric=%s 列表窗不可见", tc.ye)
		}
		lr := findID(lsurf, "list-root")
		lc := findID(lsurf, "list-col")
		yc := findID(lsurf, "lyric-column")
		if lr == nil || lc == nil || yc == nil {
			t.Fatalf("lyric=%s 列表窗缺少列表或歌词段", tc.ye)
		}
		if lr.Frame.Size.Width != tc.w || lr.Frame.Size.Height != tc.h {
			t.Fatalf("lyric=%s 列表窗尺寸应 %v×%v，得 %v×%v", tc.ye, tc.w, tc.h, lr.Frame.Size.Width, lr.Frame.Size.Height)
		}
		if st.currentFrame("list").Width != tc.w || st.currentFrame("list").Height != tc.h {
			t.Fatalf("lyric=%s 列表窗原生帧尺寸不符：%+v", tc.ye, st.currentFrame("list"))
		}
		if lc.Frame.Origin.X != tc.lx || lc.Frame.Origin.Y != tc.ly || yc.Frame.Origin.X != tc.yx || yc.Frame.Origin.Y != tc.yy {
			t.Fatalf("lyric=%s 段位置不符：list=(%v,%v) lyric=(%v,%v)", tc.ye, lc.Frame.Origin.X, lc.Frame.Origin.Y, yc.Frame.Origin.X, yc.Frame.Origin.Y)
		}
	}
}

func TestDockFourDirectionSnapRules(t *testing.T) {
	st, app := newSnapLoopApp(t)

	resetSolo := func() {
		st.listOpen.Set(true)
		st.lyricOpen.Set(true)
		st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
		st.dockEdges.Set(defaultEdges())
		st.applyDock()
		app.Settle()
	}

	resetSolo()
	mf := st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: mainW, Height: soloListH}
	if st.snapRelease("list") {
		t.Fatal("列表贴主窗右侧不应磁吸（主窗只接受上下）")
	}
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y - soloListH - 10, Width: mainW, Height: soloListH}
	if !st.snapRelease("list") {
		t.Fatal("列表贴主窗上方应磁吸")
	}
	app.Settle()
	if st.edgeOf(regionList) != "top" || !inMainGroup(st.dockGroups.GetUntracked(), regionList) {
		t.Fatalf("列表贴上应记录 list.edge=top：edge=%s g=%v", st.edgeOf(regionList), st.dockGroups.GetUntracked())
	}

	listToLyric := func(dx, dy core.Points, wantLyricEdge string, wantW, wantH core.Points) {
		resetSolo()
		yf := st.currentFrame("lyric")
		st.frames["list"] = desktop.WindowFrame{Move: true, X: yf.X + dx, Y: yf.Y + dy, Width: mainW, Height: soloListH}
		if !st.snapRelease("list") {
			t.Fatalf("列表拖向歌词应吸成并排组（dx=%v dy=%v）", dx, dy)
		}
		app.Settle()
		g := st.dockGroups.GetUntracked()
		if !inLyricListGroup(g) || inMainGroup(g, regionList) {
			t.Fatalf("列表+歌词应成独立并排组：%v", g)
		}
		if st.edgeOf(regionLyric) != wantLyricEdge {
			t.Fatalf("列表相对歌词 (dx=%v,dy=%v) 后歌词方位应 %s，得 %s", dx, dy, wantLyricEdge, st.edgeOf(regionLyric))
		}
		if lf := st.currentFrame("list"); lf.Width != wantW || lf.Height != wantH {
			t.Fatalf("并排列表窗尺寸应 %v×%v，得 %v×%v", wantW, wantH, lf.Width, lf.Height)
		}
	}
	listToLyric(lyricW+10, 0, "left", 720, 520)
	listToLyric(-(mainW + 10), 0, "right", 720, 520)
	listToLyric(0, -(soloListH + 10), "bottom", 420, 1040)
	listToLyric(0, lyricH+10, "top", 420, 1040)

	lyricToList := func(dx, dy core.Points, wantEdge string, wantW, wantH core.Points) {
		resetSolo()
		lf := st.currentFrame("list")
		st.frames["lyric"] = desktop.WindowFrame{Move: true, X: lf.X + dx, Y: lf.Y + dy, Width: lyricW, Height: lyricH}
		if !st.snapRelease("lyric") {
			t.Fatalf("歌词拖向列表应吸成并排组（dx=%v dy=%v）", dx, dy)
		}
		app.Settle()
		if st.edgeOf(regionLyric) != wantEdge {
			t.Fatalf("歌词贴列表方位应 %s，得 %s", wantEdge, st.edgeOf(regionLyric))
		}
		if lf := st.currentFrame("list"); lf.Width != wantW || lf.Height != wantH {
			t.Fatalf("并排列表窗尺寸应 %v×%v，得 %v×%v", wantW, wantH, lf.Width, lf.Height)
		}
	}
	lyricToList(-(lyricW + 10), 0, "left", 720, 520)
	lyricToList(mainW+10, 0, "right", 720, 520)
	lyricToList(0, -(lyricH + 10), "top", 420, 1040)
	lyricToList(0, soloListH+10, "bottom", 420, 1040)

	st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "left"})
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.setGroups([][]string{{regionNow}, {regionList, regionLyric}})
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: 720, Height: soloListH}
	st.snapRelease("list")
	app.Settle()
	if !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) || st.edgeOf(regionList) != "bottom" || st.edgeOf(regionLyric) != "left" {
		t.Fatalf("并排组吸主窗应保持组内 lyric 方位：g=%v edges=%v", st.dockGroups.GetUntracked(), st.dockEdges.GetUntracked())
	}
}

func TestDockSeamAboveNeighborStackOrder(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	lastAmongSiblings := func(v *nsgotest.View, label string) {
		if v == nil || v.Parent == nil {
			t.Fatalf("%s 缺少父节点", label)
		}
		p := v.Parent
		if len(p.Children) == 0 || p.Children[len(p.Children)-1] != v {
			t.Fatalf("%s 未排在兄弟堆叠最上层，跨缝分离钮会被后绘制兄弟段遮挡", label)
		}
	}

	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	for _, yEdge := range []string{"left", "right", "top", "bottom"} {
		st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: yEdge})
		st.setGroups([][]string{{regionNow, regionList, regionLyric}})
		st.applyDock()
		app.Settle()
		lastAmongSiblings(findID(win, "lyric-column"), "主窗 lyric="+yEdge)
	}

	st.dockEdges.Set(map[string]string{regionList: "top", regionLyric: "right"})
	st.setGroups([][]string{{regionNow, regionList}})
	st.applyDock()
	app.Settle()
	lastAmongSiblings(findID(win, "list-dock-seg"), "主窗 list=top")

	for _, yEdge := range []string{"left", "top", "right"} {
		st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: yEdge})
		lw, lh, _ := joinSize(core.Points(mainW), core.Points(soloListH), core.Points(lyricW), core.Points(lyricH), yEdge)
		st.listSize.Set(core.Point{X: lw, Y: lh})
		st.setGroups([][]string{{regionNow}, {regionList, regionLyric}})
		st.applyDock()
		app.Settle()
		lsurf := surfaceOf(app, "list-root")
		if lsurf == nil {
			t.Fatal("列表窗不可见")
		}
		lastAmongSiblings(findID(lsurf, "lyric-column"), "列表窗 lyric="+yEdge)
	}
}

func TestWindowResizeByEdge(t *testing.T) {
	st, app := newSnapLoopApp(t)
	st.toggleDockRegion(regionList)
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()

	resizeGesture := func(key, barID, title string, newW, newH core.Points) {
		var surf *nsgotest.Surface
		for _, s := range app.Surfaces() {
			if findID(s, map[string]string{"list": "list-root", "lyric": "lyric-root"}[key]) != nil {
				surf = s
			}
		}
		if surf == nil {
			t.Fatalf("%s 独立窗不可见", key)
		}
		_ = core.MouseButtonHeld(st.windowOf(key).Scope(), core.MouseButtonLeft)
		app.Settle()
		cur := st.watchFrame(key)
		st.lastSeen[key] = cur
		st.dockWatchTick()

		surf.MouseDown(barID, core.MouseButtonLeft)
		app.Settle()
		st.dockWatchTick()

		const steps = 4
		for i := 1; i <= steps; i++ {
			w := cur.Width + (newW-cur.Width)*core.Points(i)/steps
			h := cur.Height + (newH-cur.Height)*core.Points(i)/steps
			x := cur.X - (w - cur.Width) // 模拟拖左边缩放：X 与宽同时变化
			setPlatformFrame(app, title, x, cur.Y, w, h)
			st.dockWatchTick()
		}
		surf.MouseUp(barID, core.MouseButtonLeft)
		app.Settle()
		for i := 0; i < 3; i++ {
			st.dockWatchTick()
		}
		app.Settle()
	}

	gBefore := st.dockGroups.GetUntracked()
	resizeGesture("list", "id:barList", "播放列表", 560, 760)
	if lf := st.currentFrame("list"); lf.Width != 560 || lf.Height != 760 {
		t.Fatalf("拖边缩放后列表窗帧应为 560×760，得 %+v", lf)
	}
	lsurf := surfaceOf(app, "list-root")
	if lr := findID(lsurf, "list-root"); lr == nil || lr.Frame.Size.Width != 560 || lr.Frame.Size.Height != 760 {
		t.Fatalf("列表窗根视图未跟随缩放：%+v", lr)
	}
	if lc := findID(lsurf, "list-col"); lc == nil || lc.Frame.Size.Height < 700 {
		t.Fatalf("列表段未随窗口拉高撑满：%+v", lc)
	}
	if !reflect.DeepEqual(st.dockGroups.GetUntracked(), gBefore) {
		t.Fatalf("拖边缩放不得触发磁吸：g=%v want %v", st.dockGroups.GetUntracked(), gBefore)
	}

	toggleLyric(st.scope, st)
	toggleLyric(st.scope, st)
	app.Settle()
	if lf := st.currentFrame("list"); lf.Width != 560 || lf.Height != 760 {
		t.Fatalf("显隐切换不应重置用户手动调整的列表尺寸：%+v", lf)
	}

	resizeGesture("lyric", "id:barLyric", "歌词秀", 420, 700)
	if lf := st.currentFrame("lyric"); lf.Width != 420 || lf.Height != 700 {
		t.Fatalf("拖边缩放后歌词窗帧应为 420×700，得 %+v", lf)
	}
	ysurf := surfaceOf(app, "lyric-root")
	if yr := findID(ysurf, "lyric-root"); yr == nil || yr.Frame.Size.Width != 420 || yr.Frame.Size.Height != 700 {
		t.Fatalf("歌词窗根视图未跟随缩放：%+v", yr)
	}
	if !reflect.DeepEqual(st.dockGroups.GetUntracked(), gBefore) {
		t.Fatalf("歌词窗拖边缩放不得触发磁吸：g=%v", st.dockGroups.GetUntracked())
	}

	st.toggleDockRegion(regionList)
	st.toggleDockRegion(regionList)
	app.Settle()
	if lf := st.currentFrame("list"); lf.Width != mainW || lf.Height != soloListH {
		t.Fatalf("重新磁吸并分离后列表窗应恢复规范尺寸 %d×%d，得 %+v", mainW, soloListH, lf)
	}
}
