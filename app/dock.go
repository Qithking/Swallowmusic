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
	"time"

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

// 拖窗吸附与分离摆位（SNAP=24 阈值 / OVERLAP=56 重叠量；
// 分离摆位 90px——用户 2026-12-29 口径：分离后要明显远离，不得紧贴再被吸回）。
const (
	snapDist    = 24
	snapOverlap = 56
	sepGap      = 90
	dockGap     = 10           // 并排组（列表|歌词）贴靠间隙
	detachDist  = snapDist * 2 // 并排组拆组阈值：被拖开超此间距即解散
)

// applyFrame 记录并应用窗口几何（frames 表是拖拽/吸附的唯一几何事实源：
// headless 的 Window.Frame() 不可靠，真机也避免与系统读回时序打架）。
func (st *state) applyFrame(key string, f desktop.WindowFrame) {
	if st.frames == nil {
		st.frames = map[string]desktop.WindowFrame{}
	}
	f.Move = true
	st.frames[key] = f
	var w *desktop.Window
	switch key {
	case "main":
		w = st.main
	case "lyric":
		w = st.lyric
	case "list":
		w = st.list
	}
	if w != nil {
		w.SetFrame(f)
	}
}

// frameOf 当前几何（未记录返回零值）。
func (st *state) frameOf(key string) desktop.WindowFrame {
	return st.frames[key]
}

// markAppMove 应用主动摆位：记几何、重置观察基线并加 1 秒免疫窗——
// 用户反馈（2026-12-29）「分离后又吸回来 / 拖列表歌词跟着吸」根因即应用自挪被
// 观察器误判为用户拖拽松手。
func (st *state) markAppMove(key string, f desktop.WindowFrame) {
	f.Move = true
	if st.frames == nil {
		st.frames = map[string]desktop.WindowFrame{}
	}
	if st.lastSeen == nil {
		st.lastSeen = map[string]desktop.WindowFrame{}
	}
	if st.ignoreUntil == nil {
		st.ignoreUntil = map[string]time.Time{}
	}
	st.frames[key] = f
	st.lastSeen[key] = f
	st.ignoreUntil[key] = time.Now().Add(time.Second)
	if st.watching != nil {
		st.watching[key+".moving"] = false
	}
	if w := st.windowOf(key); w != nil {
		w.SetFrame(f)
	}
}

// inLyricListGroup 歌词是否吸附在独立列表窗组合（用户规则：列表可单独与歌词磁吸）。
func inLyricListGroup(g [][]string) bool {
	for _, grp := range g {
		hasL, hasY := false, false
		for _, r := range grp {
			if r == regionList {
				hasL = true
			}
			if r == regionLyric {
				hasY = true
			}
		}
		if hasL && hasY {
			return true
		}
	}
	return false
}

// currentFrame frames 表优先（拖拽/装配维护），零值回落平台读回（真机首帧前）。
func (st *state) currentFrame(key string) desktop.WindowFrame {
	if f, ok := st.frames[key]; ok && (f.Width != 0 || f.X != 0 || f.Y != 0) {
		return f
	}
	if w := st.windowOf(key); w != nil {
		return w.Frame()
	}
	return desktop.WindowFrame{}
}

// snapTarget 一次吸附命中：被拖区域并入哪个宿主（用户规则 2026-12-29）。
type snapTarget struct {
	Region string // 被拖区域 list/lyric
	Host   string // regionNow=主窗（并排组整组并入）；regionList=列表窗（双窗并排）
	Edge   string // computeSnap 命中的边（right/left/top/bottom，摆位统一由 applyDock 规范）
}

// computeSnap 被拖窗 frame（释放位置）对主窗：边距 ≤snapDist 且交叉轴重叠 ≥snapOverlap
// → 命中最近的一侧（原型 dock.js SNAP=24/OVERLAP=56 口径；指示线已按用户口径移除，
// 只在松手时判定一次，拖拽过程零额外窗口操作）。
func computeSnap(drag, main desktop.WindowFrame, dragW, dragH core.Points) (snapTarget, bool) {
	type side struct {
		edge     string
		vertical bool // 判定交叉轴：竖边比垂直重叠，横边比水平重叠
		gap      core.Points
		overlap  core.Points
	}
	rx0, rx1 := drag.X, drag.X+dragW
	ry0, ry1 := drag.Y, drag.Y+dragH
	mx0, mx1 := main.X, main.X+main.Width
	my0, my1 := main.Y, main.Y+main.Height
	xOverlap := min(rx1, mx1) - max(rx0, mx0)
	yOverlap := min(ry1, my1) - max(ry0, my0)
	cands := []side{
		{"right", true, rx0 - mx1, yOverlap},
		{"left", true, mx0 - rx1, yOverlap},
		{"bottom", false, ry0 - my1, xOverlap},
		{"top", false, my0 - ry1, xOverlap},
	}
	best := snapTarget{}
	bestGap := core.Points(snapDist) + 1
	found := false
	for _, c := range cands {
		gap := c.gap
		if gap < 0 {
			gap = -gap
		}
		if gap > snapDist || c.overlap < snapOverlap {
			continue
		}
		if !found || gap < bestGap {
			best = snapTarget{Edge: c.edge}
			bestGap = gap
			found = true
		}
	}
	return best, found
}

// snapRelease 对 key 当前几何做一次松手吸附判定；命中→并入宿主。返回是否并入。
func (st *state) snapRelease(key string) bool {
	hit, ok := st.snapAtRelease(key)
	if !ok {
		return false
	}
	g := st.dockGroups.GetUntracked()
	idx := groupOf(g, hit.Region)
	if idx < 0 {
		return false
	}
	members := append([]string{}, g[idx]...) // 单区域，或并排组的整组
	ng := make([][]string, 0, len(g))
	for i, grp := range g {
		if i == idx {
			continue // 摘除原组（含并排搭档）
		}
		if hit.Host == regionNow && i == 0 {
			ng = append(ng, append(append([]string{}, grp...), members...))
		} else {
			ng = append(ng, grp)
		}
	}
	if hit.Host == regionList {
		li := groupOf(ng, regionList)
		if li < 0 {
			return false
		}
		ng[li] = append(ng[li], regionLyric) // 统一左列表右歌词
	}
	st.setGroups(ng)
	switch hit.Host {
	case regionList:
		st.notify("已磁吸：歌词区域 与列表窗并排（左列表右歌词，03 #10）")
	default:
		name := map[string]string{regionList: "列表区域", regionLyric: "歌词区域"}[hit.Region]
		if len(members) > 1 {
			st.notify("已磁吸：列表+歌词 并入播放面板（03 #10/#16）")
		} else {
			st.notify("已磁吸：" + name + " 并入面板（03 #10）")
		}
	}
	return true
}

// snapAtRelease 对释放位置做一次吸附判定（用户规则 2026-12-29）：
//
//	· 列表窗 → 只吸主窗；与歌词并排时整组并入
//	· 歌词窗 → 与列表并排时整组可吸主窗；列表在主窗时吸主窗；
//	  列表独立时吸列表窗成并排组；不得脱离列表单独吸主窗。
func (st *state) snapAtRelease(key string) (snapTarget, bool) {
	g := st.dockGroups.GetUntracked()
	region := map[string]string{"list": regionList, "lyric": regionLyric}[key]
	if region == "" {
		return snapTarget{}, false
	}
	idx := groupOf(g, region)
	if idx < 0 {
		return snapTarget{}, false
	}
	if inMainGroup(g, region) {
		return snapTarget{}, false // 已并入主窗（独立窗隐藏，不会被拖）
	}
	withList := false
	for _, r := range g[idx] {
		if r == regionList {
			withList = true
		}
	}
	switch region {
	case regionList:
		snap, hit := computeSnap(st.currentFrame("list"), st.currentFrame("main"), mainW, soloListH)
		if !hit {
			return snapTarget{}, false
		}
		snap.Region, snap.Host = region, regionNow
		return snap, true
	case regionLyric:
		if withList {
			// 并排组：拖任一侧靠近主窗 → 整组并入
			snap, hit := computeSnap(st.currentFrame("lyric"), st.currentFrame("main"), lyricW, lyricH)
			if !hit {
				return snapTarget{}, false
			}
			snap.Region, snap.Host = region, regionNow
			return snap, true
		}
		if inMainGroup(g, regionList) {
			snap, hit := computeSnap(st.currentFrame("lyric"), st.currentFrame("main"), lyricW, lyricH)
			if !hit {
				return snapTarget{}, false
			}
			snap.Region, snap.Host = region, regionNow
			return snap, true
		}
		if st.list == nil || !st.listOpen.GetUntracked() || groupOf(g, regionList) < 0 {
			return snapTarget{}, false
		}
		snap, hit := computeSnap(st.currentFrame("lyric"), st.currentFrame("list"), lyricW, lyricH)
		if !hit {
			return snapTarget{}, false
		}
		snap.Region, snap.Host = region, regionList
		return snap, true
	}
	return snapTarget{}, false
}

// watchDock 原生拖拽 + 静止检测（用户 2026-12-29 口径：释放才判定、过程零干预）。
// 标题栏保持系统 WindowDragOn（原生拖拽无抖动）；轮询区域窗位置，检测到
// 「移动中→连续两轮静止」≈ 松手，对最终位置跑一次 snapRelease。
func (st *state) watchDock() {
	st.scope.AfterFunc(120*time.Millisecond, func() {
		st.dockWatchTick()
		st.watchDock()
	})
}

// dockWatchTick 观察一拍（纯步进，headless 可直测）：
// 几何取「平台读回优先、frames 兜底」——真机跟系统读回，headless 由测试写 frames。
func (st *state) dockWatchTick() {
	for _, key := range []string{"lyric", "list"} {
		if !st.watching[key+".on"] {
			continue
		}
		region := map[string]string{"lyric": regionLyric, "list": regionList}[key]
		if inMainGroup(st.dockGroups.GetUntracked(), region) {
			continue // 已并入（窗隐藏）
		}
		w := st.windowOf(key)
		if w == nil {
			continue
		}
		if time.Now().Before(st.ignoreUntil[key]) {
			// 应用刚自挪过该窗：刷新基线不判移动（防分离摆位被误读成拖拽）。
			if w := st.windowOf(key); w != nil {
				if f := w.Frame(); f.Move && (f.X != 0 || f.Y != 0) {
					st.lastSeen[key] = f
				}
			}
			continue
		}
		cur := st.watchFrame(key)
		if cur.Width == 0 && cur.X == 0 && cur.Y == 0 {
			continue // 几何未就绪
		}
		prev, had := st.lastSeen[key]
		st.lastSeen[key] = cur
		if !had {
			continue
		}
		if prev.X != cur.X || prev.Y != cur.Y {
			st.watching[key+".moving"] = true
			st.stillCount[key] = 0
			st.frames[key] = cur
			continue
		}
		if st.watching[key+".moving"] {
			st.stillCount[key]++
			if st.stillCount[key] >= 2 { // 移动后连续两拍静止 ≈ 松手（释放才判，过程零干预）
				st.watching[key+".moving"] = false
				if !st.snapRelease(key) {
					st.maybeDetachPair(key) // 未吸命中：并排组被拖开则解散
				}
			}
		}
	}
}

// maybeDetachPair 并排组松手后：被拖窗与搭档间距超 detachDist → 自动拆组
// （用户规则 2026-12-29：双窗被原生拖开即解散；两窗均可见才判定，避免隐藏窗误拆）。
func (st *state) maybeDetachPair(key string) {
	g := st.dockGroups.GetUntracked()
	region := map[string]string{"list": regionList, "lyric": regionLyric}[key]
	if region == "" || !inLyricListGroup(g) || inMainGroup(g, regionList) {
		return
	}
	if !st.listOpen.GetUntracked() || !st.lyricOpen.GetUntracked() {
		return
	}
	lf, yf := st.currentFrame("list"), st.currentFrame("lyric")
	moved, anchor := lf, yf
	if region == regionLyric {
		moved, anchor = yf, lf
	}
	dx := moved.X - (anchor.X + mainW)
	dy := moved.Y - anchor.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > detachDist || dy > detachDist {
		st.detachRegion(region)
		st.notify("已分离：" + regionName(region) + " 与搭档窗拉开（03 #10）")
	}
}

// watchFrame 观察用几何：平台报的（Move 且非零）优先，回落 frames 表。
func (st *state) watchFrame(key string) desktop.WindowFrame {
	if w := st.windowOf(key); w != nil {
		if f := w.Frame(); f.Move && (f.X != 0 || f.Y != 0) {
			return f
		}
	}
	return st.frames[key]
}

// startDockWatch 装配完成后启动拖拽观察（App() 尾部调用一次）。

// armWatch 在区域窗显示时启动跟踪（移动检测起点）。
func (st *state) armWatch(key string) {
	if st.watching == nil {
		st.watching = map[string]bool{}
		st.stillCount = map[string]int{}
	}
	w := st.windowOf(key)
	if w == nil {
		return
	}
	if f := w.Frame(); f.Move && (f.X != 0 || f.Y != 0) {
		st.frames[key] = f
	}
	st.watching[key+".moving"] = true
	st.stillCount[key] = 0
}

// windowOf key→Window。
func (st *state) windowOf(key string) *desktop.Window {
	switch key {
	case "main":
		return st.main
	case "lyric":
		return st.lyric
	case "list":
		return st.list
	}
	return nil
}

// defaultGroups 定稿默认：播放+列表磁吸，歌词独立窗（DESIGN §0.8）。
func defaultGroups() [][]string {
	return [][]string{{regionNow, regionList}, {regionLyric}}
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
	orphanLyric := false
	if host >= 0 {
		hasList := false
		for _, r := range groups[host] {
			if r == regionList {
				hasList = true
			}
		}
		for _, want := range []string{regionList, regionLyric} {
			for _, r := range groups[host] {
				if r != want || seen[r] {
					continue
				}
				if r == regionLyric && !hasList {
					// 非法组合：歌词脱离列表单独贴播放 → 摘出为独立组（用户规则 2026-12-29）
					orphanLyric = true
					continue
				}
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
	if orphanLyric && !seen[regionLyric] {
		seen[regionLyric] = true
		rest = append(rest, []string{regionLyric})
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

// applyDock 按当前组合调整三窗尺寸/位置/显隐（用户规则 2026-12-29 四形态）：
// · 全独立 / 并排：主窗 420×196；列表窗在主窗下方 sepGap；歌词窗贴列表窗右侧 dockGap
//
//	（两态几何一致，e↔d 切换窗口零挪动，仅逻辑成组）；
//
// · 默认（播放+列表）：主窗 420×660；列表窗隐藏；歌词窗贴主窗右侧 sepGap；
// · 全合并：主窗 720×660；两独立窗隐藏。
func (st *state) applyDock() {
	g := st.dockGroups.GetUntracked()
	lyricInNow := inMainGroup(g, regionLyric)
	listInNow := inMainGroup(g, regionList)
	listWinVisible := !listInNow && st.listOpen.GetUntracked()

	// 主窗几何：先读现框保位置，改尺寸。
	if st.main != nil {
		f := st.currentFrame("main")
		w, h := core.Points(mainW), core.Points(soloNowH)
		if listInNow && st.listOpen.GetUntracked() {
			h = mainH
		}
		if lyricInNow && st.lyricOpen.GetUntracked() {
			w = dockedWideW
		}
		st.markAppMove("main", desktop.WindowFrame{X: f.X, Y: f.Y, Width: w, Height: h})
	}
	mf := st.currentFrame("main")

	// 列表窗：并入主窗或 F2 收起 → 隐藏；否则独立可见（主窗下方 sepGap，宽度不变）。
	if st.list != nil {
		if listInNow || !st.listOpen.GetUntracked() {
			st.list.Hide()
		} else {
			st.markAppMove("list", desktop.WindowFrame{
				X: mf.X, Y: mf.Y + mf.Height + sepGap,
				Width: core.Points(mainW), Height: core.Points(soloListH),
			})
			st.list.Show()
		}
	}

	// 歌词窗：并入主窗或关闭 → 隐藏；否则贴列表窗右侧（跟随列表），
	// 列表不可见（在主窗内或收起）时回落贴主窗右侧。
	if st.lyric != nil {
		if lyricInNow || !st.lyricOpen.GetUntracked() {
			st.lyric.Hide()
		} else if listWinVisible {
			lf := st.currentFrame("list")
			st.markAppMove("lyric", desktop.WindowFrame{
				X: lf.X + core.Points(mainW) + dockGap, Y: lf.Y,
				Width: core.Points(lyricW), Height: core.Points(lyricH),
			})
			st.lyric.Show()
		} else {
			st.markAppMove("lyric", desktop.WindowFrame{
				X: mf.X + mf.Width + sepGap, Y: mf.Y,
				Width: core.Points(lyricW), Height: core.Points(lyricH),
			})
			st.lyric.Show()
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

// toggleDockRegion 磁吸钮动作（与拖拽同规，用户规则 2026-12-29）：
// now 钮=全部合并↔全部独立；list/lyric 钮按当前组合切换——
// 已在主窗组或并排组内=分离回独立窗；纯独立=吸向宿主
// （列表→主窗；歌词→列表在主窗则并主窗，否则与独立列表窗并排）。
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
	if idx < 0 {
		return
	}
	if len(g[idx]) > 1 { // 主窗组或并排组内 → 摘出为独立区
		st.detachRegion(region)
		st.notify("已分离：" + regionName(region) + " 回到独立小窗（自带标题栏）")
		return
	}
	switch region {
	case regionList:
		st.mergeToNow(regionList)
		st.listOpen.Set(true)
		st.notify("已磁吸：列表区域 并入播放面板（03 #10）")
	case regionLyric:
		if inMainGroup(g, regionList) {
			st.mergeToNow(regionLyric)
			st.lyricOpen.Set(true)
			st.notify("已磁吸：歌词区域 并入播放面板右侧（03 #10/#16）")
			return
		}
		li := groupOf(g, regionList)
		if li < 0 {
			st.notify("歌词只能磁吸到「播放+列表」面板或独立的列表窗，先把列表放一边～")
			return
		}
		st.mergeToListRegion(li)
		st.lyricOpen.Set(true)
		st.notify("已磁吸：歌词区域 与列表窗并排（左列表右歌词，03 #10）")
	}
}

// regionName 区域中文名（提示文案用）。
func regionName(region string) string {
	return map[string]string{regionList: "列表区域", regionLyric: "歌词区域"}[region]
}

// detachRegion 把区域从所在组摘出为独立组（磁吸钮与观察器拆组共用）。
func (st *state) detachRegion(region string) {
	g := st.dockGroups.GetUntracked()
	idx := groupOf(g, region)
	if idx < 0 || len(g[idx]) <= 1 {
		return
	}
	ng := make([][]string, 0, len(g)+1)
	for i, grp := range g {
		if i != idx {
			ng = append(ng, grp)
			continue
		}
		arr := make([]string, 0, len(grp))
		for _, r := range grp {
			if r != region {
				arr = append(arr, r)
			}
		}
		if len(arr) > 0 {
			ng = append(ng, arr)
		}
	}
	ng = append(ng, []string{region})
	st.setGroups(ng)
}

// mergeToNow 把独立区域并入主窗组（now 组恒在首位）。
func (st *state) mergeToNow(region string) {
	g := st.dockGroups.GetUntracked()
	idx := groupOf(g, region)
	if idx <= 0 {
		return
	}
	ng := make([][]string, 0, len(g))
	for i, grp := range g {
		if i == idx {
			continue
		}
		if i == 0 {
			ng = append(ng, append(append([]string{}, grp...), region))
		} else {
			ng = append(ng, grp)
		}
	}
	st.setGroups(ng)
}

// mergeToListRegion 把独立歌词并入指定列表组（双窗并排，统一左列表右歌词）。
func (st *state) mergeToListRegion(listIdx int) {
	g := st.dockGroups.GetUntracked()
	ng := make([][]string, 0, len(g))
	for i, grp := range g {
		arr := make([]string, 0, len(grp)+1)
		for _, r := range grp {
			if r != regionLyric { // 先从所有组摘除，避免重复占位
				arr = append(arr, r)
			}
		}
		if i == listIdx {
			arr = append(arr, regionLyric)
		}
		if len(arr) > 0 {
			ng = append(ng, arr)
		}
	}
	st.setGroups(ng)
}

// startDockWatch 启动区域窗拖拽观察循环（原生 WindowDrag + 静止检测，无自绘跟手）。
func (st *state) startDockWatch() {
	if st.watching == nil {
		st.watching = map[string]bool{}
		st.stillCount = map[string]int{}
		st.lastSeen = map[string]desktop.WindowFrame{}
	}
	// 观察未并入主窗的区域窗（独立态才可拖来吸附）。
	st.watching["lyric.on"] = true
	st.watching["list.on"] = true
	st.watchDock()
}
