// FolderRepo（08 §4.1 FolderRepo.List / Add / Remove）——R01。
package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// FolderRepo 读写 library_folders 表。
type FolderRepo struct{ db *DB }

// NewFolderRepo 绑定一个已建表的库。
func NewFolderRepo(db *DB) *FolderRepo { return &FolderRepo{db: db} }

// List 按加入时间返回全部音乐库文件夹（R01 ①）。空库返回空切片。
func (r *FolderRepo) List() ([]Folder, error) {
	rows, err := r.db.Query(`SELECT id, path, COALESCE(added_at, 0), state
		FROM library_folders ORDER BY COALESCE(added_at, 0) ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("storage: 读取音乐库文件夹: %w", err)
	}
	defer rows.Close()

	out := []Folder{}
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Path, &f.AddedAt, &f.State); err != nil {
			return nil, fmt.Errorf("storage: 扫描文件夹行: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: 遍历音乐库文件夹: %w", err)
	}
	return out, nil
}

// Get 按主键取一个文件夹；不存在返回包装了 sql.ErrNoRows 的错误。
func (r *FolderRepo) Get(id int64) (Folder, error) {
	var f Folder
	err := r.db.QueryRow(`SELECT id, path, COALESCE(added_at, 0), state
		FROM library_folders WHERE id = ?`, id).Scan(&f.ID, &f.Path, &f.AddedAt, &f.State)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Folder{}, fmt.Errorf("storage: 文件夹 %d: %w", id, sql.ErrNoRows)
		}
		return Folder{}, fmt.Errorf("storage: 读取文件夹 %d: %w", id, err)
	}
	return f, nil
}

// Add 加入一个音乐库文件夹（state = active），按 path 唯一键幂等（R01 ①）：
// 路径已在库中时不报错、不产生第二行，原样返回已有那行（added_at 不被刷新）。
// path 先 filepath.Clean 去尾斜杠/规范化再作唯一键，避免 "/music" 与 "/music/" 落两行。
// 空路径返回 ErrEmptyPath。
func (r *FolderRepo) Add(path string) (Folder, error) {
	return r.add(path, FolderStateActive)
}

// AddMissing 同 Add，但以 state = missing 落库：添加时目录就已不可访问的文件夹
// 也进库（R01 ⑤不中断），列表里标灰、扫描时不产曲目。
func (r *FolderRepo) AddMissing(path string) (Folder, error) {
	return r.add(path, FolderStateMissing)
}

func (r *FolderRepo) add(path, state string) (Folder, error) {
	clean := strings.TrimSpace(filepath.Clean(path))
	if clean == "" || clean == "." {
		return Folder{}, fmt.Errorf("storage: 添加文件夹 %q: %w", path, ErrEmptyPath)
	}
	// path UNIQUE：冲突时 DO NOTHING 不动已有行，随后读回。
	if _, err := r.db.Exec(`INSERT INTO library_folders (path, added_at, state)
		VALUES (?, ?, ?) ON CONFLICT (path) DO NOTHING`, clean, nowMS(), state); err != nil {
		return Folder{}, fmt.Errorf("storage: 添加文件夹 %q: %w", clean, err)
	}
	return r.byPath(clean)
}

// Remove 按 id 移除文件夹（R01 ③「移除文件夹后其曲目从库中清除」）。
// tracks.folder_id 是 ON DELETE CASCADE，曲目随之外键级联删除，
// queue_items / favs / lyrics_cache 再顺着 tracks 的级联一并清掉。
// 文件夹不存在返回包装了 sql.ErrNoRows 的错误。
func (r *FolderRepo) Remove(id int64) error {
	res, err := r.db.Exec(`DELETE FROM library_folders WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("storage: 移除文件夹 %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("storage: 读取移除行数: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("storage: 文件夹 %d: %w", id, sql.ErrNoRows)
	}
	return nil
}

// SetState 更新文件夹状态（active / missing）——目录被移动或卸载后标灰（R01）。
func (r *FolderRepo) SetState(id int64, state string) error {
	if state != FolderStateActive && state != FolderStateMissing {
		return fmt.Errorf("storage: 文件夹状态 %q 非法（active/missing）", state)
	}
	if _, err := r.db.Exec(`UPDATE library_folders SET state = ? WHERE id = ?`, state, id); err != nil {
		return fmt.Errorf("storage: 更新文件夹 %d 状态: %w", id, err)
	}
	return nil
}

func (r *FolderRepo) byPath(path string) (Folder, error) {
	var f Folder
	err := r.db.QueryRow(`SELECT id, path, COALESCE(added_at, 0), state
		FROM library_folders WHERE path = ?`, path).Scan(&f.ID, &f.Path, &f.AddedAt, &f.State)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Folder{}, fmt.Errorf("storage: 文件夹 %q 写入后读不回: %w", path, sql.ErrNoRows)
		}
		return Folder{}, fmt.Errorf("storage: 读取文件夹 %q: %w", path, err)
	}
	return f, nil
}
