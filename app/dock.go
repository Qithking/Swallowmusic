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
	titleBarH   = 34
	soloNowH    = 182
	soloListH   = 520
	dockedWideW = mainW + lyricW // 歌词并入的右列组合总宽 720
)

// 拖窗吸附参数（安全距离阈值 20px / OVERLAP=56 重叠量；分离位移 = snapDist + 5）。
const (
	snapDist      = 20
	snapOverlap   = 56
	detachSafeGap = snapDist + 5
	dockGap       = 10           // 并排组（列表|歌词）贴靠间隙
	detachDist    = snapDist * 2 // 并排组拆组阈值：被拖开超此间距即解散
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

// markAppMove 应用主动摆位：记几何并对齐观察基线（非拖拽自挪不触发吸附，无需时间免疫窗）。
func (st *state) markAppMove(key string, f desktop.WindowFrame) {
	f.Move = false
	if st.frames == nil {
		st.frames = map[string]desktop.WindowFrame{}
	}
	if st.lastSeen == nil {
		st.lastSeen = map[string]desktop.WindowFrame{}
	}
	st.frames[key] = f
	st.lastSeen[key] = f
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

// computeSnap 松手位置对主窗边距 ≤snapDist(20) 且交叉轴重叠 ≥snapOverlap(56) 时命中最近一侧。
func computeSnap(drag, main desktop.WindowFrame, dragW, dragH core.Points) (snapTarget, bool) {
	type side struct {
		edge     string
		vertical bool // 判定交叉轴：竖边比垂直重叠，横边比水平重叠
		gap      core.Points
		overlap  core.Points
	}
	dw, dh := drag.Width, drag.Height
	if dw <= 0 {
		dw = dragW
	}
	if dh <= 0 {
		dh = dragH
	}
	rx0, rx1 := drag.X, drag.X+dw
	ry0, ry1 := drag.Y, drag.Y+dh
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

// dockMagnetEnabled 支持磁吸开关（非响应式读取，nil 默认开启）。
func (st *state) dockMagnetEnabled() bool {
	return st.dockEnabled == nil || st.dockEnabled.GetUntracked()
}

// dockMagnetOnUI 支持磁吸开关（响应式 Get，供 core.Show 条件挂载按钮）。
func (st *state) dockMagnetOnUI() bool {
	return st.dockEnabled == nil || st.dockEnabled.Get()
}

// snapRelease 对 key 当前几何做一次松手吸附判定；命中→并入宿主。返回是否并入。
func (st *state) snapRelease(key string) bool {
	if !st.dockMagnetEnabled() {
		return false
	}
	var hit snapTarget
	var ok bool
	if key == "main" {
		hit, ok = st.snapAtMainRelease()
	} else {
		hit, ok = st.snapAtRelease(key)
	}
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
	switch hit.Host {
	case regionNow:
		// 已在上面的循环并入首组
	case regionList, regionLyric:
		// 并入另一区域所在组；normGroups 统一规范为左列表右歌词
		hi := groupOf(ng, hit.Host)
		if hi < 0 {
			return false
		}
		ng[hi] = append(append([]string{}, ng[hi]...), members...)
	}
	if inMainGroup(ng, regionLyric) || inLyricListGroup(ng) {
		st.lyricOpen.Set(true)
	}
	if !inMainGroup(g, regionList) && inMainGroup(ng, regionList) {
		st.listOpen.Set(true)
	}
	switch {
	case hit.Host == regionNow && len(members) > 1:
		// 并排组整组吸主窗：list 贴主窗命中上下边，lyric 保持组内相对方位
		st.setEdgeOnly(regionList, hit.Edge)
		st.mainExpandEdge = hit.Edge
	case hit.Host == regionNow:
		st.setEdgeOnly(hit.Region, hit.Edge)
		st.mainExpandEdge = hit.Edge
	case hit.Host == regionLyric:
		// 列表拖近歌词窗：hit.Edge 为列表相对歌词的边，歌词相对列表取其反边
		yEdge := oppositeEdge(hit.Edge)
		st.setEdgeOnly(regionLyric, yEdge)
		st.listExpandEdge = yEdge
	default:
		st.setEdgeOnly(hit.Region, hit.Edge)
		st.listExpandEdge = hit.Edge
	}
	st.setGroups(ng)
	switch hit.Host {
	case regionList, regionLyric:
		st.notify("已磁吸：列表与歌词 并排（左列表右歌词，03 #10）")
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

// snapAtRelease 对释放位置做一次吸附判定（用户规则 2026-12-29，对称吸附）：
//
//	· 列表窗 → 吸主窗；列表独立且歌词也独立时，拖近歌词窗 → 成 [list,lyric] 并排组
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
	// paired：所在组已是 [list,lyric] 并排组（组内含另一区域）
	paired := false
	for _, r := range g[idx] {
		if r != region && (r == regionList || r == regionLyric) {
			paired = true
		}
	}
	switch region {
	case regionList:
		// 列表贴主窗：上下可吸；左右仅当主窗已含歌词（并入成三方）可吸，否则不吸且不改吸别窗。
		snap, hit := computeSnap(st.currentFrame("list"), st.currentFrame("main"), mainW, soloListH)
		if hit {
			if snap.Edge == "top" || snap.Edge == "bottom" || inMainGroup(g, regionLyric) {
				snap.Region, snap.Host = region, regionNow
				return snap, true
			}
			return snapTarget{}, false
		}
		// 列表独立 + 歌词独立 → 拖近歌词窗成并排组（列表窗接受 4 方向）
		if !paired && !inMainGroup(g, regionLyric) && st.lyric != nil {
			snap, hit := computeSnap(st.currentFrame("list"), st.currentFrame("lyric"), mainW, soloListH)
			if hit {
				snap.Region, snap.Host = region, regionLyric
				return snap, true
			}
		}
		return snapTarget{}, false
	case regionLyric:
		if paired {
			// 并排组整组吸主窗：只接受上下
			snap, hit := computeSnap(st.currentFrame("lyric"), st.currentFrame("main"), lyricW, lyricH)
			if hit {
				if snap.Edge == "top" || snap.Edge == "bottom" {
					snap.Region, snap.Host = region, regionNow
					return snap, true
				}
				return snapTarget{}, false
			}
		}
		// 歌词贴主窗：主窗内无展开的列表（单独与歌词）时只支持上下磁吸；不支持左右时不吸也不改吸列表。
		if mainSnap, hitMain := computeSnap(st.currentFrame("lyric"), st.currentFrame("main"), lyricW, lyricH); hitMain {
			if mainSnap.Edge == "top" || mainSnap.Edge == "bottom" || (inMainGroup(g, regionList) && st.listOpen.GetUntracked()) {
				mainSnap.Region, mainSnap.Host = region, regionNow
				return mainSnap, true
			}
			return snapTarget{}, false
		}
		if st.list == nil || !st.listOpen.GetUntracked() || groupOf(g, regionList) < 0 || inMainGroup(g, regionList) {
			return snapTarget{}, false
		}
		snap, hit := computeSnap(st.currentFrame("lyric"), st.currentFrame("list"), lyricW, lyricH)
		if hit {
			snap.Region, snap.Host = region, regionList
			return snap, true
		}
		return snapTarget{}, false
	}
	return snapTarget{}, false
}

// snapAtMainRelease 拖主窗松手判定（03 #21）：仅允许把贴近主窗的独立列表（或列表+歌词并排组）
// 并入主窗（①/④），或列表已在主窗时把贴近的独立歌词并入主窗（②）；禁止主窗单独吸歌词。
func (st *state) snapAtMainRelease() (snapTarget, bool) {
	g := st.dockGroups.GetUntracked()
	mainF := st.currentFrame("main")
	// 列表贴主窗：与 snapAtRelease 同规，命中左右但不支持时不吸也不改吸歌词。
	if !inMainGroup(g, regionList) && st.list != nil && st.listOpen.GetUntracked() {
		if snap, hit := computeSnap(st.currentFrame("list"), mainF, mainW, soloListH); hit {
			if snap.Edge == "top" || snap.Edge == "bottom" || inMainGroup(g, regionLyric) {
				snap.Region, snap.Host = regionList, regionNow
				return snap, true
			}
			return snapTarget{}, false
		}
	}
	// 独立歌词贴主窗：与 snapAtRelease 同规，命中左右但不支持时不吸。
	if !inMainGroup(g, regionLyric) && !inLyricListGroup(g) && st.lyric != nil && st.lyricOpen.GetUntracked() {
		if snap, hit := computeSnap(st.currentFrame("lyric"), mainF, lyricW, lyricH); hit {
			if snap.Edge == "top" || snap.Edge == "bottom" || (inMainGroup(g, regionList) && st.listOpen.GetUntracked()) {
				snap.Region, snap.Host = regionLyric, regionNow
				return snap, true
			}
			return snapTarget{}, false
		}
	}
	return snapTarget{}, false
}

// watchDock 原生拖拽（WindowDragOn）+ 左键按住状态检测：按住移动只记录几何，松开才判定一次。
func (st *state) watchDock() {
	st.scope.AfterFunc(120*time.Millisecond, func() {
		st.dockWatchTick()
		st.watchDock()
	})
}

// dockWatchTick 观察一拍（纯步进）：主窗/列表/歌词三窗实时位置同步进 frames（尺寸由 markAppMove 维护）；
// 仅「本窗左键按住期间发生位移，随后左键松开」才触发 snapRelease（真·释放才判，过程零干预）。
func (st *state) dockWatchTick() {
	if st.watching == nil {
		st.watching = map[string]bool{}
	}
	if st.lastSeen == nil {
		st.lastSeen = map[string]desktop.WindowFrame{}
	}
	g := st.dockGroups.GetUntracked()
	for _, key := range []string{"main", "lyric", "list"} {
		w := st.windowOf(key)
		if w == nil || w.Scope() == nil {
			continue
		}
		watchable := w.Visible()
		switch key {
		case "list":
			watchable = watchable && !inMainGroup(g, regionList) && st.listOpen.GetUntracked()
		case "lyric":
			watchable = watchable && !inMainGroup(g, regionLyric) && !inLyricListGroup(g) && st.lyricOpen.GetUntracked()
		}
		if !watchable {
			st.watching[key+".held"] = false
			st.watching[key+".moving"] = false
			continue
		}
		cur := st.watchFrame(key)
		if cur.Width == 0 && cur.X == 0 && cur.Y == 0 {
			continue // 几何未就绪
		}
		prev, had := st.lastSeen[key]
		st.lastSeen[key] = cur
		if st.frames == nil {
			st.frames = map[string]desktop.WindowFrame{}
		}
		held := core.MouseButtonHeld(w.Scope(), core.MouseButtonLeft)
		sizeChanged := had && (prev.Width != cur.Width || prev.Height != cur.Height)
		f := st.frames[key]
		f.X, f.Y, f.Move = cur.X, cur.Y, false
		// 按住拖边缩放时实时回写尺寸；非按住（应用 markAppMove 后平台回报滞后）不覆盖新尺寸
		if cur.Width != 0 && cur.Height != 0 && (f.Width == 0 || (held && sizeChanged)) {
			f.Width, f.Height = cur.Width, cur.Height
			if held {
				if key == "list" || key == "lyric" {
					region := map[string]string{"list": regionList, "lyric": regionLyric}[key]
					st.setSegSizeOnly(region, core.Point{X: cur.Width, Y: cur.Height})
				}
			}
		}
		st.frames[key] = f

		if held {
			st.watching[key+".held"] = true
			if had && (prev.X != cur.X || prev.Y != cur.Y) && !sizeChanged {
				st.watching[key+".moving"] = true // 仅位置移动视为拖拽，拖边缩放松手不触发磁吸
			}
			st.watching[key+".dragging"] = st.watching[key+".held"] && st.watching[key+".moving"]
			continue
		}
		released := st.watching[key+".held"] && st.watching[key+".moving"]
		st.watching[key+".held"] = false
		st.watching[key+".moving"] = false
		if !released && st.watching[key+".dragging"] {
			// 按键回报滞后（headless/事件丢失时 MouseUp 后仍报 held）：上一观察态为
			// 「按住+移动」、本拍已不按住 → 同样按松手处理，磁吸判定与不支持自动分离不丢。
			released = true
		}
		st.watching[key+".dragging"] = false
		if released {
			st.snapRelease(key)
		}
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

// armWatch 在区域窗显示时重置跟踪基线。
func (st *state) armWatch(key string) {
	if st.watching == nil {
		st.watching = map[string]bool{}
	}
	if st.lastSeen == nil {
		st.lastSeen = map[string]desktop.WindowFrame{}
	}
	w := st.windowOf(key)
	if w == nil {
		return
	}
	f := st.currentFrame(key)
	st.lastSeen[key] = f
	st.watching[key+".moving"] = false
	st.watching[key+".held"] = false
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

// edgeAllowed 方位值合法性：list/lyric 均支持四方向布局值（能否吸主窗由吸附判定与自动分离守卫负责）。
func edgeAllowed(region, edge string) bool {
	return (region == regionList || region == regionLyric) && validEdge(edge)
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

func validEdge(e string) bool {
	switch e {
	case "top", "bottom", "left", "right":
		return true
	}
	return false
}

func oppositeEdge(edge string) string {
	switch edge {
	case "top":
		return "bottom"
	case "bottom":
		return "top"
	case "left":
		return "right"
	case "right":
		return "left"
	}
	return "top"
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

func expandPos(x, y, ow, oh, nw, nh core.Points, edge string) (core.Points, core.Points) {
	switch edge {
	case "top":
		if d := nh - oh; d > 0 {
			y -= d
		}
	case "left":
		if d := nw - ow; d > 0 {
			x -= d
		}
	}
	return x, y
}

// dockDetachPlace 记录被拆区域、原宿主窗 key 与拆分前相对宿主的方位边。
type dockDetachPlace struct {
	region string
	host   string
	edge   string
}

// detachRegionNear 用户点击分离：记录被拆窗相对宿主的原磁吸边，走标准拆组后由 applyDock 一次性落位。
func (st *state) detachRegionNear(region string) {
	g := st.dockGroups.GetUntracked()
	idx := groupOf(g, region)
	if idx < 0 || len(g[idx]) <= 1 {
		return
	}
	host, edge := "main", st.edgeOf(region)
	if idx != 0 {
		if region != regionLyric {
			st.detachRegion(region)
			return
		}
		host, edge = "list", st.edgeOf(regionLyric)
	}
	st.detachPlaces = append(st.detachPlaces, dockDetachPlace{region: region, host: host, edge: edge})
	if region == regionLyric {
		st.lyricOpen.Set(true)
	}
	st.detachRegion(region)
}

// shrinkPos 点击分离宿主收缩补偿：拆左/上边时锚定宿主右/底边，剩余内容屏幕位置不跳。
func shrinkPos(x, y, ow, oh, nw, nh core.Points, edge string) (core.Points, core.Points) {
	switch edge {
	case "top":
		if d := oh - nh; d > 0 {
			y += d
		}
	case "left":
		if d := ow - nw; d > 0 {
			x += d
		}
	}
	return x, y
}

// safePlacePos 被拆窗贴在宿主新外框沿原磁吸边外侧 detachSafeGap（snapDist+5=25px）处。
func safePlacePos(hf desktop.WindowFrame, ww, wh core.Points, edge string) (core.Points, core.Points) {
	switch edge {
	case "left":
		return hf.X - ww - detachSafeGap, hf.Y
	case "right":
		return hf.X + hf.Width + detachSafeGap, hf.Y
	case "top":
		return hf.X, hf.Y - wh - detachSafeGap
	default:
		return hf.X, hf.Y + hf.Height + detachSafeGap
	}
}

func findDetachPlace(places []dockDetachPlace, region string) *dockDetachPlace {
	for i := range places {
		if places[i].region == region {
			return &places[i]
		}
	}
	return nil
}

// applyDock 按组合与方位调整三窗尺寸/显隐；合并/点击分离按指定边补偿宿主位置，分离落点一次性消费。
func (st *state) applyDock() {
	mainExp, listExp := st.mainExpandEdge, st.listExpandEdge
	st.mainExpandEdge, st.listExpandEdge = "", ""
	places := st.detachPlaces
	st.detachPlaces = nil
	mainShk, listShk := "", ""
	for _, p := range places {
		if p.host == "main" {
			mainShk = p.edge
		} else if p.host == "list" {
			listShk = p.edge
		}
	}
	if r := st.soloMainSideRegion(); r != "" {
		if r == regionLyric {
			st.lyricOpen.Set(true)
		}
		st.detachRegion(r)
		return
	}
	g := st.dockGroups.GetUntracked()
	lyricInNow := inMainGroup(g, regionLyric)
	listInNow := inMainGroup(g, regionList)
	paired := inLyricListGroup(g) && !lyricInNow

	if st.main != nil {
		f := st.currentFrame("main")
		w, h, _ := st.mainLayoutSizeDir()
		nx, ny := expandPos(f.X, f.Y, f.Width, f.Height, w, h, mainExp)
		if mainShk != "" {
			nx, ny = shrinkPos(f.X, f.Y, f.Width, f.Height, w, h, mainShk)
		}
		st.markAppMove("main", desktop.WindowFrame{X: nx, Y: ny, Width: w, Height: h})
	}

	if st.list != nil {
		if listInNow || !st.listOpen.GetUntracked() {
			st.list.Hide()
		} else {
			f := st.currentFrame("list")
			lw, lh, _ := st.listWindowLayout()
			nx, ny := expandPos(f.X, f.Y, f.Width, f.Height, lw, lh, listExp)
			if listShk != "" {
				nx, ny = shrinkPos(f.X, f.Y, f.Width, f.Height, lw, lh, listShk)
			}
			if p := findDetachPlace(places, regionList); p != nil && st.windowOf(p.host) != nil {
				nx, ny = safePlacePos(st.currentFrame(p.host), lw, lh, p.edge)
			}
			st.markAppMove("list", desktop.WindowFrame{X: nx, Y: ny, Width: lw, Height: lh})
			st.list.Show()
		}
	}

	if st.lyric != nil {
		if lyricInNow || paired || !st.lyricOpen.GetUntracked() {
			st.lyric.Hide()
		} else {
			f := st.currentFrame("lyric")
			sz := st.segSizeUntracked(regionLyric)
			if p := findDetachPlace(places, regionLyric); p != nil && sz.X > 0 && sz.Y > 0 && st.windowOf(p.host) != nil {
				px, py := safePlacePos(st.currentFrame(p.host), sz.X, sz.Y, p.edge)
				st.markAppMove("lyric", desktop.WindowFrame{X: px, Y: py, Width: sz.X, Height: sz.Y})
			} else if sz.X > 0 && sz.Y > 0 && (f.Width != sz.X || f.Height != sz.Y) {
				st.markAppMove("lyric", desktop.WindowFrame{X: f.X, Y: f.Y, Width: sz.X, Height: sz.Y})
			}
			st.lyric.Show()
		}
	}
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

// toggleDockRegion 磁吸切换：组内分离走近端落位、独立时吸向宿主（regionNow 全合/全拆保留内部调用），受支持磁吸开关约束。
func (st *state) toggleDockRegion(region string) {
	if !st.dockMagnetEnabled() {
		return
	}
	g := st.dockGroups.GetUntracked()
	if region == regionNow {
		if len(g) == 1 {
			st.setGroups([][]string{{regionNow}, {regionList}, {regionLyric}})
			st.notify("已全部分离：三区各自成窗（03 #10）")
		} else {
			st.listOpen.Set(true)
			st.lyricOpen.Set(true)
			st.setGroups([][]string{{regionNow, regionList, regionLyric}})
			st.applyDock()
			st.notify("已全部磁吸：内层标题栏隐藏（03 #10）")
		}
		return
	}
	idx := groupOf(g, region)
	if idx < 0 {
		return
	}
	if len(g[idx]) > 1 { // 主窗组或并排组内 → 摘出为独立区
		st.detachRegionNear(region)
		st.notify("已分离：" + regionName(region) + " 回到独立小窗（自带标题栏）")
		return
	}
	switch region {
	case regionList:
		st.listOpen.Set(true)
		st.mergeToNow(regionList)
		st.notify("已磁吸：列表区域 并入播放面板（03 #10）")
	case regionLyric:
		if inMainGroup(g, regionList) {
			st.listOpen.Set(true)
			st.lyricOpen.Set(true)
			st.mergeToNow(regionLyric)
			st.applyDock()
			st.notify("已磁吸：歌词区域 并入播放面板右侧（03 #10/#16）")
			return
		}
		li := groupOf(g, regionList)
		if li < 0 || !st.listOpen.GetUntracked() {
			return
		}
		st.lyricOpen.Set(true)
		st.mergeToListRegion(li)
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
	e := st.edgeOf(region)
	if region == regionList && !inMainGroup(g, regionLyric) && e != "top" && e != "bottom" {
		e = "bottom"
		st.setEdgeOnly(regionList, e)
	}
	st.mainExpandEdge = e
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
	st.listExpandEdge = st.edgeOf(regionLyric)
	st.setGroups(ng)
}

// startDockWatch 启动窗口拖拽观察循环（原生 WindowDrag + 左键按住/松开状态，无自绘跟手）。
func (st *state) startDockWatch() {
	if st.watching == nil {
		st.watching = map[string]bool{}
	}
	if st.lastSeen == nil {
		st.lastSeen = map[string]desktop.WindowFrame{}
	}
	for _, k := range []string{"main", "lyric", "list"} {
		st.watching[k+".on"] = true
		// 预热开启平台窗口级鼠标按键追踪（MouseButtonHeld 惰性订阅）。
		if w := st.windowOf(k); w != nil && w.Scope() != nil {
			_ = core.MouseButtonsDown(w.Scope())
		}
	}
	st.watchDock()
}
