package audio

import (
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// StreamOptions 输出流参数（R07 设备/缓冲、R06 bit-perfect 协商）。
type StreamOptions struct {
	Device  string        // 输出设备 ID，空 = 系统默认
	Latency time.Duration // 缓冲时长提示（由设置缓冲帧数换算）
}

// audioSink StreamPlayer 用到的输出流能力集（接口化便于 headless 注入假流；
// *core.AudioOutput 原生实现。4-D.5 边界帧回调/回滚回归依赖此 seam，同 4-D.8 streamSink 思路）。
type audioSink interface {
	Start() error
	Pause()
	Close()
	Position() (int64, time.Time)
}

// StreamPlayer 流式播放：Decoder → 环形缓冲 → NSGo audio.Output（方案 A，R03/R06）。
// 预取 goroutine 写 ring，音频线程 render 读，互不阻塞。
type StreamPlayer struct {
	decMu sync.Mutex // 保护 dec：prefetch 读、Seek 定位、gapless 换轨串行
	dec   Decoder
	ring  *Ring
	out   audioSink // *core.AudioOutput；接口化便于 headless 注入假流（4-D.5 seam）

	stop     chan struct{}
	stopOnce sync.Once
	playing  atomic.Bool
	ended    atomic.Bool
	volume   atomic.Uint32 // float32 位（0..1）
	muted    atomic.Bool
	baseF    atomic.Int64 // Seek 时的输出帧基，Position 从其差值算
	baseD    atomic.Int64 // Seek 目标毫秒，Position = baseD + 差值
	decoded  atomic.Int64 // 当前解码器已写入 ring 的帧数（gapless 换轨基准）
	seekMs   atomic.Int64 // seek 请求（毫秒），由 prefetch 协程消费执行
	seekPend atomic.Bool

	sr   atomic.Int64 // 当前解码器采样率
	ch   atomic.Int64 // 当前解码器声道数
	bits atomic.Int64 // 当前源位深

	gapless   atomic.Bool // R06 ②：Gapless 开关
	nextMu    sync.Mutex
	next      Decoder
	onAdvance func() // 无缝切到下一曲时回调（预取协程触发，调用方自行切回主线程）

	// 无缝换轨的“输出边界”延迟：预取已切到下一曲解码器，但换题/换曲回调
	// 等输出播到新曲起点帧才触发，避免界面提前 1~2s 跳曲。
	advMu       sync.Mutex
	pendCb      func()
	pendAt      int64
	retired     Decoder // 已解码完但尚未播到边界的前一曲（Seek 回退用）
	retiredBits int64
	pendAdv     atomic.Bool
}

// newAudioOutput 让输出流归属调用方传入的长期作用域，而非当前运行中的临时事件/视图 owner。
func newAudioOutput(cx *core.Scope, conf core.AudioOutputConfig) (*core.AudioOutput, error) {
	var out *core.AudioOutput
	var err error
	cx.Run(func() { out, err = cx.NewAudioOutput(conf) })
	return out, err
}

// NewStreamPlayer 建流式播放器并启动预取（默认输出设备/无缓冲提示）。
func NewStreamPlayer(cx *core.Scope, dec Decoder) (*StreamPlayer, error) {
	return NewStreamPlayerWith(cx, dec, StreamOptions{})
}

// NewStreamPlayerWith 按输出参数建流式播放器。
func NewStreamPlayerWith(cx *core.Scope, dec Decoder, opts StreamOptions) (*StreamPlayer, error) {
	p := &StreamPlayer{
		dec:  dec,
		ring: NewRing(dec.SampleRate()*dec.Channels()*2 + 1), // ~2s
		stop: make(chan struct{}),
	}
	p.sr.Store(int64(dec.SampleRate()))
	p.ch.Store(int64(dec.Channels()))
	p.bits.Store(int64(dec.BitDepth()))
	out, err := newAudioOutput(cx, core.AudioOutputConfig{
		SampleRate: dec.SampleRate(),
		Channels:   dec.Channels(),
		Latency:    opts.Latency,
		Device:     opts.Device,
		Render:     p.render,
	})
	if err != nil {
		return nil, err
	}
	p.out = out
	p.volume.Store(math.Float32bits(1))
	go p.prefetch()
	return p, nil
}

// render 音频线程回调：播放中从 ring 取样本，不足补静音（返回写入帧数）。
func (p *StreamPlayer) render(buf []float32) int {
	if !p.playing.Load() {
		return 0
	}
	n := p.ring.Read(buf)
	if n > 0 {
		v := math.Float32frombits(p.volume.Load())
		if p.muted.Load() {
			v = 0
		}
		if v != 1 {
			for i := 0; i < n; i++ {
				buf[i] *= v
			}
		}
	}
	return n / max(1, p.Channels())
}

// SetVolume 设音量滑条位置 0..1（R03 ③）。滑条值经平方听觉曲线换算为输出增益：
// 线性幅度在低滑条值下响度衰减不足（20% 仍有 −14dB，比常见播放器同位置明显更响），
// 平方曲线 20% → 0.04 ≈ −28dB，与其他应用口径一致；0 与 1 端点不变。
func (p *StreamPlayer) SetVolume(v float32) {
	p.volume.Store(math.Float32bits(gainFromSlider(v)))
}

// gainFromSlider 滑条位置 → 幅度增益（平方曲线，钳制 0..1）。
func gainFromSlider(v float32) float32 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v * v
}

// SetMuted 静音（R03）。
func (p *StreamPlayer) SetMuted(m bool) { p.muted.Store(m) }

// SampleRate 当前解码器采样率。
func (p *StreamPlayer) SampleRate() int { return int(p.sr.Load()) }

// Channels 当前解码器声道数。
func (p *StreamPlayer) Channels() int { return int(p.ch.Load()) }

// BitDepth 当前源位深。
func (p *StreamPlayer) BitDepth() int { return int(p.bits.Load()) }

// SetGapless 开/关 Gapless（R06 ②）。
func (p *StreamPlayer) SetGapless(on bool) { p.gapless.Store(on) }

// SetNext 预置下一曲解码器与无缝切换回调；替换旧的未用预取。
func (p *StreamPlayer) SetNext(dec Decoder, onAdvance func()) {
	p.nextMu.Lock()
	old := p.next
	p.next, p.onAdvance = dec, onAdvance
	p.nextMu.Unlock()
	if old != nil && old != dec {
		_ = old.Close()
	}
}

// ClearNext 丢弃尚未使用的预取解码器（关闭 Gapless / 手动切歌）。
func (p *StreamPlayer) ClearNext() {
	p.nextMu.Lock()
	old := p.next
	p.next, p.onAdvance = nil, nil
	p.nextMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
}

func (p *StreamPlayer) takeNext() (Decoder, func()) {
	p.nextMu.Lock()
	dec, cb := p.next, p.onAdvance
	p.next, p.onAdvance = nil, nil
	p.nextMu.Unlock()
	return dec, cb
}

// tryAdvance Gapless：当前曲解到 EOF 时无缝切到预取的下一曲解码器。
// 要求同采样率/声道（同一输出流）；不满足则丢弃预取并走普通衔接。
func (p *StreamPlayer) tryAdvance() bool {
	if !p.gapless.Load() {
		return false
	}
	dec, cb := p.takeNext()
	if dec == nil {
		return false
	}
	if dec.SampleRate() != p.SampleRate() || dec.Channels() != p.Channels() {
		_ = dec.Close()
		return false
	}
	p.decMu.Lock()
	old := p.dec
	p.dec = dec
	p.decMu.Unlock()
	ch := max(1, p.Channels())
	frames := p.decoded.Swap(0) / int64(ch)
	oldBits := p.bits.Load()
	p.sr.Store(int64(dec.SampleRate()))
	p.ch.Store(int64(dec.Channels()))
	p.bits.Store(int64(dec.BitDepth()))
	// 新曲起点帧基 = 旧曲起点 + 旧曲已解码帧数（ring 中旧曲尾帧仍会先播完）
	at := p.baseF.Load() + frames
	p.ended.Store(false)
	if p.out == nil {
		if old != nil && old != dec {
			_ = old.Close()
		}
		p.baseF.Store(at)
		p.baseD.Store(0)
		if cb != nil {
			cb()
		}
		return true
	}
	// 有真实输出流：old 不在此关闭——它转入 retired，关闭点 = firePending（输出播过
	// 边界帧）。否则 ring 里旧曲尾帧若需回滚（rollbackPending），解码器已死。
	p.advMu.Lock()
	if p.retired != nil {
		_ = p.retired.Close() // 极短曲连续换轨的兜底
	}
	p.retired, p.retiredBits = old, oldBits
	p.pendCb, p.pendAt = cb, at
	p.advMu.Unlock()
	p.pendAdv.Store(true)
	return true
}

// firePending 输出播到新曲起点帧时提交基址并触发换曲回调（预取协程循环调用）。
func (p *StreamPlayer) firePending() {
	if !p.pendAdv.Load() {
		return
	}
	if p.out != nil {
		p.advMu.Lock()
		tooEarly := p.pendAt == 0
		at := p.pendAt
		p.advMu.Unlock()
		f, _ := p.out.Position()
		if !tooEarly && f < at {
			return
		}
	}
	p.advMu.Lock()
	cb := p.pendCb
	at := p.pendAt
	old := p.retired
	p.pendCb, p.retired, p.pendAt = nil, nil, 0
	p.advMu.Unlock()
	p.pendAdv.Store(false)
	if at > 0 {
		p.baseF.Store(at)
		p.baseD.Store(0)
	}
	if old != nil {
		_ = old.Close()
	}
	if cb != nil {
		cb()
	}
}

// rollbackPending 输出尚未到边界时 Seek：丢弃已换入但未播的下一曲，回退到前一曲解码器。
func (p *StreamPlayer) rollbackPending() bool {
	if !p.pendAdv.CompareAndSwap(true, false) {
		return false
	}
	p.advMu.Lock()
	old := p.retired
	oldBits := p.retiredBits
	p.pendCb, p.retired, p.pendAt = nil, nil, 0
	p.advMu.Unlock()
	if old == nil {
		return false
	}
	p.decMu.Lock()
	nxt := p.dec
	p.dec = old
	p.decMu.Unlock()
	if nxt != nil && nxt != old {
		_ = nxt.Close()
	}
	p.bits.Store(oldBits)
	p.ended.Store(false)
	return true
}

// prefetch 后台：解码→写 ring，带背压；解码结束置 ended（Gapless 时先尝试无缝续接）。
func (p *StreamPlayer) prefetch() {
	tmp := make([]float32, 4096)
	half := len(p.ring.buf) / 2
	for {
		select {
		case <-p.stop:
			return
		default:
		}
		if p.ended.Load() && p.tryAdvance() {
			// 下一曲解码器已在 EOF 后到齐，立即续读
		}
		if p.pendAdv.Load() {
			p.firePending()
		}
		p.consumeSeek()
		if !p.playing.Load() {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if p.ring.Available() > half {
			time.Sleep(10 * time.Millisecond)
			continue // 背压：缓冲过半则等音频线程消费
		}
		p.decMu.Lock()
		n, err := p.dec.Read(tmp)
		p.decMu.Unlock()
		for off := 0; off < n; {
			w := p.ring.Write(tmp[off:n])
			off += w
			if w == 0 {
				select {
				case <-p.stop:
					return
				case <-time.After(5 * time.Millisecond):
				}
			}
		}
		if n > 0 {
			p.decoded.Add(int64(n / max(1, p.Channels())))
		}
		if err == io.EOF {
			if p.tryAdvance() {
				continue
			}
			p.ended.Store(true) // 不退出：Seek 回退/后续预取可继续
			time.Sleep(30 * time.Millisecond)
			continue
		}
		if err != nil {
			return
		}
	}
}

// Play 开始/继续。
func (p *StreamPlayer) Play() error {
	p.playing.Store(true)
	if p.out == nil {
		return nil
	}
	return p.out.Start()
}

// Pause 暂停。
func (p *StreamPlayer) Pause() {
	p.playing.Store(false)
	if p.out != nil {
		p.out.Pause()
	}
}

// Seek 跳转（重置缓冲 + 定位解码器）。
// Seek 清空缓冲并登记请求；真正的 dec.Seek 由 consumeSeek 执行（decMu 串行保护）。
func (p *StreamPlayer) Seek(d time.Duration) error {
	p.rollbackPending() // 未到边界的预取换轨撤回，避免 Seek 落在下一曲解码器
	p.ring.Reset()
	p.ended.Store(false)
	p.decoded.Store(0)
	if p.out != nil {
		if f, _ := p.out.Position(); f >= 0 {
			p.baseF.Store(f)
		}
	}
	p.baseD.Store(d.Milliseconds())
	p.seekMs.Store(d.Milliseconds())
	p.seekPend.Store(true)
	p.consumeSeek() // 暂停/未起协程时也可即时生效（幂等）
	return nil
}

// consumeSeek 若有待处理 seek 请求则对解码器执行。
func (p *StreamPlayer) consumeSeek() {
	if !p.seekPend.CompareAndSwap(true, false) {
		return
	}
	p.decMu.Lock()
	_ = p.dec.Seek(time.Duration(p.seekMs.Load()) * time.Millisecond)
	p.decMu.Unlock()
}

// Ended 解码是否到末尾。
func (p *StreamPlayer) Ended() bool { return p.ended.Load() && p.ring.Available() == 0 }

// Position 已播放位置（取输出流帧数）。
func (p *StreamPlayer) Position() time.Duration {
	if p.out == nil { // 单测注入（无真实输出）：直接给 seek 目标位置
		return time.Duration(p.baseD.Load()) * time.Millisecond
	}
	frames, _ := p.out.Position()
	sr := p.SampleRate()
	if sr == 0 && p.dec != nil { // 单测直接构造 StreamPlayer（未经 NewStreamPlayerWith）
		p.decMu.Lock()
		sr = p.dec.SampleRate()
		p.decMu.Unlock()
	}
	if sr == 0 {
		return 0
	}
	delta := time.Duration(max(0, frames-p.baseF.Load())) * time.Second / time.Duration(sr)
	return time.Duration(p.baseD.Load())*time.Millisecond + delta
}

// Close 停止预取并释放输出。
func (p *StreamPlayer) Close() {
	p.stopOnce.Do(func() { close(p.stop) })
	p.ClearNext()
	p.advMu.Lock()
	old := p.retired
	p.retired = nil
	p.advMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	p.decMu.Lock()
	if p.dec != nil && p.dec != old {
		_ = p.dec.Close()
	}
	p.decMu.Unlock()
	if p.out != nil {
		p.out.Close()
	}
}
