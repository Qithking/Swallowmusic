package audio

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenWav(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	writePCM(t, path, 44100, 2, 16, []float32{0, 0.5, -0.5, 0.25, 0.1, 0})
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.SampleRate() != 44100 || d.Channels() != 2 {
		t.Fatalf("格式=%d/%d", d.SampleRate(), d.Channels())
	}
	buf := make([]float32, 6)
	n, _ := d.Read(buf)
	if n != 6 {
		t.Fatalf("读 %d want 6", n)
	}
	if math.Abs(float64(buf[1])-0.5) > 0.01 {
		t.Errorf("样本[1]=%v want≈0.5", buf[1])
	}
}

func TestOpenAlac(t *testing.T) {
	path := "/tmp/codec-verify/samples/alac.m4a"
	if _, err := os.Stat(path); err != nil {
		t.Skip("无 alac 样本")
	}
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.SampleRate() == 0 || d.Channels() == 0 {
		t.Fatalf("alac 格式无效: %d/%d", d.SampleRate(), d.Channels())
	}
	buf := make([]float32, 4096)
	n, _ := d.Read(buf)
	if n <= 0 {
		t.Fatal("alac 应产出 PCM")
	}
	var sum float64
	for _, v := range buf[:n] {
		sum += math.Abs(float64(v))
	}
	if sum == 0 {
		t.Error("alac PCM 全零")
	}
	t.Logf("alac rate=%d ch=%d bits=%d read=%d", d.SampleRate(), d.Channels(), d.BitDepth(), n)
}

func TestOpenUnsupported(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "x.txt")); err != ErrUnsupportedFormat {
		t.Fatalf("非支持格式应 ErrUnsupportedFormat，得 %v", err)
	}
}

func TestOpenFormats(t *testing.T) {
	for _, p := range []string{
		"/tmp/codec-verify/samples/test.aiff",
		"/tmp/codec-verify/samples/test.opus",
		"/tmp/codec-verify/samples/test.flac",
		"/tmp/codec-verify/samples/test.mp3",
		"/tmp/codec-verify/samples/alac.m4a",
	} {
		p := p
		t.Run(filepath.Base(p), func(t *testing.T) {
			if _, err := os.Stat(p); err != nil {
				t.Skip("无样本")
			}
			d, err := Open(p)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if d.SampleRate() == 0 || d.Channels() == 0 {
				t.Fatalf("格式无效: %d/%d", d.SampleRate(), d.Channels())
			}
			buf := make([]float32, 4096)
			n, _ := d.Read(buf)
			if n <= 0 {
				t.Fatal("无 PCM 输出")
			}
			var sum float64
			for _, v := range buf[:n] {
				sum += math.Abs(float64(v))
			}
			if sum == 0 {
				t.Error("PCM 全零")
			}
			t.Logf("%s rate=%d ch=%d bits=%d n=%d", filepath.Base(p), d.SampleRate(), d.Channels(), d.BitDepth(), n)
		})
	}
}
