package library

import (
	"os"
	"path/filepath"
	"testing"
)

// 扫描时长回归测试：R01② 全 8 格式扫描后 DurationMS 必须为正（真机反馈 mp3/opus/aac/aiff 显示 0:00 的锁定）。
func TestScanDurationAllFormats(t *testing.T) {
	for _, p := range []string{
		"/tmp/swallow-test/夜航.flac",
		"/tmp/swallow-test/雪线.mp3",
		"/tmp/swallow-test/松林.opus",
		"/tmp/swallow-test/潮汐.m4a",
		"/tmp/swallow-test/夜航.aiff",
		"/tmp/swallow-test/潮汐.ogg",
	} {
		p := p
		t.Run(filepath.Base(p), func(t *testing.T) {
			if _, err := os.Stat(p); err != nil {
				t.Skip("无样本")
			}
			m, err := Scan(p)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			t.Logf("%s format=%s duration=%dms sr=%d", filepath.Base(p), m.Format, m.DurationMS, m.SampleRate)
			if m.DurationMS <= 0 {
				t.Fatalf("DurationMS=%d 应为正 (%s)", m.DurationMS, m.Format)
			}
		})
	}
}
