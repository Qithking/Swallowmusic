package audio

import (
	"sync/atomic"
	"testing"
	"time"
)

// fakeSink 假输出流（audioSink seam）：帧数由测试推进，模拟输出落后于解码。
type fakeSink struct {
	frames   atomic.Int64
	started  atomic.Int32
	closed   atomic.Int32
	position atomic.Bool // true 后 Position 才有效（模拟未启动流）
}

func (f *fakeSink) Start() error { f.started.Add(1); f.position.Store(true); return nil }
func (f *fakeSink) Pause()       {}
func (f *fakeSink) Close()       { f.closed.Add(1) }
func (f *fakeSink) Position() (int64, time.Time) {
	if !f.position.Load() {
		return 0, time.Time{}
	}
	return f.frames.Load(), time.Time{}
}

// newBoundaryPlayer 手工装配（不起 prefetch）：dec=d1 已解码 framesPerOld 帧，
// baseF=oldStart → 边界 at = oldStart + framesPerOld。
func newBoundaryPlayer(ch, bits1, bits2 int) (*StreamPlayer, *fakeSink, *seqDec, *seqDec, int64) {
	d1 := &seqDec{val: 1, left: 0, sr: 8000, ch: ch, bits: bits1}
	d2 := &seqDec{val: 2, left: 0, sr: 8000, ch: ch, bits: bits2}
	p := &StreamPlayer{dec: d1, ring: NewRing(8192), stop: make(chan struct{})}
	p.sr.Store(8000)
	p.ch.Store(int64(ch))
	p.bits.Store(int64(bits1))
	p.SetGapless(true)
	out := &fakeSink{}
	_ = out.Start()
	p.out = out
	oldStart := int64(1000)
	framesPerOld := int64(1000)
	p.baseF.Store(oldStart)
	p.decoded.Store(framesPerOld * int64(ch))
	return p, out, d1, d2, oldStart + framesPerOld // 边界 at=2000
}

// 边界帧延迟回调（R06 ②）：换轨后回调必须等输出播到新曲起点帧才触发；
// 期间旧解码器保持打开（retired 可回滚），过边界后才关闭并提交帧基。
func TestStreamGaplessBoundaryDefersCallback(t *testing.T) {
	p, out, d1, d2, at := newBoundaryPlayer(1, 16, 24)
	var advanced atomic.Int32
	p.SetNext(d2, func() { advanced.Add(1) })

	if !p.tryAdvance() {
		t.Fatal("tryAdvance 应成功换轨")
	}
	if p.dec != d2 {
		t.Fatal("dec 应已切到下一曲解码器")
	}
	if !p.pendAdv.Load() {
		t.Fatal("pendAdv 应置位（等待边界）")
	}

	// 输出未到边界（1500 < 2000）：回调不得触发，旧解码器不得关闭
	out.frames.Store(at - 500)
	p.firePending()
	if advanced.Load() != 0 {
		t.Fatalf("边界未到回调触发 %d 次应为 0（界面提前跳曲）", advanced.Load())
	}
	if d1.closed.Load() {
		t.Fatal("边界未到旧解码器不得关闭（Seek 需回滚复用）")
	}
	if p.baseF.Load() != 1000 {
		t.Fatalf("帧基提前提交：%d", p.baseF.Load())
	}

	// 输出过边界（2100 ≥ 2000）：回调触发一次，旧解码器关闭，帧基=边界
	out.frames.Store(at + 100)
	p.firePending()
	if advanced.Load() != 1 {
		t.Fatalf("过边界回调触发 %d 次应为 1", advanced.Load())
	}
	if !d1.closed.Load() {
		t.Fatal("过边界后旧解码器应关闭")
	}
	if p.baseF.Load() != at {
		t.Fatalf("帧基=%d 应为边界 %d", p.baseF.Load(), at)
	}
	if p.pendAdv.Load() {
		t.Fatal("pendAdv 应复位")
	}
	// 帧基正确性：Position 应从新曲起点起算（2100-2000=100 帧 @8k = 12.5ms）
	if pos := p.Position(); pos != 12500*time.Microsecond {
		t.Fatalf("Position=%v 应为 12.5ms", pos)
	}
	// 幂等：再次 firePending 不重复回调
	p.firePending()
	if advanced.Load() != 1 {
		t.Fatalf("重复 firePending 回调变 %d 次应为 1", advanced.Load())
	}
}

// Seek 回滚（R03/R06 交界）：边界未到前 Seek 必须撤回预取换轨，回退到旧曲
// 且旧解码器**仍可用**（未被 tryAdvance 提前关闭——历史缺陷点）。
func TestStreamGaplessSeekRollbackKeepsOldDecoderAlive(t *testing.T) {
	p, out, d1, d2, at := newBoundaryPlayer(2, 16, 24)
	var advanced atomic.Int32
	p.SetNext(d2, func() { advanced.Add(1) })

	if !p.tryAdvance() {
		t.Fatal("tryAdvance 应成功换轨")
	}
	out.frames.Store(at - 800) // 未到边界

	// Seek 触发回滚
	if err := p.Seek(500 * time.Millisecond); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if advanced.Load() != 0 {
		t.Fatal("回滚后换曲回调不得触发")
	}
	if p.pendAdv.Load() {
		t.Fatal("pendAdv 应复位")
	}
	if p.dec != d1 {
		t.Fatal("dec 应回退到旧曲解码器")
	}
	if d1.closed.Load() {
		t.Fatal("回滚后的旧解码器必须未关闭（复活已关闭解码器 = 历史缺陷回归）")
	}
	if !d2.closed.Load() {
		t.Fatal("被撤回的下一曲解码器应关闭")
	}
	if p.BitDepth() != 16 {
		t.Fatalf("位深应回滚为源 16，得 %d", p.BitDepth())
	}
	if p.ended.Load() {
		t.Fatal("ended 应清除（旧曲可续读）")
	}
	// 帧基/目标位置按 Seek 重设：baseF=输出当前帧，baseD=500ms
	if p.baseD.Load() != 500 {
		t.Fatalf("baseD=%d 应为 500", p.baseD.Load())
	}
	if p.baseF.Load() != at-800 {
		t.Fatalf("baseF=%d 应为 Seek 时输出帧 %d", p.baseF.Load(), at-800)
	}
	// 回滚后 seek 请求应由 consumeSeek 消费到（dec=d1）
	if p.seekPend.Load() {
		t.Fatal("consumeSeek 应已消费 seek 请求")
	}
}

// 过边界后不再回滚：回调已触发时 Seek 只影响新曲（rollbackPending 返回 false）。
func TestStreamGaplessNoRollbackAfterBoundary(t *testing.T) {
	p, out, d1, _, at := newBoundaryPlayer(1, 16, 16)
	var advanced atomic.Int32
	d2 := &seqDec{val: 2, left: 0, sr: 8000, ch: 1, bits: 16}
	p.SetNext(d2, func() { advanced.Add(1) })
	if !p.tryAdvance() {
		t.Fatal("tryAdvance 应成功")
	}
	out.frames.Store(at + 10)
	p.firePending()
	if advanced.Load() != 1 || !d1.closed.Load() {
		t.Fatal("过边界应已回调并关闭旧解码器")
	}
	if p.rollbackPending() {
		t.Fatal("无待发换轨时 rollbackPending 应返回 false")
	}
	if p.dec != d2 {
		t.Fatal("dec 应保持新曲")
	}
}
