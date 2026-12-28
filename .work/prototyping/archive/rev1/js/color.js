/* SwallowMusic 原型 · 封面取色链路
   严格按 DESIGN.md §2.2 实现：盒式降采样 64×64 → RGBA 线性化 → 过滤 → MMCQ(16 箱) →
   排序 → 主色（记忆色加权）→ HSL 派生 → WCAG 对比守卫 → 兜底 → 缓存（键=封面摘要）。
   背景过渡用 OKLab 直线插值（§4 防闪变 ③），900ms easeInOut。
   纯 JS，无依赖，file:// 可用。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const C = (SW.color = {});

  /* ---------------------------------------------------------------- 色彩空间 */
  function srgbToLin(c) {
    c /= 255;
    return c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
  }
  function linToSrgb(c) {
    const v = c <= 0.0031308 ? c * 12.92 : 1.055 * Math.pow(c, 1 / 2.4) - 0.055;
    return Math.max(0, Math.min(255, Math.round(v * 255)));
  }

  /* RGB(0-255) → HSL(h 0-360, s/l 0-1) */
  function rgbToHsl(r, g, b) {
    r /= 255; g /= 255; b /= 255;
    const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn;
    let h = 0;
    if (d) {
      if (mx === r) h = ((g - b) / d) % 6;
      else if (mx === g) h = (b - r) / d + 2;
      else h = (r - g) / d + 4;
      h *= 60;
      if (h < 0) h += 360;
    }
    const l = (mx + mn) / 2;
    const s = d === 0 ? 0 : d / (1 - Math.abs(2 * l - 1));
    return { h: h, s: s, l: l };
  }
  /* RGB(0-255) → HSB(V/S)，§2.2 步 1 的 V/S 用 HSB 口径 */
  function rgbToHsb(r, g, b) {
    r /= 255; g /= 255; b /= 255;
    const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn;
    let h = 0;
    if (d) {
      if (mx === r) h = ((g - b) / d) % 6;
      else if (mx === g) h = (b - r) / d + 2;
      else h = (r - g) / d + 4;
      h *= 60;
      if (h < 0) h += 360;
    }
    return { h: h, s: mx === 0 ? 0 : d / mx, v: mx };
  }
  function hslToRgb(h, s, l) {
    h = ((h % 360) + 360) % 360;
    const c = (1 - Math.abs(2 * l - 1)) * s;
    const x = c * (1 - Math.abs(((h / 60) % 2) - 1));
    const m = l - c / 2;
    let r = 0, g = 0, b = 0;
    if (h < 60) { r = c; g = x; }
    else if (h < 120) { r = x; g = c; }
    else if (h < 180) { g = c; b = x; }
    else if (h < 240) { g = x; b = c; }
    else if (h < 300) { r = x; b = c; }
    else { r = c; b = x; }
    return { r: Math.round((r + m) * 255), g: Math.round((g + m) * 255), b: Math.round((b + m) * 255) };
  }
  function hslStr(h, s, l) {
    return 'hsl(' + Math.round(h) + ' ' + Math.round(s * 100) + '% ' + Math.round(l * 100) + '%)';
  }
  function hsla(h, s, l, a) {
    return 'hsla(' + Math.round(h) + ' ' + Math.round(s * 100) + '% ' + Math.round(l * 100) + '% / ' + a.toFixed(3) + ')';
  }
  function hex(r, g, b) {
    return '#' + [r, g, b].map((v) => v.toString(16).padStart(2, '0')).join('').toUpperCase();
  }
  function relLum(r, g, b) {
    return 0.2126 * srgbToLin(r) + 0.7152 * srgbToLin(g) + 0.0722 * srgbToLin(b);
  }
  function contrast(rgb1, rgb2) {
    const a = relLum(rgb1.r, rgb1.g, rgb1.b);
    const b = relLum(rgb2.r, rgb2.g, rgb2.b);
    const hi = Math.max(a, b), lo = Math.min(a, b);
    return (hi + 0.05) / (lo + 0.05);
  }
  C.hslToRgb = hslToRgb;
  C.rgbToHsl = rgbToHsl;
  C.contrast = contrast;
  C.hslStr = hslStr;
  C.hex = hex;

  /* ---------------------------------------------------------------- OKLab（§4 防闪变 ③） */
  function rgbToOklab(r, g, b) {
    const lr = srgbToLin(r), lg = srgbToLin(g), lb = srgbToLin(b);
    const l = Math.cbrt(0.4122214708 * lr + 0.5363325363 * lg + 0.0514459929 * lb);
    const m = Math.cbrt(0.2119034982 * lr + 0.6806995451 * lg + 0.1073969566 * lb);
    const s = Math.cbrt(0.0883024619 * lr + 0.2817188376 * lg + 0.6299787005 * lb);
    return {
      L: 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
      a: 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
      b: 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s
    };
  }
  function oklabToRgb(c) {
    const l_ = c.L + 0.3963377774 * c.a + 0.2158037573 * c.b;
    const m_ = c.L - 0.1055613458 * c.a - 0.0638541728 * c.b;
    const s_ = c.L - 0.0894841775 * c.a - 1.291485548 * c.b;
    const l = l_ * l_ * l_, m = m_ * m_ * m_, s = s_ * s_ * s_;
    return {
      r: linToSrgb(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s),
      g: linToSrgb(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s),
      b: linToSrgb(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s)
    };
  }
  C.mixOklab = function (c1, c2, t) {
    /* c1/c2 为 {r,g,b}；返回线性插值后的 rgb */
    const A = rgbToOklab(c1.r, c1.g, c1.b);
    const B = rgbToOklab(c2.r, c2.g, c2.b);
    return oklabToRgb({ L: A.L + (B.L - A.L) * t, a: A.a + (B.a - A.a) * t, b: A.b + (B.b - A.b) * t });
  };

  /* ---------------------------------------------------------------- MD5（缓存键，§2.2 步 8） */
  const MD5_K = (() => {
    const k = new Int32Array(64);
    for (let i = 0; i < 64; i++) k[i] = (Math.floor(Math.abs(Math.sin(i + 1)) * 4294967296)) | 0;
    return k;
  })();
  const MD5_S = [7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22,
    5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20,
    4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23,
    6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21];
  function md5(bytes) {
    let a0 = 0x67452301, b0 = 0xefcdab89, c0 = 0x98badcfe, d0 = 0x10325476;
    const len = bytes.length;
    const withPad = new Uint8Array((((len + 9) >> 6) + 1) << 6);
    withPad.set(bytes);
    withPad[len] = 0x80;
    const bits = len * 8;
    const dv = new DataView(withPad.buffer);
    dv.setUint32(withPad.length - 8, bits >>> 0, true);
    dv.setUint32(withPad.length - 4, Math.floor(bits / 4294967296), true);
    const m = new Int32Array(16);
    for (let off = 0; off < withPad.length; off += 64) {
      for (let i = 0; i < 16; i++) m[i] = dv.getInt32(off + i * 4, true);
      let A = a0, B = b0, Cc = c0, D = d0;
      for (let i = 0; i < 64; i++) {
        let F, g;
        if (i < 16) { F = (B & Cc) | (~B & D); g = i; }
        else if (i < 32) { F = (D & B) | (~D & Cc); g = (5 * i + 1) & 15; }
        else if (i < 48) { F = B ^ Cc ^ D; g = (3 * i + 5) & 15; }
        else { F = Cc ^ (B | ~D); g = (7 * i) & 15; }
        const tmp = D;
        D = Cc; Cc = B;
        const sum = (A + F + MD5_K[i] + m[g]) | 0;
        B = (B + ((sum << MD5_S[i]) | (sum >>> (32 - MD5_S[i])))) | 0;
        A = tmp;
      }
      a0 = (a0 + A) | 0; b0 = (b0 + B) | 0; c0 = (c0 + Cc) | 0; d0 = (d0 + D) | 0;
    }
    const out = [];
    [a0, b0, c0, d0].forEach((w) => {
      for (let i = 0; i < 4; i++) out.push(((w >>> (i * 8)) & 255).toString(16).padStart(2, '0'));
    });
    return out.join('');
  }
  C.md5 = md5;

  /* ---------------------------------------------------------------- 盒式降采样 */
  /** 把 <img>/canvas 缩到 64×64（先 128 高质量绘制，再 2×2 盒式平均），返回 {data,size,linear} */
  C.downsample = function (source, target) {
    target = target || 64;
    const src = document.createElement('canvas');
    const sw = source.naturalWidth || source.width || target;
    const sh = source.naturalHeight || source.height || target;
    src.width = target * 2; src.height = target * 2;
    const sctx = src.getContext('2d', { willReadFrequently: true });
    sctx.imageSmoothingEnabled = true;
    sctx.imageSmoothingQuality = 'high';
    sctx.clearRect(0, 0, src.width, src.height);
    /* 等比 contain 绘制到方形画布（DESIGN §3.2 封面 contain 圆裁） */
    const k = Math.max(src.width / sw, src.height / sh);
    const w = sw * k, h = sh * k;
    sctx.drawImage(source, (src.width - w) / 2, (src.height - h) / 2, w, h);
    const big = sctx.getImageData(0, 0, src.width, src.height).data;

    const out = new Uint8ClampedArray(target * target * 4);
    const scale = src.width / target;   // 2
    for (let y = 0; y < target; y++) {
      for (let x = 0; x < target; x++) {
        let r = 0, g = 0, b = 0, a = 0, n = 0;
        for (let dy = 0; dy < scale; dy++) {
          for (let dx = 0; dx < scale; dx++) {
            const i = (((y * scale + dy) * src.width) + (x * scale + dx)) * 4;
            r += big[i]; g += big[i + 1]; b += big[i + 2]; a += big[i + 3]; n++;
          }
        }
        const o = (y * target + x) * 4;
        out[o] = r / n; out[o + 1] = g / n; out[o + 2] = b / n; out[o + 3] = a / n;
      }
    }
    /* RGBA 线性化（保留 8bit 量化输入的线性副本用于统计） */
    const lin = new Float32Array(out.length);
    for (let i = 0; i < out.length; i += 4) {
      lin[i] = srgbToLin(out[i]); lin[i + 1] = srgbToLin(out[i + 1]);
      lin[i + 2] = srgbToLin(out[i + 2]); lin[i + 3] = out[i + 3] / 255;
    }
    return { data: out, linear: lin, size: target, digest: md5(out) };
  };

  /* ---------------------------------------------------------------- MMCQ 中位切分 */
  function VBox(r0, r1, g0, g1, b0, b1) {
    return { r0, r1, g0, g1, b0, b1, npix: 0, histo: null };
  }
  function vboxVolume(v) {
    return (v.r1 - v.r0 + 1) * (v.g1 - v.g0 + 1) * (v.b1 - v.b0 + 1);
  }
  function vboxCount(v, histo) {
    let n = 0;
    for (let r = v.r0; r <= v.r1; r++)
      for (let g = v.g0; g <= v.g1; g++)
        for (let b = v.b0; b <= v.b1; b++) n += histo[(r << 10) | (g << 5) | b];
    return n;
  }
  function vboxAvg(v, histo) {
    let rr = 0, gg = 0, bb = 0, n = 0;
    for (let r = v.r0; r <= v.r1; r++)
      for (let g = v.g0; g <= v.g1; g++)
        for (let b = v.b0; b <= v.b1; b++) {
          const h = histo[(r << 10) | (g << 5) | b];
          if (!h) continue;
          rr += (r + 0.5) * 8 * h; gg += (g + 0.5) * 8 * h; bb += (b + 0.5) * 8 * h; n += h;
        }
    if (!n) return null;
    return { r: rr / n, g: gg / n, b: bb / n, n: n };
  }
  /** 沿 axis（0=r,1=g,2=b）在位置 i 处的切片像素数（另两维取盒内全量） */
  function sliceCount(histo, v, axis, i) {
    let c = 0;
    if (axis === 0) {
      for (let g = v.g0; g <= v.g1; g++) for (let b = v.b0; b <= v.b1; b++) c += histo[(i << 10) | (g << 5) | b];
    } else if (axis === 1) {
      for (let r = v.r0; r <= v.r1; r++) for (let b = v.b0; b <= v.b1; b++) c += histo[(r << 10) | (i << 5) | b];
    } else {
      for (let r = v.r0; r <= v.r1; r++) for (let g = v.g0; g <= v.g1; g++) c += histo[(r << 10) | (g << 5) | i];
    }
    return c;
  }

  /** 中位切分：沿最长通道把盒子切成像素数各半的两箱 */
  function splitVbox(v, histo) {
    const npix = v.npix || (v.npix = vboxCount(v, histo));
    if (npix < 2) return null;
    const axes = [
      { axis: 0, lo: v.r0, hi: v.r1 },
      { axis: 1, lo: v.g0, hi: v.g1 },
      { axis: 2, lo: v.b0, hi: v.b1 }
    ].sort((a, b) => (b.hi - b.lo) - (a.hi - a.lo));
    for (const { axis, lo, hi } of axes) {
      if (hi - lo < 1) continue;
      const partial = new Int32Array(32);
      let acc = 0;
      for (let i = lo; i <= hi; i++) { acc += sliceCount(histo, v, axis, i); partial[i] = acc; }
      for (let i = lo + 1; i <= hi; i++) {           // 左箱至少含一个通道格
        if (partial[i - 1] >= npix / 2) {
          const left = VBox(v.r0, v.r1, v.g0, v.g1, v.b0, v.b1);
          const right = VBox(v.r0, v.r1, v.g0, v.g1, v.b0, v.b1);
          if (axis === 0) { left.r1 = i - 1; right.r0 = i; }
          else if (axis === 1) { left.g1 = i - 1; right.g0 = i; }
          else { left.b1 = i - 1; right.b0 = i; }
          left.npix = vboxCount(left, histo);
          right.npix = npix - left.npix;
          if (left.npix > 0 && right.npix > 0) return [left, right];
          break;
        }
      }
    }
    return null;
  }

  /** pixels: [{r,g,b}...] 0-255；target 色箱数 */
  function mmcq(pixels, target) {
    const histo = new Int32Array(32768);
    let rmin = 32, rmax = 0, gmin = 32, gmax = 0, bmin = 32, bmax = 0;
    for (const p of pixels) {
      const r = p.r >> 3, g = p.g >> 3, b = p.b >> 3;
      histo[(r << 10) | (g << 5) | b]++;
      if (r < rmin) rmin = r; if (r > rmax) rmax = r;
      if (g < gmin) gmin = g; if (g > gmax) gmax = g;
      if (b < bmin) bmin = b; if (b > bmax) bmax = b;
    }
    let pq = [VBox(rmin, rmax, gmin, gmax, bmin, bmax)];
    pq[0].npix = pixels.length;
    let sig = 0;
    while (sig < 1000) {
      sig++;
      if (pq.length >= target) break;
      /* 按 npix × volume 取优先级最高的可切箱 */
      pq.sort((a, b2) => (b2.npix * vboxVolume(b2)) - (a.npix * vboxVolume(a)));
      let idx = -1;
      for (let i = 0; i < pq.length; i++) if (pq[i].npix > 1 && vboxVolume(pq[i]) > 1) { idx = i; break; }
      if (idx < 0) break;
      const v = pq[idx];
      let sp = splitVbox(v, histo);
      if (!sp) {
        /* 收缩盒边界后再试（MMCQ shrink） */
        let grown = false;
        for (let d = 0; d < 32; d++) {
          if (v.r1 > v.r0 && !grown) { v.r1--; v.npix = vboxCount(v, histo); if (v.npix > 1) { grown = true; } }
          else if (v.g1 > v.g0) { v.g1--; v.npix = vboxCount(v, histo); if (v.npix > 1) { grown = true; break; } }
          else if (v.b1 > v.b0) { v.b1--; v.npix = vboxCount(v, histo); if (v.npix > 1) { grown = true; break; } }
          else break;
        }
        if (grown) { sp = splitVbox(v, histo); }
      }
      if (!sp) continue;
      pq.splice(idx, 1, sp[0], sp[1]);
    }
    return pq.filter((v) => v.npix > 0).map((v) => {
      const avg = vboxAvg(v, histo) || { r: 0, g: 0, b: 0 };
      return { count: v.npix, r: avg.r, g: avg.g, b: avg.b };
    }).sort((a, b) => b.count - a.count);
  }
  C.mmcq = mmcq;

  /* ---------------------------------------------------------------- 主流程 */
  const MEM_HUES = [[10, 45], [180, 230]];   // §2.2 步 4：肤色 / 天青 记忆色区
  function hueMemDist(h) {
    let best = 1e9;
    for (const [a, b] of MEM_HUES) {
      if (h >= a && h <= b) return 0;
      best = Math.min(best, Math.abs(h - a), Math.abs(h - b));
    }
    return best;
  }
  function clamp(v, a, b) { return Math.max(a, Math.min(b, v)); }

  /**
   * 从 64×64 像素数据提取主色与备用色板（§2.2 步 1–4）
   * 返回 { ok, primary:{h,s,l,rgb,hex}, palette:[...], filtered, total, boxes }
   */
  C.extract = function (ds) {
    const d = ds.data, n = ds.size * ds.size;
    const kept = [];
    for (let i = 0; i < n; i++) {
      const o = i * 4;
      const a = d[o + 3];
      if (a < 250) continue;                      // 步 1 过滤：丢透明
      const hs = rgbToHsb(d[o], d[o + 1], d[o + 2]);
      if (hs.v < 0.10 || hs.v > 0.94) continue;   // 去黑边 / 高光白底
      if (hs.s < 0.10) continue;                  // 去灰
      kept.push({ r: d[o], g: d[o + 1], b: d[o + 2], h: hs.h, s: hs.s, v: hs.v });
    }
    if (kept.length < 24) return { ok: false, reason: 'kept=' + kept.length, filtered: kept.length, total: n };

    const boxes = mmcq(kept.map((p) => ({ r: p.r, g: p.g, b: p.b })), 16);   // 步 2
    const scored = boxes.map((bx) => {                                        // 步 3
      const hs = rgbToHsb(bx.r, bx.g, bx.b);
      return {
        r: bx.r, g: bx.g, b: bx.b, count: bx.count,
        hsl: rgbToHsl(bx.r, bx.g, bx.b),
        hsb: hs,
        score: bx.count * (0.55 + hs.s)
      };
    }).sort((a, b) => b.score - a.score).slice(0, 5);

    /* 步 4：离记忆色区加权最近者作 H₀ */
    let pi = 0, best = 1e9;
    scored.forEach((c, i) => {
      const w = (c.hsl.s * 0.6 + 0.4) * hueMemDist(c.hsb.h);
      if (w < best) { best = w; pi = i; }
    });
    const primary = scored.splice(pi, 1)[0];
    return {
      ok: true,
      primary: { h: primary.hsb.h, s: primary.hsl.s, l: primary.hsl.l, rgb: { r: Math.round(primary.r), g: Math.round(primary.g), b: Math.round(primary.b) } },
      palette: scored.map((c) => ({ h: c.hsb.h, s: c.hsl.s, l: c.hsl.l, rgb: { r: Math.round(c.r), g: Math.round(c.g), b: Math.round(c.b) } })),
      filtered: kept.length,
      total: n,
      boxes: boxes.length
    };
  };

  /* 步 5 派生 + 步 6 对比守卫 + 步 7 兜底 */
  C.THEME = {
    dark: {
      a: 0.17, b: 0.07, glow: 0.48, accent: 0.66, scrim: 0.05,
      text: { r: 0xF2, g: 0xF3, b: 0xF6 }, shell: { r: 0x0D, g: 0x0E, b: 0x11 }, fallback: { h: 172, s: 0.54, l: 0.40 }
    },
    light: {
      a: 0.93, b: 0.86, glow: 0.55, accent: 0.38, scrim: 0.98,
      text: { r: 0x14, g: 0x16, b: 0x1A }, shell: { r: 0xF6, g: 0xF7, b: 0xF9 }, fallback: { h: 172, s: 0.61, l: 0.31 }
    }
  };

  C.fallbackTokens = function (theme) {
    const T = C.THEME[theme], f = T.fallback;
    return {
      fallback: true,
      fieldA: { h: T.shell.r, rgb: T.shell, hsl: [T.shell.r, 0, 0] },
      A: { h: f.h, s: 0, l: T.a }, B: { h: f.h, s: 0, l: T.b }, G: { h: f.h, s: clamp(f.s, .45, .7), l: T.glow },
      ACC: { h: f.h, s: clamp(f.s, .5, .78), l: T.accent }, SC: { h: f.h, s: 0.28, l: T.scrim },
      scrimA: theme === 'dark' ? 0.46 : 0.34,
      guard: []
    };
  };

  /** 由主色派生五令牌并做对比守卫 */
  C.derive = function (primary, theme) {
    const T = C.THEME[theme];
    const H = primary.h, S = primary.s;
    const out = {
      fallback: false,
      primaryHue: H,
      A: { h: H, s: clamp(S, 0.30, 0.55), l: T.a },
      B: { h: H + 22, s: clamp(S, 0.35, 0.50), l: T.b },
      G: { h: H, s: clamp(S, 0.45, 0.70), l: T.glow },
      ACC: { h: H, s: clamp(S, 0.50, 0.78), l: T.accent },
      SC: { h: H, s: 0.28, l: T.scrim },
      scrimA: theme === 'dark' ? 0.46 : 0.46,
      glowA: 0.32,
      guard: []
    };

    /* 步 6 对比守卫：accent（大字/图标 ≥3:1）与 text.primary（正文 ≥4.5:1）叠在 field 上 */
    const bgSamples = [out.A, out.B].map((c) => hslToRgb(c.h, c.s, c.l));

    function guard(colorObj, need, label) {
      const c = { h: colorObj.h, s: colorObj.s, l: colorObj.l };
      const dir = theme === 'dark' ? 1 : -1;              // 暗色提亮 / 亮色压暗
      let steps = 0;
      const worstAgainst = (rgb) => Math.min(...bgSamples.map((b) => contrast(rgb, b)));
      while (worstAgainst(hslToRgb(c.h, c.s, c.l)) < need && steps < 12) {
        c.l = clamp(c.l + dir * 0.04, 0.02, 0.98);
        steps++;
      }
      let worst = worstAgainst(hslToRgb(c.h, c.s, c.l));
      if (worst < need) {
        /* 仍不达 → scrim α 每 5% 提升，上限 .80（scrim 变浓会把底色拉向高对比一侧） */
        while (worst < need && out.scrimA < 0.80) {
          out.scrimA = Math.min(0.80, out.scrimA + 0.05);
          const sc = hslToRgb(out.SC.h, out.SC.s, out.SC.l);
          bgSamples[0] = mixRgb(bgSamples[0], sc, out.scrimA);
          bgSamples[1] = mixRgb(bgSamples[1], sc, out.scrimA);
          worst = worstAgainst(hslToRgb(c.h, c.s, c.l));
        }
        out.guard.push(label + ' 加强 scrim α→' + out.scrimA.toFixed(2) + '，实测 ' + worst.toFixed(2) + ':1（需 ≥' + need + '）');
      } else if (steps > 0) {
        out.guard.push(label + ' L ' + (colorObj.l * 100).toFixed(0) + '%→' + (c.l * 100).toFixed(0) + '%（需 ≥' + need + ':1，实测 ' + worst.toFixed(2) + ':1）');
      }
      c.ratio = worst;
      return c;
    }

    function mixRgb(a, b, t) {
      return { r: a.r + (b.r - a.r) * t, g: a.g + (b.g - a.g) * t, b: a.b + (b.b - a.b) * t };
    }

    out.ACC = guard(out.ACC, 3.0, 'accent');
    /* 正文对比：text.primary 叠 field 两层最坏底色 */
    let textWorst = Math.min(...bgSamples.map((b) => contrast(T.text, b)));
    if (textWorst < 4.5) {
      const sc = hslToRgb(out.SC.h, out.SC.s, out.SC.l);
      while (textWorst < 4.5 && out.scrimA < 0.80) {
        out.scrimA = Math.min(0.80, out.scrimA + 0.05);
        textWorst = Math.min(
          contrast(T.text, mixRgb(hslToRgb(out.A.h, out.A.s, out.A.l), sc, out.scrimA)),
          contrast(T.text, mixRgb(hslToRgb(out.B.h, out.B.s, out.B.l), sc, out.scrimA))
        );
      }
      out.guard.push('text.primary 叠 field 实测 ' + textWorst.toFixed(2) + ':1（需 ≥4.5）→ scrim α→' + out.scrimA.toFixed(2));
    }
    out.ratios = { accent: out.ACC.ratio, text: textWorst };
    /* 记录数值供 OKLab 插值 */
    out.rgb = {
      a: hslToRgb(out.A.h, out.A.s, out.A.l),
      b: hslToRgb(out.B.h, out.B.s, out.B.l),
      glow: hslToRgb(out.G.h, out.G.s, out.G.l),
      accent: hslToRgb(out.ACC.h, out.ACC.s, out.ACC.l),
      scrim: hslToRgb(out.SC.h, out.SC.s, out.SC.l)
    };
    return out;
  };

  /* 五令牌 → CSS 变量 + 背景三层（§2.2 末） */
  C.paint = function (tok) {
    if (tok.fallback) {
      return {
        '--field-a': 'var(--shell-bg)',
        '--field-b': 'var(--shell-bg)',
        '--field-glow': 'var(--shell-bg)',
        '--accent': 'var(--accent-fallback)',
        '--field-paint': 'none'
      };
    }
    const A = hslStr(tok.A.h, tok.A.s, tok.A.l);
    const B = hslStr(tok.B.h, tok.B.s, tok.B.l);
    const ACC = hslStr(tok.ACC.h, tok.ACC.s, tok.ACC.l);
    const glowA = tok.G, sA = tok.A, sB = tok.B;
    const glowTop = hsla(glowA.h, glowA.s, glowA.l, tok.glowA != null ? tok.glowA : 0.32);
    const scrimCol = hsla(tok.SC.h, tok.SC.s, tok.SC.l, tok.scrimA);
    const scrimZero = hsla(tok.SC.h, tok.SC.s, tok.SC.l, 0);
    return {
      '--field-a': A,
      '--field-b': B,
      '--field-glow': hslStr(glowA.h, glowA.s, glowA.l),
      '--accent': ACC,
      '--field-glow-a': tok.glowA != null ? String(tok.glowA) : '0.32',
      '--scrim-a': String(tok.scrimA),
      '--field-paint': [
        'linear-gradient(180deg,' + scrimZero + ' 0%,' + scrimCol + ' 100%)',
        'radial-gradient(62% 34% at 50% 18%,' + glowTop + ' 0%,' + hsla(glowA.h, glowA.s, glowA.l, 0) + ' 82%)',
        'linear-gradient(158deg,' + hslStr(sA.h, sA.s, sA.l) + ' 0%,' + hslStr(sB.h, sB.s, sB.l) + ' 100%)'
      ].join(',')
    };
  };
})();
