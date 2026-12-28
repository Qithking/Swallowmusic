// QueueRepo（08 §4.1 QueueRepo.Load / Save）——R05、R14、R18。
package storage

import (
	"fmt"
	"strings"
)

// QueueRepo 读写 queue_items 表。第一期只有一条当前播放队列（03 表二 #6），
// 整表即该队列，position 从 0 起连续（08 §三）。
type QueueRepo struct{ db *DB }

// NewQueueRepo 绑定一个已建表的库。
func NewQueueRepo(db *DB) *QueueRepo { return &QueueRepo{db: db} }

// Load 按 position 升序 join tracks 返回队列里的曲目（R05 ②「排序后按新顺序播放」）。
// 队列为空返回空切片。
func (r *QueueRepo) Load() ([]Track, error) {
	rows, err := r.db.Query(`SELECT ` + trackColumns + ` FROM queue_items qi
		JOIN tracks t ON t.id = qi.track_id ORDER BY qi.position ASC`)
	if err != nil {
		return nil, fmt.Errorf("storage: 读取播放队列: %w", err)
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
		return nil, fmt.Errorf("storage: 遍历播放队列: %w", err)
	}
	return out, nil
}

// IDs 按 position 升序返回队列的曲目 id（上层做「是否已在队列」与序号定位用）。
func (r *QueueRepo) IDs() ([]int64, error) {
	rows, err := r.db.Query(`SELECT track_id FROM queue_items ORDER BY position ASC`)
	if err != nil {
		return nil, fmt.Errorf("storage: 读取队列 id: %w", err)
	}
	defer rows.Close()

	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("storage: 扫描队列 id: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: 遍历队列 id: %w", err)
	}
	return out, nil
}

// Save 整体写回队列（R05、R14）：单事务里 DELETE 全表，再按传入顺序插 position 0..n-1。
//
// 同一曲目允许出现多次（R05 ① 重复拖入同一文件即入队两项），position 是唯一键、
// track_id 不设唯一约束，与 schema 口径一致。id 非正先行拒绝；track_id 外键
// （→tracks.id）校验失败则事务整体回滚，原队列一条不动——不会写出半个队列。
// 传空切片（或 nil）即清空队列（R05 ③）。
func (r *QueueRepo) Save(ids []int64) error {
	for i, id := range ids {
		if id <= 0 {
			return fmt.Errorf("storage: 队列第 %d 项曲目 id 非法 (%d)", i, id)
		}
	}

	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("storage: 开启队列写入事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM queue_items`); err != nil {
		return fmt.Errorf("storage: 清空旧队列: %w", err)
	}
	if len(ids) > 0 {
		// 一条多值 INSERT 写完整个队列：上千项也只走一次往返（R01 ① 性能口径）。
		var b strings.Builder
		b.WriteString(`INSERT INTO queue_items (position, track_id) VALUES `)
		args := make([]any, 0, len(ids)*2)
		for i, id := range ids {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("(?, ?)")
			args = append(args, i, id)
		}
		if _, err := tx.Exec(b.String(), args...); err != nil {
			return fmt.Errorf("storage: 写入队列: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("storage: 提交队列写入: %w", err)
	}
	return nil
}

// Clear 清空队列（R05 ③「清空后停止播放并显示空态」里的持久化那一半）。
func (r *QueueRepo) Clear() error { return r.Save(nil) }
