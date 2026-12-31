package main

import (
	"github.com/nsgo-dev/nsgo/core"

	"swallowmusic/internal/theme"
)

// 浅色主题令牌（原型 css/tokens-v4.css :root[data-theme="light"]）；运行时 accent 由封面取色热替换（R02）。
const (
	cBg            = 0xEEF1F6
	cWinBg         = 0xF8FAFC
	cPanel         = 0xFFFFFF
	cPanelRaised   = 0xF1F4F9
	cSurface       = 0xE9EDF4
	cSurface2      = 0xDFE5EE
	cBorder        = 0xDCE1EA
	cBorderStrong  = 0xC3CBDA
	cText1         = 0x12161D
	cIcon          = 0x55607A
	cListBg        = 0xFBFCFE
	cListAlt       = 0xF4F6FA
	cListHover     = 0xE9EEF6
	cListSel       = 0xDCE6F5
	cLqBg          = 0xEDF2FA
	cLqText        = 0x243248
	cStateOk       = 0x2F9E5F
	cStateWarn     = 0xB57F1F
	cStateDanger   = 0xC7443D
	cScreenBg      = 0x0E1216
	cTrafficRed    = 0xED6A5F
	cTrafficYellow = 0xF5BF4F
	cTrafficGreen  = 0x61C554
)

// 运行时 accent（R02/R13）：默认静态青绿基线，封面取色后由 applyPalette 热替换。
var (
	cAccent     = uint32(0x2F9E8F)
	cAccentHi   = uint32(0x5FD9C6)
	cAccentDeep = uint32(0x177066)
	cCoverLight = uint32(0x48B0B4)
)

// applyPalette 用封面取色令牌热替换运行时 accent（只在主线程调用）。
func applyPalette(tok theme.ColorTokens) {
	if tok.Accent == 0 {
		tok = theme.DefaultTokens()
	}
	cAccent, cAccentHi, cAccentDeep, cCoverLight = tok.Accent, tok.AccentHi, tok.AccentDeep, tok.CoverLight
}

// 半透明令牌（对应 CSS rgba()）。
func colText2() core.Color        { return core.RGBA(0x12161D, 0.68) }
func colText3() core.Color        { return core.RGBA(0x12161D, 0.46) }
func colHairline() core.Color     { return core.RGBA(0x0F172A, 0.07) }
func colLqHairline() core.Color   { return core.RGBA(0x0F172A, 0.08) }
func colAccentSoft() core.Color   { return core.RGBA(cAccent, 0.22) }
func colAccentSoft12() core.Color { return core.RGBA(cAccent, 0.12) }
func colFocus() core.Color        { return core.RGBA(cAccent, 0.55) }
func colTransparent(c uint32) core.Color {
	return core.RGBA(c, 0)
}

// bottomDivider 给样式加底边 1px 发丝线（CSS border-bottom）。
func bottomDivider(s core.Style, c core.Color) core.Style {
	s.Borders = core.Edges{Bottom: 1}
	s.BorderColors = core.EdgeColors{Bottom: c}
	return s
}

// rightDivider 给样式加右边 1px 发丝线。
func rightDivider(s core.Style, c core.Color) core.Style {
	s.Borders = core.Edges{Right: 1}
	s.BorderColors = core.EdgeColors{Right: c}
	return s
}

// topDivider 给样式加顶边 1px 发丝线。
func topDivider(s core.Style, c core.Color) core.Style {
	s.Borders = core.Edges{Top: 1}
	s.BorderColors = core.EdgeColors{Top: c}
	return s
}

// coverGradient 是封面渐变的 135deg 三段近似：取色后随 accent 热替换。
func coverGradient() []core.Gradient {
	return []core.Gradient{core.LinearGradient(135, core.RGB(cCoverLight), core.RGB(cAccent), core.RGB(cAccentDeep))}
}

// accentRamp 返回频谱色阶的 5 段渐进（深 → 浅），随取色 accent 热替换。
func accentRamp() []uint32 {
	return []uint32{cAccentDeep, cAccent, cAccentHi, mixWhite(cAccentHi, 0.16), mixWhite(cAccentHi, 0.34)}
}

// mixWhite 把 0xRRGGBB 按比例 k 掺白提亮。
func mixWhite(c uint32, k float64) uint32 {
	ch := func(sh int) uint32 {
		v := float64(c>>sh&0xFF)*(1-k) + 255*k
		if v > 255 {
			v = 255
		}
		return uint32(v)
	}
	return ch(16)<<16 | ch(8)<<8 | ch(0)
}

// accentFill 是进度/音量填充的横向强调渐变（90deg accent → accent-hi）。
func accentFill() []core.Gradient {
	return []core.Gradient{core.LinearGradient(90, core.RGB(cAccent), core.RGB(cAccentHi))}
}

// shadowL2 / shadowL3 对应原型的轻量投影令牌（浅色）。
func shadowL2() []core.BoxShadow {
	return []core.BoxShadow{{Offset: core.Point{Y: 8}, Blur: 24, Color: core.RGBA(0x14161A, 0.16)}}
}
func shadowL3() []core.BoxShadow {
	return []core.BoxShadow{{Offset: core.Point{Y: 18}, Blur: 48, Color: core.RGBA(0x14161A, 0.22)}}
}

// mono10Text3 是汇总/时长/进度时间共用的等宽 10px 弱文本样式。
func mono10Text3() core.Style {
	return core.Style{FontSize: 10, FontFamily: core.FontMonospace, Color: colText3()}
}

// iconNode 生成固定尺寸与颜色的 lucide 图标节点。
func iconNode(svg *core.SVG, size core.Points, c core.Color) core.Icon {
	return core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: c}}
}
