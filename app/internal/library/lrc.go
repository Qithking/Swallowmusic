package library

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// LRCLine 一行歌词：起始时间 + 文本（R10）。
type LRCLine struct {
	Time time.Duration
	Text string
}

// lrcTag 匹配 [mm:ss.xx] 时间标签（分:秒，秒可带 1-3 位小数）。
var lrcTag = regexp.MustCompile(`\[(\d{1,3}):([0-5]?\d(?:\.\d{1,3})?)\]`)

// DecodeLRC 自动识别 UTF-8 / GBK 并解码为字符串（R10 ①）。
func DecodeLRC(raw []byte) string {
	if utf8.Valid(raw) {
		return string(raw)
	}
	if dec, _, err := transform.Bytes(simplifiedchinese.GBK.NewDecoder(), raw); err == nil && utf8.Valid(dec) {
		return string(dec)
	}
	return string(raw)
}

// ParseLRC 解析 LRC 文本为按时间升序的行（R10）。支持一行多个时间标签共用同一文本；
// 无时间标签的行（元信息 / 纯文本）忽略。
func ParseLRC(text string) []LRCLine {
	var out []LRCLine
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		locs := lrcTag.FindAllStringSubmatchIndex(line, -1)
		if len(locs) == 0 {
			continue
		}
		content := strings.TrimSpace(line[locs[len(locs)-1][1]:])
		for _, loc := range locs {
			out = append(out, LRCLine{Time: parseStamp(line[loc[2]:loc[3]], line[loc[4]:loc[5]]), Text: content})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	return out
}

// parseStamp 把 分:秒 组合成时长。
func parseStamp(min, sec string) time.Duration {
	m, _ := strconv.Atoi(min)
	s, _ := strconv.ParseFloat(sec, 64)
	return time.Duration(float64(m)*float64(time.Minute) + s*float64(time.Second))
}

// CurrentIndex 返回 pos 时刻对应歌词行下标（最后一条 Time<=pos），无则 -1（R10 ①②）。
func CurrentIndex(lines []LRCLine, pos time.Duration) int {
	idx := -1
	for i, l := range lines {
		if l.Time <= pos {
			idx = i
		} else {
			break
		}
	}
	return idx
}

// ReadLyric 读取曲目同名 .lrc 并解析（R10）：无文件返回 nil,nil（无歌词态，不报错）。
func ReadLyric(trackPath string) ([]LRCLine, error) {
	raw, err := os.ReadFile(strings.TrimSuffix(trackPath, filepath.Ext(trackPath)) + ".lrc")
	if err != nil {
		return nil, nil
	}
	return ParseLRC(DecodeLRC(raw)), nil
}
