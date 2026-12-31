package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/audio"
	"swallowmusic/internal/settings"
	"swallowmusic/internal/storage"
)

// writeTestWav 生成一个可被 audio.Open 解码的静音 16-bit 单声道 WAV。
func writeTestWav(t *testing.T, path string, seconds int) {
	t.Helper()
	const rate = 22050
	dataLen := rate * seconds * 2
	buf := make([]byte, 44+dataLen)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataLen))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1) // mono
	binary.LittleEndian.PutUint32(buf[24:28], rate)
	binary.LittleEndian.PutUint32(buf[28:32], rate*2)
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataLen))
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatalf("写测试 WAV: %v", err)
	}
}

// bootResumeCase 预置库（一首 5s WAV、队列、上次进度 4.2s）后重启 App，
// 返回 state 与启动时创建的假流；autoPlay 非 nil 时先写入 settings("autoPlay")。
func bootResumeCase(t *testing.T, autoPlay *bool) (*state, *fakeStream) {
	t.Helper()
	dir := tempDataDir(t)  // 库+样本同目录：统一走可降级清理，避免 Windows 外部锁误报
	t.Cleanup(closeTestDB) // App() 会重开库并写包级 db，测试结束前须释放（Windows TempDir 清理）
	wav := filepath.Join(dir, "song.wav")
	writeTestWav(t, wav, 5)

	d, err := storage.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	folder, err := storage.NewFolderRepo(d).Add(dir)
	if err != nil {
		t.Fatalf("AddFolder: %v", err)
	}
	tr := storage.NewTrackRepo(d)
	if _, _, err := tr.UpsertBatch([]storage.Track{{
		FolderID: folder.ID, Path: wav, Title: "歌", Artist: "人", Format: "wav",
		DurationMS: 5000, IndexedAt: time.Now().UnixMilli(),
	}}); err != nil {
		t.Fatalf("UpsertBatch: %v", err)
	}
	list, err := tr.Query(storage.QuerySpec{View: storage.ViewLibrary})
	if err != nil || len(list) != 1 {
		t.Fatalf("Query: %v len=%d", err, len(list))
	}
	id := list[0].ID
	if err := storage.NewQueueRepo(d).Save([]int64{id}); err != nil {
		t.Fatalf("queue Save: %v", err)
	}
	if err := storage.NewPlayStateRepo(d).Save(&storage.PlayState{
		TrackID: id, PositionMS: 4200, Mode: storage.ModeOrder, Volume: 70,
	}); err != nil {
		t.Fatalf("playstate Save: %v", err)
	}
	if autoPlay != nil {
		if err := storage.NewSettingsRepo(d).Set("autoPlay", *autoPlay); err != nil {
			t.Fatalf("settings Set: %v", err)
		}
	}
	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	oldOpen := openStream
	t.Cleanup(func() { openStream = oldOpen })
	var created *fakeStream
	openStream = func(cx *core.Scope, dec audio.Decoder, opts audio.StreamOptions) (streamSink, error) {
		_ = dec
		created = &fakeStream{}
		return created, nil
	}

	st := &state{dataDir: dir}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	return st, created
}

// 回归（R14/R19）：只恢复进度——设置关闭（默认）时重启只定位到上次进度并保持暂停。
func TestBootRestoresProgressWithoutAutoPlay(t *testing.T) {
	if auto, ok := settings.Defaults()["autoPlay"].(bool); !ok || auto {
		t.Fatal("autoPlay 出厂默认应为 false（只恢复进度，是否自动播放由设置决定）")
	}
	st, created := bootResumeCase(t, nil)
	if created == nil {
		t.Fatal("启动未为上次曲目起流")
	}
	if created.pos != 4200*time.Millisecond {
		t.Fatalf("应恢复到上次进度 4.2s，实际 %v", created.pos)
	}
	if st.ps.Playing() || created.playing {
		t.Fatalf("设置关闭时不应自动播放：ps.Playing=%v stream.playing=%v", st.ps.Playing(), created.playing)
	}
	if got := st.elapsed.Get(); got != 4200*time.Millisecond {
		t.Fatalf("界面进度应为 4.2s，实际 %v", got)
	}
}

// 回归（R19）：设置「启动自动续播」开启时，重启从上次进度自动播放。
func TestBootAutoPlaysWhenSettingEnabled(t *testing.T) {
	on := true
	st, created := bootResumeCase(t, &on)
	if created == nil {
		t.Fatal("启动未为上次曲目起流")
	}
	if created.pos != 4200*time.Millisecond {
		t.Fatalf("应恢复到上次进度 4.2s，实际 %v", created.pos)
	}
	if !st.ps.Playing() || !created.playing {
		t.Fatalf("设置开启时应自动续播：ps.Playing=%v stream.playing=%v", st.ps.Playing(), created.playing)
	}
	if got := st.elapsed.Get(); got != 4200*time.Millisecond {
		t.Fatalf("界面进度应为 4.2s，实际 %v", got)
	}
}

// 回归（R14/R19）：流式播放中的真实进度要周期/暂停时落库，供下次启动恢复。
func TestStreamPositionPersistedForNextLaunch(t *testing.T) {
	st, app, _ := newCRApp(t)
	app.Settle()
	if st.ps == nil {
		t.Fatal("ps 未初始化")
	}
	fs := &fakeStream{pos: 42 * time.Second}
	st.stream = fs
	st.streamTrackID = st.ps.CurrentID()

	st.saveStreamPosition()
	ps, err := storage.NewPlayStateRepo(db).Load()
	if err != nil || ps == nil {
		t.Fatalf("Load: %v", err)
	}
	if ps.PositionMS != 42000 {
		t.Fatalf("播放中落库位置 = %dms, want 42000", ps.PositionMS)
	}

	fs.pos = 55 * time.Second
	setPlaying(st, false)
	ps, err = storage.NewPlayStateRepo(db).Load()
	if err != nil || ps == nil {
		t.Fatalf("Load: %v", err)
	}
	if ps.PositionMS != 55000 {
		t.Fatalf("暂停落库位置 = %dms, want 55000", ps.PositionMS)
	}
	if ps.TrackID != st.ps.CurrentID() {
		t.Fatalf("落库曲目 = %d, want %d", ps.TrackID, st.ps.CurrentID())
	}
}
