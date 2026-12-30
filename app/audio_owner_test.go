package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/audio"
	"swallowmusic/internal/storage"
)

// 播放输出的作用域归属回归：切 tab 重建列表、分离窗口重建主窗布局时，不得连带关闭正在播放的输出流。
func TestAudioStreamSurvivesTabSwitchAndDetach(t *testing.T) {
	src := filepath.Join("..", "samples", "sample1-wav.wav")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skip(src)
	}
	wav := filepath.Join(t.TempDir(), "song.wav")
	if err := os.WriteFile(wav, data, 0o644); err != nil {
		t.Fatal(err)
	}
	setup := func(t *testing.T) (*state, *nsgotest.App, *nsgotest.Surface, func() int) {
		t.Helper()
		st := &state{dataDir: t.TempDir()}
		app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
			nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
		app.Settle()
		oldOpen := openStream
		t.Cleanup(func() { openStream = oldOpen })
		disposed := 0
		openStream = func(cx *core.Scope, dec audio.Decoder, opts audio.StreamOptions) (streamSink, error) {
			cx.Cleanup(func() { disposed++ })
			return &fakeStream{}, nil
		}
		st.intakeFiles([]string{wav})
		st.libView.Set("library")
		st.refreshQueue()
		app.Settle()
		list, err := storage.NewTrackRepo(db).Query(storage.QuerySpec{View: storage.ViewLibrary})
		if err != nil {
			t.Fatal(err)
		}
		var id string
		for _, tr := range list {
			if filepath.Clean(tr.Path) == filepath.Clean(wav) {
				id = strconv.FormatInt(tr.ID, 10)
			}
		}
		if id == "" {
			t.Fatal("曲目未入库")
		}
		win := app.Surface("index:0")
		win.DoublePress("id:row-" + id)
		app.Settle()
		if st.stream == nil || !st.playing.Get() {
			t.Fatal("双击行后应建立输出流并处于播放态")
		}
		return st, app, win, func() int { return disposed }
	}

	t.Run("切 tab 清空列表行", func(t *testing.T) {
		st, app, win, disposed := setup(t)
		win.Press("id:tabFav")
		app.Settle()
		if n := disposed(); n != 0 {
			t.Fatalf("切 tab 后输出流被视图作用域销毁连带关闭：%d", n)
		}
		if st.stream == nil || !st.playing.Get() {
			t.Fatal("切 tab 后应仍在播放")
		}
	})

	t.Run("分离列表窗口", func(t *testing.T) {
		st, app, win, disposed := setup(t)
		win.Press("id:undock-list")
		app.Settle()
		if n := disposed(); n != 0 {
			t.Fatalf("分离窗口后输出流被视图作用域销毁连带关闭：%d", n)
		}
		if st.stream == nil || !st.playing.Get() {
			t.Fatal("分离窗口后应仍在播放")
		}
	})
}
