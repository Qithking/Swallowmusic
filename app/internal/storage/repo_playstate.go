// PlayStateRepo（08 §4.1 PlayStateRepo.Load / Save）——R03、R04、R14、R19。
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// PlayStateRepo 读写 play_state 表（单行，id 恒为 1）。
type PlayStateRepo struct{ db *DB }

// NewPlayStateRepo 绑定一个已建表的库。
func NewPlayStateRepo(db *DB) *PlayStateRepo { return &PlayStateRepo{db: db} }

// Load 读出上次播放状态用于启动续播（R19 ①）。
// 表里还没有行（首次运行）返回 (nil, nil)——不是错误。
func (r *PlayStateRepo) Load() (*PlayState, error) {
	var (
		st    PlayState
		track sql.NullInt64
		pos   sql.NullInt64
		mode  sql.NullString
		vol   sql.NullInt64
		muted sql.NullInt64
		shuf  sql.NullString
		idx   sql.NullInt64
		upd   sql.NullInt64
	)
	err := r.db.QueryRow(`SELECT id, track_id, position_ms, mode, volume, muted,
			shuffle_order, shuffle_index, updated_at
		FROM play_state WHERE id = 1`).
		Scan(new(int64), &track, &pos, &mode, &vol, &muted, &shuf, &idx, &upd)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("storage: 读取播放状态: %w", err)
	}

	st.TrackID = track.Int64 // NULL（无当前曲目）→ 0
	st.PositionMS = pos.Int64
	st.Mode = mode.String
	st.Volume = int(vol.Int64)
	st.Muted = muted.Int64 != 0
	st.ShuffleIndex = idx.Int64
	st.UpdatedAt = upd.Int64
	if s := shuf.String; s != "" {
		if err := json.Unmarshal([]byte(s), &st.ShuffleOrder); err != nil {
			// 随机序坏了不影响其余字段可用：清成空序，让上层重新生成（R14 ③ 不崩溃）。
			st.ShuffleOrder = nil
		}
	}
	return &st, nil
}

// Save 保存播放状态（UPSERT id=1）：曲目、位置、模式、音量、静音、随机序（R03/R04/R19）。
// TrackID<=0 落 NULL；ShuffleOrder 为 nil/空落 NULL；UpdatedAt 为 0 时盖当前时间。
// 音量、模式原样写入（取值范围由 PlayerService 负责，R04/R07）。
func (r *PlayStateRepo) Save(st *PlayState) error {
	if st == nil {
		return errors.New("storage: 保存播放状态: 传入 nil")
	}
	var (
		trackID any = nil
		shuffle any = nil
	)
	if st.TrackID > 0 {
		trackID = st.TrackID
	}
	if len(st.ShuffleOrder) > 0 {
		blob, err := json.Marshal(st.ShuffleOrder)
		if err != nil {
			return fmt.Errorf("storage: 编码随机序: %w", err)
		}
		shuffle = string(blob)
	}
	updated := st.UpdatedAt
	if updated == 0 {
		updated = nowMS()
	}

	_, err := r.db.Exec(`INSERT INTO play_state
			(id, track_id, position_ms, mode, volume, muted, shuffle_order, shuffle_index, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			track_id      = excluded.track_id,
			position_ms   = excluded.position_ms,
			mode          = excluded.mode,
			volume        = excluded.volume,
			muted         = excluded.muted,
			shuffle_order = excluded.shuffle_order,
			shuffle_index = excluded.shuffle_index,
			updated_at    = excluded.updated_at`,
		trackID, st.PositionMS, st.Mode, st.Volume, boolArg(st.Muted),
		shuffle, st.ShuffleIndex, updated)
	if err != nil {
		return fmt.Errorf("storage: 保存播放状态: %w", err)
	}
	return nil
}

// Clear 抹掉播放状态行（R05 ③ 清空队列后回到无当前曲目；R14 ⑤ 重建数据库）。
func (r *PlayStateRepo) Clear() error {
	if _, err := r.db.Exec(`DELETE FROM play_state WHERE id = 1`); err != nil {
		return fmt.Errorf("storage: 清除播放状态: %w", err)
	}
	return nil
}
