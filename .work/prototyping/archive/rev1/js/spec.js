/* SwallowMusic 原型 · 频谱引擎（rev.3 §4 频谱动画 / R02 核心）
   - 数据：真实播放无解码 FFT → 原型用**模拟伪包络**（按曲目 bitrate/BPM 生成，固定种子可复现）
   - 渲染：**单个 Canvas** 一次绘 32 柱，30fps（spec33），主窗隐藏即停帧（R11 ②）
   - 柱升快落慢（1.0 / 0.62 每帧）、峰值线 600ms 回落、无信号 1.5s 衰减
   - 色阶：spec.1→5 五档；封面 MMCQ H₀ → 色相偏移 clamp ±18°（§2.5 新落点；H₀ 落橙区 15–45° 不偏移）
   - 两块屏共用同一帧数据：主面板 32 柱 / 封面叠加 12 柱
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const X = (SW.spec = {});

  const BARS = 32;
  const FRAME = 1000 / 30;            // spec33
  const FALL = 0.62;                  // 落慢
  const PEAK_HOLD = 600;              // 峰值线 600ms 回落
  let raf = 0;
  let last = 0;
  let seed = 0;                       // 当前曲目种子（固定可复现）
  let bpm = 120;
  const vals = new Float32Array(BARS);
  const peaks = new Float32Array(BARS);
  const peakAt = new Float64Array(BARS);
  let decay = 0;                      // 无信号衰减计时
  let frames = 0;                     // 自检可观测
  X.frames = () => frames;
  X.running = () => !!raf;
  X.bars = () => BARS;

  /* 固定 LCG：同一曲目 → 同一包络（可复现） */
  function rnd() { seed = (seed * 1103515245 + 12345) & 0x7fffffff; return seed / 0x7fffffff; }
  function seedFor(str) {
    let h = 2166136261;
    for (let i = 0; i < String(str || '').length; i++) { h ^= String(str || '').charCodeAt(i); h = Math.imul(h, 16777619); }
    return (h >>> 0) % 2147483647;
  }

  /* 每柱相位/幅度（按 bitrate 提能量、BPM 定脉动） */
  let phase = new Float32Array(BARS), amp = new Float32Array(BARS), wob = new Float32Array(BARS);
  X.setTrack = function (t) {
    seed = seedFor((t ? t.id + t.file : 'idle') + '|v3');
    bpm = t ? 92 + (Math.abs(seedFor(t.file)) % 76) : 100;
    const energy = t ? Math.min(1, 0.45 + (t.bitrate || 160) / 520) : 0.3;
    for (let i = 0; i < BARS; i++) {
      phase[i] = rnd() * 6.283;
      amp[i] = energy * (0.35 + rnd() * 0.65) * (1 - i / (BARS * 1.5));   // 低频段更满（对数分箱近似）
      wob[i] = 0.5 + rnd();
    }
  };

  /* 一帧数据推进（升快落慢 + 峰值回落 + 无信号 1.5s 衰减） */
  X.step = function (now) {
    const s = SW.store.get();
    const playing = !!s.play.playing && s.settings.spectrum !== 'off';
    const beat = (now / 1000) * (bpm / 60) * Math.PI * 2;
    if (!playing) {
      decay += FRAME;
      const k = decay > 1500 ? 0 : Math.pow(FALL, 1);          // 1.5s 后归零
      for (let i = 0; i < BARS; i++) { vals[i] = Math.max(0, vals[i] * FALL - (decay > 1500 ? 0.02 : 0) * k); }
    } else {
      decay = 0;
      for (let i = 0; i < BARS; i++) {
        const env = 0.5 + 0.5 * Math.sin(beat * wob[i] + phase[i]);
        const hi = 0.55 + 0.45 * Math.sin(beat * 2.7 + phase[i] * 1.7);
        const target = Math.max(0, Math.min(1, amp[i] * (env * 0.72 + hi * 0.28) + rnd() * 0.06));
        vals[i] = target > vals[i] ? vals[i] + (target - vals[i]) * 1.0 : vals[i] + (target - vals[i]) * FALL;   // 升 1.0 / 落 0.62
        if (vals[i] >= peaks[i]) { peaks[i] = vals[i]; peakAt[i] = now; }
        else if (now - peakAt[i] > PEAK_HOLD) peaks[i] = Math.max(vals[i], peaks[i] - 0.02);                      // 600ms 后回落
      }
    }
  };

  /* 色阶：spec.1→5，H₀ 偏移 ±18°（§2.5） */
  const STOPS = ['#8A4A0C', '#D97B18', '#F0993C', '#FEB068', '#FFE6C4'];
  function shifted() {
    const off = SW.field && SW.field.specShift ? SW.field.specShift() : 0;
    if (!off) return STOPS;
    return STOPS.map((h) => {
      const c = hexToHsl(h);
      const rgb = SW.color.hslToRgb(((c.h + off + 360) % 360) / 360, c.s, c.l);
      return 'rgb(' + Math.round(rgb.r) + ',' + Math.round(rgb.g) + ',' + Math.round(rgb.b) + ')';
    });
  }
  function hexToHsl(hex) {
    const r = parseInt(hex.slice(1, 3), 16) / 255, g = parseInt(hex.slice(3, 5), 16) / 255, b = parseInt(hex.slice(5, 7), 16) / 255;
    return SW.color.rgbToHsl(r * 255, g * 255, b * 255);
  }

  function paint(cv, from, to, opts) {
    if (!cv) return;
    const ctx = cv.getContext('2d');
    const w = cv.width, h = cv.height;
    ctx.clearRect(0, 0, w, h);
    /* 屏底（§2.4 lcd.bg 暗底，任何主题皆暗） */
    ctx.fillStyle = opts.screenBg || '#15181a';
    ctx.fillRect(0, 0, w, h);
    if (opts.grid) { ctx.fillStyle = 'rgba(255,255,255,.03)'; for (let y = h - 10; y > 0; y -= 10) ctx.fillRect(0, y, w, 1); }
    const cols = shifted();
    const n = to - from;
    const bw = opts.barW, gap = opts.gap, x0 = opts.x0;
    for (let i = from, k = 0; i < to; i++, k++) {
      const v = Math.max(0, Math.min(1, vals[i]));
      const bh = Math.round(v * (h - 2));
      const x = x0 + k * (bw + gap);
      const y = h - 1 - bh;
      const g = ctx.createLinearGradient(0, h - 1, 0, y);
      g.addColorStop(0, cols[0]); g.addColorStop(0.45, cols[1]); g.addColorStop(0.72, cols[2]); g.addColorStop(0.92, cols[3]); g.addColorStop(1, cols[4]);
      ctx.fillStyle = g;
      ctx.fillRect(x, y, bw, bh);
      if (opts.peaks) {                                        /* 峰值线 1px led.dim */
        const py = h - 1 - Math.round(peaks[i] * (h - 2));
        ctx.fillStyle = 'rgba(230,232,234,.55)';
        ctx.fillRect(x, py, bw, 1);
      }
    }
  }

  function frame(now) {
    raf = requestAnimationFrame(frame);
    if (now - last < FRAME) return;                            // 30fps 锁帧
    last = now;
    frames++;
    X.step(now);
    const st = SW.store.get();
    const mode = st.settings.spectrum;                         // on / off / play
    const off = mode === 'off' || (mode === 'play' && !st.play.playing);
    const main = document.getElementById('specMain');
    const cov = document.getElementById('specCover');
    if (off) {
      if (main) { const c = main.getContext('2d'); c.clearRect(0, 0, main.width, main.height); c.fillStyle = '#15181a'; c.fillRect(0, 0, main.width, main.height); }
      if (cov) { const c = cov.getContext('2d'); c.clearRect(0, 0, cov.width, cov.height); }
      return;
    }
    const s = st.settings;
    if (main) paint(main, 0, BARS, { barW: 3, gap: 1, x0: 3, peaks: true, grid: true });
    /* 封面叠加右 1/3：12 柱（取中段能量），半透明底让封面透出 */
    if (cov) {
      const ctx = cov.getContext('2d');
      ctx.clearRect(0, 0, cov.width, cov.height);
      const cols = shifted();
      const n = 12, bw = 3, gap = 2, x0 = 4;
      for (let k = 0; k < n; k++) {
        const v = Math.max(0, Math.min(1, vals[Math.floor(k * BARS / n)]));
        const bh = Math.round(v * (cov.height - 6));
        const g = ctx.createLinearGradient(0, cov.height - 3, 0, cov.height - 3 - bh);
        g.addColorStop(0, cols[1]); g.addColorStop(0.7, cols[2]); g.addColorStop(1, cols[4]);
        ctx.globalAlpha = 0.92;
        ctx.fillStyle = g;
        ctx.fillRect(x0 + k * (bw + gap), cov.height - 3 - bh, bw, bh);
        ctx.globalAlpha = 1;
      }
    }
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
    [document.getElementById('specMain'), document.getElementById('specCover')].forEach((cv) => {
      if (!cv) return;
      cv.width = cv.width;                                     // 清空并释放位图内容
    });
  };
})();
