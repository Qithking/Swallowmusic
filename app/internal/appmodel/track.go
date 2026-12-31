package appmodel

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"swallowmusic/internal/storage"
)

// FakeTrack 是原型 js/data.js 的静态假曲目（P3-2R 只做队列视图的 7 首）。
type FakeTrack struct {
	ID          string
	Title       string
	Artist      string
	Album       string
	Year        int
	Dur         int // 秒
	Fmt         string
	SR          int // Hz
	Kbps        int
	SizeMB      float64
	File        string
	BadgeColor  uint32 // 0 = 不描边/弱文本（原型 FormatColor 无值时）
	CurrentSong bool
	Fav         bool // 已收藏（音乐库/收藏标记）
}

// QueueTracks 精确对齐原型 queue = ['t01','t03','t05','t02','t14','t08','t11']；与 R02 定稿截图（副行采样/码率/体积、格式徽标、时长）。
var QueueTracks = []FakeTrack{
	{ID: "t01", Title: "夜航", Artist: "陈屿", Album: "潮间带", Year: 2023, Dur: 251, Fmt: "FLAC", SR: 96000, Kbps: 2580, SizeMB: 80.95, File: "夜航.flac", BadgeColor: 0x3564A2, CurrentSong: true},
	{ID: "t03", Title: "雪线以上", Artist: "周迟", Album: "高海拔录音", Year: 2024, Dur: 314, Fmt: "FLAC", SR: 192000, Kbps: 5161, SizeMB: 202.57, File: "雪线以上.flac", BadgeColor: 0x3564A2},
	{ID: "t05", Title: "松林无线电", Artist: "屿光", Album: "北纬四十度", Year: 2022, Dur: 275, Fmt: "OGG", SR: 48000, Kbps: 150, SizeMB: 5.16, File: "松林无线电.ogg", BadgeColor: 0x4B8B5B},
	{ID: "t02", Title: "晚风信箱", Artist: "林声", Album: "城南旧事", Year: 2021, Dur: 228, Fmt: "ALAC", SR: 44100, Kbps: 790, SizeMB: 22.52, File: "晚风信箱.m4a", BadgeColor: 0x86463C},
	{ID: "t14", Title: "潮汐表", Artist: "周迟", Album: "高海拔录音", Year: 2024, Dur: 301, Fmt: "FLAC", SR: 192000, Kbps: 5161, SizeMB: 194.18, File: "潮汐表.flac", BadgeColor: 0x3564A2},
	{ID: "t08", Title: "海底电话亭", Artist: "陈屿", Album: "潮间带", Year: 2023, Dur: 262, Fmt: "Opus", SR: 48000, Kbps: 131, SizeMB: 4.29, File: "海底电话亭.opus", BadgeColor: 0x39949D},
	{ID: "t11", Title: "灰色练习曲", Artist: "白鹭", Album: "室内乐计划", Year: 2019, Dur: 233, Fmt: "FLAC", SR: 96000, Kbps: 2580, SizeMB: 75.14, File: "灰色练习曲.flac"},
}

// FakeMode 是原型 MODES 的四种播放模式。
type FakeMode struct {
	Label string
	Icon  func() *core.SVG
}

var FakeModes = []FakeMode{
	{"顺序播放", lucide.ListOrdered},
	{"列表循环", lucide.Repeat},
	{"单曲循环", lucide.Repeat1},
	{"随机播放", lucide.Shuffle},
}

// ModeShuffle 是「随机播放」在 FakeModes 中的下标（R04，随机钮 shuffle↔order 切换目标）。
const ModeShuffle = 3

// FmtDur 把秒写成 m:ss。
func FmtDur(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// SumDur 把秒写成 00:31:04（汇总行口径）。
func SumDur(sec int) string {
	return fmt.Sprintf("%02d:%02d:%02d", sec/3600, (sec%3600)/60, sec%60)
}

// Khz 把采样率写成 96 / 44.1（去掉 .0）。
func Khz(sr int) string {
	s := strconv.FormatFloat(float64(sr)/1000, 'f', 1, 64)
	return strings.TrimSuffix(s, ".0")
}

// FmtSize 把 MB 写成两位小数。
func FmtSize(mb float64) string {
	return strconv.FormatFloat(mb, 'f', 2, 64)
}

// QueueTotalDur / QueueTotalSize 用于汇总行。
func QueueTotalDur() int {
	total := 0
	for _, t := range QueueTracks {
		total += t.Dur
	}
	return total
}

func QueueTotalSize() float64 {
	total := 0.0
	for _, t := range QueueTracks {
		total += t.SizeMB
	}
	return total
}

// QueueSummary 汇总行：N首 · 总时长 / 总体积（读真队列视图模型）。
func QueueSummary(list []FakeTrack) (string, string) {
	total, size := 0, 0.0
	for _, t := range list {
		total += t.Dur
		size += t.SizeMB
	}
	return fmt.Sprintf("%d首 · %s", len(list), SumDur(total)), FmtSize(size) + "MB"
}

// MetaLine 是条目副行：专辑 · 采样率, 码率, 体积。
func MetaLine(t FakeTrack) string {
	return fmt.Sprintf("%s · %s kHz, %d kbps, %s MB", t.Album, Khz(t.SR), t.Kbps, FmtSize(t.SizeMB))
}

// DisplayFmt 库格式码 → 徽标显示名（对齐原型大小写）。
func DisplayFmt(format string) string {
	switch strings.ToLower(format) {
	case "flac":
		return "FLAC"
	case "ogg":
		return "OGG"
	case "alac":
		return "ALAC"
	case "opus":
		return "Opus"
	case "aac":
		return "AAC"
	case "mp3":
		return "MP3"
	case "wav":
		return "WAV"
	case "aiff":
		return "AIFF"
	}
	return strings.ToUpper(format)
}

// FormatColor 格式 → 徽标色（对齐原型 FormatColor 采样；0=弱文本无描边）。
func FormatColor(format string) uint32 {
	switch strings.ToLower(format) {
	case "flac", "aac":
		return 0x3564A2
	case "ogg":
		return 0x4B8B5B
	case "alac":
		return 0x86463C
	case "opus":
		return 0x39949D
	case "mp3":
		return 0xB57F1F
	}
	return 0
}

// ViewTrack 把库曲目转为队列视图模型（含徽标色、当前标记）。
func ViewTrack(t storage.Track, current, fav bool) FakeTrack {
	return FakeTrack{
		ID:          strconv.FormatInt(t.ID, 10),
		Title:       t.Title,
		Artist:      t.Artist,
		Album:       t.Album,
		Year:        int(t.Year),
		Dur:         int(t.DurationMS / 1000),
		Fmt:         DisplayFmt(t.Format),
		SR:          int(t.SampleRate),
		Kbps:        int(t.BitrateKbps),
		SizeMB:      float64(t.SizeBytes) / 1e6,
		File:        filepath.Base(t.Path),
		BadgeColor:  FormatColor(t.Format),
		CurrentSong: current,
		Fav:         fav,
	}
}

// RowTitle 是列表行主标题：歌曲名 + 艺人名（无艺人时只显示歌曲名）。
func RowTitle(t FakeTrack) string {
	if t.Artist == "" {
		return t.Title
	}
	return fmt.Sprintf("%s - %s", t.Title, t.Artist)
}
