// Package library 音乐库扫描（R01）：文件夹增删、目录遍历、增量失效、进度上报。
package library

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"swallowmusic/internal/storage"
)

// 批量入库阈值：边扫边写，避免一次性堆积内存（R01 ①）。
const flushBatch = 200

// Service 音乐库服务，持有扫描所需的仓储。
type Service struct {
	db      *storage.DB
	folders *storage.FolderRepo
	tracks  *storage.TrackRepo
}

// NewService 建音乐库服务。
func NewService(db *storage.DB) *Service {
	return &Service{db: db, folders: storage.NewFolderRepo(db), tracks: storage.NewTrackRepo(db)}
}

// Progress 一次扫描的累计计数（R01 ①⑤）。
type Progress struct {
	Scanned, Added, Updated, Unsupported, Unreadable, Stale int
	Path                                                    string
	Done                                                    bool
}

// AddFolder 添加文件夹并立即扫描入库（R01）。
func (s *Service) AddFolder(path string) (storage.Folder, error) {
	f, err := s.folders.Add(path)
	if err != nil {
		return f, err
	}
	return f, s.Scan(f.ID, nil)
}

// RemoveFolder 移除文件夹并级联清理其曲目（R01 ③）。
func (s *Service) RemoveFolder(id int64) error { return s.folders.Remove(id) }

// Rescan 手动重新扫描指定文件夹（R01 ④）。
func (s *Service) Rescan(id int64) error { return s.Scan(id, nil) }

// Folders 列出全部音乐库文件夹。
func (s *Service) Folders() ([]storage.Folder, error) { return s.folders.List() }

// Scan 遍历文件夹：读元数据、批量入库、本次未再出现的置失效；onProgress 可为 nil。
func (s *Service) Scan(folderID int64, onProgress func(Progress)) error {
	f, err := s.folders.Get(folderID)
	if err != nil {
		return err
	}
	var (
		batch []storage.Track
		seen  = make(map[string]bool)
		prog  Progress
	)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		added, updated, err := s.tracks.UpsertBatch(batch)
		if err != nil {
			return err
		}
		prog.Added += added
		prog.Updated += updated
		batch = batch[:0]
		return nil
	}
	walkErr := filepath.WalkDir(f.Path, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			prog.Unreadable++ // 无权限/损坏目录项：计数跳过，不中断（R01 ⑤）
			return nil
		}
		if d.IsDir() || !Supported(path) {
			return nil
		}
		prog.Scanned++
		prog.Path = path
		m, serr := Scan(path)
		if errors.Is(serr, ErrUnsupported) {
			prog.Unsupported++
			return nil
		}
		if errors.Is(serr, ErrUnreadable) {
			prog.Unreadable++
			return nil
		}
		seen[filepath.Clean(path)] = true
		batch = append(batch, toTrack(f.ID, path, m))
		if len(batch) >= flushBatch {
			if err := flush(); err != nil {
				return err
			}
		}
		if onProgress != nil {
			onProgress(prog)
		}
		return nil
	})
	if walkErr != nil {
		return walkErr
	}
	if err := flush(); err != nil {
		return err
	}
	stale, err := s.tracks.MarkStaleByAbsence(f.ID, seen)
	if err != nil {
		return err
	}
	prog.Stale = stale
	prog.Done = true
	if onProgress != nil {
		onProgress(prog)
	}
	return nil
}

// toTrack 把扫描结果转为可入库的 Track（R01/R09）。
func toTrack(folderID int64, path string, m Metadata) storage.Track {
	return storage.Track{
		FolderID:    folderID,
		Path:        filepath.Clean(path),
		Title:       m.Title,
		Artist:      m.Artist,
		Album:       m.Album,
		Year:        int64(m.Year),
		TrackNo:     int64(m.TrackNo),
		DurationMS:  m.DurationMS,
		Format:      m.Format,
		SampleRate:  m.SampleRate,
		BitDepth:    m.BitDepth,
		BitrateKbps: m.BitrateKbps,
		SizeBytes:   m.SizeBytes,
		CoverKind:   m.CoverKind,
		CoverHash:   m.CoverHash,
		LyricState:  m.LyricState,
		MTimeMS:     m.MTimeMS,
		Unsupported: m.Unsupported,
		IndexedAt:   time.Now().UnixMilli(),
	}
}
