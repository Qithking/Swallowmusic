package appcore

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"swallowmusic/internal/library"
	"swallowmusic/internal/storage"
	"swallowmusic/internal/theme"
	"unicode/utf8"
)

// pruneLyricCache 清掉失效曲目的歌词缓存（R10/R14，失败只记日志不阻断）。
func (st *state) pruneLyricCache() {
	if st.lyricCache == nil {
		return
	}
	if _, err := st.lyricCache.PruneStale(); err != nil {
		log.Printf("storage: %v", err)
	}
}

// loadLyric 经 LyricsCacheRepo 读歌词（R10）：命中且指纹一致用缓存，否则读文件并回写。
func (st *state) loadLyric(t storage.Track) {
	if st.lyricCache == nil {
		lines, _ := library.ReadLyric(t.Path)
		st.lyricLines.Set(lines)
		return
	}
	lrcPath := strings.TrimSuffix(t.Path, filepath.Ext(t.Path)) + ".lrc"
	fi, statErr := os.Stat(lrcPath)
	if statErr != nil {
		_ = st.lyricCache.Evict(t.ID)
		st.lyricLines.Set(nil)
		return
	}
	entry, err := st.lyricCache.Get(t.ID)
	if err != nil {
		log.Printf("storage: %v", err)
	} else if entry != nil && entry.Path == lrcPath && entry.MTimeMS == fi.ModTime().UnixMilli() &&
		entry.SizeBytes == fi.Size() && entry.Content != "" {
		st.lyricLines.Set(library.ParseLRC(entry.Content))
		return
	}
	raw, readErr := os.ReadFile(lrcPath)
	if readErr != nil {
		st.lyricLines.Set(nil)
		return
	}
	content := library.DecodeLRC(raw)
	enc := "UTF-8"
	if !utf8.Valid(raw) {
		enc = "GBK"
	}
	if putErr := st.lyricCache.Put(&storage.LyricCacheEntry{
		TrackID: t.ID, Path: lrcPath, MTimeMS: fi.ModTime().UnixMilli(),
		SizeBytes: fi.Size(), Encoding: enc, Content: content,
	}); putErr != nil {
		log.Printf("storage: %v", putErr)
	}
	st.lyricLines.Set(library.ParseLRC(content))
}

// loadCover 读封面字节并驱动取色（R02/R13）：优先 color_cache，未命中后台 MMCQ 后回主线程应用。
func (st *state) loadCover(t storage.Track) {
	data := library.CoverBytes(t.Path)
	st.coverData = data
	st.cover.Set(data)
	key := t.CoverHash
	if key == "" {
		key = theme.HashCover(data)
	}
	st.coverKey = key
	st.pickCover(data, key)
}

// pickCover 按「封面取色强调」设置取色：关或无封面回落基线；旧封面结果过期则丢弃。
func (st *state) pickCover(data []byte, key string) {
	if len(data) == 0 || !st.cfgBool("colorPick", true) {
		st.applyTokens(theme.DefaultTokens())
		return
	}
	if st.colorCache != nil {
		var tok theme.ColorTokens
		if ok, err := st.colorCache.GetInto(key, &tok); err == nil && ok {
			st.applyTokens(tok)
			return
		}
	}
	if st.scope == nil {
		st.applyTokens(theme.Palette(data))
		return
	}
	go func() {
		tok := theme.Palette(data)
		st.scope.Post(func() {
			if key != st.coverKey { // 已切到别的封面，丢弃过期结果
				return
			}
			st.applyTokens(tok)
			if st.colorCache != nil {
				if err := st.colorCache.Put(key, tok); err != nil {
					log.Printf("storage: %v", err)
				}
			}
		})
	}()
}

// applyTokens 热替换运行时 accent 并通知窗口重建（只在主线程调用）。
func (st *state) applyTokens(tok theme.ColorTokens) {
	st.tokens = tok
	if tok.Accent != 0 {
		cAccent = tok.Accent
	}
	if st.palette != nil {
		st.palette.Set(tok)
	}
}

// applyColorPick 即时生效「封面取色强调」（R13 ①）：关→基线，开→按当前封面重取（R02）。
func (st *state) applyColorPick(on bool) {
	if !on {
		st.applyTokens(theme.DefaultTokens())
		return
	}
	st.pickCover(st.coverData, st.coverKey)
}
