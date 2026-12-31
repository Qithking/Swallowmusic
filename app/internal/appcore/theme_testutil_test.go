package appcore

import (
	"github.com/nsgo-dev/nsgo/core"

	"swallowmusic/internal/appmodel"
)

// 测试断言用的静态色值（默认令牌口径；UI 运行时 accent 由 palette 信号驱动）。
const cListSel = appmodel.ColListSel
const cAccent = uint32(0x2F9E8F)

func colAccentSoft() core.Color   { return core.RGBA(0x2F9E8F, 0.22) }
func colAccentSoft12() core.Color { return core.RGBA(0x2F9E8F, 0.12) }
