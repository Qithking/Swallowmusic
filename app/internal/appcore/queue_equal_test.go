package appcore

import "testing"

// queueEqual 回归测试（时长真机 bug）：显示字段（Dur/Fmt/SR/Kbps/SizeMB/Title…）；变化必须判不等，否则重扫刷新后 signal 不通知、列表停留旧快照。
func TestQueueEqualDetectsDisplayChange(t *testing.T) {
	base := fakeTrack{ID: "1", Title: "雪线", Dur: 0, Fmt: "MP3", File: "雪线.mp3"}
	same := base
	if !queueEqual([]fakeTrack{base}, []fakeTrack{same}) {
		t.Fatal("完全相同的行应判等（避免无谓重渲染）")
	}
	for _, mut := range []struct {
		name string
		f    func(*fakeTrack)
	}{
		{"Dur 时长刷新", func(f *fakeTrack) { f.Dur = 371 }},
		{"Title 改名", func(f *fakeTrack) { f.Title = "雪线 (live)" }},
		{"Fmt 格式", func(f *fakeTrack) { f.Fmt = "FLAC" }},
		{"SR 采样率", func(f *fakeTrack) { f.SR = 48000 }},
		{"Kbps 码率", func(f *fakeTrack) { f.Kbps = 320 }},
		{"SizeMB 体积", func(f *fakeTrack) { f.SizeMB = 9.9 }},
		{"Year 年份", func(f *fakeTrack) { f.Year = 2025 }},
		{"Album 专辑", func(f *fakeTrack) { f.Album = "新" }},
		{"Artist 艺人", func(f *fakeTrack) { f.Artist = "新" }},
		{"File 文件名", func(f *fakeTrack) { f.File = "b.mp3" }},
		{"BadgeColor 徽标色", func(f *fakeTrack) { f.BadgeColor = 0x123456 }},
		{"Fav 收藏标记", func(f *fakeTrack) { f.Fav = true }},
	} {
		t.Run(mut.name, func(t *testing.T) {
			b := base
			mut.f(&b)
			if queueEqual([]fakeTrack{base}, []fakeTrack{b}) {
				t.Fatalf("%s 变化被 queueEqual 忽略（红=真机 0:00 根因）", mut.name)
			}
		})
	}
}
