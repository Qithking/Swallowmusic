// Package appmodel：磁吸布局的纯几何判定（不含窗口状态）。
package appmodel

// InLyricListGroup 歌词是否吸附在独立列表窗组合（用户规则：列表可单独与歌词磁吸）。
func InLyricListGroup(g [][]string) bool {
	for _, grp := range g {
		hasL, hasY := false, false
		for _, r := range grp {
			if r == RegionList {
				hasL = true
			}
			if r == RegionLyric {
				hasY = true
			}
		}
		if hasL && hasY {
			return true
		}
	}
	return false
}

// EdgeAllowed 方位值合法性：list/lyric 均支持四方向布局值（能否吸主窗由吸附判定与自动分离守卫负责）。
func EdgeAllowed(region, edge string) bool {
	return (region == RegionList || region == RegionLyric) && ValidEdge(edge)
}

func ValidEdge(e string) bool {
	switch e {
	case "top", "bottom", "left", "right":
		return true
	}
	return false
}

func OppositeEdge(edge string) string {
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

// InMainGroup 区域是否并入主窗（normGroups 保证首组恒含 now）。
func InMainGroup(groups [][]string, region string) bool {
	if region == RegionNow || len(groups) == 0 {
		return region == RegionNow
	}
	for _, r := range groups[0] {
		if r == region {
			return true
		}
	}
	return false
}
