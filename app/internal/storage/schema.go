package storage

// baselineDDL 是 08 系统设计第三节的十张表（表名与关键列名与文档一致，
// 约束按文档：path 唯一、play_state 单行、外键级联清理）。
// 次要列（如封面尺寸、规范化搜索键）后续按需要在 migrations 里补。
var baselineDDL = []string{
	// R01 音乐库文件夹
	`CREATE TABLE IF NOT EXISTS library_folders (
		id       INTEGER PRIMARY KEY AUTOINCREMENT,
		path     TEXT NOT NULL UNIQUE,
		added_at INTEGER,
		state    TEXT NOT NULL DEFAULT 'active'
	)`,

	// R01/R08/R09/R10 曲目索引
	`CREATE TABLE IF NOT EXISTS tracks (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		folder_id    INTEGER REFERENCES library_folders (id) ON DELETE CASCADE,
		path         TEXT NOT NULL UNIQUE,
		title        TEXT,
		artist       TEXT,
		album        TEXT,
		year         INTEGER,
		track_no     INTEGER,
		duration_ms  INTEGER,
		format       TEXT,
		sample_rate  INTEGER,
		bit_depth    INTEGER,
		bitrate_kbps INTEGER,
		size_bytes   INTEGER,
		cover_kind   TEXT,
		cover_hash   TEXT,
		lyric_state  TEXT,
		mtime_ms     INTEGER,
		stale        INTEGER NOT NULL DEFAULT 0,
		unsupported  INTEGER NOT NULL DEFAULT 0,
		indexed_at   INTEGER
	)`,
	`CREATE INDEX IF NOT EXISTS tracks_folder_id ON tracks (folder_id)`,

	// R05/R14/R18 播放队列（position 0 起连续）
	`CREATE TABLE IF NOT EXISTS queue_items (
		position INTEGER PRIMARY KEY,
		track_id INTEGER NOT NULL REFERENCES tracks (id) ON DELETE CASCADE
	)`,

	// R03/R04/R14/R19 播放状态（单行）
	`CREATE TABLE IF NOT EXISTS play_state (
		id            INTEGER PRIMARY KEY CHECK (id = 1),
		track_id      INTEGER,
		position_ms   INTEGER,
		mode          TEXT,
		volume        INTEGER,
		muted         INTEGER,
		shuffle_order TEXT,
		shuffle_index INTEGER,
		updated_at    INTEGER
	)`,

	// R13/R14/R16 设置键值（value 为 JSON 编码）
	`CREATE TABLE IF NOT EXISTS settings (
		key   TEXT PRIMARY KEY,
		value TEXT
	)`,

	// R14 我的收藏
	`CREATE TABLE IF NOT EXISTS favs (
		track_id INTEGER PRIMARY KEY REFERENCES tracks (id) ON DELETE CASCADE,
		added_at INTEGER
	)`,

	// R10/R14 歌词缓存
	`CREATE TABLE IF NOT EXISTS lyrics_cache (
		track_id   INTEGER PRIMARY KEY REFERENCES tracks (id) ON DELETE CASCADE,
		path       TEXT,
		mtime_ms   INTEGER,
		size_bytes INTEGER,
		encoding   TEXT,
		content    TEXT
	)`,

	// R02/R13/R14 封面取色缓存
	`CREATE TABLE IF NOT EXISTS color_cache (
		cover_hash  TEXT PRIMARY KEY,
		tokens_json TEXT,
		updated_at  INTEGER
	)`,

	// R02/R14 界面状态（窗口尺寸、磁吸布局、区域显隐、视图、排序）
	`CREATE TABLE IF NOT EXISTS ui_state (
		key   TEXT PRIMARY KEY,
		value TEXT
	)`,

	// R14 ② 模式版本
	`CREATE TABLE IF NOT EXISTS schema_meta (
		key   TEXT PRIMARY KEY,
		value TEXT
	)`,
}
