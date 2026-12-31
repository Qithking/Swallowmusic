package appcore

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/audio"
	"swallowmusic/internal/storage"
	"swallowmusic/internal/theme"
)

// solidPNG 生成一张纯色 PNG（取色样本）。
func solidPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码 PNG: %v", err)
	}
	return buf.Bytes()
}

// newMediaApp 预置「WAV + 同目录 cover.png + song.lrc」并启动 App。
func newMediaApp(t *testing.T, cover []byte, lrc string) (*state, *nsgotest.App) {
	t.Helper()
	st := newTestDataState(t)
	dir := st.dataDir
	wav := filepath.Join(dir, "song.wav")
	writeTestWav(t, wav, 1)
	if cover != nil {
		if err := os.WriteFile(filepath.Join(dir, "cover.png"), cover, 0o644); err != nil {
			t.Fatalf("写封面: %v", err)
		}
	}
	if lrc != "" {
		if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte(lrc), 0o644); err != nil {
			t.Fatalf("写歌词: %v", err)
		}
	}
	d, err := storage.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	folder, err := storage.NewFolderRepo(d).Add(dir)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	coverHash := ""
	if cover != nil {
		coverHash = theme.HashCover(cover)
	}
	if _, _, err := storage.NewTrackRepo(d).UpsertBatch([]storage.Track{{
		FolderID: folder.ID, Path: wav, Title: "歌", Artist: "人", Format: "wav",
		DurationMS: 1000, CoverHash: coverHash, LyricState: map[bool]string{true: "present", false: "none"}[lrc != ""],
		IndexedAt: time.Now().UnixMilli(),
	}}); err != nil {
		t.Fatalf("UpsertBatch: %v", err)
	}
	list, err := storage.NewTrackRepo(d).Query(storage.QuerySpec{View: storage.ViewLibrary})
	if err != nil || len(list) != 1 {
		t.Fatalf("Query: %v len=%d", err, len(list))
	}
	if err := storage.NewQueueRepo(d).Save([]int64{list[0].ID}); err != nil {
		t.Fatalf("queue Save: %v", err)
	}
	if err := storage.NewPlayStateRepo(d).Save(&storage.PlayState{TrackID: list[0].ID, Mode: storage.ModeOrder}); err != nil {
		t.Fatalf("playstate Save: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	oldOpen := openStream
	t.Cleanup(func() { openStream = oldOpen })
	openStream = func(cx *core.Scope, dec audio.Decoder, opts audio.StreamOptions) (streamSink, error) {
		_ = dec
		return &fakeStream{}, nil
	}

	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	return st, app
}

func currentTrack(t *testing.T) storage.Track {
	t.Helper()
	tr, err := storage.NewTrackRepo(db).Query(storage.QuerySpec{View: storage.ViewLibrary})
	if err != nil || len(tr) != 1 {
		t.Fatalf("查曲目: %v len=%d", err, len(tr))
	}
	return tr[0]
}

// 切歌时取色结果进 color_cache，并把 accent 应用到运行时令牌。
func TestCoverPaletteAppliesAndCaches(t *testing.T) {
	cover := solidPNG(t, color.RGBA{R: 220, G: 30, B: 40, A: 255})
	st, app := newMediaApp(t, cover, "")
	def := theme.DefaultTokens()
	hash := theme.HashCover(cover)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.Settle()
		if _, ok, _ := st.colorCache.Get(hash); ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, ok, _ := st.colorCache.Get(hash); !ok {
		t.Fatal("取色结果应写入 color_cache")
	}
	tok := st.tokens
	if tok.Accent == def.Accent {
		t.Fatalf("运行时 accent 应为取色值，仍为基线 #%06X", tok.Accent)
	}
	if r, g, b := tok.Accent>>16&0xFF, tok.Accent>>8&0xFF, tok.Accent&0xFF; r <= g || r <= b {
		t.Errorf("红色封面应得红色系 accent #%06X", tok.Accent)
	}
}

// color_cache 命中时直接采用缓存令牌（不重新取色）。
func TestColorCacheHitAppliesTokens(t *testing.T) {
	st, app, _ := newCRApp(t)
	key := theme.HashCover([]byte("cached-cover"))
	want := theme.ColorTokens{Accent: 0x112233, AccentHi: 0x445566, AccentDeep: 0x010203, CoverLight: 0x778899}
	if err := st.colorCache.Put(key, want); err != nil {
		t.Fatalf("预置取色缓存: %v", err)
	}
	app.Post(func() {
		st.coverKey = key
		st.pickCover([]byte("anything"), key)
	})
	app.Settle()
	if st.tokens != want {
		t.Fatalf("应命中取色缓存令牌 %+v，实际 %+v", want, st.tokens)
	}
}

// 命中歌词缓存（指纹一致）时直接用缓存正文。
func TestLyricCacheHitUsesCachedContent(t *testing.T) {
	lrc := "[00:01]文件内容\n"
	st, app := newMediaApp(t, nil, lrc)
	cur := currentTrack(t)
	fi, err := os.Stat(filepath.Join(st.dataDir, "song.lrc"))
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if err := st.lyricCache.Put(&storage.LyricCacheEntry{
		TrackID: cur.ID, Path: filepath.Join(st.dataDir, "song.lrc"),
		MTimeMS: fi.ModTime().UnixMilli(), SizeBytes: fi.Size(), Encoding: "UTF-8",
		Content: "[00:02]缓存内容",
	}); err != nil {
		t.Fatalf("预置歌词缓存: %v", err)
	}
	app.Post(func() { st.loadLyric(cur) })
	app.Settle()
	lines := st.lyricLines.GetUntracked()
	if len(lines) != 1 || lines[0].Text != "缓存内容" {
		t.Fatalf("指纹一致的缓存应生效，得 %+v", lines)
	}
}

// .lrc 变更（指纹失配）后重新读文件并回写缓存（R10）。
func TestLyricCacheRefreshOnFingerprintChange(t *testing.T) {
	st, app := newMediaApp(t, nil, "[00:01]旧词\n")
	cur := currentTrack(t)
	lrcPath := filepath.Join(st.dataDir, "song.lrc")
	time.Sleep(10 * time.Millisecond) // 让 mtime 前进，确保指纹变化可被观察
	if err := os.WriteFile(lrcPath, []byte("[00:05]新词\n"), 0o644); err != nil {
		t.Fatalf("改歌词: %v", err)
	}
	app.Post(func() { st.loadLyric(cur) })
	app.Settle()
	lines := st.lyricLines.GetUntracked()
	if len(lines) != 1 || lines[0].Text != "新词" {
		t.Fatalf("指纹失配应重读文件，得 %+v", lines)
	}
	entry, err := st.lyricCache.Get(cur.ID)
	if err != nil || entry == nil || entry.Content != "[00:05]新词\n" {
		t.Fatalf("缓存应回写新内容：%+v err=%v", entry, err)
	}
}

// 曲目失效（stale=1）后 PruneStale 清掉其歌词缓存（R10/R14）。
func TestPruneLyricCacheDropsStale(t *testing.T) {
	st, app := newMediaApp(t, nil, "[00:01]词\n")
	cur := currentTrack(t)
	if entry, _ := st.lyricCache.Get(cur.ID); entry == nil {
		t.Fatal("启动时应已写入歌词缓存")
	}
	if _, err := db.Exec(`UPDATE tracks SET stale = 1 WHERE id = ?`, cur.ID); err != nil {
		t.Fatalf("标记 stale: %v", err)
	}
	app.Post(func() { st.pruneLyricCache() })
	app.Settle()
	if entry, _ := st.lyricCache.Get(cur.ID); entry != nil {
		t.Fatal("失效曲目的歌词缓存应被清理")
	}
}
