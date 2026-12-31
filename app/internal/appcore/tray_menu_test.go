package appcore

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"swallowmusic/internal/update"
)

func trayLabels(st *state) []string {
	var out []string
	for _, it := range trayMenu(st) {
		if it.Separator {
			out = append(out, "---")
			continue
		}
		out = append(out, it.Label)
	}
	return out
}

func TestTrayMenuItemsAndToggleLabel(t *testing.T) {
	st, _, _ := newCRApp(t)
	got := trayLabels(st)
	want := []string{"播放", "上一首", "下一首", "---", "睡眠定时", "---", "显示主界面", "设置…", "检查更新", "---", "退出"}
	if len(got) != len(want) {
		t.Fatalf("trayMenu = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("trayMenu[%d] = %q, want %q (all=%v)", i, got[i], want[i], got)
		}
	}

	// 播放/暂停合并为同一项：播放中显示「暂停」，点击切为暂停；再点切回播放。
	st.playing.Set(true)
	items := trayMenu(st)
	if items[0].Label != "暂停" {
		t.Fatalf("播放中首项应为暂停，实际 %q", items[0].Label)
	}
	items[0].OnSelect()
	if st.playing.GetUntracked() {
		t.Fatal("点击「暂停」后应变为暂停态")
	}
	items = trayMenu(st)
	if items[0].Label != "播放" {
		t.Fatalf("暂停态首项应为播放，实际 %q", items[0].Label)
	}
	items[0].OnSelect()
	if !st.playing.GetUntracked() {
		t.Fatal("点击「播放」后应恢复播放态")
	}
}

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "0.1.0", true},
		{"v0.1.0", "0.1.0", false},
		{"0.1.0", "v0.1.0", false},
		{"v0.0.9", "0.1.0", false},
		{"v1.0.0-beta.1", "0.9.9", true},
		{"v0.1.10", "0.1.2", true},
		{"", "0.1.0", false},
	}
	for _, c := range cases {
		if got := isNewerVersion(c.latest, c.current); got != c.want {
			t.Errorf("isNewerVersion(%q,%q)=%v want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestTrayCheckUpdates(t *testing.T) {
	st, app, _ := newCRApp(t)
	orig := st.upd.LatestFn
	defer func() { st.upd.LatestFn = orig }()

	waitMsg := func(contains string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			app.Settle()
			if m := st.msg.GetUntracked(); m != "" && m != "正在检查更新…" && strings.HasPrefix(m, contains) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("提示未包含 %q，实际 %q", contains, st.msg.GetUntracked())
	}

	// 发现新版本：托盘检查更新 = 打开独立弹窗并自动检查（R22 ③），提示保留为辅助反馈。
	st.upd.LatestFn = func(context.Context, string, string) (*update.Release, error) {
		return &update.Release{TagName: "v9.9.0"}, nil
	}
	st.checkUpdates()
	waitMsg("发现新版本")
	if p := st.updPhase.GetUntracked(); p != "found" {
		t.Fatalf("弹窗状态机应为 found，实际 %q", p)
	}

	// 已是最新
	st.upd.LatestFn = func(context.Context, string, string) (*update.Release, error) {
		return &update.Release{TagName: "v0.1.0"}, nil
	}
	st.checkUpdates()
	waitMsg("当前已是最新版本")
	if p := st.updPhase.GetUntracked(); p != "latest" {
		t.Fatalf("弹窗状态机应为 latest，实际 %q", p)
	}

	// 检查失败
	st.upd.LatestFn = func(context.Context, string, string) (*update.Release, error) {
		return nil, errors.New("网络不可用")
	}
	st.checkUpdates()
	waitMsg("检查更新失败")
	if p := st.updPhase.GetUntracked(); p != "error" {
		t.Fatalf("弹窗状态机应为 error，实际 %q", p)
	}
	if e := st.updErr.GetUntracked(); !strings.Contains(e, "网络不可用") {
		t.Fatalf("错误原因应透出，实际 %q", e)
	}
}
