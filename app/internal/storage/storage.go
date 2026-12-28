// Package storage 是「本地持久层」模块（08 系统设计 二/三节）：
// 用纯 Go 的 modernc.org/sqlite 打开平台应用数据目录下的 swallowmusic.db，
// 负责建表与迁移、完整性检查与损坏重建的骨架。
//
// 本包提供持久层地基（Open / Migrate / 十张表 DDL / schema_meta 版本）与
// 各实体的读写仓储（FolderRepo、TrackRepo、QueueRepo、PlayStateRepo、SettingsRepo、
// LyricsCacheRepo、ColorCacheRepo、FavRepo、UiStateRepo），接口口径见 08 系统设计 §4.1。
package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // 纯 Go 驱动，注册名 "sqlite"，三端交叉编译零 C 工具链
)

// driverName 是 modernc.org/sqlite 注册的驱动名。
const driverName = "sqlite"

// DBFile 是数据库文件名（R14）。
const DBFile = "swallowmusic.db"

// SchemaVersion 是当前基线模式版本，写进 schema_meta.schema_version（R14 ②）。
// 之后加字段就在 migrations 里追加一步，并把这里 +1。
const SchemaVersion = 1

// DB 是一个已打开、已建表的 SQLite 连接。
// 内嵌 *sql.DB，调用方直接 db.Exec / db.Query 即可。
type DB struct {
	*sql.DB

	dir  string
	path string
}

// Open 在 dataDir 下创建目录并打开 swallowmusic.db（不存在则新建），
// 随后自动执行 Migrate。dataDir 为空时回落到 AppDataDir()。
func Open(dataDir string) (*DB, error) {
	if dataDir == "" {
		dataDir = AppDataDir()
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: 创建数据目录 %q: %w", dataDir, err)
	}
	path := filepath.Join(dataDir, DBFile)

	// 连接级 pragma 走 DSN，保证池里每条连接都生效。
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", path)
	sqlDB, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("storage: 打开 %s: %w", path, err)
	}
	// 纯 Go SQLite 单写者：连接池收到一条，省掉 SQLITE_BUSY 的边角情况。
	sqlDB.SetMaxOpenConns(1)

	db := &DB{DB: sqlDB, dir: dataDir, path: path}
	if err := db.Ping(); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("storage: 连接 %s: %w", path, err)
	}
	if err := db.Migrate(); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return db, nil
}

// Path 返回数据库文件的绝对路径。
func (db *DB) Path() string { return db.path }

// Dir 返回数据目录。
func (db *DB) Dir() string { return db.dir }

// Migrate 建出 08 文档第三节的十张表（幂等），并把 schema_meta.schema_version
// 写成 SchemaVersion。已有库按版本号一步步升级（R14 ②）。
func (db *DB) Migrate() error {
	current, err := db.schemaVersion()
	if err != nil {
		return err
	}
	if current > SchemaVersion {
		return fmt.Errorf("storage: 数据库模式版本 %d 比程序支持的 %d 更新", current, SchemaVersion)
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("storage: 开启迁移事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if current == 0 {
		for _, stmt := range baselineDDL {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("storage: 建表失败: %w", err)
			}
		}
		current = 1
	}
	// 基线之后的小版本升级往这里追加；目前没有。
	for v := current; v < SchemaVersion; v++ {
		for _, stmt := range migrations[v] {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("storage: 迁移到 v%d 失败: %w", v+1, err)
			}
		}
	}
	if err := setVersion(tx, SchemaVersion); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("storage: 提交迁移: %w", err)
	}
	return nil
}

// SchemaVersion 返回库里已生效的模式版本；未建库时为 0。
func (db *DB) SchemaVersion() (int, error) { return db.schemaVersion() }

func (db *DB) schemaVersion() (int, error) {
	// schema_meta 还不存在 = 全新库，版本 0。
	var has int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_meta'`).Scan(&has); err != nil {
		return 0, fmt.Errorf("storage: 读取 sqlite_master: %w", err)
	}
	if has == 0 {
		return 0, nil
	}
	var n int
	err := db.QueryRow(`SELECT CAST(value AS INTEGER) FROM schema_meta WHERE key = 'schema_version'`).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("storage: 读取 schema_version: %w", err)
	}
	return n, nil
}

// RebuildResult 是 CheckAndRebuild 的返回值（08 §4.1，R14 ②）。
type RebuildResult struct {
	Rebuilt    bool   // 是否发生了重建
	BackupPath string // 损坏文件的备份路径（未重建时为空）
	Reason     string // 检查失败原因摘要（未重建时为空）
}

// CheckAndRebuild 启动完整性检查（R14 ②）：PRAGMA quick_check 不通过时，
// 关闭当前连接、把损坏文件（含 -wal/-shm）改名为 *.corrupt-<ts> 备份，
// 重建空库并重新迁移，返回重建提示所需信息。
// 库健康时返回 {Rebuilt:false}，不做任何文件操作。
func (db *DB) CheckAndRebuild() (RebuildResult, error) {
	var ok string
	err := db.QueryRow(`PRAGMA quick_check`).Scan(&ok)
	if err == nil && ok == "ok" {
		return RebuildResult{}, nil
	}
	reason := "quick_check 返回: " + ok
	if err != nil {
		reason = "quick_check 报错: " + err.Error()
	}

	if err := db.Close(); err != nil {
		return RebuildResult{}, fmt.Errorf("storage: 重建前关闭损坏库: %w", err)
	}

	ts := time.Now().Format("20060102-150405")
	backup := db.path + ".corrupt-" + ts
	if err := os.Rename(db.path, backup); err != nil {
		return RebuildResult{}, fmt.Errorf("storage: 备份损坏库到 %s: %w", backup, err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if side := db.path + suffix; fileExists(side) {
			_ = os.Rename(side, backup+suffix) // 伴生文件尽力备份，失败不阻断
		}
	}

	reopened, err := Open(db.dir)
	if err != nil {
		return RebuildResult{}, fmt.Errorf("storage: 重建空库失败: %w", err)
	}
	*db = *reopened
	return RebuildResult{Rebuilt: true, BackupPath: backup, Reason: reason}, nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// migrations[v] 把库从 v 升到 v+1。基线表在 baselineDDL 里。
var migrations = map[int][]string{}

func setVersion(tx *sql.Tx, version int) error {
	_, err := tx.Exec(`INSERT INTO schema_meta (key, value) VALUES ('schema_version', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, fmt.Sprint(version))
	if err != nil {
		return fmt.Errorf("storage: 写入 schema_version: %w", err)
	}
	_, err = tx.Exec(`INSERT INTO schema_meta (key, value) VALUES ('migrated_at', strftime('%s','now') * 1000)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`)
	if err != nil {
		return fmt.Errorf("storage: 写入 migrated_at: %w", err)
	}
	return nil
}
