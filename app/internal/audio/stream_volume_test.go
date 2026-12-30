package audio

import (
	"math"
	"testing"
)

// 音量滑条→增益的平方听觉曲线回归（R03 ③）：
// 真机反馈「才开一点就比其他应用响」——线性幅度低滑条值衰减不足，须为 v²。
func TestStreamVolumePerceptualCurve(t *testing.T) {
	cases := []struct {
		slider float32
		want   float32
	}{
		{0, 0},
		{0.2, 0.04}, // −28dB，对齐常见播放器同位置
		{0.5, 0.25},
		{1, 1},
		{-0.5, 0}, // 越界钳制
		{1.5, 1},
	}
	for _, c := range cases {
		p := &StreamPlayer{ring: NewRing(64), stop: make(chan struct{})}
		p.ch.Store(1)
		p.playing.Store(true)
		p.SetVolume(c.slider)
		src := []float32{1, 1, 1, 1}
		p.ring.Write(src)
		buf := make([]float32, 4)
		n := p.render(buf)
		if n != 4 {
			t.Fatalf("slider %.2f: render 帧数 %d, 期望 4", c.slider, n)
		}
		for i, got := range buf {
			if math.Abs(float64(got-c.want)) > 1e-6 {
				t.Fatalf("slider %.2f: 样本[%d] 增益 %.4f, 期望 %.4f", c.slider, i, got, c.want)
			}
		}
	}
}

// 静音仍须覆盖滑条增益。
func TestStreamVolumeMuteOverrides(t *testing.T) {
	p := &StreamPlayer{ring: NewRing(64), stop: make(chan struct{})}
	p.ch.Store(1)
	p.playing.Store(true)
	p.SetVolume(1)
	p.SetMuted(true)
	p.ring.Write([]float32{1, 1})
	buf := make([]float32, 2)
	p.render(buf)
	if buf[0] != 0 || buf[1] != 0 {
		t.Fatalf("静音后仍有输出: %v", buf)
	}
}
