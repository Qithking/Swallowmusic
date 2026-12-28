/* SwallowMusic 原型 · 频谱引擎（v4 · TTPlayer 式，03 表二 #3 于 17:47 补充确认）
   样式三要素（参考千千静听/TTPlayer 频谱）：
     ① 密集细柱：柱宽 1–2px、间隙 ≈ 柱宽，根数按面板实宽自适应（44–96 根，恒 ≥40）
     ② 底部基线：1px 横贯基线（--led-dim 同值），柱从基线上方起画
     ③ 柱顶峰值保持小点：到顶后停留 600ms，再以重力回落（回落动画）
   启停：随播放启停 —— 播放中推进包络；**暂停＝冻结**（柱高与峰值点原地停住，不归零、不掉帧）
   三态（F1 / 设置·外观）：on 常开（暂停冻结）· play 仅播放时绘制 · off 清屏停帧
   数据：真实播放无解码 FFT → 原型用**模拟伪包络**（按曲目 bitrate/BPM 生成，固定种子可复现）
   渲染：单个 Canvas，30fps（spec33）；主窗隐藏即停帧（R11 ②）
   色阶：spec.1→5 五档；封面 MMCQ H₀ → 色相偏移 clamp ±18°（§2.5；H₀ 落橙区 15–45° 不偏移）
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const X = (SW.spec = {});

  const FRAME = 1000 / 30;            // spec33
  const RISE = 1.0;                   // 升快
  const FALL = 0.62;                  // 落慢
  const PEAK_HOLD = 600;              // 峰值点停留 600ms
  const PEAK_FALL = 0.028;            // 峰值点回落步长（重力感）
  /* v6.2（2026-12-28 13:52）：频谱＝透明背景叠在浅色面板上，基线/峰值点随主题取色 */
  const isLight = () => document.documentElement.dataset.theme === 'light' ||
    (!document.documentElement.dataset.theme && matchMedia('(prefers-color-scheme: light)').matches);
  const BASELINE = () => isLight() ? 'rgba(60, 66, 78, .10)' : 'rgba(230,234,240,.28)';   // 底部基线（TTPlayer 式）
  const PEAKDOT = () => isLight() ? 'rgba(40, 46, 58, .16)' : 'rgba(236, 240, 246,.4)';  // 柱顶峰值保持小点
  const SLOT = 4.4;                   // 每柱占位（CSS px）：细柱 + 小间隙
  const BAR_MAX = 2;                  // 细柱上限 2px
  const BAR_MIN = 1;                  // 细柱下限 1px
  const N_MIN = 44;                   // 「约 40+ 根」下限
  const N_MAX = 96;                   // 上限（避免过密糊成一片）

  let raf = 0;
  let last = 0;
  let seed = 0;                       // 当前曲目种子（固定可复现）
  let bpm = 120;
  let BARS = N_MIN;
  let vals = new Float32Array(BARS);
  let peaks = new Float32Array(BARS);
  let peakAt = new Float64Array(BARS);
  let frames = 0;                     // 自检可观测
  let frozen = false;                 // 自检可观测：暂停冻结中
  let barW = 2;                       // 自检可观测：当前柱宽（CSS px）

  X.frames = () => frames;
  X.running = () => !!raf;
  X.bars = () => BARS;
  X.barW = () => barW;
  X.frozen = () => frozen;
  X.level = () => Math.max.apply(null, Array.from(vals));   /* 当前最大柱高（0–1） */
  X.val = (i) => vals[i] || 0;
  X.peak = (i) => peaks[i] || 0;

  function setBars(n) {
    if (n === BARS && vals.length === n) return;
    const oldV = vals, oldP = peaks, oldT = peakAt;
    BARS = n;
    vals = new Float32Array(n);
    peaks = new Float32Array(n);
    peakAt = new Float64Array(n);
    for (let i = 0; i < n; i++) {
      const k = Math.min(i, oldV.length - 1);
      vals[i] = k >= 0 ? oldV[k] : 0;
      peaks[i] = oldP.length && k >= 0 ? oldP[k] : 0;
      peakAt[i] = oldT.length && k >= 0 ? oldT[k] : 0;
    }
  }

  /* 固定 LCG：同一曲目 → 同一包络（可复现） */
  function rnd() { seed = (seed * 1103515245 + 12345) & 0x7fffffff; return seed / 0x7fffffff; }
  function seedFor(str) {
    let h = 2166136261;
    for (let i = 0; i < String(str || '').length; i++) { h ^= String(str || '').charCodeAt(i); h = Math.imul(h, 16777619); }
    return (h >>> 0) % 2147483647;
  }

  /* 每柱相位/幅度（按 bitrate 提能量、BPM 定脉动；低频段更满 = 对数分箱近似） */
  let phase = new Float32Array(N_MAX), amp = new Float32Array(N_MAX), wob = new Float32Array(N_MAX);
  X.setTrack = function (t) {
    seed = seedFor((t ? t.id + t.file : 'idle') + '|v4');
    bpm = t ? 92 + (Math.abs(seedFor(t.file)) % 76) : 100;
    const energy = t ? Math.min(1, 0.45 + (t.kbps || t.bitrate || 160) / 520) : 0.3;
    for (let i = 0; i < N_MAX; i++) {
      phase[i] = rnd() * 6.283;
      amp[i] = energy * (0.35 + rnd() * 0.65) * (1 - i / (N_MAX * 1.6));
      wob[i] = 0.5 + rnd();
    }
  };

  /* 一帧数据推进（升快落慢 + 峰值保持回落）；暂停 → 直接返回＝冻结当前画面 */
  X.step = function (now) {
    const s = SW.store.get();
    const playing = !!s.play.playing && s.settings.spectrum !== 'off';
    frozen = !playing;
    if (!playing) return;                                   /* 暂停冻结（03 表二 #3 补充） */
    const beat = (now / 1000) * (bpm / 60) * Math.PI * 2;
    for (let i = 0; i < BARS; i++) {
      const env = 0.5 + 0.5 * Math.sin(beat * wob[i] + phase[i]);
      const hi = 0.55 + 0.45 * Math.sin(beat * 2.7 + phase[i] * 1.7);
      const target = Math.max(0, Math.min(1, amp[i] * (env * 0.72 + hi * 0.28) + rnd() * 0.06));
      vals[i] = target > vals[i] ? vals[i] + (target - vals[i]) * RISE : vals[i] + (target - vals[i]) * FALL;
      if (vals[i] >= peaks[i]) { peaks[i] = vals[i]; peakAt[i] = now; }
      else if (now - peakAt[i] > PEAK_HOLD) peaks[i] = Math.max(vals[i], peaks[i] - PEAK_FALL);   /* 600ms 后回落 */
    }
  };

  /* 色阶：spec.1→5，H₀ 偏移 ±18°（§2.5） */
  const STOPS = ['#1B6E5F', '#2F9E8F', '#5FD9C6', '#8FE8DA', '#D8F8F2'];   /* v6.4 青绿阶提亮 */
  function shifted() {
    const off = SW.field && SW.field.specShift ? SW.field.specShift() : 0;
    if (!off) return STOPS;
    return STOPS.map((h) => {
      const c = hexToHsl(h);
      const rgb = SW.color.hslToRgb((c.h + off + 360) % 360, c.s, c.l);
      return 'rgb(' + Math.round(rgb.r) + ',' + Math.round(rgb.g) + ',' + Math.round(rgb.b) + ')';
    });
  }
  function hexToHsl(hex) {
    const r = parseInt(hex.slice(1, 3), 16) / 255, g = parseInt(hex.slice(3, 5), 16) / 255, b = parseInt(hex.slice(5, 7), 16) / 255;
    return SW.color.rgbToHsl(r * 255, g * 255, b * 255);
  }

  /* 画布按容器实际尺寸 + DPR 复位（窗口可缩放 → 柱数随之变化） */
  function fit(cv) {
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    const cw = Math.max(1, cv.clientWidth || 320);
    const ch = Math.max(1, cv.clientHeight || 56);
    const w = Math.round(cw * dpr), h = Math.round(ch * dpr);
    if (cv.width !== w || cv.height !== h) { cv.width = w; cv.height = h; }
    const n = Math.max(N_MIN, Math.min(N_MAX, Math.round(cw / SLOT)));
    setBars(n);
    barW = Math.max(BAR_MIN, Math.min(BAR_MAX, Math.floor((cw / n) * 0.58)));
    return { w: w, h: h, dpr: dpr };
  }

  function paintMain(cv) {
    const g = fit(cv);
    const ctx = cv.getContext('2d');
    const W = g.w, H = g.h, dpr = g.dpr;
    ctx.clearRect(0, 0, W, H);
    /* v6.2：频谱＝播放区域背景，不再铺不透明屏底；柱体半透明保证内容可读 */
    const cols = shifted();
    const base = H - Math.round(1 * dpr);                          /* 基线上方为绘图区 */
    const areaH = base - Math.round(2 * dpr);
    const slot = W / BARS;
    const bw = Math.max(1, Math.round(barW * dpr));
    /* 底部基线（TTPlayer 式 1px） */
    ctx.fillStyle = BASELINE();
    ctx.fillRect(0, base, W, Math.max(1, Math.round(1 * dpr)));
    ctx.globalAlpha = isLight() ? 0.14 : 0.22;  /* v6.4（14:07）：氛围级，柱体仅此透明度 */
    for (let i = 0; i < BARS; i++) {
      const v = Math.max(0, Math.min(1, vals[i]));
      const bh = Math.round(v * areaH);
      const x = Math.round(i * slot + (slot - bw) / 2);
      const y = base - bh;
      if (bh > 0) {
        const grad = ctx.createLinearGradient(0, base, 0, base - areaH);
        grad.addColorStop(0, cols[0]); grad.addColorStop(0.45, cols[1]);
        grad.addColorStop(0.72, cols[2]); grad.addColorStop(0.9, cols[3]); grad.addColorStop(1, cols[4]);
        ctx.fillStyle = grad;
        ctx.fillRect(x, y, bw, bh);
      }
    }
    ctx.globalAlpha = 1;
    for (let i = 0; i < BARS; i++) {
      /* 柱顶峰值保持小点 */
      const x = Math.round(i * slot + (slot - bw) / 2);
      const pv = Math.max(0, Math.min(1, peaks[i]));
      const py = base - Math.round(pv * areaH);
      if (py < base - 1) {
        ctx.fillStyle = PEAKDOT();
        ctx.fillRect(x, py, bw, Math.max(1, Math.round(dpr)));
      }
    }
  }

  function clearMain(cv) {
    const ctx = cv.getContext('2d');
    ctx.clearRect(0, 0, cv.width, cv.height);
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    ctx.fillStyle = BASELINE();
    ctx.fillRect(0, cv.height - Math.round(1 * dpr), cv.width, Math.max(1, Math.round(1 * dpr)));
  }

  function frame(now) {
    raf = requestAnimationFrame(frame);
    if (now - last < FRAME) return;                            // 30fps 锁帧
    last = now;
    frames++;
    X.step(now);
    const st = SW.store.get();
    const mode = st.settings.spectrum;                         // on / off / play
    const main = document.getElementById('specMain');
    if (!main) return;
    if (mode === 'off') { clearMain(main); return; }
    if (mode === 'play' && !st.play.playing) { clearMain(main); return; }
    paintMain(main);
  }

  X.start = function () {
    if (raf) return;
    last = 0;
    raf = requestAnimationFrame(frame);
  };
  /* 主窗隐藏即停帧并释放 Canvas（R11 ②） */
  X.stop = function () {
    if (!raf) return;
    cancelAnimationFrame(raf);
    raf = 0;
    const main = document.getElementById('specMain');
    if (main) main.width = main.width;
  };
  /* 供自检：立即绘制一帧（不依赖 rAF） */
  X.paintOnce = function () {
    const main = document.getElementById('specMain');
    if (!main) return;
    if (SW.store.get().settings.spectrum === 'off') { clearMain(main); return; }
    paintMain(main);
  };
})();
