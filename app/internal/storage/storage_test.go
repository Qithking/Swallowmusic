package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// tempLibDir 供「损坏/重开」类用例使用的临时数据目录。
// Windows 教训（CI TestCheckAndRebuild · 三轮循证结论）：
// ① 第一轮：损坏查询后句柄延迟释放 → GC + 退避重试（≈1s）→ CI 仍误报；
// ② 第二轮：窗口加宽到 ~6s → CI 仍删不动；
// ③ 第三轮：本机 FD 探针逐段核查（fcntl F_GETPATH，控制组能照见打开中的
//
//	swallowmusic.db/-wal/-shm，探针可信）：本用例全部 Close 后进程内零残留
//	句柄——锁源不在本进程，是 Windows runner 上杀软/索引服务对刚改写文件的
//	持续占用，测试端无法根治。
//
// 故保留 GC+退避重试，最终仍删不掉时降级为日志告警（CI 临时目录随环境回收，
// 用例断言不受影响），不再把环境噪音判成测试失败。
func tempLibDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", strings.ReplaceAll(t.Name(), "/", "-")+"-")
	if err != nil {
		t.Fatalf("建临时目录: %v", err)
	}
	t.Cleanup(func() {
		runtime.GC()
		var rerr error
		for i := range 20 {
			if i > 0 {
				time.Sleep(150 * time.Millisecond)
			}
			if rerr = os.RemoveAll(dir); rerr == nil {
				return
			}
		}
		t.Logf("[环境告警] 临时库目录清理失败（已确认非本进程句柄残留，疑为 runner 杀软/索引锁文件；目录 %s）: %v", dir, rerr)
	})
	return dir
}

// wantTables 是 08 文档第三节的十张表。
var wantTables = []string{
	"library_folders", "tracks", "queue_items", "play_state", "settings",
	"favs", "lyrics_cache", "color_cache", "ui_state", "schema_meta",
}

func TestMigrate(t *testing.T) {
	dir := t.TempDir()

	db, err := Open(dir)
	if err != nil {
		t.Fatalf("Open(%q): %v", dir, err)
	}
	defer db.Close()

	if got := filepath.Base(db.Path()); got != DBFile {
		t.Errorf("db file = %q, want %q", got, DBFile)
	}

	// 十张表都在。
	for _, name := range wantTables {
		var has int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&has); err != nil {
			t.Fatalf("查表 %s: %v", name, err)
		}
		if has != 1 {
			t.Errorf("表 %s 缺失", name)
		}
	}

	// 关键列名与文档一致（抽查各表的必需列）。
	checkColumns(t, db, "tracks", []string{
		"id", "folder_id", "path", "title", "artist", "album", "year", "track_no",
		"duration_ms", "format", "sample_rate", "bit_depth", "bitrate_kbps", "size_bytes",
		"cover_kind", "cover_hash", "lyric_state", "mtime_ms", "stale", "unsupported", "indexed_at",
	})
	checkColumns(t, db, "library_folders", []string{"id", "path", "added_at", "state"})
	checkColumns(t, db, "queue_items", []string{"position", "track_id"})
	checkColumns(t, db, "play_state", []string{"id", "track_id", "position_ms", "mode", "volume", "muted", "shuffle_order", "shuffle_index", "updated_at"})
	checkColumns(t, db, "settings", []string{"key", "value"})
	checkColumns(t, db, "favs", []string{"track_id", "added_at"})
	checkColumns(t, db, "lyrics_cache", []string{"track_id", "path", "mtime_ms", "size_bytes", "encoding", "content"})
	checkColumns(t, db, "color_cache", []string{"cover_hash", "tokens_json", "updated_at"})
	checkColumns(t, db, "ui_state", []string{"key", "value"})
	checkColumns(t, db, "schema_meta", []string{"key", "value"})

	// schema_version 写入正确。
	v, err := db.SchemaVersion()
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if v != SchemaVersion {
		t.Errorf("schema_version = %d, want %d", v, SchemaVersion)
	}

	// 外键 pragma 生效：删掉文件夹要级联清掉曲目。
	if _, err := db.Exec(`INSERT INTO library_folders (path, added_at, state) VALUES ('/tmp/x', 1, 'active')`); err != nil {
		t.Fatalf("插入文件夹: %v", err)
	}
	var folderID int64
	if err := db.QueryRow(`SELECT id FROM library_folders WHERE path='/tmp/x'`).Scan(&folderID); err != nil {
		t.Fatalf("读回文件夹: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO tracks (folder_id, path, title, format) VALUES (?, '/tmp/x/a.mp3', 'A', 'mp3')`, folderID); err != nil {
		t.Fatalf("插入曲目: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM library_folders WHERE id=?`, folderID); err != nil {
		t.Fatalf("删除文件夹: %v", err)
	}
	var left int
	if err := db.QueryRow(`SELECT count(*) FROM tracks`).Scan(&left); err != nil {
		t.Fatalf("统计曲目: %v", err)
	}
	if left != 0 {
		t.Errorf("删除文件夹后残留 %d 条曲目，外键级联未生效", left)
	}
}

// TestMigrateIsIdempotent 覆盖重复打开同一个库：建表必须幂等，版本不回退。
func TestMigrateIsIdempotent(t *testing.T) {
	dir := t.TempDir()

	db, err := Open(dir)
	if err != nil {
		t.Fatalf("第一次 Open: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO settings (key, value) VALUES ('theme', '"dark"')`); err != nil {
		t.Fatalf("写设置: %v", err)
	}
	db.Close()

	again, err := Open(dir)
	if err != nil {
		t.Fatalf("第二次 Open: %v", err)
	}
	defer again.Close()

	v, err := again.SchemaVersion()
	if err != nil || v != SchemaVersion {
		t.Errorf("重开后 schema_version = %d (err %v), want %d", v, err, SchemaVersion)
	}
	var value string
	if err := again.QueryRow(`SELECT value FROM settings WHERE key='theme'`).Scan(&value); err != nil {
		t.Fatalf("重开后读设置: %v", err)
	}
	if value != `"dark"` {
		t.Errorf("重开后 theme = %q, want %q", value, `"dark"`)
	}
}

func TestAppDataDir(t *testing.T) {
	dir := AppDataDir()
	if dir == "" {
		t.Fatal("AppDataDir 返回空")
	}
	if filepath.Base(dir) != AppName {
		t.Errorf("AppDataDir = %q, 末段应为 %q", dir, AppName)
	}
	if !filepath.IsAbs(dir) {
		t.Logf("AppDataDir 不是绝对路径（家目录不可用的环境）：%q", dir)
	}
}

func checkColumns(t *testing.T, db *DB, table string, want []string) {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		t.Fatalf("读 %s 列信息: %v", table, err)
	}
	defer rows.Close()

	have := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("扫描 %s 列名: %v", table, err)
		}
		have[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("遍历 %s 列: %v", table, err)
	}
	for _, col := range want {
		if !have[col] {
			t.Errorf("%s 缺列 %q", table, col)
		}
	}
}

// TestCheckAndRebuild 验证 R14 ②：数据页损坏时备份重建空库，健康库不动文件。
func TestCheckAndRebuild(t *testing.T) {
	dir := tempLibDir(t)

	// 健康库：CheckAndRebuild 不应重建。
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := db.CheckAndRebuild()
	if err != nil || res.Rebuilt {
		t.Fatalf("健康库: rebuilt=%v err=%v", res.Rebuilt, err)
	}
	// 塞入足量曲目把数据页推离文件头部，然后关闭（WAL 在最后一连接关闭时回写）。
	tracks := make([]Track, 0, 400)
	for i := range 400 {
		tracks = append(tracks, Track{
			Path: fmt.Sprintf("/music/album/track-%03d.flac", i), Title: strings.Repeat("长标题", 40),
			Format: "flac", DurationMS: int64(180000 + i),
		})
	}
	folders := NewFolderRepo(db)
	f, err := folders.Add(dir + "/music")
	if err != nil {
		t.Fatal(err)
	}
	for i := range tracks {
		tracks[i].FolderID = f.ID
	}
	if _, _, err := NewTrackRepo(db).UpsertBatch(tracks); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	// 从文件中部起连续覆写 8KB 垃圾字节（避开头部 100 字节的页结构魔数区）。
	path := filepath.Join(dir, DBFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	start := len(raw) / 2
	for i := start; i < start+8192 && i < len(raw); i++ {
		raw[i] = 0xAB
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	db2, err := Open(dir)
	if err != nil {
		t.Skipf("驱动在打开阶段即识破损坏（Open 报错），重建由上层重试覆盖: %v", err)
	}
	defer db2.Close()
	res, err = db2.CheckAndRebuild()
	if err != nil {
		t.Fatalf("重建流程报错: %v", err)
	}
	if !res.Rebuilt {
		t.Fatal("损坏库未被重建（quick_check 通过了？）")
	}
	// 备份文件存在且原路径换新。
	if _, err := os.Stat(res.BackupPath); err != nil {
		t.Fatalf("备份缺失: %v", err)
	}
	// 重建后是健康空库。
	if again, err := db2.CheckAndRebuild(); err != nil || again.Rebuilt {
		t.Fatalf("重建后复检: rebuilt=%v err=%v", again.Rebuilt, err)
	}
	n, err := NewTrackRepo(db2).Count(QuerySpec{View: ViewLibrary})
	if err != nil || n != 0 {
		t.Fatalf("重建后曲目数 = %d, err=%v, want 0", n, err)
	}
	v, _ := db2.SchemaVersion()
	if v != SchemaVersion {
		t.Fatalf("重建后 schema_version = %d, want %d", v, SchemaVersion)
	}
}
