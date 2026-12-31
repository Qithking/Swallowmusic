package theme

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"sort"
)

// ColorTokens 是封面取色得到的主题令牌（R02/R13）：全部为 0xRRGGBB，可直接喂给 core.RGB。
type ColorTokens struct {
	Accent     uint32 `json:"accent"`     // 主强调色（按钮/进度/高亮）
	AccentHi   uint32 `json:"accentHi"`   // 提亮变体（播放态填充/图标）
	AccentDeep uint32 `json:"accentDeep"` // 压暗变体（文字/渐变终点）
	CoverLight uint32 `json:"coverLight"` // 封面渐变起点（最亮）
}

// DefaultTokens 是静态青绿基线（无封面或取色失败时回落，app/theme.go 的 cAccent 系列）。
func DefaultTokens() ColorTokens {
	return ColorTokens{Accent: 0x2F9E8F, AccentHi: 0x5FD9C6, AccentDeep: 0x177066, CoverLight: 0x48B0B4}
}

// HashCover 用封面字节内容算缓存键（与 library 的 cover_hash 同口径：sha256 前 32 位 hex）。
func HashCover(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:32]
}

// Palette 解码封面并把最长边降采样到 64px，用 MMCQ 中位切分提取强调色令牌；解码失败或封面整体低饱和（灰度）时回落 DefaultTokens。
func Palette(cover []byte) ColorTokens {
	img, _, err := image.Decode(bytes.NewReader(cover))
	if err != nil {
		return DefaultTokens()
	}
	boxes := mmcq(downsample(img, 64), 8)
	accent, ok := pickAccent(boxes)
	if !ok {
		return DefaultTokens()
	}
	h, s, l := rgbToHSL(accent)
	hi := hslToRGB(h, clampF(s*0.85, 0, 1), clampF(l+0.30, 0, 0.88))
	deep := hslToRGB(h, clampF(s*1.05, 0, 1), clampF(l-0.30, 0.14, 1))
	return ColorTokens{Accent: accent, AccentHi: hi, AccentDeep: deep, CoverLight: hi}
}

type px struct{ r, g, b int }

// downsample 把图片按面积平均降采样到最长边 maxSide（不足则不放大），跳过全透明像素。
func downsample(img image.Image, maxSide int) []px {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	scale := float64(maxSide) / float64(max(w, h))
	if scale >= 1 {
		scale = 1
	}
	nw := max(1, int(math.Round(float64(w)*scale)))
	nh := max(1, int(math.Round(float64(h)*scale)))
	out := make([]px, 0, nw*nh)
	for ty := 0; ty < nh; ty++ {
		y0 := b.Min.Y + int(float64(ty)*float64(h)/float64(nh))
		y1 := b.Min.Y + int(float64(ty+1)*float64(h)/float64(nh))
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for tx := 0; tx < nw; tx++ {
			x0 := b.Min.X + int(float64(tx)*float64(w)/float64(nw))
			x1 := b.Min.X + int(float64(tx+1)*float64(w)/float64(nw))
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sr, sg, sb, n int64
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					r, g, bb, a := img.At(x, y).RGBA()
					if a>>8 < 16 { // 全透明不参与取色
						continue
					}
					sr += int64(r >> 8)
					sg += int64(g >> 8)
					sb += int64(bb >> 8)
					n++
				}
			}
			if n == 0 {
				continue
			}
			out = append(out, px{int(sr / n), int(sg / n), int(sb / n)})
		}
	}
	return out
}

// mmcq 是 Modified Median Cut Quantization：反复沿范围最大的通道在中位数切分，直到 k 盒或不可切。
func mmcq(pts []px, k int) [][]px {
	if len(pts) == 0 {
		return nil
	}
	boxes := [][]px{pts}
	for len(boxes) < k {
		best, bestRange := -1, -1
		for i, box := range boxes {
			if len(box) < 2 {
				continue
			}
			_, rng := widestChannel(box)
			if rng > bestRange {
				best, bestRange = i, rng
			}
		}
		if best < 0 || bestRange <= 0 {
			break
		}
		ch, _ := widestChannel(boxes[best])
		box := boxes[best]
		sort.SliceStable(box, func(i, j int) bool { return channelVal(box[i], ch) < channelVal(box[j], ch) })
		mid := len(box) / 2
		boxes[best] = append([]px(nil), box[:mid]...)
		boxes = append(boxes, append([]px(nil), box[mid:]...))
	}
	return boxes
}

func widestChannel(box []px) (int, int) {
	rMin, rMax := box[0].r, box[0].r
	gMin, gMax := box[0].g, box[0].g
	bMin, bMax := box[0].b, box[0].b
	for _, p := range box[1:] {
		rMin, rMax = min(rMin, p.r), max(rMax, p.r)
		gMin, gMax = min(gMin, p.g), max(gMax, p.g)
		bMin, bMax = min(bMin, p.b), max(bMax, p.b)
	}
	rr, gg, bb := rMax-rMin, gMax-gMin, bMax-bMin
	switch {
	case rr >= gg && rr >= bb:
		return 0, rr
	case gg >= bb:
		return 1, gg
	default:
		return 2, bb
	}
}

func channelVal(p px, ch int) int {
	switch ch {
	case 0:
		return p.r
	case 1:
		return p.g
	default:
		return p.b
	}
}

func avg(box []px) px {
	if len(box) == 0 {
		return px{}
	}
	var r, g, b int64
	for _, p := range box {
		r += int64(p.r)
		g += int64(p.g)
		b += int64(p.b)
	}
	n := int64(len(box))
	return px{int(r / n), int(g / n), int(b / n)}
}

// pickAccent 从 MMCQ 盒子里选「有饱和度、明度适中」且人数最多的颜色；全是灰度时 ok=false。
func pickAccent(boxes [][]px) (uint32, bool) {
	var best px
	bestScore := 0.0
	found := false
	for _, box := range boxes {
		c := avg(box)
		_, s, l := rgbToHSL(pack(c))
		if s < 0.18 || l < 0.10 || l > 0.92 {
			continue
		}
		bias := 1 - math.Abs(l-0.5)*1.6
		if bias < 0 {
			bias = 0
		}
		score := float64(len(box)) * math.Pow(s, 1.6) * bias
		if !found || score > bestScore {
			best, bestScore, found = c, score, true
		}
	}
	if !found {
		return 0, false
	}
	return pack(best), true
}

func pack(p px) uint32 {
	r := clamp(p.r, 0, 255)
	g := clamp(p.g, 0, 255)
	b := clamp(p.b, 0, 255)
	return uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// rgbToHSL 返回 h∈[0,360)、s/l∈[0,1]。
func rgbToHSL(c uint32) (float64, float64, float64) {
	r := float64(c>>16&0xFF) / 255
	g := float64(c>>8&0xFF) / 255
	b := float64(c&0xFF) / 255
	mx, mn := max(r, max(g, b)), min(r, min(g, b))
	l := (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	s := d / (1 - math.Abs(2*l-1))
	var h float64
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s, l
}

// hslToRGB 把 h∈[0,360)、s/l∈[0,1] 打包成 0xRRGGBB。
func hslToRGB(h, s, l float64) uint32 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return pack(px{
		r: clamp(int(math.Round((r+m)*255)), 0, 255),
		g: clamp(int(math.Round((g+m)*255)), 0, 255),
		b: clamp(int(math.Round((b+m)*255)), 0, 255),
	})
}
