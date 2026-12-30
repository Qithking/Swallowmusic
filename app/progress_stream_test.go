package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"swallowmusic/internal/audio"
)

// fakeStream 假流：Position 由测试控制（headless 无 PCM 输出，注入 streamSink）。
type fakeStream struct {
	pos     time.Duration
	gapless bool
	nextDec audio.Decoder
	cleared int
	closed  bool
	playing bool
}

func (f *fakeStream) Play() error                                 { f.playing = true; return nil }
func (f *fakeStream) Pause()                                      { f.playing = false }
func (f *fakeStream) Seek(d time.Duration) error                  { f.pos = d; return nil }
func (f *fakeStream) Position() time.Duration                     { return f.pos }
func (f *fakeStream) Ended() bool                                 { return false }
func (f *fakeStream) SetVolume(v float32)                         {}
func (f *fakeStream) SetMuted(m bool)                             {}
func (f *fakeStream) SampleRate() int                             { return 44100 }
func (f *fakeStream) Channels() int                               { return 2 }
func (f *fakeStream) BitDepth() int                               { return 16 }
func (f *fakeStream) SetGapless(on bool)                          { f.gapless = on }
func (f *fakeStream) SetNext(dec audio.Decoder, onAdvance func()) { f.nextDec = dec }
func (f *fakeStream) ClearNext()                                  { f.cleared++; f.nextDec = nil }
func (f *fakeStream) Close()                                      { f.closed = true }

// 进度回归测试（R03）：流位置推进而 ps.Position=0 时，syncFromPlayer 必须跟随流位置（真机进度恒 00:00 的锁定）。
func TestStreamProgressDrivesElapsed(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	if st.ps == nil {
		t.Fatal("ps 未初始化")
	}
	st.stream = &fakeStream{pos: 2400 * time.Millisecond}
	if p := st.ps.Position(); p != 0 {
		t.Fatalf("前提不成立：ps.Position=%v 应为 0", p)
	}
	st.syncFromPlayer()
	el := st.elapsed.Get()
	t.Logf("stream.Position=2.4s ps.Position=0 → st.elapsed=%v", el)
	if el < time.Second {
		t.Fatalf("elapsed=%v 被 ps 旧值覆盖", el)
	}
}

// 进度 seek 回归测试（R03 ②）：流模式下 seekTo 必须双写 stream 且 elapsed 跟随。
func TestStreamSeekDoubleWrite(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	fs := &fakeStream{}
	st.stream = fs
	st.total.Set(60 * time.Second)
	seekTo(st, 30*time.Second)
	if fs.pos != 30*time.Second {
		t.Fatalf("stream 未被 seek：pos=%v", fs.pos)
	}
	if el := st.elapsed.Get(); el < 29*time.Second {
		t.Fatalf("elapsed 未跟随 seek：%v", el)
	}
	// seekBy 基准应为流位置而非 ps（ps 恒 0 的流模式）
	seekBy(st, 10*time.Second)
	if fs.pos != 40*time.Second {
		t.Fatalf("seekBy 基准错误：stream.pos=%v 期望 40s", fs.pos)
	}
}
