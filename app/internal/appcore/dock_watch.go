package appcore

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"time"
)

// applyFrame 记录并应用窗口几何（frames 表是拖拽/吸附的唯一几何事实源；headless 的 Window.Frame() 不可靠，真机也避免与系统读回时序打架）。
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

// watchDock 原生拖拽（WindowDragOn）+ 左键按住状态检测：按住移动只记录几何，松开才判定一次。
func (st *state) watchDock() {
	st.scope.AfterFunc(120*time.Millisecond, func() {
		st.dockWatchTick()
		st.watchDock()
	})
}

// dockWatchTick 观察一拍（纯步进）：主窗/列表/歌词三窗实时位置同步进 frames（尺寸由 markAppMove 维护）；仅「本窗左键按住期间发生位移，随后左键松开」才触发 snapRelease（真·释放才判，过程零干预）。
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
			// 按键回报滞后（headless/事件丢失时 MouseUp 后仍报 held）：上一观察态为；「按住+移动」、本拍已不按住 → 同样按松手处理，磁吸判定与不支持自动分离不丢。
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
