package player

import "testing"

// PeekNext 回归（R06 Gapless 预取）：按模式预测下一曲且不改变任何播放状态。
func TestPeekNextModes(t *testing.T) {
	s, ids, _ := newTestService(t, 3)
	_ = s.SetQueue(ids)
	_ = s.Play()

	// 顺序：下一曲为队列第 2 首，且不推进当前曲目/进度
	next, ok := s.PeekNext()
	if !ok || next.ID != ids[1] {
		t.Fatalf("顺序 PeekNext=%v ok=%v 应为 %d", next.ID, ok, ids[1])
	}
	if s.CurrentID() != ids[0] || s.Position() != 0 {
		t.Fatal("PeekNext 不应改变播放状态")
	}
	_ = s.Next()
	if s.CurrentID() != ids[1] {
		t.Fatal("Next 应与 PeekNext 一致")
	}

	// 顺序末尾：无下一曲（到点停止）
	_ = s.PlayAt(ids[2])
	if _, ok := s.PeekNext(); ok {
		t.Fatal("顺序末尾 PeekNext 应返回 false")
	}

	// 列表循环：末尾回到第 1 首
	_ = s.SetMode(Repeat)
	next, ok = s.PeekNext()
	if !ok || next.ID != ids[0] {
		t.Fatalf("循环末尾 PeekNext=%v ok=%v 应为 %d", next.ID, ok, ids[0])
	}

	// 单曲循环：下一曲仍是当前曲
	_ = s.SetMode(One)
	next, ok = s.PeekNext()
	if !ok || next.ID != ids[2] {
		t.Fatalf("单曲 PeekNext=%v 应为当前 %d", next.ID, ids[2])
	}

	// 随机：下一曲为随机序下一项；到随机序末尾返回 false（重排由 Next 处理）
	_ = s.SetMode(Shuffle)
	s.sIdx = 0
	next, ok = s.PeekNext()
	if !ok || next.ID != s.shuffle[1] {
		t.Fatalf("随机 PeekNext=%v ok=%v 应为 %d", next.ID, ok, s.shuffle[1])
	}
	s.sIdx = len(s.shuffle) - 1
	if _, ok := s.PeekNext(); ok {
		t.Fatal("随机序末尾 PeekNext 应返回 false（等待 Next 重排）")
	}
}
