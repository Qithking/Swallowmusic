package appcore

import (
	"fmt"
	"github.com/nsgo-dev/nsgo/core"
	"os"
	"swallowmusic/internal/audio"
	"swallowmusic/internal/storage"
	"time"
)

// streamSink 是 UI 层用到的流播放能力集（*audio.StreamPlayer 实现）。headless 测试无 PCM 输出，用假流注入此接口测进度链路。
type streamSink interface {
	Play() error
	Pause()
	Seek(d time.Duration) error
	Position() time.Duration
	Ended() bool
	SetVolume(v float32)
	SetMuted(m bool)
	SampleRate() int
	Channels() int
	BitDepth() int
	SetGapless(bool)
	SetNext(dec audio.Decoder, onAdvance func())
	ClearNext()
	Close()
}

// openStream 建流式输出（测试可替换以注入假流验证设备切换/缓冲等参数）。
var openStream = func(cx *core.Scope, dec audio.Decoder, opts audio.StreamOptions) (streamSink, error) {
	return audio.NewStreamPlayerWith(cx, dec, opts)
}

// startStream 为真实音频文件建流式播放器并出流；无文件（demo 虚拟路径）则回退假时钟。
func (st *state) startStream(t storage.Track) {
	st.startStreamAt(t, 0)
}

// startStreamAt 从指定进度起流（R07 ③ 设备切换续播 / 恢复进度）。
func (st *state) startStreamAt(t storage.Track, pos time.Duration) {
	st.stopStream()
	if st.scope == nil {
		return
	}
	if _, err := os.Stat(t.Path); err != nil {
		return // demo 曲目无真实文件，不建流
	}
	dec, err := audio.Open(t.Path)
	if err != nil {
		return
	}
	var opts audio.StreamOptions
	if st.setSvc != nil {
		opts.Device = st.setSvc.String("device", "")
		opts.Latency = bufferLatency(st.setSvc.Int("buffer", 512), dec.SampleRate())
	}
	// 输出流必须归 app 根作用域所有：从行/按钮回调里起播时，避免被切 tab、分离窗口时的视图作用域销毁连带关闭。
	var sp streamSink
	open := func() {
		st.scope.Run(func() { sp, err = openStream(st.scope, dec, opts) })
	}
	open()
	if err != nil && opts.Device != "" {
		// 记忆的设备已不可用（拔出/改名）：回退系统默认设备重建（R07 ②）
		opts.Device = ""
		open()
		if err == nil && st.setSvc != nil {
			st.saveSetting("device", "")
		}
	}
	if err != nil {
		_ = dec.Close()
		return
	}
	st.stream = sp
	st.streamTrackID = t.ID
	st.preloadNextID = 0
	sp.SetGapless(st.gaplessOn())
	sp.SetVolume(float32(st.ps.Volume()) / 100)
	sp.SetMuted(st.ps.Muted())
	if pos > 0 {
		_ = sp.Seek(pos)
		_ = st.ps.Seek(pos)
	}
	if st.playing.GetUntracked() {
		_ = sp.Play()
	}
	st.updateBitInfo(dec.SampleRate(), dec.BitDepth(), dec.Channels())
	st.ensureGaplessNext()
}

// stopStream 关闭当前流。
func (st *state) stopStream() {
	if st.stream != nil {
		st.stream.Close()
		st.stream = nil
		st.streamTrackID = 0
	}
	st.preloadNextID = 0
}

// gaplessOn 读 Gapless 开关（默认开，R06 ②）。
func (st *state) gaplessOn() bool {
	return st.setSvc == nil || st.setSvc.Bool("gapless", true)
}

// bufferLatency 把缓冲帧数换算成输出延迟提示（R07 ③）。
func bufferLatency(frames, sampleRate int) time.Duration {
	if frames <= 0 || sampleRate <= 0 {
		return 0
	}
	return time.Duration(frames) * time.Second / time.Duration(sampleRate)
}

// updateBitInfo 更新设置·音频组显示的输出协商值（R06 ①）。
func (st *state) updateBitInfo(sr, bits, ch int) {
	if st.bitInfo == nil {
		return
	}
	if sr <= 0 {
		st.bitInfo.Set("未输出")
		return
	}
	bp := "bit-perfect 开"
	if st.setSvc != nil && !st.setSvc.Bool("bitPerfect", true) {
		bp = "bit-perfect 关"
	}
	st.bitInfo.Set(fmt.Sprintf("源 %d Hz / %d bit / %d 声道 → 输出 %d Hz / Float32 / %d 声道（%s）", sr, bits, ch, sr, ch, bp))
}

// clearPreload 丢弃尚未使用的 Gapless 下一曲预取。
func (st *state) clearPreload() {
	if st.stream != nil {
		st.stream.ClearNext()
	}
	st.preloadNextID = 0
}

// ensureGaplessNext Gapless 预取：当前曲目播放中预开下一曲解码器喂同一输出流（R06 ②）。采样率/声道不一致时无法同流无缝，留给到点后的普通切歌。
func (st *state) ensureGaplessNext() {
	if st.ps == nil || st.stream == nil || st.preloadNextID != 0 || !st.gaplessOn() {
		return
	}
	if !st.ps.Playing() {
		return
	}
	next, ok := st.ps.PeekNext()
	if !ok || next.Path == "" {
		return
	}
	if _, err := os.Stat(next.Path); err != nil {
		return
	}
	dec, err := audio.Open(next.Path)
	if err != nil {
		return
	}
	if dec.SampleRate() != st.stream.SampleRate() || dec.Channels() != st.stream.Channels() {
		_ = dec.Close()
		return
	}
	nextID := next.ID
	st.preloadNextID = nextID
	st.stream.SetNext(dec, func() { st.onGaplessAdvance(nextID) })
}

// onGaplessAdvance Gapless 无缝切轨回调（预取协程）→ 主线程同步内核与界面，不重建输出流。
func (st *state) onGaplessAdvance(id int64) {
	if st.scope == nil {
		return
	}
	st.scope.Post(func() {
		if st.ps == nil || st.stream == nil || st.preloadNextID != id {
			return
		}
		_ = st.ps.Next()
		if t, ok := st.ps.Current(); ok && t.ID == id {
			st.streamTrackID = id // 流已无缝进入下一曲，阻止 syncFromPlayer 重建流
			st.updateBitInfo(st.stream.SampleRate(), st.stream.BitDepth(), st.stream.Channels())
		}
		st.preloadNextID = 0
		st.elapsed.Set(0)
		st.syncFromPlayer()
		st.ensureGaplessNext()
		publishNowPlaying(st.scope, st)
	})
}

// switchAudioDevice 切换输出设备并从原进度续播（R07 ③）。
func switchAudioDevice(st *state, id string) {
	if st.setSvc != nil {
		st.saveSetting("device", id)
	}
	if st.scope != nil {
		_ = audio.Switch(st.scope, id)
	}
	if st.ps == nil || st.stream == nil {
		return
	}
	t, ok := st.ps.Current()
	if !ok || st.streamTrackID != t.ID {
		return
	}
	pos := seekPos(st)
	st.startStreamAt(t, pos)
}
