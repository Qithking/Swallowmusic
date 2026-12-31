package main

// R23/R24（rev.9）回归：设置·通用组 + 托盘显示定制三形态。
// 覆盖：通用组第 1 组结构、开机启动开关持久化、托盘形态切换持久化与重建、
// trayKind 纯函数（未播放回退 G6 / 非 mac 降级 G9）、托盘文本同步。

import (
	"runtime"
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// trayKind 纯函数：三形态 × 曲目有无 × 平台 的解析矩阵。
func TestTrayKindResolution(t *testing.T) {
	cases := []struct {
		mode     string
		hasTrack bool
		darwin   bool
		want     string
	}{
		{"app", true, true, "app"},
		{"app", false, true, "app"},
		{"music", false, true, "music"},
		{"song", true, true, "song"},
		{"song", false, true, "app"},   // G6：未播放回退应用图标
		{"song", true, false, "music"}, // G9：Win/Linux 降级音符图标
		{"song", false, false, "app"},  // 未播放优先回退应用图标
		{"", true, true, "app"},        // 未知值回落默认
	}
	for _, c := range cases {
		if got := trayKind(c.mode, c.hasTrack, c.darwin); got != c.want {
			t.Errorf("trayKind(%q,%v,%v) = %q, want %q", c.mode, c.hasTrack, c.darwin, got, c.want)
		}
	}
}

// 通用组：导航第 1 组；开机启动开关 + 托盘显示三选；切换持久化 + 托盘即时重建。
func TestSettingsGeneralGroupAndTraySwitch(t *testing.T) {
	st, app, _ := newCRApp(t)
	showSettings(st)
	app.Settle()
	ss := app.Surface("id:settings-root")
	app.Settle()

	if ss.Find("id:navGeneral") == nil {
		t.Fatal("设置导航缺少通用组 navGeneral")
	}
	ss.Press("id:navGeneral")
	app.Settle()
	if ss.Find("id:swLaunchAtLogin") == nil {
		t.Fatal("通用组缺少开机启动开关 swLaunchAtLogin")
	}
	if ss.Find("id:msegTrayDisplay") == nil {
		t.Fatal("通用组缺少托盘显示分段 msegTrayDisplay")
	}
	for i := 0; i < 3; i++ {
		if ss.Find("id:msegTrayDisplay-"+strconv.Itoa(i)) == nil {
			t.Fatalf("托盘显示缺少第 %d 选项", i)
		}
	}

	// 开机启动：默认关，点击后开 + 持久化（R23）
	if st.cfgBool("launchAtLogin", false) {
		t.Fatal("开机启动默认应关闭")
	}
	ss.Press("id:swLaunchAtLogin")
	app.Settle()
	if !st.setSvc.Bool("launchAtLogin", false) {
		t.Fatal("点击后 launchAtLogin 应持久化为 true")
	}
	if b := ss.Find("id:swLaunchAtLogin"); b == nil || b.Style.Background != core.RGB(cAccent) {
		t.Fatal("开关点击后应即时切换为开启态样式")
	}
	ss.Press("id:swLaunchAtLogin") // 复原，避免污染其他用例
	app.Settle()

	// 托盘显示：切「当前播放歌曲」→ 持久化 + 托盘按解析形态重建（R24）
	ss.Press("id:msegTrayDisplay-1")
	app.Settle()
	if got := st.setSvc.String("trayDisplay", ""); got != "song" {
		t.Fatalf("trayDisplay = %q, want song", got)
	}
	want := "song"
	if runtime.GOOS != "darwin" {
		want = "music" // 非 mac 降级（G9）
	}
	if got := st.trayMode.GetUntracked(); got != want {
		t.Fatalf("trayMode = %q, want %q（当前曲目存在）", got, want)
	}
	// 切「系统音乐图标」
	ss.Press("id:msegTrayDisplay-2")
	app.Settle()
	if st.setSvc.String("trayDisplay", "") != "music" || st.trayMode.GetUntracked() != "music" {
		t.Fatalf("切系统音乐图标后 trayMode = %q", st.trayMode.GetUntracked())
	}
	// 复原默认（应用图标）
	ss.Press("id:msegTrayDisplay-0")
	app.Settle()
	if st.trayMode.GetUntracked() != "app" {
		t.Fatalf("复原后 trayMode = %q, want app", st.trayMode.GetUntracked())
	}
}

// 托盘文本同步：有当前曲目＝「歌名 - 艺人名」+ Tooltip 全称；清空队列回退应用图标（G6）。
func TestTraySongTextAndFallback(t *testing.T) {
	st, app, _ := newCRApp(t)
	app.Settle()
	if st.ps == nil {
		t.Skip("无播放内核")
	}
	st.saveSetting("trayDisplay", "song")
	st.applyTrayMode()
	st.updateTrayText()
	app.Settle()

	t0, ok := st.ps.Current()
	if !ok {
		t.Fatal("演示数据应有当前曲目")
	}
	wantText := t0.Title + " - " + t0.Artist
	if got := st.trayText.GetUntracked(); got != wantText {
		t.Fatalf("trayText = %q, want %q", got, wantText)
	}
	if tip := st.trayTooltip(); tip != "SwallowMusic · "+wantText {
		t.Fatalf("tooltip = %q", tip)
	}
	want := "song"
	if runtime.GOOS != "darwin" {
		want = "music"
	}
	if got := st.trayMode.GetUntracked(); got != want {
		t.Fatalf("trayMode = %q, want %q", got, want)
	}

	// 清空队列 → 无当前曲目 → 回退应用图标（G6），Tooltip 回到应用名
	st.ps.Clear()
	st.syncFromPlayer()
	app.Settle()
	if st.trayText.GetUntracked() != "" {
		t.Fatalf("清空后 trayText = %q, want 空", st.trayText.GetUntracked())
	}
	if got := st.trayMode.GetUntracked(); got != "app" {
		t.Fatalf("未播放回退后 trayMode = %q, want app", got)
	}
	if tip := st.trayTooltip(); tip != "SwallowMusic" {
		t.Fatalf("回退后 tooltip = %q", tip)
	}
	st.saveSetting("trayDisplay", "app")
	st.applyTrayMode()
}
