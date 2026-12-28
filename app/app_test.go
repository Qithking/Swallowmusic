package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestMain gives the platform the main thread under nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }

// TestSampleCapabilities 在无头 macOS 桌面环境跑样张：V1 界面挂载、V2 文件拖入、
// V5 Now Playing 发布与媒体命令联动。
func TestSampleCapabilities(t *testing.T) {
	st := &state{dataDir: t.TempDir()} // 注入临时目录，避免测试污染真实数据目录
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, NowPlaying: true}))

	win := app.Surface("index:0") // 样张先开主窗，index:0 即它
	win.Find("id:main-root")

	// V5：启动即发布假曲目。
	if info := app.NowPlaying(); info == nil || info.Title != "首日验证样张" {
		t.Fatalf("Now Playing 初始发布 = %+v", info)
	}

	// V2：文件拖入 → 渲染绝对路径。
	win.DropFiles("id:main-root", "file:///tmp/demo%20one.mp3", "file:///tmp/two.flac")
	if got := st.dropped.Get(); len(got) != 2 || got[0] != "/tmp/demo one.mp3" || got[1] != "/tmp/two.flac" {
		t.Fatalf("dropped = %q, want 两个绝对路径", got)
	}

	// V5：媒体命令回调联动。
	app.MediaCommand(core.MediaCommand{Kind: core.MediaTogglePlayPause})
	if !st.playing.Get() {
		t.Fatal("Toggle Play/Pause 后仍显示未播放")
	}
	if got := win.Find("id:media-status").Text; got != "系统命令: Toggle Play/Pause" {
		t.Fatalf("media-status = %q", got)
	}

	// V1/V3：主窗播放钮与共享状态联动。
	win.Press("id:play-pause")
	if st.playing.Get() {
		t.Fatal("再按一次应回到暂停")
	}
	if got := app.NowPlaying(); got == nil || got.Rate != 0 {
		t.Fatalf("暂停后发布 = %+v, want Rate=0", got)
	}
}
