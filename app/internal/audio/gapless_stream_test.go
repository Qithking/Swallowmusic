package audio

import (
	"io"
	"sync/atomic"
	"testing"
	"time"
)

// seqDec 定长样本解码器：先输出 n 个 val，再返回 io.EOF。
type seqDec struct {
	val                float32
	left, sr, ch, bits int
	closed             atomic.Bool
}

func (d *seqDec) Read(p []float32) (int, error) {
	if d.left <= 0 {
		return 0, io.EOF
	}
	n := min(len(p), d.left)
	for i := 0; i < n; i++ {
		p[i] = d.val
	}
	d.left -= n
	return n, nil
}
func (d *seqDec) SampleRate() int { return d.sr }
func (d *seqDec) Channels() int   { return d.ch }
func (d *seqDec) BitDepth() int   { return d.bits }
func (d *seqDec) Duration() time.Duration {
	return time.Duration(d.left) * time.Second / time.Duration(max(1, d.sr))
}
func (d *seqDec) Seek(time.Duration) error { return nil }
func (d *seqDec) Close() error             { d.closed.Store(true); return nil }

// Gapless 回归（R06 ②）：当前曲 EOF 时无缝切到预取的下一曲解码器，样本连续无静音洞。
func TestStreamGaplessSwitchesWithoutGap(t *testing.T) {
	d1 := &seqDec{val: 1, left: 1000, sr: 8000, ch: 1, bits: 16}
	d2 := &seqDec{val: 2, left: 1000, sr: 8000, ch: 1, bits: 24}
	p := &StreamPlayer{dec: d1, ring: NewRing(8192), stop: make(chan struct{})}
	p.sr.Store(8000)
	p.ch.Store(1)
	p.bits.Store(16)
	p.playing.Store(true)
	p.SetGapless(true)
	var advanced atomic.Int32
	p.SetNext(d2, func() { advanced.Add(1) })
	go p.prefetch()
	defer p.Close()

	var got []float32
	buf := make([]float32, 300)
	deadline := time.Now().Add(2 * time.Second)
	for len(got) < 2000 && time.Now().Before(deadline) {
		n := p.ring.Read(buf)
		if n == 0 {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		got = append(got, buf[:n]...)
	}
	if len(got) < 2000 {
		t.Fatalf("样本不足：%d（Gapless 未续接）", len(got))
	}
	for i := 0; i < 1000; i++ {
		if got[i] != 1 {
			t.Fatalf("旧曲样本[%d]=%v 应为 1", i, got[i])
		}
	}
	for i := 1000; i < 2000; i++ {
		if got[i] != 2 {
			t.Fatalf("新曲样本[%d]=%v 应为 2（中间不得有静音洞）", i, got[i])
		}
	}
	if advanced.Load() != 1 {
		t.Fatalf("onAdvance 调用 %d 次应为 1", advanced.Load())
	}
	if p.BitDepth() != 24 {
		t.Fatalf("换轨后位深=%d 应为 24", p.BitDepth())
	}
	if !d1.closed.Load() {
		t.Fatal("旧解码器未关闭")
	}
}

// Gapless 关闭：EOF 后置 ended，不切下一曲（R06 ③ 普通衔接）。
func TestStreamGaplessOffNoAdvance(t *testing.T) {
	d1 := &seqDec{val: 1, left: 500, sr: 8000, ch: 1, bits: 16}
	d2 := &seqDec{val: 2, left: 500, sr: 8000, ch: 1, bits: 16}
	p := &StreamPlayer{dec: d1, ring: NewRing(4096), stop: make(chan struct{})}
	p.sr.Store(8000)
	p.ch.Store(1)
	p.playing.Store(true)
	p.SetGapless(false)
	var advanced atomic.Int32
	p.SetNext(d2, func() { advanced.Add(1) })
	go p.prefetch()
	defer p.Close()
	deadline := time.Now().Add(time.Second)
	for !p.ended.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !p.ended.Load() {
		t.Fatal("Gapless 关闭时应置 ended")
	}
	if advanced.Load() != 0 {
		t.Fatal("Gapless 关闭时不应切轨")
	}
	if d2.closed.Load() {
		t.Fatal("未使用的下一曲解码器应保持打开/由 ClearNext 关闭")
	}
}

// 采样率/声道不一致：不强行同流无缝（避免变速播放），丢弃预取返回 false。
func TestStreamGaplessMismatchRejected(t *testing.T) {
	d1 := &seqDec{val: 1, left: 100, sr: 8000, ch: 1, bits: 16}
	d2 := &seqDec{val: 2, left: 100, sr: 16000, ch: 1, bits: 16}
	p := &StreamPlayer{dec: d1, ring: NewRing(1024), stop: make(chan struct{})}
	p.sr.Store(8000)
	p.ch.Store(1)
	p.SetGapless(true)
	p.SetNext(d2, nil)
	if p.tryAdvance() {
		t.Fatal("采样率不一致不得无缝续接")
	}
	if !d2.closed.Load() {
		t.Fatal("被拒绝的预取解码器应关闭")
	}
	if p.SampleRate() != 8000 {
		t.Fatalf("采样率被破坏：%d", p.SampleRate())
	}
}
