package audio

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jfreymuth/oggvorbis"
	"github.com/mewkiz/flac"
)

// ProbeMeta 探测音频时长与采样格式（R01②/R03），用容器/帧头元数据，不整体解码。
func ProbeMeta(path string) (dur time.Duration, sr, ch, bits int, ok bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		if p, err := DecodeWav(path); err == nil {
			return pcmDur(p), p.SampleRate, p.Channels, p.BitDepth, true
		}
	case ".aif", ".aiff":
		if p, err := DecodeAIFF(path); err == nil {
			return pcmDur(p), p.SampleRate, p.Channels, p.BitDepth, true
		}
	case ".flac":
		if st, err := flac.Open(path); err == nil {
			defer st.Close()
			sr, ch, bits = int(st.Info.SampleRate), int(st.Info.NChannels), int(st.Info.BitsPerSample)
			if sr > 0 {
				dur = time.Duration(st.Info.NSamples) * time.Second / time.Duration(sr)
			}
			return dur, sr, ch, bits, sr > 0
		}
	case ".ogg":
		if f, err := os.Open(path); err == nil {
			defer f.Close()
			if r, err := oggvorbis.NewReader(f); err == nil {
				if sr := r.SampleRate(); sr > 0 {
					return time.Duration(r.Length()) * time.Second / time.Duration(sr), sr, r.Channels(), 32, true
				}
			}
		}
	case ".m4a", ".mp4":
		if f, err := os.Open(path); err == nil {
			defer f.Close()
			if st, err := f.Stat(); err == nil {
				if a, err := ParseMP4Audio(f, st.Size()); err == nil {
					return a.Duration, a.SampleRate, a.Channels, a.BitDepth, a.Duration > 0
				}
			}
		}
	case ".mp3":
		return mp3Probe(path)
	case ".opus":
		return opusProbe(path)
	}
	return 0, 0, 0, 0, false
}

func pcmDur(p *PCM) time.Duration {
	if p.SampleRate == 0 || p.Channels == 0 {
		return 0
	}
	return time.Duration(p.Frames()) * time.Second / time.Duration(p.SampleRate)
}

var mp3BitratesV1 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
var mp3BitratesV2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
var mp3RatesV1 = [4]int{44100, 48000, 32000, 0}
var mp3RatesV2 = [4]int{22050, 24000, 16000, 0}
var mp3RatesV25 = [4]int{11025, 12000, 8000, 0}

// mp3Probe 解析首个 MPEG 帧头（区分 MPEG1/2/2.5 表），优先 Xing/Info 帧数精确时长。
func mp3Probe(path string) (time.Duration, int, int, int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	i := skipID3v2(data)
	for ; i+4 <= len(data); i++ {
		if !(data[i] == 0xFF && data[i+1]&0xE0 == 0xE0) {
			continue
		}
		ver := int((data[i+1] >> 3) & 3) // 3=MPEG1, 2=MPEG2, 0=MPEG2.5
		layer := (data[i+1] >> 1) & 3    // 1=Layer III
		brIdx := (data[i+2] >> 4) & 0x0F
		srIdx := (data[i+2] >> 2) & 0x03
		if layer != 1 || srIdx == 3 || brIdx == 0 || brIdx == 15 {
			continue
		}
		if ver != 3 && ver != 2 && ver != 0 {
			continue
		}
		bitrate, sr, spf := 0, 0, 1152
		switch ver {
		case 3:
			bitrate, sr = mp3BitratesV1[brIdx], mp3RatesV1[srIdx]
		default: // MPEG2 / MPEG2.5 Layer III：半速率表，576 样本/帧
			bitrate, sr, spf = mp3BitratesV2[brIdx], mp3RatesV2L(mp3RatesV2, mp3RatesV25, ver)[srIdx], 576
			if ver == 0 {
				sr = mp3RatesV25[srIdx]
			}
		}
		if sr == 0 {
			continue
		}
		ch := 2
		if (data[i+3]>>6)&3 == 3 {
			ch = 1
		}
		// Xing/Info 精确帧数（CBR/VBR 头都在帧数据起始处附近）
		if frames, ok := xingFrames(data, i, ver, ch); ok && spf > 0 {
			return time.Duration(frames) * time.Duration(spf) * time.Second / time.Duration(sr), sr, ch, 0, true
		}
		dur := time.Duration(int64(len(data)-i)*8) * time.Second / time.Duration(bitrate*1000)
		return dur, sr, ch, 0, true
	}
	return 0, 0, 0, 0, false
}

func mp3RatesV2L(v2, v25 [4]int, ver int) [4]int {
	if ver == 0 {
		return v25
	}
	return v2
}

// xingFrames 在帧头后 4..64 字节内找 Xing/Info 标签的帧数字段。
func xingFrames(data []byte, frame, ver, ch int) (int64, bool) {
	lo := frame + 4
	hi := frame + 64
	if hi > len(data) {
		hi = len(data)
	}
	for k := lo; k+12 <= hi; k++ {
		tag := string(data[k : k+4])
		if tag != "Xing" && tag != "Info" {
			continue
		}
		flags := int(binary.BigEndian.Uint32(data[k+4 : k+8]))
		if flags&1 != 0 { // frames 字段存在
			return int64(binary.BigEndian.Uint32(data[k+8 : k+12])), true
		}
	}
	return 0, false
}

// skipID3v2 跳过 ID3v2 标签头。
func skipID3v2(b []byte) int {
	if len(b) >= 10 && string(b[0:3]) == "ID3" {
		size := int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f)
		return 10 + size
	}
	return 0
}

// opusProbe 用 Ogg 末页 granule position（48kHz）估时长。
func opusProbe(path string) (time.Duration, int, int, int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	defer f.Close()
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	var lastGranule int64 = -1
	ch := 2
	for i := 0; i+27 <= len(data); i += 1 {
		if string(data[i:i+4]) != "OggS" {
			continue
		}
		g := int64(binary.LittleEndian.Uint64(data[i+6 : i+14]))
		if g > lastGranule {
			lastGranule = g
		}
		nseg := int(data[i+26])
		i += 26 + nseg // 跳过段表，粗定位下一页
	}
	if lastGranule > 0 {
		// 减 pre-skip（OpusHead 第 10-11 字节）近似忽略
		return time.Duration(lastGranule) * time.Second / 48000, 48000, ch, 32, true
	}
	return 0, 0, 0, 0, false
}
