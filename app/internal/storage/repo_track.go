// TrackRepo（08 §4.1 TrackRepo.UpsertBatch / Query / MarkStaleByAbsence / Get）。
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// View 是列表页的取数视图（08 §4.1 TrackRepo.Query 的「视图」入参）。
type View string

// 三个视图（R01 ② / R05 / R14）：音乐库、当前播放队列、我的收藏。
const (
	ViewLibrary View = "library"
	ViewQueue   View = "queue"
	ViewFavs    View = "favs"
)

// Sort 排序键 + 方向；Column 必须落在 SortColumns 的白名单里，否则 Query 报
// ErrUnknownSortColumn——排序列只取白名单常量、绝不拼用户输入，
// 这是 Query 防注入的半边（另半边是搜索词参数化）。
type Sort struct {
	Column string
	Desc   bool
}

// QuerySpec 一次列表查询：视图 + 搜索词 + 排序 + 分页。
// 零值可用：视图空按 library，Sort 为零用该视图默认排序，Limit<=0 不限条数。
type QuerySpec struct {
	View   View
	Search string // 对 title/artist/album 做参数化 LIKE '%…%'（R01 ②）
	Sort   Sort
	Limit  int
	Offset int
}

// 排序白名单：对外的键 → 三个视图各自的 SQL 片段。
// "added"/"position" 按视图取义：库=入库时间、队列=入队位置、收藏=收藏时间。
var sortWhitelist = map[string]struct{ library, queue, favs string }{
	"title":        {"t.title", "t.title", "t.title"},
	"artist":       {"t.artist", "t.artist", "t.artist"},
	"album":        {"t.album", "t.album", "t.album"},
	"year":         {"t.year", "t.year", "t.year"},
	"track_no":     {"t.track_no", "t.track_no", "t.track_no"},
	"duration_ms":  {"t.duration_ms", "t.duration_ms", "t.duration_ms"},
	"size_bytes":   {"t.size_bytes", "t.size_bytes", "t.size_bytes"},
	"mtime_ms":     {"t.mtime_ms", "t.mtime_ms", "t.mtime_ms"},
	"path":         {"t.path", "t.path", "t.path"},
	"id":           {"t.id", "t.id", "t.id"},
	"indexed_at":   {"t.indexed_at", "t.indexed_at", "t.indexed_at"},
	"format":       {"t.format", "t.format", "t.format"},
	"stale":        {"t.stale", "t.stale", "t.stale"},
	"unsupported":  {"t.unsupported", "t.unsupported", "t.unsupported"},
	"lyric_state":  {"t.lyric_state", "t.lyric_state", "t.lyric_state"},
	"cover_kind":   {"t.cover_kind", "t.cover_kind", "t.cover_kind"},
	"sample_rate":  {"t.sample_rate", "t.sample_rate", "t.sample_rate"},
	"bit_depth":    {"t.bit_depth", "t.bit_depth", "t.bit_depth"},
	"bitrate_kbps": {"t.bitrate_kbps", "t.bitrate_kbps", "t.bitrate_kbps"},
	"added":        {"t.indexed_at", "qi.position", "f.added_at"},
	"position":     {"t.indexed_at", "qi.position", "f.added_at"},
}

// SortColumns 返回排序白名单接受的全部键（升序，便于 UI 枚举与测试）。
func SortColumns() []string {
	cols := make([]string, 0, len(sortWhitelist))
	for c := range sortWhitelist {
		cols = append(cols, c)
	}
	sort.Strings(cols)
	return cols
}

// TrackRepo 读写 tracks 表（R01、R08、R09、R10、R14）。
type TrackRepo struct{ db *DB }

// NewTrackRepo 绑定一个已建表的库。
func NewTrackRepo(db *DB) *TrackRepo { return &TrackRepo{db: db} }

// upsertTrackSQL 按 path 唯一键插入或整行覆盖（R01 ④「再次扫描不产生重复条目」）。
// 曲目重新出现即恢复：stale 恒写 0。已存在行的 id 不受传入结构体的 id 影响。
const upsertTrackSQL = `INSERT INTO tracks (
		folder_id, path, title, artist, album, year, track_no, duration_ms, format,
		sample_rate, bit_depth, bitrate_kbps, size_bytes, cover_kind, cover_hash,
		lyric_state, mtime_ms, stale, unsupported, indexed_at)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?)
	ON CONFLICT (path) DO UPDATE SET
		folder_id    = COALESCE(excluded.folder_id, tracks.folder_id),
		title        = excluded.title,
		artist       = excluded.artist,
		album        = excluded.album,
		year         = excluded.year,
		track_no     = excluded.track_no,
		duration_ms  = excluded.duration_ms,
		format       = excluded.format,
		sample_rate  = excluded.sample_rate,
		bit_depth    = excluded.bit_depth,
		bitrate_kbps = excluded.bitrate_kbps,
		size_bytes   = excluded.size_bytes,
		cover_kind   = excluded.cover_kind,
		cover_hash   = excluded.cover_hash,
		lyric_state  = excluded.lyric_state,
		mtime_ms     = excluded.mtime_ms,
		stale        = 0,
		unsupported  = excluded.unsupported,
		indexed_at   = excluded.indexed_at`

// UpsertBatch 在单个事务里批量写入扫描结果（R01 ④），按 path 唯一键 upsert。
//
// 计数口径：added = 本批次中此前不在库里的去重路径数（批内重复 path 只算一次新增），
// updated = len(tracks) − added，即落到已有行上的写入次数（含批内重复）。
// 空批次返回 (0, 0, nil)；任一条失败整体回滚，不留半截索引。
func (r *TrackRepo) UpsertBatch(tracks []Track) (added, updated int, err error) {
	if len(tracks) == 0 {
		return 0, 0, nil
	}
	paths := make([]string, len(tracks))
	for i, t := range tracks {
		if strings.TrimSpace(t.Path) == "" {
			return 0, 0, fmt.Errorf("storage: 第 %d 条曲目缺少 path", i)
		}
		paths[i] = t.Path
	}
	existing, err := r.existingPaths(paths)
	if err != nil {
		return 0, 0, err
	}

	tx, err := r.db.Begin()
	if err != nil {
		return 0, 0, fmt.Errorf("storage: 开启批量写入事务: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	stmt, err := tx.Prepare(upsertTrackSQL)
	if err != nil {
		return 0, 0, fmt.Errorf("storage: 准备曲目 upsert 语句: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	distinct := make(map[string]bool, len(tracks))
	for _, t := range tracks {
		indexed := t.IndexedAt
		if indexed == 0 {
			indexed = nowMS()
		}
		if _, err = stmt.Exec(
			folderIDArg(t.FolderID), t.Path, t.Title, t.Artist, t.Album,
			t.Year, t.TrackNo, t.DurationMS, t.Format,
			t.SampleRate, t.BitDepth, t.BitrateKbps, t.SizeBytes,
			t.CoverKind, t.CoverHash, t.LyricState, t.MTimeMS,
			boolArg(t.Unsupported), indexed,
		); err != nil {
			return 0, 0, fmt.Errorf("storage: 写入曲目 %q: %w", t.Path, err)
		}
		if !existing[t.Path] && !distinct[t.Path] {
			added++
		}
		distinct[t.Path] = true
	}
	if err = stmt.Close(); err != nil {
		return 0, 0, fmt.Errorf("storage: 收尾曲目 upsert 语句: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("storage: 提交批量写入: %w", err)
	}
	return added, len(tracks) - added, nil
}

// existingPaths 查出这批路径里已经在库中的那些。
// 路径集合作为一个 JSON 参数交给 json_each 展开，避开 SQLite 的绑定变量个数上限
// （整库重扫时一次可能上千条路径）。
func (r *TrackRepo) existingPaths(paths []string) (map[string]bool, error) {
	blob, err := json.Marshal(paths)
	if err != nil {
		return nil, fmt.Errorf("storage: 编码路径集合: %w", err)
	}
	rows, err := r.db.Query(`SELECT t.path FROM tracks t
		WHERE t.path IN (SELECT value FROM json_each(?))`, string(blob))
	if err != nil {
		return nil, fmt.Errorf("storage: 查询已存在曲目路径: %w", err)
	}
	defer rows.Close()

	have := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("storage: 读取已存在曲目路径: %w", err)
		}
		have[p] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: 遍历已存在曲目路径: %w", err)
	}
	return have, nil
}

// Get 按主键取一首；不存在时返回包装了 sql.ErrNoRows 的错误（errors.Is 可判）。
func (r *TrackRepo) Get(id int64) (Track, error) {
	t, err := scanTrack(r.db.QueryRow(`SELECT `+trackColumns+` FROM tracks t WHERE t.id = ?`, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Track{}, fmt.Errorf("storage: 曲目 %d: %w", id, sql.ErrNoRows)
		}
		return Track{}, err
	}
	return t, nil
}

// Query 列表页查询（R01 ②、R05、R14）：视图 + 搜索 + 排序 + 分页。
// 音乐库视图滤掉 stale=1 的失效条目（R01「文件消失标记失效」）；队列/收藏视图
// 按各自关联表返回全部行——失效曲目仍会出现在队列里（UI 置灰），取舍交上层。
// 无匹配行返回空切片而非 nil，调用方可直接 range。
func (r *TrackRepo) Query(q QuerySpec) ([]Track, error) {
	sqlText, args, err := r.buildQuery(q)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.Query(sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("storage: 查询曲目列表: %w", err)
	}
	defer rows.Close()

	out := []Track{}
	for rows.Next() {
		t, err := scanTrack(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: 遍历曲目列表: %w", err)
	}
	return out, nil
}

// Count 与 Query 同口径的行数（分页控件用），忽略 QuerySpec 的 Limit/Offset，
// 但分页参数非法时同样报 ErrInvalidPaging，免得把坏参数静默吃掉。
func (r *TrackRepo) Count(q QuerySpec) (int, error) {
	if q.Limit < 0 || q.Offset < 0 {
		return 0, fmt.Errorf("storage: limit=%d offset=%d: %w", q.Limit, q.Offset, ErrInvalidPaging)
	}
	spec := q
	spec.Limit, spec.Offset = 0, 0
	sqlText, args, err := r.buildQuery(spec)
	if err != nil {
		return 0, err
	}
	var n int
	if err := r.db.QueryRow("SELECT count(*) FROM ("+sqlText+")", args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("storage: 统计曲目数量: %w", err)
	}
	return n, nil
}

// buildQuery 把 QuerySpec 编成 SQL 与参数。返回的 SQL 里唯一的可变标识符
// 来自 sortWhitelist / 视图常量，其余全部是 ? 占位。
func (r *TrackRepo) buildQuery(q QuerySpec) (string, []any, error) {
	view := q.View
	if view == "" {
		view = ViewLibrary
	}
	var from string
	conds := []string{}
	switch view {
	case ViewLibrary:
		from = "FROM tracks t"
		conds = append(conds, "t.stale = 0")
	case ViewQueue:
		from = "FROM queue_items qi JOIN tracks t ON t.id = qi.track_id"
	case ViewFavs:
		from = "FROM favs f JOIN tracks t ON t.id = f.track_id"
	default:
		return "", nil, fmt.Errorf("storage: 查询视图 %q: %w", q.View, ErrUnknownView)
	}
	if q.Limit < 0 || q.Offset < 0 {
		return "", nil, fmt.Errorf("storage: limit=%d offset=%d: %w", q.Limit, q.Offset, ErrInvalidPaging)
	}

	var args []any
	if s := strings.TrimSpace(q.Search); s != "" {
		conds = append(conds, `(t.title LIKE ? ESCAPE '\' OR t.artist LIKE ? ESCAPE '\' OR t.album LIKE ? ESCAPE '\')`)
		like := "%" + escapeLike(s) + "%"
		args = append(args, like, like, like)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	orderBy, err := q.sortSQL(view)
	if err != nil {
		return "", nil, err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "SELECT %s %s %s ORDER BY %s", trackColumns, from, where, orderBy)
	if q.Limit > 0 {
		b.WriteString(" LIMIT ?")
		args = append(args, q.Limit)
	}
	if q.Offset > 0 {
		b.WriteString(" OFFSET ?")
		args = append(args, q.Offset)
	}
	return b.String(), args, nil
}

// sortSQL 把排序键过白名单并拼出 ORDER BY 片段；Sort 为零值时用视图默认排序。
func (q QuerySpec) sortSQL(view View) (string, error) {
	col := strings.ToLower(strings.TrimSpace(q.Sort.Column))
	if col == "" {
		switch view {
		case ViewQueue:
			return "qi.position ASC, t.id ASC", nil // 队列按入队位置（R05）
		case ViewFavs:
			return "f.added_at ASC, t.id ASC", nil // 收藏按收藏时间（R14）
		default:
			return "t.title COLLATE NOCASE ASC, t.id ASC", nil // 库默认按标题
		}
	}
	entry, ok := sortWhitelist[col]
	if !ok {
		return "", fmt.Errorf("storage: 排序列 %q: %w", q.Sort.Column, ErrUnknownSortColumn)
	}
	expr := entry.library
	switch view {
	case ViewQueue:
		expr = entry.queue
	case ViewFavs:
		expr = entry.favs
	}
	dir := "ASC"
	if q.Sort.Desc {
		dir = "DESC"
	}
	// 文本列叠 NOCASE：SQLite 默认 BINARY 排序会把大写整体排到小写前面。
	switch col {
	case "title", "artist", "album", "format", "cover_kind", "lyric_state", "path":
		return expr + " COLLATE NOCASE " + dir + ", t.id " + dir, nil
	}
	return expr + " " + dir + ", t.id " + dir, nil
}

// MarkStaleByAbsence 增量扫描收尾（R01「扫描增量更新：文件消失标记失效」、R14）：
// 把该文件夹下本次未出现、且尚未失效（stale=0）的曲目置 stale=1，返回本次置位数
// （重复扫描不重复计数）。重新出现由 UpsertBatch 把 stale 写回 0。
//
// folderID <= 0 表示「无归属曲目」那一批（拖入 / 打开方式进来的，folder_id IS NULL）。
// seen 为空按「该范围内一首都没见到」处理，会把该范围的曲目全量置失效——
// 调用方只在确认目录确实不可访问时传空集合。
func (r *TrackRepo) MarkStaleByAbsence(folderID int64, seen map[string]bool) (int, error) {
	paths := make([]string, 0, len(seen))
	for p := range seen {
		if p != "" {
			paths = append(paths, p)
		}
	}
	blob, err := json.Marshal(paths)
	if err != nil {
		return 0, fmt.Errorf("storage: 编码已见路径: %w", err)
	}

	folder := "folder_id IS NULL"
	args := []any{}
	if folderID > 0 {
		folder = "folder_id = ?"
		args = append(args, folderID)
	}
	// SQLite 的 UPDATE 不支持表别名，这里不能用 t. 前缀。
	stmt := `UPDATE tracks SET stale = 1 WHERE ` + folder + ` AND stale = 0
		AND path NOT IN (SELECT value FROM json_each(?))`
	args = append(args, string(blob))

	res, err := r.db.Exec(stmt, args...)
	if err != nil {
		return 0, fmt.Errorf("storage: 标记失效曲目: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("storage: 读取失效置位数: %w", err)
	}
	return int(n), nil
}

// Remove 按 id 删除曲目行（R05 工具条「移除」）；queue_items/favs 经 FK CASCADE 同删。
func (r *TrackRepo) Remove(id int64) error {
	res, err := r.db.Exec(`DELETE FROM tracks WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("storage: 删除曲目 %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("storage: 曲目 %d 不存在", id)
	}
	return nil
}

// ClearStale 单点清除失效标记（扫描器确认文件仍在、但元数据未变而跳过 Upsert 时使用）。
func (r *TrackRepo) ClearStale(id int64) error {
	if _, err := r.db.Exec(`UPDATE tracks SET stale = 0 WHERE id = ?`, id); err != nil {
		return fmt.Errorf("storage: 清除曲目 %d 的失效标记: %w", id, err)
	}
	return nil
}

// escapeLike 转义搜索词里的 LIKE 通配符与转义符，让用户输入的 % _ \ 按字面匹配，
// 与 buildQuery 里的 ESCAPE '\' 子句配对。
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
