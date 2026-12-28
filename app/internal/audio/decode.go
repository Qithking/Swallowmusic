package audio

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jfreymuth/oggvorbis"
	"github.com/mewkiz/flac"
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
		return &flacDecoder{st: st}, nil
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
		return &mp3Decoder{d: d, f: f, fmt: d.Format()}, nil
	case ".m4a", ".mp4", ".alac":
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
	return nil, ErrUnsupportedFormat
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
	return d.r.SetPosition(int64(t.Seconds()) * int64(d.r.SampleRate()))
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
	st   *flac.Stream
	buf  []float32
	pos  int
	bits int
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
func (d *flacDecoder) Seek(t time.Duration) error {
	if d.st.Info.SampleRate == 0 {
		return nil
	}
	_, err := d.st.Seek(uint64(t.Seconds() * float64(d.st.Info.SampleRate)))
	d.buf, d.pos = d.buf[:0], 0
	return err
}

// mp3Decoder 封装 saprobe-mp3（输出 16-bit LE 立体声）。
type mp3Decoder struct {
	d   *mp3.Decoder
	f   *os.File
	fmt mp3.PCMFormat
	tmp []byte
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
func (d *mp3Decoder) SampleRate() int            { return d.fmt.SampleRate }
func (d *mp3Decoder) Channels() int              { return 2 } // saprobe-mp3 恒输出立体声
func (d *mp3Decoder) BitDepth() int              { return d.fmt.BitDepth }
func (d *mp3Decoder) Duration() time.Duration    { return 0 }
func (d *mp3Decoder) Seek(t time.Duration) error { return errors.New("audio: mp3 seek 待接") }
func (d *mp3Decoder) Close() error               { return d.f.Close() }
