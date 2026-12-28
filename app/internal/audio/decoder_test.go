package audio

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func writePCM(t *testing.T, path string, rate, ch, bits int, samples []float32) {
	t.Helper()
	var b bytes.Buffer
	le := binary.LittleEndian
	dataLen := len(samples) * bits / 8
	b.WriteString("RIFF")
	_ = binary.Write(&b, le, uint32(36+dataLen))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, le, uint32(16))
	_ = binary.Write(&b, le, uint16(1))
	_ = binary.Write(&b, le, uint16(ch))
	_ = binary.Write(&b, le, uint32(rate))
	_ = binary.Write(&b, le, uint32(rate*ch*bits/8))
	_ = binary.Write(&b, le, uint16(ch*bits/8))
	_ = binary.Write(&b, le, uint16(bits))
	b.WriteString("data")
	_ = binary.Write(&b, le, uint32(dataLen))
	for _, s := range samples {
		v := int16(s * 32767)
		_ = binary.Write(&b, le, v)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeWavRoundtrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	in := []float32{0, 0.5, -0.5, 1, -1, 0.25}
	writePCM(t, path, 44100, 2, 16, in)
	pcm, err := DecodeWav(path)
	if err != nil {
		t.Fatal(err)
	}
	if pcm.SampleRate != 44100 || pcm.Channels != 2 || pcm.BitDepth != 16 {
		t.Fatalf("格式=%d/%d/%d", pcm.SampleRate, pcm.Channels, pcm.BitDepth)
	}
	if len(pcm.Samples) != len(in) {
		t.Fatalf("样本数=%d want %d", len(pcm.Samples), len(in))
	}
	if pcm.Frames() != 3 {
		t.Fatalf("帧数=%d want 3", pcm.Frames())
	}
	for i, want := range in {
		if got := pcm.Samples[i]; got-want > 0.001 || want-got > 0.001 {
			t.Errorf("样本[%d]=%v want≈%v", i, got, want)
		}
	}
}

func TestDecodeWavRejectsNonWav(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(path, []byte("not a wav"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeWav(path); err != ErrNotWav {
		t.Fatalf("非 WAV 应 ErrNotWav，得 %v", err)
	}
}
