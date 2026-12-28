package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"swallowmusic/internal/library"
	"swallowmusic/internal/storage"
)

// fakeTrack 是原型 js/data.js 的静态假曲目（P3-2R 只做队列视图的 7 首）。
type fakeTrack struct {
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
	BadgeColor  uint32 // 0 = 不描边/弱文本（原型 formatColor 无值时）
	CurrentSong bool
}

// queueTracks 精确对齐原型 queue = ['t01','t03','t05','t02','t14','t08','t11']
// 与 R02 定稿截图（副行采样/码率/体积、格式徽标、时长）。
var queueTracks = []fakeTrack{
	{ID: "t01", Title: "夜航", Artist: "陈屿", Album: "潮间带", Year: 2023, Dur: 251, Fmt: "FLAC", SR: 96000, Kbps: 2580, SizeMB: 80.95, File: "夜航.flac", BadgeColor: 0x3564A2, CurrentSong: true},
	{ID: "t03", Title: "雪线以上", Artist: "周迟", Album: "高海拔录音", Year: 2024, Dur: 314, Fmt: "FLAC", SR: 192000, Kbps: 5161, SizeMB: 202.57, File: "雪线以上.flac", BadgeColor: 0x3564A2},
	{ID: "t05", Title: "松林无线电", Artist: "屿光", Album: "北纬四十度", Year: 2022, Dur: 275, Fmt: "OGG", SR: 48000, Kbps: 150, SizeMB: 5.16, File: "松林无线电.ogg", BadgeColor: 0x4B8B5B},
	{ID: "t02", Title: "晚风信箱", Artist: "林声", Album: "城南旧事", Year: 2021, Dur: 228, Fmt: "ALAC", SR: 44100, Kbps: 790, SizeMB: 22.52, File: "晚风信箱.m4a", BadgeColor: 0x86463C},
	{ID: "t14", Title: "潮汐表", Artist: "周迟", Album: "高海拔录音", Year: 2024, Dur: 301, Fmt: "FLAC", SR: 192000, Kbps: 5161, SizeMB: 194.18, File: "潮汐表.flac", BadgeColor: 0x3564A2},
	{ID: "t08", Title: "海底电话亭", Artist: "陈屿", Album: "潮间带", Year: 2023, Dur: 262, Fmt: "Opus", SR: 48000, Kbps: 131, SizeMB: 4.29, File: "海底电话亭.opus", BadgeColor: 0x39949D},
	{ID: "t11", Title: "灰色练习曲", Artist: "白鹭", Album: "室内乐计划", Year: 2019, Dur: 233, Fmt: "FLAC", SR: 96000, Kbps: 2580, SizeMB: 75.14, File: "灰色练习曲.flac"},
}

// fakeMode 是原型 MODES 的四种播放模式。
type fakeMode struct {
	Label string
	Icon  func() *core.SVG
}

var fakeModes = []fakeMode{
	{"顺序播放", lucide.ListOrdered},
	{"列表循环", lucide.Repeat},
	{"单曲循环", lucide.Repeat1},
	{"随机播放", lucide.Shuffle},
}

// lrcLine 是原型 l01 的逐行歌词（20 行，当前行索引 7 = 76s）。
type lrcLine struct {
	T    int // 秒
	Text string
}

var lrcL01 = []lrcLine{
	{0, "夜航"},
	{8, "词/曲：陈屿"},
	{17, "海风把灯塔折成一只纸船"},
	{26, "放进我口袋里 带着盐的味道"},
	{36, "潮水退到凌晨三点钟"},
	{46, "把白天的名字都还给了沙滩"},
	{57, "我沿着没有路灯的航线走"},
	{68, "沿着没有回音的航线走"},
	{80, "渔火一盏一盏 灭了又亮"},
	{92, "像谁在很远的地方 反复练习告别"},
	{105, "夜航 夜航"},
	{116, "把影子留在岸上 只带歌声出海"},
	{129, "夜航 夜航"},
	{140, "直到天边渗出第一封白色的信"},
	{154, "我在甲板上数完所有的浪"},
	{168, "才发现最远的一浪 是自己"},
	{183, "如果黎明不肯靠岸"},
	{197, "就把船翻过来 当作天空"},
	{214, "（间奏）"},
	{236, "夜航的人 不需要舵"},
}

const lrcCurrentIndex = 7

// fmtDur 把秒写成 m:ss。
func fmtDur(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// sumDur 把秒写成 00:31:04（汇总行口径）。
func sumDur(sec int) string {
	return fmt.Sprintf("%02d:%02d:%02d", sec/3600, (sec%3600)/60, sec%60)
}

// khz 把采样率写成 96 / 44.1（去掉 .0）。
func khz(sr int) string {
	s := strconv.FormatFloat(float64(sr)/1000, 'f', 1, 64)
	return strings.TrimSuffix(s, ".0")
}

// fmtSize 把 MB 写成两位小数。
func fmtSize(mb float64) string {
	return strconv.FormatFloat(mb, 'f', 2, 64)
}

// queueTotalDur / queueTotalSize 用于汇总行。
func queueTotalDur() int {
	total := 0
	for _, t := range queueTracks {
		total += t.Dur
	}
	return total
}

func queueTotalSize() float64 {
	total := 0.0
	for _, t := range queueTracks {
		total += t.SizeMB
	}
	return total
}

// queueSummary 汇总行：N首 · 总时长 / 总体积（读真队列视图模型）。
func queueSummary(list []fakeTrack) (string, string) {
	total, size := 0, 0.0
	for _, t := range list {
		total += t.Dur
		size += t.SizeMB
	}
	return fmt.Sprintf("%d首 · %s", len(list), sumDur(total)), fmtSize(size) + "MB"
}

// metaLine 是条目副行：专辑 · 采样率, 码率, 体积。
func metaLine(t fakeTrack) string {
	return fmt.Sprintf("%s · %s kHz, %d kbps, %s MB", t.Album, khz(t.SR), t.Kbps, fmtSize(t.SizeMB))
}

// displayFmt 库格式码 → 徽标显示名（对齐原型大小写）。
func displayFmt(format string) string {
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

// formatColor 格式 → 徽标色（对齐原型 formatColor 采样；0=弱文本无描边）。
func formatColor(format string) uint32 {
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

// viewTrack 把库曲目转为队列视图模型（含徽标色、当前标记）。
func viewTrack(t storage.Track, current bool) fakeTrack {
	return fakeTrack{
		ID:          strconv.FormatInt(t.ID, 10),
		Title:       t.Title,
		Artist:      t.Artist,
		Album:       t.Album,
		Year:        int(t.Year),
		Dur:         int(t.DurationMS / 1000),
		Fmt:         displayFmt(t.Format),
		SR:          int(t.SampleRate),
		Kbps:        int(t.BitrateKbps),
		SizeMB:      float64(t.SizeBytes) / 1e6,
		File:        filepath.Base(t.Path),
		BadgeColor:  formatColor(t.Format),
		CurrentSong: current,
	}
}

// demoLRC 演示歌词（无真 .lrc 时回退，对齐定稿 R02 歌词面板 20 行）。
func demoLRC() []library.LRCLine {
	out := make([]library.LRCLine, 0, len(lrcL01))
	for _, l := range lrcL01 {
		out = append(out, library.LRCLine{Time: time.Duration(l.T) * time.Second, Text: l.Text})
	}
	return out
}
