package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/update"
)

// TestVisualShots 是 P3-2R 临时目检钩子：把四个窗口与拖入两态截到 /tmp/nsgo-visual。
// 只在 `nsgo test -target macos` 下有像素；headless `go test` 会跳过。
func TestVisualShots(t *testing.T) {
	dir := "/tmp/nsgo-visual"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	st := newTestDataState(t)
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, NowPlaying: true}))

	set := func(fn func()) { app.Post(fn); app.Settle() }
	save := func(name string, png []byte) {
		if err := os.WriteFile(filepath.Join(dir, name+".png"), png, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mainWin := app.Surface("index:0")
	save("main", mainWin.CapturePNG())

	// 歌词窗
	save("lyric", app.Surface("id:lyric-root").CapturePNG())

	// 设置窗（齿轮已改弹菜单，这里直接调 showSettings 打开）
	set(func() { showSettings(st) })
	save("settings", app.Surface("id:settings-root").CapturePNG())
	// R23/R24 通用组（第 1 组）
	set(func() { st.setGroup.Set("general") })
	save("settings-general", app.Surface("id:settings-root").CapturePNG())
	// 切到音乐库组
	set(func() { st.setGroup.Set("library") })
	save("settings-library", app.Surface("id:settings-root").CapturePNG())
	set(func() { st.setGroup.Set("hotkeys") })
	save("settings-hotkeys", app.Surface("id:settings-root").CapturePNG())
	// R21 关于组 + R22 更新弹窗（found/downloading 两态）
	set(func() { st.setGroup.Set("about") })
	save("settings-about", app.Surface("id:settings-root").CapturePNG())
	st.upd.LatestFn = func(_ context.Context, _, _ string) (*update.Release, error) {
		return &update.Release{
			TagName: "v0.2.0", Name: "SwallowMusic 0.2.0", PublishedAt: "2026-12-31T00:00:00Z",
			Body:   "- 新增设置·关于组：应用图标、版本号、更新源与更新通道\n- 检查更新升级为独立更新弹窗：检查 → 下载（进度/取消）→ SHA-256 校验 → 安装并重启\n- macOS 挂载 dmg 替换 .app 后重启；Windows 拉起 setup.exe；Linux AppImage 自替换\n- 播放队列性能优化：万首列表滚动更流畅\n- 修复：收藏标记在重新扫描后丢失\n- 修复：部分 FLAC 内嵌封面不显示\n- 修复：磁吸组合在副屏拔掉后的越界定位",
			Assets: []update.Asset{{Name: "swallowmusic-0.2.0-macos-arm64.dmg", Size: 78 * 1024 * 1024, BrowserDownloadURL: "https://example.invalid/a.dmg"}},
		}, nil
	}
	set(func() { st.showUpdate(true) })
	found := false
	for i := 0; i < 100 && !found; i++ {
		app.Post(func() { found = st.updPhase.GetUntracked() == "found" })
		app.Settle()
		time.Sleep(20 * time.Millisecond)
	}
	if !found {
		t.Fatal("更新弹窗未到 found 态")
	}
	save("update-found", app.Surface("id:update-root").CapturePNG())
	set(func() {
		st.updProg.Set(42)
		st.updBytes.Set("32.9 MB / 78.0 MB · 5.6 MB/s")
		st.updPhase.Set("downloading")
	})
	save("update-downloading", app.Surface("id:update-root").CapturePNG())
	set(func() { st.updPhase.Set("idle"); st.updWin.Hide() })
	set(func() { st.setGroup.Set("appearance") })

	// mini 面板
	save("mini", app.Surface("id:mini-root").CapturePNG())

	// 拖入悬停遮罩（R05 口径）
	set(func() { st.dropOver.Set(true) })
	save("main-dropover", mainWin.CapturePNG())

	// 拖入完成后的顶部提示条
	set(func() {
		st.dropOver.Set(false)
		st.dropped.Set([]string{"/tmp/demo one.mp3", "/tmp/two.flac", "/Users/thking/Music/三.mp3"})
	})
	save("main-dropped", mainWin.CapturePNG())
}
