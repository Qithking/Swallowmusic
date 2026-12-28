package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestVisualShots 是 P3-2R 临时目检钩子：把四个窗口与拖入两态截到 /tmp/nsgo-visual。
// 只在 `nsgo test -target macos` 下有像素；headless `go test` 会跳过。
func TestVisualShots(t *testing.T) {
	dir := "/tmp/nsgo-visual"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	st := &state{dataDir: t.TempDir()}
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
	// 切到音乐库组
	set(func() { st.setGroup.Set("library") })
	save("settings-library", app.Surface("id:settings-root").CapturePNG())
	set(func() { st.setGroup.Set("hotkeys") })
	save("settings-hotkeys", app.Surface("id:settings-root").CapturePNG())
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
