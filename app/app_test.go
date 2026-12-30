package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestMain gives the platform the main thread under nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }

// TestSampleCapabilities 在无头 macOS 桌面环境跑骨架：V1 界面挂载、V2 文件拖入、
// V5 Now Playing 发布与媒体命令联动；并确认副窗（歌词/设置）与 mini 面板已挂载。
func TestSampleCapabilities(t *testing.T) {
	st := &state{dataDir: t.TempDir()} // 注入临时目录，避免测试污染真实数据目录
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, NowPlaying: true}))

	win := app.Surface("index:0") // 骨架先开主窗，index:0 即它
	win.Find("id:main-root")
	// 静态骨架关键区域挂载（对应 rev.6.5 定稿）。
	for _, sel := range []string{
		"id:titlebar", "id:panelNow", "id:panelList", "id:tabs", "id:listHead", "id:lBody",
		"id:listTools", "id:quickBox", "id:btnLyricPanel",
	} {
		win.Find(sel)
	}
	// 副窗与 mini 面板也已创建（独立顶层，供状态同步验证）。
	app.Surface("id:lyric-root")
	app.Surface("id:settings-root")
	app.Surface("id:mini-root")

	// V5：启动默认不自动播放，但仍立即发布假曲目（夜航，Rate=0）。
	if info := app.NowPlaying(); info == nil || info.Title != "夜航" || info.Artist != "陈屿" || info.Rate != 0 {
		t.Fatalf("Now Playing 初始发布 = %+v, want 夜航 / 陈屿 / Rate=0", info)
	}

	// V2：文件拖入 → 渲染绝对路径。
	win.DropFiles("id:main-root", "file:///tmp/demo%20one.mp3", "file:///tmp/two.flac")
	if got := st.dropped.Get(); len(got) != 2 || got[0] != "/tmp/demo one.mp3" || got[1] != "/tmp/two.flac" {
		t.Fatalf("dropped = %q, want 两个绝对路径", got)
	}

	// V5：媒体命令回调联动（初始暂停 → Toggle 后播放）。
	app.MediaCommand(core.MediaCommand{Kind: core.MediaTogglePlayPause})
	if !st.playing.Get() {
		t.Fatal("Toggle Play/Pause 后应显示播放中")
	}
	if got := win.Find("id:media-status").Text; got != "系统命令: Toggle Play/Pause" {
		t.Fatalf("media-status = %q", got)
	}
	if got := app.NowPlaying(); got == nil || got.Rate != 1 {
		t.Fatalf("播放后发布 = %+v, want Rate=1", got)
	}

	// V1/V3：主窗播放钮与共享状态联动。
	win.Press("id:play-pause")
	if st.playing.Get() {
		t.Fatal("按播放钮后应暂停")
	}
	if got := app.NowPlaying(); got == nil || got.Rate != 0 {
		t.Fatalf("暂停后发布 = %+v, want Rate=0", got)
	}
	win.Press("id:play-pause")
	if !st.playing.Get() {
		t.Fatal("再按一次应回到播放")
	}
	if got := app.NowPlaying(); got == nil || got.Rate != 1 {
		t.Fatalf("再次播放后发布 = %+v, want Rate=1", got)
	}
}
