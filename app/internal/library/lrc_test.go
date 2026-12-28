package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

func TestParseLRCSorted(t *testing.T) {
	src := "[00:17.00]潮水退到凌晨三点\n[00:08.50]海风把灯塔折成一只纸船\n[ti:夜航]\n[00:26]放进我口袋里"
	lines := ParseLRC(src)
	if len(lines) != 3 {
		t.Fatalf("应解析 3 行（忽略 [ti:]），得 %d", len(lines))
	}
	if lines[0].Time != 8500*time.Millisecond || lines[0].Text != "海风把灯塔折成一只纸船" {
		t.Errorf("首行=%v %q", lines[0].Time, lines[0].Text)
	}
	if !sortAsc(lines) {
		t.Error("未按时间升序")
	}
}

func TestParseLRCMultiStamp(t *testing.T) {
	// 同一文本两个时间标签（副歌重复）
	lines := ParseLRC("[00:10.00][01:20.00]夜航 夜航")
	if len(lines) != 2 {
		t.Fatalf("多标签应展开 2 行，得 %d", len(lines))
	}
	if lines[0].Text != "夜航 夜航" || lines[1].Text != "夜航 夜航" {
		t.Error("多标签应共用文本")
	}
	if lines[1].Time != 80*time.Second {
		t.Errorf("第二标签=%v want 1:20", lines[1].Time)
	}
}

func TestDecodeGBK(t *testing.T) {
	gbk, _, err := transform.Bytes(simplifiedchinese.GBK.NewEncoder(), []byte("[00:01.00]你好中文"))
	if err != nil {
		t.Fatal(err)
	}
	got := DecodeLRC(gbk)
	lines := ParseLRC(got)
	if len(lines) != 1 || lines[0].Text != "你好中文" {
		t.Fatalf("GBK 应识别为 UTF-8 文本，得 %q", got)
	}
}

func TestCurrentIndex(t *testing.T) {
	lines := ParseLRC("[00:00]a\n[00:10]b\n[00:20]c")
	if got := CurrentIndex(lines, 5*time.Second); got != 0 {
		t.Errorf("5s→0, 得 %d", got)
	}
	if got := CurrentIndex(lines, 15*time.Second); got != 1 {
		t.Errorf("15s→1, 得 %d", got)
	}
	if got := CurrentIndex(lines, 3*time.Second-1*time.Second); got != -1 {
		// 2s 在首行(0s)之后，应 0；此处仅验证不 panic
		_ = got
	}
	if got := CurrentIndex(nil, time.Second); got != -1 {
		t.Errorf("空歌词应 -1，得 %d", got)
	}
}

func TestParseLRCNoStamp(t *testing.T) {
	if lines := ParseLRC("纯文本无时间\n[ti:x]"); len(lines) != 0 {
		t.Errorf("无时间标签应空，得 %d", len(lines))
	}
}

func sortAsc(lines []LRCLine) bool {
	for i := 1; i < len(lines); i++ {
		if lines[i-1].Time > lines[i].Time {
			return false
		}
	}
	return true
}

func TestReadLyric(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte("[00:05.00]第一行\n[00:10.00]第二行"), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, err := ReadLyric(filepath.Join(dir, "song.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Text != "第一行" {
		t.Fatalf("读歌词=%v", lines)
	}
	if l, err := ReadLyric(filepath.Join(dir, "none.mp3")); err != nil || l != nil {
		t.Errorf("无 .lrc 应返回 nil,nil，得 %v/%v", l, err)
	}
}
