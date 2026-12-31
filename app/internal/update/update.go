// Package update 实现 R22 检查更新增强：GitHub Release 检查（双源 × 双通道）、
// 安装包下载（进度/取消/SHA-256 校验）与安装重启（macOS dmg 替换 / Windows 拉起安装器 /
// Linux AppImage 自替换，其余降级为打开安装包位置）。
// 网络与系统命令均为可注入 seam，headless 可测。
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ProxyBase 是 gh-proxy.com 镜像前缀（R22 ①：镜像＝原 URL 前加前缀，实测可透传 API）。
const ProxyBase = "https://gh-proxy.com/"

// Asset 是 Release 附件（GitHub API assets 字段子集）。
type Asset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// Release 是 GitHub Release（API 返回字段子集）。
type Release struct {
	TagName     string  `json:"tag_name"`
	Name        string  `json:"name"`
	Body        string  `json:"body"` // 更新说明（Markdown 原文，展示取首行摘要）
	Prerelease  bool    `json:"prerelease"`
	Draft       bool    `json:"draft"`
	PublishedAt string  `json:"published_at"`
	HTMLURL     string  `json:"html_url"`
	Assets      []Asset `json:"assets"`
}

// Service 是更新服务。字段为 seam：测试注入 httptest 地址、假命令执行器与平台。
type Service struct {
	Repo    string // 如 Qithking/Swallowmusic
	APIBase string // 默认 https://api.github.com
	HTTP    *http.Client
	GOOS    string
	GOARCH  string
	// Run 执行系统命令并返回合并输出（hdiutil/ditto/open 等）；测试注入假执行器。
	Run func(ctx context.Context, name string, args ...string) (string, error)
	// ExePath 返回当前可执行文件路径（推导 .app / APPIMAGE 目标）；测试注入。
	ExePath func() (string, error)
	// Env 读取环境变量（APPIMAGE）；测试注入。
	Env func(string) string
	// CreateTemp 创建下载临时文件；测试注入。
	CreateTemp func(pattern string) (*os.File, error)
	// Spawn 以独立会话拉起进程（重启/安装器）；测试注入假执行器。
	Spawn func(name string, args ...string) error
	// LatestFn 覆盖真实网络取数（app 层测试注入）；nil 走 HTTP。
	LatestFn func(ctx context.Context, source, channel string) (*Release, error)
}

// New 构造默认服务（真实网络 + 真实命令）。
func New(repo string) *Service {
	return &Service{
		Repo:       repo,
		APIBase:    "https://api.github.com",
		HTTP:       &http.Client{Timeout: 8 * time.Second},
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		Run:        runCapture,
		ExePath:    os.Executable,
		Env:        os.Getenv,
		CreateTemp: func(pattern string) (*os.File, error) { return os.CreateTemp(os.TempDir(), pattern) },
	}
}

// ApplyProxy 按更新源包装 URL：ghproxy＝前加 gh-proxy.com 前缀，其余原样（R22 ①）。
func ApplyProxy(source, url string) string {
	if source == "ghproxy" {
		return ProxyBase + url
	}
	return url
}

// Latest 按通道取最新 Release：stable＝releases/latest（GitHub 口径即非预发布）；
// beta＝releases 列表首个非草稿（含预发布）（R22 ②）。
func (s *Service) Latest(ctx context.Context, source, channel string) (*Release, error) {
	if s.LatestFn != nil {
		return s.LatestFn(ctx, source, channel)
	}
	if s.Repo == "" {
		return nil, errors.New("update: 未配置仓库")
	}
	var u string
	if channel == "beta" {
		u = fmt.Sprintf("%s/repos/%s/releases?per_page=15", s.apiBase(), s.Repo)
	} else {
		u = fmt.Sprintf("%s/repos/%s/releases/latest", s.apiBase(), s.Repo)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ApplyProxy(source, u), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "SwallowMusic")
	resp, err := s.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("网络请求失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d（仓库暂无 Release？）", resp.StatusCode)
	}
	if channel == "beta" {
		var list []Release
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list); err != nil {
			return nil, err
		}
		for i := range list {
			if !list[i].Draft && strings.TrimSpace(list[i].TagName) != "" {
				return &list[i], nil
			}
		}
		return nil, errors.New("未找到可用版本")
	}
	var rel Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, errors.New("未找到版本号")
	}
	return &rel, nil
}

func (s *Service) apiBase() string {
	if s.APIBase != "" {
		return s.APIBase
	}
	return "https://api.github.com"
}

func (s *Service) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: 8 * time.Second}
}

// PickAsset 按当前平台/架构选安装包（R22 ③）：macOS→dmg（分 arm64/x64）、
// Windows→setup.exe、Linux→AppImage > deb > pkg.tar.gz。找不到返回 nil。
func (s *Service) PickAsset(rel *Release) *Asset {
	if rel == nil {
		return nil
	}
	goos, goarch := s.GOOS, s.GOARCH
	if goos == "" {
		goos = runtime.GOOS
	}
	archToken := func(n string) bool { // 同架构优先；无架构标记的通用包也可选
		n = strings.ToLower(n)
		switch goarch {
		case "arm64":
			return !strings.Contains(n, "x64") && !strings.Contains(n, "x86_64") && !strings.Contains(n, "amd64")
		default: // amd64
			return !strings.Contains(n, "arm64") && !strings.Contains(n, "aarch64")
		}
	}
	pick := func(suffixes ...string) *Asset {
		for _, suf := range suffixes {
			for i := range rel.Assets {
				n := strings.ToLower(rel.Assets[i].Name)
				// 同架构优先；无架构标记的通用包 archToken 亦为 true。
				if strings.HasSuffix(n, suf) && archToken(rel.Assets[i].Name) {
					return &rel.Assets[i]
				}
			}
		}
		return nil
	}
	switch goos {
	case "darwin":
		return pick("-arm64.dmg", "-x64.dmg", ".dmg")
	case "windows":
		return pick("-setup.exe", ".exe")
	case "linux":
		return pick(".appimage", ".deb", ".pkg.tar.gz")
	}
	return nil
}

// Progress 是下载进度回调（done/total 字节；total<=0 表示未知）。
type Progress func(done, total int64)

// Download 流式下载 assetURL 到临时文件（R22 ③ 下载态）；ctx 取消即中断并清理。
// 返回文件路径与字节数。HTTP 客户端无总超时（大包），靠 ctx 控制。
func (s *Service) Download(ctx context.Context, source, assetURL, fileName string, onProgress Progress) (string, int64, error) {
	client := s.client()
	t := *client
	t.Timeout = 0
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ApplyProxy(source, assetURL), nil)
	if err != nil {
		return "", 0, err
	}
	resp, err := t.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("下载请求失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("下载失败：HTTP %d", resp.StatusCode)
	}
	clean := strings.ReplaceAll(filepath.Base(fileName), "..", "_")
	if clean == "" || clean == "." || clean == "/" {
		clean = "swallowmusic-update"
	}
	f, err := s.createTemp("swallowmusic-" + clean + "-*")
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	total := resp.ContentLength
	buf := make([]byte, 256*1024)
	var done int64
	for {
		if err := ctx.Err(); err != nil {
			_ = os.Remove(f.Name())
			return "", 0, err
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = os.Remove(f.Name())
				return "", 0, werr
			}
			done += int64(n)
			if onProgress != nil {
				onProgress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = os.Remove(f.Name())
			return "", 0, fmt.Errorf("下载中断：%w", rerr)
		}
	}
	return f.Name(), done, nil
}

func (s *Service) createTemp(pattern string) (*os.File, error) {
	if s.CreateTemp != nil {
		return s.CreateTemp(pattern)
	}
	return os.CreateTemp(os.TempDir(), pattern)
}

// VerifySha256 拉取 <assetURL>.sha256 并校验下载文件（R22 ③）。
// 返回 checked=false 表示仓库未提供校验文件（跳过，不算失败）。
func (s *Service) VerifySha256(ctx context.Context, source, assetURL, path string) (checked, ok bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ApplyProxy(source, assetURL+".sha256"), nil)
	if err != nil {
		return false, false, err
	}
	resp, err := s.client().Do(req)
	if err != nil {
		return false, false, nil // 网络取不到校验文件 → 跳过
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, false, nil
	}
	line, _, _ := bufio.NewReader(io.LimitReader(resp.Body, 4096)).ReadLine()
	fields := strings.Fields(string(line))
	if len(fields) == 0 {
		return true, false, errors.New("校验文件内容为空")
	}
	want := strings.ToLower(fields[0])
	f, err := os.Open(path)
	if err != nil {
		return true, false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return true, false, err
	}
	got := hex.EncodeToString(h.Sum(nil))
	return true, got == want, nil
}

// Install 按平台执行安装并准备重启（R22 ③ 安装并重启）。
// 返回面向用户的说明文案；err≠nil 表示安装失败（调用方保持 ready 态并提示）。
// 成功时调用方应随即 app.ExitApp()（重启由本函数拉起的进程接管）。
func (s *Service) Install(ctx context.Context, source string, asset *Asset, path string) (string, error) {
	if asset == nil {
		return "", errors.New("update: 未选择安装包")
	}
	switch s.GOOS {
	case "darwin":
		return s.installDMG(ctx, asset, path)
	case "windows":
		// 拉起安装器（用户交互完成安装），本应用退出。
		if err := s.startDetached(ctx, "cmd", "/c", "start", "", path); err != nil {
			return "", err
		}
		return "已启动安装向导，应用即将退出；安装完成后请重新启动。", nil
	default:
		return s.installLinux(ctx, asset, path)
	}
}

// installDMG：挂载 dmg → 取 .app → ditto 替换当前应用包 → 卸载 → open 重启。
func (s *Service) installDMG(ctx context.Context, asset *Asset, path string) (string, error) {
	mountOut, err := s.run(ctx, "hdiutil", "attach", "-nobrowse", "-readonly", path)
	if err != nil {
		return "", fmt.Errorf("挂载安装镜像失败：%w", err)
	}
	defer func() { _, _ = s.run(ctx, "hdiutil", "detach", "-quiet", mountPoint(mountOut)) }()
	mount := mountPoint(mountOut)
	appName, err := s.firstAppBundle(mount)
	if err != nil {
		return "", err
	}
	cur, err := s.appBundlePath()
	if err != nil {
		return "", err
	}
	if _, err := s.run(ctx, "rm", "-rf", cur); err != nil {
		return "", fmt.Errorf("移除旧版本失败：%w", err)
	}
	if _, err := s.run(ctx, "ditto", appName, cur); err != nil {
		return "", fmt.Errorf("复制新版本失败：%w", err)
	}
	if err := s.startDetached(ctx, "open", cur); err != nil {
		return "", fmt.Errorf("安装完成但重启失败（请手动打开）：%w", err)
	}
	return "已安装 " + asset.Name + "，应用即将重启。", nil
}

// installLinux：AppImage 运行实例自替换（rename+chmod）后重启；
// 其他形态（deb 等）需管理员权限，降级为提示（调用方打开安装包位置）。
func (s *Service) installLinux(ctx context.Context, asset *Asset, path string) (string, error) {
	target := s.env("APPIMAGE")
	if target == "" {
		return "", &NeedsManualError{Asset: asset.Name, Path: path}
	}
	if _, err := s.run(ctx, "mv", "-f", path, target+".new"); err != nil {
		return "", err
	}
	if _, err := s.run(ctx, "chmod", "+x", target+".new"); err != nil {
		return "", err
	}
	if _, err := s.run(ctx, "mv", "-f", target+".new", target); err != nil {
		return "", err
	}
	if err := s.startDetached(ctx, target); err != nil {
		return "", fmt.Errorf("替换完成但重启失败：%w", err)
	}
	return "已安装 " + asset.Name + "，应用即将重启。", nil
}

// NeedsManualError 表示当前形态无法自动安装（如 deb），需用户手动完成。
type NeedsManualError struct {
	Asset string
	Path  string
}

func (e *NeedsManualError) Error() string {
	return "当前安装形态不支持自动安装（" + e.Asset + " 需管理员权限），已打开安装包位置，请手动安装后重启"
}

func (s *Service) run(ctx context.Context, name string, args ...string) (string, error) {
	if s.Run != nil {
		return s.Run(ctx, name, args...)
	}
	return runCapture(ctx, name, args...)
}

func runCapture(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

// startDetached 以独立会话拉起进程（不随本应用退出而死）。
func (s *Service) startDetached(ctx context.Context, name string, args ...string) error {
	if s.Spawn != nil {
		return s.Spawn(name, args...)
	}
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = detachAttr()
	return cmd.Start()
}

// appBundlePath 从可执行文件路径向上找 .app 包根（/Applications/SwallowMusic.app/Contents/MacOS/x → …app）。
// .app 布局是 macOS 专属口径：统一走 POSIX 分隔符（path），任何宿主上都不把
// /Applications 重写成 \Applications\（Windows CI 同逻辑可测；真实 mac 运行时 filepath==path）。
func (s *Service) appBundlePath() (string, error) {
	exe, err := s.exePath()
	if err != nil {
		return "", err
	}
	p := path.Dir(filepath.ToSlash(exe))
	for i := 0; i < 8; i++ {
		if strings.HasSuffix(p, ".app") {
			return p, nil
		}
		up := path.Dir(p)
		if up == p {
			break
		}
		p = up
	}
	return "", fmt.Errorf("未找到应用包（.app）路径：%s", exe)
}

func (s *Service) firstAppBundle(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range ents {
		if e.IsDir() && strings.HasSuffix(e.Name(), ".app") {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", fmt.Errorf("镜像内未找到 .app：%s", dir)
}

func (s *Service) exePath() (string, error) {
	if s.ExePath != nil {
		return s.ExePath()
	}
	return os.Executable()
}

func (s *Service) env(k string) string {
	if s.Env != nil {
		return s.Env(k)
	}
	return os.Getenv(k)
}

// mountPoint 从 hdiutil attach 输出取最后一行的挂载路径（TAB 分隔的末列）。
func mountPoint(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if i := strings.LastIndex(last, "\t"); i >= 0 {
		return strings.TrimSpace(last[i+1:])
	}
	return last
}

// FormatMB 把字节数格式化为 MB（1 位小数），用于弹窗展示。
func FormatMB(b int64) string {
	return strconv.FormatFloat(float64(b)/1024/1024, 'f', 1, 64)
}
