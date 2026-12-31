package appcore

import (
	"fmt"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"swallowmusic/internal/player"
	"swallowmusic/internal/sleep"
	"time"
)

// setPlaying 切播放态并刷新系统播控。
func setPlaying(st *state, on bool) {
	if st.ps != nil {
		if on {
			_ = st.ps.Play()
			if st.stream != nil {
				_ = st.stream.Play()
			}
		} else {
			st.saveStreamPosition() // 暂停前回写真实流位置，Pause 落库才是当前位置（R14/R19）
			_ = st.ps.Pause()
			if st.stream != nil {
				st.stream.Pause()
			}
		}
		st.syncFromPlayer()
	} else {
		st.playing.Set(on)
	}
	publishNowPlaying(st.scope, st)
	st.updateTrayText() // R24：播放/暂停切换驱动托盘滚动启停与回退
}

// toggleLyric 显示/隐藏歌词秀副窗并同步标题栏按钮态。
func toggleLyric(cx *core.Scope, st *state) {
	open := !st.lyricOpen.GetUntracked()
	g := st.dockGroups.GetUntracked()
	st.lyricOpen.Set(open)
	if !open && (inMainGroup(g, regionLyric) || inLyricListGroup(g)) {
		st.detachRegion(regionLyric)
	}
	st.applyDock()
}

// setListOpen 列表显隐（F2）：只改列表显隐，组合守卫统一由 applyDock 处理。
func (st *state) setListOpen(open bool) {
	if st.listOpen.GetUntracked() == open {
		return
	}
	st.listOpen.Set(open)
	st.applyDock()
}

// showSettings 打开设置小窗并置前。
func showSettings(st *state) {
	if st.settings != nil {
		st.settings.Show()
		st.settings.Focus()
	}
}

// nextTrack / prevTrack 优先走播放内核，无内核时回退演示队列。
func nextTrack(st *state) {
	if st.ps != nil {
		st.clearPreload()
		_ = st.ps.Next()
		if st.stream != nil && st.ps.CurrentID() == st.streamTrackID {
			seekTo(st, 0) // 同曲（单曲循环/仅一首）：从头播
		} else {
			st.syncFromPlayer()
		}
		publishNowPlaying(st.scope, st)
		return
	}
	applyTrack(st, currentTrackIndex(st)+1)
}

func prevTrack(st *state) {
	if st.ps != nil {
		st.clearPreload()
		_ = st.ps.Prev()
		if st.stream != nil && st.ps.CurrentID() == st.streamTrackID {
			seekTo(st, 0)
		} else {
			st.syncFromPlayer()
		}
		publishNowPlaying(st.scope, st)
		return
	}
	applyTrack(st, currentTrackIndex(st)-1)
}

// applyTrack 把演示队列第 i 首写入状态并重置进度（回退路径）。
func applyTrack(st *state, i int) {
	if len(queueTracks) == 0 {
		return
	}
	i = ((i % len(queueTracks)) + len(queueTracks)) % len(queueTracks)
	t := queueTracks[i]
	st.title.Set(t.Title)
	st.artist.Set(t.Artist)
	st.album.Set(t.Album)
	st.year.Set(t.Year)
	st.total.Set(time.Duration(t.Dur) * time.Second)
	st.elapsed.Set(0)
	publishNowPlaying(st.scope, st)
}

func currentTrackIndex(st *state) int {
	title := st.title.GetUntracked()
	for i, t := range queueTracks {
		if t.Title == title {
			return i
		}
	}
	return 0
}

// modeIndex/modeName 内核模式 ↔ fakeModes 下标。
func modeIndex(m string) int {
	switch m {
	case player.Repeat:
		return 1
	case player.One:
		return 2
	case player.Shuffle:
		return 3
	default:
		return 0
	}
}

func modeName(i int) string {
	switch i {
	case 1:
		return player.Repeat
	case 2:
		return player.One
	case 3:
		return player.Shuffle
	default:
		return player.Order
	}
}

// tbRemove 工具条「−」：从当前 tab 列表移除选中曲目（R05）。togglePin 切换窗口置顶（浮于普通窗口之上）。
func (st *state) togglePin(key string) {
	var sig *core.Signal[bool]
	switch key {
	case "main":
		sig = st.pinMain
	case "list":
		sig = st.pinList
	case "lyric":
		sig = st.pinLyric
	default:
		return
	}
	if sig == nil {
		return
	}
	on := !sig.GetUntracked()
	sig.Set(on)
	if w := st.windowOf(key); w != nil && w.Scope() != nil {
		level := desktop.WindowLevelNormal
		if on {
			level = desktop.WindowLevelFloating
		}
		desktop.SetWindowLevel(w.Scope(), level)
	}
	if on {
		st.notify("已置顶当前窗口")
	} else {
		st.notify("已取消置顶")
	}
}

// setMode 切播放模式（走内核）。
func setMode(st *state, idx int) {
	if st.ps != nil {
		_ = st.ps.SetMode(modeName(idx))
		st.syncFromPlayer()
		return
	}
	st.mode.Set(idx % len(fakeModes))
}

// toggleMute 静音切换（走内核）。
func toggleMute(st *state) {
	if st.ps != nil {
		_ = st.ps.ToggleMute()
		if st.stream != nil {
			st.stream.SetMuted(st.ps.Muted())
		}
		st.syncFromPlayer()
		return
	}
	st.muted.Set(!st.muted.GetUntracked())
}

// sleepAction 读设置的到点动作。
func sleepAction(st *state) sleep.Action {
	if st.setSvc != nil && st.setSvc.String("sleepAction", "pause") == "quit" {
		return sleep.Quit
	}
	return sleep.Pause
}

// sleepMenu 托盘「睡眠定时」子菜单（R20 仅预设档位 + 关闭）。
func sleepMenu(st *state) []core.MenuItem {
	items := make([]core.MenuItem, 0, len(sleep.Presets)+2)
	for _, m := range sleep.Presets {
		m := m
		items = append(items, core.MenuItem{Label: fmt.Sprintf("%d 分钟", m), OnSelect: func() { _ = st.sleep.Set(m, sleepAction(st)) }})
	}
	items = append(items, core.MenuItem{Separator: true}, core.MenuItem{Label: "关闭", OnSelect: func() { st.sleep.Cancel() }})
	return items
}

// seekTo 绝对跳转（R03 ②）：内核与流双写，UI 即时跟随。
func seekTo(st *state, pos time.Duration) {
	if st.ps == nil {
		return
	}
	pos = max(0, min(pos, st.total.Get()))
	_ = st.ps.Seek(pos)
	if st.stream != nil {
		st.clearPreload() // 预取下一曲若尚未播到边界，由 Seek 内部回退，稍后 tick 重新预取
		_ = st.stream.Seek(pos)
	}
	st.syncFromPlayer()
	st.npSeek++ // 进度不连续：强制重发 Now Playing 位置
	publishNowPlaying(st.scope, st)
}

// saveStreamPosition 把流式播放的真实进度回写内核并落库（R14/R19）。
func (st *state) saveStreamPosition() {
	if st.ps == nil || st.stream == nil {
		return
	}
	_ = st.ps.Seek(st.stream.Position())
	st.posSavedAt = time.Now()
}

// seekPos 当前真实播放位置：流式以输出帧为准（ps.Position 假时钟路径才推进）。
func seekPos(st *state) time.Duration {
	if st.stream != nil {
		return st.stream.Position()
	}
	return st.ps.Position()
}

// seekBy 相对跳转（R16 方向键 seek / R03）。
func seekBy(st *state, d time.Duration) {
	if st.ps == nil {
		return
	}
	seekTo(st, seekPos(st)+d)
}

// setVolumeBy 相对调音量（R16 上下键 / R03 ③）。
func setVolumeBy(st *state, delta int) {
	if st.ps == nil {
		return
	}
	_ = st.ps.SetVolume(st.ps.Volume() + delta)
	if st.stream != nil {
		st.stream.SetVolume(float32(st.ps.Volume()) / 100)
	}
	st.syncFromPlayer()
}
