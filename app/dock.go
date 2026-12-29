// dock.go 四区域磁吸（03 表二 #10/#16、DESIGN §0.8 定稿口径、08 ui_state.dockGroups）。
//
// 模型：groups = 区域的组合划分，首位所在组合承载于主窗（含「播放区域」的组合恒在 frame0）：
//   - 默认 [["now","list"],["lyric"]]：播放+列表磁吸一窗，歌词独立窗；
//   - 歌词并入时作主窗右侧 300px 列（加宽不加高，#16）；
//   - 被并入区域的自有标题栏隐藏，统一标题栏=组合首位（播放区）的（#10 用户原话）；
//   - 组合状态持久化 ui_state.dockGroups，跨启动恢复（R02/R14）。
package main

import (
	"reflect"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"swallowmusic/internal/storage"
)

// 区域 id（对齐原型 dock.js ORDER）。
const (
	regionNow   = "now"
	regionList  = "list"
	regionLyric = "lyric"
)

// 独立/组合窗口尺寸（合并主窗沿用 420×660；播放区独高=34 标题栏+146 面板+边距）。
const (
	soloNowH    = 196
	soloListH   = 520
	dockedWideW = mainW + lyricW // 歌词并入的右列组合总宽 720
)

// defaultGroups 定稿默认：播放+列表磁吸，歌词独立窗（DESIGN §0.8）。
func defaultGroups() [][]string {
	return [][]string{{regionNow, regionList}, {regionLyric}}
}

// normGroups 归一：去重/去非法；含 now 的组=主窗组合（成员按 list→lyric 稳定序）恒置首位。
func normGroups(groups [][]string) [][]string {
	isRegion := func(r string) bool { return r == regionList || r == regionLyric }
	host := -1
	for i, g := range groups {
		for _, r := range g {
			if r == regionNow {
				host = i
			}
		}
		if host >= 0 {
			break
		}
	}
	seen := map[string]bool{regionNow: true}
	nowGroup := []string{regionNow}
	if host >= 0 {
		for _, want := range []string{regionList, regionLyric} {
			for _, r := range groups[host] {
				if r == want && !seen[r] {
					nowGroup = append(nowGroup, r)
					seen[r] = true
				}
			}
		}
	}
	rest := make([][]string, 0, 2)
	for i, g := range groups {
		if i == host {
			continue
		}
		arr := make([]string, 0, len(g))
		for _, r := range g {
			if isRegion(r) && !seen[r] {
				seen[r] = true
				arr = append(arr, r)
			}
		}
		if len(arr) > 0 {
			rest = append(rest, arr)
		}
	}
	return append([][]string{nowGroup}, rest...)
}

// groupOf 区域所在组合下标（-1=不存在）。
func groupOf(groups [][]string, region string) int {
	for i, g := range groups {
		for _, r := range g {
			if r == region {
				return i
			}
		}
	}
	return -1
}

// inMainGroup 区域是否并入主窗（normGroups 保证首组恒含 now）。
func inMainGroup(groups [][]string, region string) bool {
	if region == regionNow || len(groups) == 0 {
		return region == regionNow
	}
	for _, r := range groups[0] {
		if r == region {
			return true
		}
	}
	return false
}

// loadDock 启动恢复组合（ui_state.dockGroups，非法回落默认）。
func (st *state) loadDock() {
	st.dockGroups.Set(defaultGroups())
	if db == nil {
		return
	}
	var gs [][]string
	if err := storage.NewUiStateRepo(db).GetInto("dockGroups", &gs); err != nil || len(gs) == 0 {
		return
	}
	st.dockGroups.Set(normGroups(gs))
}

// saveDock 组合落库（R02 磁吸布局持久化）。
func (st *state) saveDock() {
	if db == nil {
		return
	}
	_ = storage.NewUiStateRepo(db).Set("dockGroups", st.dockGroups.GetUntracked())
}

// setGroups 更新组合 + 持久化 + 重排窗口（区域动作唯一入口）。
func (st *state) setGroups(groups [][]string) {
	next := normGroups(groups)
	if reflect.DeepEqual(next, st.dockGroups.GetUntracked()) {
		return
	}
	st.dockGroups.Set(next)
	st.saveDock()
	st.applyDock()
}

// applyDock 按当前组合调整三窗尺寸/位置/显隐（主窗可增减右列与列表段）。
func (st *state) applyDock() {
	g := st.dockGroups.GetUntracked()
	lyricIn := inMainGroup(g, regionLyric) && st.lyricOpen.GetUntracked()
	lyricDocked := inMainGroup(g, regionLyric)
	listIn := inMainGroup(g, regionList) && st.listOpen.GetUntracked()

	// 主窗几何：先读现框保位置，改尺寸。
	if st.main != nil {
		f := st.main.Frame()
		w, h := core.Points(mainW), core.Points(mainH)
		if listIn {
			h = mainH
		} else {
			h = soloNowH
		}
		if lyricIn {
			w = dockedWideW
		}
		f.Width, f.Height = w, h
		f.Move = true
		st.main.SetFrame(f)
	}

	// 歌词：并入 → 主窗右列，独立窗隐藏；独立 → 贴主窗右 10。
	if st.lyric != nil {
		if lyricDocked {
			st.lyric.Hide()
		} else if st.lyricOpen.GetUntracked() {
			mf := st.main.Frame()
			st.lyric.SetFrame(desktop.WindowFrame{
				X: mf.X + core.Points(mainW) + 10, Y: mf.Y, Move: true,
				Width: lyricW, Height: lyricH,
			})
			st.lyric.Show()
		}
	}

	// 列表：并入主窗 → 独立窗隐藏；分离且未 F2 收起 → 放主窗下方；其余隐藏（03 #10 正交）。
	listDocked := inMainGroup(g, regionList)
	if st.list != nil {
		if listDocked || !st.listOpen.GetUntracked() {
			st.list.Hide()
		} else {
			mf := st.main.Frame()
			st.list.SetFrame(desktop.WindowFrame{
				X: mf.X, Y: mf.Y + mainHeightOf(st) + 16, Move: true,
				Width: mainW, Height: soloListH,
			})
			st.list.Show()
		}
	}
}

// mainHeightOf 主窗当前高（列表并入且未收起=660，否则=播放区独高）。
func mainHeightOf(st *state) core.Points {
	if inMainGroup(st.dockGroups.GetUntracked(), regionList) && st.listOpen.GetUntracked() {
		return mainH
	}
	return soloNowH
}

// hideRegions 主窗隐藏（R11 关闭/最小化）：区域独立窗一并隐藏，播放继续。
func (st *state) hideRegions() {
	if st.main != nil {
		st.main.Hide()
	}
	if st.lyric != nil {
		st.lyric.Hide()
	}
	if st.list != nil {
		st.list.Hide()
	}
}

// showRegions 唤回主界面（托盘/mini/坞图标）：主窗 + 按组合恢复区域独立窗。
func (st *state) showRegions() {
	if st.main != nil {
		st.main.Show()
		st.main.Focus()
	}
	st.applyDock()
}

// toggleDockRegion 磁吸钮动作（对齐原型 D.toggle）：
// now 钮=全部合并↔全部独立；list/lyric 钮=并入↔分离。
func (st *state) toggleDockRegion(region string) {
	g := st.dockGroups.GetUntracked()
	if region == regionNow {
		if len(g) == 1 {
			st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
			st.notify("已全部分离：三区各自成窗（03 #10）")
		} else {
			st.setGroups([][]string{{regionNow, regionList, regionLyric}})
			st.notify("已全部磁吸：内层标题栏隐藏（03 #10）")
		}
		return
	}
	idx := groupOf(g, region)
	merged := idx == 0 && len(g[0]) > 1
	if merged { // 分离 → 独立小窗
		ng := make([][]string, 0, len(g))
		for i, grp := range g {
			if i == idx {
				arr := make([]string, 0, len(grp))
				for _, r := range grp {
					if r != region {
						arr = append(arr, r)
					}
				}
				ng = append(ng, arr)
			} else {
				ng = append(ng, grp)
			}
		}
		ng = append(ng, []string{region})
		st.setGroups(ng)
		name := map[string]string{regionList: "列表区域", regionLyric: "歌词区域"}[region]
		st.notify("已分离：" + name + " 回到独立小窗（自带标题栏）")
		return
	}
	// 并入主窗（now 组合）
	ng := make([][]string, 0, len(g))
	for i, grp := range g {
		if i == 0 {
			ng = append(ng, append(append([]string{}, grp...), region))
		} else if i != idx {
			ng = append(ng, grp)
		}
	}
	st.setGroups(ng)
	// 并入即视为可见
	if region == regionLyric {
		st.lyricOpen.Set(true)
	} else if region == regionList {
		st.listOpen.Set(true)
	}
	st.notify("已磁吸：合并为统一标题栏面板（03 #10）")
}
