package main

import (
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/storage"
)

// R01②/R05 回归：列头点击排序（同列翻转、跨列重置、ui_state 持久）、
// 行单击选中（sel 描边 + 工具条解禁）、清空队列二次确认。
func TestListSortSelectConfirm(t *testing.T) {
	st := newTestDataState(t)
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	if st.ps == nil || db == nil {
		t.Fatal("ps/db 未初始化")
	}

	// 队列默认按入队位置
	if len(st.queue.Get()) < 3 {
		t.Fatalf("演示队列不足：%d", len(st.queue.Get()))
	}

	// ── 排序：点「时长」列 → duration_ms 升序，行序按时长 ──
	win.Press("id:thDur")
	app.Settle()
	if s := st.sort.GetUntracked(); s.Column != "duration_ms" || s.Desc {
		t.Fatalf("点时长列后排序=%+v 应为 duration_ms 升序", s)
	}
	durs := []int{}
	for _, f := range st.queue.Get() {
		durs = append(durs, f.Dur)
	}
	for i := 1; i < len(durs); i++ {
		if durs[i-1] > durs[i] {
			t.Fatalf("时长升序失效：%v", durs)
		}
	}
	// 表头文本带箭头（Text 在按钮的子文本节点）
	txt := dumpText(win.Find("id:thDur"))
	if !containsArrow(txt) {
		t.Fatalf("thDur 未显示排序箭头：%q", txt)
	}
	// 同列再点 = 降序
	win.Press("id:thDur")
	app.Settle()
	if s := st.sort.GetUntracked(); !s.Desc {
		t.Fatal("同列二次点击应翻转降序")
	}
	if d := st.queue.Get(); len(d) > 1 && d[0].Dur < d[1].Dur {
		t.Fatal("降序未生效")
	}
	// 跨列 = 新列升序
	win.Press("id:thTitle")
	app.Settle()
	if s := st.sort.GetUntracked(); s.Column != "title" || s.Desc {
		t.Fatalf("跨列应重置为新列升序：%+v", s)
	}
	// ui_state 持久化 + 新 state 恢复
	var saved struct {
		Column string
		Desc   bool
	}
	if err := storageUIStateGet(t, "listSort", &saved); err != nil || saved.Column != "title" {
		t.Fatalf("listSort 未持久化：%+v err=%v", saved, err)
	}

	// ── 选中：单击行 → selID + −/↑/↓ 解禁；绘制独立选中底色，不用描边 ──
	rowID := ""
	for _, f := range st.queue.Get() {
		if !f.CurrentSong {
			rowID = f.ID
			break
		}
	}
	if rowID == "" {
		t.Fatal("无未播放行可测")
	}
	win.Press("id:row-" + rowID)
	app.Settle()
	if st.selID.GetUntracked() != rowID {
		t.Fatalf("单击未选中：%q", st.selID.GetUntracked())
	}
	rv := win.Find("id:row-" + rowID)
	if rv.Style.BorderWidth != 0 {
		t.Fatalf("选中行不应使用描边，bw=%v", rv.Style.BorderWidth)
	}
	if rv.Style.Background != core.RGB(cListSel) {
		t.Fatalf("选中行应有独立底色：得 %#v，期望 %#v", rv.Style.Background, core.RGB(cListSel))
	}
	for _, sel := range []string{"id:btnTbUp", "id:btnTbDown"} {
		if win.Find(sel).Props.Disabled {
			t.Fatalf("%s 选中后应解禁", sel)
		}
	}
	if findID(win, "btnTbRemove") != nil {
		t.Fatal("底部工具条不再显示 btnTbRemove（删除改为列表行操作列）")
	}
	// 单击不切歌（§4 选中≠播放）：非当前行验证
	nonCur := ""
	for _, f := range st.queue.Get() {
		if !f.CurrentSong {
			nonCur = f.ID
			break
		}
	}
	if nonCur != "" && nonCur != rowID {
		win.Press("id:titlebar") // 重置双击计数（间隔点别处）
		app.Settle()
		time.Sleep(400 * time.Millisecond)
		curBefore := st.ps.CurrentID()
		win.Press("id:row-" + nonCur)
		app.Settle()
		if st.ps.CurrentID() != curBefore {
			t.Fatal("单击选中不应切歌")
		}
		if st.selID.GetUntracked() != nonCur {
			t.Fatal("单击应选中该行")
		}
	}
	// 双击行 → 播放且保持选中（问题3）
	target := st.queue.Get()[1]
	if !st.queue.Get()[1].CurrentSong {
		time.Sleep(400 * time.Millisecond)
		win.DoublePress("id:row-" + target.ID)
		app.Settle()
		if st.ps.CurrentID() != mustID(t, target.ID) {
			t.Fatal("双击未播该行")
		}
		if st.selID.GetUntracked() != target.ID {
			t.Fatal("双击后选中态应同步")
		}
	}

	// ── 清空确认：queue tab 点 list-x → 弹窗 → 取消不动 / 确认清空停播 ──
	win.Press("id:btnClearQueue")
	app.Settle()
	if !st.confirmClear.GetUntracked() {
		t.Fatal("清空队列应先弹确认")
	}
	if st.ps.Len() == 0 {
		t.Fatal("确认前不得清空")
	}
	win.Press("id:clearCancel")
	app.Settle()
	if st.confirmClear.GetUntracked() || st.ps.Len() == 0 {
		t.Fatal("取消应关闭且不删")
	}
	win.Press("id:btnClearQueue")
	app.Settle()
	win.Press("id:clearConfirm")
	app.Settle()
	if n := st.ps.Len(); n != 0 {
		t.Fatalf("确认后队列应为空，得 %d", n)
	}
	if st.ps.Playing() {
		t.Fatal("清空后应停止播放（R05 ③）")
	}
	// 队列视图空态：工具条 list-x 禁用
	if !win.Find("id:btnClearQueue").Props.Disabled {
		t.Fatal("空列表时清空钮应禁用")
	}
}

// 回归（真机反馈）：播放队列需要独立选中状态，避免上移/下移不知道目标行。
// 当前播放行仍保留 accent 播放样式；被选中时只增强底色/左条，不抢掉播放识别。
func TestQueueSelectedRowStyle(t *testing.T) {
	st := newTestDataState(t)
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	app.Post(func() { st.libView.Set("queue"); st.refreshQueue() })
	app.Settle()

	q := st.queue.Get()
	if len(q) < 3 {
		t.Fatalf("队列不足：%d", len(q))
	}
	curID, selID := "", ""
	for _, f := range q {
		if f.CurrentSong && curID == "" {
			curID = f.ID
		} else if selID == "" {
			selID = f.ID
		}
	}
	if curID == "" || selID == "" {
		t.Fatal("测试需要当前行与非当前行")
	}
	win.Press("id:row-" + selID)
	app.Settle()
	if got := win.Find("id:row-" + selID).Style.Background; got != core.RGB(cListSel) {
		t.Fatalf("非当前选中行底色 = %#v，期望 %#v", got, core.RGB(cListSel))
	}
	if got := win.Find("id:row-" + curID).Style.Background; got != colAccentSoft12() {
		t.Fatalf("当前播放行不应被选中态改变：得 %#v", got)
	}

	// 单击当前播放行：仍保持播放行识别，但选中态应可见（更强的 accent 底）。
	// 用队列页签重置双击计数，避免标题栏中心被列表「分离」悬浮钮遮挡。
	win.Press("id:tabQueue")
	app.Settle()
	time.Sleep(400 * time.Millisecond)
	win.Press("id:row-" + curID)
	app.Settle()
	if got := win.Find("id:row-" + curID).Style.Background; got != colAccentSoft() {
		t.Fatalf("当前播放且选中的行底色 = %#v，期望 %#v", got, colAccentSoft())
	}

	// 其他页签不显示选中态：切到音乐库后点行，不应出现队列选中底色。
	win.Press("id:tabLibrary")
	app.Settle()
	libID := st.queue.Get()[0].ID
	win.Press("id:row-" + libID)
	app.Settle()
	if st.selID.GetUntracked() != "" {
		t.Fatalf("音乐库不应保留选中态：%q", st.selID.GetUntracked())
	}
	if got := win.Find("id:row-" + libID).Style.Background; got == core.RGB(cListSel) {
		t.Fatalf("音乐库行不应显示队列选中底色：%#v", got)
	}
}

// tbRemove/tbMoveSel 后端动作（R05 ①②）：选中行移除/上移下移 + 边界提示。
func TestToolbarMoveRemove(t *testing.T) {
	st := newTestDataState(t)
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	app.Post(func() { st.libView.Set("queue"); st.refreshQueue() })
	app.Settle()

	q := st.ps.Queue()
	if len(q) < 3 {
		t.Fatalf("队列不足：%d", len(q))
	}
	mid := strconv.FormatInt(q[1], 10)
	win.Press("id:row-" + mid)
	app.Settle()
	if st.selID.GetUntracked() != mid {
		t.Fatal("未选中")
	}
	// 上移 → 首位
	win.Press("id:btnTbUp")
	app.Settle()
	if st.ps.Queue()[0] != q[1] {
		t.Fatalf("上移后首位应为目标：%v", st.ps.Queue())
	}
	// 首位再上移 → 提示且不变
	before := append([]int64(nil), st.ps.Queue()...)
	win.Press("id:btnTbUp")
	app.Settle()
	if len(st.msg.GetUntracked()) == 0 {
		t.Fatal("边界应提示")
	}
	after := st.ps.Queue()
	if len(before) != len(after) {
		t.Fatal("边界上移不应改动队列")
	}
	// 下移回原序（move(i, i+2)）
	win.Press("id:btnTbDown")
	app.Settle()
	if st.ps.Queue()[1] != q[1] {
		t.Fatalf("下移后应回到第 2 位：%v", st.ps.Queue())
	}
	// 移除：点选中行的操作列（删除）→ 出队，队列长度 -1
	win.Press("id:rowAct-" + mid)
	app.Settle()
	for _, id := range st.ps.Queue() {
		if id == q[1] {
			t.Fatal("− 后选中曲目应出队")
		}
	}
	if st.selID.GetUntracked() != "" {
		t.Fatal("移除后选中应清除")
	}
	if st.msg.GetUntracked() == "" {
		t.Fatal("动作应给出提示")
	}
}

// 回归（真机反馈「播放队列时点击上移下移按钮无效」）：队列按标题排序时，
// 上移下移虽然改了播放队列，但列表仍按标题排序显示，行不会动。
// 修复：队列内移动后恢复默认队列顺序（position），界面行随上移/下移可见变化。
func TestToolbarMoveVisibleWhenSortedByColumn(t *testing.T) {
	st := newTestDataState(t)
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	app.Post(func() { st.libView.Set("queue"); st.setSort("title") }) // 触发真实故障条件：列表按标题排
	app.Settle()

	q := st.ps.Queue()
	if len(q) < 3 {
		t.Fatalf("队列不足：%d", len(q))
	}
	mid := strconv.FormatInt(q[len(q)-1], 10) // 选末位，上移后应换到前一位且可见
	win.Press("id:row-" + mid)
	app.Settle()
	win.Press("id:btnTbUp")
	app.Settle()

	// 排序已恢复为队列默认顺序，列表视图模型行序 = 播放队列顺序
	if s := st.sort.GetUntracked(); s.Column != "" {
		t.Fatalf("上移后应恢复队列默认顺序，仍按 %q 排序", s.Column)
	}
	views := st.queue.Get()
	ids := st.ps.Queue()
	if len(views) != len(ids) {
		t.Fatalf("列表行数 %d ≠ 队列长度 %d", len(views), len(ids))
	}
	for i, id := range ids {
		if views[i].ID != strconv.FormatInt(id, 10) {
			t.Fatalf("第 %d 行应为队列第 %d 项：得 %s 期望 %d（列表未随上移更新）", i, i, views[i].ID, id)
		}
	}
	// 被选曲目从末位移到倒数第二位
	if got := ids[len(ids)-2]; strconv.FormatInt(got, 10) != mid {
		t.Fatalf("上移未生效：%v", ids)
	}
}

// ── helpers ──
func q0st(ts []fakeTrack) []int64 {
	out := make([]int64, 0, len(ts))
	for _, t := range ts {
		id, _ := strconv.ParseInt(t.ID, 10, 64)
		out = append(out, id)
	}
	return out
}

func mustID(t *testing.T, s string) int64 {
	t.Helper()
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func containsArrow(s string) bool {
	for _, r := range s {
		if r == '↑' || r == '↓' {
			return true
		}
	}
	return false
}

func storageUIStateGet(t *testing.T, key string, out any) error {
	t.Helper()
	return storage.NewUiStateRepo(db).GetInto(key, out)
}

func TestListSortRestore(t *testing.T) {
	dir := tempDataDir(t) // 双 App 同目录场景：统一走可降级清理基建
	t.Cleanup(closeTestDB)
	st := &state{dataDir: dir}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	st.setSort("duration_ms")
	want := st.sort.GetUntracked()
	app.Settle()

	// 模拟重启：先释放旧句柄再同目录新 state，排序应从 ui_state 恢复
	closeTestDB()
	st2 := &state{dataDir: dir}
	app2 := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st2) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app2.Settle()
	if got := st2.sort.GetUntracked(); got != want {
		t.Fatalf("重启后排序应恢复：得 %+v 期望 %+v", got, want)
	}
}

// dumpText 收集节点及后代的可见文本。
func dumpText(v *nsgotest.View) string {
	if v == nil {
		return ""
	}
	s := v.Text
	for _, c := range v.Children {
		s += dumpText(c)
	}
	return s
}
