package appcore

import (
	"github.com/nsgo-dev/nsgo/core"
	"path/filepath"
	"strconv"
	"strings"
	"swallowmusic/internal/library"
	"swallowmusic/internal/storage"
	"time"
)

// queueEqual 队列视图相等（长度 + 每项 ID/当前标记）。
func queueEqual(a, b []fakeTrack) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] { // 全字段值比较：显示字段变化必须触发重渲染（真机时长 0:00 教训）
			return false
		}
	}
	return true
}

// seedDemo 空库时把演示队列写入 storage 并入队（对齐定稿 R02）。
func (st *state) seedDemo() {
	if st.ps == nil || db == nil {
		return
	}
	tr := storage.NewTrackRepo(db)
	ts := make([]storage.Track, 0, len(queueTracks))
	for _, f := range queueTracks {
		ts = append(ts, storage.Track{
			Path: filepath.Join("/demo", f.File), Title: f.Title, Artist: f.Artist, Album: f.Album,
			Year: int64(f.Year), DurationMS: int64(f.Dur) * 1000, Format: strings.ToLower(f.Fmt),
			SampleRate: int64(f.SR), BitrateKbps: int64(f.Kbps), SizeBytes: int64(f.SizeMB * 1e6),
		})
	}
	if _, _, err := tr.UpsertBatch(ts); err != nil {
		return
	}
	_ = st.ps.SetQueue(idsByPaths(tr, ts))
}

// idsByPaths 按 path 从库取回 id（保持入参顺序）。
func idsByPaths(tr *storage.TrackRepo, ts []storage.Track) []int64 {
	list, err := tr.Query(storage.QuerySpec{View: storage.ViewLibrary})
	if err != nil {
		return nil
	}
	byPath := make(map[string]int64, len(list))
	for _, x := range list {
		byPath[x.Path] = x.ID
	}
	ids := make([]int64, 0, len(ts))
	for _, t := range ts {
		if id, ok := byPath[t.Path]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// syncFromPlayer 把内核状态同步到界面 signal。
func (st *state) syncFromPlayer() {
	if st.ps == nil {
		return
	}
	st.playing.Set(st.ps.Playing())
	st.mode.Set(modeIndex(st.ps.Mode()))
	st.muted.Set(st.ps.Muted())
	st.volume.Set(st.ps.Volume())
	if st.stream != nil { // 流式播放时位置以输出帧为准；ps.Position 只在假时钟路径推进
		st.elapsed.Set(st.stream.Position())
	} else {
		st.elapsed.Set(st.ps.Position())
	}
	if t, ok := st.ps.Current(); ok {
		st.title.Set(t.Title)
		st.artist.Set(t.Artist)
		st.album.Set(t.Album)
		st.year.Set(int(t.Year))
		st.total.Set(time.Duration(t.DurationMS) * time.Millisecond)
		if t.ID != st.lyricTrackID {
			st.lyricTrackID = t.ID
			st.loadLyric(t)
			st.loadCover(t)
			if t.ID != st.streamTrackID {
				// 从内核记录的位置起流：启动续播恢复上次进度（R19），普通切歌位置为 0。
				st.startStreamAt(t, st.ps.Position())
			}
		}
	}
	st.refreshQueue()
	st.updateTrayText() // R24：托盘文本随曲目/播放态同步
	if st.lyricOpen.GetUntracked() {
		if c := library.CurrentIndex(st.lyricLines.GetUntracked(), st.elapsed.GetUntracked()); c >= 0 {
			y := float32(c)*30 - 188
			if y < 0 {
				y = 0
			}
			st.lyricRef.ScrollTo(core.Point{Y: core.Points(y)}, true)
		}
	}
}

// refreshQueue 从内核队列 + 库重建列表视图模型。
func (st *state) refreshQueue() {
	if st.ps == nil || db == nil {
		return
	}
	view := storage.ViewQueue
	switch st.libView.GetUntracked() {
	case "library":
		view = storage.ViewLibrary
	case "fav":
		view = storage.ViewFavs
	}
	spec := storage.QuerySpec{View: view, Search: st.query.GetUntracked()}
	if s := st.sort.GetUntracked(); s.Column != "" {
		spec.Sort = s
	} else if view == storage.ViewQueue {
		spec.Sort = storage.Sort{Column: "position"} // 队列默认按入队位置（R05）
	}
	list, err := storage.NewTrackRepo(db).Query(spec)
	if err != nil {
		return
	}
	cur := st.ps.CurrentID()
	favSet := map[int64]bool{}
	if ids, ferr := storage.NewFavRepo(db).List(); ferr == nil {
		for _, id := range ids {
			favSet[id] = true
		}
	}
	views := make([]fakeTrack, 0, len(list))
	for _, t := range list {
		views = append(views, viewTrack(t, t.ID == cur, favSet[t.ID]))
	}
	if st.libView.GetUntracked() != "queue" && st.selID.GetUntracked() != "" {
		st.selID.Set("") // 选中态只服务播放队列的上移/下移，其他页签不保留无效选中
	}
	st.queue.Set(views)
	if st.fav != nil && cur != 0 {
		st.fav.Set(favSet[cur])
	}
	// 选中行不在当前视图（被删/被滤）即清（工具条目标随之失效）
	if id := st.selID.GetUntracked(); id != "" {
		hit := false
		for _, v := range views {
			if v.ID == id {
				hit = true
				break
			}
		}
		if !hit {
			st.selID.Set("")
		}
	}
}

// setSort 列头排序：同键翻转方向，异键升序起（R01 ②）；落 ui_state 持久化。
func (st *state) setSort(column string) {
	cur := st.sort.GetUntracked()
	next := storage.Sort{Column: column}
	if cur.Column == column {
		next = storage.Sort{Column: column, Desc: !cur.Desc}
	}
	st.sort.Set(next)
	if db != nil {
		_ = storage.NewUiStateRepo(db).Set("listSort", next)
	}
	st.refreshQueue()
	label := map[string]string{"track_no": "曲目号", "title": "标题", "bitrate_kbps": "码率", "duration_ms": "时长"}[column]
	dir := "升序"
	if next.Desc {
		dir = "降序"
	}
	st.notify("按" + label + dir + "排列（R01 ②）")
}

// loadListSort 启动恢复排序（ui_state.listSort，非法键丢弃；R02/R14 界面状态持久化）。
func (st *state) loadListSort() {
	if db == nil {
		return
	}
	var s storage.Sort
	if err := storage.NewUiStateRepo(db).GetInto("listSort", &s); err != nil || s.Column == "" {
		return
	}
	ok := false
	for _, c := range storage.SortColumns() {
		if c == s.Column {
			ok = true
			break
		}
	}
	if ok {
		st.sort.Set(s)
	}
}

// tbAdd 工具条「+」：当前视图全部可播曲目入队（队列视图=整库补入去重，R05 ①）。
func (st *state) tbAdd() {
	if st.ps == nil || db == nil {
		return
	}
	view := storage.ViewLibrary
	if st.libView.GetUntracked() == "fav" {
		view = storage.ViewFavs
	}
	list, err := storage.NewTrackRepo(db).Query(storage.QuerySpec{View: view})
	if err != nil {
		return
	}
	ids := make([]int64, 0, len(list))
	for _, t := range list {
		if !t.Stale && !t.Unsupported && t.DurationMS > 0 {
			ids = append(ids, t.ID)
		}
	}
	if len(ids) == 0 {
		st.notify("没有可加入的曲目：库为空或已全在队列")
		return
	}
	before := map[int64]bool{}
	for _, id := range st.ps.Queue() {
		before[id] = true
	}
	fresh := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !before[id] {
			fresh = append(fresh, id)
		}
	}
	if len(fresh) == 0 {
		st.notify("队列已包含全部可播放曲目")
		return
	}
	_ = st.ps.Enqueue(fresh)
	st.syncFromPlayer()
	st.refreshQueue()
	st.notify("已把 " + strconv.Itoa(len(fresh)) + " 首加入队列（R05 ①）")
}

// toggleCurrentFav 收藏/取消收藏当前播放曲目（写入 favs 表，R14）。
func (st *state) toggleCurrentFav() {
	if st.ps == nil || db == nil {
		st.fav.Set(!st.fav.GetUntracked())
		return
	}
	t, ok := st.ps.Current()
	if !ok {
		return
	}
	fav, err := storage.NewFavRepo(db).Toggle(t.ID)
	if err != nil {
		st.notify("收藏失败：" + err.Error())
		return
	}
	st.fav.Set(fav)
	if fav {
		st.notify("已收藏，可在「我的收藏」查看")
	} else {
		st.notify("已取消收藏")
	}
	st.refreshQueue()
}

// toggleFavID 按曲目 id 收藏/取消收藏（列表收藏操作列）。
func (st *state) toggleFavID(id string) {
	if db == nil {
		return
	}
	tid, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return
	}
	fav, err := storage.NewFavRepo(db).Toggle(tid)
	if err != nil {
		st.notify("收藏失败：" + err.Error())
		return
	}
	if st.ps != nil && st.ps.CurrentID() == tid {
		st.fav.Set(fav)
	}
	if fav {
		st.notify("已收藏")
	} else {
		st.notify("已取消收藏")
	}
	st.refreshQueue()
}

func (st *state) tbRemove() {
	id := st.selID.GetUntracked()
	if id == "" {
		st.notify("先单击选中一行，再移除")
		return
	}
	st.removeID(id)
}

// removeID 按 id 从当前视图移除（队列=出队，收藏=取消收藏，音乐库=移除曲目记录）。
func (st *state) removeID(id string) {
	tid, err := strconv.ParseInt(id, 10, 64)
	if err != nil || db == nil {
		return
	}
	view := st.libView.GetUntracked()
	if view == "queue" {
		if pos := indexOfID(st.ps.Queue(), tid); pos >= 0 {
			_ = st.ps.Remove(pos)
		}
		st.notify("已移出队列")
	} else if view == "fav" {
		_ = storage.NewFavRepo(db).Remove(tid)
		st.notify("已取消收藏（音乐库保留该曲目）")
	} else {
		if tid == st.ps.CurrentID() {
			st.notify("正在播放的曲目不能移除，先移出队列或播别的")
			return
		}
		if err := storage.NewTrackRepo(db).Remove(tid); err != nil {
			st.notify("移除失败：" + err.Error())
			return
		}
		st.notify("已从音乐库移除（文件仍在磁盘，重扫会回来）")
	}
	st.selID.Set("")
	st.syncFromPlayer()
	st.refreshQueue()
}

// tbMoveSel 工具条「↑/↓」：队列内移动选中行（R05 ②）。
func (st *state) tbMoveSel(delta int) {
	if st.ps == nil || st.libView.GetUntracked() != "queue" {
		st.notify("仅播放队列可调整顺序（R05 ②）")
		return
	}
	id := st.selID.GetUntracked()
	if id == "" {
		st.notify("先单击选中一行，再上移 / 下移")
		return
	}
	tid, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return
	}
	i := indexOfID(st.ps.Queue(), tid)
	if i < 0 {
		return
	}
	to := i + delta
	if to < 0 {
		st.notify("已经是第一首")
		return
	}
	if to >= st.ps.Len() {
		st.notify("已经是最后一首")
		return
	}
	// player.Move 语义=「移除后插入到 to」：目标直接 i±1（原型 JS 的 +2 是其 splice 锚点差异）
	_ = st.ps.Move(i, to)
	// 队列视图若仍按列排序（如标题/时长），上移下移只改播放顺序、界面行不会移动；用户看起来像按钮无效；移动后恢复队列默认顺序（position），让结果立即可见。
	resetSort := st.sort.GetUntracked().Column != ""
	if resetSort {
		st.sort.Set(storage.Sort{})
		if db != nil {
			_ = storage.NewUiStateRepo(db).Set("listSort", storage.Sort{})
		}
	}
	st.syncFromPlayer()
	st.refreshQueue()
	msg := "已上移，按新顺序播放（R05 ②）"
	if delta > 0 {
		msg = "已下移，按新顺序播放（R05 ②）"
	}
	if resetSort {
		msg = "已恢复队列顺序，" + msg
	}
	st.notify(msg)
}

// clearQueueNow 确认后清空当前 tab 对应列表（R05 ③）。
func (st *state) clearQueueNow() {
	if st.ps == nil || db == nil {
		return
	}
	switch st.libView.GetUntracked() {
	case "queue":
		_ = st.ps.Clear()
		st.stopStream() // 清空即停流（R05 ③）
		st.notify("队列已清空，播放已停止（R05 ③）")
	case "fav":
		ids, _ := storage.NewFavRepo(db).List()
		for _, id := range ids {
			_ = storage.NewFavRepo(db).Remove(id)
		}
		st.notify("已清空收藏列表（音乐库不受影响）")
	default: // library：清空=移除库内全部条目记录（文件不动）
		st.notify("音乐库不支持清空，请移除文件夹（设置·音乐库）")
		return
	}
	st.selID.Set("")
	st.syncFromPlayer()
	st.refreshQueue()
}

// pickFolder 添加音乐文件夹（系统目录选择器 → AddFolder+Rescan，R01）。
func (st *state) pickFolder() {
	if st.ls == nil || st.scope == nil {
		return
	}
	st.scope.PickDirectories(core.PickDirectoriesOptions{Multiple: true, Title: "选择音乐文件夹"}, func(dirs []core.Directory, err error) {
		if err != nil {
			return
		}
		paths := make([]string, 0, len(dirs))
		for _, d := range dirs {
			if d.Path != "" {
				paths = append(paths, d.Path)
			}
		}
		st.addFolderPaths(paths)
	})
}

// indexOfID 队列内查曲目位置（-1=不在）。
func indexOfID(ids []int64, id int64) int {
	for i, v := range ids {
		if v == id {
			return i
		}
	}
	return -1
}
