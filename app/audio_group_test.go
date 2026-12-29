package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/audio"
	"swallowmusic/internal/storage"
)

// 缓冲帧数→延迟换算（R07）。
func TestBufferLatency(t *testing.T) {
	if got := bufferLatency(512, 44100); got != time.Duration(512)*time.Second/44100 {
		t.Fatalf("bufferLatency(512,44100)=%v", got)
	}
	if got := bufferLatency(256, 48000); got <= 0 {
		t.Fatalf("bufferLatency(256,48000)=%v 应为正", got)
	}
	if got := bufferLatency(0, 44100); got != 0 {
		t.Fatalf("非法帧数应返回 0，得 %v", got)
	}
}

// 输出协商文案回归（R06 ①）：显示源/输出格式与 bit-perfect 开关态。
func TestBitInfoNegotiated(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	st.updateBitInfo(44100, 16, 2)
	got := st.bitInfo.Get()
	for _, want := range []string{"44100 Hz", "16 bit", "Float32", "bit-perfect 开"} {
		if !strings.Contains(got, want) {
			t.Fatalf("协商文案 %q 缺 %q", got, want)
		}
	}
	_ = st.setSvc.Set("bitPerfect", false)
	st.updateBitInfo(48000, 24, 2)
	got = st.bitInfo.Get()
	if !strings.Contains(got, "48000 Hz") || !strings.Contains(got, "bit-perfect 关") {
		t.Fatalf("关闭后文案未更新: %q", got)
	}
}

// 设备切换回归（R07 ③）：以新设备重建输出流并从原进度续播（openStream 注入假流）。
func TestSwitchDeviceRestartAtPosition(t *testing.T) {
	sample := "/tmp/swallow-test/雪线.mp3"
	if _, err := os.Stat(sample); err != nil {
		t.Skip("无测试样本")
	}
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	f, err := st.ls.AddFolder("/tmp/swallow-test")
	if err != nil {
		t.Fatalf("AddFolder: %v", err)
	}
	fp := filepath.Clean(sample)
	tr := storage.NewTrackRepo(db)
	if _, _, err := tr.UpsertBatch([]storage.Track{{
		FolderID: f.ID, Path: fp, Title: "雪线", Format: "mp3", DurationMS: 3709, IndexedAt: time.Now().UnixMilli(),
	}}); err != nil {
		t.Fatalf("UpsertBatch: %v", err)
	}
	list, err := tr.Query(storage.QuerySpec{View: storage.ViewLibrary})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	var id int64
	for _, x := range list {
		if x.Path == fp {
			id = x.ID
		}
	}
	if id == 0 {
		t.Fatal("曲目未入库")
	}
	_ = st.ps.SetQueue([]int64{id})
	_ = st.ps.Play()
	st.playing.Set(true)
	oldStream := &fakeStream{pos: 42 * time.Second}
	st.stream = oldStream
	st.streamTrackID = id

	oldOpen := openStream
	defer func() { openStream = oldOpen }()
	var gotOpts audio.StreamOptions
	var created *fakeStream
	openStream = func(cx *core.Scope, dec audio.Decoder, opts audio.StreamOptions) (streamSink, error) {
		_ = dec
		gotOpts = opts
		created = &fakeStream{}
		return created, nil
	}

	switchAudioDevice(st, "dev-test")

	if st.setSvc.String("device", "") != "dev-test" {
		t.Fatalf("设备设置未保存: %q", st.setSvc.String("device", ""))
	}
	if created == nil {
		t.Fatal("未以新设备重建输出流")
	}
	if gotOpts.Device != "dev-test" {
		t.Fatalf("新流设备=%q 应为 dev-test", gotOpts.Device)
	}
	if gotOpts.Latency != bufferLatency(512, 22050) {
		t.Fatalf("缓冲延迟=%v 应为 %v", gotOpts.Latency, bufferLatency(512, 22050))
	}
	if created.pos != 42*time.Second {
		t.Fatalf("新流应从 42s 续播，得 %v", created.pos)
	}
	if !created.gapless {
		t.Fatal("Gapless 默认开应传给新流")
	}
	if !oldStream.closed {
		t.Fatal("旧输出流未关闭")
	}
	if st.stream != created || st.streamTrackID != id {
		t.Fatal("state 未切到新流")
	}
}
