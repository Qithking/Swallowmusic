package player

import (
	"fmt"
	"testing"
	"time"

	"swallowmusic/internal/storage"
)

func newTestService(t *testing.T, n int) (*Service, []int64, *storage.DB) {
	t.Helper()
	db, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tr := storage.NewTrackRepo(db)
	ts := make([]storage.Track, n)
	for i := 0; i < n; i++ {
		ts[i] = storage.Track{
			Path:       fmt.Sprintf("/lib/T%02d.flac", i+1),
			Title:      fmt.Sprintf("T%02d", i+1),
			DurationMS: int64((i + 1) * 1000),
			Format:     "flac",
		}
	}
	if _, _, err := tr.UpsertBatch(ts); err != nil {
		t.Fatal(err)
	}
	list, err := tr.Query(storage.QuerySpec{View: storage.ViewLibrary, Sort: storage.Sort{Column: "title"}})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, len(list))
	for i, x := range list {
		ids[i] = x.ID
	}
	return New(db), ids, db
}

func TestOrderNextStopsAtEnd(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	if err := s.SetQueue(ids); err != nil {
		t.Fatal(err)
	}
	_ = s.Play()
	if s.CurrentID() != ids[0] {
		t.Fatalf("起播应为第 1 首")
	}
	_ = s.Next()
	_ = s.Next()
	if s.CurrentID() != ids[2] {
		t.Fatal("应到最后一首")
	}
	_ = s.Next()
	if s.Playing() {
		t.Fatal("顺序模式末尾应停止")
	}
	if s.CurrentID() != ids[2] {
		t.Fatal("停止后仍指最后一首")
	}
}

func TestRepeatWrapsToStart(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetMode(Repeat)
	_ = s.SetQueue(ids)
	_ = s.Play()
	s.cur = 2
	_ = s.Next()
	if s.CurrentID() != ids[0] {
		t.Fatal("列表循环末尾应回第一首")
	}
}

func TestOneKeepsCurrent(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetMode(One)
	_ = s.SetQueue(ids)
	_ = s.Play()
	_ = s.Next()
	if s.CurrentID() != ids[0] {
		t.Fatal("单曲循环下一曲仍是当前")
	}
}

func TestShuffleIsPermutation(t *testing.T) {
	s, ids, _ := newTestService(t, 6)
	_ = s.SetQueue(ids)
	_ = s.SetMode(Shuffle)
	if len(s.shuffle) != 6 {
		t.Fatal("随机序长度应等于队列")
	}
	set := make(map[int64]bool)
	for _, id := range s.shuffle {
		set[id] = true
	}
	if len(set) != 6 {
		t.Fatal("随机序应为不重复排列")
	}
	_ = s.Play()
	if !set[s.CurrentID()] {
		t.Fatal("当前曲目应落在随机序内")
	}
	_ = s.Next()
	if !set[s.CurrentID()] {
		t.Fatal("切歌后仍在随机序内")
	}
}

func TestRemoveCurrentPlaysNext(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetQueue(ids)
	_ = s.Play()
	_ = s.Remove(0)
	if s.Len() != 2 {
		t.Fatal("删后应剩 2 首")
	}
	if s.CurrentID() != ids[1] {
		t.Fatal("删当前项应自动播原第二首（R05 ④）")
	}
}

func TestClearEmptyState(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetQueue(ids)
	_ = s.Play()
	_ = s.Clear()
	if s.Len() != 0 || s.Playing() || s.CurrentID() != 0 {
		t.Fatal("清空后应回到空态")
	}
	if _, ok := s.Current(); ok {
		t.Fatal("空队列无当前曲目")
	}
	if err := s.Next(); err != ErrEmpty {
		t.Fatal("空队列 Next 应返回 ErrEmpty 不崩溃")
	}
}

func TestSeekClampsToDuration(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetQueue(ids)
	_ = s.Seek(999 * time.Second)
	if s.Position() != s.CurrentDuration() {
		t.Fatalf("seek 应钳到时长：%v vs %v", s.Position(), s.CurrentDuration())
	}
}

func TestTickAutoNext(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetQueue(ids)
	_ = s.Play()
	_ = s.Tick(1500 * time.Millisecond)
	if s.CurrentID() != ids[1] {
		t.Fatal("位置越过时长应自动下一曲")
	}
}

func TestBootRestores(t *testing.T) {
	s, ids, db := newTestService(t, 3)
	_ = s.SetQueue(ids)
	_ = s.Play()
	_ = s.Next()
	_ = s.SetMode(Repeat)
	_ = s.SetVolume(42)
	want := s.CurrentID()

	s2 := New(db)
	if err := s2.Boot(); err != nil {
		t.Fatal(err)
	}
	if s2.Len() != 3 {
		t.Fatalf("恢复队列长度 = %d, want 3", s2.Len())
	}
	if s2.Mode() != Repeat || s2.Volume() != 42 {
		t.Fatal("恢复模式/音量")
	}
	if s2.CurrentID() != want {
		t.Fatal("恢复当前曲目")
	}
}

func TestMoveReorders(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetQueue(ids)
	_ = s.Move(0, 2)
	q := s.Queue()
	if q[2] != ids[0] {
		t.Fatal("移动后原第 1 首应到队尾（R05 ②）")
	}
}

func TestPlayAt(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetQueue(ids)
	if err := s.PlayAt(ids[2]); err != nil {
		t.Fatal(err)
	}
	if s.CurrentID() != ids[2] || !s.Playing() {
		t.Fatal("PlayAt 应定位到该曲并播放")
	}
	if err := s.PlayAt(999999); err != ErrEmpty {
		t.Fatal("不在队列的 id 应返回 ErrEmpty")
	}
}

func TestPlayOrEnqueue(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetQueue(ids[:1]) // 队列只有第 1 首
	if err := s.PlayOrEnqueue(ids[2]); err != nil {
		t.Fatal(err)
	}
	if s.CurrentID() != ids[2] {
		t.Fatalf("应播放第 3 首，当前=%d", s.CurrentID())
	}
	if s.Len() != 2 {
		t.Errorf("库曲目应已入队，队列长度=%d want 2", s.Len())
	}
	if !s.Playing() {
		t.Error("应自动播放")
	}
}
