package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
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

// 磁吸 E2E：默认播放+列表合并（660 高）；now 钮全部磁吸→主窗 720 宽含 lyric-column；
// 再点→三区独立（list-root 窗 + 主窗缩 196 高）；dockGroups 落 ui_state。
func TestDockRegions(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()

	// 默认 [["now","list"],["lyric"]]：panelList 在主窗；歌词独立。
	g := st.dockGroups.GetUntracked()
	if !inMainGroup(g, regionList) || inMainGroup(g, regionLyric) {
		t.Fatalf("默认为：默认组合应为播放+列表合并、歌词独立，得 %v", g)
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

	// 歌词钮：独立态点 btnDockLyric → 并入主窗右列。
	st.toggleDockRegion(regionLyric)
	app.Settle()
	if !inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("lyric 钮应并入播放组合")
	}
	if w0, _ := rootSize(win); w0 != dockedWideW {
		t.Fatalf("并入后主窗应 720 宽，得 %v", w0)
	}
	// 再点分离
	st.toggleDockRegion(regionLyric)
	app.Settle()
	if inMainGroup(st.dockGroups.GetUntracked(), regionLyric) {
		t.Fatal("再点应分离回独立窗")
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
