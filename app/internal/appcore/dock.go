// dock.go 四区域磁吸（03 表二 #10/#16、DESIGN §0.8 定稿口径、08 ui_state.dockGroups）。
//
// 模型：groups = 区域的组合划分，首位所在组合承载于主窗（含「播放区域」的组合恒在 frame0）：
//   - 默认 [["now","list"],["lyric"]]：播放+列表磁吸一窗，歌词独立窗；
//   - 歌词并入时作主窗右侧 300px 列（加宽不加高，#16）；
//   - 被并入区域的自有标题栏隐藏，统一标题栏=组合首位（播放区）的（#10 用户原话）；
//   - 组合状态持久化 ui_state.dockGroups，跨启动恢复（R02/R14）。
package appcore

import (
	"github.com/nsgo-dev/nsgo/core"
	"reflect"
	"swallowmusic/internal/storage"
)

// defaultGroups 定稿默认：播放+列表磁吸，歌词独立窗（DESIGN §0.8）。
func defaultGroups() [][]string {
	return [][]string{{regionNow, regionList}, {regionLyric}}
}

// defaultEdges 默认方位：列表贴播放区下方、歌词贴右侧（03 #16 口径）。
func defaultEdges() map[string]string {
	return map[string]string{regionList: "bottom", regionLyric: "right"}
}

// soloMainSideRegion 返回当前实际布局中「主窗与单一区域两方左右磁吸」需拆出的区域（无则空）。
func (st *state) soloMainSideRegion() string {
	g := st.dockGroups.GetUntracked()
	listVisible := inMainGroup(g, regionList) && st.listOpen.GetUntracked()
	if e := st.edgeOf(regionList); listVisible && (e == "left" || e == "right") && !inMainGroup(g, regionLyric) {
		return regionList
	}
	if e := st.edgeOf(regionLyric); inMainGroup(g, regionLyric) && (e == "left" || e == "right") && !listVisible {
		return regionLyric
	}
	return ""
}

// edgeOf 区域当前存储方位（非法值回落默认；用 Get 建立响应式依赖以驱动布局刷新）。
func (st *state) edgeOf(region string) string {
	if e, ok := st.dockEdges.Get()[region]; ok && edgeAllowed(region, e) {
		return e
	}
	if region == regionList {
		return "bottom"
	}
	return "right"
}

func setEdgeOnlyRegion(st *state, region, edge string) bool {
	if !edgeAllowed(region, edge) {
		return false
	}
	m := st.dockEdges.GetUntracked()
	if m[region] == edge {
		return false
	}
	next := make(map[string]string, len(m)+1)
	for k, v := range m {
		next[k] = v
	}
	next[region] = edge
	st.dockEdges.Set(next)
	return true
}

func (st *state) setEdgeOnly(region, edge string) {
	if setEdgeOnlyRegion(st, region, edge) {
		st.saveDock()
	}
}

// setEdge 记录区域方位并持久化；方位变化时按新方位重算窗口尺寸。
func (st *state) setEdge(region, edge string) {
	if setEdgeOnlyRegion(st, region, edge) {
		st.saveDock()
		st.applyDock()
	}
}

func defaultSegSizes() map[string]core.Point {
	return map[string]core.Point{
		regionNow:   {X: core.Points(mainW), Y: core.Points(soloNowH - titleBarH)},
		regionList:  {X: core.Points(mainW), Y: core.Points(mainH - soloNowH)},
		regionLyric: {X: core.Points(lyricW), Y: core.Points(lyricH)},
	}
}

func validSegSize(p core.Point) bool { return p.X > 0 && p.Y > 0 }

func (st *state) segSizeOf(region string) core.Point {
	if st.segSizes != nil {
		if p, ok := st.segSizes.Get()[region]; ok && validSegSize(p) {
			return p
		}
	}
	return defaultSegSizes()[region]
}

func (st *state) segSizeUntracked(region string) core.Point {
	if st.segSizes != nil {
		if p, ok := st.segSizes.GetUntracked()[region]; ok && validSegSize(p) {
			return p
		}
	}
	return defaultSegSizes()[region]
}

func (st *state) setSegSizeOnly(region string, p core.Point) {
	if st.segSizes == nil || !validSegSize(p) {
		return
	}
	m := st.segSizes.GetUntracked()
	if m[region] == p {
		return
	}
	next := make(map[string]core.Point, len(m)+1)
	for k, v := range m {
		next[k] = v
	}
	next[region] = p
	st.segSizes.Set(next)
}

// normGroups 归一：去重/去非法；含 now 的组=主窗组合（成员按 list→lyric 稳定序）恒置首位。
func normGroups(groups [][]string) [][]string {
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
				if r != want || seen[r] {
					continue
				}
				// 允许歌词单独与主窗上下磁吸（03 #25），不再要求列表同组
				nowGroup = append(nowGroup, r)
				seen[r] = true
			}
		}
	}
	rest := make([][]string, 0, 2)
	for i, g := range groups {
		if i == host {
			continue
		}
		arr := make([]string, 0, len(g))
		for _, want := range []string{regionList, regionLyric} {
			for _, r := range g {
				if r == want && !seen[r] {
					seen[r] = true
					arr = append(arr, r)
				}
			}
		}
		if len(arr) > 0 {
			rest = append(rest, arr)
		}
	}
	return append([][]string{nowGroup}, rest...)
}

// dockedState 区域是否处于合并/并排态（磁吸钮高亮用）。
func dockedState(g [][]string, region string) bool {
	if inMainGroup(g, region) {
		return true
	}
	return inLyricListGroup(g)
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

// loadDock 启动恢复组合与方位（ui_state.dockGroups/dockEdges，非法回落默认）。
func (st *state) loadDock() {
	st.dockGroups.Set(defaultGroups())
	st.dockEdges.Set(defaultEdges())
	if db == nil {
		return
	}
	var gs [][]string
	if err := storage.NewUiStateRepo(db).GetInto("dockGroups", &gs); err == nil && len(gs) > 0 {
		st.dockGroups.Set(normGroups(gs))
	}
	var es map[string]string
	if err := storage.NewUiStateRepo(db).GetInto("dockEdges", &es); err == nil {
		next := defaultEdges()
		for _, k := range []string{regionList, regionLyric} {
			if v, ok := es[k]; ok && edgeAllowed(k, v) {
				next[k] = v
			}
		}
		st.dockEdges.Set(next)
	}
}

// saveDock 组合与方位落库（R02 磁吸布局持久化）。
func (st *state) saveDock() {
	if db == nil {
		return
	}
	_ = storage.NewUiStateRepo(db).Set("dockGroups", st.dockGroups.GetUntracked())
	_ = storage.NewUiStateRepo(db).Set("dockEdges", st.dockEdges.GetUntracked())
}

// setGroups 更新组合 + 持久化 + 重排窗口（区域动作唯一入口；不强制展开列表）。
func (st *state) setGroups(groups [][]string) {
	next := normGroups(groups)
	old := st.dockGroups.GetUntracked()
	if reflect.DeepEqual(next, old) {
		return
	}
	st.migrateSegSizes(old, next)
	st.dockGroups.Set(next)
	st.saveDock()
	st.applyDock()
}

// migrateSegSizes 组合变化时迁移各段当前尺寸：保留高度不重置，只在合并方向扩展。
func (st *state) migrateSegSizes(oldG, next [][]string) {
	if st.segSizes == nil {
		return
	}
	sizes := map[string]core.Point{}
	for k, v := range st.segSizes.GetUntracked() {
		sizes[k] = v
	}
	for _, r := range []string{regionNow, regionList, regionLyric} {
		if !validSegSize(sizes[r]) {
			sizes[r] = defaultSegSizes()[r]
		}
	}

	mainW0 := st.currentFrame("main").Width
	if mainW0 <= 0 {
		mainW0 = core.Points(mainW)
	}
	listWinH := st.currentFrame("list").Height
	if listWinH <= 0 {
		listWinH = sizes[regionList].Y
	}
	lyricWinW := st.currentFrame("lyric").Width
	lyricWinH := st.currentFrame("lyric").Height
	if lyricWinW <= 0 {
		lyricWinW = core.Points(lyricW)
	}
	if lyricWinH <= 0 {
		lyricWinH = sizes[regionLyric].Y
	}

	wasListIn := inMainGroup(oldG, regionList)
	isListIn := inMainGroup(next, regionList)
	wasLyricIn := inMainGroup(oldG, regionLyric)
	isLyricIn := inMainGroup(next, regionLyric)
	wasPaired := inLyricListGroup(oldG) && !wasLyricIn
	isPaired := inLyricListGroup(next) && !isLyricIn

	if isListIn && !wasListIn {
		// 列表并入主窗：高度保留列表窗当前实际高度，宽度随宿主主窗宽
		sizes[regionList] = core.Point{X: mainW0, Y: listWinH}
	}

	switch {
	case isLyricIn:
		if !wasLyricIn {
			if !wasPaired {
				if e := st.edgeOf(regionLyric); e == "left" || e == "right" {
					// 左右并入（按钮磁吸右列等）：宽取歌词当前宽，高由宿主拉伸
					sizes[regionLyric] = core.Point{X: lyricWinW, Y: lyricWinH}
				} else {
					// 上下并入：宽随宿主主窗原宽，高保留歌词窗当前实际高度
					sizes[regionLyric] = core.Point{X: mainW0, Y: lyricWinH}
				}
			} else if e := st.edgeOf(regionLyric); e != "left" && e != "right" {
				sizes[regionLyric] = core.Point{X: mainW0, Y: sizes[regionLyric].Y}
			}
		}
	case isPaired:
		if !wasPaired {
			lS := sizes[regionList]
			if e := st.edgeOf(regionLyric); e == "left" || e == "right" {
				// 左右磁吸：列表段宽/高不重置，歌词宽取歌词当前宽、高随列表原高
				sizes[regionLyric] = core.Point{X: lyricWinW, Y: lS.Y}
			} else {
				// 上下磁吸：列表段高不重置，歌词高取歌词当前高、宽随列表原宽
				sizes[regionLyric] = core.Point{X: lS.X, Y: lyricWinH}
			}
		}
	default:
		if wasLyricIn || wasPaired {
			// 拆回独立歌词窗：宽恢复默认，高度保留当前段高
			sizes[regionLyric] = core.Point{X: core.Points(lyricW), Y: sizes[regionLyric].Y}
		}
	}

	st.segSizes.Set(sizes)
}

// regionName 区域中文名（提示文案用）。
func regionName(region string) string {
	return map[string]string{regionList: "列表区域", regionLyric: "歌词区域"}[region]
}
