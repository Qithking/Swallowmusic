package library

import (
	"os"
	"path/filepath"

	"github.com/dhowden/tag"
)

// CoverBytes 取曲目封面字节：内嵌优先，回退同目录 cover/folder.jpg|png（R09/R15 封面）。
func CoverBytes(path string) []byte {
	if f, err := os.Open(path); err == nil {
		if m, err := tag.ReadFrom(f); err == nil {
			if p := m.Picture(); p != nil && len(p.Data) > 0 {
				_ = f.Close()
				return p.Data
			}
		}
		_ = f.Close()
	}
	dir := filepath.Dir(path)
	for _, n := range []string{"cover.jpg", "cover.jpeg", "cover.png", "folder.jpg", "folder.png"} {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil && len(b) > 0 {
			return b
		}
	}
	return nil
}
