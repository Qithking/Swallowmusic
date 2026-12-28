// FavRepo（08 §4.1 FavRepo.List / Add / Remove，加一个 IsFav 便捷判定）——R14、03 表二 #11。
package storage

import (
	"database/sql"
	"errors"
	"fmt"
)

// FavRepo 读写 favs 表（心形点亮的收藏集合，可增删并跨会话保留）。
type FavRepo struct{ db *DB }

// NewFavRepo 绑定一个已建表的库。
func NewFavRepo(db *DB) *FavRepo { return &FavRepo{db: db} }

// List 按收藏时间返回全部收藏的曲目 id（R14）。空集合返回空切片。
func (r *FavRepo) List() ([]int64, error) {
	rows, err := r.db.Query(`SELECT track_id FROM favs
		ORDER BY COALESCE(added_at, 0) ASC, track_id ASC`)
	if err != nil {
		return nil, fmt.Errorf("storage: 读取收藏列表: %w", err)
	}
	defer rows.Close()

	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("storage: 扫描收藏行: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: 遍历收藏列表: %w", err)
	}
	return out, nil
}

// Add 收藏一首（INSERT OR IGNORE，R14）：重复点亮幂等，不报错也不改变原有 added_at。
// track_id 必须已在 tracks 里（外键约束），否则返回错误。
func (r *FavRepo) Add(trackID int64) error {
	if trackID <= 0 {
		return fmt.Errorf("storage: 收藏: 曲目 id 非法 (%d)", trackID)
	}
	_, err := r.db.Exec(`INSERT INTO favs (track_id, added_at) VALUES (?, ?)
		ON CONFLICT (track_id) DO NOTHING`, trackID, nowMS())
	if err != nil {
		return fmt.Errorf("storage: 收藏曲目 %d: %w", trackID, err)
	}
	return nil
}

// Remove 取消收藏（R14）；没收藏过也不报错，幂等。
func (r *FavRepo) Remove(trackID int64) error {
	if _, err := r.db.Exec(`DELETE FROM favs WHERE track_id = ?`, trackID); err != nil {
		return fmt.Errorf("storage: 取消收藏曲目 %d: %w", trackID, err)
	}
	return nil
}

// IsFav 判断某曲目是否已收藏（列表页心形与托盘菜单打勾用，R14）。
func (r *FavRepo) IsFav(trackID int64) (bool, error) {
	var n int
	err := r.db.QueryRow(`SELECT count(*) FROM favs WHERE track_id = ?`, trackID).Scan(&n)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) { // count(*) 理论上不会没行，兜一层
			return false, nil
		}
		return false, fmt.Errorf("storage: 查询收藏状态 (曲目 %d): %w", trackID, err)
	}
	return n > 0, nil
}

// Toggle 翻转收藏状态，返回翻转后是否已收藏（列表页点心形，R14）。
func (r *FavRepo) Toggle(trackID int64) (bool, error) {
	fav, err := r.IsFav(trackID)
	if err != nil {
		return false, err
	}
	if fav {
		if err := r.Remove(trackID); err != nil {
			return false, err
		}
		return false, nil
	}
	if err := r.Add(trackID); err != nil {
		return false, err
	}
	return true, nil
}

// Count 返回收藏总数（状态栏计数/设置页提示）。
func (r *FavRepo) Count() (int, error) {
	var n int
	if err := r.db.QueryRow(`SELECT count(*) FROM favs`).Scan(&n); err != nil {
		return 0, fmt.Errorf("storage: 统计收藏数: %w", err)
	}
	return n, nil
}
