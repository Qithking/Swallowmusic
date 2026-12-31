package appcore

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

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

// snapAtRelease 对释放位置做一次吸附判定（用户规则 2026-12-29，对称吸附）；· 列表窗 → 吸主窗；列表独立且歌词也独立时，拖近歌词窗 → 成 [list,lyric] 并排组；· 歌词窗 → 与列表并排时整组可吸主窗；列表在主窗时吸主窗；列表独立时吸列表窗成并排组；不得脱离列表单独吸主窗。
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

// snapAtMainRelease 拖主窗松手判定（03 #21）：仅允许把贴近主窗的独立列表（或列表+歌词并排组）；并入主窗（①/④），或列表已在主窗时把贴近的独立歌词并入主窗（②）；禁止主窗单独吸歌词。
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
