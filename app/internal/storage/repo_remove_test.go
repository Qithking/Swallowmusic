package storage

import (
	"testing"
)

// TrackRepo.Remove 回归（R05 工具条「移除」）：删 tracks 行，queue_items/favs 经 FK CASCADE 同删。
func TestTrackRemoveCascades(t *testing.T) {
	db := newTestDB(t)
	_, ids := seedDB(t, db, "/Music/Remove",
		Track{Path: "/Music/Remove/a.mp3", Title: "A", Format: "mp3"},
		Track{Path: "/Music/Remove/b.mp3", Title: "B", Format: "mp3"},
	)
	a, b := ids["/Music/Remove/a.mp3"], ids["/Music/Remove/b.mp3"]
	tr := NewTrackRepo(db)
	if err := NewQueueRepo(db).Save([]int64{a, b}); err != nil {
		t.Fatal(err)
	}
	if err := NewFavRepo(db).Add(a); err != nil {
		t.Fatal(err)
	}

	if err := tr.Remove(a); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := tr.Get(a); err == nil {
		t.Fatal("tracks 行应已删除")
	}
	q, err := NewQueueRepo(db).IDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(q) != 1 || q[0] != b {
		t.Fatalf("队列应级联剩 [b]，得 %v", q)
	}
	if fav, _ := NewFavRepo(db).IsFav(a); fav {
		t.Fatal("收藏应级联删除")
	}

	// 不存在的 id 报错而非静默
	if err := tr.Remove(999999); err == nil {
		t.Fatal("删除不存在曲目应报错")
	}
}

// ui_state 排序持久化（R01 ②/R02）：Set/GetInto Sort 结构体可往返。
func TestUiStateSortRoundTrip(t *testing.T) {
	db := newTestDB(t)
	r := NewUiStateRepo(db)
	want := Sort{Column: "duration_ms", Desc: true}
	if err := r.Set("listSort", want); err != nil {
		t.Fatal(err)
	}
	var got Sort
	if err := r.GetInto("listSort", &got); err != nil {
		t.Fatalf("GetInto: %v", err)
	}
	if got != want {
		t.Fatalf("往返失真：%+v ≠ %+v", got, want)
	}
}

// position 排序键（队列默认序）可用且不报错。
func TestQueryQueuePositionSort(t *testing.T) {
	db := newTestDB(t)
	// 曲目 path 按原样落库（不做 Clean），种子与取 id 必须用同一串字面量——
	// 这里曾混用 filepath.Join（Windows 变 \）与斜杠键，CI 上查不到 id 报 “曲目 id 非法 (0)”。
	_, ids := seedDB(t, db, "/Music/Pos",
		Track{Path: "/Music/Pos/z.mp3", Title: "Z", Format: "mp3", DurationMS: 300000},
		Track{Path: "/Music/Pos/a.mp3", Title: "A", Format: "mp3", DurationMS: 100000},
	)
	if err := NewQueueRepo(db).Save([]int64{ids["/Music/Pos/z.mp3"], ids["/Music/Pos/a.mp3"]}); err != nil {
		t.Fatal(err)
	}
	tr := NewTrackRepo(db)
	list, err := tr.Query(QuerySpec{View: ViewQueue, Sort: Sort{Column: "position"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Title != "Z" || list[1].Title != "A" {
		t.Fatalf("position 升序应保入队序，得 %v", titlesOf(list))
	}
	desc, err := tr.Query(QuerySpec{View: ViewQueue, Sort: Sort{Column: "position", Desc: true}})
	if err != nil {
		t.Fatal(err)
	}
	if desc[0].Title != "A" {
		t.Fatalf("position 降序应反入队序，得 %v", titlesOf(desc))
	}
	// 列排序：duration_ms 升序
	dur, err := tr.Query(QuerySpec{View: ViewQueue, Sort: Sort{Column: "duration_ms"}})
	if err != nil {
		t.Fatal(err)
	}
	if dur[0].Title != "A" || dur[1].Title != "Z" {
		t.Fatalf("duration_ms 升序错：%v", titlesOf(dur))
	}
}

func titlesOf(ts []Track) []string {
	out := make([]string, 0, len(ts))
	for _, x := range ts {
		out = append(out, x.Title)
	}
	return out
}
