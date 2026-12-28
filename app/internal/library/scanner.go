// Package library 音乐库扫描与元数据读取（R01/R08/R09/R10）。
package library

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dhowden/tag"
	"github.com/mewkiz/flac"
)

// ErrUnsupported 不支持的格式（R08 ②）；ErrUnreadable 损坏或无权限（R01 ⑤）。
var (
	ErrUnsupported = errors.New("library: 不支持的格式")
	ErrUnreadable  = errors.New("library: 无法读取")
)

// extFormat 扩展名 → 08 §三 format 列取值（R08 支持的 8 类）。
var extFormat = map[string]string{
	".mp3": "mp3", ".m4a": "aac", ".aac": "aac", ".alac": "alac",
	".flac": "flac", ".wav": "wav", ".aif": "aiff", ".aiff": "aiff",
	".ogg": "ogg", ".opus": "opus",
}

// Supported 报告路径扩展名是否属于 R08 支持的音频格式。
func Supported(path string) bool {
	_, ok := extFormat[strings.ToLower(filepath.Ext(path))]
	return ok
}

// Metadata 单文件扫描结果，字段对齐 storage.Track。
type Metadata struct {
	Title, Artist, Album string
	Year, TrackNo        int
	DurationMS           int64
	Format               string
	SampleRate, BitDepth int64
	BitrateKbps          int64
	SizeBytes            int64
	MTimeMS              int64
	CoverKind, CoverHash string
	LyricState           string
	Unsupported          bool
}

// Scan 读取单个音频文件的元数据（R09）：标签、时长、封面、同名歌词。
// 不支持格式返回 Unsupported=true 与 ErrUnsupported；损坏/无权限返回 ErrUnreadable。
func Scan(path string) (Metadata, error) {
	var m Metadata
	format, ok := extFormat[strings.ToLower(filepath.Ext(path))]
	if !ok {
		m.Unsupported = true
		return m, ErrUnsupported
	}
	m.Format = format
	st, err := os.Stat(path)
	if err != nil {
		return m, ErrUnreadable
	}
	m.SizeBytes, m.MTimeMS = st.Size(), st.ModTime().UnixMilli()

	if meta, err := readTags(path); err == nil {
		m.Title, m.Artist, m.Album, m.Year = meta.Title(), meta.Artist(), meta.Album(), meta.Year()
		if tn, _ := meta.Track(); tn > 0 {
			m.TrackNo = tn
		}
		if pic := meta.Picture(); pic != nil && len(pic.Data) > 0 {
			m.CoverKind, m.CoverHash = "embedded", hashBytes(pic.Data)
		}
	}
	if m.Title == "" {
		m.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if m.CoverKind == "" {
		m.CoverKind = "none"
		if sidecarCover(path) {
			m.CoverKind = "sidecar"
		}
	}
	m.LyricState = "none"
	if hasLyric(path) {
		m.LyricState = "present"
	}

	// 时长/采样：WAV/FLAC 精确，其余待 4-D 解码器补（08 §4.2 Scanner）。
	switch format {
	case "flac":
		if sr, bits, dur, ok := flacInfo(path); ok {
			m.SampleRate, m.BitDepth, m.DurationMS = sr, bits, dur
		}
	case "wav":
		if sr, bits, dur, ok := wavInfo(path); ok {
			m.SampleRate, m.BitDepth, m.DurationMS = sr, bits, dur
		}
	}
	if m.DurationMS > 0 && m.SizeBytes > 0 {
		m.BitrateKbps = m.SizeBytes * 8 / m.DurationMS
	}
	return m, nil
}

func readTags(path string) (tag.Metadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return tag.ReadFrom(f)
}

// flacInfo 从 STREAMINFO 取采样率/位深/时长。
func flacInfo(path string) (sr, bits, durMS int64, ok bool) {
	stream, err := flac.Open(path)
	if err != nil || stream.Info == nil || stream.Info.SampleRate == 0 {
		if stream != nil {
			_ = stream.Close()
		}
		return 0, 0, 0, false
	}
	defer stream.Close()
	info := stream.Info
	return int64(info.SampleRate), int64(info.BitsPerSample),
		int64(info.NSamples) * 1000 / int64(info.SampleRate), true
}

// wavInfo 解析 RIFF 的 fmt/data chunk 取采样率/位深/时长。
func wavInfo(path string) (sr, bits, durMS int64, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, 0, false
	}
	defer f.Close()
	h := make([]byte, 12)
	if _, err := io.ReadFull(f, h); err != nil || string(h[0:4]) != "RIFF" || string(h[8:12]) != "WAVE" {
		return 0, 0, 0, false
	}
	var rate, byteRate, bps uint32
	data := int64(-1)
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
				return 0, 0, 0, false
			}
			rate = binary.LittleEndian.Uint32(b[4:8])
			byteRate = binary.LittleEndian.Uint32(b[8:12])
			bps = uint32(binary.LittleEndian.Uint16(b[14:16]))
			if size > 16 {
				_, _ = f.Seek(int64(size-16), io.SeekCurrent)
			}
		case "data":
			data = int64(size)
		default:
			_, _ = f.Seek(int64(size+size%2), io.SeekCurrent)
		}
		if rate != 0 && data >= 0 {
			break
		}
	}
	if rate == 0 || byteRate == 0 || data < 0 {
		return 0, 0, 0, false
	}
	return int64(rate), int64(bps), data * 1000 / int64(byteRate), true
}

func sidecarCover(path string) bool {
	d := filepath.Dir(path)
	for _, n := range []string{"cover.jpg", "cover.jpeg", "cover.png"} {
		if _, err := os.Stat(filepath.Join(d, n)); err == nil {
			return true
		}
	}
	return false
}

func hasLyric(path string) bool {
	_, err := os.Stat(strings.TrimSuffix(path, filepath.Ext(path)) + ".lrc")
	return err == nil
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:32]
}
