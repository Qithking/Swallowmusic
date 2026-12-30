package main

import "testing"

// 回归（2026-12-30）：播放行样式只能出现在当前播放曲目上。
// core.Each 按曲目 id 复用行节点，行内必须响应式读取 item()/index()，
// 切歌后旧行要恢复普通样式、新当前行要变为播放样式。
func TestQueueRowPlayingStyleFollowsCurrentTrack(t *testing.T) {
	st, app, win := newCRApp(t)
	app.Settle()
	win.Press("id:tabLibrary")
	app.Settle()

	accent := colAccentSoft12()
	accentSel := colAccentSoft()
	isPlayingStyle := func(id string) bool {
		n := win.Find("id:row-" + id)
		return n != nil && (n.Style.Background == accent || n.Style.Background == accentSel)
	}

	q := st.queue.Get()
	first, second := q[0], q[1]
	if !isPlayingStyle(first.ID) {
		t.Fatalf("初始播放行 %s 应有播放样式", first.ID)
	}
	// 双击第二首切歌。
	win.DoublePress("id:row-" + second.ID)
	app.Settle()
	app.Settle()

	if !isPlayingStyle(second.ID) {
		t.Fatalf("切歌后当前行 %s 应变为播放样式", second.ID)
	}
	if isPlayingStyle(first.ID) {
		t.Fatalf("旧播放行 %s 不应保留播放样式", first.ID)
	}
	count := 0
	for _, r := range st.queue.Get() {
		if isPlayingStyle(r.ID) {
			count++
		}
		if r.ID != second.ID && isPlayingStyle(r.ID) {
			t.Fatalf("非当前行 %s 不应有播放样式", r.ID)
		}
	}
	if count != 1 {
		t.Fatalf("播放样式行数 = %d, want 1", count)
	}
}

// 回归（2026-12-30）：列表行主标题为「歌曲名 - 艺人名」。
func TestRowTitleSongThenArtist(t *testing.T) {
	if got := rowTitle(fakeTrack{Title: "夜航", Artist: "陈屿"}); got != "夜航 - 陈屿" {
		t.Fatalf("rowTitle = %q, want 夜航 - 陈屿", got)
	}
	if got := rowTitle(fakeTrack{Title: "夜航"}); got != "夜航" {
		t.Fatalf("无艺人时应只显示歌曲名：%q", got)
	}
}
