package audio

import (
	"io"
	"sync"
	"testing"
	"time"
)

// seekTestDec 记录 Seek/Read 调用序（验证单一触点与请求消费）。
type seekTestDec struct {
	mu     sync.Mutex
	seeks  []time.Duration
	reads  int
	sample int
}

func (d *seekTestDec) Read(p []float32) (int, error) {
	d.mu.Lock()
	d.reads++
	d.mu.Unlock()
	for i := range p {
		p[i] = 0.5
	}
	return len(p), nil
}
func (d *seekTestDec) SampleRate() int         { return 8000 }
func (d *seekTestDec) Channels() int           { return 1 }
func (d *seekTestDec) BitDepth() int           { return 16 }
func (d *seekTestDec) Duration() time.Duration { return time.Minute }
func (d *seekTestDec) Seek(t time.Duration) error {
	d.mu.Lock()
	d.seeks = append(d.seeks, t)
	d.mu.Unlock()
	return nil
}
func (d *seekTestDec) Close() error { return nil }

var _ Decoder = (*seekTestDec)(nil)
var _ = io.EOF

// Seek 请求槽语义：调用后 dec.Seek 恰好执行一次、baseD 立即可见。
func TestStreamSeekRequestSlot(t *testing.T) {
	dec := &seekTestDec{}
	p := &StreamPlayer{
		dec:  dec,
		ring: NewRing(8000 * 2),
		stop: make(chan struct{}),
	}
	if err := p.Seek(1250 * time.Millisecond); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if got := dec.seeks; len(got) != 1 || got[0] != 1250*time.Millisecond {
		t.Fatalf("dec.Seek 未按请求执行: %v", got)
	}
	if pos := p.Position(); pos != 1250*time.Millisecond {
		t.Fatalf("seek 后 Position=%v 应为 1.25s（baseD 即时生效）", pos)
	}
	// 回退 seek 同样工作（EOF 后继续读由 prefetch 循环负责，此处验证请求层）
	if err := p.Seek(300 * time.Millisecond); err != nil {
		t.Fatalf("Seek back: %v", err)
	}
	if got := dec.seeks; len(got) != 2 || got[1] != 300*time.Millisecond {
		t.Fatalf("回跳未执行: %v", got)
	}
}
