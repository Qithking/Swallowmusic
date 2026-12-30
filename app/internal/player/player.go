// Package player 播放内核：队列、四种模式与播放状态机，状态落 storage。
// 对应 R03、R04、R05、R14、R19（08 §二「播放控制与队列」/ §4.2 PlayerService）。
package player

import (
	"errors"
	"math/rand"
	"time"

	"swallowmusic/internal/storage"
)

// ErrEmpty 队列为空时的操作哨兵（R03 ④ 空态不崩溃）。
var ErrEmpty = errors.New("player: 队列为空")

// Mode 播放模式别名，取值对齐 storage 常量。
type Mode = string

const (
	Order   = storage.ModeOrder
	Repeat  = storage.ModeRepeat
	One     = storage.ModeOne
	Shuffle = storage.ModeShuffle
)

// Service 播放内核。非并发安全，由 UI 单线程驱动；position 由外部时钟 Tick 推进。
type Service struct {
	queue  *storage.QueueRepo
	state  *storage.PlayStateRepo
	tracks *storage.TrackRepo

	ids      []int64       // 队列曲目 id（播放顺序）
	cur      int           // 当前索引，-1 = 无
	curID    int64         // 当前曲目 id（缓存，避免每帧查库）
	curDur   time.Duration // 当前曲目时长
	playing  bool
	position time.Duration
	mode     Mode
	volume   int
	muted    bool
	shuffle  []int64 // 随机序（id 列表）
	sIdx     int     // 随机序游标
}

// New 建播放内核：默认顺序模式、满音量、空队列。
func New(db *storage.DB) *Service {
	return &Service{
		queue:  storage.NewQueueRepo(db),
		state:  storage.NewPlayStateRepo(db),
		tracks: storage.NewTrackRepo(db),
		cur:    -1,
		mode:   Order,
		volume: 100,
	}
}

// Boot 从库恢复队列与播放状态（R14 ①、R19）。
func (s *Service) Boot() error {
	ids, err := s.queue.IDs()
	if err != nil {
		return err
	}
	s.ids = ids
	st, err := s.state.Load()
	if err != nil {
		return err
	}
	if st != nil {
		s.mode = normMode(st.Mode)
		s.volume = clampVol(st.Volume)
		s.muted = st.Muted
		s.position = time.Duration(st.PositionMS) * time.Millisecond
		s.shuffle = st.ShuffleOrder
		s.sIdx = int(st.ShuffleIndex)
		s.cur = s.indexOf(st.TrackID)
	}
	if s.cur < 0 && len(s.ids) > 0 {
		s.cur = 0
	}
	s.rebuildShuffle()
	s.refreshCurrent()
	return nil
}

// Queue 返回当前队列 id 顺序（副本）。
func (s *Service) Queue() []int64 { return append([]int64(nil), s.ids...) }

// Len 队列长度。
func (s *Service) Len() int { return len(s.ids) }

// SetQueue 用新曲目列表替换队列并从头定位（R05 ①）。
func (s *Service) SetQueue(ids []int64) error {
	s.ids = append([]int64(nil), ids...)
	s.cur = 0
	if len(s.ids) == 0 {
		s.cur = -1
	}
	s.position = 0
	s.rebuildShuffle()
	return s.persist()
}

// Enqueue 追加曲目到队尾（R05 ①）。
func (s *Service) Enqueue(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	s.ids = append(s.ids, ids...)
	if s.cur < 0 {
		s.cur = 0
	}
	s.rebuildShuffle()
	return s.persist()
}

// Remove 删除第 pos 项；删当前项则自动播下一首（R05 ④）。
func (s *Service) Remove(pos int) error {
	if pos < 0 || pos >= len(s.ids) {
		return errors.New("player: 位置越界")
	}
	s.ids = append(s.ids[:pos], s.ids[pos+1:]...)
	switch {
	case len(s.ids) == 0:
		s.cur, s.playing, s.position = -1, false, 0
	case pos < s.cur:
		s.cur--
	case pos == s.cur:
		if s.cur >= len(s.ids) {
			s.cur = 0
		}
		s.position = 0
	}
	s.rebuildShuffle()
	return s.persist()
}

// Move 把第 from 项移到 to（R05 ② 排序后按新顺序播放）。
func (s *Service) Move(from, to int) error {
	n := len(s.ids)
	if from < 0 || from >= n || to < 0 || to >= n || from == to {
		return errors.New("player: 移动位置非法")
	}
	moved := s.ids[from]
	s.ids = append(s.ids[:from], s.ids[from+1:]...)
	s.ids = append(s.ids[:to], append([]int64{moved}, s.ids[to:]...)...)
	if cur := s.curID; cur != 0 {
		s.cur = s.indexOf(cur)
	}
	s.rebuildShuffle()
	return s.persist()
}

// Clear 清空队列并停止（R05 ③）。
func (s *Service) Clear() error {
	s.ids, s.cur, s.playing, s.position = nil, -1, false, 0
	s.shuffle, s.sIdx = nil, 0
	return s.persist()
}

// Play 开始/继续播放（R03）。
func (s *Service) Play() error {
	if len(s.ids) == 0 {
		return ErrEmpty
	}
	if s.cur < 0 {
		s.cur = 0
	}
	s.playing = true
	return s.persistCur()
}

// Pause 暂停（R03）。
func (s *Service) Pause() error {
	s.playing = false
	return s.persistState()
}

// Stop 停止并归零位置（R03）。
func (s *Service) Stop() error {
	s.playing, s.position = false, 0
	return s.persistState()
}

// Next 下一曲，按模式处理边界（R04 ①）。
func (s *Service) Next() error {
	if len(s.ids) == 0 {
		return ErrEmpty
	}
	switch s.mode {
	case One:
		s.position = 0
	case Shuffle:
		s.sIdx++
		if s.sIdx >= len(s.shuffle) {
			s.rebuildShuffle()
			s.sIdx = 0
		}
		s.cur = s.indexOf(s.shuffle[s.sIdx])
		s.position = 0
	default:
		s.cur++
		if s.cur >= len(s.ids) {
			if s.mode == Repeat {
				s.cur = 0
			} else {
				s.cur, s.playing, s.position = len(s.ids)-1, false, 0
				return s.persistCur()
			}
		}
		s.position = 0
	}
	return s.persistCur()
}

// PeekNext 预看下一曲（不改变播放状态，R06 Gapless 预取）。
// 顺序/循环/单曲可预测；随机到末尾需重排时返回 false（交由 Next 到点处理）。
func (s *Service) PeekNext() (storage.Track, bool) {
	if len(s.ids) == 0 || s.cur < 0 || s.cur >= len(s.ids) {
		return storage.Track{}, false
	}
	var id int64
	switch s.mode {
	case One:
		id = s.ids[s.cur]
	case Shuffle:
		if s.sIdx+1 >= len(s.shuffle) {
			return storage.Track{}, false
		}
		id = s.shuffle[s.sIdx+1]
	default:
		ni := s.cur + 1
		if ni >= len(s.ids) {
			if s.mode != Repeat {
				return storage.Track{}, false
			}
			ni = 0
		}
		id = s.ids[ni]
	}
	t, err := s.tracks.Get(id)
	if err != nil {
		return storage.Track{}, false
	}
	return t, true
}

// Prev 上一曲（R04 ①）。
func (s *Service) Prev() error {
	if len(s.ids) == 0 {
		return ErrEmpty
	}
	switch s.mode {
	case One:
		s.position = 0
	case Shuffle:
		if s.sIdx > 0 {
			s.sIdx--
		}
		s.cur = s.indexOf(s.shuffle[s.sIdx])
		s.position = 0
	default:
		if s.cur > 0 {
			s.cur--
		}
		s.position = 0
	}
	return s.persistCur()
}

// Seek 跳转到指定位置，按当前时长钳制（R03 ②）。
func (s *Service) Seek(d time.Duration) error {
	if s.cur < 0 {
		return ErrEmpty
	}
	if d < 0 {
		d = 0
	}
	if s.curDur > 0 && d > s.curDur {
		d = s.curDur
	}
	s.position = d
	return s.persistState()
}

// Tick 推进播放位置；到末尾按模式自动切歌（R04 边界、R03 刷新）。
func (s *Service) Tick(d time.Duration) error {
	if !s.playing || s.cur < 0 {
		return nil
	}
	s.position += d
	if s.curDur > 0 && s.position >= s.curDur {
		return s.Next()
	}
	return s.persistState()
}

// SetVolume 设音量 0–100（R03 ③）：写状态行，不碰队列表。
func (s *Service) SetVolume(v int) error {
	s.volume = clampVol(v)
	return s.persistState()
}

// SetVolumeTransient 拖动中仅更新内存音量、不落库（R03 ③ 防卡顿）。
// 必须配合松手/点击时的 SetVolume 或 FlushState 提交，否则进程退出后丢失。
func (s *Service) SetVolumeTransient(v int) { s.volume = clampVol(v) }

// FlushState 把当前内存状态写回 play_state 单行（拖动取消等兜底提交）。
func (s *Service) FlushState() error { return s.persistState() }

// ToggleMute 静音切换（R03）。
func (s *Service) ToggleMute() error {
	s.muted = !s.muted
	return s.persistState()
}

// SetMode 设播放模式并重建随机序（R04 ③ 持久化）。
func (s *Service) SetMode(m Mode) error {
	s.mode = normMode(m)
	s.rebuildShuffle()
	return s.persistState()
}

// Playing 返回是否播放中。
func (s *Service) Playing() bool { return s.playing }

// Position 返回当前播放位置。
func (s *Service) Position() time.Duration { return s.position }

// Mode 返回当前模式。
func (s *Service) Mode() Mode { return s.mode }

// Volume 返回音量。
func (s *Service) Volume() int { return s.volume }

// Muted 返回静音态。
func (s *Service) Muted() bool { return s.muted }

// CurrentID 返回当前曲目 id（0 = 无）。
func (s *Service) CurrentID() int64 { return s.curID }

// CurrentDuration 返回当前曲目时长。
func (s *Service) CurrentDuration() time.Duration { return s.curDur }

// Current 返回当前曲目（R02 播放区数据源）。
func (s *Service) Current() (storage.Track, bool) {
	if s.cur < 0 || s.cur >= len(s.ids) {
		return storage.Track{}, false
	}
	t, err := s.tracks.Get(s.ids[s.cur])
	if err != nil {
		return storage.Track{}, false
	}
	return t, true
}

// persist 全量落库：写队列 + 播放状态，并刷新当前曲目缓存。
// 仅在队列内容变化（SetQueue/Enqueue/Remove/Move/Clear/入队播放）时调用——
// 队列表整表重写（DELETE + N×INSERT），高频路径必须走 persistState/persistCur，
// 否则音量拖动、250ms tick 每事件全表重写导致 UI 卡顿。
func (s *Service) persist() error {
	s.refreshCurrent()
	if err := s.queue.Save(s.ids); err != nil {
		return err
	}
	return s.persistState()
}

// persistState 只写 play_state 单行（音量/静音/模式/进度等，队列未变）。
func (s *Service) persistState() error {
	ps := &storage.PlayState{
		Mode:         s.mode,
		Volume:       s.volume,
		Muted:        s.muted,
		ShuffleOrder: s.shuffle,
		ShuffleIndex: int64(s.sIdx),
	}
	if s.cur >= 0 && s.cur < len(s.ids) {
		ps.TrackID = s.ids[s.cur]
		ps.PositionMS = s.position.Milliseconds()
	}
	return s.state.Save(ps)
}

// persistCur 当前曲目索引变化（Next/Prev/PlayAt）：队列未变，只刷缓存 + 写状态行。
func (s *Service) persistCur() error {
	s.refreshCurrent()
	return s.persistState()
}

// refreshCurrent 依据 cur 刷新 curID 与时长缓存。
func (s *Service) refreshCurrent() {
	if s.cur >= 0 && s.cur < len(s.ids) {
		if t, err := s.tracks.Get(s.ids[s.cur]); err == nil {
			s.curID, s.curDur = t.ID, time.Duration(t.DurationMS)*time.Millisecond
			return
		}
	}
	s.curID, s.curDur = 0, 0
}

// rebuildShuffle 顺序模式清空随机序；随机模式生成新排列并定位当前（R04 ②）。
func (s *Service) rebuildShuffle() {
	if s.mode != Shuffle || len(s.ids) == 0 {
		s.shuffle, s.sIdx = nil, 0
		return
	}
	sh := append([]int64(nil), s.ids...)
	rand.Shuffle(len(sh), func(i, j int) { sh[i], sh[j] = sh[j], sh[i] })
	s.shuffle = sh
	if id := s.ids[min(max(s.cur, 0), len(s.ids)-1)]; s.cur >= 0 {
		s.sIdx = indexOfID(sh, id)
	} else {
		s.sIdx = 0
	}
}

// indexOf 返回 id 在队列中的位置，-1 表示不在。
func (s *Service) indexOf(id int64) int { return indexOfID(s.ids, id) }

func indexOfID(ids []int64, id int64) int {
	for i, v := range ids {
		if v == id {
			return i
		}
	}
	return -1
}

func normMode(m string) Mode {
	switch m {
	case Repeat, One, Shuffle:
		return m
	default:
		return Order
	}
}

func clampVol(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// PlayAt 播放队列中指定曲目（R05 双击库/队列项）。
func (s *Service) PlayAt(id int64) error {
	i := s.indexOf(id)
	if i < 0 {
		return ErrEmpty
	}
	s.cur = i
	s.position = 0
	s.playing = true
	return s.persistCur()
}

// PlayOrEnqueue 播放指定曲目：不在队列则先入队（R05 双击库/收藏曲目入队播放）。
func (s *Service) PlayOrEnqueue(id int64) error {
	enq := s.indexOf(id) < 0
	if enq {
		s.ids = append(s.ids, id)
	}
	if err := s.PlayAt(id); err != nil {
		return err
	}
	if enq {
		// PlayAt 只写状态行；本次新入队的曲目须补写队列表。
		return s.queue.Save(s.ids)
	}
	return nil
}
