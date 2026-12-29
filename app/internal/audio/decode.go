package audio

import (
	"errors"
	"github.com/gen2brain/aac"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jfreymuth/oggvorbis"
	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	alac "github.com/mycophonic/saprobe-alac"
	mp3 "github.com/mycophonic/saprobe-mp3"
)

// ErrUnsupportedFormat 解码器暂不支持该格式（R08）。
var ErrUnsupportedFormat = errors.New("audio: 暂不支持的格式")

// Decoder 统一解码：流式 interleaved float32 PCM（[-1,1]），供 audio.Output Render（方案 A）。
type Decoder interface {
	Read(pcm []float32) (int, error)
	SampleRate() int
	Channels() int
	BitDepth() int
	Duration() time.Duration
	Seek(d time.Duration) error
	Close() error
}

// Open 按扩展名打开纯 Go 解码器（R08）。FLAC/AAC/MP3/Opus 随后续接入。
func Open(path string) (Decoder, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".aif", ".aiff":
		pcm, err := DecodeAIFF(path)
		if err != nil {
			return nil, err
		}
		return &memDecoder{pcm: pcm}, nil
	case ".wav":
		pcm, err := DecodeWav(path)
		if err != nil {
			return nil, err
		}
		return &memDecoder{pcm: pcm}, nil
	case ".ogg":
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		r, err := oggvorbis.NewReader(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		return &oggDecoder{r: r, f: f}, nil
	case ".opus":
		return newOpus(path)
	case ".flac":
		st, err := flac.Open(path)
		if err != nil {
			return nil, err
		}
		return &flacDecoder{st: st, path: path}, nil
	case ".mp3":
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		d, err := mp3.NewDecoder(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		return &mp3Decoder{d: d, f: f, path: path, fmt: d.Format()}, nil
	case ".m4a", ".mp4", ".alac":
		d, err := newMP4ALAC(path)
		if err == nil {
			return d, nil
		}
		return newAAC(path) // 非 ALAC 轨回退自研 MP4 demux + gen2brain AAC
	}
	return nil, ErrUnsupportedFormat
}

// newMP4ALAC 用 saprobe-alac 解 ALAC in MP4。
func newMP4ALAC(path string) (*alacDecoder, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	d, err := alac.NewDecoder(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return &alacDecoder{d: d, f: f, fmt: d.Format()}, nil
}

// aacDecoder：MP4 AU 偏移表 + gen2brain/aac 逐访问单元解码（R08 AAC）。
type aacDecoder struct {
	f    *os.File
	a    *MP4Audio
	dec  *aac.Decoder
	flen int // 每帧声道内样本数（1024/960）
	idx  int
	tmp  []float32
	pos  int
}

func newAAC(path string) (*aacDecoder, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	a, err := ParseMP4Audio(f, st.Size())
	if err != nil {
		f.Close()
		return nil, err
	}
	cfg, err := aac.ParseConfig(a.Config)
	if err != nil {
		f.Close()
		return nil, err
	}
	d, err := aac.NewDecoder(cfg)
	if err != nil {
		f.Close()
		return nil, err
	}
	flen := cfg.FrameLength
	if flen == 0 {
		flen = 1024
	}
	return &aacDecoder{f: f, a: a, dec: d, flen: flen}, nil
}

func (d *aacDecoder) Read(p []float32) (int, error) {
	total := 0
	for total < len(p) {
		if d.pos >= len(d.tmp) {
			if d.idx >= len(d.a.Samples) {
				if total > 0 {
					return total, nil
				}
				return 0, io.EOF
			}
			sp := d.a.Samples[d.idx]
			d.idx++
			buf := make([]byte, sp.Size)
			if _, err := d.f.ReadAt(buf, sp.Offset); err != nil {
				if total > 0 {
					return total, nil
				}
				return 0, err
			}
			out, err := d.dec.Decode(make([]float32, 0, d.flen*d.a.Channels*2), buf)
			if err != nil || len(out) == 0 {
				continue // 异常访问单元跳过
			}
			d.tmp = out
			d.pos = 0
		}
		c := copy(p[total:], d.tmp[d.pos:])
		d.pos += c
		total += c
	}
	return total, nil
}
func (d *aacDecoder) SampleRate() int { return d.a.SampleRate }
func (d *aacDecoder) Channels() int   { return d.a.Channels }
func (d *aacDecoder) BitDepth() int   { return 32 }
func (d *aacDecoder) Duration() time.Duration {
	return d.a.Duration
}
func (d *aacDecoder) Close() error { return d.f.Close() }

// Seek 帧索引直跳（AAC 帧定长 1024/960 样本，±1 帧精度）。
func (d *aacDecoder) Seek(t time.Duration) error {
	sr := d.a.SampleRate
	if sr == 0 {
		return errors.New("audio: aac 无采样率")
	}
	idx := int(t.Seconds()*float64(sr)) / d.flen
	d.idx = max(0, min(idx, len(d.a.Samples)))
	d.dec.Reset()
	d.tmp, d.pos = d.tmp[:0], 0
	return nil
	return nil
}

// memDecoder 承载已整体解码的 PCM（WAV）。
type memDecoder struct {
	pcm *PCM
	pos int
}

func (d *memDecoder) Read(p []float32) (int, error) {
	if d.pos >= len(d.pcm.Samples) {
		return 0, io.EOF
	}
	n := copy(p, d.pcm.Samples[d.pos:])
	d.pos += n
	return n, nil
}
func (d *memDecoder) SampleRate() int { return d.pcm.SampleRate }
func (d *memDecoder) Channels() int   { return d.pcm.Channels }
func (d *memDecoder) BitDepth() int   { return d.pcm.BitDepth }
func (d *memDecoder) Close() error    { return nil }
func (d *memDecoder) Duration() time.Duration {
	if d.pcm.SampleRate == 0 {
		return 0
	}
	return time.Duration(d.pcm.Frames()) * time.Second / time.Duration(d.pcm.SampleRate)
}
func (d *memDecoder) Seek(t time.Duration) error {
	d.pos = int(t.Seconds()*float64(d.pcm.SampleRate)) * d.pcm.Channels
	if d.pos > len(d.pcm.Samples) {
		d.pos = len(d.pcm.Samples)
	}
	return nil
}

// oggDecoder 封装 oggvorbis（原生 float32）。
type oggDecoder struct {
	r *oggvorbis.Reader
	f *os.File
}

func (d *oggDecoder) Read(p []float32) (int, error) { return d.r.Read(p) }
func (d *oggDecoder) SampleRate() int               { return d.r.SampleRate() }
func (d *oggDecoder) Channels() int                 { return d.r.Channels() }
func (d *oggDecoder) BitDepth() int                 { return 32 }
func (d *oggDecoder) Close() error                  { return d.f.Close() }
func (d *oggDecoder) Duration() time.Duration       { return time.Duration(d.r.Length()) * time.Second }
func (d *oggDecoder) Seek(t time.Duration) error {
	return d.r.SetPosition(int64(t.Seconds() * float64(d.r.SampleRate())))
}

// alacDecoder 封装 saprobe-alac（自带 m4a demux，输出按位深小端 PCM）。
type alacDecoder struct {
	d   *alac.Decoder
	f   *os.File
	fmt alac.PCMFormat
	tmp []byte
}

func (d *alacDecoder) Read(p []float32) (int, error) {
	bpb := d.fmt.BitDepth / 8
	if bpb <= 0 {
		bpb = 2
	}
	need := len(p) * bpb
	if cap(d.tmp) < need {
		d.tmp = make([]byte, need)
	}
	nb, err := d.d.Read(d.tmp[:need])
	if nb <= 0 {
		return 0, err
	}
	return copy(p, decodePCM(d.tmp[:nb], d.fmt.BitDepth)), err
}
func (d *alacDecoder) SampleRate() int         { return d.fmt.SampleRate }
func (d *alacDecoder) Channels() int           { return d.fmt.Channels }
func (d *alacDecoder) BitDepth() int           { return d.fmt.BitDepth }
func (d *alacDecoder) Duration() time.Duration { return d.d.Duration() }
func (d *alacDecoder) Seek(t time.Duration) error {
	_, err := d.d.Seek(t)
	return err
}
func (d *alacDecoder) Close() error { return d.f.Close() }

// flacDecoder 封装 mewkiz/flac：逐帧解码，按位深归一交织为 float32。
type flacDecoder struct {
	st        *flac.Stream
	path      string
	buf       []float32
	pos       int
	bits      int
	samplePos uint64 // 当前读位置（声道内样本数）
}

func (d *flacDecoder) Read(p []float32) (int, error) {
	total := 0
	for total < len(p) {
		if d.pos >= len(d.buf) {
			d.buf = d.buf[:0]
			d.pos = 0
			fr, err := d.st.Next()
			if err != nil {
				if total > 0 {
					return total, nil
				}
				return 0, err
			}
			if err := fr.Parse(); err != nil {
				if total > 0 {
					return total, nil
				}
				return 0, err
			}
			if d.bits == 0 {
				d.bits = int(d.st.Info.BitsPerSample)
			}
			scale := 1.0 / float64(int32(1)<<(d.bits-1))
			n := 0
			for _, sf := range fr.Subframes {
				if len(sf.Samples) > n {
					n = len(sf.Samples)
				}
			}
			for i := 0; i < n; i++ {
				for _, sf := range fr.Subframes {
					if i < len(sf.Samples) {
						d.buf = append(d.buf, float32(float64(sf.Samples[i])*scale))
					}
				}
			}
			d.samplePos += uint64(n)
		}
		c := copy(p[total:], d.buf[d.pos:])
		d.pos += c
		total += c
	}
	return total, nil
}
func (d *flacDecoder) SampleRate() int { return int(d.st.Info.SampleRate) }
func (d *flacDecoder) Channels() int   { return int(d.st.Info.NChannels) }
func (d *flacDecoder) BitDepth() int   { return int(d.st.Info.BitsPerSample) }
func (d *flacDecoder) Close() error    { return d.st.Close() }
func (d *flacDecoder) Duration() time.Duration {
	if d.st.Info.SampleRate == 0 {
		return 0
	}
	return time.Duration(d.st.Info.NSamples) * time.Second / time.Duration(d.st.Info.SampleRate)
}

// Seek 前跳按帧解码丢弃、回跳重开文件（mewkiz Stream.Seek 因内部 bufio
// 类型断言必 panic，库能力不可用，帧级 ±1 帧精度）。
func (d *flacDecoder) Seek(t time.Duration) error {
	sr := d.st.Info.SampleRate
	if sr == 0 {
		return nil
	}
	target := uint64(t.Seconds() * float64(sr))
	if target < d.samplePos {
		_ = d.st.Close()
		st, err := flac.Open(d.path)
		if err != nil {
			return err
		}
		d.st, d.samplePos = st, 0
	}
	for d.samplePos < target {
		fr, err := d.st.Next()
		if err != nil {
			break // 文件尾：停在尾帧后（读侧自然 EOF）
		}
		if err := fr.Parse(); err != nil {
			return err
		}
		n := 0
		for _, sf := range fr.Subframes {
			if len(sf.Samples) > n {
				n = len(sf.Samples)
			}
		}
		if d.samplePos+uint64(n) > target { // 末帧丢弃 target 之前的头部，保留其余
			skipN := target - d.samplePos
			samples := flacInterleave(fr, int(d.st.Info.BitsPerSample))
			start := min(skipN*uint64(max(1, len(fr.Subframes))), uint64(len(samples)))
			d.buf, d.pos = samples[start:], 0
			d.samplePos = target
			break
		}
		d.samplePos += uint64(n)
	}
	if d.samplePos >= target && d.pos >= len(d.buf) {
		d.buf, d.pos = d.buf[:0], 0
	}
	return nil
}

// flacInterleave 把一帧各声道样本交织为 float32。
func flacInterleave(fr *frame.Frame, bits int) []float32 {
	n := 0
	for _, sf := range fr.Subframes {
		if len(sf.Samples) > n {
			n = len(sf.Samples)
		}
	}
	scale := 1.0 / float64(int32(1)<<max(1, bits-1))
	out := make([]float32, 0, n*len(fr.Subframes))
	for i := 0; i < n; i++ {
		for _, sf := range fr.Subframes {
			if i < len(sf.Samples) {
				out = append(out, float32(float64(sf.Samples[i])*scale))
			}
		}
	}
	return out
}

// mp3Decoder 封装 saprobe-mp3（输出 16-bit LE 立体声）。
type mp3Decoder struct {
	d    *mp3.Decoder
	f    *os.File
	path string
	fmt  mp3.PCMFormat
	tmp  []byte
}

func (d *mp3Decoder) Read(p []float32) (int, error) {
	need := len(p) * 2
	if cap(d.tmp) < need {
		d.tmp = make([]byte, need)
	}
	nb, err := d.d.Read(d.tmp[:need])
	if nb <= 0 {
		return 0, err
	}
	return copy(p, decodePCM(d.tmp[:nb], 16)), err
}
func (d *mp3Decoder) SampleRate() int         { return d.fmt.SampleRate }
func (d *mp3Decoder) Channels() int           { return 2 } // saprobe-mp3 恒输出立体声
func (d *mp3Decoder) BitDepth() int           { return d.fmt.BitDepth }
func (d *mp3Decoder) Duration() time.Duration { return 0 }
func (d *mp3Decoder) Seek(t time.Duration) error {
	data, err := os.ReadFile(d.path)
	if err != nil {
		return err
	}
	var acc time.Duration
	for i := skipID3v2(data); i+4 <= len(data); {
		sz, dur, ok := mp3FrameAt(data, i)
		if !ok {
			i++
			continue
		}
		if acc+dur > t { // 目标落在本帧：以该帧开头为新解码器基准
			nd, nerr := mp3.NewDecoder(&seekBase{f: d.f, base: int64(i)})
			if nerr != nil {
				return nerr
			}
			d.d = nd
			return nil
		}
		acc += dur
		i += sz
	}
	return io.EOF // 超出文件长度
}

// mp3FrameAt 解析 data[i:] 处 MPEG 帧头，返回帧总字节数与帧时长。
func mp3FrameAt(data []byte, i int) (size int, dur time.Duration, ok bool) {
	if !(data[i] == 0xFF && data[i+1]&0xE0 == 0xE0) {
		return 0, 0, false
	}
	ver := int((data[i+1] >> 3) & 3) // 3=MPEG1 2=MPEG2 0=MPEG2.5
	layer := (data[i+1] >> 1) & 3    // 1=Layer III
	if layer != 1 || (ver != 3 && ver != 2 && ver != 0) {
		return 0, 0, false
	}
	brIdx := (data[i+2] >> 4) & 0x0F
	srIdx := (data[i+2] >> 2) & 0x03
	pad := int((data[i+2] >> 1) & 1)
	if brIdx == 0 || brIdx == 15 || srIdx == 3 {
		return 0, 0, false
	}
	bitrate, sr, spf, per := 0, 0, 1152, 144000
	switch ver {
	case 3:
		bitrate, sr = mp3BitratesV1[brIdx], mp3RatesV1[srIdx]
	default:
		bitrate, sr, spf, per = mp3BitratesV2[brIdx], mp3RatesV2L(mp3RatesV2, mp3RatesV25, ver)[srIdx], 576, 72000
	}
	if sr == 0 || bitrate == 0 {
		return 0, 0, false
	}
	size = per*bitrate/sr + pad
	if size <= 0 {
		return 0, 0, false
	}
	return size, time.Duration(spf) * time.Second / time.Duration(sr), true
}

// seekBase 把底层文件的目标字节偏移呈现为位置 0 的 io.ReadSeeker，
// 使 saprobe-mp3（总是 Seek(0) 起步）从任意帧边界起解。
type seekBase struct {
	f    *os.File
	base int64
}

func (s *seekBase) Read(p []byte) (int, error) { return s.f.Read(p) }

func (s *seekBase) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		p2, err := s.f.Seek(s.base+off, io.SeekStart)
		return p2 - s.base, err
	case io.SeekCurrent:
		p2, err := s.f.Seek(0, io.SeekCurrent)
		return p2 - s.base, err
	case io.SeekEnd:
		p2, err := s.f.Seek(off, io.SeekEnd)
		return p2 - s.base, err
	}
	return 0, errors.New("audio: 无效 whence")
}
func (d *mp3Decoder) Close() error { return d.f.Close() }
