package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/storage"
)

// 时长全链路回归测试（R01②/R05）：旧库时长 0 行 → rescanAll → DB/视图模型/播放总时长均须刷新。
func TestDurationRescanChain(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	if st.ls == nil || db == nil {
		t.Fatal("ls/db 未初始化")
	}
	sample := "/tmp/swallow-test/雪线.mp3"
	if _, err := os.Stat(sample); err != nil {
		t.Skip("无测试样本")
	}
	f, err := st.ls.AddFolder("/tmp/swallow-test")
	if err != nil {
		t.Fatalf("AddFolder: %v", err)
	}
	// 模拟旧代码扫描：真实路径入库但时长 0
	tr := storage.NewTrackRepo(db)
	fp := filepath.Clean(sample)
	if _, _, err := tr.UpsertBatch([]storage.Track{{
		FolderID: f.ID, Path: fp, Title: "雪线", Artist: "测试", Format: "mp3",
		DurationMS: 0, IndexedAt: time.Now().UnixMilli(),
	}}); err != nil {
		t.Fatalf("预置旧行: %v", err)
	}
	// 真机动作：齿轮菜单「重新扫描」
	st.rescanAll()
	app.Settle()

	// 断言 1：DB 行时长已刷新
	list, err := tr.Query(storage.QuerySpec{View: storage.ViewLibrary})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	var got *storage.Track
	for i := range list {
		if list[i].Path == fp {
			got = &list[i]
		}
	}
	if got == nil {
		t.Fatal("ViewLibrary 直查找不到雪线.mp3")
	}
	t.Logf("DB 行 duration=%dms，ViewLibrary 共 %d 条", got.DurationMS, len(list))
	if got.DurationMS <= 0 {
		t.Fatalf("重扫后 DB 时长仍为 %d（应已修复）", got.DurationMS)
	}
	// 断言 2：库视图视图模型
	st.libView.Set("library")
	st.refreshQueue()
	qs := st.queue.Get()
	names := make([]string, 0, len(qs))
	for _, ft := range qs {
		names = append(names, ft.File+"="+strconv.Itoa(ft.Dur)+"s")
	}
	t.Logf("libView=%q queue=%d: %v", st.libView.Get(), len(qs), names)
	found := false
	for _, ft := range qs {
		if ft.File == "雪线.mp3" {
			found = true
			if ft.Dur <= 0 {
				t.Fatalf("库视图 fakeTrack 时长仍 0（错）")
			}
			// 断言 3：播放后 timeTotal 来源 st.total >0
			id, _ := strconv.ParseInt(ft.ID, 10, 64)
			_ = st.ps.PlayOrEnqueue(id)
			st.syncFromPlayer()
			t.Logf("播放雪线后 st.total=%v", st.total.Get())
			if st.total.Get() < time.Second {
				t.Fatalf("播放后总时长未刷新: %v", st.total.Get())
			}
		}
	}
	if !found {
		t.Fatalf("库视图队列 %d 条中无雪线.mp3（错）", len(qs))
	}
}
