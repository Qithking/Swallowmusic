package audio

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// PCMFormat 输出 PCM 格式（源采样率、位深、声道）。
type PCMFormat struct {
	SampleRate int
	Bits       int
	Channels   int
}

// OutputInfo 输出协商结果（R06 ①：源格式 → 实际输出格式）。
type OutputInfo struct {
	SourceRate, SourceBits, SourceChannels int
	Rate, Bits, Channels                   int
	Float                                  bool
	Exclusive                              bool
	Resampled                              bool
	Backend                                string
}

// outStream 是共享输出与原生独占输出的统一抽象。
type outStream interface {
	Start() error
	Pause()
	Position() int64
	Close()
	Info() OutputInfo
}

// renderFunc 音频线程回调：填充 interleaved float32，返回写入帧数。
type renderFunc func(buf []float32) int

// nativeBits 返回原生整数输出位深（仅 16/24/32 bit），其余返回 0 走共享输出。
func nativeBits(srcBits int) int {
	switch srcBits {
	case 16, 24, 32:
		return srcBits
	}
	return 0
}

// clampF32 限幅到 [-1, 1]。
func clampF32(v float32) float64 {
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return float64(v)
}

// floatToPCM 把 interleaved float32 转成指定位深（16/24/32）小端整数 PCM。
func floatToPCM(dst []byte, src []float32, bits int) {
	switch bits {
	case 16:
		for i, v := range src {
			n := int(math.Round(clampF32(v) * 32768))
			if n > 32767 {
				n = 32767
			} else if n < -32768 {
				n = -32768
			}
			dst[2*i] = byte(n)
			dst[2*i+1] = byte(n >> 8)
		}
	case 24:
		for i, v := range src {
			n := int(math.Round(clampF32(v) * 8388608))
			if n > 8388607 {
				n = 8388607
			} else if n < -8388608 {
				n = -8388608
			}
			o := 3 * i
			dst[o] = byte(n)
			dst[o+1] = byte(n >> 8)
			dst[o+2] = byte(n >> 16)
		}
	case 32:
		for i, v := range src {
			n := int64(math.Round(clampF32(v) * 2147483648))
			if n > 2147483647 {
				n = 2147483647
			} else if n < -2147483648 {
				n = -2147483648
			}
			o := 4 * i
			dst[o] = byte(n)
			dst[o+1] = byte(n >> 8)
			dst[o+2] = byte(n >> 16)
			dst[o+3] = byte(n >> 24)
		}
	}
}

// sharedOutput 包装 NSGo 共享输出（Float32 客户端流）。
type sharedOutput struct {
	out  *core.AudioOutput
	info OutputInfo
}

func (s *sharedOutput) Start() error { return s.out.Start() }
func (s *sharedOutput) Pause()       { s.out.Pause() }
func (s *sharedOutput) Position() int64 {
	f, _ := s.out.Position()
	return f
}
func (s *sharedOutput) Close()      { s.out.Close() }
func (s *sharedOutput) Info() OutputInfo { return s.info }

// openSharedOutput 走 NSGo shared 输出，并尽量读取设备实际格式用于协商显示。
func openSharedOutput(cx *core.Scope, opts StreamOptions, format PCMFormat, render renderFunc) (outStream, error) {
	out, err := cx.NewAudioOutput(core.AudioOutputConfig{
		SampleRate: format.SampleRate,
		Channels:   format.Channels,
		Latency:    opts.Latency,
		Device:     opts.Device,
		Render:     render,
	})
	if err != nil {
		return nil, err
	}
	info := OutputInfo{
		SourceRate: format.SampleRate, SourceBits: format.Bits, SourceChannels: format.Channels,
		Rate: format.SampleRate, Bits: 32, Float: true, Channels: format.Channels, Backend: "共享",
	}
	if rate, bits, isFloat, ok := queryDeviceFormat(opts.Device); ok && rate > 0 {
		info.Rate, info.Bits, info.Float = rate, bits, isFloat
		info.Resampled = rate != format.SampleRate
	}
	return &sharedOutput{out: out, info: info}, nil
}

// tryNativeOutput 可在测试中替换以验证回退逻辑。
var tryNativeOutput = openNativeOutput

// openOutput 按 bit-perfect 开关选输出：开先试原生独占，失败回退共享。
func openOutput(cx *core.Scope, opts StreamOptions, format PCMFormat, render renderFunc) (outStream, error) {
	if opts.BitPerfect && nativeBits(format.Bits) != 0 {
		if out, err := tryNativeOutput(opts, format, render); err == nil {
			return out, nil
		}
	}
	return openSharedOutput(cx, opts, format, render)
}
