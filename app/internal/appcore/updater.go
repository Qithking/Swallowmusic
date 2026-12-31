package appcore

import (
	"context"
	"errors"
	"fmt"
	"github.com/nsgo-dev/nsgo/core"
	"os"
	"strconv"
	"strings"
	"swallowmusic/internal/update"
	"time"
)

// 当前版本（与 app/nsgo.yaml 的 version 对齐；构建注入的 core.App().Version 优先）。
const fallbackAppVersion = "0.1.0"

func currentAppVersion() string {
	if v := strings.TrimSpace(core.App().Version); v != "" {
		return strings.TrimPrefix(v, "v")
	}
	return fallbackAppVersion
}

// isNewerVersion 判断 latest 是否比 current 新（按点分数字比较，忽略 v 前缀与非数字后缀）。
func isNewerVersion(latest, current string) bool {
	parse := func(v string) [3]int {
		var out [3]int
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		if i := strings.IndexAny(v, "-+ "); i >= 0 {
			v = v[:i]
		}
		for i, part := range strings.Split(v, ".") {
			if i >= len(out) {
				break
			}
			n, _ := strconv.Atoi(part)
			out[i] = n
		}
		return out
	}
	a, b := parse(latest), parse(current)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// updateSource/updateChannel 读持久化通道设置（R22 ①②，缺省 github/stable）。
func (st *state) updateSource() string {
	if st.setSvc == nil {
		return "github"
	}
	return st.setSvc.String("updateSource", "github")
}

func (st *state) updateChannel() string {
	if st.setSvc == nil {
		return "stable"
	}
	return st.setSvc.String("updateChannel", "stable")
}

// cancelUpdateIO 取消进行中的检查/下载（重复进入状态机时防串台）。
func (st *state) cancelUpdateIO() {
	if st.updCancel != nil {
		st.updCancel()
		st.updCancel = nil
	}
}

// checkUpdates 打开「软件更新」独立弹窗并自动检查（R22 ③；托盘与设置·关于同入口）。窗内提示与系统通知保留为弹窗外的辅助反馈（05 补充【2026-12-31】调整表 1）。
func (st *state) checkUpdates() {
	st.showUpdate(true)
}

// showUpdate 打开「软件更新」独立弹窗（ui.Build 注入实现；未注入时为空操作）。
func (st *state) showUpdate(auto bool) {
	if st.showUpdateFn != nil {
		st.showUpdateFn(auto)
	}
}

// runUpdateCheck 按「更新源 × 版本通道」检查 GitHub Release，迁移弹窗状态机。
func (st *state) runUpdateCheck() {
	if st.upd == nil {
		return
	}
	st.cancelUpdateIO()
	st.updProg.Set(0)
	st.updBytes.Set("")
	st.updErr.Set("")
	st.updPhase.Set("checking")
	st.notify("正在检查更新…")
	source, channel := st.updateSource(), st.updateChannel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	st.updCancel = cancel
	st.updGen++
	gen := st.updGen
	go func() {
		rel, err := st.upd.Latest(ctx, source, channel)
		if st.scope == nil {
			cancel()
			return
		}
		st.scope.Post(func() {
			cancel()
			if gen != st.updGen || st.updPhase.GetUntracked() != "checking" {
				return // 结果过期（用户已关窗/重新检查）
			}
			st.updCancel = nil
			if err != nil {
				st.updErr.Set(err.Error())
				st.updPhase.Set("error")
				st.notify("检查更新失败：" + err.Error())
				return
			}
			cur := currentAppVersion()
			st.updRel.Set(rel)
			if !isNewerVersion(rel.TagName, cur) {
				st.updPhase.Set("latest")
				st.notify("当前已是最新版本 v" + cur)
				return
			}
			st.updAsset.Set(st.upd.PickAsset(rel))
			st.updPhase.Set("found")
			st.notify("发现新版本 " + rel.TagName)
			_ = st.scope.ShowNotification(core.Notification{
				ID:    "swallowmusic.update",
				Title: "发现新版本 " + rel.TagName,
				Body:  "当前版本 v" + cur + "，可在更新窗口下载并安装。",
			}, nil)
		})
	}()
}

// startUpdateDownload 下载选中的安装包（R22 ③ 下载态）：进度节流刷新、可取消；完成后按仓库提供的 .sha256 校验（无校验文件则跳过）。
func (st *state) startUpdateDownload() {
	asset := st.updAsset.Get()
	if st.upd == nil || asset == nil {
		st.updErr.Set("未找到当前平台的安装包，可在 Release 页面手动下载")
		st.updPhase.Set("error")
		return
	}
	st.cancelUpdateIO()
	ctx, cancel := context.WithCancel(context.Background())
	st.updCancel = cancel
	st.updFile = ""
	st.updProg.Set(0)
	st.updBytes.Set("0 MB / " + update.FormatMB(asset.Size) + " MB")
	st.updPhase.Set("downloading")
	source := st.updateSource()
	start := time.Now()
	st.updGen++
	gen := st.updGen
	go func() {
		var lastPost time.Time
		path, _, err := st.upd.Download(ctx, source, asset.BrowserDownloadURL, asset.Name, func(done, total int64) {
			if time.Since(lastPost) < 120*time.Millisecond && done != total {
				return // 节流：≈8Hz 刷新进度
			}
			lastPost = time.Now()
			mb := float64(done) / 1024 / 1024
			sec := time.Since(start).Seconds()
			var speed float64
			if sec > 0 {
				speed = mb / sec
			}
			st.scope.Post(func() {
				if gen != st.updGen || st.updPhase.GetUntracked() != "downloading" {
					return
				}
				pct := 0
				if total > 0 {
					pct = int(min(100, done*100/total))
				}
				st.updProg.Set(pct)
				st.updBytes.Set(fmt.Sprintf("%s MB / %s MB · %.1f MB/s", update.FormatMB(done), update.FormatMB(total), speed))
			})
		})
		if err == nil {
			checked, ok, verr := st.upd.VerifySha256(ctx, source, asset.BrowserDownloadURL, path)
			if verr != nil {
				_ = os.Remove(path)
				err = fmt.Errorf("校验失败：%w", verr)
			} else if checked && !ok {
				_ = os.Remove(path)
				err = errors.New("SHA-256 校验不通过")
			}
		}
		if st.scope == nil {
			cancel()
			return
		}
		st.scope.Post(func() {
			cancel()
			if gen != st.updGen {
				return // 新一轮检查/下载已开始，旧结果作废（不清新句柄/不改状态）
			}
			st.updCancel = nil
			if st.updPhase.GetUntracked() != "downloading" {
				return // 用户已取消/关窗
			}
			if err != nil {
				st.updErr.Set(err.Error())
				st.updPhase.Set("error")
				st.notify("下载失败：" + err.Error())
				return
			}
			st.updFile = path
			st.updProg.Set(100)
			st.updPhase.Set("ready")
		})
	}()
}

// installUpdate 安装并重启（R22 ③）：macOS 替换 .app 后 open 重启；Windows 拉起安装器；Linux AppImage 自替换；deb 等需管理员权限形态降级为提示并打开安装包位置（V3 口径）。
func (st *state) installUpdate() {
	asset, path := st.updAsset.Get(), st.updFile
	if st.upd == nil || asset == nil || path == "" {
		st.updErr.Set("安装包缺失，请重新下载")
		st.updPhase.Set("error")
		return
	}
	st.updPhase.Set("installing")
	source := st.updateSource()
	go func() {
		msg, err := st.upd.Install(context.Background(), source, asset, path)
		if st.scope == nil {
			return
		}
		st.scope.Post(func() {
			var manual *update.NeedsManualError
			switch {
			case err == nil:
				// 安装成功：新实例已由安装流程拉起，本进程退出（R22 ③）。
				st.notify(msg)
				st.scope.ExitApp()
			case errors.As(err, &manual):
				st.notify(manual.Error())
				st.scope.RevealFile(manual.Path, func(error) {})
				if st.updWin != nil {
					st.updWin.Hide()
				}
				st.updPhase.Set("idle")
			default:
				st.updErr.Set(err.Error())
				st.updPhase.Set("ready") // 保持就绪可重试安装
				st.notify("安装失败：" + err.Error())
			}
		})
	}()
}
