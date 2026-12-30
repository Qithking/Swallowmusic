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

// 2026-12-30 新口径（03 #25）：允许歌词单独与主窗上下磁吸，[now,lyric] 合法且列表不牵连。
func TestDockNormGroupsLyricNeedsList(t *testing.T) {
	g := normGroups([][]string{{regionNow, regionLyric}, {regionList}})
	if !inMainGroup(g, regionLyric) {
		t.Fatalf("歌词允许单独留在 now 组（上下磁吸）：%v", g)
	}
	if !inMainGroup(g, regionNow) || groupOf(g, regionList) <= 0 {
		t.Fatalf("列表应保持独立不牵连：%v", g)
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

// 磁吸组合 E2E：默认播放+列表合并 660 高；全合并 720 宽含歌词列；全拆成三区独立并持久化 ui_state。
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

	if findID(win, "btnDockNow") != nil {
		t.Fatal("主界面磁吸按钮 btnDockNow 已移除，不应挂载")
	}
	pressNow := func() {
		win.Resize(dockedWideW+40, 1000)
		app.Settle()
		st.toggleDockRegion(regionNow)
	}

	// 全合并：主窗加宽含歌词列 + 歌词独立窗隐藏。
	pressNow()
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
	pressNow()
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
	// 主窗单独与歌词：全独立歌词拖到主窗右侧（左右磁吸）→ 不得吸
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	st.snapRelease("lyric")
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("主窗单独与歌词时不支持左右磁吸，歌词贴右侧不得吸")
	}
	// 默认态（列表在主窗）：歌词拖到主窗下方 → 上下吸主窗
	st.setGroups(defaultGroups())
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: lyricW, Height: lyricH}
	st.snapRelease("lyric")
	if len(st.dockGroups.GetUntracked()) != 1 || !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("列表在主窗时歌词贴主窗下方应吸主窗：%v", st.dockGroups.GetUntracked())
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
	// 全合并（歌词左右列）→ 点列表分离钮 → 列表拆出；左右磁吸不能单独存在，歌词也拆出不再单独留主窗（用户 2026-12-30 新口径覆盖旧规则 1）
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	app.Settle()
	st.toggleDockRegion(regionList)
	app.Settle()
	if inMainGroup(st.dockGroups.GetUntracked(), regionList) || inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("全合并拆列表后左右磁吸的歌词不应单独留主窗：%v", st.dockGroups.GetUntracked())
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
	if lf.Width != mainW || lf.Height != mainH-soloNowH {
		t.Fatalf("全独立列表窗高应保持主窗内段高 %d 不重置，得 %v×%v", mainH-soloNowH, lf.Width, lf.Height)
	}
	if lf.X != lf0.X || lf.Y != lf0.Y {
		t.Fatalf("全独立列表窗位置应保持初始 %+v，得 %+v", lf0, lf)
	}
	// d 并排：总宽加歌词宽（720），高度保持列表原高不重置，位置不变
	st.setGroups([][]string{{regionNow}, {regionList, regionLyric}})
	app.Settle()
	lf = st.currentFrame("list")
	if lf.Width != dockedWideW || lf.Height != mainH-soloNowH {
		t.Fatalf("并排列表窗应为 720×(原列表高)，得 %v×%v", lf.Width, lf.Height)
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

// 分离无关窗口与磁吸合并时歌词窗不被牵连挪动；点击分离歌词自身时按当前方向落到安全距离外。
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
	// 全合并 → 拆歌词：按当前磁吸方向落到主窗外侧 25px（安全距离20+5）处
	st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "right"})
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	app.Settle()
	st.toggleDockRegion(regionLyric)
	app.Settle()
	y3 := st.currentFrame("lyric")
	m3 := st.currentFrame("main")
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) || y3.X != m3.X+m3.Width+25 || y3.Y != m3.Y {
		t.Fatalf("拆歌词后应落在主窗右侧 25px 安全间距处：lyric=%+v main=%+v", y3, m3)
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

// 磁吸钮已移除、置顶钮接入；并排双窗缝上分离钮仍可拆出歌词。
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

	// 三窗磁吸钮全部移除
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.setGroups([][]string{{regionNow}, {regionList, regionLyric}})
	app.Settle()
	if findID(win, "btnDockNow") != nil {
		t.Fatal("主界面磁吸按钮 btnDockNow 不应显示")
	}
	ls := surfaceOf("list-root")
	if ls == nil {
		t.Fatal("并排态列表窗应可见")
	}
	if findID(ls, "btnDockListWin") != nil {
		t.Fatal("列表窗磁吸钮 btnDockListWin 已移除")
	}
	if ys := surfaceOf("lyric-root"); ys != nil && findID(ys, "btnDockLyric") != nil {
		t.Fatal("歌词窗磁吸钮 btnDockLyric 已移除")
	}

	// d 态：点并排窗内歌词缝上的分离钮 → 拆出歌词
	if findID(ls, "undock-lyric-seam") == nil {
		t.Fatal("并排窗内应显示歌词分离钮 undock-lyric-seam")
	}
	ls.Press("id:undock-lyric-seam")
	app.Settle()
	if inLyricListGroup(st.dockGroups.GetUntracked()) {
		t.Fatalf("点歌词分离钮应拆出歌词：%v", st.dockGroups.GetUntracked())
	}

	// 各窗置顶钮：点击切换置顶态并下发窗口层级
	if findID(win, "btnPinMain") == nil {
		t.Fatal("主窗应显示 btnPinMain")
	}
	win.Press("id:btnPinMain")
	app.Settle()
	if !st.pinMain.GetUntracked() {
		t.Fatal("点 btnPinMain 后主窗应置顶")
	}
	if !hasWindowLevel(win.Window(), desktop.WindowLevelFloating) {
		t.Fatal("主窗置顶应下发 SetWindowLevel(Floating)")
	}
	win.Press("id:btnPinMain")
	app.Settle()
	if st.pinMain.GetUntracked() || !hasWindowLevel(win.Window(), desktop.WindowLevelNormal) {
		t.Fatal("再次点击应取消置顶并下发 WindowLevelNormal")
	}

	if lsurf := surfaceOf("list-root"); lsurf == nil || findID(lsurf, "btnPinList") == nil {
		t.Fatal("列表窗应显示 btnPinList")
	}
	if yn := surfaceOf("lyric-root"); yn == nil || findID(yn, "btnPinLyric") == nil {
		t.Fatal("歌词窗应显示 btnPinLyric")
	}
}

func hasWindowLevel(reqs []nsgotest.WindowRequest, level core.WindowLevel) bool {
	for _, r := range reqs {
		if r.Action == nsgotest.WindowSetLevel && r.Level == level {
			return true
		}
	}
	return false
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

// 吸附纯函数（安全距离阈值 20 / OVERLAP=56 口径）。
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

	// 主窗只接受上下：拖歌词贴主窗下缘 gap=20，拖动及停顿过程不得判定，松手后上下磁吸并入
	dragWindowGesture(t, st, app, "lyric", mf.X, mf.Y+mf.Height+20, true, func() {
		if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
			t.Fatal("移动/停顿过程中不得判定（释放才判，用户口径）")
		}
	})
	if !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("拖歌词近主窗下缘松手应磁吸并入：%v", st.dockGroups.GetUntracked())
	}
	if w0, _ := rootSize(win); w0 != mainW {
		t.Fatalf("上下磁吸主窗宽应保持原宽 %d，得 %v", mainW, w0)
	}

	// 反例：拆回独立后向右远离拖（超出水平重叠范围）→ 松手不并入，保持释放位置
	st.toggleDockRegion(regionLyric)
	app.Settle()
	beforeX := st.watchFrame("lyric").X
	dragWindowGesture(t, st, app, "lyric", beforeX+700, st.watchFrame("lyric").Y, false, nil)
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("向右远离拖拽不应并入")
	}
	if nf := st.currentFrame("lyric"); nf.X < beforeX+600 {
		t.Fatalf("远离拖后应停在释放位：beforeX=%v got %+v", beforeX, nf)
	}
}

// 用户规则回归：① 点击分离落在当前磁吸方向安全距离外；② 拖列表吸主窗不牵连歌词；③ 上下与并排规则。
func TestDockUserRules(t *testing.T) {
	st, app := newSnapLoopApp(t)

	// ① 点击分离列表：落在主窗下方 25px（20+5）安全间距处，主窗顶不动。
	mfBefore := st.currentFrame("main")
	st.toggleDockRegion(regionList)
	app.Settle()
	lf := st.currentFrame("list")
	mfAfter := st.currentFrame("main")
	if lf.Y-(mfAfter.Y+mfAfter.Height) != 25 || lf.X != mfAfter.X || mfAfter.Y != mfBefore.Y {
		t.Fatalf("分离列表应落在主窗下方 25px 处且主窗顶不动：前主窗 %+v 后主窗 %+v 列表 %+v", mfBefore, mfAfter, lf)
	}

	// ② 把列表窗拖到主窗下方 gap12（小于 20px 阈值）→ 松手并入主窗，歌词窗不受牵连。
	mf := st.currentFrame("main")
	dragWindowGesture(t, st, app, "list", mf.X, mf.Y+mf.Height+12, false, nil)
	g := st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionList) {
		t.Fatalf("列表拖近主窗松手应并入：%v", g)
	}
	if inMainGroup(g, regionLyric) || inLyricListGroup(g) {
		t.Fatalf("列表并入不得带动歌词并入：%v", g)
	}

	// ③ 播放+列表同主窗、歌词独立：歌词拖主窗下方上下磁吸并入。
	st.setGroups(defaultGroups())
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf2 := st.currentFrame("main")
	dragWindowGesture(t, st, app, "lyric", mf2.X, mf2.Y+mf2.Height+15, false, nil)
	if !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("歌词拖主窗下方应可上下磁吸并入：%v", st.dockGroups.GetUntracked())
	}

	// ③b 全独立（新规则）：歌词可单独上下吸主窗且列表不动；再拆回后拖列表右侧成并排组。
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf3 := st.currentFrame("main")
	lfBefore3 := st.currentFrame("list")
	dragWindowGesture(t, st, app, "lyric", mf3.X, mf3.Y-lyricH-10, false, nil)
	g = st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionLyric) || inMainGroup(g, regionList) || st.edgeOf(regionLyric) != "top" {
		t.Fatalf("全独立时歌词应可单独贴主窗上方磁吸且列表不牵连：g=%v edge=%s", g, st.edgeOf(regionLyric))
	}
	if lfAfter := st.currentFrame("list"); lfAfter.X != lfBefore3.X || lfAfter.Y != lfBefore3.Y {
		t.Fatalf("歌词单独吸主窗时列表窗位置不得改变：%+v → %+v", lfBefore3, lfAfter)
	}
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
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

// 03 #25（2026-12-30）：歌词可单独与主窗上下磁吸、列表不受牵连、主窗只接受上下、歌词开关只改显隐。
func TestDockWhitelistNoBareLyricOnMain(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	// 收起列表后开歌词：只显示独立歌词窗，不自动磁吸
	st.setGroups(defaultGroups())
	st.lyricOpen.Set(false)
	st.setListOpen(true)
	app.Settle()
	st.setListOpen(false)
	app.Settle()
	toggleLyric(st.scope, st)
	app.Settle()
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("歌词开关只显示歌词，不得触发磁吸并入主窗：%v", st.dockGroups.GetUntracked())
	}
	if findID(win, "lyric-column") != nil {
		t.Fatal("独立歌词窗显示时主窗不应有歌词段")
	}

	// 歌词单独贴主窗下方磁吸（列表收起 listOpen=false 也不强制展开、列表不被拉进主窗）
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	st.setListOpen(false)
	app.Settle()
	mf := st.currentFrame("main")
	lfBefore := st.currentFrame("list")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: lyricW, Height: lyricH}
	if !st.snapRelease("lyric") {
		t.Fatal("歌词单独贴主窗下方应可磁吸")
	}
	app.Settle()
	g := st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionLyric) || inMainGroup(g, regionList) {
		t.Fatalf("歌词应单独入主窗、列表保持原组：%v", g)
	}
	if st.listOpen.GetUntracked() {
		t.Fatal("歌词单独吸主窗不得强制展开列表 listOpen")
	}
	if lf := st.currentFrame("list"); lf.X != lfBefore.X || lf.Y != lfBefore.Y {
		t.Fatalf("歌词单独吸主窗时列表窗位置不得变：%+v → %+v", lfBefore, lf)
	}
	if findID(win, "lyric-column") == nil || findID(win, "list-dock-seg") != nil {
		t.Fatalf("列表收起时主窗应只显示标题栏+播放+歌词段：listSeg=%v", findID(win, "list-dock-seg") != nil)
	}

	// 展开/收起独立列表显隐不拆动主窗内单独磁吸的歌词
	st.setListOpen(true)
	app.Settle()
	if !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) || findID(win, "lyric-column") == nil {
		t.Fatalf("展开独立列表后歌词应仍在主窗：%v", st.dockGroups.GetUntracked())
	}
	st.setListOpen(false)
	app.Settle()
	if !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("收起列表不得拆走主窗内单独磁吸的歌词")
	}

	// 歌词开关关：拆出并隐藏；再开只显示独立窗不自动吸回
	toggleLyric(st.scope, st)
	app.Settle()
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) || st.lyricOpen.GetUntracked() || findID(win, "lyric-column") != nil {
		t.Fatal("关歌词应拆出并隐藏、不残留主窗歌词段")
	}
	toggleLyric(st.scope, st)
	app.Settle()
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("再开歌词只显示独立窗，不得自动磁吸")
	}

	// 主窗单独与歌词只支持上下：歌词贴主窗右侧不吸
	st.listOpen.Set(true)
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	if st.snapRelease("lyric") {
		t.Fatal("主窗单独与歌词只支持上下磁吸，歌词贴主窗右侧不应吸")
	}

	// ③ 列表+歌词并排 → d；④ 并排组整组上下吸主窗 → 并入主窗
	st.toggleDockRegion(regionLyric)
	g = st.dockGroups.GetUntracked()
	if !inLyricListGroup(g) || inMainGroup(g, regionLyric) {
		t.Fatalf("③ 列表+歌词应成并排组：%v", g)
	}
	mf = st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: dockedWideW, Height: soloListH}
	if !st.snapRelease("list") || !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("④ 并排组上下吸主窗应整组并入：%v", st.dockGroups.GetUntracked())
	}

	// 全量合并入口仍成一组（保留内部组合切换逻辑）
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.toggleDockRegion(regionNow)
	app.Settle()
	if len(st.dockGroups.GetUntracked()) != 1 || findID(win, "lyric-column") == nil || findID(win, "list-dock-seg") == nil {
		t.Fatalf("全量合并应成完整合并形态：%v", st.dockGroups.GetUntracked())
	}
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
	// 方位存取只校验方位字符串合法性（四方向均为合法布局值）；左右能否存在由吸附判定与自动分离守卫负责
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	for _, e := range []string{"top", "bottom", "left", "right"} {
		st.setEdge(regionList, e)
		if got := st.edgeOf(regionList); got != e {
			t.Fatalf("list 合法方位 %s 应可存储，得 %s", e, got)
		}
	}
	st.setEdge(regionList, "bottom")
	st.setEdge(regionList, "bad")
	if got := st.edgeOf(regionList); got != "bottom" {
		t.Fatalf("非法方位 bad 不应写入，list 应保持 bottom，得 %s", got)
	}
	st.setEdge(regionList, "top")
	if got := st.edgeOf(regionList); got != "top" {
		t.Fatalf("list 应可设 top，得 %s", got)
	}
	// 主窗非单独（已并入歌词）：list 也可左右贴主窗
	st.setGroups([][]string{{regionNow, regionLyric}, {regionList}})
	for _, e := range []string{"left", "right"} {
		st.setEdge(regionList, e)
		if got := st.edgeOf(regionList); got != e {
			t.Fatalf("主窗非单独时 list 方位应允许 %s，得 %s", e, got)
		}
	}
	// 恢复主窗单独验证持久化恢复与脏数据回落
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.setEdge(regionList, "top")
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

	_ = storage.NewUiStateRepo(db).Set("dockEdges", map[string]string{"list": "bad", "lyric": "bad", "extra": "top"})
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
		st.setSegSizeOnly(regionNow, core.Point{X: mainW, Y: soloNowH - titleBarH})
		st.setSegSizeOnly(regionList, core.Point{X: mainW, Y: mainH - soloNowH})
		st.setSegSizeOnly(regionLyric, core.Point{X: lyricW, Y: lyricH})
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
		st.setSegSizeOnly(regionList, core.Point{X: mainW, Y: soloListH})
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
		// 歌词宿主移离主窗吸附带：避免前置步骤上移主窗后测试坐标同时压入主窗左右边界
		mfHost := st.currentFrame("main")
		st.markAppMove("lyric", desktop.WindowFrame{X: mfHost.X + 2000, Y: mfHost.Y + 600, Width: lyricW, Height: lyricH})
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
		st.setSegSizeOnly(regionList, core.Point{X: mainW, Y: soloListH})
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
	if lf := st.currentFrame("list"); lf.Width != mainW || lf.Height != 760 {
		t.Fatalf("重新磁吸并分离后列表高度应保留手调的 760 不重置，得 %+v", lf)
	}
}

func TestDockMergeExtensionAndTitleBarRules(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	// ③ 标题栏恒在主窗最上方：list.edge=top（列表在上播放区在下）时顺序为 标题栏 → 列表 → 播放
	st.listOpen.Set(true)
	st.dockEdges.Set(map[string]string{regionList: "top", regionLyric: "right"})
	st.setGroups([][]string{{regionNow, regionList}, {regionLyric}})
	st.applyDock()
	app.Settle()
	tb := findID(win, "titlebar")
	lseg := findID(win, "list-dock-seg")
	pcol := findID(win, "main-col")
	if tb == nil || lseg == nil || pcol == nil {
		t.Fatal("主窗应含标题栏、列表段、播放段")
	}
	if tb.Frame.Origin.Y > 1 || tb.Frame.Size.Height != titleBarH {
		t.Fatalf("标题栏应在主窗最顶部高 %d，得 %+v", titleBarH, tb.Frame)
	}
	if lseg.Parent != pcol.Parent {
		t.Fatal("列表段与播放段应在同一 body 容器下")
	}
	if lseg.Frame.Origin.Y >= pcol.Frame.Origin.Y {
		t.Fatalf("列表在上时列表段应在播放段上方：listY=%v playY=%v", lseg.Frame.Origin.Y, pcol.Frame.Origin.Y)
	}
	root := findID(win, "main-root")
	bodyRoot := lseg
	for bodyRoot.Parent != nil && bodyRoot.Parent != root {
		bodyRoot = bodyRoot.Parent
	}
	if bodyRoot.Frame.Origin.Y <= tb.Frame.Origin.Y {
		t.Fatalf("统一标题栏应在 body（列表）上方：titleY=%v bodyY=%v", tb.Frame.Origin.Y, bodyRoot.Frame.Origin.Y)
	}

	// ② 列表高度不重置：独立列表手动调高到 700，吸主窗下方 → 主窗高 = 原高+700、宽不变、列表段高 700
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	st.setSegSizeOnly(regionList, core.Point{X: mainW, Y: 700})
	st.applyDock()
	app.Settle()
	mfBefore := st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mfBefore.X, Y: mfBefore.Y + mfBefore.Height + 10, Width: mainW, Height: 700}
	if !st.snapRelease("list") {
		t.Fatal("列表贴主窗下方应磁吸")
	}
	app.Settle()
	mfAfter := st.currentFrame("main")
	if mfAfter.Height != mfBefore.Height+700 || mfAfter.Width != mfBefore.Width {
		t.Fatalf("上下磁吸主窗高应为原高+列表高（%v），宽不变（%v），得 %v×%v", mfBefore.Height+700, mfBefore.Width, mfAfter.Width, mfAfter.Height)
	}
	if mfAfter.Y != mfBefore.Y {
		t.Fatalf("贴下方磁吸主窗 Y 不应变：%v → %v", mfBefore.Y, mfAfter.Y)
	}
	if ls := findID(win, "list-dock-seg"); ls == nil || ls.Frame.Size.Height != 700 {
		t.Fatalf("主窗内列表段高度应保留 700 不重置：%+v", ls)
	}

	// ④ 列表贴主窗上方磁吸：主窗向上扩展（Y 减小 ΔH，底边 Y+H 不动）
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	st.setSegSizeOnly(regionList, core.Point{X: mainW, Y: 600})
	st.applyDock()
	app.Settle()
	mf0 := st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf0.X, Y: mf0.Y - 600 - 10, Width: mainW, Height: 600}
	if !st.snapRelease("list") {
		t.Fatal("列表贴主窗上方应磁吸")
	}
	app.Settle()
	mf1 := st.currentFrame("main")
	if mf1.Height != mf0.Height+600 || mf1.Y != mf0.Y-600 || mf1.X != mf0.X {
		t.Fatalf("贴上磁吸应向上扩展 Y-=ΔH：前 %+v 后 %+v", mf0, mf1)
	}

	// ④② 歌词贴列表右侧磁吸：列表窗高不变、宽 += 歌词当前宽（340），列表位置 X/Y 不动
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.setSegSizeOnly(regionList, core.Point{X: 420, Y: 700})
	st.setSegSizeOnly(regionLyric, core.Point{X: 340, Y: 640})
	st.applyDock()
	// 列表窗移离主窗，避免歌词同时命中主窗优先吸主窗（歌词贴主窗四方向均可吸后需隔离干扰）
	st.markAppMove("list", desktop.WindowFrame{X: mf0.X - 1000, Y: mf0.Y, Width: 420, Height: 700})
	app.Settle()
	lf0 := st.currentFrame("list")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: lf0.X + lf0.Width + 10, Y: lf0.Y, Width: 340, Height: 640}
	if !st.snapRelease("lyric") {
		t.Fatal("歌词贴列表右侧应磁吸成并排组")
	}
	app.Settle()
	lf1 := st.currentFrame("list")
	if lf1.X != lf0.X || lf1.Y != lf0.Y || lf1.Height != lf0.Height || lf1.Width != lf0.Width+340 {
		t.Fatalf("左右磁吸应只在横向扩展、高不变：前 %+v 后 %+v", lf0, lf1)
	}
	lsurf := surfaceOf(app, "list-root")
	if yc := findID(lsurf, "lyric-column"); yc == nil || yc.Frame.Size.Width != 340 {
		t.Fatalf("并排歌词段宽应保留歌词原宽 340 不重置：%+v", yc)
	}

	// ④② 歌词贴列表上方磁吸：列表窗 X 不变、向上扩展 Y-=ΔH、宽保持原宽，列表内容屏幕位置不动
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.setSegSizeOnly(regionList, core.Point{X: 420, Y: 700})
	st.setSegSizeOnly(regionLyric, core.Point{X: 340, Y: 640})
	// 把列表窗移到远离主窗的位置避免同时命中主窗
	st.markAppMove("list", desktop.WindowFrame{X: lf0.X, Y: mf0.Y + 900, Width: 420, Height: 700})
	app.Settle()
	lfA := st.currentFrame("list")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: lfA.X, Y: lfA.Y - 640 - 10, Width: 340, Height: 640}
	if !st.snapRelease("lyric") {
		t.Fatal("歌词贴列表上方应磁吸成并排组")
	}
	app.Settle()
	lfB := st.currentFrame("list")
	if lfB.Width != lfA.Width || lfB.Height != lfA.Height+640 || lfB.X != lfA.X || lfB.Y != lfA.Y-640 {
		t.Fatalf("上下磁吸列表窗应宽不变、向上扩展 Y-=歌词高：前 %+v 后 %+v", lfA, lfB)
	}
	// 列表段在列表窗内的 y 偏移为歌词段高（640）→ 屏幕上列表原位置 = lfB.Y + 640 == lfA.Y 不动
	if lfB.Y+640 != lfA.Y {
		t.Fatalf("宿主列表屏幕位置应保持不动：原 %v 现 %v", lfA.Y, lfB.Y+640)
	}
}

// 歌词贴主窗支持四方向磁吸（含列表在主窗时作侧列、主窗单独时也可左右吸）；
// 列表贴主窗仍只接受上下。
func TestDockLyricSnapMainHorizontalWhenListIn(t *testing.T) {
	st, app := newSnapLoopApp(t)

	// ① 列表在主窗（默认态 [now,list]+[lyric]）：歌词贴主窗右侧 → 磁吸作右列，edge=right
	st.setGroups(defaultGroups())
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf := st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	if !st.snapRelease("lyric") {
		t.Fatal("列表在主窗时歌词贴主窗右侧应磁吸")
	}
	app.Settle()
	g := st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionLyric) || !inMainGroup(g, regionList) {
		t.Fatalf("歌词应并入主窗且列表仍在主窗：%v", g)
	}
	if st.edgeOf(regionLyric) != "right" {
		t.Fatalf("歌词贴右侧应记录 edge=right，得 %s", st.edgeOf(regionLyric))
	}

	// ② 列表在主窗：歌词贴主窗左侧 → 磁吸作左列，edge=left
	st.setGroups(defaultGroups())
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X - lyricW - 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	if !st.snapRelease("lyric") {
		t.Fatal("列表在主窗时歌词贴主窗左侧应磁吸")
	}
	app.Settle()
	if st.edgeOf(regionLyric) != "left" {
		t.Fatalf("歌词贴左侧应记录 edge=left，得 %s", st.edgeOf(regionLyric))
	}

	// ③ 主窗单独（列表独立）→ 歌词贴主窗右侧不得吸（主窗与歌词左右磁吸不能单独使用）
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	if st.snapRelease("lyric") {
		t.Fatal("主窗与歌词左右磁吸不能单独使用：歌词贴主窗右侧不应吸")
	}
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatalf("歌词不应单独左右磁吸入主窗：g=%v", st.dockGroups.GetUntracked())
	}
	// ③b 上下仍可吸
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.applyDock()
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: lyricW, Height: lyricH}
	if !st.snapRelease("lyric") {
		t.Fatal("主窗单独时歌词贴主窗下方仍应可上下磁吸")
	}
	app.Settle()
	if !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) || st.edgeOf(regionLyric) != "bottom" {
		t.Fatalf("歌词应单独吸主窗下方：g=%v edge=%s", st.dockGroups.GetUntracked(), st.edgeOf(regionLyric))
	}
	// ③c 列表贴主窗左右仍不吸（列表贴主窗只上下规则不变）
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: mainW, Height: mainH}
	if st.snapRelease("list") {
		t.Fatal("列表贴主窗右侧不应磁吸（列表贴主窗只接受上下）")
	}

	// ④ 拖主窗贴独立歌词（列表在主窗）右侧 → 也应磁吸（snapAtMainRelease 同规）
	st.setGroups(defaultGroups())
	st.lyricOpen.Set(true)
	st.applyDock()
	app.Settle()
	yf := st.currentFrame("lyric")
	// 主窗移到歌词左侧，使歌词贴主窗右缘 gap=10（computeSnap 以歌词为 drag、主窗为宿主）
	mainX := yf.X - mainW - 10
	setPlatformFrame(app, "SwallowMusic", mainX, yf.Y, mainW, mainH)
	st.frames["main"] = desktop.WindowFrame{X: mainX, Y: yf.Y, Width: mainW, Height: mainH, Move: true}
	st.dockWatchTick()
	hit, ok := st.snapAtMainRelease()
	if !ok || hit.Host != regionNow || hit.Region != regionLyric {
		t.Fatalf("拖主窗贴独立歌词（列表在主窗）右侧应命中磁吸：hit=%+v ok=%v", hit, ok)
	}
}

// 需求（用户 2026-12-30 确认）：歌词合并进主窗口后，主窗口标题栏不能覆盖到歌词——
// 标题栏只在播放（+列表）组合上方，与歌词段区域不重叠。
func TestDockTitleBarNotCoverLyric(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	overlap := func(a, b core.Bounds) bool {
		dx := min(a.Origin.X+a.Size.Width, b.Origin.X+b.Size.Width) - max(a.Origin.X, b.Origin.X)
		dy := min(a.Origin.Y+a.Size.Height, b.Origin.Y+b.Size.Height) - max(a.Origin.Y, b.Origin.Y)
		return dx > 2 && dy > 2
	}

	listInGroups := [][]string{{regionNow, regionList, regionLyric}}
	listOutGroups := [][]string{{regionNow, regionLyric}, {regionList}}
	for _, lc := range []struct {
		name   string
		groups [][]string
		lEdge  string
		listIn bool
	}{
		{"listIn_bottom", listInGroups, "bottom", true},
		{"listIn_top", listInGroups, "top", true},
		{"listOut_bottom", listOutGroups, "bottom", false},
	} {
		for _, yEdge := range []string{"left", "right", "top", "bottom"} {
			if !lc.listIn && (yEdge == "left" || yEdge == "right") {
				continue // 两方单独左右磁吸由自动分离守卫拆出，标题栏布局只测合法保留组合
			}
			lc := lc
			yEdge := yEdge
			app.Post(func() {
				st.listOpen.Set(true)
				st.lyricOpen.Set(true)
				st.dockEdges.Set(map[string]string{regionList: lc.lEdge, regionLyric: yEdge})
				st.setGroups(lc.groups)
				st.applyDock()
			})
			app.Settle()

			root := findID(win, "main-root")
			tb := findID(win, "titlebar")
			yseg := findLyricSeg(win)
			if root == nil || tb == nil || yseg == nil {
				t.Fatalf("%s/%s: 主窗应含 main-root、titlebar、歌词段", lc.name, yEdge)
			}
			if overlap(tb.Bounds(), yseg.Bounds()) {
				t.Errorf("%s/%s: 标题栏覆盖到歌词：title=%+v lyric=%+v", lc.name, yEdge, tb.Bounds(), yseg.Bounds())
			}
			// 左右方位时，标题栏宽不应延伸到歌词列上方（小于主窗总宽）
			if (yEdge == "left" || yEdge == "right") && tb.Bounds().Size.Width >= root.Bounds().Size.Width-2 {
				t.Errorf("%s/%s: 歌词在侧列时标题栏不应铺满全宽：titleW=%v rootW=%v", lc.name, yEdge, tb.Bounds().Size.Width, root.Bounds().Size.Width)
			}
		}
	}
}

// 主窗与歌词左右磁吸不能单独使用（用户 2026-12-30 澄清）：
// 主窗有列表时歌词可左右磁吸作侧列；列表被分离/收起后，歌词不得继续单独与主窗左右磁吸，应拆开；上下磁吸不受影响。
func TestDockLyricSideNeedsListGuard(t *testing.T) {
	st, app := newSnapLoopApp(t)

	// ① 用户截图路径：合并态（列表+歌词在主窗，歌词右列）→ 点缝上分离钮把列表分离出去 → 歌词也应拆出，不与主窗左右磁吸
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "right"})
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	st.applyDock()
	app.Settle()
	win := app.Surface("index:0")
	yBeforePress := st.currentFrame("lyric")
	mBeforePress := st.currentFrame("main")
	win.Press("id:undock-list")
	app.Settle()
	g := st.dockGroups.GetUntracked()
	if inMainGroup(g, regionList) {
		t.Fatal("点分离钮后列表应已拆出主窗")
	}
	if inMainGroup(g, regionLyric) {
		t.Fatalf("列表分离后主窗与歌词不应继续左右磁吸在一起：g=%v", g)
	}
	if !st.lyricOpen.GetUntracked() {
		t.Fatal("被拆出的歌词应作为独立窗保持可见")
	}
	lyricIdx := groupOf(g, regionLyric)
	if lyricIdx < 0 || len(g[lyricIdx]) != 1 {
		t.Fatalf("歌词应自动分离为独立组 [lyric]，而非留在主窗：g=%v", g)
	}
	// 标准原位分离：歌词回到其存储 Frame 的 X/Y（不被强摆到主窗旁 sepGap），主窗原点不挪
	yf := st.currentFrame("lyric")
	mf := st.currentFrame("main")
	if yf.X != yBeforePress.X || yf.Y != yBeforePress.Y {
		t.Fatalf("自动分离不得强摆歌词窗 X/Y：前 %+v 后 %+v", yBeforePress, yf)
	}
	if mf.X != mBeforePress.X || mf.Y != mBeforePress.Y {
		t.Fatalf("分离后主窗原点 X/Y 不得挪动：前 %+v 后 %+v", mBeforePress, mf)
	}

	// ② 歌词上下磁吸主窗时分离列表 → 允许保留在主窗（#25 上下磁吸）
	st.setListOpen(true)
	st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "bottom"})
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	st.applyDock()
	app.Settle()
	st.detachRegion(regionList)
	app.Settle()
	g = st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionLyric) || st.edgeOf(regionLyric) != "bottom" {
		t.Fatalf("歌词上下磁吸时分离列表不应拆走歌词：g=%v edge=%s", g, st.edgeOf(regionLyric))
	}

	// ③ 收起列表（setListOpen(false)）导致主窗只剩左右磁吸的歌词 → 守卫同样拆开歌词
	st.listOpen.Set(true)
	st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "left"})
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	app.Settle()
	st.setListOpen(false)
	app.Settle()
	g = st.dockGroups.GetUntracked()
	if inMainGroup(g, regionLyric) {
		t.Fatalf("列表收起后主窗与歌词左右磁吸不应保留：g=%v", g)
	}
}

// findLyricSeg 返回主窗内歌词段节点（lyricColumn 根，TestID=lyric-column）。
func findLyricSeg(s *nsgotest.Surface) *nsgotest.View {
	return findID(s, "lyric-column")
}

// 用户 2026-12-30 明确：主窗与歌词为上下布局时列表左右磁吸过来 → 主窗沿列表方向扩展，
// 原播放+上下歌词保持原位置/原宽度不动，歌词绝不横跨列表宽度。
func TestDockListSideDoesNotStretchStackedLyric(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	// 初始：主窗＝播放区 + 下方歌词（上下布局），列表独立。
	app.Post(func() {
		st.listOpen.Set(true)
		st.lyricOpen.Set(true)
		st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "bottom"})
		st.setGroups([][]string{{regionNow, regionLyric}, {regionList}})
		st.applyDock()
	})
	app.Settle()
	pcol0 := findID(win, "main-col")
	yseg0 := findLyricSeg(win)
	if pcol0 == nil || yseg0 == nil {
		t.Fatal("初始主窗应含播放段与下方歌词段")
	}
	pb0, yb0 := pcol0.Bounds(), yseg0.Bounds()
	if yb0.Origin.Y < pb0.Origin.Y+pb0.Size.Height-2 {
		t.Fatalf("初始应为播放上歌词下：play=%+v lyric=%+v", pb0, yb0)
	}
	mf0 := st.currentFrame("main")

	// 列表贴主窗右侧磁吸。
	app.Post(func() {
		mf := st.currentFrame("main")
		st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: mainW, Height: soloListH}
		st.snapRelease("list")
	})
	app.Settle()

	pcol := findID(win, "main-col")
	lseg := findID(win, "list-dock-seg")
	yseg := findLyricSeg(win)
	root := findID(win, "main-root")
	if pcol == nil || lseg == nil || yseg == nil || root == nil {
		t.Fatal("磁吸后主窗应含播放段、列表段、歌词段")
	}
	pb, lb, yb := pcol.Bounds(), lseg.Bounds(), yseg.Bounds()
	mf1 := st.currentFrame("main")

	// 主窗向右扩展：X/Y 不动，宽度 = 原宽 + 列表宽。
	if mf1.X != mf0.X || mf1.Y != mf0.Y || mf1.Width != mf0.Width+lb.Size.Width {
		t.Fatalf("主窗应只向右扩展宽度且位置不动：前 %+v 后 %+v (列表宽 %v)", mf0, mf1, lb.Size.Width)
	}
	// 播放段位置/尺寸不变；歌词仍在播放段下方。
	if pb.Origin.X != pb0.Origin.X || pb.Origin.Y != pb0.Origin.Y || pb.Size.Width != pb0.Size.Width {
		t.Errorf("播放段应保持原位不动：前 %+v 后 %+v", pb0, pb)
	}
	if yb.Origin.Y < pb.Origin.Y+pb.Size.Height-2 {
		t.Errorf("歌词仍应在播放段下方（上下布局）：play=%+v lyric=%+v", pb, yb)
	}
	// 列表在右列（播放右侧），歌词不横跨列表：歌词右边界不超过播放列右边界，且歌词与列表矩形不相交。
	if lb.Origin.X < pb.Origin.X+pb.Size.Width-2 {
		t.Errorf("列表段应在播放列右侧：list=%+v play=%+v", lb, pb)
	}
	if yb.Origin.X+yb.Size.Width > pb.Origin.X+pb.Size.Width+2 {
		t.Errorf("歌词宽不应横跨超出播放列宽度：lyric=%+v play=%+v", yb, pb)
	}
	overlapX := min(yb.Origin.X+yb.Size.Width, lb.Origin.X+lb.Size.Width) - max(yb.Origin.X, lb.Origin.X)
	overlapY := min(yb.Origin.Y+yb.Size.Height, lb.Origin.Y+lb.Size.Height) - max(yb.Origin.Y, lb.Origin.Y)
	if overlapX > 2 && overlapY > 2 {
		t.Errorf("歌词段不应与列表段重叠：lyric=%+v list=%+v", yb, lb)
	}
	if rw, rh := root.Bounds().Size.Width, root.Bounds().Size.Height; rw != mf1.Width || rh != mf1.Height {
		t.Errorf("主窗根尺寸应与窗口尺寸一致：root=%vx%v frame=%vx%v", rw, rh, mf1.Width, mf1.Height)
	}
}

// 截图场景回归：主窗已合并歌词（播放区在上、歌词在下，列表独立）时，列表贴主窗左/右可左右磁吸进主窗；
// 主窗单独使用时列表贴主窗仍只接受上下。
func TestDockListSnapMainHorizontalWhenLyricIn(t *testing.T) {
	st, app := newSnapLoopApp(t)

	// ① 列表贴主窗右侧（截图场景：主窗含歌词、列表独立在右）→ 左右磁吸进主窗
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "bottom"})
	st.setGroups([][]string{{regionNow, regionLyric}, {regionList}})
	st.applyDock()
	app.Settle()
	mf0 := st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf0.X + mf0.Width + 10, Y: mf0.Y + 40, Width: mainW, Height: soloListH}
	if !st.snapRelease("list") {
		t.Fatal("主窗含歌词（非单独）时列表贴主窗右侧应可磁吸")
	}
	app.Settle()
	if !inMainGroup(st.dockGroups.GetUntracked(), regionList) || st.edgeOf(regionList) != "right" {
		t.Fatalf("列表应并入主窗且 edge=right：g=%v edge=%s", st.dockGroups.GetUntracked(), st.edgeOf(regionList))
	}
	mf1 := st.currentFrame("main")
	if mf1.X != mf0.X || mf1.Y != mf0.Y {
		t.Fatalf("被动主窗位置不应变化：前 %+v 后 %+v", mf0, mf1)
	}
	if mf1.Width <= mf0.Width {
		t.Fatalf("列表吸右侧后主窗宽应扩展：前 %v 后 %v", mf0.Width, mf1.Width)
	}

	// ② 列表贴主窗左侧 → 磁吸作左列 edge=left
	st.listOpen.Set(true)
	st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "bottom"})
	st.setGroups([][]string{{regionNow, regionLyric}, {regionList}})
	st.applyDock()
	app.Settle()
	mf := st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X - mainW - 10, Y: mf.Y, Width: mainW, Height: soloListH}
	if !st.snapRelease("list") {
		t.Fatal("主窗含歌词时列表贴主窗左侧应可磁吸")
	}
	app.Settle()
	if st.edgeOf(regionList) != "left" {
		t.Fatalf("列表贴左侧应记录 edge=left，得 %s", st.edgeOf(regionList))
	}

	// ③ 反例：主窗单独（列表、歌词均独立）→ 列表贴主窗右侧不得吸，上下仍可吸
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.listOpen.Set(true)
	st.applyDock()
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: mainW, Height: soloListH}
	st.snapRelease("list")
	if inMainGroup(st.dockGroups.GetUntracked(), regionList) {
		t.Fatal("主窗单独时列表贴主窗右侧不应磁吸进主窗")
	}
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: mainW, Height: soloListH}
	if !st.snapRelease("list") {
		t.Fatal("主窗单独时列表贴主窗下方仍应可磁吸")
	}

	// ④ 拖主窗贴独立列表右侧（主窗含歌词非单独）→ snapAtMainRelease 同规命中
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.dockEdges.Set(map[string]string{regionList: "bottom", regionLyric: "bottom"})
	st.setGroups([][]string{{regionNow, regionLyric}, {regionList}})
	st.applyDock()
	app.Settle()
	lf := st.currentFrame("list")
	mainX := lf.X - mf.Width - 10
	setPlatformFrame(app, "SwallowMusic", mainX, lf.Y, mf.Width, mf.Height)
	st.frames["main"] = desktop.WindowFrame{X: mainX, Y: lf.Y, Width: mf.Width, Height: mf.Height, Move: true}
	st.dockWatchTick()
	hit, ok := st.snapAtMainRelease()
	if !ok || hit.Region != regionList || hit.Host != regionNow {
		t.Fatalf("主窗非单独时拖主窗贴列表右侧应命中：hit=%+v ok=%v", hit, ok)
	}
}

// 两方单独左右磁吸不允许存在→自动原位分离；拖拽不支持左右时不吸且零其它操作。
func TestDockSoloSidePairAutoDetachAndNoSnap(t *testing.T) {
	st, app := newSnapLoopApp(t)
	win := app.Surface("index:0")

	// ① 截图路径：三方 list:right 分离歌词 → 列表自动拆为独立窗（非回落 bottom 留主窗），独立歌词窗不动
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.dockEdges.Set(map[string]string{regionList: "right", regionLyric: "right"})
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	st.applyDock()
	app.Settle()
	if st.soloMainSideRegion() != "" {
		t.Fatal("三方组合合法侧列不应触发自动分离")
	}
	yBefore := st.currentFrame("lyric")
	mBefore := st.currentFrame("main")
	st.detachRegion(regionLyric)
	app.Settle()
	g := st.dockGroups.GetUntracked()
	if inMainGroup(g, regionList) || findID(win, "list-dock-seg") != nil {
		t.Fatalf("分离歌词后残留的列表左右两方组合应自动分离，不得留在主窗：g=%v", g)
	}
	li := groupOf(g, regionList)
	if li < 0 || len(g[li]) != 1 {
		t.Fatalf("自动分离后列表应为独立单组 [list]：g=%v", g)
	}
	if st.dockEdges.GetUntracked()[regionList] != "right" {
		t.Fatalf("自动分离不应改写存储方位为 bottom：%v", st.dockEdges.GetUntracked())
	}
	yAfter := st.currentFrame("lyric")
	mAfter := st.currentFrame("main")
	if yAfter.X != yBefore.X || yAfter.Y != yBefore.Y {
		t.Fatalf("列表自动分离不得挪动独立歌词窗位置：前 %+v 后 %+v", yBefore, yAfter)
	}
	if mAfter.X != mBefore.X || mAfter.Y != mBefore.Y {
		t.Fatalf("列表自动分离后主窗原点 X/Y 不得补偿挪动：前 %+v 后 %+v", mBefore, mAfter)
	}

	// ② 直接出现 [now,list] 左/右两方磁吸组合时立即自动分离列表
	for _, e := range []string{"left", "right"} {
		st.listOpen.Set(true)
		st.dockEdges.Set(map[string]string{regionList: e, regionLyric: "bottom"})
		st.setGroups([][]string{{regionNow, regionList}, {regionLyric}})
		app.Settle()
		g = st.dockGroups.GetUntracked()
		if inMainGroup(g, regionList) || findID(win, "list-dock-seg") != nil {
			t.Fatalf("list=%s 两方单独左右组合不应存在：g=%v", e, g)
		}
	}

	type snapState struct {
		groups [][]string
		edges  map[string]string
		sizes  map[string]core.Point
		lOpen  bool
		yOpen  bool
		frames map[string]desktop.WindowFrame
		winF   map[string]desktop.WindowFrame
	}
	take := func() snapState {
		sg := st.dockGroups.GetUntracked()
		gCopy := make([][]string, len(sg))
		for i, grp := range sg {
			gCopy[i] = append([]string(nil), grp...)
		}
		eCopy := map[string]string{}
		for k, v := range st.dockEdges.GetUntracked() {
			eCopy[k] = v
		}
		sCopy := map[string]core.Point{}
		for k, v := range st.segSizes.GetUntracked() {
			sCopy[k] = v
		}
		fCopy := map[string]desktop.WindowFrame{}
		wfCopy := map[string]desktop.WindowFrame{}
		for _, k := range []string{"main", "list", "lyric"} {
			fCopy[k] = st.currentFrame(k)
			if w := st.windowOf(k); w != nil {
				wfCopy[k] = w.Frame()
			}
		}
		return snapState{gCopy, eCopy, sCopy, st.listOpen.GetUntracked(), st.lyricOpen.GetUntracked(), fCopy, wfCopy}
	}
	assertNoSnap := func(label, key string) {
		before := take()
		if st.snapRelease(key) {
			t.Fatalf("%s：不支持左右磁吸应返回 false", label)
		}
		if after := take(); !reflect.DeepEqual(before, after) {
			t.Fatalf("%s：不吸时不应有任何其它操作：前 %+v 后 %+v", label, before, after)
		}
	}

	// ③ 主窗单独：列表贴左/右不吸，且不因旁边另有独立窗而改吸其它窗口
	st.listOpen.Set(true)
	st.lyricOpen.Set(true)
	st.dockEdges.Set(defaultEdges())
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.applyDock()
	app.Settle()
	mf := st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: mainW, Height: soloListH}
	lf := st.currentFrame("list")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: lf.X + lf.Width + 10, Y: lf.Y, Width: lyricW, Height: lyricH}
	assertNoSnap("列表贴主窗右侧且紧邻歌词窗时不改吸歌词", "list")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X - mainW - 10, Y: mf.Y, Width: mainW, Height: soloListH}
	assertNoSnap("列表贴主窗左侧", "list")

	// ④ 主窗单独：歌词贴右不吸，也不改吸下方的独立列表窗
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	yf := st.currentFrame("lyric")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: yf.X, Y: yf.Y + lyricH + 10, Width: mainW, Height: soloListH}
	assertNoSnap("歌词贴主窗右侧且下方紧邻列表窗时不改吸列表", "lyric")

	// ⑤ 拖主窗自身贴列表右侧不吸，也不改吸主窗下方的歌词窗
	st.frames["list"] = desktop.WindowFrame{Move: true, X: 2000, Y: 500, Width: mainW, Height: soloListH}
	mfx := core.Points(2000) - mainW - 10
	st.frames["main"] = desktop.WindowFrame{Move: true, X: mfx, Y: 500, Width: mainW, Height: mf.Height}
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mfx, Y: 500 + mf.Height + 10, Width: lyricW, Height: lyricH}
	assertNoSnap("拖主窗贴列表右侧且下方紧邻歌词窗时不改吸歌词", "main")

	// ⑥ 列表收起时左右歌词贴主窗同样不吸且零操作
	st.setGroups(defaultGroups())
	st.setListOpen(false)
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["lyric"] = desktop.WindowFrame{Move: true, X: mf.X + mf.Width + 10, Y: mf.Y, Width: lyricW, Height: lyricH}
	assertNoSnap("列表收起时歌词贴主窗右侧", "lyric")

	// ⑦ 上下磁吸不受上述拒绝影响
	st.listOpen.Set(true)
	st.dockEdges.Set(defaultEdges())
	st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
	st.applyDock()
	app.Settle()
	mf = st.currentFrame("main")
	st.frames["list"] = desktop.WindowFrame{Move: true, X: mf.X, Y: mf.Y + mf.Height + 10, Width: mainW, Height: soloListH}
	if !st.snapRelease("list") {
		t.Fatal("不支持的左右被拒绝后，列表上下贴主窗仍应正常磁吸")
	}
}
