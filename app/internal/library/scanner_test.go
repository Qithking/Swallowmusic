package library

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func writeWav(t *testing.T, path string, rate, bits, ch, seconds int) {
	t.Helper()
	blockAlign := ch * bits / 8
	dataLen := rate * seconds * blockAlign
	var b bytes.Buffer
	le := binary.LittleEndian
	b.WriteString("RIFF")
	_ = binary.Write(&b, le, uint32(36+dataLen))
	b.WriteString("WAVE")
	b.WriteString("fmt ")
	_ = binary.Write(&b, le, uint32(16))
	_ = binary.Write(&b, le, uint16(1)) // PCM
	_ = binary.Write(&b, le, uint16(ch))
	_ = binary.Write(&b, le, uint32(rate))
	_ = binary.Write(&b, le, uint32(rate*blockAlign)) // byteRate
	_ = binary.Write(&b, le, uint16(blockAlign))
	_ = binary.Write(&b, le, uint16(bits))
	b.WriteString("data")
	_ = binary.Write(&b, le, uint32(dataLen))
	b.Write(make([]byte, dataLen))
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSupported(t *testing.T) {
	for _, p := range []string{"a.mp3", "a.FLAC", "a.m4a", "a.wav", "a.opus", "a.ogg", "a.aiff"} {
		if !Supported(p) {
			t.Errorf("%s 应支持", p)
		}
	}
	for _, p := range []string{"a.txt", "a.zip", "a", "a.flac.bak"} {
		if Supported(p) {
			t.Errorf("%s 不应支持", p)
		}
	}
}

func TestScanWav(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "夜航.wav")
	writeWav(t, path, 44100, 16, 2, 3)
	m, err := Scan(path)
	if err != nil {
		t.Fatal(err)
	}
	if m.Format != "wav" {
		t.Errorf("Format=%q", m.Format)
	}
	if m.SampleRate != 44100 || m.BitDepth != 16 {
		t.Errorf("采样=%d/%d", m.SampleRate, m.BitDepth)
	}
	if m.DurationMS < 2900 || m.DurationMS > 3100 {
		t.Errorf("时长=%dms, want≈3000", m.DurationMS)
	}
	if m.Title != "夜航" {
		t.Errorf("无标签应回退文件名，得 %q", m.Title)
	}
	if m.CoverKind != "none" || m.LyricState != "none" {
		t.Errorf("封面=%q 歌词=%q", m.CoverKind, m.LyricState)
	}
}

func TestScanDetectsLyricAndCover(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "song.wav")
	writeWav(t, path, 48000, 24, 1, 2)
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte("[00:01]hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cover.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Scan(path)
	if err != nil {
		t.Fatal(err)
	}
	if m.LyricState != "present" {
		t.Errorf("同名 .lrc 应识别为 present")
	}
	if m.CoverKind != "sidecar" {
		t.Errorf("同目录 cover.jpg 应识别为 sidecar")
	}
}

func TestScanUnsupported(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(path, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Scan(path)
	if err != ErrUnsupported || !m.Unsupported {
		t.Fatalf("非音频应 ErrUnsupported，得 err=%v unsupported=%v", err, m.Unsupported)
	}
}

func TestScanUnreadable(t *testing.T) {
	if _, err := Scan(filepath.Join(t.TempDir(), "missing.flac")); err != ErrUnreadable {
		t.Fatalf("缺失文件应 ErrUnreadable，得 %v", err)
	}
}
