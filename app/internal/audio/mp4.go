package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"time"
)

// ErrNotMP4 不是含可解析音频轨的 MP4。
var ErrNotMP4 = errors.New("audio: 不是含音频轨的 MP4")

// MP4Sample 一个访问单元在文件中的字节范围。
type MP4Sample struct {
	Offset, Size int64
}

// MP4Audio MP4 音频轨 demux 结果（R08/R06）。
type MP4Audio struct {
	Codec      string // aac / alac
	SampleRate int
	Channels   int
	BitDepth   int
	Duration   time.Duration // mdhd 时长
	Config     []byte        // AAC AudioSpecificConfig 或 ALAC magic cookie
	Samples    []MP4Sample
}

// ParseMP4Audio 从 MP4 提取音频轨的采样格式、配置块与 sample 偏移表。
func ParseMP4Audio(f io.ReaderAt, size int64) (*MP4Audio, error) {
	m := &mp4State{f: f}
	if err := m.walk(0, size); err != nil {
		return nil, err
	}
	if m.out.SampleRate == 0 || len(m.out.Config) == 0 {
		return nil, ErrNotMP4
	}
	m.out.Duration = time.Duration(m.trackDurationMS) * time.Millisecond
	m.buildSamples()
	if len(m.out.Samples) == 0 {
		return nil, ErrNotMP4
	}
	return &m.out, nil
}

type mp4State struct {
	f               io.ReaderAt
	out             MP4Audio
	stsz            []int64
	stco            []int64
	stsc            []stscEntry
	mdat, end       int64
	timescale       int64
	trackDurationMS int64
}

type stscEntry struct {
	firstChunk, samplesPerChunk int64
}

func (m *mp4State) walk(start, end int64) error {
	pos := start
	for pos+8 <= end {
		hdr := make([]byte, 8)
		if _, err := m.f.ReadAt(hdr, pos); err != nil {
			return nil
		}
		bsize := int64(binary.BigEndian.Uint32(hdr[0:4]))
		btype := string(hdr[4:8])
		body := pos + 8
		if bsize == 1 {
			var ext [8]byte
			if _, err := m.f.ReadAt(ext[:], pos+8); err != nil {
				return nil
			}
			bsize = int64(binary.BigEndian.Uint64(ext[:]))
			body = pos + 16
		} else if bsize == 0 {
			bsize = end - pos
		}
		if bsize < 8 || pos+bsize > end {
			break
		}
		switch btype {
		case "moov", "trak", "mdia", "minf", "stbl":
			if err := m.walk(body, pos+bsize); err != nil {
				return err
			}
		case "mdhd":
			m.parseMdhd(body)
		case "stsd":
			m.parseStsd(body, pos+bsize)
		case "stsz":
			m.parseStsz(body)
		case "stco":
			m.parseStco(body, false)
		case "co64":
			m.parseStco(body, true)
		case "stsc":
			m.parseStsc(body)
		case "mdat":
			m.mdat, m.end = body, pos+bsize
		}
		pos += bsize
	}
	return nil
}

func (m *mp4State) parseMdhd(body int64) {
	// body 指向 fullbox 的 version 字节：ver(1)+flags(3)+creation+mod+timescale(4)+duration
	b := make([]byte, 32)
	if _, err := m.f.ReadAt(b, body); err != nil {
		return
	}
	if b[0] == 1 { // version 1：creation/mod 各 8 字节
		m.timescale = int64(binary.BigEndian.Uint32(b[20:24]))
		dur := int64(binary.BigEndian.Uint64(b[24:32]))
		if m.timescale > 0 {
			m.trackDurationMS = dur * 1000 / m.timescale
		}
		return
	}
	// version 0：creation(4)+mod(4) 后是 timescale(4)+duration(4)
	m.timescale = int64(binary.BigEndian.Uint32(b[12:16]))
	dur := int64(binary.BigEndian.Uint32(b[16:20]))
	if m.timescale > 0 {
		m.trackDurationMS = dur * 1000 / m.timescale
	}
}

func (m *mp4State) parseStsd(body, boxEnd int64) {
	hdr := make([]byte, 16)
	if _, err := m.f.ReadAt(hdr, body); err != nil {
		return
	}
	entry := body + 8 // 跳过 fullbox(4)+count(4)
	// 第一个 sample entry
	var eh [8]byte
	if _, err := m.f.ReadAt(eh[:], entry); err != nil {
		return
	}
	esize := int64(binary.BigEndian.Uint32(eh[0:4]))
	fcc := string(eh[4:8])
	m.out.Codec = codecFromFcc(fcc)
	// AudioSampleEntry v0：box(8)+SampleEntry(reserved6+dref2=8)+version(2)+revision(2)+reserved(4)
	// +channels(2)+bits(2)+predefined(2)+reserved(2)+samplerate(4,16.16) → 子 box 从 entry+36 起。
	var tail [12]byte
	if _, err := m.f.ReadAt(tail[:], entry+24); err == nil {
		m.out.Channels = int(binary.BigEndian.Uint16(tail[0:2]))
		m.out.BitDepth = int(binary.BigEndian.Uint16(tail[2:4]))
		m.out.SampleRate = int(binary.BigEndian.Uint32(tail[8:12]) >> 16)
	}
	sub := entry + 36
	for sub+8 <= entry+esize {
		var sh [8]byte
		if _, err := m.f.ReadAt(sh[:], sub); err != nil {
			break
		}
		ssize := int64(binary.BigEndian.Uint32(sh[0:4]))
		stype := string(sh[4:8])
		if ssize < 8 {
			break
		}
		switch stype {
		case "esds":
			m.out.Config = m.extractESD(sub+8, sub+ssize)
		case "alac":
			// alac content = magic cookie（ALACSpecificConfig）
			cookie := make([]byte, ssize-8)
			if _, err := m.f.ReadAt(cookie, sub+8); err == nil {
				m.out.Config = cookie
			}
			if m.out.Codec == "" {
				m.out.Codec = "alac"
			}
		}
		sub += ssize
	}
}

func codecFromFcc(fcc string) string {
	switch fcc {
	case "mp4a", ".mp4", "ac-3":
		return "aac"
	case "alac":
		return "alac"
	}
	return "aac"
}

// extractESD 在 esds 里找 DecoderConfigDescriptor(0x05)，跳 13 字节头取 AudioSpecificConfig。
func (m *mp4State) extractESD(start, end int64) []byte {
	data := make([]byte, end-start)
	if _, err := m.f.ReadAt(data, start); err != nil {
		return nil
	}
	if len(data) < 4 {
		return nil
	}
	return findDecSpecific(data[4:])
}

// findDecSpecific 在 MPEG-4 描述符树里递归找 DecoderSpecificInfo(tag 0x05)。
func findDecSpecific(d []byte) []byte {
	i := 0
	for i < len(d) {
		tag := d[i]
		j := i + 1
		l := 0
		for k := 0; k < 4 && j < len(d); k++ {
			b := d[j]
			j++
			l = l<<7 | int(b&0x7f)
			if b&0x80 == 0 {
				break
			}
		}
		ce := j + l
		if ce > len(d) {
			ce = len(d)
		}
		content := d[j:ce]
		switch tag {
		case 0x05:
			return content
		case 0x03: // ES_Descriptor：ES_ID(2)+flags(1) 后跟子描述符
			if len(content) > 3 {
				if r := findDecSpecific(content[3:]); r != nil {
					return r
				}
			}
		case 0x04: // DecoderConfigDescriptor：13 字节固定头后跟子描述符
			if len(content) > 13 {
				if r := findDecSpecific(content[13:]); r != nil {
					return r
				}
			}
		}
		i = ce
	}
	return nil
}

func (m *mp4State) parseStsz(body int64) {
	h := make([]byte, 12)
	if _, err := m.f.ReadAt(h, body); err != nil {
		return
	}
	uniform := binary.BigEndian.Uint32(h[4:8])
	count := int(binary.BigEndian.Uint32(h[8:12]))
	if uniform != 0 {
		for i := 0; i < count; i++ {
			m.stsz = append(m.stsz, int64(uniform))
		}
		return
	}
	buf := make([]byte, count*4)
	if _, err := m.f.ReadAt(buf, body+12); err != nil {
		return
	}
	for i := 0; i < count; i++ {
		m.stsz = append(m.stsz, int64(binary.BigEndian.Uint32(buf[i*4:])))
	}
}

func (m *mp4State) parseStco(body int64, wide bool) {
	h := make([]byte, 8)
	if _, err := m.f.ReadAt(h, body); err != nil {
		return
	}
	count := int(binary.BigEndian.Uint32(h[4:8]))
	esize := 4
	if wide {
		esize = 8
	}
	buf := make([]byte, count*esize)
	if _, err := m.f.ReadAt(buf, body+8); err != nil {
		return
	}
	for i := 0; i < count; i++ {
		if wide {
			m.stco = append(m.stco, int64(binary.BigEndian.Uint64(buf[i*8:])))
		} else {
			m.stco = append(m.stco, int64(binary.BigEndian.Uint32(buf[i*4:])))
		}
	}
}

func (m *mp4State) parseStsc(body int64) {
	h := make([]byte, 8)
	if _, err := m.f.ReadAt(h, body); err != nil {
		return
	}
	count := int(binary.BigEndian.Uint32(h[4:8]))
	buf := make([]byte, count*12)
	if _, err := m.f.ReadAt(buf, body+8); err != nil {
		return
	}
	for i := 0; i < count; i++ {
		o := i * 12
		m.stsc = append(m.stsc, stscEntry{
			firstChunk:      int64(binary.BigEndian.Uint32(buf[o:])),
			samplesPerChunk: int64(binary.BigEndian.Uint32(buf[o+4:])),
		})
	}
}

// buildSamples 用 stsc/stco/stsz 还原每个 sample 的文件偏移。
func (m *mp4State) buildSamples() {
	if len(m.stco) == 0 || len(m.stsz) == 0 {
		return
	}
	spc := func(chunk int64) int64 {
		n := int64(1)
		for _, e := range m.stsc {
			if e.firstChunk <= chunk {
				n = e.samplesPerChunk
			} else {
				break
			}
		}
		return n
	}
	si := 0
	for c := 0; c < len(m.stco) && si < len(m.stsz); c++ {
		off := m.stco[c]
		cnt := spc(int64(c + 1))
		for k := int64(0); k < cnt && si < len(m.stsz); k++ {
			m.out.Samples = append(m.out.Samples, MP4Sample{Offset: off, Size: m.stsz[si]})
			off += m.stsz[si]
			si++
		}
	}
}
