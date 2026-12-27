#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""生成原型用的模拟封面（小尺寸渐变图），并导出 js/art.js（同一份规格，供浏览器端复绘后再真实取色）。

用法：python3 tools/gen-covers.py
产物：assets/covers/*.jpg|png（总量 <2MB）、js/art.js

说明：取色链路在 JS 侧对 <img> 解码后的像素做「降采样 64×64 → MMCQ → HSL 派生」，
这里的图片只是输入源，不写死任何颜色给界面用。
"""
import json
import os

from PIL import Image, ImageChops, ImageDraw, ImageFilter

SIZE = 680          # 2x 源图（显示 340 CSS px）→ R02 ⑤ HiDPI 无模糊；取色仍降采样 64×64
HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
OUT = os.path.join(ROOT, "assets", "covers")
os.makedirs(OUT, exist_ok=True)

# ---------------------------------------------------------------- 封面规格（唯一来源）
# angle: 线性渐变角度（deg，180=上→下）
# stops: [[位置 0..1, [r,g,b]], ...]
# blobs: {x,y,r(×边长),rgb,a,blend:'screen'|'normal'|'multiply'}
# bars:  [上黑边比例, 下黑边比例]  —— 验证取色算法第 1 步「V<.10 去黑边」
SPECS = {
    "c01_teal": dict(
        file="c01_teal.jpg", fmt="JPEG", angle=152,
        stops=[[0.0, [16, 74, 84]], [0.45, [26, 122, 128]], [1.0, [8, 34, 48]]],
        blobs=[dict(x=.30, y=.24, r=.42, rgb=[70, 200, 190], a=.62, blend="screen"),
               dict(x=.78, y=.80, r=.46, rgb=[12, 48, 74], a=.70, blend="normal")],
        grain=.05,
    ),
    "c02_amber": dict(
        file="c02_amber.jpg", fmt="JPEG", angle=28,
        stops=[[0.0, [232, 156, 60]], [0.5, [186, 92, 58]], [1.0, [58, 26, 40]]],
        blobs=[dict(x=.68, y=.30, r=.40, rgb=[255, 206, 120], a=.72, blend="screen"),
               dict(x=.22, y=.84, r=.44, rgb=[92, 30, 52], a=.60, blend="normal")],
        grain=.05,
    ),
    "c03_deepblue": dict(
        file="c03_deepblue.jpg", fmt="JPEG", angle=200,
        stops=[[0.0, [22, 44, 96]], [0.55, [46, 92, 168]], [1.0, [10, 18, 44]]],
        blobs=[dict(x=.44, y=.62, r=.46, rgb=[86, 150, 235], a=.60, blend="screen"),
               dict(x=.86, y=.16, r=.30, rgb=[180, 214, 255], a=.38, blend="screen")],
        grain=.04,
    ),
    "c04_magenta": dict(
        file="c04_magenta.jpg", fmt="JPEG", angle=118,
        stops=[[0.0, [184, 58, 128]], [0.5, [108, 42, 148]], [1.0, [28, 16, 52]]],
        blobs=[dict(x=.34, y=.36, r=.44, rgb=[255, 122, 182], a=.58, blend="screen"),
               dict(x=.80, y=.78, r=.36, rgb=[42, 18, 74], a=.66, blend="normal")],
        grain=.05,
    ),
    "c05_forest": dict(
        file="c05_forest.jpg", fmt="JPEG", angle=170,
        stops=[[0.0, [26, 76, 52]], [0.48, [58, 128, 84]], [1.0, [12, 32, 28]]],
        blobs=[dict(x=.60, y=.28, r=.42, rgb=[150, 214, 140], a=.48, blend="screen"),
               dict(x=.24, y=.76, r=.40, rgb=[8, 28, 24], a=.70, blend="normal")],
        grain=.05,
    ),
    "c06_rust": dict(
        file="c06_rust.png", fmt="PNG", angle=68,
        stops=[[0.0, [196, 96, 52]], [0.5, [138, 58, 48]], [1.0, [40, 20, 26]]],
        blobs=[dict(x=.40, y=.44, r=.46, rgb=[246, 166, 96], a=.52, blend="screen"),
               dict(x=.84, y=.86, r=.34, rgb=[36, 14, 22], a=.62, blend="normal")],
        grain=.07,
    ),
    "c07_indigo": dict(
        file="c07_indigo.jpg", fmt="JPEG", angle=236,
        stops=[[0.0, [58, 52, 148]], [0.5, [96, 84, 196]], [1.0, [20, 18, 56]]],
        blobs=[dict(x=.70, y=.60, r=.44, rgb=[150, 140, 255], a=.52, blend="screen"),
               dict(x=.20, y=.22, r=.30, rgb=[24, 20, 66], a=.60, blend="normal")],
        grain=.04,
    ),
    "c08_cyan": dict(
        file="c08_cyan.jpg", fmt="JPEG", angle=310,
        stops=[[0.0, [40, 154, 172]], [0.5, [96, 202, 206]], [1.0, [16, 58, 78]]],
        blobs=[dict(x=.36, y=.66, r=.44, rgb=[196, 250, 250], a=.44, blend="screen"),
               dict(x=.82, y=.20, r=.32, rgb=[12, 62, 92], a=.58, blend="multiply")],
        grain=.04,
    ),
    "c09_wine": dict(
        file="c09_wine.png", fmt="PNG", angle=142,
        stops=[[0.0, [126, 30, 48]], [0.5, [176, 62, 66]], [1.0, [34, 12, 24]]],
        blobs=[dict(x=.56, y=.34, r=.42, rgb=[255, 150, 150], a=.42, blend="screen"),
               dict(x=.22, y=.82, r=.38, rgb=[28, 8, 18], a=.66, blend="normal")],
        grain=.06,
    ),
    "c10_sand": dict(
        file="c10_sand.jpg", fmt="JPEG", angle=96,
        stops=[[0.0, [214, 186, 132]], [0.5, [168, 140, 96]], [1.0, [76, 62, 48]]],
        blobs=[dict(x=.42, y=.30, r=.46, rgb=[255, 240, 200], a=.50, blend="screen"),
               dict(x=.80, y=.80, r=.40, rgb=[92, 70, 46], a=.56, blend="normal")],
        grain=.06,
    ),
    # 近灰封面：验证「S<.10 过滤 → 候选耗尽 → 兜底 accent + shell.bg」（DESIGN §2.2 步 7）
    "c11_gray": dict(
        file="c11_gray.jpg", fmt="JPEG", angle=180,
        stops=[[0.0, [150, 152, 156]], [0.5, [112, 114, 120]], [1.0, [64, 66, 72]]],
        blobs=[dict(x=.50, y=.50, r=.50, rgb=[190, 192, 198], a=.30, blend="screen")],
        grain=.08,
    ),
    # 带黑边封面：验证「V<.10 过滤」
    "c12_letterbox": dict(
        file="c12_letterbox.jpg", fmt="JPEG", angle=150,
        stops=[[0.0, [176, 96, 190]], [0.5, [92, 60, 160]], [1.0, [24, 18, 56]]],
        blobs=[dict(x=.44, y=.40, r=.46, rgb=[236, 176, 255], a=.46, blend="screen")],
        grain=.05, bars=[0.16, 0.16],
    ),
}


def lerp(a, b, t):
    return a + (b - a) * t


def grad_at(stops, t):
    t = min(1.0, max(0.0, t))
    prev = stops[0]
    for s in stops[1:]:
        if t <= s[0]:
            span = (s[0] - prev[0]) or 1e-6
            k = (t - prev[0]) / span
            return tuple(int(round(lerp(prev[1][i], s[1][i], k))) for i in range(3))
        prev = s
    return tuple(int(round(v)) for v in stops[-1][1])


def base_gradient(spec, size):
    """沿 angle 方向的线性渐变：先画竖向色带，放大后旋转正方形裁切。"""
    big = int(size * 2.8)
    strip = Image.new("RGB", (1, 512))
    px = strip.load()
    for y in range(512):
        px[0, y] = grad_at(spec["stops"], y / 511)
    img = strip.resize((big, big), Image.BILINEAR)
    img = img.rotate(spec["angle"] - 180, resample=Image.BILINEAR, expand=True)
    w, h = img.size
    x0, y0 = (w - size) // 2, (h - size) // 2
    return img.crop((x0, y0, x0 + size, y0 + size))


def blob_mask(spec_blob, size):
    r = spec_blob["r"] * size
    cx, cy = spec_blob["x"] * size, spec_blob["y"] * size
    m = Image.new("L", (size, size), 0)
    d = ImageDraw.Draw(m)
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=255)
    m = m.filter(ImageFilter.GaussianBlur(radius=size * 0.15))
    return m.point(lambda v: int(v * spec_blob["a"]))


def apply_blobs(img, spec, size):
    for b in spec["blobs"]:
        layer = Image.new("RGB", (size, size), tuple(b["rgb"]))
        m = blob_mask(b, size)
        if b["blend"] == "screen":
            img = Image.composite(ImageChops.screen(img, layer), img, m)
        elif b["blend"] == "multiply":
            soft = ImageChops.multiply(img, layer)
            img = Image.composite(soft, img, m.point(lambda v: int(v * 0.7)))
        else:
            img = Image.composite(layer, img, m)
    return img


def apply_grain(img, amount, size):
    if amount <= 0:
        return img
    noise = Image.effect_noise((size, size), int(255 * amount * 2.0)).convert("L")
    n = Image.merge("RGB", [noise, noise, noise])
    return Image.blend(img, n, min(0.55, amount * 2.4))


def apply_bars(img, bars, size):
    if not bars:
        return img
    d = ImageDraw.Draw(img)
    top, bot = int(size * bars[0]), int(size * bars[1])
    if top:
        d.rectangle([0, 0, size, top], fill=(4, 4, 6))
    if bot:
        d.rectangle([0, size - bot, size, size], fill=(4, 4, 6))
    return img


def render(spec):
    img = base_gradient(spec, SIZE)
    img = apply_blobs(img, spec, SIZE)
    img = apply_grain(img, spec.get("grain", 0), SIZE)
    img = apply_bars(img, spec.get("bars"), SIZE)
    path = os.path.join(OUT, spec["file"])
    if spec["fmt"] == "JPEG":
        img.save(path, "JPEG", quality=76, optimize=True, progressive=True)
    else:
        img = img.filter(ImageFilter.SMOOTH_MORE)
        img = img.resize((SIZE // 2, SIZE // 2), Image.BILINEAR)   # PNG 样本 1x 存储（验证取色的 PNG 分支）
        img.quantize(colors=32, method=Image.MEDIANCUT).convert("RGB").save(path, "PNG", optimize=True)
    return path


def main():
    total = 0
    for key, spec in SPECS.items():
        p = render(spec)
        sz = os.path.getsize(p)
        total += sz
        print(f"  {os.path.relpath(p, ROOT):34s} {sz/1024:7.1f} KB")
    js = ("// 由 tools/gen-covers.py 自动生成，请勿手改：与 assets/covers/ 同源规格\n"
          "// 浏览器端按此规格复绘到 canvas，作为取色算法的真实像素输入（离线 file:// 可用）。\n"
          "window.SW_ART = " +
          json.dumps({k: dict(file=v["file"], angle=v["angle"], stops=v["stops"],
                              blobs=v["blobs"], grain=v.get("grain", 0), bars=v.get("bars") or 0)
                      for k, v in SPECS.items()}, ensure_ascii=False, separators=(",", ":")) + ";\n")
    with open(os.path.join(ROOT, "js", "art.js"), "w", encoding="utf-8") as f:
        f.write(js)
    print(f"\n共 {len(SPECS)} 张，总量 {total/1024:.1f} KB")
    print("已写出 js/art.js")


if __name__ == "__main__":
    main()
