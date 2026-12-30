package player

import (
	"testing"
	"time"
)

// 高频路径（音量拖动/tick）不得重写队列表：真机反馈「声音拖动卡顿」根因是
// 每个 pan 事件 persist() 全表 DELETE + N×INSERT。rowid 不变即证明无整表重写。
func TestVolumeDragDoesNotRewriteQueue(t *testing.T) {
	s, ids, db := newTestService(t, 3)
	q := append(append([]int64{}, ids...), ids[0]) // 含重复项，贴近真实队列
	if err := s.SetQueue(q); err != nil {
		t.Fatal(err)
	}
	rowids := func() string {
		var got string
		if err := db.QueryRow(`SELECT group_concat(rowid, ',') FROM (SELECT rowid FROM queue_items ORDER BY position)`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	before := rowids()

	// 模拟一次拖动：120 个 pan 事件（瞬态）+ 松手提交 + 若干 tick
	for i := 0; i < 120; i++ {
		s.SetVolumeTransient(i % 101)
	}
	if err := s.SetVolume(42); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if err := s.Tick(250 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}

	if after := rowids(); after != before {
		t.Fatalf("拖动/高频路径重写了队列表：rowid %q → %q", before, after)
	}
	if got := s.Queue(); len(got) != len(q) {
		t.Fatalf("队列长度变化: %d → %d", len(q), len(got))
	}
}

// 瞬态音量只改内存，提交才落库（R03 ③ 持久化语义不变）。
func TestSetVolumeTransientVsCommit(t *testing.T) {
	s, ids, db := newTestService(t, 2)
	if err := s.SetQueue(ids); err != nil {
		t.Fatal(err)
	}
	s.SetVolumeTransient(37)
	if s.Volume() != 37 {
		t.Fatalf("瞬态未生效: %d", s.Volume())
	}

	s2 := New(db)
	if err := s2.Boot(); err != nil {
		t.Fatal(err)
	}
	if s2.Volume() == 37 {
		t.Fatal("瞬态音量不应已落库")
	}

	if err := s.SetVolume(37); err != nil {
		t.Fatal(err)
	}
	s3 := New(db)
	if err := s3.Boot(); err != nil {
		t.Fatal(err)
	}
	if s3.Volume() != 37 {
		t.Fatalf("提交后应持久化: %d", s3.Volume())
	}
}

// PlayOrEnqueue 新入队曲目必须写回队列表（PlayAt 分流为仅状态行后的回归）。
func TestPlayOrEnqueuePersistsNewTrack(t *testing.T) {
	s, ids, db := newTestService(t, 3)
	if err := s.SetQueue(ids[:1]); err != nil {
		t.Fatal(err)
	}
	if err := s.PlayOrEnqueue(ids[2]); err != nil {
		t.Fatal(err)
	}
	s2 := New(db)
	if err := s2.Boot(); err != nil {
		t.Fatal(err)
	}
	q := s2.Queue()
	if len(q) != 2 || q[1] != ids[2] {
		t.Fatalf("入队未持久化: %v", q)
	}
	if s2.CurrentID() != ids[2] {
		t.Fatalf("当前曲目不对: %d", s2.CurrentID())
	}
}
