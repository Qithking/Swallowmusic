package audio

import "sync/atomic"

// Ring 单生产者/单消费者 float32 环形缓冲：预取 goroutine 写、音频线程读，无锁。
// 容量取 2 的幂以便位掩码取模。
type Ring struct {
	buf        []float32
	mask       uint64
	head, tail atomic.Uint64
}

// NewRing 建容量≥capacity 的环形缓冲。
func NewRing(capacity int) *Ring {
	n := uint64(1)
	for n < uint64(capacity) {
		n <<= 1
	}
	return &Ring{buf: make([]float32, n), mask: n - 1}
}

// Write 追加样本（生产者）；返回实际写入数（空间不足则部分写）。
func (r *Ring) Write(p []float32) int {
	h, t := r.head.Load(), r.tail.Load()
	avail := uint64(len(r.buf)) - (h - t)
	n := uint64(len(p))
	if n > avail {
		n = avail
	}
	for i := uint64(0); i < n; i++ {
		r.buf[(h+i)&r.mask] = p[i]
	}
	r.head.Store(h + n)
	return int(n)
}

// Read 消费样本（音频线程）；返回实际读取数（不足则部分读，空返回 0）。
func (r *Ring) Read(p []float32) int {
	t, h := r.tail.Load(), r.head.Load()
	avail := h - t
	n := uint64(len(p))
	if n > avail {
		n = avail
	}
	for i := uint64(0); i < n; i++ {
		p[i] = r.buf[(t+i)&r.mask]
	}
	r.tail.Store(t + n)
	return int(n)
}

// Available 当前可读样本数。
func (r *Ring) Available() int { return int(r.head.Load() - r.tail.Load()) }

// Reset 清空（seek/换曲时）。
func (r *Ring) Reset() {
	r.head.Store(0)
	r.tail.Store(0)
}
