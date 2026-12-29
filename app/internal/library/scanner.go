// Package library 音乐库扫描与元数据读取（R01/R08/R09/R10）。
package library

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/dhowden/tag"

	"swallowmusic/internal/audio"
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

	// 时长/采样：统一用 audio.ProbeMeta（容器/帧头元数据，R01②/R03）。
	if dur, sr, _, bits, ok := audio.ProbeMeta(path); ok {
		m.DurationMS = dur.Milliseconds()
		if sr > 0 {
			m.SampleRate = int64(sr)
		}
		if bits > 0 {
			m.BitDepth = int64(bits)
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
