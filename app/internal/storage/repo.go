// 本文件是仓储层（08 系统设计 §4.1 存储读写操作）的公共地基：
// NULL 安全的扫描器、时间戳、哨兵错误。各实体的仓储分别放在
// repo_folder.go / repo_track.go / repo_queue.go / repo_playstate.go /
// repo_kv.go / repo_cache.go / repo_fav.go。
package storage

import (
	"errors"
	"fmt"
	"time"
)

// 哨兵错误：调用方用 errors.Is 判别，不依赖错误文案。
var (
	// ErrUnknownView QuerySpec.View 不在 library/queue/favs 之内。
	ErrUnknownView = errors.New("storage: 未知的查询视图")
	// ErrUnknownSortColumn QuerySpec.Sort 不在排序白名单之内（防注入的拒绝分支）。
	ErrUnknownSortColumn = errors.New("storage: 不支持的排序列")
	// ErrInvalidPaging QuerySpec.Limit/Offset 为负数。
	ErrInvalidPaging = errors.New("storage: 分页参数非法")
	// ErrEmptyPath FolderRepo.Add 收到空路径。
	ErrEmptyPath = errors.New("storage: 文件夹路径为空")
	// ErrEmptyKey 键值仓储（settings/ui_state）收到空键。
	ErrEmptyKey = errors.New("storage: 键为空")
)

// rowScanner 让同一套扫描代码既能读 *sql.Rows 也能读 *sql.Row。
type rowScanner interface {
	Scan(dest ...any) error
}

// scanTrack 按 trackColumns 的顺序把一行 tracks 读进 Track。
// 可空列（NULL）回落为零值：文本为 ""，数值为 0，布尔为 false。
func scanTrack(s rowScanner) (Track, error) {
	var t Track
	err := s.Scan(
		&t.ID, nullInt{&t.FolderID}, &t.Path,
		nullStr{&t.Title}, nullStr{&t.Artist}, nullStr{&t.Album},
		nullInt{&t.Year}, nullInt{&t.TrackNo}, nullInt{&t.DurationMS},
		nullStr{&t.Format}, nullInt{&t.SampleRate}, nullInt{&t.BitDepth},
		nullInt{&t.BitrateKbps}, nullInt{&t.SizeBytes},
		nullStr{&t.CoverKind}, nullStr{&t.CoverHash}, nullStr{&t.LyricState},
		nullInt{&t.MTimeMS}, nullBool{&t.Stale}, nullBool{&t.Unsupported},
		nullInt{&t.IndexedAt},
	)
	if err != nil {
		return Track{}, fmt.Errorf("storage: 读取曲目行: %w", err)
	}
	return t, nil
}

// trackColumns 是 SELECT 曲目时固定的列序，必须和 scanTrack 的入参顺序一致。
const trackColumns = `t.id, t.folder_id, t.path, t.title, t.artist, t.album, t.year, t.track_no,
	t.duration_ms, t.format, t.sample_rate, t.bit_depth, t.bitrate_kbps, t.size_bytes,
	t.cover_kind, t.cover_hash, t.lyric_state, t.mtime_ms, t.stale, t.unsupported, t.indexed_at`

// nullStr 把 TEXT/NULL 扫进普通 string。
type nullStr struct{ p *string }

func (n nullStr) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*n.p = ""
	case string:
		*n.p = v
	case []byte:
		*n.p = string(v)
	default:
		return fmt.Errorf("storage: 文本列不可扫描类型 %T", src)
	}
	return nil
}

// nullInt 把 INTEGER/NULL 扫进普通 int64。
type nullInt struct{ p *int64 }

func (n nullInt) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*n.p = 0
	case int64:
		*n.p = v
	case int:
		*n.p = int64(v)
	case float64:
		*n.p = int64(v)
	default:
		return fmt.Errorf("storage: 整数列不可扫描类型 %T", src)
	}
	return nil
}

// nullBool 把 0/1/NULL 扫进普通 bool。
type nullBool struct{ p *bool }

func (n nullBool) Scan(src any) error {
	var v int64
	if err := (nullInt{&v}).Scan(src); err != nil {
		return err
	}
	*n.p = v != 0
	return nil
}

// folderIDArg 把「无归属」(0) 写成 NULL：tracks.folder_id 是外键，
// 写 0 会撞上不存在的 library_folders(id)=0。AUTOINCREMENT 从 1 起，0 永不合法。
func folderIDArg(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// boolArg 把 bool 写成 0/1。
func boolArg(b bool) int {
	if b {
		return 1
	}
	return 0
}

// nowMS 是当前 Unix 毫秒（08 文档里所有 *_at / *_ms 列的口径）。
func nowMS() int64 { return time.Now().UnixMilli() }
