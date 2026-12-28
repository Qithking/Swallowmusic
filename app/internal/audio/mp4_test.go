package audio

import (
	"os"
	"testing"

	"github.com/gen2brain/aac"
)

func TestParseMP4Audio(t *testing.T) {
	path := "/System/Library/CoreServices/Language Chooser.app/Contents/Resources/VOInstructions-en-IN.m4a"
	if _, err := os.Stat(path); err != nil {
		t.Skip("无系统 m4a 样本")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	a, err := ParseMP4Audio(f, st.Size())
	if err != nil {
		t.Fatal(err)
	}
	if a.SampleRate == 0 || a.Channels == 0 {
		t.Fatalf("采样格式无效: %d/%d", a.SampleRate, a.Channels)
	}
	if len(a.Config) == 0 {
		t.Fatal("AudioSpecificConfig 应非空")
	}
	if len(a.Samples) == 0 {
		t.Fatal("应有 sample 表")
	}
	t.Logf("codec=%s rate=%d ch=%d asc=%dB samples=%d", a.Codec, a.SampleRate, a.Channels, len(a.Config), len(a.Samples))

	// 联合验证：demux 出的 ASC + 首个 AU 能被 gen2brain/aac 解码出 PCM
	if a.Codec == "aac" {
		cfg, err := aac.ParseConfig(a.Config)
		if err != nil {
			t.Fatalf("ParseConfig: %v", err)
		}
		au := make([]byte, a.Samples[0].Size)
		if _, err := f.ReadAt(au, a.Samples[0].Offset); err != nil {
			t.Fatal(err)
		}
		dec, err := aac.NewDecoder(cfg)
		if err != nil {
			t.Fatalf("NewDecoder: %v", err)
		}
		pcm, err := dec.Decode(nil, au)
		if err != nil {
			t.Fatalf("Decode: %v", err)
		}
		if len(pcm) == 0 {
			t.Fatal("解码应产出 PCM 样本")
		}
		t.Logf("首 AU 解码 %d float32 样本", len(pcm))
	}
}

func TestParseMP4RejectsNonMP4(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/x.bin"
	if err := os.WriteFile(path, []byte("not an mp4 file at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(path)
	defer f.Close()
	if _, err := ParseMP4Audio(f, 20); err != ErrNotMP4 {
		t.Fatalf("非 MP4 应 ErrNotMP4，得 %v", err)
	}
}
