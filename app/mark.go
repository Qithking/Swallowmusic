// mark.go 应用品牌 mark（assets/swallow-mark.svg，自 assets/swallow_music_icon.svg 提取的单色燕形），
// 供菜单栏/托盘图标等需要随主题着色的场景使用（currentColor 随 core.Icon.Color）。
package main

import (
	_ "embed"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

//go:embed assets/swallow-mark.svg
var swallowMarkSVG []byte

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
