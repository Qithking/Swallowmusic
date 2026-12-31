package appcore

import (
	"fmt"
	"github.com/nsgo-dev/nsgo/core"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"swallowmusic/internal/library"
	"swallowmusic/internal/storage"
	"time"
)

// appendDropped 把绝对路径并入已拖入列表（去重，保序）。
func appendDropped(app *core.Scope, st *state, paths []string) {
	app.Post(func() {
		cur := st.dropped.Get()
		for _, p := range paths {
			if !slices.Contains(cur, p) {
				cur = append(cur, p)
			}
		}
		st.dropped.Set(cur)
	})
}

// openStorage 打开数据目录下的库并迁移，返回一行状态文本（在引擎 goroutine 里调用）。dir 为空时取平台默认数据目录；测试可注入临时目录以免污染用户数据。
func openStorage(dir string) string {
	if dir == "" {
		dir = storage.AppDataDir()
	}
	handle, err := storage.Open(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[R14] 打开 SQLite 失败: %v\n", err)
		return "打开失败: " + err.Error()
	}
	db = handle
	v, err := handle.SchemaVersion()
	if err != nil {
		return "版本读取失败: " + err.Error()
	}
	fmt.Printf("[R14] SQLite 就绪: %s (schema_version=%d)\n", handle.Path(), v)
	return fmt.Sprintf("%s · v%d", filepath.Base(handle.Path()), v)
}

// intakeFiles 扫描拖入文件入库并入队（R05 拖拽入口）。
func (st *state) intakeFiles(paths []string) {
	if st.ps == nil || db == nil {
		return
	}
	tr := storage.NewTrackRepo(db)
	var ts []storage.Track
	for _, p := range paths {
		m, err := library.Scan(p)
		if err != nil {
			continue
		}
		ts = append(ts, storage.Track{
			Path: filepath.Clean(p), Title: m.Title, Artist: m.Artist, Album: m.Album,
			Year: int64(m.Year), DurationMS: m.DurationMS, Format: m.Format,
			SampleRate: m.SampleRate, BitDepth: m.BitDepth, BitrateKbps: m.BitrateKbps,
			SizeBytes: m.SizeBytes, CoverKind: m.CoverKind, CoverHash: m.CoverHash,
			LyricState: m.LyricState, MTimeMS: m.MTimeMS, IndexedAt: time.Now().UnixMilli(),
		})
	}
	if len(ts) == 0 {
		return
	}
	if _, _, err := tr.UpsertBatch(ts); err != nil {
		return
	}
	_ = st.ps.Enqueue(idsByPaths(tr, ts))
	if !st.ps.Playing() {
		_ = st.ps.Play()
	}
}

// reloadFolders 从库刷新文件夹列表 signal。
func (st *state) reloadFolders() {
	if st.ls == nil {
		return
	}
	if fl, err := st.ls.Folders(); err == nil {
		st.folders.Set(fl)
	}
}

// rescanAll 重新扫描全部音乐库文件夹（R01 ④，同步版本；UI 入口走 rescanAllAsync）。
func (st *state) rescanAll() {
	if st.ls == nil {
		return
	}
	fl, err := st.ls.Folders()
	if err != nil {
		return
	}
	for _, f := range fl {
		_ = st.ls.Rescan(f.ID)
	}
	st.reloadFolders()
	st.refreshQueue()
}

// runLibraryTask 在后台线程执行耗时的音乐库操作（扫描/重建），完成后回主线程刷新界面。同一时刻只允许一个任务（libBusy 非空时忽略新请求），避免重复扫描与 UI 阻塞。
func (st *state) runLibraryTask(label string, fn func() string) {
	if st.libBusy != nil && st.libBusy.GetUntracked() != "" {
		return
	}
	if st.libBusy != nil {
		st.libBusy.Set(label)
	}
	finish := func(msg string) {
		if st.libBusy != nil {
			st.libBusy.Set("")
		}
		st.reloadFolders()
		st.refreshQueue()
		st.pruneLyricCache() // R10/R14：扫描/重建后清掉失效曲目的歌词缓存
		if msg != "" {
			st.notify(msg)
		}
	}
	if st.scope == nil {
		finish(fn())
		return
	}
	go func() {
		msg := fn()
		st.scope.Post(func() { finish(msg) })
	}()
}

// addFolderPaths 后台添加音乐文件夹并扫描入库（AddFolder 内部已含扫描，不重复 Rescan）。
func (st *state) addFolderPaths(paths []string) {
	if st.ls == nil || len(paths) == 0 {
		return
	}
	clean := make([]string, 0, len(paths))
	for _, p := range paths {
		if p != "" {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return
	}
	st.runLibraryTask("正在扫描音乐库…", func() string {
		n := 0
		for _, p := range clean {
			if _, err := st.ls.AddFolder(p); err == nil {
				n++
			}
		}
		if n > 0 {
			return "已添加 " + strconv.Itoa(n) + " 个文件夹并扫描入库（R01 ①）"
		}
		return ""
	})
}

// rescanAllAsync 后台重新扫描全部音乐库文件夹（UI 入口，不阻塞界面）。
func (st *state) rescanAllAsync() {
	if st.ls == nil {
		return
	}
	st.runLibraryTask("正在重新扫描音乐库…", func() string {
		fl, err := st.ls.Folders()
		if err != nil {
			return ""
		}
		for _, f := range fl {
			_ = st.ls.Rescan(f.ID)
		}
		return "重新扫描完成"
	})
}

// rebuildDBAsync 后台执行数据库完整性检查与损坏重建（R14 ②）。
func (st *state) rebuildDBAsync() {
	if db == nil {
		return
	}
	st.runLibraryTask("正在检查并重建数据库…", func() string {
		res, err := db.CheckAndRebuild()
		if err != nil {
			return "重建数据库失败：" + err.Error()
		}
		if res.Rebuilt {
			return "数据库已重建（原库已备份），音乐库需重新扫描"
		}
		return "数据库检查通过，无需重建"
	})
}
