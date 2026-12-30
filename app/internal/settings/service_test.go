package settings

import (
	"testing"

	"swallowmusic/internal/storage"
)

func newSvc(t *testing.T) *Service {
	t.Helper()
	db, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return New(db)
}

func TestDefaultsFallback(t *testing.T) {
	s := newSvc(t)
	if got := s.String("theme", "system"); got != "system" {
		t.Errorf("未设应回落默认，得 %q", got)
	}
	if !s.Bool("zebra", true) {
		t.Error("zebra 默认应 true")
	}
	if s.Int("volume", 100) != 100 {
		t.Error("volume 默认应 100")
	}
}

func TestSetRoundtrip(t *testing.T) {
	s := newSvc(t)
	if err := s.Set("theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if got := s.String("theme", "system"); got != "dark" {
		t.Errorf("theme=%q want dark", got)
	}
	if err := s.Set("zebra", false); err != nil {
		t.Fatal(err)
	}
	if s.Bool("zebra", true) {
		t.Error("zebra 应持久化为 false")
	}
}

func TestReset(t *testing.T) {
	s := newSvc(t)
	_ = s.Set("buffer", 999)
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if s.Int("buffer", 0) != 512 {
		t.Errorf("恢复默认后 buffer=%d want 512", s.Int("buffer", 0))
	}
}

func TestPersistAcrossInstancesAndResetClearsExtra(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s1 := New(db)
	if err := s1.Set("device", "dev-x"); err != nil {
		t.Fatal(err)
	}
	if err := s1.Set("buffer", 1024); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	db2, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	s2 := New(db2)
	if got := s2.String("device", ""); got != "dev-x" {
		t.Fatalf("新实例应读到已持久化设置：%q", got)
	}
	if got := s2.Int("buffer", 0); got != 1024 {
		t.Fatalf("新实例 buffer=%d want 1024", got)
	}
	if err := s2.Reset(); err != nil {
		t.Fatal(err)
	}
	if got := s2.String("device", ""); got != "" {
		t.Fatalf("恢复默认后额外键应清除，读到 %q", got)
	}
	if got := s2.Int("buffer", 0); got != 512 {
		t.Fatalf("恢复默认后 buffer=%d want 512", got)
	}
}
