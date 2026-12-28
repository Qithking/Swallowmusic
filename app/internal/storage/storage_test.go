package storage

import (
	"path/filepath"
	"testing"
)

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
