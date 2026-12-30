package main

import (
	"bytes"
	"image"
	"image/png"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/storage"
)

func newCRApp(t *testing.T) (*state, *nsgotest.App, *nsgotest.Surface) {
	t.Helper()
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	return st, app, app.Surface("index:0")
}

func hasFav(t *testing.T, id int64) bool {
	t.Helper()
	ok, err := storage.NewFavRepo(db).IsFav(id)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// 收藏按钮持久化 + 我的收藏列表 + 音乐库收藏标记 + 各 tab 行操作列。
func TestFavPersistMarkerAndRowActions(t *testing.T) {
	st, app, win := newCRApp(t)
	cur, ok := st.ps.Current()
	if !ok {
		t.Fatal("应有当前曲目")
	}
	curID := strconv.FormatInt(cur.ID, 10)
	if st.fav.GetUntracked() {
		t.Fatal("初始当前曲目未收藏")
	}
	if findID(win, "rowFavMark-"+curID) != nil {
		t.Fatal("未收藏时不应显示行收藏标记")
	}

	win.Press("id:btnFav")
	app.Settle()
	if !st.fav.GetUntracked() || !hasFav(t, cur.ID) {
		t.Fatal("点 ♥ 后应写入 favs 并同步点亮状态")
	}

	win.Press("id:tabFav")
	app.Settle()
	if st.libView.GetUntracked() != "fav" {
		t.Fatalf("应切到我的收藏：%q", st.libView.GetUntracked())
	}
	if rows := st.queue.Get(); len(rows) != 1 || rows[0].ID != curID || !rows[0].Fav {
		t.Fatalf("我的收藏应显示刚收藏的曲目：%+v", rows)
	}
	if findID(win, "rowFavMark-"+curID) == nil {
		t.Fatal("我的收藏行应显示收藏标记")
	}

	win.Press("id:tabLibrary")
	app.Settle()
	if findID(win, "rowFavMark-"+curID) == nil {
		t.Fatal("音乐库对应曲目应显示收藏标记")
	}
	// 音乐库行操作列：点 ♥ 取消收藏
	win.Press("id:rowAct-" + curID)
	app.Settle()
	if hasFav(t, cur.ID) || st.fav.GetUntracked() {
		t.Fatal("音乐库行内 ♥ 应取消收藏并同步当前曲目状态")
	}
	if findID(win, "rowFavMark-"+curID) != nil {
		t.Fatal("取消收藏后音乐库收藏标记应消失")
	}

	// 在音乐库收藏另一首
	var other fakeTrack
	for _, r := range st.queue.Get() {
		if r.ID != curID {
			other = r
			break
		}
	}
	if other.ID == "" {
		t.Fatal("音乐库应有其他曲目")
	}
	otherTID := mustID(t, other.ID)
	win.Press("id:rowAct-" + other.ID)
	app.Settle()
	if !hasFav(t, otherTID) {
		t.Fatal("音乐库行内 ♥ 应收藏该曲")
	}

	// 我的收藏行操作列：删除（取消收藏）
	win.Press("id:tabFav")
	app.Settle()
	if findID(win, "rowAct-"+other.ID) == nil {
		t.Fatal("我的收藏行应有删除操作列")
	}
	win.Press("id:rowAct-" + other.ID)
	app.Settle()
	if hasFav(t, otherTID) {
		t.Fatal("我的收藏行删除应取消收藏")
	}
	if len(st.queue.Get()) != 0 {
		t.Fatalf("取消后我的收藏应为空：%+v", st.queue.Get())
	}

	// 播放队列行操作列：删除（出队）
	win.Press("id:tabQueue")
	app.Settle()
	n := st.ps.Len()
	var qid string
	for _, r := range st.queue.Get() {
		if !r.CurrentSong {
			qid = r.ID
			break
		}
	}
	if qid == "" {
		t.Fatal("队列应有非当前曲目")
	}
	win.Press("id:rowAct-" + qid)
	app.Settle()
	if st.ps.Len() != n-1 {
		t.Fatalf("队列行删除后应少一首：%d → %d", n, st.ps.Len())
	}
	for _, id := range st.ps.Queue() {
		if strconv.FormatInt(id, 10) == qid {
			t.Fatal("被删除曲目不应仍在队列")
		}
	}
}

// 底部工具条按 tab 切换按钮集合。
func TestListToolbarByTab(t *testing.T) {
	st, app, win := newCRApp(t)
	mustHave := func(ids ...string) {
		t.Helper()
		for _, id := range ids {
			if findID(win, id) == nil {
				t.Fatalf("当前 tab 应显示 %s", id)
			}
		}
	}
	mustNotHave := func(ids ...string) {
		t.Helper()
		for _, id := range ids {
			if findID(win, id) != nil {
				t.Fatalf("当前 tab 不应显示 %s", id)
			}
		}
	}

	// 队列：上移、下移 + 公共搜索/清空/歌词
	mustHave("btnTbUp", "btnTbDown", "quickBox", "btnClearQueue", "btnLyricPanel", "thAction")
	mustNotHave("btnTbAdd", "btnTbRescan", "btnTbRemove")

	// 音乐库：添加收藏目录、重新扫描 + 公共
	win.Press("id:tabLibrary")
	app.Settle()
	mustHave("btnTbAdd", "btnTbRescan", "quickBox", "btnClearQueue", "btnLyricPanel")
	mustNotHave("btnTbUp", "btnTbDown", "btnTbRemove")
	if hint := win.Find("id:btnTbAdd").Props.Hint; hint != "添加收藏目录" {
		t.Fatalf("添加文件夹钮提示应为「添加收藏目录」，得 %q", hint)
	}
	win.Press("id:btnTbRescan")
	app.Settle()
	if !strings.Contains(st.msg.GetUntracked(), "重新扫描") {
		t.Fatalf("重新扫描应给出提示：%q", st.msg.GetUntracked())
	}

	// 我的收藏：仅公共搜索/清空/歌词
	win.Press("id:tabFav")
	app.Settle()
	mustHave("quickBox", "btnClearQueue", "btnLyricPanel")
	mustNotHave("btnTbAdd", "btnTbRescan", "btnTbUp", "btnTbDown", "btnTbRemove")
}

// 播放窗封面：有封面字节时渲染 core.Image（Cover），无封面时仅渐变兜底。
func TestPlayWindowCoverImage(t *testing.T) {
	st, app, win := newCRApp(t)
	if findID(win, "coverImg") != nil {
		t.Fatal("无封面字节时不应挂载封面图")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	want := buf.Bytes()
	st.coverData = want
	st.cover.Set(want)
	app.Settle()
	img := findID(win, "coverImg")
	if img == nil {
		t.Fatal("有封面字节后播放窗应渲染 coverImg")
	}
	if !bytes.Equal(img.Image.Source.Data, want) {
		t.Fatal("coverImg 应使用当前封面字节")
	}
	if img.Image.ResizeMode != core.Cover {
		t.Fatalf("封面应使用 Cover 裁切：%v", img.Image.ResizeMode)
	}
	st.coverData = nil
	st.cover.Set(nil)
	app.Settle()
	if findID(win, "coverImg") != nil {
		t.Fatal("封面清空后应回退渐变底")
	}
}
