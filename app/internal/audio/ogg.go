package audio

import (
	"bufio"
	"errors"
	"io"
	"os"
	"time"

	libopus "github.com/DubbaThonyVibecodes/go-libopus"
)

// ErrNotOgg 不是 Ogg Opus。
var ErrNotOgg = errors.New("audio: 不是 Ogg Opus")

// oggPackets 从 Ogg 流按 segment lacing 重组完整 packet。
func oggPackets(r io.Reader) ([][]byte, error) {
	br := bufio.NewReader(r)
	var packets [][]byte
	var cur []byte
	for {
		hdr := make([]byte, 27)
		if _, err := io.ReadFull(br, hdr); err != nil {
			break
		}
		if string(hdr[0:4]) != "OggS" {
			if len(packets) == 0 {
				return nil, ErrNotOgg
			}
			break
		}
		nseg := int(hdr[26])
		seg := make([]byte, nseg)
		if _, err := io.ReadFull(br, seg); err != nil {
			break
		}
		total := 0
		for _, s := range seg {
			total += int(s)
		}
		body := make([]byte, total)
		if _, err := io.ReadFull(br, body); err != nil {
			break
		}
		pos := 0
		for _, s := range seg {
			cur = append(cur, body[pos:pos+int(s)]...)
			pos += int(s)
			if s < 255 {
				packets = append(packets, cur)
				cur = nil
			}
		}
	}
	return packets, nil
}

// opusDecoder 封装 Ogg demux + libopus（固定 48kHz 输出）。
type opusDecoder struct {
	pkts [][]byte
	idx  int
	dec  *libopus.Decoder
	ch   int
	f    *os.File
	tmp  []float32
	pos  int
}

func newOpus(path string) (*opusDecoder, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	pkts, err := oggPackets(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	if len(pkts) < 1 || len(pkts[0]) < 16 || string(pkts[0][0:8]) != "OpusHead" {
		f.Close()
		return nil, ErrNotOgg
	}
	ch := int(pkts[0][9])
	dec, err := libopus.NewDecoder(48000, ch)
	if err != nil {
		f.Close()
		return nil, err
	}
	return &opusDecoder{pkts: pkts[2:], dec: dec, ch: ch, f: f}, nil
}

func (d *opusDecoder) Read(p []float32) (int, error) {
	total := 0
	for total < len(p) {
		if d.pos >= len(d.tmp) {
			if d.idx >= len(d.pkts) {
				if total > 0 {
					return total, nil
				}
				return 0, io.EOF
			}
			pkt := d.pkts[d.idx]
			d.idx++
			buf := make([]float32, 5760*d.ch)
			n, err := d.dec.DecodeFloat(pkt, buf, false)
			if err != nil || n <= 0 {
				continue
			}
			d.tmp = buf[:n*d.ch]
			d.pos = 0
		}
		c := copy(p[total:], d.tmp[d.pos:])
		d.pos += c
		total += c
	}
	return total, nil
}
func (d *opusDecoder) SampleRate() int         { return 48000 }
func (d *opusDecoder) Channels() int           { return d.ch }
func (d *opusDecoder) BitDepth() int           { return 32 }
func (d *opusDecoder) Close() error            { return d.f.Close() }
func (d *opusDecoder) Duration() time.Duration { return 0 }
func (d *opusDecoder) Seek(t time.Duration) error {
	return errors.New("audio: opus seek 待接")
}
