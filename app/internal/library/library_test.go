package library

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"swallowmusic/internal/storage"
)

func newLibService(t *testing.T) (*Service, *storage.DB) {
	t.Helper()
	db, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewService(db), db
}

func count(t *testing.T, db *storage.DB, view storage.View) int {
	t.Helper()
	n, err := storage.NewTrackRepo(db).Count(storage.QuerySpec{View: view})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestScanIngestsSkipsNonAudio(t *testing.T) {
	svc, db := newLibService(t)
	dir := t.TempDir()
	for i := 1; i <= 3; i++ {
		writeWav(t, filepath.Join(dir, fmt.Sprintf("t%d.wav", i)), 44100, 16, 2, 1)
	}
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddFolder(dir); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, storage.ViewLibrary); n != 3 {
		t.Fatalf("应入库 3 首、txt 不计，得 %d", n)
	}
}

func TestRescanNoDuplicates(t *testing.T) {
	svc, db := newLibService(t)
	dir := t.TempDir()
	for i := 1; i <= 4; i++ {
		writeWav(t, filepath.Join(dir, fmt.Sprintf("t%d.wav", i)), 48000, 24, 1, 1)
	}
	f, err := svc.AddFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Rescan(f.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, storage.ViewLibrary); n != 4 {
		t.Fatalf("重复扫描不应产生重复条目（R01 ④），得 %d", n)
	}
}

func TestScanMarksStaleOnMissing(t *testing.T) {
	svc, db := newLibService(t)
	dir := t.TempDir()
	keep := filepath.Join(dir, "keep.wav")
	gone := filepath.Join(dir, "gone.wav")
	writeWav(t, keep, 44100, 16, 2, 1)
	writeWav(t, gone, 44100, 16, 2, 1)
	f, err := svc.AddFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, storage.ViewLibrary); n != 2 {
		t.Fatalf("首次扫描应 2 首，得 %d", n)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	var prog Progress
	if err := svc.Scan(f.ID, func(p Progress) { prog = p }); err != nil {
		t.Fatal(err)
	}
	if prog.Stale != 1 {
		t.Fatalf("消失文件应标记 1 条失效（R01），得 %d", prog.Stale)
	}
	if n := count(t, db, storage.ViewLibrary); n != 1 {
		t.Fatalf("失效项库视图应滤除，得 %d", n)
	}
}

func TestRemoveFolderCascade(t *testing.T) {
	svc, db := newLibService(t)
	dir := t.TempDir()
	writeWav(t, filepath.Join(dir, "a.wav"), 44100, 16, 2, 1)
	writeWav(t, filepath.Join(dir, "b.wav"), 44100, 16, 2, 1)
	f, err := svc.AddFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveFolder(f.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, storage.ViewLibrary); n != 0 {
		t.Fatalf("移除文件夹应级联清曲目（R01 ③），得 %d", n)
	}
}
