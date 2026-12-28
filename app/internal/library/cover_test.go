package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCoverBytesSidecar(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "s.mp3")
	if err := os.WriteFile(song, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cover.jpg"), []byte("JPEGDATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := CoverBytes(song); string(got) != "JPEGDATA" {
		t.Errorf("sidecar 封面应读到，得 %q", got)
	}
	empty := t.TempDir()
	if got := CoverBytes(filepath.Join(empty, "none.mp3")); got != nil {
		t.Errorf("无封面应 nil，得 %d 字节", len(got))
	}
}
