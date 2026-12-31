package appcore

import "github.com/nsgo-dev/nsgo/core"

// mainLayoutSizeDir 计算主窗尺寸（body 尺寸即主窗尺寸，根方向恒 Column；标题栏在播放列表组合上方）。
func (st *state) mainLayoutSizeDir() (core.Points, core.Points, core.FlexDirection) {
	w, h, _ := st.mainBodySizeDir()
	return w, h, core.Column
}

// mainBodySizeDir 计算 body（标题栏+播放列表组合，再按方位拼歌词）的尺寸与方向。
func (st *state) mainBodySizeDir() (core.Points, core.Points, core.FlexDirection) {
	g := st.dockGroups.Get()
	listIn := inMainGroup(g, regionList) && st.listOpen.Get()
	lyricIn := inMainGroup(g, regionLyric)
	nowS := st.segSizeOf(regionNow)
	lEdge := st.edgeOf(regionList)
	yEdge := st.edgeOf(regionLyric)
	listSide := listIn && (lEdge == "left" || lEdge == "right")
	lyricSide := yEdge == "left" || yEdge == "right"

	if listSide && lyricIn && !lyricSide {
		ys := st.segSizeOf(regionLyric)
		pw, ph, _ := joinSize(nowS.X, nowS.Y, ys.X, ys.Y, yEdge)
		ls := st.segSizeOf(regionList)
		return joinSize(pw, ph+titleBarH, ls.X, ls.Y, lEdge)
	}
	w, h := nowS.X, nowS.Y
	dir := core.Column
	if listIn {
		ls := st.segSizeOf(regionList)
		w, h, dir = joinSize(w, h, ls.X, ls.Y, lEdge)
	}
	h += titleBarH
	if lyricIn {
		ys := st.segSizeOf(regionLyric)
		w, h, dir = joinSize(w, h, ys.X, ys.Y, yEdge)
	}
	return w, h, dir
}

// listWindowLayout 列表窗当前布局外框尺寸与方向（与 listRegionChildren 拼接严格一致）。
func (st *state) listWindowLayout() (core.Points, core.Points, core.FlexDirection) {
	g := st.dockGroups.Get()
	lS := st.segSizeOf(regionList)
	if inLyricListGroup(g) && !inMainGroup(g, regionLyric) {
		yEdge := st.edgeOf(regionLyric)
		yS := st.segSizeOf(regionLyric)
		effY := yS
		if yEdge == "left" || yEdge == "right" {
			effY.Y = lS.Y
		} else {
			effY.X = lS.X
		}
		return joinSize(lS.X, lS.Y, effY.X, effY.Y, yEdge)
	}
	return lS.X, lS.Y, core.Column
}
