package appcore

import (
	"github.com/nsgo-dev/nsgo/desktop"
)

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
