// Command SwallowMusic —— 桌面音乐播放器。
//
// main 只做三件事：枚举输出设备（V4 验证）、启动 NSGo 应用壳、退出前关闭持久层。
// 状态与业务在 internal/appcore，界面在 internal/ui，二者经 ui.Model 契约解耦。
package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"

	"swallowmusic/internal/appcore"
	"swallowmusic/internal/audio"
)

func main() {
	// V4（malgo 路径）：nsgo 对 macOS/Windows/Linux 构建一律 CGO_ENABLED=0；打包版里这里会明确报「不可用」，由 NSGo 自带 purego 枚举兜底（App 里打印）。
	names, err := audio.EnumerateDevices()
	if err != nil {
		fmt.Printf("[V4] malgo 输出设备枚举: %v\n", err)
	} else {
		first := "（无）"
		if len(names) > 0 {
			first = names[0]
		}
		fmt.Printf("[V4] malgo 输出设备 %d 个，首个: %q\n", len(names), first)
	}

	nsgo.Run(func(app *core.Scope) { appcore.Run(app) }, nsgo.InstanceKey("main"))

	appcore.CloseDB()
}
