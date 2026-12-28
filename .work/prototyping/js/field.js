/* SwallowMusic 原型 · 封面场（取色渐变）引擎
   §2.2 步 1–8 全流程 + §4 防闪变五条规则。
   流程：coverKey → 画布绘制 → 降采样 64×64 → MMCQ → 主色 → HSL 派生 → 对比守卫
        → 缓存（键=像素 MD5）→ OKLab 900ms 插值上屏。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const F = (SW.field = {});
  const C = SW.color;
  const LSKEY = 'swallowmusic.fieldcache.v1';

  /* 磁盘缓存（模拟 R14 SQLite 色板缓存）：digest → tokens */
  let disk = {};
  try { disk = JSON.parse(localStorage.getItem(LSKEY) || '{}') || {}; } catch (e) { disk = {}; }

  const imgCache = new Map();
  const artCache = new Map();

  /* ---------------- 封面绘制：优先真实 <img> 解码像素（同源 assets/covers） ---------------- */
  function loadImage(src) {
    if (imgCache.has(src)) return Promise.resolve(imgCache.get(src));
    return new Promise((res, rej) => {
      const im = new Image();
      im.onload = () => { imgCache.set(src, im); res(im); };
      im.onerror = () => rej(new Error('cover load failed: ' + src));
      im.src = src;
    });
  }

  /* file:// 下 canvas 读像素会被安全策略拦截（SecurityError）。
     此时用与图片同源的规格（js/art.js，由 tools/gen-covers.py 导出）在 canvas 复绘，
     像素仍是真实的 canvas 像素 → 降采样/MMCQ 链路完全一致。 */
  function drawArtSpec(key) {
    const spec = (window.SW_ART || {})[key];
    if (!spec) return null;
    if (artCache.has(key)) return artCache.get(key);
    const s = 128;
    const cv = document.createElement('canvas');
    cv.width = s; cv.height = s;
    const ctx = cv.getContext('2d', { willReadFrequently: true });
    const rad = (spec.angle * Math.PI) / 180;
    const dx = Math.sin(rad) * s, dy = Math.cos(rad) * s;
    const g = ctx.createLinearGradient(s / 2 - dx / 2, s / 2 - dy / 2, s / 2 + dx / 2, s / 2 + dy / 2);
    spec.stops.forEach((st) => g.addColorStop(Math.min(1, Math.max(0, st[0])), 'rgb(' + st[1].join(',') + ')'));
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, s, s);
    (spec.blobs || []).forEach((b) => {
      const r = b.r * s;
      const rg = ctx.createRadialGradient(b.x * s, b.y * s, 0, b.x * s, b.y * s, r);
      const col = 'rgba(' + b.rgb.join(',') + ',' + b.a + ')';
      rg.addColorStop(0, col);
      rg.addColorStop(0.62, 'rgba(' + b.rgb.join(',') + ',' + (b.a * 0.42).toFixed(3) + ')');
      rg.addColorStop(1, 'rgba(' + b.rgb.join(',') + ',0)');
      ctx.save();
      ctx.globalCompositeOperation = b.blend === 'multiply' ? 'multiply' : b.blend === 'screen' ? 'screen' : 'source-over';
      ctx.fillStyle = rg;
      ctx.fillRect(0, 0, s, s);
      ctx.restore();
    });
    if (spec.bars && spec.bars[0]) {
      ctx.fillStyle = '#040406';
      ctx.fillRect(0, 0, s, s * spec.bars[0]);
      ctx.fillRect(0, s - s * spec.bars[1], s, s * spec.bars[1]);
    }
    if (spec.grain) {
      const im = ctx.getImageData(0, 0, s, s), d = im.data;
      let seed = 20261227;
      const rnd = () => ((seed = (seed * 1103515245 + 12345) & 0x7fffffff) / 0x7fffffff - 0.5) * 2;
      for (let i = 0; i < d.length; i += 4) {
        const n = rnd() * 255 * spec.grain * 1.4;
        d[i] += n; d[i + 1] += n; d[i + 2] += n;
      }
      ctx.putImageData(im, 0, 0);
    }
    artCache.set(key, cv);
    return cv;
  }

  function pixelsSafe(fn) {
    try { return fn(); } catch (e) { return null; }
  }

  /** 取封面像素：先试真实图片解码，失败（file:// 限制）回退同源规格复绘 */
  F.sourceFor = function (track) {
    if (!track || !track.art) return Promise.resolve(null);
    const src = SW.artUrl(track.art);
    if (!src) return Promise.resolve(null);
    return loadImage(src)
      .then((im) => pixelsSafe(() => C.downsample(im, 64)))
      .then((ds) => ds || (function () {
        const cv = drawArtSpec(track.art);
        return cv ? pixelsSafe(() => C.downsample(cv, 64)) : null;
      })())
      .then((ds) => { F.lastSource = src; return ds; })
      .catch(() => {
        const cv = drawArtSpec(track.art);
        return cv ? pixelsSafe(() => C.downsample(cv, 64)) : null;
      });
  };

  /* ---------------- 计算令牌 ---------------- */
  F.compute = function (track, theme, opts) {
    const st = SW.store.get();
    if (!st.settings.colorPick) return Promise.resolve(F.fallback(theme, '取色关闭'));
    if (!track || !track.art) return Promise.resolve(F.fallback(theme, '无封面'));
    return F.sourceFor(track).then((ds) => {
      if (!ds) return F.fallback(theme, '取色失败');
      const dig = ds.digest;
      const cacheKey = theme + ':' + dig;
      const cached = st.colorCache[cacheKey] || disk[cacheKey];
      if (cached && !opts?.force) {
        F.stat = { digest: dig, cache: 'hit(二次播放不算色)', theme: theme };
        return restore(cached, theme);
      }
      const ex = C.extract(ds);
      if (!ex.ok) {
        disk[cacheKey] = ser(F.fallback(theme, '候选不足 ' + ex.reason));
        saveDisk();
        return F.fallback(theme, '候选不足（' + ex.reason + '）');
      }
      const tok = C.derive(ex.primary, theme);
      tok.meta = { digest: dig, cache: 'miss(首次算色)', filtered: ex.filtered, total: ex.total, boxes: ex.boxes, palette: ex.palette, primaryHex: C.hex(Math.round(ex.primary.rgb.r), Math.round(ex.primary.rgb.g), Math.round(ex.primary.rgb.b)), hue: Math.round(ex.primary.h) };
      disk[cacheKey] = ser(tok);
      saveDisk();
      SW.store.update('colorCache', (c) => Object.assign({}, c, { [cacheKey]: ser(tok) }));
      F.stat = tok.meta;
      return tok;
    });
  };

  function ser(t) {
    if (t.fallback) return { fallback: true, theme: null };
    return {
      fallback: false,
      rgb: t.rgb,
      scrimA: t.scrimA,
      glowA: t.glowA != null ? t.glowA : 0.32,
      guard: t.guard || [],
      meta: t.meta || null
    };
  }
  function restore(o, theme) {
    if (o.fallback) return F.fallback(theme, '缓存：兜底');
    const meta = Object.assign({}, o.meta || {}, { cache: 'hit(二次播放不算色 §2.2 步 8)' });
    const t = { fallback: false, rgb: o.rgb, scrimA: o.scrimA, glowA: o.glowA, guard: o.guard || [], meta: meta };
    F.stat = meta;
    return t;
  }
  function saveDisk() {
    try { localStorage.setItem(LSKEY, JSON.stringify(disk)); } catch (e) {}
  }

  F.fallback = function (theme, reason) {
    const shell = theme === 'light' ? { r: 0xF6, g: 0xF7, b: 0xF9 } : { r: 0x0D, g: 0x0E, b: 0x11 };
    const acc = theme === 'light' ? { r: 0x1F, g: 0x7F, b: 0x73 } : { r: 0x2F, g: 0x9E, b: 0x8F };
    return {
      fallback: true,
      reason: reason || '',
      rgb: { a: shell, b: shell, glow: shell, accent: acc, scrim: shell },
      scrimA: 0,
      glowA: 0,
      guard: [],
      meta: { note: '兜底：shell.bg + 兜底 accent（§2.2 步 7）' }
    };
  };

  /* ---------------- OKLab 插值上屏（§4 防闪变 ①–④） ---------------- */
  let current = null;      // { rgb:{a,b,glow,accent,scrim}, scrimA, glowA, fallback }
  let raf = 0;

  function shellOf(theme) {
    return theme === 'light' ? { r: 0xF6, g: 0xF7, b: 0xF9 } : { r: 0x0D, g: 0x0E, b: 0x11 };
  }

  F.currentFor = function (theme) {
    if (current) return current;
    const acc = theme === 'light' ? { r: 0x1F, g: 0x7F, b: 0x73 } : { r: 0x2F, g: 0x9E, b: 0x8F };
    return { rgb: { a: shellOf(theme), b: shellOf(theme), glow: shellOf(theme), accent: acc, scrim: shellOf(theme) }, scrimA: 0, glowA: 0, fallback: true };
  };

  /**
   * 应用新令牌。
   * ① 取色完成后延迟 120ms 才动；② 新色未出→沿用上一首色（由调用方控制不传）；
   * ③ 900ms OKLab 直线插值 easeInOut；④ 400ms 内连续切歌→从当前插值位置重启；
   * ⑤ 文字层不参与动画（此处只动背景/accent 变量）。
   */
  F.apply = function (tok, theme, opts) {
    opts = opts || {};
    F.lastTok = tok;                      // 供取色自检面板显示守卫/派生中间值
    const from = F.currentFor(theme);
    const to = {
      rgb: {
        a: tok.rgb.a, b: tok.rgb.b, glow: tok.rgb.glow, accent: tok.rgb.accent,
        scrim: tok.rgb.scrim || (theme === 'light' ? { r: 255, g: 255, b: 255 } : { r: 13, g: 14, b: 17 })
      },
      scrimA: tok.scrimA, glowA: tok.glowA != null ? tok.glowA : 0.32, fallback: !!tok.fallback
    };
    if (opts.instant || SW.store.get().settings.motion === false) {
      current = to;
      paint(to, theme);
      return Promise.resolve();
    }
    const delay = 120;                     // 防闪变 ①
    return new Promise((res) => {
      setTimeout(() => {
        const dur = 900;                   // field 令牌
        const t0 = performance.now();
        cancelAnimationFrame(raf);
        const step = () => {
          const p = Math.min(1, (performance.now() - t0) / dur);
          const e = p < 0.5 ? 2 * p * p : 1 - Math.pow(-2 * p + 2, 2) / 2;   // easeInOut
          const mix = {};
          ['a', 'b', 'glow', 'accent', 'scrim'].forEach((k) => {
            mix[k] = C.mixOklab(from.rgb[k] || to.rgb[k], to.rgb[k], e);
          });
          current = {
            rgb: mix,
            scrimA: from.scrimA + (to.scrimA - from.scrimA) * e,
            glowA: from.glowA + (to.glowA - from.glowA) * e,
            fallback: p > 0.5 ? to.fallback : from.fallback
          };
          paint(current, theme);
          if (p < 1) raf = requestAnimationFrame(step);
          else res();
        };
        raf = requestAnimationFrame(step);
      }, delay);
    });
  };

  function rgba(c, a) { return 'rgba(' + Math.round(c.r) + ',' + Math.round(c.g) + ',' + Math.round(c.b) + ',' + a + ')'; }

  /* rev.3 §2.5 落点重分配（🔴 C4）：MMCQ 算法八步不动，只有这里改变「输出去向」——
     皮肤材质固定，**封面色不许铺底**（field.a/b 作废）：
     accent(H₀) → ① 频谱 spec.2–4 色相偏移（clamp ±18°，明度阶梯不动；H₀ 落 15–45° 橙区 → 不偏移）
                  ② 主面板标题条下沿 1px 发光线
     field.glow → 封面/视觉区四周 8px 内发光 α.20（仅此一处）
     palette[1..4] → 列表行首 ● 按专辑分组着色（F.paletteFor，默认橙）
     取色关／无封面／失败／守卫不过 → 固定橙 + metal 原样（§2.5 兜底）。 */
  const FIXED = { h: 28.5, s: 0.86 };      // orange.base #F0993C 的 HSL 色相
  function hueOf(c) { return SW.color.rgbToHsl(c.r, c.g, c.b).h; }
  function shiftFor(h) {
    if (h >= 15 && h <= 45) return 0;                       // 已在橙区 → 不偏移
    let d = ((h - FIXED.h + 540) % 360) - 180;              // 最短弧
    return Math.max(-18, Math.min(18, d * 0.5));            // clamp ±18°
  }
  F.specShift = function () {
    const st = SW.store.get();
    if (!st.settings.colorPick) return 0;
    const cur = F.lastTok && !F.lastTok.fallback ? F.lastTok : null;
    if (!cur) return 0;
    const h = cur.meta && cur.meta.hue != null ? cur.meta.hue : cur.primaryHue;
    if (h == null) return 0;
    return shiftFor(h);
  };

  function paint(cur, theme) {
    const r = document.documentElement.style;
    const st = SW.store.get();
    const on = st.settings.colorPick;
    const rgb = (c) => 'rgb(' + Math.round(c.r) + ',' + Math.round(c.g) + ',' + Math.round(c.b) + ')';
    if (!on || cur.fallback) {
      /* 兜底：固定橙 + metal 原样（§2.5 末行） */
      r.setProperty('--accent', 'var(--teal-base)');
      r.setProperty('--accent-hi', 'var(--teal-hi)');
      r.setProperty('--accent-soft', 'rgba(240,153,60,.22)');
      r.setProperty('--stroke-focus', 'rgba(240,153,60,.55)');
      r.setProperty('--cover-glow', 'transparent');
      r.setProperty('--title-glow', 'transparent');
      r.setProperty('--spec-shift', '0');
      return;
    }
    const h = hueOf(cur.rgb.accent);
    const sh = shiftFor(h);
    /* WCAG 守卫（v4）：accent 叠 panel 底（暗 #1A1E27 / 亮 #FFFFFF）与屏幕底（#0E1216），
       图形 ≥3:1；不达 → 回固定青绿（03 表二 #1 现代 UI 落点，不铺底） */
    const gLcd = SW.color.contrast(cur.rgb.accent, { r: 0x0E, g: 0x12, b: 0x16 });
    const gList = SW.color.contrast(cur.rgb.accent, theme === 'light' ? { r: 0xFF, g: 0xFF, b: 0xFF } : { r: 0x1A, g: 0x1E, b: 0x27 });
    const ok = gLcd >= 2.6 && gList >= 2.8;
    F.guardInfo = { lcd: gLcd, list: gList, ok: ok, hue: h, shift: sh };
    if (!ok) {
      r.setProperty('--accent', 'var(--teal-base)');
      r.setProperty('--accent-hi', 'var(--teal-hi)');
      r.setProperty('--cover-glow', 'transparent');
      r.setProperty('--title-glow', 'transparent');
      r.setProperty('--spec-shift', '0');
      return;
    }
    r.setProperty('--accent', rgb(cur.rgb.accent));
    r.setProperty('--accent-hi', rgb(cur.rgb.glow));
    r.setProperty('--accent-soft', rgba(cur.rgb.accent, 0.22));
    r.setProperty('--stroke-focus', rgba(cur.rgb.accent, 0.55));
    r.setProperty('--cover-glow', rgba(cur.rgb.glow, 0.20));            // 唯一 glow 落点
    r.setProperty('--title-glow', rgba(cur.rgb.accent, 0.55));          // 标题条下沿 1px
    r.setProperty('--spec-shift', String(Math.round(sh)));
  }

  F.reset = function () { current = null; cancelAnimationFrame(raf); };

  /* ---------------- 备用色板（§2.2 步 4：余 4 色作 palette[1..4]）----------------
     列表页「格式徽标用 palette 色」（§3.3）：对库内出现的封面各跑一次真实取色，
     取 MMCQ 排序后的备用色，按格式序号取用；取色失败的封面（近灰）回落 accent。 */
  const paletteByArt = {};
  F.paletteFor = function (artKey) { return (artKey && paletteByArt[artKey]) || null; };
  F.buildPalettes = function (keys) {
    let done = 0;
    keys.forEach((key) => {
      const t = { art: key, id: key };
      F.sourceFor(t).then((ds) => {
        const ex = ds && SW.color.extract(ds);
        if (ex && ex.ok) {
          /* 备用色提亮到可读亮度（暗主题 L≥.55 / 亮主题 L≤.45），避免深色徽标看不见 */
          paletteByArt[key] = [ex.primary].concat(ex.palette).map((c) => {
            const hsl = SW.color.rgbToHsl(c.rgb.r, c.rgb.g, c.rgb.b);
            const theme = SW.store ? SW.store.get().resolvedTheme : 'dark';
            const l = theme === 'dark' ? Math.max(hsl.l, 0.58) : Math.min(hsl.l, 0.42);
            const rgb = SW.color.hslToRgb(hsl.h, Math.max(hsl.s, 0.3), l);
            return { rgb: rgb, hex: SW.color.hex(rgb.r, rgb.g, rgb.b) };
          });
        }
        done++;
        if (done === keys.length && SW.ui) SW.ui.renderLib();
      }).catch(() => { done++; });
    });
  };
  /** 行首 ● 着色（§2.5 palette[1..4] 按专辑分组；无取色 → 默认橙 null） */
  F.dotColor = function (artKey) {
    const pal = F.paletteFor(artKey);
    return pal && pal[1] ? pal[1].hex : (pal && pal[0] ? pal[0].hex : null);
  };
  /** 格式 → palette 色（同一格式在列表内颜色稳定） */
  F.formatColor = function (fmt, artKey) {
    const pal = F.paletteFor(artKey);
    if (!pal || !pal.length) return null;
    const order = ['FLAC', 'ALAC', 'WAV', 'AIFF', 'MP3', 'AAC', 'OGG', 'Opus'];
    const i = Math.max(0, order.indexOf(fmt));
    const c = pal[i % pal.length];
    return c.hex;
  };
})();
