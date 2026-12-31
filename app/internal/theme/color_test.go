package theme

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码 PNG: %v", err)
	}
	return buf.Bytes()
}

func solidIMG(w, h int, c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestPaletteSolidRed(t *testing.T) {
	raw := encodePNG(t, solidIMG(96, 64, color.RGBA{R: 220, G: 30, B: 40, A: 255}))
	got := Palette(raw)
	if got.Accent>>16&0xFF < 180 || got.Accent>>8&0xFF > 90 || got.Accent&0xFF > 100 {
		t.Errorf("accent = #%06X，应接近红色", got.Accent)
	}
	ah, _, _ := rgbToHSL(got.Accent)
	hh, _, hl := rgbToHSL(got.AccentHi)
	dh, _, dl := rgbToHSL(got.AccentDeep)
	if d := hueDiff(ah, hh); d > 8 || hueDiff(ah, dh) > 8 {
		t.Errorf("accent/hi/deep 色相应一致：%v/%v/%v", ah, hh, dh)
	}
	if !(hl > 0.5 && hl < 0.95) || !(dl < 0.5) {
		t.Errorf("hi/deep 明度应分别更亮/更暗：hi=%.2f deep=%.2f", hl, dl)
	}
}

// hueDiff 返回两个色相的最小夹角（打包往返有量化误差，按角度容差比较）。
func hueDiff(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 180 {
		d = 360 - d
	}
	return d
}

func TestPaletteGrayscaleFallsBack(t *testing.T) {
	raw := encodePNG(t, solidIMG(64, 64, color.RGBA{R: 120, G: 120, B: 120, A: 255}))
	if got := Palette(raw); got != DefaultTokens() {
		t.Errorf("灰度封面应回落基线令牌，得 %+v", got)
	}
}

func TestPaletteDecodeFailureFallsBack(t *testing.T) {
	if got := Palette([]byte("not an image")); got != DefaultTokens() {
		t.Errorf("坏字节应回落基线令牌，得 %+v", got)
	}
}

func TestHashCoverStableAndDistinct(t *testing.T) {
	a, b := HashCover([]byte("a")), HashCover([]byte("b"))
	if len(a) != 32 || a == b {
		t.Errorf("哈希应稳定 32 位且不同内容不同：%q %q", a, b)
	}
}
