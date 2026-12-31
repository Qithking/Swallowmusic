package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestApplyProxy(t *testing.T) {
	if got := ApplyProxy("ghproxy", "https://api.github.com/x"); got != ProxyBase+"https://api.github.com/x" {
		t.Fatalf("ghproxy 前缀未生效: %s", got)
	}
	if got := ApplyProxy("github", "https://api.github.com/x"); got != "https://api.github.com/x" {
		t.Fatalf("官网应原样: %s", got)
	}
}

func newReleaseServer(t *testing.T, latest, list any) *httptest.Server {
	t.Helper()
	mu := &sync.Mutex{}
	var paths []string
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/Qithking/Swallowmusic/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, "latest")
		mu.Unlock()
		if latest == nil {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(latest)
	})
	mux.HandleFunc("/repos/Qithking/Swallowmusic/releases", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, "list")
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(list)
	})
	t.Cleanup(func() { _ = mu })
	return httptest.NewServer(mux)
}

func svcAt(t *testing.T, base string) *Service {
	t.Helper()
	s := New("Qithking/Swallowmusic")
	s.APIBase = base
	s.HTTP = &http.Client{}
	return s
}

func TestLatestStableAndBeta(t *testing.T) {
	stable := Release{TagName: "v0.2.0", Name: "0.2.0", Assets: []Asset{{Name: "swallowmusic-0.2.0-macos-arm64.dmg", Size: 10}}}
	list := []Release{
		{TagName: "v0.1.5-draft", Draft: true},
		{TagName: "v0.3.0-beta.1", Name: "0.3.0 beta", Prerelease: true},
		{TagName: "v0.2.0"},
	}
	srv := newReleaseServer(t, stable, list)
	defer srv.Close()
	s := svcAt(t, srv.URL)

	rel, err := s.Latest(context.Background(), "github", "stable")
	if err != nil || rel.TagName != "v0.2.0" {
		t.Fatalf("stable 应取 releases/latest=v0.2.0，实际 %v %v", rel, err)
	}
	rel, err = s.Latest(context.Background(), "github", "beta")
	if err != nil || rel.TagName != "v0.3.0-beta.1" || !rel.Prerelease {
		t.Fatalf("beta 应取首个非草稿（含预发布）=v0.3.0-beta.1，实际 %+v %v", rel, err)
	}
}

func TestLatestNoRelease(t *testing.T) {
	srv := newReleaseServer(t, nil, []Release{})
	defer srv.Close()
	s := svcAt(t, srv.URL)
	if _, err := s.Latest(context.Background(), "github", "stable"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("无 Release 应报 404 错误，实际 %v", err)
	}
	if _, err := s.Latest(context.Background(), "github", "beta"); err == nil || !strings.Contains(err.Error(), "未找到") {
		t.Fatalf("空列表应报未找到版本，实际 %v", err)
	}
}

func TestPickAsset(t *testing.T) {
	assets := []Asset{
		{Name: "swallowmusic-0.2.0-macos-arm64.dmg"},
		{Name: "swallowmusic-0.2.0-macos-x64.dmg"},
		{Name: "swallowmusic-0.2.0-windows-x64-setup.exe"},
		{Name: "swallowmusic-0.2.0-linux-x64.deb"},
		{Name: "swallowmusic-0.2.0-linux-x64.AppImage"},
		{Name: "swallowmusic-0.2.0-linux-x64.pkg.tar.gz"},
	}
	rel := &Release{Assets: assets}
	cases := []struct {
		goos, goarch, want string
	}{
		{"darwin", "arm64", "macos-arm64.dmg"},
		{"darwin", "amd64", "macos-x64.dmg"},
		{"windows", "amd64", "windows-x64-setup.exe"},
		{"linux", "amd64", "linux-x64.AppImage"},
	}
	for _, c := range cases {
		s := &Service{GOOS: c.goos, GOARCH: c.goarch}
		got := s.PickAsset(rel)
		if got == nil || !strings.Contains(got.Name, c.want) {
			t.Errorf("%s/%s 期望 %s，实际 %+v", c.goos, c.goarch, c.want, got)
		}
	}
	// 无匹配平台包 → nil（弹窗按「未找到安装包」提示）。
	if a := (&Service{GOOS: "linux", GOARCH: "arm64"}).PickAsset(&Release{Assets: []Asset{{Name: "x-macos-arm64.dmg"}}}); a != nil {
		t.Errorf("跨架构不应误选: %+v", a)
	}
}

func TestDownloadProgressAndCancel(t *testing.T) {
	body := strings.Repeat("A", 700*1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body)) // Content-Length 由 net/http 自动置
	}))
	defer srv.Close()
	s := svcAt(t, srv.URL)
	var lastDone int64
	var calls int
	path, n, err := s.Download(context.Background(), "github", srv.URL+"/file.dmg", "app.dmg", func(done, total int64) {
		calls++
		lastDone = done
	})
	if err != nil || n != int64(len(body)) || lastDone != n {
		t.Fatalf("下载应完整: n=%d err=%v", n, err)
	}
	if calls == 0 {
		t.Fatal("进度回调未触发")
	}
	defer os.Remove(path)
	if !strings.Contains(filepath.Base(path), "swallowmusic-app.dmg") {
		t.Errorf("临时文件名应含安装包名: %s", path)
	}

	// 取消：ctx 立即取消 → error 且不留文件。
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	p2, _, err := s.Download(cctx, "github", srv.URL+"/file.dmg", "app.dmg", nil)
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("取消应报 context.Canceled，实际 %v", err)
	}
	if p2 != "" {
		if _, statErr := os.Stat(p2); statErr == nil {
			os.Remove(p2)
			t.Fatal("取消后应清理临时文件")
		}
	}
}

func TestVerifySha256(t *testing.T) {
	content := []byte("payload")
	sum := sha256.Sum256(content)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "good.dmg.sha256"):
			_, _ = w.Write([]byte(hex.EncodeToString(sum[:]) + "  good.dmg\n"))
		case strings.HasSuffix(r.URL.Path, "bad.dmg.sha256"):
			_, _ = w.Write([]byte("deadbeef  bad.dmg\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := svcAt(t, srv.URL)
	f, err := os.CreateTemp(t.TempDir(), "x")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(content)
	_ = f.Close()

	if checked, ok, err := s.VerifySha256(context.Background(), "github", srv.URL+"/good.dmg", f.Name()); err != nil || !checked || !ok {
		t.Fatalf("匹配应 checked=ok=true: %v %v %v", checked, ok, err)
	}
	if checked, ok, _ := s.VerifySha256(context.Background(), "github", srv.URL+"/bad.dmg", f.Name()); !checked || ok {
		t.Fatalf("不匹配应 checked=true ok=false: %v %v", checked, ok)
	}
	if checked, _, err := s.VerifySha256(context.Background(), "github", srv.URL+"/none.dmg", f.Name()); err != nil || checked {
		t.Fatalf("无校验文件应跳过: %v %v", checked, err)
	}
}

// TestInstallDarwinFlow 用假命令执行器验证 macOS 安装序列与重启。
func TestInstallDarwinFlow(t *testing.T) {
	stage := t.TempDir()
	appDir := filepath.Join(stage, "Mount")
	fakeApp := filepath.Join(appDir, "SwallowMusic.app")
	if err := os.MkdirAll(fakeApp, 0o755); err != nil {
		t.Fatal(err)
	}
	var cmds [][]string
	var spawned []string
	s := &Service{
		GOOS: "darwin", GOARCH: "arm64",
		Run: func(_ context.Context, name string, args ...string) (string, error) {
			cmds = append(cmds, append([]string{name}, args...))
			if name == "hdiutil" && len(args) > 0 && args[0] == "attach" {
				return "/dev/disk4s1\tGUID_partition_scheme\n/dev/disk4s1s1\tApple_HFS\t" + appDir, nil
			}
			return "", nil
		},
		ExePath: func() (string, error) { return "/Applications/SwallowMusic.app/Contents/MacOS/SwallowMusic", nil },
		Spawn: func(name string, args ...string) error {
			spawned = append(spawned, name+" "+strings.Join(args, " "))
			return nil
		},
	}
	msg, err := s.Install(context.Background(), "github", &Asset{Name: "swallowmusic-0.2.0-macos-arm64.dmg"}, filepath.Join(stage, "dl.dmg"))
	if err != nil {
		t.Fatalf("安装应成功: %v", err)
	}
	if !strings.Contains(msg, "swallowmusic-0.2.0-macos-arm64.dmg") {
		t.Errorf("提示应含包名: %s", msg)
	}
	flat := func() string {
		var b strings.Builder
		for _, c := range cmds {
			b.WriteString(strings.Join(c, " "))
			b.WriteString(";")
		}
		return b.String()
	}
	seq := flat()
	for _, want := range []string{"hdiutil attach", "rm -rf /Applications/SwallowMusic.app", "ditto " + fakeApp + " /Applications/SwallowMusic.app", "hdiutil detach"} {
		if !strings.Contains(seq, want) {
			t.Errorf("命令序列缺 %q: %s", want, seq)
		}
	}
	if len(spawned) != 1 || !strings.HasPrefix(spawned[0], "open /Applications/SwallowMusic.app") {
		t.Errorf("应 open 重启当前应用: %v", spawned)
	}
}

func TestInstallLinuxAppImageAndManual(t *testing.T) {
	var cmds [][]string
	var spawned []string
	s := &Service{
		GOOS: "linux", GOARCH: "amd64",
		Run: func(_ context.Context, name string, args ...string) (string, error) {
			cmds = append(cmds, append([]string{name}, args...))
			return "", nil
		},
		Env:   func(k string) string { return map[string]string{"APPIMAGE": "/mnt/app/SwallowMusic.AppImage"}[k] },
		Spawn: func(name string, args ...string) error { spawned = append(spawned, name); return nil },
	}
	if _, err := s.Install(context.Background(), "github", &Asset{Name: "a.AppImage"}, "/tmp/dl.AppImage"); err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, c := range cmds {
		joined += strings.Join(c, " ") + ";"
	}
	if !strings.Contains(joined, "chmod +x /mnt/app/SwallowMusic.AppImage.new") || !strings.Contains(joined, "mv -f /mnt/app/SwallowMusic.AppImage.new /mnt/app/SwallowMusic.AppImage") {
		t.Errorf("AppImage 应自替换: %s", joined)
	}
	if len(spawned) != 1 || spawned[0] != "/mnt/app/SwallowMusic.AppImage" {
		t.Errorf("应重启自身: %v", spawned)
	}

	// 非 AppImage 形态（deb）→ NeedsManualError（调用方降级提示+打开位置）。
	s2 := &Service{GOOS: "linux", GOARCH: "amd64", Env: func(string) string { return "" }}
	_, err := s2.Install(context.Background(), "github", &Asset{Name: "a.deb"}, "/tmp/a.deb")
	var nm *NeedsManualError
	if !errors.As(err, &nm) {
		t.Fatalf("deb 应返回 NeedsManualError，实际 %v", err)
	}
}
