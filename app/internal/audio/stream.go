package audio

import (
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// StreamPlayer 流式播放：Decoder → 环形缓冲 → NSGo audio.Output（方案 A，R03/R06）。
// 预取 goroutine 写 ring，音频线程 render 读，互不阻塞。
type StreamPlayer struct {
	dec  Decoder
	ring *Ring
	out  *core.AudioOutput

	stop     chan struct{}
	stopOnce sync.Once
	playing  atomic.Bool
	ended    atomic.Bool
	volume   atomic.Uint32 // float32 位（0..1）
	muted    atomic.Bool
	baseF    atomic.Int64 // Seek 时的输出帧基，Position 从其差值算
	baseD    atomic.Int64 // Seek 目标毫秒，Position = baseD + 差值
	seekMs   atomic.Int64 // seek 请求（毫秒），由 prefetch 协程消费执行
	seekPend atomic.Bool
}

// NewStreamPlayer 建流式播放器并启动预取。
func NewStreamPlayer(cx *core.Scope, dec Decoder) (*StreamPlayer, error) {
	p := &StreamPlayer{
		dec:  dec,
		ring: NewRing(dec.SampleRate()*dec.Channels()*2 + 1), // ~2s
		stop: make(chan struct{}),
	}
	out, err := cx.NewAudioOutput(core.AudioOutputConfig{
		SampleRate: dec.SampleRate(),
		Channels:   dec.Channels(),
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
	return n
}

// SetVolume 设音量 0..1（R03 ③）。
func (p *StreamPlayer) SetVolume(v float32) {
	p.volume.Store(math.Float32bits(v))
}

// SetMuted 静音（R03）。
func (p *StreamPlayer) SetMuted(m bool) { p.muted.Store(m) }

// prefetch 后台：解码→写 ring，带背压；解码结束置 ended。
func (p *StreamPlayer) prefetch() {
	tmp := make([]float32, 4096)
	half := len(p.ring.buf) / 2
	for {
		select {
		case <-p.stop:
			return
		default:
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
		n, err := p.dec.Read(tmp)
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
		if err == io.EOF {
			p.ended.Store(true) // 不退出：Seek 回退后无缝续读（ended 由 Seek 清零）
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
	return p.out.Start()
}

// Pause 暂停。
func (p *StreamPlayer) Pause() {
	p.playing.Store(false)
	p.out.Pause()
}

// Seek 跳转（重置缓冲 + 定位解码器）。
// Seek 清空缓冲并登记请求；真正的 dec.Seek 由 prefetch 协程串行执行
// （避免与 dec.Read 数据竞争，SPSC 约定不破）。
func (p *StreamPlayer) Seek(d time.Duration) error {
	p.ring.Reset()
	p.ended.Store(false)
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

// consumeSeek 若有待处理 seek 请求则对解码器执行（单一解码器触点）。
func (p *StreamPlayer) consumeSeek() {
	if !p.seekPend.CompareAndSwap(true, false) {
		return
	}
	_ = p.dec.Seek(time.Duration(p.seekMs.Load()) * time.Millisecond)
}

// Ended 解码是否到末尾。
func (p *StreamPlayer) Ended() bool { return p.ended.Load() && p.ring.Available() == 0 }

// Position 已播放位置（取输出流帧数）。
func (p *StreamPlayer) Position() time.Duration {
	if p.out == nil { // 单测注入（无真实输出）：直接给 seek 目标位置
		return time.Duration(p.baseD.Load()) * time.Millisecond
	}
	frames, _ := p.out.Position()
	sr := p.dec.SampleRate()
	if sr == 0 {
		return 0
	}
	delta := time.Duration(max(0, frames-p.baseF.Load())) * time.Second / time.Duration(sr)
	return time.Duration(p.baseD.Load())*time.Millisecond + delta
}

// Close 停止预取并释放输出。
func (p *StreamPlayer) Close() {
	p.stopOnce.Do(func() { close(p.stop) })
	p.out.Close()
}
