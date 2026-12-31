package appcore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"swallowmusic/internal/update"
)

// waitFor 轮询断言（headless 异步 goroutine 结果回投 UI 线程后再判）。
func waitFor(t *testing.T, app interface{ Settle() }, cond func() bool, fail string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.Settle()
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(fail)
}

// R21：设置导航第 6 组「关于」——应用卡片、通道分段持久化、检查更新入口。
func TestSettingsAboutGroup(t *testing.T) {
	st, app, _ := newCRApp(t)
	orig := st.upd.LatestFn
	defer func() { st.upd.LatestFn = orig }()
	st.upd.LatestFn = func(context.Context, string, string) (*update.Release, error) {
		lines := make([]string, 24)
		for i := range lines {
			lines[i] = "- 软件更新弹窗条目 " + strconv.Itoa(i+1)
		}
		return &update.Release{TagName: "v9.9.0", Body: strings.Join(lines, "\n")}, nil
	}
	showSettings(st)
	app.Settle()
	ss := app.Surface("id:settings-root")
	app.Settle()
	if ss.Find("id:navAbout") == nil {
		t.Fatal("设置导航缺「关于」组（R21）")
	}
	ss.Press("id:navAbout")
	app.Settle()
	if g := st.setGroup.GetUntracked(); g != "about" {
		t.Fatalf("setGroup = %q, want about", g)
	}
	if ss.Find("id:aboutCard") == nil || ss.Find("id:aboutVersion") == nil {
		t.Fatal("关于组缺应用卡片/版本行")
	}
	if v := ss.Find("id:aboutVersion").Text; v != "v"+currentAppVersion() {
		t.Fatalf("版本行应只显示版本号，实际 %q", v)
	}
	if ss.Find("id:aboutIcon") == nil {
		t.Fatal("关于卡片缺应用图标（rev.8）")
	}
	// 更新源/更新版本分段（R22 ①②）：点击即持久化。
	if ss.Find("id:msegUpdateSource") == nil || ss.Find("id:msegUpdateChannel") == nil {
		t.Fatal("关于组缺更新源/更新版本分段")
	}
	ss.Press("id:msegUpdateSource-1")
	app.Settle()
	if got := st.setSvc.String("updateSource", "github"); got != "ghproxy" {
		t.Fatalf("updateSource = %q, want ghproxy", got)
	}
	ss.Press("id:msegUpdateChannel-1")
	app.Settle()
	if got := st.setSvc.String("updateChannel", "stable"); got != "beta" {
		t.Fatalf("updateChannel = %q, want beta", got)
	}
	if b := ss.Find("id:msegUpdateSource-1"); b == nil || b.Style.Background != core.RGB(cAccent) {
		t.Fatal("选中的更新源分段应立即高亮（响应式）")
	}
	// 检查更新 → 打开独立弹窗并自动检查（R22 ③）。
	ss.Press("id:btnCheckUpdate")
	app.Settle()
	if st.updWin == nil {
		t.Fatal("更新弹窗未创建")
	}
	waitFor(t, app, func() bool { return st.updPhase.GetUntracked() == "found" }, "弹窗未到 found，实际 "+st.updPhase.GetUntracked())
	us := app.Surface("id:update-root")
	if us == nil {
		t.Fatal("update-root 面不可达")
	}
	if us.Find("id:updRelName") == nil || us.Find("id:btnUpdDownload") == nil {
		t.Fatal("found 态缺版本卡片/下载钮")
	}
	if us.Find("id:updAppIcon") == nil {
		t.Fatal("弹窗信息头缺应用图标（rev.8）")
	}
	if n := us.Find("id:updRelNotes"); n == nil || n.Content.Height <= n.Frame.Size.Height {
		t.Fatalf("found 态更新说明应为 150px 封顶且内容可滚动（rev.8），实际 %+v", n)
	}
	// 通道设置随弹窗徽标透出。
	if bs := us.Find("id:updChBadge-text"); bs == nil || !strings.Contains(bs.Text, "测试") {
		t.Fatalf("弹窗应显示测试通道徽标，实际 %+v", bs)
	}
}

// R22 全链：found → downloading（进度）→ ready（SHA-256 校验）→ 安装降级（deb 手动）。
func TestUpdateDownloadAndManualInstall(t *testing.T) {
	st, app, _ := newCRApp(t)
	payload := []byte(strings.Repeat("Z", 300*1024))
	sum := sha256.Sum256(payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, ".sha256"):
			_, _ = w.Write([]byte(hex.EncodeToString(sum[:]) + "  x.dmg\n"))
		default:
			_, _ = w.Write(payload)
		}
	}))
	defer srv.Close()

	origFn, origOS, origEnv := st.upd.LatestFn, st.upd.GOOS, st.upd.Env
	defer func() { st.upd.LatestFn, st.upd.GOOS, st.upd.Env = origFn, origOS, origEnv }()
	st.upd.LatestFn = func(context.Context, string, string) (*update.Release, error) {
		return &update.Release{
			TagName: "v9.9.0", Name: "SwallowMusic 9.9.0", PublishedAt: "2026-12-31T00:00:00Z",
			Body:   "- 新增更新弹窗\n- 关于组",
			Assets: []update.Asset{{Name: "swallowmusic-9.9.0-macos-arm64.dmg", Size: int64(len(payload)), BrowserDownloadURL: srv.URL + "/a.dmg"}},
		}, nil
	}
	st.upd.GOOS = "darwin"
	st.upd.GOARCH = "arm64"

	st.checkUpdates()
	waitFor(t, app, func() bool { return st.updPhase.GetUntracked() == "found" }, "未到 found")
	if a := st.updAsset.GetUntracked(); a == nil || !strings.Contains(a.Name, "macos-arm64.dmg") {
		t.Fatalf("应按平台选包，实际 %+v", a)
	}

	// 下载 → ready（校验通过，临时文件在位）。
	st.startUpdateDownload()
	waitFor(t, app, func() bool { return st.updPhase.GetUntracked() == "ready" }, "未到 ready，phase="+st.updPhase.GetUntracked()+" err="+st.updErr.GetUntracked())
	if st.updFile == "" {
		t.Fatal("ready 后应记录安装包路径")
	}
	defer os.Remove(st.updFile)
	if b, err := os.ReadFile(st.updFile); err != nil || len(b) != len(payload) {
		t.Fatalf("下载内容不完整: %v %d", err, len(b))
	}
	us := app.Surface("id:update-root")
	if us == nil || us.Find("id:btnUpdInstall") == nil {
		t.Fatal("ready 态缺「安装并重启」钮")
	}

	// 安装降级：非 AppImage 的 Linux 形态 → 提示 + 打开位置 + 回 idle（V3 口径）。
	st.upd.GOOS = "linux"
	st.upd.Env = func(string) string { return "" }
	st.installUpdate()
	waitFor(t, app, func() bool { return st.updPhase.GetUntracked() == "idle" }, "手动安装路径应回 idle，实际 "+st.updPhase.GetUntracked())
	if m := st.msg.GetUntracked(); !strings.Contains(m, "手动安装") {
		t.Fatalf("应提示手动安装，实际 %q", m)
	}
}

// R22 取消下载：downloading → 取消 → 回 found，不留半截文件。
func TestUpdateDownloadCancel(t *testing.T) {
	st, app, _ := newCRApp(t)
	block := make(chan struct{})
	defer close(block)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1048576")
		_, _ = w.Write([]byte("part"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		// 挂起剩余传输直到：测试结束（block 关闭）或客户端断开（请求 ctx 取消）。
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	origFn := st.upd.LatestFn
	defer func() { st.upd.LatestFn = origFn }()
	st.upd.LatestFn = func(context.Context, string, string) (*update.Release, error) {
		return &update.Release{TagName: "v9.9.0", Assets: []update.Asset{{Name: "a.dmg", Size: 1048576, BrowserDownloadURL: srv.URL + "/a.dmg"}}}, nil
	}
	st.upd.GOOS, st.upd.GOARCH = "darwin", "arm64"
	st.checkUpdates()
	waitFor(t, app, func() bool { return st.updPhase.GetUntracked() == "found" }, "未到 found")
	st.startUpdateDownload()
	waitFor(t, app, func() bool { return st.updPhase.GetUntracked() == "downloading" }, "未到 downloading")
	us := app.Surface("id:update-root")
	if us == nil || us.Find("id:btnUpdCancel") == nil {
		t.Fatal("downloading 态缺「取消下载」钮")
	}
	us.Press("id:btnUpdCancel")
	app.Settle()
	if p := st.updPhase.GetUntracked(); p != "found" {
		t.Fatalf("取消后应回 found，实际 %q", p)
	}
	// 旧下载协程收尾回投不得覆盖（代次守卫）：稍等再判仍是 found。
	time.Sleep(300 * time.Millisecond)
	app.Settle()
	if p := st.updPhase.GetUntracked(); p != "found" {
		t.Fatalf("旧协程结果不应覆盖状态，实际 %q err=%q", p, st.updErr.GetUntracked())
	}
}
