// 仓储层测试（P3-3）：每个 repo 一组，全部 t.TempDir() + Open/Migrate 起干净库。
// 覆盖：upsert 幂等与批量计数、失效置位/恢复、队列顺序与事务回滚、play_state 单行、
// favs 幂等、settings JSON 往返、Query 搜索/排序白名单非法输入报错、外键级联删除。
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// ---------- helpers ----------

// newTestDB 起一个临时库（Open 自带 Migrate），t.Cleanup 关连接。
func newTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// seedDB 建文件夹 + 写曲目，返回 folderID 和 path→id 映射。
func seedDB(t *testing.T, db *DB, folder string, tracks ...Track) (int64, map[string]int64) {
	t.Helper()
	f, err := NewFolderRepo(db).Add(folder)
	if err != nil {
		t.Fatalf("Add(%q): %v", folder, err)
	}
	if len(tracks) > 0 {
		for i := range tracks {
			if tracks[i].FolderID == 0 {
				tracks[i].FolderID = f.ID
			}
			if strings.TrimSpace(tracks[i].Path) == "" {
				t.Fatalf("种子曲目第 %d 条缺 path", i)
			}
		}
		if _, _, err := NewTrackRepo(db).UpsertBatch(tracks); err != nil {
			t.Fatalf("UpsertBatch 种子: %v", err)
		}
	}
	return f.ID, trackIDs(t, db)
}

// trackIDs 读出全表 path→id。
func trackIDs(t *testing.T, db *DB) map[string]int64 {
	t.Helper()
	rows, err := db.Query(`SELECT path, id FROM tracks ORDER BY id`)
	if err != nil {
		t.Fatalf("读曲目 id: %v", err)
	}
	defer rows.Close()
	ids := map[string]int64{}
	for rows.Next() {
		var p string
		var id int64
		if err := rows.Scan(&p, &id); err != nil {
			t.Fatalf("扫描曲目 id: %v", err)
		}
		ids[p] = id
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("遍历曲目 id: %v", err)
	}
	return ids
}

func mustID(t *testing.T, db *DB, path string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`SELECT id FROM tracks WHERE path = ?`, path).Scan(&id); err != nil {
		t.Fatalf("查 %q 的 id: %v", path, err)
	}
	return id
}

// wantPath 是斜杠字面路径经 FolderRepo.Add 的 filepath.Clean 规范化后应落库的形态。
// Windows 上 Clean("/Music/Pop") = "\Music\Pop"（原生分隔符属预期行为，CI 教训是断言不得写死斜杠）。
func wantPath(p string) string { return filepath.Clean(p) }

func countRows(t *testing.T, db *DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatalf("统计 %s: %v", table, err)
	}
	return n
}

func mustGet(t *testing.T, r *TrackRepo, id int64) Track {
	t.Helper()
	tr, err := r.Get(id)
	if err != nil {
		t.Fatalf("Get(%d): %v", id, err)
	}
	return tr
}

func titles(ts []Track) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.Title)
	}
	return out
}

func idsOf(ts []Track) []int64 {
	out := make([]int64, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.ID)
	}
	return out
}

func pathsOf(ts []Track) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.Path)
	}
	return out
}

func containsInt(hay []int64, needle int64) bool {
	for _, v := range hay {
		if v == needle {
			return true
		}
	}
	return false
}

func containsStr(hay []string, needle string) bool {
	for _, v := range hay {
		if v == needle {
			return true
		}
	}
	return false
}

// intsToWords 把 id 列表转成可比对的字符串（PlayState 含切片，不能直接用 !=）。
func intsToWords(xs []int64) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		out = append(out, strconv.FormatInt(x, 10))
	}
	return out
}

// setFavTime 把收藏时间钉成给定值——毫秒时钟在同一批 Add 里会同值，
// 排序断言必须自己控制时间戳才有意义。
func setFavTime(t *testing.T, db *DB, trackID, ms int64) {
	t.Helper()
	if _, err := db.Exec(`UPDATE favs SET added_at = ? WHERE track_id = ?`, ms, trackID); err != nil {
		t.Fatalf("设置收藏时间: %v", err)
	}
}

// ---------- FolderRepo ----------

func TestFolderRepo(t *testing.T) {
	db := newTestDB(t)
	repo := NewFolderRepo(db)

	t.Run("空库 List 返回空切片", func(t *testing.T) {
		got, err := repo.List()
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if got == nil {
			t.Fatal("List 返回 nil，期望空切片")
		}
		if len(got) != 0 {
			t.Fatalf("List = %d 项, want 0", len(got))
		}
	})

	t.Run("Add 落库并返回结构体", func(t *testing.T) {
		got, err := repo.Add("/Music/Pop")
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		if got.ID == 0 {
			t.Error("Add 回来的 ID 为 0")
		}
		if got.Path != wantPath("/Music/Pop") {
			t.Errorf("Path = %q, want %q", got.Path, wantPath("/Music/Pop"))
		}
		if got.State != FolderStateActive {
			t.Errorf("State = %q, want %q", got.State, FolderStateActive)
		}
		if got.AddedAt <= 0 {
			t.Errorf("AddedAt = %d, 应为正的毫秒时间戳", got.AddedAt)
		}
	})

	t.Run("Add 幂等：重复路径返回已有行（R01 ①）", func(t *testing.T) {
		first, err := repo.Add("/Music/Rock")
		if err != nil {
			t.Fatalf("第一次 Add: %v", err)
		}
		for i := 0; i < 3; i++ {
			again, err := repo.Add("/Music/Rock")
			if err != nil {
				t.Fatalf("第 %d 次重复 Add: %v", i+2, err)
			}
			if again.ID != first.ID {
				t.Fatalf("重复 Add 得到不同 ID: %d vs %d", again.ID, first.ID)
			}
			if again.AddedAt != first.AddedAt {
				t.Errorf("重复 Add 刷新了 added_at: %d → %d", first.AddedAt, again.AddedAt)
			}
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM library_folders WHERE path = ?`, first.Path).Scan(&n); err != nil {
			t.Fatalf("统计: %v", err)
		}
		if n != 1 {
			t.Errorf("%q 有 %d 行, want 1", first.Path, n)
		}
	})

	t.Run("路径规范化：尾斜杠与脏路径同键", func(t *testing.T) {
		a, err := repo.Add("/Music/Jazz")
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		b, err := repo.Add("/Music/Jazz/")
		if err != nil {
			t.Fatalf("Add 带尾斜杠: %v", err)
		}
		c, err := repo.Add("/Music/./Jazz")
		if err != nil {
			t.Fatalf("Add 脏路径: %v", err)
		}
		if a.ID != b.ID || a.ID != c.ID {
			t.Errorf("同一路径的三种写法落到不同行: %d %d %d", a.ID, b.ID, c.ID)
		}
	})

	t.Run("空路径报 ErrEmptyPath", func(t *testing.T) {
		for _, p := range []string{"", "   ", ".", "./"} {
			if _, err := repo.Add(p); !errors.Is(err, ErrEmptyPath) {
				t.Errorf("Add(%q) err = %v, 期望 ErrEmptyPath", p, err)
			}
		}
	})

	t.Run("AddMissing 以 missing 状态落库", func(t *testing.T) {
		got, err := repo.AddMissing("/Volumes/Gone")
		if err != nil {
			t.Fatalf("AddMissing: %v", err)
		}
		if got.State != FolderStateMissing {
			t.Errorf("State = %q, want %q", got.State, FolderStateMissing)
		}
	})

	t.Run("SetState 校验取值", func(t *testing.T) {
		f, err := repo.Add("/Music/SetState")
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		if err := repo.SetState(f.ID, FolderStateMissing); err != nil {
			t.Fatalf("SetState(missing): %v", err)
		}
		if back, err := repo.Get(f.ID); err != nil || back.State != FolderStateMissing {
			t.Fatalf("Get = %+v err = %v", back, err)
		}
		if err := repo.SetState(f.ID, "banana"); err == nil {
			t.Error("SetState 非法状态应报错")
		}
		if err := repo.SetState(f.ID, FolderStateActive); err != nil {
			t.Fatalf("SetState(active): %v", err)
		}
	})

	t.Run("Get/Remove 不存在包装 ErrNoRows", func(t *testing.T) {
		if _, err := repo.Get(999999); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("Get(999999) err = %v, 期望 sql.ErrNoRows", err)
		}
		if err := repo.Remove(999999); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("Remove(999999) err = %v, 期望 sql.ErrNoRows", err)
		}
	})

	t.Run("List 按加入时间有序", func(t *testing.T) {
		fresh := newTestDB(t)
		fr := NewFolderRepo(fresh)
		got, err := fr.Add("/first")
		if err != nil {
			t.Fatalf("Add /first: %v", err)
		}
		second, err := fr.Add("/second")
		if err != nil {
			t.Fatalf("Add /second: %v", err)
		}
		// 钉住时间戳，避免同一毫秒内两条 added_at 相同导致顺序不稳定。
		if _, err := fresh.Exec(`UPDATE library_folders SET added_at = 1000 WHERE id = ?`, got.ID); err != nil {
			t.Fatalf("改时间戳: %v", err)
		}
		if _, err := fresh.Exec(`UPDATE library_folders SET added_at = 2000 WHERE id != ?`, got.ID); err != nil {
			t.Fatalf("改时间戳: %v", err)
		}
		list, err := fr.List()
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(list) != 2 || list[0].Path != got.Path || list[1].Path != second.Path {
			t.Errorf("List 顺序 = %+v", list)
		}
	})
}

// TestFolderRemoveCascades 单独一个库，专测「移除文件夹 → 一路级联清干净」（R01 ③）。
func TestFolderRemoveCascades(t *testing.T) {
	db := newTestDB(t)
	folders := NewFolderRepo(db)
	folderID, ids := seedDB(t, db, "/Music/Cascade",
		Track{Path: "/Music/Cascade/a.mp3", Title: "A", Format: "mp3"},
		Track{Path: "/Music/Cascade/b.mp3", Title: "B", Format: "mp3"},
	)
	a, b := ids["/Music/Cascade/a.mp3"], ids["/Music/Cascade/b.mp3"]

	// 把 a 挂到队列/收藏/歌词三处，b 也进队列，验证级联链 tracks → 各表。
	if err := NewQueueRepo(db).Save([]int64{a, b}); err != nil {
		t.Fatalf("Save 队列: %v", err)
	}
	if err := NewFavRepo(db).Add(a); err != nil {
		t.Fatalf("Add 收藏: %v", err)
	}
	if err := NewLyricsCacheRepo(db).Put(&LyricCacheEntry{TrackID: a, Content: "[00:01]x"}); err != nil {
		t.Fatalf("Put 歌词: %v", err)
	}
	if err := NewPlayStateRepo(db).Save(&PlayState{TrackID: a, Mode: ModeOrder}); err != nil {
		t.Fatalf("Save 播放状态: %v", err)
	}
	if folderID <= 0 {
		t.Fatal("seedDB 返回的 folder id 非法")
	}

	if err := folders.Remove(folderID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	for table, want := range map[string]int{
		"tracks": 0, "queue_items": 0, "favs": 0, "lyrics_cache": 0, "library_folders": 0,
	} {
		if n := countRows(t, db, table); n != want {
			t.Errorf("删除文件夹后 %s 残留 %d 行, want %d（外键级联未生效）", table, n, want)
		}
	}
	// play_state 的 track_id 没有外键（08 §三），保留原值由上层在启动恢复时判空。
	st, err := NewPlayStateRepo(db).Load()
	if err != nil {
		t.Fatalf("Load 播放状态: %v", err)
	}
	if st == nil || st.TrackID != a {
		t.Errorf("play_state 被意外改动: %+v err %v", st, err)
	}
	// 取色缓存按 cover_hash 存，与曲目解耦，不该被级联带走。
	if n := countRows(t, db, "color_cache"); n != 0 {
		t.Errorf("color_cache 行数 = %d, want 0", n)
	}
}

// ---------- TrackRepo：UpsertBatch / Get ----------

func TestTrackRepoUpsert(t *testing.T) {
	db := newTestDB(t)
	repo := NewTrackRepo(db)
	f, err := NewFolderRepo(db).Add("/Library")
	if err != nil {
		t.Fatalf("Add 文件夹: %v", err)
	}
	batch3 := []Track{
		{FolderID: f.ID, Path: "/Library/1.mp3", Title: "一", Artist: "甲", Album: "专", Format: "mp3", DurationMS: 1000},
		{FolderID: f.ID, Path: "/Library/2.flac", Title: "二", Artist: "乙", Album: "专", Format: "flac", DurationMS: 2000},
		{FolderID: f.ID, Path: "/Library/3.wav", Title: "三", Artist: "丙", Album: "专2", Format: "wav", DurationMS: 3000},
	}

	t.Run("首次批量全部记新增", func(t *testing.T) {
		added, updated, err := repo.UpsertBatch(batch3)
		if err != nil {
			t.Fatalf("UpsertBatch: %v", err)
		}
		if added != 3 || updated != 0 {
			t.Errorf("added,updated = %d,%d want 3,0", added, updated)
		}
	})

	t.Run("再扫同一批：零新增、全部记更新（R01 ④）", func(t *testing.T) {
		added, updated, err := repo.UpsertBatch(batch3)
		if err != nil {
			t.Fatalf("第二次 UpsertBatch: %v", err)
		}
		if added != 0 || updated != 3 {
			t.Errorf("added,updated = %d,%d want 0,3", added, updated)
		}
		if n := countRows(t, db, "tracks"); n != 3 {
			t.Errorf("重复扫描后共 %d 条, want 3（path 唯一键没去重）", n)
		}
	})

	t.Run("混合批次：新路径计新增、老路径计更新", func(t *testing.T) {
		added, updated, err := repo.UpsertBatch([]Track{
			{FolderID: f.ID, Path: "/Library/1.mp3", Title: "一改", Artist: "甲", Album: "专", Format: "mp3"},
			{FolderID: f.ID, Path: "/Library/4.mp3", Title: "四", Format: "mp3"},
			{FolderID: f.ID, Path: "/Library/5.mp3", Title: "五", Format: "mp3"},
		})
		if err != nil {
			t.Fatalf("UpsertBatch: %v", err)
		}
		if added != 2 || updated != 1 {
			t.Errorf("added,updated = %d,%d want 2,1", added, updated)
		}
		got := mustGet(t, repo, mustID(t, db, "/Library/1.mp3"))
		if got.Title != "一改" {
			t.Errorf("Title = %q, want 一改（冲突时没覆盖）", got.Title)
		}
	})

	t.Run("整行字段往返一致", func(t *testing.T) {
		want := Track{
			FolderID: f.ID, Path: "/Library/full.flac", Title: "全字段", Artist: "歌手", Album: "专辑",
			Year: 2024, TrackNo: 7, DurationMS: 250500, Format: "flac", SampleRate: 96000, BitDepth: 24,
			BitrateKbps: 1411, SizeBytes: 45000000, CoverKind: "embedded", CoverHash: "abc123",
			LyricState: "present", MTimeMS: 1700000000000, Unsupported: true, IndexedAt: 1700000000999,
		}
		if _, _, err := repo.UpsertBatch([]Track{want}); err != nil {
			t.Fatalf("UpsertBatch: %v", err)
		}
		want.ID = mustID(t, db, want.Path)
		got := mustGet(t, repo, want.ID)
		if got != want {
			t.Errorf("字段往返不一致:\n got %+v\nwant %+v", got, want)
		}
		if got.Stale {
			t.Error("新写入曲目不该带 stale")
		}
	})

	t.Run("indexed_at 为零时自动盖时间戳", func(t *testing.T) {
		if _, _, err := repo.UpsertBatch([]Track{{FolderID: f.ID, Path: "/Library/stamp.mp3", Title: "戳"}}); err != nil {
			t.Fatalf("UpsertBatch: %v", err)
		}
		id := mustID(t, db, "/Library/stamp.mp3")
		if got := mustGet(t, repo, id); got.IndexedAt <= 0 {
			t.Errorf("IndexedAt = %d, want > 0", got.IndexedAt)
		}
	})

	t.Run("空批次是 no-op", func(t *testing.T) {
		before := countRows(t, db, "tracks")
		for _, in := range [][]Track{nil, {}} {
			added, updated, err := repo.UpsertBatch(in)
			if err != nil {
				t.Fatalf("UpsertBatch(%v): %v", in, err)
			}
			if added != 0 || updated != 0 {
				t.Errorf("空批次计数 = %d,%d want 0,0", added, updated)
			}
		}
		if after := countRows(t, db, "tracks"); after != before {
			t.Errorf("空批次改动了行数: %d → %d", before, after)
		}
	})

	t.Run("批内重复 path 只新增一次", func(t *testing.T) {
		before := countRows(t, db, "tracks")
		added, updated, err := repo.UpsertBatch([]Track{
			{FolderID: f.ID, Path: "/Library/dup.mp3", Title: "重复"},
			{FolderID: f.ID, Path: "/Library/dup.mp3", Title: "重复"},
			{FolderID: f.ID, Path: "/Library/dup.mp3", Title: "重复"},
		})
		if err != nil {
			t.Fatalf("UpsertBatch: %v", err)
		}
		if added != 1 {
			t.Errorf("added = %d, want 1", added)
		}
		if updated != 2 {
			t.Errorf("updated = %d, want 2", updated)
		}
		if after := countRows(t, db, "tracks"); after != before+1 {
			t.Errorf("表行数 %d → %d, 期望只 +1", before, after)
		}
	})

	t.Run("缺 path 报错且整体回滚", func(t *testing.T) {
		before := countRows(t, db, "tracks")
		_, _, err := repo.UpsertBatch([]Track{
			{FolderID: f.ID, Path: "/Library/ok.mp3", Title: "OK"},
			{FolderID: f.ID, Path: "  "},
		})
		if err == nil {
			t.Fatal("缺 path 的批次应报错")
		}
		if !strings.Contains(err.Error(), "path") {
			t.Errorf("错误信息没提到 path: %v", err)
		}
		if after := countRows(t, db, "tracks"); after != before {
			t.Errorf("失败批次写入 %d 行（单事务没回滚）", after-before)
		}
		var half int
		if err := db.QueryRow(`SELECT count(*) FROM tracks WHERE path = ?`, "/Library/ok.mp3").Scan(&half); err != nil {
			t.Fatalf("查回滚残留: %v", err)
		}
		if half != 0 {
			t.Error("回滚后仍留下失败批次的首行")
		}
	})

	t.Run("外键：folder_id 指向不存在的文件夹报错", func(t *testing.T) {
		if _, _, err := repo.UpsertBatch([]Track{{FolderID: 424242, Path: "/tmp/orphan.mp3"}}); err == nil {
			t.Error("挂到不存在的文件夹应报外键错")
		}
	})

	t.Run("无归属曲目 folder_id=0 落 NULL", func(t *testing.T) {
		if _, _, err := repo.UpsertBatch([]Track{{Path: "/Downloads/drag.mp3", Title: "拖入"}}); err != nil {
			t.Fatalf("无归属 UpsertBatch: %v", err)
		}
		id := mustID(t, db, "/Downloads/drag.mp3")
		if got := mustGet(t, repo, id); got.FolderID != 0 {
			t.Errorf("FolderID = %d, want 0", got.FolderID)
		}
		var isNull int
		if err := db.QueryRow(`SELECT folder_id IS NULL FROM tracks WHERE id = ?`, id).Scan(&isNull); err != nil {
			t.Fatalf("查 NULL: %v", err)
		}
		if isNull != 1 {
			t.Error("无归属曲目的 folder_id 没落成 NULL")
		}
	})

	t.Run("冲突时不丢原 folder 归属", func(t *testing.T) {
		// 已有归属的曲目，二次扫描传 FolderID=0（NULL）也不该把归属抹掉。
		id := mustID(t, db, "/Library/1.mp3")
		if _, _, err := repo.UpsertBatch([]Track{{Path: "/Library/1.mp3", Title: "一"}}); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
		got := mustGet(t, repo, id)
		if got.FolderID != f.ID {
			t.Errorf("FolderID = %d, want 原归属 %d", got.FolderID, f.ID)
		}
	})

	t.Run("Get 不存在包装 sql.ErrNoRows", func(t *testing.T) {
		if _, err := repo.Get(987654); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("err = %v, 期望 sql.ErrNoRows", err)
		}
	})

	t.Run("批量 1000 首（R01 ① 规模口径）", func(t *testing.T) {
		fresh := newTestDB(t)
		fr, err := NewFolderRepo(fresh).Add("/Bulk")
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		batch := make([]Track, 0, 1000)
		for i := 0; i < 1000; i++ {
			batch = append(batch, Track{FolderID: fr.ID, Path: "/Bulk/" + strconv.Itoa(i) + ".mp3", Title: "T" + strconv.Itoa(i), Format: "mp3"})
		}
		tr := NewTrackRepo(fresh)
		added, _, err := tr.UpsertBatch(batch)
		if err != nil {
			t.Fatalf("批量 1000: %v", err)
		}
		if added != 1000 {
			t.Errorf("added = %d, want 1000", added)
		}
		if again, _, err := tr.UpsertBatch(batch); err != nil || again != 0 {
			t.Errorf("重扫 added = %d err = %v, want 0", again, err)
		}
		if n := countRows(t, fresh, "tracks"); n != 1000 {
			t.Errorf("表内 %d 行, want 1000", n)
		}
	})
}

// ---------- TrackRepo：失效标记 ----------

func TestTrackRepoStale(t *testing.T) {
	db := newTestDB(t)
	repo := NewTrackRepo(db)
	folderID, ids := seedDB(t, db, "/Stale",
		Track{Path: "/Stale/keep.mp3", Title: "留", Format: "mp3"},
		Track{Path: "/Stale/gone.mp3", Title: "删", Format: "mp3"},
		Track{Path: "/Stale/gone2.mp3", Title: "删二", Format: "mp3"},
	)
	otherID, other := seedDB(t, db, "/Other", Track{Path: "/Other/untouched.mp3", Title: "别动", Format: "mp3"})
	if otherID == folderID {
		t.Fatal("两个文件夹 id 撞了")
	}
	keep, gone, gone2 := ids["/Stale/keep.mp3"], ids["/Stale/gone.mp3"], ids["/Stale/gone2.mp3"]

	t.Run("未出现的置 stale=1 并返回置位数", func(t *testing.T) {
		n, err := repo.MarkStaleByAbsence(folderID, map[string]bool{"/Stale/keep.mp3": true})
		if err != nil {
			t.Fatalf("MarkStaleByAbsence: %v", err)
		}
		if n != 2 {
			t.Errorf("置位数 = %d, want 2", n)
		}
		if mustGet(t, repo, keep).Stale {
			t.Error("仍在的曲目被误标失效")
		}
		if !mustGet(t, repo, gone).Stale || !mustGet(t, repo, gone2).Stale {
			t.Error("消失的曲目没被标失效")
		}
		if mustGet(t, repo, other["/Other/untouched.mp3"]).Stale {
			t.Error("别的文件夹的曲目被误伤")
		}
	})

	t.Run("重复扫描不重复计数", func(t *testing.T) {
		n, err := repo.MarkStaleByAbsence(folderID, map[string]bool{"/Stale/keep.mp3": true})
		if err != nil {
			t.Fatalf("第二次 MarkStaleByAbsence: %v", err)
		}
		if n != 0 {
			t.Errorf("重复扫描置位数 = %d, want 0", n)
		}
	})

	t.Run("库视图滤掉失效条目（R01 ⑤）", func(t *testing.T) {
		got, err := repo.Query(QuerySpec{View: ViewLibrary})
		if err != nil {
			t.Fatalf("Query library: %v", err)
		}
		if containsStr(pathsOf(got), "/Stale/gone.mp3") {
			t.Errorf("库视图泄漏失效曲目: %v", pathsOf(got))
		}
		if len(got) != 2 { // keep + /Other/untouched
			t.Errorf("库视图 = %d 条 %v, want 2", len(got), pathsOf(got))
		}
	})

	t.Run("重新出现：Upsert 把 stale 清 0（R01）", func(t *testing.T) {
		added, updated, err := repo.UpsertBatch([]Track{
			{FolderID: folderID, Path: "/Stale/gone.mp3", Title: "删", Format: "mp3"},
		})
		if err != nil {
			t.Fatalf("恢复扫描: %v", err)
		}
		if added != 0 || updated != 1 {
			t.Errorf("added,updated = %d,%d want 0,1", added, updated)
		}
		if mustGet(t, repo, gone).Stale {
			t.Error("重新出现后仍是 stale=1")
		}
		got, err := repo.Query(QuerySpec{View: ViewLibrary, Search: "删"})
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		if len(got) != 1 || got[0].ID != gone {
			t.Errorf("恢复后库视图搜到 %v, want 仅 gone", pathsOf(got))
		}
	})

	t.Run("空 seen 集合＝该文件夹全量失效", func(t *testing.T) {
		n, err := repo.MarkStaleByAbsence(folderID, nil)
		if err != nil {
			t.Fatalf("MarkStaleByAbsence(nil): %v", err)
		}
		if n != 2 { // keep 与 gone 处于有效
			t.Errorf("置位数 = %d, want 2", n)
		}
		var alive int
		if err := db.QueryRow(`SELECT count(*) FROM tracks WHERE folder_id = ? AND stale = 0`, folderID).Scan(&alive); err != nil {
			t.Fatalf("统计: %v", err)
		}
		if alive != 0 {
			t.Errorf("空 seen 后仍有 %d 条未失效, want 0", alive)
		}
		if mustGet(t, repo, other["/Other/untouched.mp3"]).Stale {
			t.Error("别的文件夹被空 seen 误伤")
		}
	})

	t.Run("folderID<=0 只影响无归属曲目", func(t *testing.T) {
		if _, err := db.Exec(`UPDATE tracks SET stale = 0`); err != nil {
			t.Fatalf("复位 stale: %v", err)
		}
		if _, _, err := repo.UpsertBatch([]Track{
			{Path: "/Downloads/orphan.mp3", Title: "孤儿"},
			{Path: "/Downloads/orphan2.mp3", Title: "孤儿2"},
		}); err != nil {
			t.Fatalf("无归属 Upsert: %v", err)
		}
		n, err := repo.MarkStaleByAbsence(0, map[string]bool{"/Downloads/orphan.mp3": true})
		if err != nil {
			t.Fatalf("MarkStale 无归属: %v", err)
		}
		if n != 1 {
			t.Errorf("无归属置位数 = %d, want 1", n)
		}
		if !mustGet(t, repo, mustID(t, db, "/Downloads/orphan2.mp3")).Stale {
			t.Error("未见的无归属曲目没被置失效")
		}
		if mustGet(t, repo, mustID(t, db, "/Downloads/orphan.mp3")).Stale {
			t.Error("已见的无归属曲目被误置失效")
		}
		var foldered int
		if err := db.QueryRow(`SELECT count(*) FROM tracks WHERE folder_id IS NOT NULL AND stale = 1`).Scan(&foldered); err != nil {
			t.Fatalf("统计: %v", err)
		}
		if foldered != 0 {
			t.Errorf("无归属扫描误伤 %d 条有归属曲目", foldered)
		}
	})

	t.Run("ClearStale 单点清除", func(t *testing.T) {
		if _, err := db.Exec(`UPDATE tracks SET stale = 1 WHERE id = ?`, gone2); err != nil {
			t.Fatalf("置失效: %v", err)
		}
		if !mustGet(t, repo, gone2).Stale {
			t.Fatal("前置条件：gone2 应为失效")
		}
		if err := repo.ClearStale(gone2); err != nil {
			t.Fatalf("ClearStale: %v", err)
		}
		if mustGet(t, repo, gone2).Stale {
			t.Error("ClearStale 后仍失效")
		}
	})

	t.Run("seen 里的空串被忽略", func(t *testing.T) {
		// 此刻 gone2 有效（上面 ClearStale 过），gone 也有效（更早恢复过）。
		n, err := repo.MarkStaleByAbsence(folderID, map[string]bool{"": true, "/Stale/keep.mp3": true})
		if err != nil {
			t.Fatalf("MarkStale: %v", err)
		}
		if n != 2 { // gone 与 gone2 被置位
			t.Errorf("置位数 = %d, want 2", n)
		}
		if mustGet(t, repo, keep).Stale {
			t.Error("seen 里的 keep 不该被置失效")
		}
	})
}

// ---------- TrackRepo：Query ----------

func TestTrackRepoQuery(t *testing.T) {
	db := newTestDB(t)
	repo := NewTrackRepo(db)
	folderID, ids := seedDB(t, db, "/Query",
		Track{Path: "/Query/apple.mp3", Title: "Apple", Artist: "Beatles", Album: "Abbey", Format: "mp3", DurationMS: 300},
		Track{Path: "/Query/banana.mp3", Title: "banana", Artist: "Abba", Album: "Waterloo", Format: "mp3", DurationMS: 100},
		Track{Path: "/Query/cherry.mp3", Title: "Cherry", Artist: "Queen", Album: "Abbey", Format: "mp3", DurationMS: 200},
		Track{Path: "/Query/date.flac", Title: "Date", Artist: "beatles", Album: "Yeah", Format: "flac", DurationMS: 400, Year: 1999},
	)

	t.Run("零值 spec 走库视图与默认排序", func(t *testing.T) {
		got, err := repo.Query(QuerySpec{})
		if err != nil {
			t.Fatalf("Query 零值: %v", err)
		}
		if len(got) != 4 {
			t.Fatalf("行数 = %d, want 4", len(got))
		}
		want := []string{"Apple", "banana", "Cherry", "Date"}
		if strings.Join(titles(got), ",") != strings.Join(want, ",") {
			t.Errorf("默认排序 = %v, want %v（标题 NOCASE 升序）", titles(got), want)
		}
	})

	t.Run("搜索命中标题/艺术家/专辑", func(t *testing.T) {
		cases := []struct {
			search string
			want   int
		}{
			{"cherry", 1},
			{"abbey", 2}, // 专辑
			{"nope", 0},
			{"  Banana  ", 1}, // 前后空格裁掉
			{"ea", 2},         // Apple/beatles 的 artist、Date 的 artist… 实际命中 Beatles、beatles
		}
		for _, c := range cases {
			got, err := repo.Query(QuerySpec{Search: c.search})
			if err != nil {
				t.Fatalf("Search(%q): %v", c.search, err)
			}
			if len(got) != c.want {
				t.Errorf("Search(%q) = %d 条 %v, want %d", c.search, len(got), titles(got), c.want)
			}
		}
	})

	t.Run("搜索词里的通配符按字面匹配", func(t *testing.T) {
		if _, _, err := repo.UpsertBatch([]Track{
			{FolderID: folderID, Path: "/Query/pct.mp3", Title: "100% Love", Format: "mp3"},
			{FolderID: folderID, Path: "/Query/us.mp3", Title: "a_b", Format: "mp3"},
			{FolderID: folderID, Path: `/Query/bs.mp3`, Title: `C:\path\to`, Format: "mp3"},
		}); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
		for _, s := range []string{"100%", "a_b", "%", "_", `C:\path\to`, `\`} {
			got, err := repo.Query(QuerySpec{Search: s})
			if err != nil {
				t.Fatalf("Search(%q): %v", s, err)
			}
			if len(got) != 1 {
				t.Errorf("Search(%q) = %d 条 %v, want 1（通配符/转义符没按字面匹配）", s, len(got), titles(got))
			}
		}
	})

	t.Run("排序白名单外的列报错（防注入）", func(t *testing.T) {
		bad := []string{
			"title; DROP TABLE tracks",
			"1; DELETE FROM favs",
			"(SELECT 1)",
			"id, id",
			"id; --",
			"title ASC, (SELECT 1)",
			"path--",
			"/*x*/title",
			"不存在",
			"duration_ms) --",
			"title COLLATE NOCASE; DROP TABLE settings",
		}
		for _, col := range bad {
			_, err := repo.Query(QuerySpec{Sort: Sort{Column: col}})
			if !errors.Is(err, ErrUnknownSortColumn) {
				t.Errorf("Sort.Column=%q err = %v, 期望 ErrUnknownSortColumn", col, err)
			}
		}
		if n := countRows(t, db, "tracks"); n == 0 {
			t.Fatal("tracks 被注入打坏")
		}
		if n := countRows(t, db, "settings"); n < 0 {
			t.Fatal("settings 被注入打坏")
		}
		// 空列名/纯空白回落默认排序，不算错误。
		for _, col := range []string{"", " ", "  \t "} {
			if _, err := repo.Query(QuerySpec{Sort: Sort{Column: col}}); err != nil {
				t.Errorf("Sort.Column=%q 应回落默认排序, got %v", col, err)
			}
		}
		// Count 同样拦下非法列。
		if _, err := repo.Count(QuerySpec{Sort: Sort{Column: "bad; col"}}); !errors.Is(err, ErrUnknownSortColumn) {
			t.Errorf("Count 非法排序列 err = %v", err)
		}
		if _, err := repo.Query(QuerySpec{View: ViewQueue, Sort: Sort{Column: "f.added_at"}}); !errors.Is(err, ErrUnknownSortColumn) {
			t.Errorf("拼表名的列应被拒: %v", err)
		}
	})

	t.Run("搜索词只是字符串参数（注入无效）", func(t *testing.T) {
		before := countRows(t, db, "tracks")
		for _, s := range []string{"x'; DROP TABLE tracks; --", "' OR 1=1 --", "%' OR '%'='"} {
			got, err := repo.Query(QuerySpec{Search: s})
			if err != nil {
				t.Fatalf("Search(%q): %v", s, err)
			}
			if len(got) != 0 {
				t.Errorf("Search(%q) 命中 %d 条 %v, want 0", s, len(got), titles(got))
			}
		}
		if after := countRows(t, db, "tracks"); after != before {
			t.Errorf("tracks 行数 %d → %d，搜索词造成了破坏", before, after)
		}
	})

	t.Run("未知视图报 ErrUnknownView", func(t *testing.T) {
		for _, v := range []View{"trash", "LIBRARY", "all", "queue ", "Library"} {
			if _, err := repo.Query(QuerySpec{View: v}); !errors.Is(err, ErrUnknownView) {
				t.Errorf("View(%q) err = %v, 期望 ErrUnknownView", v, err)
			}
			if _, err := repo.Count(QuerySpec{View: v}); !errors.Is(err, ErrUnknownView) {
				t.Errorf("Count(%q) err = %v", v, err)
			}
		}
	})

	t.Run("负分页参数报 ErrInvalidPaging", func(t *testing.T) {
		for _, spec := range []QuerySpec{{Limit: -1}, {Offset: -5}, {Limit: -1, Offset: -1}} {
			if _, err := repo.Query(spec); !errors.Is(err, ErrInvalidPaging) {
				t.Errorf("%+v err = %v, 期望 ErrInvalidPaging", spec, err)
			}
			if _, err := repo.Count(spec); !errors.Is(err, ErrInvalidPaging) {
				t.Errorf("Count %+v err = %v", spec, err)
			}
		}
	})

	t.Run("排序列与方向", func(t *testing.T) {
		asc, err := repo.Query(QuerySpec{Sort: Sort{Column: "duration_ms"}})
		if err != nil {
			t.Fatalf("ASC: %v", err)
		}
		if asc[0].DurationMS >= asc[len(asc)-1].DurationMS {
			t.Errorf("升序不对: %v", idsOf(asc))
		}
		desc, err := repo.Query(QuerySpec{Sort: Sort{Column: "duration_ms", Desc: true}})
		if err != nil {
			t.Fatalf("DESC: %v", err)
		}
		if desc[0].DurationMS <= desc[len(desc)-1].DurationMS {
			t.Errorf("降序不对: %v", pathsOf(desc))
		}
		// 列名大小写不敏感。
		if _, err := repo.Query(QuerySpec{Sort: Sort{Column: "Duration_MS"}}); err != nil {
			t.Errorf("列名大小写混用应可用: %v", err)
		}
		// 白名单覆盖 tracks 的全部业务列 + 视图别名列。
		for _, col := range SortColumns() {
			if _, err := repo.Query(QuerySpec{Sort: Sort{Column: col}}); err != nil {
				t.Errorf("库视图排序列 %q 应合法: %v", col, err)
			}
			if _, err := repo.Query(QuerySpec{View: ViewQueue, Sort: Sort{Column: col}}); err != nil {
				t.Errorf("队列视图排序列 %q 应合法: %v", col, err)
			}
			if _, err := repo.Query(QuerySpec{View: ViewFavs, Sort: Sort{Column: col}}); err != nil {
				t.Errorf("收藏视图排序列 %q 应合法: %v", col, err)
			}
		}
	})

	t.Run("分页 Limit/Offset", func(t *testing.T) {
		all, err := repo.Query(QuerySpec{Sort: Sort{Column: "duration_ms"}})
		if err != nil {
			t.Fatalf("全量: %v", err)
		}
		if len(all) < 4 {
			t.Fatalf("前置数据不足: %d", len(all))
		}
		page, err := repo.Query(QuerySpec{Sort: Sort{Column: "duration_ms"}, Limit: 2, Offset: 1})
		if err != nil {
			t.Fatalf("分页: %v", err)
		}
		if len(page) != 2 {
			t.Errorf("页大小 = %d, want 2", len(page))
		}
		if page[0].ID != all[1].ID || page[1].ID != all[2].ID {
			t.Errorf("分页内容错位: %v vs 全量 %v", idsOf(page), idsOf(all))
		}
		empty, err := repo.Query(QuerySpec{Limit: 10, Offset: 1000})
		if err != nil {
			t.Fatalf("越界分页: %v", err)
		}
		if len(empty) != 0 {
			t.Errorf("越界分页 = %d 条, want 0", len(empty))
		}
	})

	t.Run("队列视图按入队位置排序（R05）", func(t *testing.T) {
		queue := NewQueueRepo(db)
		order := []int64{ids["/Query/date.flac"], ids["/Query/cherry.mp3"], ids["/Query/apple.mp3"]}
		if err := queue.Save(order); err != nil {
			t.Fatalf("Save: %v", err)
		}
		got, err := repo.Query(QuerySpec{View: ViewQueue})
		if err != nil {
			t.Fatalf("Query queue: %v", err)
		}
		if len(got) != 3 {
			t.Fatalf("队列视图 = %d 条, want 3", len(got))
		}
		for i, id := range order {
			if got[i].ID != id {
				t.Errorf("队列视图第 %d 项 = %d, want %d", i, got[i].ID, id)
			}
		}
		// 队列视图不受 stale 过滤影响。
		if _, err := repo.MarkStaleByAbsence(folderID, nil); err != nil {
			t.Fatalf("MarkStale: %v", err)
		}
		again, err := repo.Query(QuerySpec{View: ViewQueue})
		if err != nil {
			t.Fatalf("Query queue 失效后: %v", err)
		}
		if len(again) != 3 {
			t.Errorf("失效后队列视图 = %d 条, want 3", len(again))
		}
		if _, err := db.Exec(`UPDATE tracks SET stale = 0`); err != nil {
			t.Fatalf("复位: %v", err)
		}
	})

	t.Run("收藏视图按收藏时间排序（R14）", func(t *testing.T) {
		favs := NewFavRepo(db)
		banana, apple := ids["/Query/banana.mp3"], ids["/Query/apple.mp3"]
		if err := favs.Add(banana); err != nil {
			t.Fatalf("Add: %v", err)
		}
		if err := favs.Add(apple); err != nil {
			t.Fatalf("Add: %v", err)
		}
		setFavTime(t, db, banana, 1000)
		setFavTime(t, db, apple, 2000)
		got, err := repo.Query(QuerySpec{View: ViewFavs})
		if err != nil {
			t.Fatalf("Query favs: %v", err)
		}
		if len(got) != 2 || got[0].ID != banana || got[1].ID != apple {
			t.Errorf("收藏视图 = %v, want [banana apple]", idsOf(got))
		}
		// 按标题排也能走（白名单在三个视图都可用）。
		byTitle, err := repo.Query(QuerySpec{View: ViewFavs, Sort: Sort{Column: "title"}})
		if err != nil || len(byTitle) != 2 || byTitle[0].ID != apple {
			t.Errorf("收藏视图按标题 = %v err %v", pathsOf(byTitle), err)
		}
	})

	t.Run("Count 与 Query 同口径", func(t *testing.T) {
		specs := []QuerySpec{{}, {Search: "ea"}, {View: ViewQueue}, {View: ViewFavs}, {Search: "abbey"}}
		for _, spec := range specs {
			rows, err := repo.Query(spec)
			if err != nil {
				t.Fatalf("Query %+v: %v", spec, err)
			}
			n, err := repo.Count(spec)
			if err != nil {
				t.Fatalf("Count %+v: %v", spec, err)
			}
			if n != len(rows) {
				t.Errorf("Count(%+v) = %d, Query 行数 = %d", spec, n, len(rows))
			}
			paged := spec
			paged.Limit, paged.Offset = 1, 1
			if m, err := repo.Count(paged); err != nil || m != n {
				t.Errorf("Count 应忽略分页: %d vs %d err %v", m, n, err)
			}
		}
	})

	t.Run("SortColumns 升序且含常用列", func(t *testing.T) {
		cols := SortColumns()
		if len(cols) < 10 {
			t.Errorf("白名单列数 = %d, 偏少", len(cols))
		}
		if !sort.StringsAreSorted(cols) {
			t.Errorf("SortColumns 未升序: %v", cols)
		}
		for _, want := range []string{"title", "artist", "album", "duration_ms", "added", "position"} {
			if !containsStr(cols, want) {
				t.Errorf("SortColumns 缺 %q", want)
			}
		}
	})

	t.Run("无匹配返回空切片非 nil", func(t *testing.T) {
		got, err := repo.Query(QuerySpec{Search: "绝不可能命中"})
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		if got == nil {
			t.Error("返回 nil 切片")
		}
	})
}

// ---------- QueueRepo ----------

func TestQueueRepo(t *testing.T) {
	db := newTestDB(t)
	repo := NewQueueRepo(db)
	_, ids := seedDB(t, db, "/Queue",
		Track{Path: "/Queue/1.mp3", Title: "一", Format: "mp3"},
		Track{Path: "/Queue/2.mp3", Title: "二", Format: "mp3"},
		Track{Path: "/Queue/3.mp3", Title: "三", Format: "mp3"},
	)
	a, b, c := ids["/Queue/1.mp3"], ids["/Queue/2.mp3"], ids["/Queue/3.mp3"]

	t.Run("空队列 Load 返回空切片", func(t *testing.T) {
		got, err := repo.Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got == nil {
			t.Error("Load 返回 nil, 期望空切片")
		}
		if len(got) != 0 {
			t.Errorf("空队列 %d 项", len(got))
		}
	})

	t.Run("Save/Load 保序且 position 0 起连续（R05 ②）", func(t *testing.T) {
		if err := repo.Save([]int64{c, a, b}); err != nil {
			t.Fatalf("Save: %v", err)
		}
		got, err := repo.Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		want := []int64{c, a, b}
		if len(got) != len(want) {
			t.Fatalf("队列长度 = %d, want %d", len(got), len(want))
		}
		for i, id := range want {
			if got[i].ID != id {
				t.Errorf("第 %d 项 = %d, want %d", i, got[i].ID, id)
			}
			if got[i].Path == "" || got[i].Title == "" {
				t.Errorf("第 %d 项没 join 出曲目字段: %+v", i, got[i])
			}
		}
		var positions []int64
		rows, err := db.Query(`SELECT position FROM queue_items ORDER BY position`)
		if err != nil {
			t.Fatalf("查 position: %v", err)
		}
		for rows.Next() {
			var p int64
			if err := rows.Scan(&p); err != nil {
				t.Fatalf("扫描 position: %v", err)
			}
			positions = append(positions, p)
		}
		rows.Close()
		if len(positions) != 3 || positions[0] != 0 || positions[1] != 1 || positions[2] != 2 {
			t.Errorf("position = %v, want [0 1 2]", positions)
		}
		if got, err := repo.IDs(); err != nil || len(got) != 3 || got[0] != c {
			t.Errorf("IDs = %v err %v", got, err)
		}
	})

	t.Run("Save 覆盖旧队列不留残行", func(t *testing.T) {
		if err := repo.Save([]int64{a, b, c}); err != nil {
			t.Fatalf("Save 三项: %v", err)
		}
		if err := repo.Save([]int64{b}); err != nil {
			t.Fatalf("Save 一项: %v", err)
		}
		got, err := repo.IDs()
		if err != nil {
			t.Fatalf("IDs: %v", err)
		}
		if len(got) != 1 || got[0] != b {
			t.Errorf("覆盖后队列 = %v, want [%d]", got, b)
		}
	})

	t.Run("外键失败整体回滚，旧队列不变（R05/R14）", func(t *testing.T) {
		if err := repo.Save([]int64{a, b}); err != nil {
			t.Fatalf("前置 Save: %v", err)
		}
		before, err := repo.IDs()
		if err != nil {
			t.Fatalf("IDs: %v", err)
		}
		if err := repo.Save([]int64{c, 424242, a}); err == nil {
			t.Fatal("队列含不存在的曲目 id 应报错")
		} else if !strings.Contains(err.Error(), "队列") {
			t.Errorf("错误信息没落到队列写入上: %v", err)
		}
		after, err := repo.IDs()
		if err != nil {
			t.Fatalf("IDs after: %v", err)
		}
		if len(after) != len(before) || after[0] != before[0] || after[1] != before[1] {
			t.Errorf("失败写入后队列变了: %v → %v（事务没回滚）", before, after)
		}
	})

	t.Run("非法 id 先行拒绝", func(t *testing.T) {
		if err := repo.Save([]int64{a, b}); err != nil {
			t.Fatalf("前置 Save: %v", err)
		}
		before, _ := repo.IDs()
		for _, in := range [][]int64{{0}, {-1}, {a, 0}, {b, -5}} {
			if err := repo.Save(in); err == nil {
				t.Errorf("Save(%v) 应报错", in)
			}
			after, _ := repo.IDs()
			if len(after) != len(before) {
				t.Errorf("Save(%v) 改动了队列: %v → %v", in, before, after)
			}
		}
	})

	t.Run("同一曲目可重复入队（R05 ① 重复拖入）", func(t *testing.T) {
		if err := repo.Save([]int64{a, a, b}); err != nil {
			t.Fatalf("Save 重复项: %v", err)
		}
		got, err := repo.IDs()
		if err != nil {
			t.Fatalf("IDs: %v", err)
		}
		if len(got) != 3 || got[0] != a || got[1] != a || got[2] != b {
			t.Errorf("IDs = %v, want [%d %d %d]", got, a, a, b)
		}
	})

	t.Run("Clear 与 Save(nil) 等价", func(t *testing.T) {
		if err := repo.Save([]int64{a, b, c}); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if err := repo.Clear(); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		if got, _ := repo.Load(); len(got) != 0 {
			t.Errorf("Clear 后剩 %d 项", len(got))
		}
		if err := repo.Save([]int64{a}); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if err := repo.Save(nil); err != nil {
			t.Fatalf("Save(nil): %v", err)
		}
		if n := countRows(t, db, "queue_items"); n != 0 {
			t.Errorf("Save(nil) 后剩 %d 行", n)
		}
	})

	t.Run("删除曲目级联出队（R05 ④）", func(t *testing.T) {
		if err := repo.Save([]int64{a, b, c}); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if _, err := db.Exec(`DELETE FROM tracks WHERE id = ?`, b); err != nil {
			t.Fatalf("删曲目: %v", err)
		}
		got, err := repo.IDs()
		if err != nil {
			t.Fatalf("IDs: %v", err)
		}
		if containsInt(got, b) {
			t.Errorf("删除曲目后队列残留 %v", got)
		}
		if len(got) != 2 {
			t.Errorf("级联后队列 %d 项 %v, want 2", len(got), got)
		}
	})

	t.Run("500 项队列一次写入（R18 拖整个文件夹）", func(t *testing.T) {
		fresh := newTestDB(t)
		f, err := NewFolderRepo(fresh).Add("/BigQueue")
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		batch := make([]Track, 0, 500)
		for i := 0; i < 500; i++ {
			batch = append(batch, Track{FolderID: f.ID, Path: "/BigQueue/" + strconv.Itoa(i) + ".mp3", Title: "T", Format: "mp3"})
		}
		if _, _, err := NewTrackRepo(fresh).UpsertBatch(batch); err != nil {
			t.Fatalf("批量入表: %v", err)
		}
		all := make([]int64, 0, 500)
		rows, err := fresh.Query(`SELECT id FROM tracks ORDER BY id`)
		if err != nil {
			t.Fatalf("查 id: %v", err)
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatalf("扫描: %v", err)
			}
			all = append(all, id)
		}
		rows.Close()
		if len(all) != 500 {
			t.Fatalf("曲目 = %d, want 500", len(all))
		}
		q := NewQueueRepo(fresh)
		if err := q.Save(all); err != nil {
			t.Fatalf("Save 500: %v", err)
		}
		got, err := q.Load()
		if err != nil || len(got) != 500 {
			t.Fatalf("Load = %d 项 err %v", len(got), err)
		}
		for i := range got {
			if got[i].ID != all[i] {
				t.Fatalf("第 %d 项错位: %d vs %d", i, got[i].ID, all[i])
			}
		}
	})
}

// ---------- PlayStateRepo ----------

func TestPlayStateRepo(t *testing.T) {
	db := newTestDB(t)
	repo := NewPlayStateRepo(db)
	_, ids := seedDB(t, db, "/State",
		Track{Path: "/State/1.mp3", Title: "一", Format: "mp3"},
		Track{Path: "/State/2.mp3", Title: "二", Format: "mp3"},
	)
	a, b := ids["/State/1.mp3"], ids["/State/2.mp3"]

	t.Run("无行返回 nil,nil", func(t *testing.T) {
		got, err := repo.Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got != nil {
			t.Errorf("首次 Load = %+v, want nil", got)
		}
	})

	t.Run("Save/Load 往返含随机序（R19 ①）", func(t *testing.T) {
		want := &PlayState{
			TrackID: a, PositionMS: 123456, Mode: ModeShuffle, Volume: 63, Muted: true,
			ShuffleOrder: []int64{a, b, 99}, ShuffleIndex: 1, UpdatedAt: 1700000000000,
		}
		if err := repo.Save(want); err != nil {
			t.Fatalf("Save: %v", err)
		}
		got, err := repo.Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got == nil {
			t.Fatal("Load 返回 nil")
		}
		if got.TrackID != want.TrackID || got.PositionMS != want.PositionMS || got.Mode != want.Mode ||
			got.Volume != want.Volume || got.Muted != want.Muted || got.ShuffleIndex != want.ShuffleIndex ||
			got.UpdatedAt != want.UpdatedAt || strings.Join(intsToWords(got.ShuffleOrder), ",") != strings.Join(intsToWords(want.ShuffleOrder), ",") {
			t.Errorf("字段往返不一致:\n got %+v\nwant %+v", *got, *want)
		}
		// 落库形态是 JSON 数组（08 §三 shuffle_order TEXT）。
		var raw string
		if err := db.QueryRow(`SELECT shuffle_order FROM play_state WHERE id = 1`).Scan(&raw); err != nil {
			t.Fatalf("查 shuffle_order: %v", err)
		}
		if !strings.HasPrefix(raw, "[") || !strings.HasSuffix(raw, "]") {
			t.Errorf("shuffle_order = %q, 应为 JSON 数组", raw)
		}
		var back []int64
		if err := json.Unmarshal([]byte(raw), &back); err != nil {
			t.Errorf("shuffle_order 不是合法 JSON: %v", err)
		}
	})

	t.Run("单行约束：重复 Save 不产生第二行", func(t *testing.T) {
		if err := repo.Save(&PlayState{TrackID: b, Mode: ModeRepeat, Volume: 10}); err != nil {
			t.Fatalf("第二次 Save: %v", err)
		}
		if n := countRows(t, db, "play_state"); n != 1 {
			t.Errorf("play_state 有 %d 行, want 1", n)
		}
		got, err := repo.Load()
		if err != nil || got == nil {
			t.Fatalf("Load: %v", err)
		}
		if got.Volume != 10 || got.Muted || got.TrackID != b {
			t.Errorf("UPSERT 没覆盖旧值: %+v", *got)
		}
		if got.ShuffleOrder != nil {
			t.Errorf("覆盖后 ShuffleOrder = %v, want nil", got.ShuffleOrder)
		}
		if got.UpdatedAt <= 0 {
			t.Errorf("UpdatedAt = %d, 应在传 0 时自动盖时间戳", got.UpdatedAt)
		}
	})

	t.Run("零值状态：无曲目与空随机序落 NULL", func(t *testing.T) {
		if err := repo.Save(&PlayState{}); err != nil {
			t.Fatalf("Save 零值: %v", err)
		}
		var trackNull, shufNull int
		if err := db.QueryRow(`SELECT track_id IS NULL, shuffle_order IS NULL FROM play_state WHERE id = 1`).Scan(&trackNull, &shufNull); err != nil {
			t.Fatalf("查 NULL: %v", err)
		}
		if trackNull != 1 || shufNull != 1 {
			t.Errorf("track_id/shuffle_order NULL = %d/%d, want 1/1", trackNull, shufNull)
		}
		got, err := repo.Load()
		if err != nil || got == nil {
			t.Fatalf("Load: %v", err)
		}
		if got.TrackID != 0 || len(got.ShuffleOrder) != 0 {
			t.Errorf("零值往返 = %+v", *got)
		}
	})

	t.Run("随机序损坏不崩溃（R14 ③）", func(t *testing.T) {
		if err := repo.Save(&PlayState{TrackID: a, Mode: ModeShuffle, ShuffleOrder: []int64{a}}); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if _, err := db.Exec(`UPDATE play_state SET shuffle_order = '{坏 JSON' WHERE id = 1`); err != nil {
			t.Fatalf("写入坏 JSON: %v", err)
		}
		got, err := repo.Load()
		if err != nil {
			t.Fatalf("坏随机序 Load 应不报错: %v", err)
		}
		if got.ShuffleOrder != nil {
			t.Errorf("坏 JSON 应清成 nil, got %v", got.ShuffleOrder)
		}
		if got.TrackID != a {
			t.Errorf("其余字段丢了: %+v", *got)
		}
	})

	t.Run("Save(nil) 报错", func(t *testing.T) {
		if err := repo.Save(nil); err == nil {
			t.Error("Save(nil) 应报错")
		}
	})

	t.Run("Clear 抹掉行", func(t *testing.T) {
		if err := repo.Clear(); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		got, err := repo.Load()
		if err != nil || got != nil {
			t.Errorf("Clear 后 = %+v err %v", got, err)
		}
	})
}

// ---------- SettingsRepo / UiStateRepo ----------

func TestSettingsRepo(t *testing.T) {
	db := newTestDB(t)
	repo := NewSettingsRepo(db)

	t.Run("空表 LoadAll 返回空 map", func(t *testing.T) {
		got, err := repo.LoadAll()
		if err != nil {
			t.Fatalf("LoadAll: %v", err)
		}
		if got == nil {
			t.Fatal("LoadAll 返回 nil map")
		}
		if len(got) != 0 {
			t.Errorf("空表 LoadAll = %d 项", len(got))
		}
	})

	t.Run("Get 未命中 found=false 不报错", func(t *testing.T) {
		raw, found, err := repo.Get("theme")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if found || raw != nil {
			t.Errorf("found=%v raw=%s, want false/nil", found, raw)
		}
	})

	t.Run("JSON 往返：字符串/数字/布尔/结构体/map/nil", func(t *testing.T) {
		type hotkeys struct {
			PlayPause string `json:"playPause"`
			Next      string `json:"next"`
		}
		cases := []struct {
			key   string
			value any
			check func(t *testing.T, raw json.RawMessage)
		}{
			{"theme", "dark", func(t *testing.T, raw json.RawMessage) {
				if string(raw) != `"dark"` {
					t.Errorf("raw = %s, want \"dark\"", raw)
				}
				var s string
				if err := json.Unmarshal(raw, &s); err != nil || s != "dark" {
					t.Errorf("解回 %q err %v", s, err)
				}
			}},
			{"buffer", 4096, func(t *testing.T, raw json.RawMessage) {
				var n int
				if err := json.Unmarshal(raw, &n); err != nil || n != 4096 {
					t.Errorf("n = %d err %v", n, err)
				}
			}},
			{"gapless", true, func(t *testing.T, raw json.RawMessage) {
				var b bool
				if err := json.Unmarshal(raw, &b); err != nil || !b {
					t.Errorf("b = %v err %v", b, err)
				}
			}},
			{"device", nil, func(t *testing.T, raw json.RawMessage) {
				if string(raw) != "null" {
					t.Errorf("nil 应落 JSON null, got %s", raw)
				}
			}},
			{"hotkeys", hotkeys{PlayPause: "Cmd+Space", Next: "Cmd+Right"}, func(t *testing.T, raw json.RawMessage) {
				var h hotkeys
				if err := json.Unmarshal(raw, &h); err != nil || h.PlayPause != "Cmd+Space" {
					t.Errorf("h = %+v err %v", h, err)
				}
			}},
			{"linuxStatusNotifier", map[string]any{"enabled": false, "retry": []int{1, 2, 3}}, func(t *testing.T, raw json.RawMessage) {
				var m map[string]any
				if err := json.Unmarshal(raw, &m); err != nil || len(m) != 2 {
					t.Errorf("m = %v err %v", m, err)
				}
			}},
		}
		for _, c := range cases {
			if err := repo.Set(c.key, c.value); err != nil {
				t.Fatalf("Set(%q): %v", c.key, err)
			}
			raw, found, err := repo.Get(c.key)
			if err != nil || !found {
				t.Fatalf("Get(%q) found=%v err=%v", c.key, found, err)
			}
			c.check(t, raw)
		}
		all, err := repo.LoadAll()
		if err != nil {
			t.Fatalf("LoadAll: %v", err)
		}
		if len(all) != len(cases) {
			t.Errorf("LoadAll = %d 项, want %d", len(all), len(cases))
		}
		for _, c := range cases {
			if _, ok := all[c.key]; !ok {
				t.Errorf("LoadAll 缺键 %q", c.key)
			}
		}
	})

	t.Run("json.RawMessage 原样入库不二次编码", func(t *testing.T) {
		raw := json.RawMessage(`{"w":1280,"h":720}`)
		if err := repo.Set("rawShape", raw); err != nil {
			t.Fatalf("Set RawMessage: %v", err)
		}
		var stored string
		if err := db.QueryRow(`SELECT value FROM settings WHERE key = 'rawShape'`).Scan(&stored); err != nil {
			t.Fatalf("查原文: %v", err)
		}
		if stored != `{"w":1280,"h":720}` {
			t.Errorf("存的是 %q, 被二次编码了", stored)
		}
		var shape struct{ W, H int }
		if err := repo.GetInto("rawShape", &shape); err != nil {
			t.Fatalf("GetInto: %v", err)
		}
		if shape.W != 1280 || shape.H != 720 {
			t.Errorf("shape = %+v", shape)
		}
	})

	t.Run("Set 同键覆盖 UPSERT", func(t *testing.T) {
		for _, v := range []string{"light", "dark", "system"} {
			if err := repo.Set("colorPick", v); err != nil {
				t.Fatalf("Set(%q): %v", v, err)
			}
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM settings WHERE key = 'colorPick'`).Scan(&n); err != nil {
			t.Fatalf("查行数: %v", err)
		}
		if n != 1 {
			t.Errorf("同键 %d 行, want 1", n)
		}
		var got string
		if err := repo.GetInto("colorPick", &got); err != nil || got != "system" {
			t.Errorf("got %q err %v, want system", got, err)
		}
	})

	t.Run("非法 JSON / 空键被拒", func(t *testing.T) {
		if err := repo.Set("x", json.RawMessage(`{坏`)); err == nil {
			t.Error("非法 RawMessage 应报错")
		}
		if err := repo.Set("", 1); !errors.Is(err, ErrEmptyKey) {
			t.Errorf("空键 err = %v, want ErrEmptyKey", err)
		}
		if _, _, err := repo.Get("  "); !errors.Is(err, ErrEmptyKey) {
			t.Errorf("空白键 err = %v, want ErrEmptyKey", err)
		}
		if err := repo.Delete(""); !errors.Is(err, ErrEmptyKey) {
			t.Errorf("Delete 空键 err = %v", err)
		}
		if err := repo.Set("bad", make(chan int)); err == nil {
			t.Error("不可编码的值应报错")
		}
	})

	t.Run("ResetDefaults 覆写并删多余键（R13 ③）", func(t *testing.T) {
		if err := repo.Set("自定义残留", "whatever"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		defaults := map[string]any{
			"theme":         "dark",
			"volume":        70,
			"resumeOnStart": true,
			"buffer":        2048,
		}
		if err := repo.ResetDefaults(defaults); err != nil {
			t.Fatalf("ResetDefaults: %v", err)
		}
		all, err := repo.LoadAll()
		if err != nil {
			t.Fatalf("LoadAll: %v", err)
		}
		if len(all) != len(defaults) {
			t.Errorf("恢复默认后 %d 键, want %d（多余键没删）", len(all), len(defaults))
		}
		if _, ok := all["自定义残留"]; ok {
			t.Error("defaults 之外的键仍残留")
		}
		var theme string
		if err := repo.GetInto("theme", &theme); err != nil || theme != "dark" {
			t.Errorf("theme = %q err %v", theme, err)
		}
		if err := repo.ResetDefaults(nil); err != nil {
			t.Fatalf("ResetDefaults(nil): %v", err)
		}
		if n := countRows(t, db, "settings"); n != 0 {
			t.Errorf("空 defaults 恢复后剩 %d 键, want 0", n)
		}
	})

	t.Run("ResetDefaults 值非法时整体回滚", func(t *testing.T) {
		if err := repo.Set("keep", "1"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		before, err := repo.LoadAll()
		if err != nil {
			t.Fatalf("LoadAll: %v", err)
		}
		if err := repo.ResetDefaults(map[string]any{"ok": 1, "bad": json.RawMessage(`{坏`)}); err == nil {
			t.Fatal("非法默认值应报错")
		}
		after, err := repo.LoadAll()
		if err != nil {
			t.Fatalf("LoadAll: %v", err)
		}
		if len(after) != len(before) {
			t.Errorf("回滚失败: %d 键 → %d 键", len(before), len(after))
		}
		for k := range before {
			if _, ok := after[k]; !ok {
				t.Errorf("回滚后少了键 %q", k)
			}
		}
	})

	t.Run("Keys 与 Delete", func(t *testing.T) {
		if err := repo.Set("zebra", true); err != nil {
			t.Fatalf("Set: %v", err)
		}
		keys, err := repo.Keys()
		if err != nil {
			t.Fatalf("Keys: %v", err)
		}
		if !containsStr(keys, "zebra") {
			t.Errorf("Keys 缺 zebra: %v", keys)
		}
		if !sort.StringsAreSorted(keys) {
			t.Errorf("Keys 未升序: %v", keys)
		}
		if err := repo.Delete("zebra"); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, found, _ := repo.Get("zebra"); found {
			t.Error("Delete 后仍能读到")
		}
		if err := repo.Delete("从未存在"); err != nil {
			t.Errorf("Delete 不存在的键不应报错: %v", err)
		}
	})

	t.Run("GetInto 未命中包装 ErrNoRows", func(t *testing.T) {
		var s string
		if err := repo.GetInto("没这个键", &s); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("err = %v, want sql.ErrNoRows", err)
		}
	})

	t.Run("GetInto 值损坏时报错不崩溃（R14 ③）", func(t *testing.T) {
		if _, err := db.Exec(`INSERT INTO settings (key, value) VALUES ('broken', '不是JSON')
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`); err != nil {
			t.Fatalf("写坏值: %v", err)
		}
		var n int
		if err := repo.GetInto("broken", &n); err == nil {
			t.Error("坏 JSON 应报解析错")
		}
		// LoadAll 仍能把它原样带回，交给上层回落默认。
		all, err := repo.LoadAll()
		if err != nil {
			t.Fatalf("LoadAll: %v", err)
		}
		if string(all["broken"]) != "不是JSON" {
			t.Errorf("LoadAll 丢了坏值: %q", all["broken"])
		}
	})
}

func TestUiStateRepo(t *testing.T) {
	db := newTestDB(t)
	ui := NewUiStateRepo(db)
	settings := NewSettingsRepo(db)

	for k, v := range map[string]any{
		"windowSize": map[string]int{"w": 1200, "h": 800},
		"dockGroups": []string{"play", "list"},
		"lyricOpen":  false,
		"libView":    "queue",
	} {
		if err := ui.Set(k, v); err != nil {
			t.Fatalf("Set(%q): %v", k, err)
		}
	}
	if err := settings.Set("theme", "dark"); err != nil {
		t.Fatalf("Set settings.theme: %v", err)
	}

	t.Run("两张表互不串门", func(t *testing.T) {
		if _, found, _ := settings.Get("windowSize"); found {
			t.Error("ui_state 的键漏进了 settings")
		}
		if _, found, _ := ui.Get("theme"); found {
			t.Error("settings 的键漏进了 ui_state")
		}
	})

	t.Run("与 settings 同型的读写", func(t *testing.T) {
		all, err := ui.LoadAll()
		if err != nil {
			t.Fatalf("LoadAll: %v", err)
		}
		if len(all) != 4 {
			t.Errorf("LoadAll = %d 项, want 4", len(all))
		}
		var size struct{ W, H int }
		if err := ui.GetInto("windowSize", &size); err != nil {
			t.Fatalf("GetInto: %v", err)
		}
		if size.W != 1200 || size.H != 800 {
			t.Errorf("size = %+v", size)
		}
		var open bool
		if err := ui.GetInto("lyricOpen", &open); err != nil || open {
			t.Errorf("lyricOpen = %v err %v", open, err)
		}
		if keys, err := ui.Keys(); err != nil || !containsStr(keys, "libView") {
			t.Errorf("Keys = %v err %v", keys, err)
		}
		if err := ui.Delete("libView"); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, found, _ := ui.Get("libView"); found {
			t.Error("Delete 后仍读到")
		}
		if err := ui.Set("", 1); !errors.Is(err, ErrEmptyKey) {
			t.Errorf("空键 err = %v", err)
		}
	})

	t.Run("恢复默认设置不动界面状态（R13 ③ vs R02）", func(t *testing.T) {
		if err := settings.ResetDefaults(map[string]any{"theme": "light"}); err != nil {
			t.Fatalf("ResetDefaults: %v", err)
		}
		keep, err := ui.LoadAll()
		if err != nil {
			t.Fatalf("LoadAll: %v", err)
		}
		if len(keep) != 3 {
			t.Errorf("settings 恢复默认波及了 ui_state: %d 项, want 3", len(keep))
		}
	})

	t.Run("跨重开保留（R02/R14）", func(t *testing.T) {
		if err := ui.Set("frameSize", []int{320, 204}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		again, err := Open(db.Dir())
		if err != nil {
			t.Fatalf("重开 Open: %v", err)
		}
		defer again.Close()
		var v []int
		if err := NewUiStateRepo(again).GetInto("frameSize", &v); err != nil {
			t.Fatalf("重开后 GetInto: %v", err)
		}
		if len(v) != 2 || v[0] != 320 {
			t.Errorf("frameSize = %v", v)
		}
	})
}

// ---------- LyricsCacheRepo ----------

func TestLyricsCacheRepo(t *testing.T) {
	db := newTestDB(t)
	repo := NewLyricsCacheRepo(db)
	_, ids := seedDB(t, db, "/Lyric",
		Track{Path: "/Lyric/a.mp3", Title: "甲", Format: "mp3"},
		Track{Path: "/Lyric/b.mp3", Title: "乙", Format: "mp3"},
	)
	a, b := ids["/Lyric/a.mp3"], ids["/Lyric/b.mp3"]

	t.Run("未命中返回 nil,nil", func(t *testing.T) {
		got, err := repo.Get(a)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if got != nil {
			t.Errorf("首次 Get = %+v, want nil", got)
		}
	})

	t.Run("Put/Get 六列往返", func(t *testing.T) {
		want := &LyricCacheEntry{TrackID: a, Path: "/Lyric/a.lrc", MTimeMS: 1700000000000,
			SizeBytes: 1024, Encoding: "UTF-8", Content: "[00:01.00]第一行\n[00:02.00]第二行"}
		if err := repo.Put(want); err != nil {
			t.Fatalf("Put: %v", err)
		}
		got, err := repo.Get(a)
		if err != nil || got == nil {
			t.Fatalf("Get: %v", err)
		}
		if *got != *want {
			t.Errorf("往返不一致:\n got %+v\nwant %+v", *got, *want)
		}
	})

	t.Run("Put 同键覆盖一行", func(t *testing.T) {
		if err := repo.Put(&LyricCacheEntry{TrackID: a, Path: "/Lyric/a.lrc", Content: "改了", Encoding: "GBK"}); err != nil {
			t.Fatalf("第二次 Put: %v", err)
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM lyrics_cache WHERE track_id = ?`, a).Scan(&n); err != nil {
			t.Fatalf("查行数: %v", err)
		}
		if n != 1 {
			t.Errorf("同一曲目 %d 行, want 1", n)
		}
		got, err := repo.Get(a)
		if err != nil || got == nil {
			t.Fatalf("Get: %v", err)
		}
		if got.Content != "改了" || got.Encoding != "GBK" {
			t.Errorf("没覆盖: %+v", *got)
		}
		if got.MTimeMS != 0 || got.SizeBytes != 0 {
			t.Errorf("未传的字段应回落零值: %+v", *got)
		}
	})

	t.Run("非法入参", func(t *testing.T) {
		if err := repo.Put(nil); err == nil {
			t.Error("Put(nil) 应报错")
		}
		if err := repo.Put(&LyricCacheEntry{TrackID: 0}); err == nil {
			t.Error("Put 无 trackID 应报错")
		}
		if err := repo.Put(&LyricCacheEntry{TrackID: 424242, Content: "x"}); err == nil {
			t.Error("不存在的 track_id 应被外键拦住")
		}
	})

	t.Run("Evict", func(t *testing.T) {
		if err := repo.Evict(a); err != nil {
			t.Fatalf("Evict: %v", err)
		}
		if got, _ := repo.Get(a); got != nil {
			t.Error("Evict 后仍读到缓存")
		}
		if err := repo.Evict(999999); err != nil {
			t.Errorf("Evict 不存在的曲目不应报错: %v", err)
		}
	})

	t.Run("PruneStale 清失效曲目的缓存（R10/R14）", func(t *testing.T) {
		if err := repo.Put(&LyricCacheEntry{TrackID: a, Content: "甲词"}); err != nil {
			t.Fatalf("Put a: %v", err)
		}
		if err := repo.Put(&LyricCacheEntry{TrackID: b, Content: "乙词"}); err != nil {
			t.Fatalf("Put b: %v", err)
		}
		if n, err := repo.Count(); err != nil || n != 2 {
			t.Fatalf("Count = %d err %v", n, err)
		}
		// 走真实路径：增量扫描没再见到 a。
		tracks := NewTrackRepo(db)
		folderID := mustGet(t, tracks, a).FolderID
		if _, err := tracks.MarkStaleByAbsence(folderID, map[string]bool{
			"/Lyric/b.mp3": true,
		}); err != nil {
			t.Fatalf("MarkStaleByAbsence: %v", err)
		}
		if !mustGet(t, tracks, a).Stale {
			t.Fatal("前置条件：a 应为失效")
		}
		n, err := repo.PruneStale()
		if err != nil {
			t.Fatalf("PruneStale: %v", err)
		}
		if n != 1 {
			t.Errorf("清理 %d 条, want 1", n)
		}
		if got, _ := repo.Get(a); got != nil {
			t.Error("失效曲目的缓存还在")
		}
		if got, _ := repo.Get(b); got == nil {
			t.Error("有效曲目的缓存被误删")
		}
		if n, err := repo.PruneStale(); err != nil || n != 0 {
			t.Errorf("再清一次 = %d err %v, want 0", n, err)
		}
	})

	t.Run("删除曲目级联清缓存", func(t *testing.T) {
		if _, err := db.Exec(`DELETE FROM tracks WHERE id = ?`, b); err != nil {
			t.Fatalf("删曲目: %v", err)
		}
		if got, _ := repo.Get(b); got != nil {
			t.Error("曲目删除后歌词缓存未级联清理")
		}
	})
}

// ---------- ColorCacheRepo ----------

func TestColorCacheRepo(t *testing.T) {
	db := newTestDB(t)
	repo := NewColorCacheRepo(db)

	t.Run("未命中 ok=false", func(t *testing.T) {
		raw, ok, err := repo.Get("nohash")
		if err != nil || ok || raw != nil {
			t.Errorf("ok=%v raw=%s err=%v, want false/nil/nil", ok, raw, err)
		}
		if _, ok, _ := repo.Get(""); ok {
			t.Error("空哈希不应算命中")
		}
		if _, err := repo.GetInto("", new(any)); err != nil {
			t.Errorf("空哈希 GetInto 不应报错: %v", err)
		}
	})

	t.Run("Put/Get JSON 往返（R02 优先读缓存）", func(t *testing.T) {
		tokens := map[string]string{"accent": "#2dd4bf", "surface": "#16161a"}
		if err := repo.Put("h1", tokens); err != nil {
			t.Fatalf("Put: %v", err)
		}
		raw, ok, err := repo.Get("h1")
		if err != nil || !ok {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
		var back map[string]string
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatalf("解析令牌: %v", err)
		}
		if back["accent"] != "#2dd4bf" {
			t.Errorf("accent = %q", back["accent"])
		}
		var typed struct{ Accent string }
		if ok, err := repo.GetInto("h1", &typed); err != nil || !ok || typed.Accent != "#2dd4bf" {
			t.Errorf("GetInto ok=%v typed=%+v err=%v", ok, typed, err)
		}
		if ok, err := repo.GetInto("nohash", &typed); err != nil || ok {
			t.Errorf("未命中 GetInto ok=%v err=%v", ok, err)
		}
	})

	t.Run("RawMessage 原样入库且 updated_at 落时间戳", func(t *testing.T) {
		if err := repo.Put("h2", json.RawMessage(`{"accent":"#ff0000"}`)); err != nil {
			t.Fatalf("Put: %v", err)
		}
		var stored string
		var ts int64
		if err := db.QueryRow(`SELECT tokens_json, updated_at FROM color_cache WHERE cover_hash='h2'`).Scan(&stored, &ts); err != nil {
			t.Fatalf("查原文: %v", err)
		}
		if stored != `{"accent":"#ff0000"}` {
			t.Errorf("存的是 %q", stored)
		}
		if ts <= 0 {
			t.Errorf("updated_at = %d", ts)
		}
	})

	t.Run("Put 同键覆盖一行", func(t *testing.T) {
		if err := repo.Put("h3", map[string]string{"accent": "#111111"}); err != nil {
			t.Fatalf("Put: %v", err)
		}
		if err := repo.Put("h3", map[string]string{"accent": "#222222"}); err != nil {
			t.Fatalf("再 Put: %v", err)
		}
		var perKey int
		if err := db.QueryRow(`SELECT count(*) FROM color_cache WHERE cover_hash='h3'`).Scan(&perKey); err != nil {
			t.Fatalf("查行数: %v", err)
		}
		if perKey != 1 {
			t.Errorf("h3 有 %d 行, want 1", perKey)
		}
		raw, ok, _ := repo.Get("h3")
		if !ok || !strings.Contains(string(raw), "#222222") {
			t.Errorf("没覆盖: ok=%v raw=%s", ok, raw)
		}
	})

	t.Run("非法入参", func(t *testing.T) {
		if err := repo.Put("", map[string]string{"a": "b"}); err == nil {
			t.Error("空哈希 Put 应报错")
		}
		if err := repo.Put("h4", json.RawMessage(`{坏`)); err == nil {
			t.Error("非法 JSON 应报错")
		}
		if err := repo.Put("h4", make(chan int)); err == nil {
			t.Error("不可编码的值应报错")
		}
	})

	t.Run("Evict", func(t *testing.T) {
		if err := repo.Evict("h1"); err != nil {
			t.Fatalf("Evict: %v", err)
		}
		if _, ok, _ := repo.Get("h1"); ok {
			t.Error("Evict 后仍命中")
		}
	})

	t.Run("与曲目解耦：删曲目不清取色缓存", func(t *testing.T) {
		if err := repo.Put("h5", map[string]string{"accent": "#eeeeee"}); err != nil {
			t.Fatalf("Put: %v", err)
		}
		if _, err := db.Exec(`DELETE FROM tracks`); err != nil {
			t.Fatalf("清曲目: %v", err)
		}
		if _, ok, _ := repo.Get("h5"); !ok {
			t.Error("cover_hash 不是外键，缓存应留着复用")
		}
	})
}

// ---------- FavRepo ----------

func TestFavRepo(t *testing.T) {
	db := newTestDB(t)
	repo := NewFavRepo(db)
	_, ids := seedDB(t, db, "/Fav",
		Track{Path: "/Fav/1.mp3", Title: "一", Format: "mp3"},
		Track{Path: "/Fav/2.mp3", Title: "二", Format: "mp3"},
		Track{Path: "/Fav/3.mp3", Title: "三", Format: "mp3"},
	)
	a, b, c := ids["/Fav/1.mp3"], ids["/Fav/2.mp3"], ids["/Fav/3.mp3"]

	t.Run("空集合", func(t *testing.T) {
		got, err := repo.List()
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if got == nil {
			t.Error("List 返回 nil, 期望空切片")
		}
		if len(got) != 0 {
			t.Errorf("空集合 %d 项", len(got))
		}
		if fav, err := repo.IsFav(a); err != nil || fav {
			t.Errorf("IsFav = %v err %v", fav, err)
		}
		if n, err := repo.Count(); err != nil || n != 0 {
			t.Errorf("Count = %d err %v", n, err)
		}
	})

	t.Run("Add/List/IsFav", func(t *testing.T) {
		for _, id := range []int64{a, b} {
			if err := repo.Add(id); err != nil {
				t.Fatalf("Add(%d): %v", id, err)
			}
		}
		got, err := repo.List()
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(got) != 2 || !containsInt(got, a) || !containsInt(got, b) {
			t.Fatalf("List = %v, want [%d %d]", got, a, b)
		}
		for _, id := range []int64{a, b} {
			if fav, err := repo.IsFav(id); err != nil || !fav {
				t.Errorf("IsFav(%d) = %v err %v", id, fav, err)
			}
		}
		if fav, _ := repo.IsFav(c); fav {
			t.Error("未收藏的曲目 IsFav 为真")
		}
	})

	t.Run("Add 幂等：不报错、不新增行、不改 added_at", func(t *testing.T) {
		var first int64
		if err := db.QueryRow(`SELECT added_at FROM favs WHERE track_id = ?`, a).Scan(&first); err != nil {
			t.Fatalf("查 added_at: %v", err)
		}
		if first <= 0 {
			t.Errorf("added_at = %d, want 正毫秒戳", first)
		}
		for i := 0; i < 3; i++ {
			if err := repo.Add(a); err != nil {
				t.Fatalf("重复 Add: %v", err)
			}
		}
		var again int64
		var rows int
		if err := db.QueryRow(`SELECT added_at FROM favs WHERE track_id = ?`, a).Scan(&again); err != nil {
			t.Fatalf("再查 added_at: %v", err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM favs WHERE track_id = ?`, a).Scan(&rows); err != nil {
			t.Fatalf("统计: %v", err)
		}
		if first != again {
			t.Errorf("重复 Add 改写了 added_at: %d → %d", first, again)
		}
		if rows != 1 {
			t.Errorf("重复 Add 后 %d 行, want 1", rows)
		}
		if n, err := repo.Count(); err != nil || n != 2 {
			t.Errorf("Count = %d err %v, want 2", n, err)
		}
	})

	t.Run("Remove 幂等", func(t *testing.T) {
		if err := repo.Remove(c); err != nil {
			t.Errorf("Remove 未收藏的曲目应静默: %v", err)
		}
		for i := 0; i < 2; i++ {
			if err := repo.Remove(b); err != nil {
				t.Fatalf("第 %d 次 Remove: %v", i+1, err)
			}
		}
		if fav, _ := repo.IsFav(b); fav {
			t.Error("Remove 后仍收藏")
		}
		if err := repo.Add(b); err != nil {
			t.Fatalf("重新 Add: %v", err)
		}
	})

	t.Run("Toggle 翻转", func(t *testing.T) {
		fresh := newTestDB(t)
		_, m := seedDB(t, fresh, "/Toggle", Track{Path: "/Toggle/1.mp3", Title: "一", Format: "mp3"})
		fr := NewFavRepo(fresh)
		id := m["/Toggle/1.mp3"]
		if now, err := fr.Toggle(id); err != nil || !now {
			t.Fatalf("首次 Toggle = %v err %v", now, err)
		}
		if now, err := fr.Toggle(id); err != nil || now {
			t.Fatalf("二次 Toggle = %v err %v", now, err)
		}
		if fav, _ := fr.IsFav(id); fav {
			t.Error("二次 Toggle 后仍在集合里")
		}
	})

	t.Run("非法 id 与外键", func(t *testing.T) {
		if err := repo.Add(0); err == nil {
			t.Error("Add(0) 应报错")
		}
		if err := repo.Add(-3); err == nil {
			t.Error("Add(-3) 应报错")
		}
		if err := repo.Add(424242); err == nil {
			t.Error("Add 不存在的曲目应报外键错")
		}
	})

	t.Run("List 按收藏时间有序（R14）", func(t *testing.T) {
		for _, id := range []int64{a, b, c} {
			if err := repo.Remove(id); err != nil {
				t.Fatalf("清场 Remove: %v", err)
			}
		}
		for _, id := range []int64{c, b, a} {
			if err := repo.Add(id); err != nil {
				t.Fatalf("Add: %v", err)
			}
		}
		setFavTime(t, db, c, 1000)
		setFavTime(t, db, b, 2000)
		setFavTime(t, db, a, 3000)
		got, err := repo.List()
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(got) != 3 || got[0] != c || got[1] != b || got[2] != a {
			t.Errorf("List = %v, want 先收藏在前 [%d %d %d]", got, c, b, a)
		}
	})

	t.Run("删除曲目级联出收藏", func(t *testing.T) {
		if _, err := db.Exec(`DELETE FROM tracks WHERE id = ?`, b); err != nil {
			t.Fatalf("删曲目: %v", err)
		}
		if fav, _ := repo.IsFav(b); fav {
			t.Error("曲目删除后收藏残留")
		}
	})
}

// ---------- 跨仓储：重开持久性（R14 ①） ----------

func TestReposAcrossReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lib")

	db, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	folders := NewFolderRepo(db)
	tracks := NewTrackRepo(db)
	queue := NewQueueRepo(db)
	state := NewPlayStateRepo(db)
	favs := NewFavRepo(db)
	settings := NewSettingsRepo(db)
	ui := NewUiStateRepo(db)
	lyrics := NewLyricsCacheRepo(db)
	colors := NewColorCacheRepo(db)

	f, err := folders.Add("/Persistence")
	if err != nil {
		t.Fatalf("Add 文件夹: %v", err)
	}
	if _, _, err := tracks.UpsertBatch([]Track{
		{FolderID: f.ID, Path: "/Persistence/x.mp3", Title: "X", Artist: "A", Album: "B", Format: "mp3", DurationMS: 1000, CoverHash: "cov"},
		{FolderID: f.ID, Path: "/Persistence/y.flac", Title: "Y", Artist: "C", Album: "D", Format: "flac", DurationMS: 2000, CoverHash: "cov"},
	}); err != nil {
		t.Fatalf("UpsertBatch: %v", err)
	}
	xid := mustID(t, db, "/Persistence/x.mp3")
	yid := mustID(t, db, "/Persistence/y.flac")
	if err := queue.Save([]int64{xid, yid}); err != nil {
		t.Fatalf("Save 队列: %v", err)
	}
	if err := state.Save(&PlayState{TrackID: yid, PositionMS: 5000, Mode: ModeOrder, Volume: 55, ShuffleOrder: []int64{yid, xid}}); err != nil {
		t.Fatalf("Save 状态: %v", err)
	}
	if err := favs.Add(xid); err != nil {
		t.Fatalf("Add 收藏: %v", err)
	}
	if err := settings.Set("resumeOnStart", true); err != nil {
		t.Fatalf("Set 设置: %v", err)
	}
	if err := ui.Set("listSort", map[string]any{"column": "title", "desc": false}); err != nil {
		t.Fatalf("Set 界面: %v", err)
	}
	if err := lyrics.Put(&LyricCacheEntry{TrackID: xid, Content: "词"}); err != nil {
		t.Fatalf("Put 歌词: %v", err)
	}
	if err := colors.Put("cov", map[string]string{"accent": "#2dd4bf"}); err != nil {
		t.Fatalf("Put 取色: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// 重开：九个仓储全部读回原样。
	db2, err := Open(dir)
	if err != nil {
		t.Fatalf("重开 Open: %v", err)
	}
	defer db2.Close()

	if fl, err := NewFolderRepo(db2).List(); err != nil || len(fl) != 1 || fl[0].Path != f.Path {
		t.Errorf("文件夹恢复 = %+v err %v", fl, err)
	}
	if got, err := NewQueueRepo(db2).Load(); err != nil || len(got) != 2 || got[0].ID != xid || got[1].ID != yid {
		t.Errorf("队列恢复 = %v err %v", idsOf(got), err)
	}
	st, err := NewPlayStateRepo(db2).Load()
	if err != nil || st == nil || st.TrackID != yid || st.PositionMS != 5000 || st.Volume != 55 || len(st.ShuffleOrder) != 2 {
		t.Errorf("播放状态恢复 = %+v err %v", st, err)
	}
	if fv, err := NewFavRepo(db2).List(); err != nil || len(fv) != 1 || fv[0] != xid {
		t.Errorf("收藏恢复 = %v err %v", fv, err)
	}
	if res, err := NewSettingsRepo(db2).LoadAll(); err != nil || len(res) != 1 {
		t.Errorf("设置恢复 = %v err %v", res, err)
	}
	if u, err := NewUiStateRepo(db2).LoadAll(); err != nil || len(u) != 1 {
		t.Errorf("界面状态恢复 = %v err %v", u, err)
	}
	if ly, err := NewLyricsCacheRepo(db2).Get(xid); err != nil || ly == nil || ly.Content != "词" {
		t.Errorf("歌词恢复 = %+v err %v", ly, err)
	}
	if _, ok, err := NewColorCacheRepo(db2).Get("cov"); err != nil || !ok {
		t.Errorf("取色恢复 ok=%v err=%v", ok, err)
	}
	if v, err := NewTrackRepo(db2).Get(xid); err != nil || v.Title != "X" || v.Stale {
		t.Errorf("曲目恢复 = %+v err %v", v, err)
	}

	// 移除文件夹：除取色缓存外全部级联清掉。
	if err := NewFolderRepo(db2).Remove(f.ID); err != nil {
		t.Fatalf("Remove 文件夹: %v", err)
	}
	for table, want := range map[string]int{
		"tracks": 0, "queue_items": 0, "favs": 0, "lyrics_cache": 0, "library_folders": 0,
	} {
		if n := countRows(t, db2, table); n != want {
			t.Errorf("移除文件夹后 %s = %d 行, want %d", table, n, want)
		}
	}
	if n := countRows(t, db2, "color_cache"); n != 1 {
		t.Errorf("取色缓存应留着复用, got %d 行", n)
	}
}
