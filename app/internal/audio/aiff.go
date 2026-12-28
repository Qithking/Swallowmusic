package audio

import (
	"encoding/binary"
	"math"
	"os"
)

// DecodeAIFF 读 AIFF/AIFC（大端 PCM）为 interleaved float32（R08 AIFF）。
func DecodeAIFF(path string) (*PCM, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 12 || string(data[0:4]) != "FORM" || (string(data[8:12]) != "AIFF" && string(data[8:12]) != "AIFC") {
		return nil, ErrNotWav
	}
	var ch, bits, rate int
	var frames int64
	var ssndOff, ssndSize int64
	for i := 12; i+8 <= len(data); {
		id := string(data[i : i+4])
		size := int64(binary.BigEndian.Uint32(data[i+4 : i+8]))
		body := i + 8
		if body+int(size) > len(data) {
			break
		}
		switch id {
		case "COMM":
			ch = int(binary.BigEndian.Uint16(data[body : body+2]))
			frames = int64(binary.BigEndian.Uint32(data[body+2 : body+6]))
			bits = int(binary.BigEndian.Uint16(data[body+6 : body+8]))
			if size >= 18 {
				rate = int(ext80(data[body+8 : body+18]))
			}
		case "SSND":
			off := int64(binary.BigEndian.Uint32(data[body : body+4]))
			ssndOff = int64(body) + 8 + off
			ssndSize = size - 8 - off
		}
		i += 8 + int(size) + int(size&1)
	}
	if ch == 0 || rate == 0 || ssndSize <= 0 {
		return nil, ErrNotWav
	}
	n := int(frames) * ch
	out := make([]float32, 0, n)
	bpb := bits / 8
	for k := 0; k < n && int64(k*bpb)+int64(bpb) <= ssndSize; k++ {
		out = append(out, beSample(data[ssndOff+int64(k*bpb):], bits))
	}
	return &PCM{Samples: out, SampleRate: rate, Channels: ch, BitDepth: bits}, nil
}

// ext80 解析 80-bit IEEE 扩展精度（AIFF 采样率）。
func ext80(b []byte) float64 {
	sign := 1.0
	if b[0]&0x80 != 0 {
		sign = -1
	}
	exp := int(binary.BigEndian.Uint16(b[0:2])&0x7fff) - 16383
	mant := binary.BigEndian.Uint64(b[2:10])
	return sign * float64(mant) * math.Pow(2, float64(exp-63))
}

// beSample 大端整数 PCM → float32。
func beSample(b []byte, bits int) float32 {
	switch bits {
	case 16:
		return float32(int16(binary.BigEndian.Uint16(b))) / 32768
	case 24:
		v := int32(b[0])<<16 | int32(b[1])<<8 | int32(b[2])
		if v&0x800000 != 0 {
			v |= ^0xFFFFFF
		}
		return float32(v) / 8388608
	case 32:
		return float32(int32(binary.BigEndian.Uint32(b))) / math.MaxInt32
	}
	return 0
}
