package appmodel

import "github.com/nsgo-dev/nsgo/core"

// JoinSize 计算 joinEdge 后的外轮廓尺寸与方向。
func JoinSize(aw, ah, bw, bh core.Points, edge string) (core.Points, core.Points, core.FlexDirection) {
	if edge == "left" || edge == "right" {
		return aw + bw, max(ah, bh), core.Row
	}
	return max(aw, bw), ah + bh, core.Column
}
