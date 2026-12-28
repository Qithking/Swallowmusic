// LyricsCacheRepo / ColorCacheRepo（08 §4.1 歌词缓存与取色缓存）——R10、R02、R13、R14。
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// LyricsCacheRepo 读写 lyrics_cache 表（歌词正文与来源文件的指纹，R10）。
type LyricsCacheRepo struct{ db *DB }

// NewLyricsCacheRepo 绑定一个已建表的库。
func NewLyricsCacheRepo(db *DB) *LyricsCacheRepo { return &LyricsCacheRepo{db: db} }

// Get 取某曲目的歌词缓存；没有缓存返回 (nil, nil)（R10 未命中由上层去读 .lrc）。
func (r *LyricsCacheRepo) Get(trackID int64) (*LyricCacheEntry, error) {
	var (
		path     sql.NullString
		mtime    sql.NullInt64
		size     sql.NullInt64
		encoding sql.NullString
		content  sql.NullString
	)
	err := r.db.QueryRow(`SELECT track_id, path, mtime_ms, size_bytes, encoding, content
		FROM lyrics_cache WHERE track_id = ?`, trackID).
		Scan(new(int64), &path, &mtime, &size, &encoding, &content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("storage: 读取歌词缓存 (曲目 %d): %w", trackID, err)
	}
	return &LyricCacheEntry{
		TrackID:   trackID,
		Path:      path.String,
		MTimeMS:   mtime.Int64,
		SizeBytes: size.Int64,
		Encoding:  encoding.String,
		Content:   content.String,
	}, nil
}

// Put 写入/覆盖某曲目的歌词缓存（按 track_id UPSERT，R10）。
func (r *LyricsCacheRepo) Put(entry *LyricCacheEntry) error {
	if entry == nil {
		return errors.New("storage: 写歌词缓存: 传入 nil")
	}
	if entry.TrackID <= 0 {
		return fmt.Errorf("storage: 写歌词缓存: 曲目 id 非法 (%d)", entry.TrackID)
	}
	_, err := r.db.Exec(`INSERT INTO lyrics_cache (track_id, path, mtime_ms, size_bytes, encoding, content)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (track_id) DO UPDATE SET
			path       = excluded.path,
			mtime_ms   = excluded.mtime_ms,
			size_bytes = excluded.size_bytes,
			encoding   = excluded.encoding,
			content    = excluded.content`,
		entry.TrackID, entry.Path, entry.MTimeMS, entry.SizeBytes, entry.Encoding, entry.Content)
	if err != nil {
		return fmt.Errorf("storage: 写歌词缓存 (曲目 %d): %w", entry.TrackID, err)
	}
	return nil
}

// Evict 主动失效某曲目的歌词缓存（同名 .lrc 被改/删，R10）。
func (r *LyricsCacheRepo) Evict(trackID int64) error {
	if _, err := r.db.Exec(`DELETE FROM lyrics_cache WHERE track_id = ?`, trackID); err != nil {
		return fmt.Errorf("storage: 清除歌词缓存 (曲目 %d): %w", trackID, err)
	}
	return nil
}

// PruneStale 清掉「已失效曲目」的歌词缓存（R10、R14）：曲目 stale=1 时 .lrc 也读不到，
// 缓存留着只会占体积。曲目被删除的情形由 lyrics_cache 的 ON DELETE CASCADE 覆盖，
// 本方法专门补 stale 这一条路。返回被清掉的条数。
func (r *LyricsCacheRepo) PruneStale() (int, error) {
	res, err := r.db.Exec(`DELETE FROM lyrics_cache
		WHERE track_id IN (SELECT id FROM tracks WHERE stale = 1)`)
	if err != nil {
		return 0, fmt.Errorf("storage: 清理失效歌词缓存: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("storage: 读取歌词清理行数: %w", err)
	}
	return int(n), nil
}

// Count 返回歌词缓存条数（测试与设置页「重建数据库」提示用）。
func (r *LyricsCacheRepo) Count() (int, error) {
	var n int
	if err := r.db.QueryRow(`SELECT count(*) FROM lyrics_cache`).Scan(&n); err != nil {
		return 0, fmt.Errorf("storage: 统计歌词缓存: %w", err)
	}
	return n, nil
}

// ColorCacheRepo 读写 color_cache 表（封面哈希 → 主题令牌，R02/R13/R14）。
type ColorCacheRepo struct{ db *DB }

// NewColorCacheRepo 绑定一个已建表的库。
func NewColorCacheRepo(db *DB) *ColorCacheRepo { return &ColorCacheRepo{db: db} }

// Get 按封面哈希取主题令牌；未命中返回 ok=false（R02 取色优先读缓存）。
func (r *ColorCacheRepo) Get(coverHash string) (tokens json.RawMessage, ok bool, err error) {
	if coverHash == "" {
		return nil, false, nil // 无封面（cover_hash 为空）永远不算命中
	}
	var raw sql.NullString
	err = r.db.QueryRow(`SELECT tokens_json FROM color_cache WHERE cover_hash = ?`, coverHash).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("storage: 读取取色缓存 %q: %w", coverHash, err)
	}
	if !raw.Valid || raw.String == "" {
		return nil, false, nil
	}
	return json.RawMessage(raw.String), true, nil
}

// GetInto 取令牌并反序列化进 out；未命中返回 (false, nil)。
func (r *ColorCacheRepo) GetInto(coverHash string, out any) (bool, error) {
	raw, ok, err := r.Get(coverHash)
	if err != nil || !ok {
		return ok, err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return false, fmt.Errorf("storage: 解析取色缓存 %q: %w", coverHash, err)
	}
	return true, nil
}

// Put 写入取色结果（按 cover_hash UPSERT）。
// tokens 传结构体/map 由 encoding/json 编码，传 json.RawMessage 原样存。
func (r *ColorCacheRepo) Put(coverHash string, tokens any) error {
	if coverHash == "" {
		return errors.New("storage: 写取色缓存: cover_hash 为空")
	}
	blob, err := encodeJSON(tokens)
	if err != nil {
		return fmt.Errorf("storage: 写取色缓存 %q: %w", coverHash, err)
	}
	_, err = r.db.Exec(`INSERT INTO color_cache (cover_hash, tokens_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT (cover_hash) DO UPDATE SET
			tokens_json = excluded.tokens_json,
			updated_at  = excluded.updated_at`,
		coverHash, blob, nowMS())
	if err != nil {
		return fmt.Errorf("storage: 写取色缓存 %q: %w", coverHash, err)
	}
	return nil
}

// Evict 清掉某个封面哈希的取色缓存。
func (r *ColorCacheRepo) Evict(coverHash string) error {
	if _, err := r.db.Exec(`DELETE FROM color_cache WHERE cover_hash = ?`, coverHash); err != nil {
		return fmt.Errorf("storage: 清除取色缓存 %q: %w", coverHash, err)
	}
	return nil
}
