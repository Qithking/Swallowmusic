package appcore

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"swallowmusic/internal/audio"
)

// 设置项响应式与恢复默认回归（2026-12-30 用户反馈：很多设置项点击无效/响应慢）。
func TestSettingsControlsReactiveAndReset(t *testing.T) {
	st, app, _ := newCRApp(t)
	showSettings(st)
	app.Settle()
	ss := app.Surface("id:settings-root")
	app.Settle()

	// 外观：动效开关点击后视觉即时切换（不再是点击无反应）
	motionBtn := ss.Find("id:swMotion")
	if motionBtn == nil {
		t.Fatal("外观组缺少 swMotion")
	}
	if motionBtn.Style.Background != core.RGB(cAccent) {
		t.Fatalf("swMotion 初始应为开启态，bg=%v", motionBtn.Style.Background)
	}
	ss.Press("id:swMotion")
	app.Settle()
	if st.setSvc.Bool("motion", true) {
		t.Fatal("点击后 motion 应保存为 false")
	}
	motionBtn = ss.Find("id:swMotion")
	if motionBtn.Style.Background == core.RGB(cAccent) {
		t.Fatal("关闭动效后开关样式应立即变为关闭态（响应式刷新）")
	}

	// 切到音频组：输出设备应为下拉选择器，而不是平铺按钮列表
	ss.Press("id:navAudio")
	app.Settle()
	if ss.Find("id:selDevice") == nil {
		t.Fatal("音频组输出设备应为下拉选择器 selDevice")
	}
	if ss.Exists("id:dev-test-a") {
		t.Fatal("旧的平铺设备按钮应移除")
	}
	st.devList.Set([]audio.Device{{ID: "dev-test-a", Name: "扬声器"}, {ID: "dev-test-b", Name: "耳机", Default: true}})
	app.Settle()
	devDrop := ss.Find("id:selDevice")
	if devDrop == nil {
		t.Fatal("设备下拉未渲染")
	}
	// 缓冲档位分段选择即时刷新选中态
	ss.Press("id:msegBuffer-2")
	app.Settle()
	if got := st.setSvc.Int("buffer", 0); got != 1024 {
		t.Fatalf("缓冲设置 = %d, want 1024", got)
	}
	if b := ss.Find("id:msegBuffer-2"); b == nil || b.Style.Background != core.RGB(cAccent) {
		t.Fatal("选中的缓冲档位应立即高亮")
	}
	// 打开下拉并选择第二个设备（系统默认=0，扬声器=1，耳机=2）
	ss.Press("id:selDevice")
	app.Settle()
	if ss.Find("id:selDevice-2") == nil {
		t.Fatalf("设备下拉未列出选项（root 缺 selDevice-2）")
	}
	ss.Press("id:selDevice-2")
	app.Settle()
	if got := st.setSvc.String("device", ""); got != "dev-test-b" {
		t.Fatalf("设备选择未保存：device=%q", got)
	}

	// 播放组：默认模式选择立即生效并刷新
	ss.Press("id:navPlayback")
	app.Settle()
	ss.Press("id:msegDefaultMode-2")
	app.Settle()
	if got := st.setSvc.String("defaultMode", ""); got != "one" {
		t.Fatalf("defaultMode=%q want one", got)
	}
	if b := ss.Find("id:msegDefaultMode-2"); b == nil || b.Style.Background != core.RGB(cAccent) {
		t.Fatal("选中的播放模式应立即高亮")
	}

	// 快捷键改绑后恢复默认设置：快捷键应回到默认
	if persist, err := st.keys.Set("h1", "ctrl+k"); err == nil {
		st.saveSetting("hotkeys", persist)
	} else {
		t.Fatalf("改绑快捷键失败：%v", err)
	}

	// 底栏「恢复默认」：点击生效，所有设置回落默认并刷新运行态
	ss.Press("id:btnSetReset")
	app.Settle()
	if st.setSvc.Bool("motion", false) != true {
		t.Fatal("恢复默认后 motion 应回到 true")
	}
	if got := st.setSvc.Int("buffer", 0); got != 512 {
		t.Fatalf("恢复默认后 buffer=%d want 512", got)
	}
	if got := st.setSvc.String("device", ""); got != "" {
		t.Fatalf("恢复默认后 device=%q want 空", got)
	}
	if got := st.setSvc.String("defaultMode", ""); got != "order" {
		t.Fatalf("恢复默认后 defaultMode=%q want order", got)
	}
	if st.keys.ComboOf("h1") != "space" {
		t.Fatalf("恢复默认后 h1=%q want space", st.keys.ComboOf("h1"))
	}
	if st.zebra.Get() != true || st.spectrumMode.Get() != "on" {
		t.Fatalf("恢复默认后运行态未同步：zebra=%v spectrum=%s", st.zebra.Get(), st.spectrumMode.Get())
	}
	// 恢复默认后音效开关也应回到开启态
	if ss.Find("id:navAudio") != nil {
		ss.Press("id:navAudio")
		app.Settle()
		if b := ss.Find("id:swGapless"); b == nil || b.Style.Background != core.RGB(cAccent) {
			t.Fatal("恢复默认后 Gapless 开关应显示开启")
		}
	}
}

// 音乐库耗时操作后台执行：不阻塞事件循环，完成后清除忙碌态并刷新文件夹列表。
func TestLibraryTaskRunsAsyncAndClearsBusy(t *testing.T) {
	st, app, _ := newCRApp(t)
	dir := t.TempDir()
	start := time.Now()
	st.addFolderPaths([]string{dir})
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("addFolderPaths 不应同步阻塞 UI 线程")
	}
	if st.libBusy == nil || st.libBusy.GetUntracked() == "" {
		t.Fatal("后台任务进行中应设置 libBusy 提示")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.Settle()
		if st.libBusy.GetUntracked() == "" && len(st.folders.Get()) == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("后台添加文件夹未在超时内完成：busy=%q folders=%d", st.libBusy.GetUntracked(), len(st.folders.Get()))
}
