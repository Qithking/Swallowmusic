/* SwallowMusic 原型 · LCD 数字时钟（v4 高保真）
   - Canvas 自绘七段数码管（矢量 path，不引字体，file:// 可用），幽灵段（灭位）α.08 可见
   - 点击循环：已播 → 剩余 → 总时长 → 自动轮播(4s)，写 settings.ledMode 持久化（R14）
     （v4 线框口径：至少「已播 ↔ 剩余」点击切换，此处沿用 rev.1 四态循环）
   - 暂停时 1Hz 闪烁（亮/灭各 500ms）；数字变化时 200ms 翻动动画（scaleY 压扁 + 高亮衰减）
   - seek / 切歌立即跳位不插值；主窗隐藏即停帧（R11 ②，经 ui.startPaintLoop/stopPaintLoop）
   - 对外 API 与 rev.3 led.js 完全同名（paint/start/stop/running/cycle/setMode/mode），可直接替换。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const L = (SW.led = {});

  const MODES = ['elapsed', 'remain', 'total', 'rotate'];
  const LABEL = { elapsed: '已播', remain: '剩余', total: '总长', rotate: '轮播' };
  let modeIdx = 0;
  let rotIdx = 0;
  let rotTimer = 0;
  let blink = true;
  let raf = 0;
  let lastT = 0;

  /* 翻动动画状态 */
  let prevText = '';
  let flipFrom = 0;
  const FLIP_MS = 200;

  L.mode = () => MODES[modeIdx];
  L.setMode = function (m) {
    const i = MODES.indexOf(m);
    if (i >= 0) modeIdx = i;
    rotTimer = 0;
    L.paint();
  };

  function times() {
    const s = SW.store.get();
    const t = SW.player.current();
    const dur = t ? t.dur : 0;
    const pos = Math.min(s.play.pos, dur);
    return { pos: pos, dur: dur, left: Math.max(0, dur - pos) };
  }
  function hhmmss(sec) {
    sec = Math.max(0, Math.floor(sec));
    const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), r = sec % 60;
    /* 与 SW.fmtDur 口径一致：无小时则 m:ss（不补零），有小时才 h:mm:ss */
    return h ? h + ':' + String(m).padStart(2, '0') + ':' + String(r).padStart(2, '0')
             : m + ':' + String(r).padStart(2, '0');
  }
  function effMode() {
    let mode = MODES[modeIdx];
    if (mode === 'rotate') mode = ['elapsed', 'remain', 'total'][rotIdx % 3];
    return mode;
  }
  function mainText() {
    const x = times();
    const mode = effMode();
    if (mode === 'elapsed') return hhmmss(x.pos);
    if (mode === 'remain') return '-' + hhmmss(x.left);
    return hhmmss(x.dur);
  }
  function labelText() { return LABEL[effMode()]; }

  /* ---------- 七段数码管 ---------- */
  /* 段号：a 顶、b 右上、c 右下、d 底、e 左下、f 左上、g 中 */
  const SEG = {
    '0': 'abcdef', '1': 'bc', '2': 'abged', '3': 'abgcd', '4': 'fgbc',
    '5': 'afgcd', '6': 'afgedc', '7': 'abc', '8': 'abcdefg', '9': 'abcfgd',
    '-': 'g', ' ': ''
  };
  function segPaths(x, y, w, h, t) {
    const g = t * 2;                       /* 段厚 */
    const p = g / 2 + 1;                   /* 端点斜切近似 */
    return {
      a: [[x + p, y], [x + w - p, y], [x + w - g - p, y + g], [x + g + p, y + g]],
      b: [[x + w, y + p], [x + w, y + g + p], [x + w - g, y + 2 * g + p], [x + w - g, y + g + p]],
      c: [[x + w, y + h - g - p], [x + w, y + h - p], [x + w - g, y + h - p], [x + w - g, y + h - g - p]],
      d: [[x + g + p, y + h], [x + w - g - p, y + h], [x + w - p, y + h - g], [x + p, y + h - g]],
      e: [[x, y + h - g - p], [x + g, y + h - g - p], [x + g, y + h - p], [x, y + h - p]],
      f: [[x, y + g + p], [x, y + p], [x + g, y + g + p], [x + g, y + 2 * g + p]],
      g: [[x + g / 2 + p / 2, y + h / 2], [x + g + p, y + h / 2 - g / 2], [x + w - g - p, y + h / 2 - g / 2], [x + w - g / 2 - p / 2, y + h / 2], [x + w - g - p, y + h / 2 + g / 2], [x + g + p, y + h / 2 + g / 2]]
    };
  }
  function digitW(t) { return t * 2.2; }

  /* ---------- 迷你点阵汉字（label）：10×10 字模，用 3×4 简集 ---------- */
  const HZ = {
    '已': ['0111110000', '0100010000', '0100010000', '1111111110', '0100010000', '0100010000', '0111110000', '0100000000', '0100000000', '1110000000'],
    '播': ['0010010100', '1111111110', '0010010100', '1011110101', '1101011010', '1011110101', '0001010000', '1111111111', '0001010000', '0111111100'],
    '剩': ['0101000100', '1111101010', '0101011111', '0101010101', '1111110101', '0100010101', '0101011111', '0101010101', '0111110101', '0100010111'],
    '余': ['0001100000', '0010010000', '0100001000', '1111111110', '0001100000', '0010010000', '0010010000', '0100001000', '0111111000', '0000000000'],
    '总': ['1010101010', '0000000000', '1111111111', '0001100000', '0010010000', '0100001000', '1111111110', '0001100000', '0010010000', '0100001000'],
    '长': ['0001000000', '1111111110', '0001000100', '0001001000', '1111111111', '0001001000', '0001010000', '0001100000', '0001000000', '0000000000'],
    '轮': ['0101110101', '0101010101', '1111111111', '0101010101', '0101110101', '0010001001', '0111111111', '0010001001', '0010010001', '0100100010'],
    '播2': ['0000000000', '0000000000', '0000000000', '0000000000', '0000000000', '0000000000', '0000000000', '0000000000', '0000000000', '0000000000']
  };
  function drawLabel(ctx, str, x, y, px, col) {
    let cx = x;
    for (const ch of str) {
      const m = HZ[ch];
      if (m) {
        ctx.fillStyle = col;
        for (let r = 0; r < 10; r++) for (let c = 0; c < 10; c++) {
          if (m[r][c] === '1') ctx.fillRect(cx + c * px, y + r * px, px, px);
        }
      }
      cx += 10 * px + px * 2;
    }
    return cx;
  }
  function labelW(str, px) { return str.length ? str.length * (10 * px + 2 * px) : 0; }

  /* ---------- 一帧绘制 ---------- */
  const cv = () => document.getElementById('ledCanvas');
  L.paint = function () {
    const c = cv();
    if (!c) return;
    const ctx = c.getContext('2d');
    const W = c.width, H = c.height;
    ctx.clearRect(0, 0, W, H);
    /* 屏底（暗色玻璃，两主题一致） */
    ctx.fillStyle = '#0E1216'; ctx.fillRect(0, 0, W, H);
    const gl = ctx.createLinearGradient(0, 0, 0, H);
    gl.addColorStop(0, 'rgba(255,255,255,.05)'); gl.addColorStop(.55, 'rgba(255,255,255,0)');
    ctx.fillStyle = gl; ctx.fillRect(0, 0, W, H);

    const s = SW.store.get();
    const txt = mainText();
    /* 翻动触发 */
    if (txt !== prevText) { prevText = txt; flipFrom = performance.now(); }
    const fp = Math.min(1, (performance.now() - flipFrom) / FLIP_MS);
    const squeeze = 1 - 0.55 * Math.sin(fp * Math.PI);         /* 中段最扁 */

    const paused = !s.play.playing;
    const lit = !(paused && !blink);                            /* 暂停 1Hz 闪烁 */
    const accent = cssVar('--accent-hi') || '#5FD9C6';
    const onCol = lit ? accent : 'rgba(95,217,198,.18)';
    const ghost = 'rgba(230,234,240,.08)';

    /* 布局：左侧时间主显，右上小字模式标签 */
    const th = H * 0.72;
    let t = th / 1.75;                                          /* 段厚 */
    let widths = txt.split('').map((ch) => ch === ':' ? t * 1.0 : digitW(t) + t);
    let tw = widths.reduce((a, b) => a + b, 0);
    const lab = labelText();
    const lpx = Math.max(1, t / 11);
    let lw = labelW(lab, lpx);
    /* 超宽 → 缩 */
    const avail = W - 16 - lw - 10;
    if (tw > avail) { t *= avail / tw; widths = txt.split('').map((ch) => ch === ':' ? t * 1.0 : digitW(t) + t); tw = widths.reduce((a, b) => a + b, 0); }
    const x0 = 8, y0 = (H - th) / 2;

    ctx.save();
    ctx.translate(x0 + tw / 2, H / 2);
    ctx.scale(1, squeeze);
    ctx.translate(-(x0 + tw / 2), -H / 2);
    let x = x0;
    for (let i = 0; i < txt.length; i++) {
      const ch = txt[i];
      if (ch === ':') {
        ctx.fillStyle = lit ? onCol : ghost;
        ctx.fillRect(x + t * .2, y0 + th * .28, t * .6, t * .6);
        ctx.fillRect(x + t * .2, y0 + th * .58, t * .6, t * .6);
        x += widths[i];
        continue;
      }
      const w = digitW(t), g = t * 2;
      const paths = segPaths(x, y0, w, th, t);
      const segs = SEG[ch] || '';
      for (const k of 'abcdefg') {
        ctx.beginPath();
        const pts = paths[k];
        ctx.moveTo(pts[0][0], pts[0][1]);
        for (let p = 1; p < pts.length; p++) ctx.lineTo(pts[p][0], pts[p][1]);
        ctx.closePath();
        ctx.fillStyle = segs.indexOf(k) >= 0 ? onCol : ghost;
        ctx.fill();
      }
      x += w + t;
    }
    ctx.restore();

    /* 模式标签 + 底部反光 */
    ctx.globalAlpha = 0.9;
    drawLabel(ctx, lab, W - lw - 8, 7, lpx, lit ? 'rgba(230,234,240,.5)' : 'rgba(230,234,240,.2)');
    ctx.globalAlpha = 1;
  };

  function cssVar(name) {
    return (getComputedStyle(document.documentElement).getPropertyValue(name) || '').trim();
  }

  /* ---------- 帧循环（与频谱同节拍 30fps） ---------- */
  function loop(now) {
    raf = requestAnimationFrame(loop);
    if (now - lastT < 1000 / 30) return;
    lastT = now;
    const s = SW.store.get();
    if (!s.play.playing) {
      const b = Math.floor(now / 500) % 2 === 0;
      blink = b;
    } else blink = true;
    if (MODES[modeIdx] === 'rotate') {
      rotTimer += 33;
      if (rotTimer >= 4000) { rotTimer = 0; rotIdx = (rotIdx + 1) % 3; }   /* 轮播 4s */
    }
    L.paint();
  }
  L.start = function () { if (!cv()) return; /* v6.2：LED 时钟已从界面移除，无画布不启帧 */ if (!raf) { lastT = 0; raf = requestAnimationFrame(loop); } };
  L.stop = function () { if (raf) { cancelAnimationFrame(raf); raf = 0; } };
  L.running = () => !!raf;
  L.text = () => prevText;
  L.flipProgress = () => Math.min(1, (performance.now() - flipFrom) / FLIP_MS);

  /* 点击循环（已播 → 剩余 → 总时长 → 轮播），持久化（R14） */
  L.cycle = function () {
    modeIdx = (modeIdx + 1) % MODES.length;
    rotTimer = 0;
    SW.store.set({ settings: { ledMode: MODES[modeIdx] } });
    L.paint();
    SW.toast('数字时钟：' + LABEL[MODES[modeIdx]] + '（点击循环 · 已持久化）', 'info', 2200);
  };
})();
