package audio

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

// Seek 可用性回归测试（R03②/R08）：全格式真样本 seek 后必须能继续出样本。
func TestSeekEachFormat(t *testing.T) {
	for _, p := range []string{
		"/tmp/swallow-test/雪线.mp3",
		"/tmp/swallow-test/夜航.flac",
		"/tmp/swallow-test/松林.opus",
		"/tmp/swallow-test/潮汐.m4a",
		"/tmp/swallow-test/潮汐.ogg",
		"/tmp/swallow-test/夜航.aiff",
	} {
		t.Run(filepath.Base(p), func(t *testing.T) {
			dec, err := Open(p)
			if err != nil {
				t.Skipf("无样本/打不开: %v", err)
			}
			defer dec.Close()
			if err := dec.Seek(1 * time.Second); err != nil {
				t.Fatalf("Seek 失败: %v", err)
			}
			buf := make([]float32, dec.Channels()*2048)
			n, err := dec.Read(buf)
			if err != nil && n == 0 {
				t.Fatalf("seek 后无数据: %v", err)
			}
			var sum float32
			for _, v := range buf[:n] {
				if v < 0 {
					v = -v
				}
				sum += v
			}
			t.Logf("ok n=%d peak≈%.4f", n, sum/max(1, float32(n)))
		})
	}
}

// Seek 精度回归测试（R03②）：落点与参考流对齐（容 ±1 帧滑窗）。
func TestSeekAccuracy(t *testing.T) {
	for _, c := range []struct {
		path string
		sec  float64
	}{
		{"/tmp/swallow-test/雪线.mp3", 1.0},
		{"/tmp/swallow-test/夜航.flac", 1.0},
		{"/tmp/swallow-test/松林.opus", 1.0},
		{"/tmp/swallow-test/潮汐.m4a", 1.0},
		{"/tmp/swallow-test/潮汐.ogg", 1.0},
		{"/tmp/swallow-test/夜航.aiff", 1.0},
	} {
		t.Run(filepath.Base(c.path), func(t *testing.T) {
			ref, err := Open(c.path)
			if err != nil {
				t.Skipf("打不开: %v", err)
			}
			defer ref.Close()
			sr, ch := ref.SampleRate(), max(1, ref.Channels())
			want := int(c.sec*float64(sr)) * ch
			skip := make([]float32, 4096*ch)
			var acc []float32
			for len(acc) < want+ch {
				n, err := ref.Read(skip)
				acc = append(acc, skip[:n]...)
				if err != nil {
					t.Skipf("参考解码不足: %v", err)
				}
			}
			ref.Close()

			d, err := Open(c.path)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer d.Close()
			if err := d.Seek(time.Duration(c.sec * float64(time.Second))); err != nil {
				t.Fatalf("Seek: %v", err)
			}
			buf := make([]float32, ch*64)
			n, err := d.Read(buf)
			if n < ch {
				t.Fatalf("seek 后读不到样本: n=%d err=%v", n, err)
			}
			// ±1 帧容差滑窗：找最小平均差
			best := math.MaxFloat64
			bestOff := 0
			for off := -1024; off <= 1024; off += ch {
				idx := want + off*ch
				if idx < 0 || idx+n > len(acc) {
					continue
				}
				sum := 0.0
				for i := 0; i < n; i++ {
					sum += math.Abs(float64(buf[i] - acc[idx+i]))
				}
				if m := sum / float64(n); m < best {
					best, bestOff = m, off/ch
				}
			}
			t.Logf("最优偏移=%d 样本 (平均差 %.5f)", bestOff, best)
			if best > 0.05 {
				t.Fatalf("seek 落点不准最小差 %.4f off=%d", best, bestOff)
			}
		})
	}
}
