package appmodel

import "github.com/nsgo-dev/nsgo/core"

// TrayModel 是托盘渲染所需的状态子集（由 appcore.state 实现）。
type TrayModel interface {
	TrayText() *core.Signal[string]
	TrayScroll() *core.Signal[float64]
}
