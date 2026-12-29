// mark.go 应用品牌图标（源 assets/swallow_music_icon.svg，2026-12-29 用户指定）：
// swallowMark=单色燕形（窗口标题栏随主题着色）；trayMarkPNG=完整版图标彩色 @3x（菜单栏托盘）。
package main

import (
	_ "embed"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

//go:embed assets/swallow-mark.svg
var swallowMarkSVG []byte

//go:embed assets/tray-color@3x.png
var trayMarkPNG []byte

var (
	markOnce sync.Once
	mark     *core.SVG
)

// swallowMark 解析燕形 mark；解析失败回落音乐图标（不 panic、不空图）。
func swallowMark() *core.SVG {
	markOnce.Do(func() {
		if s, err := core.ParseSVG(swallowMarkSVG); err == nil {
			mark = s
		}
	})
	if mark == nil {
		return lucide.Music()
	}
	return mark
}
