// Package audio 音频解码与输出（方案 A：NSGo audio.Output，purego）。
package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
)

// ErrNotWav 非 WAV 或结构非法。
var ErrNotWav = errors.New("audio: 不是有效 WAV")

// PCM 一段已解码音频：interleaved float32（[-1,1]）+ 格式。
type PCM struct {
	Samples                        []float32
	SampleRate, Channels, BitDepth int
}

// Frames 返回总帧数（每帧 = Channels 个样本）。
func (p *PCM) Frames() int {
	if p.Channels == 0 {
		return 0
	}
	return len(p.Samples) / p.Channels
}

// DecodeWav 读 PCM WAV 为 interleaved float32（R08 WAV / 方案 A 出流验证）。
func DecodeWav(path string) (*PCM, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := make([]byte, 12)
	if _, err := io.ReadFull(f, h); err != nil {
		return nil, ErrNotWav
	}
	if string(h[0:4]) != "RIFF" || string(h[8:12]) != "WAVE" {
		return nil, ErrNotWav
	}
	var rate, ch, bits uint32
	var format uint16
	var out *PCM
	for {
		var c [8]byte
		if _, err := io.ReadFull(f, c[:]); err != nil {
			break
		}
		size := binary.LittleEndian.Uint32(c[4:8])
		switch string(c[0:4]) {
		case "fmt ":
			b := make([]byte, 16)
			if _, err := io.ReadFull(f, b); err != nil {
				return nil, err
			}
			format = binary.LittleEndian.Uint16(b[0:2])
			ch = uint32(binary.LittleEndian.Uint16(b[2:4]))
			rate = binary.LittleEndian.Uint32(b[4:8])
			bits = uint32(binary.LittleEndian.Uint16(b[14:16]))
			if size > 16 {
				_, _ = f.Seek(int64(size-16), io.SeekCurrent)
			}
		case "data":
			if format != 1 {
				return nil, errors.New("audio: 仅支持 PCM WAV")
			}
			raw := make([]byte, size)
			n, _ := io.ReadFull(f, raw)
			out = &PCM{
				Samples:    decodePCM(raw[:n], int(bits)),
				SampleRate: int(rate),
				Channels:   int(ch),
				BitDepth:   int(bits),
			}
		default:
			_, _ = f.Seek(int64(size+size%2), io.SeekCurrent)
		}
	}
	if out == nil {
		return nil, ErrNotWav
	}
	return out, nil
}

// decodePCM 把小端整数 PCM 归一化为 float32。
func decodePCM(raw []byte, bits int) []float32 {
	switch bits {
	case 16:
		out := make([]float32, len(raw)/2)
		for i := 0; i+1 < len(raw); i += 2 {
			out[i/2] = float32(int16(binary.LittleEndian.Uint16(raw[i:i+2]))) / 32768
		}
		return out
	case 24:
		out := make([]float32, len(raw)/3)
		for i := 0; i+2 < len(raw); i += 3 {
			v := int32(raw[i]) | int32(raw[i+1])<<8 | int32(raw[i+2])<<16
			if v&0x800000 != 0 {
				v |= ^0xFFFFFF
			}
			out[i/3] = float32(v) / 8388608
		}
		return out
	case 32:
		out := make([]float32, len(raw)/4)
		for i := 0; i+3 < len(raw); i += 4 {
			out[i/4] = float32(int32(binary.LittleEndian.Uint32(raw[i:i+4]))) / math.MaxInt32
		}
		return out
	}
	return nil
}
