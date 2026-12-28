/* SwallowMusic 原型 · LED 点阵时钟（rev.3 §3.1 / §4 LED 时钟）
   - Canvas 自绘 5×7 点阵（不引字体文件，§2.6 字体行）；**灭位也须可见**（α.12 网格）才叫点阵屏
   - 主显 18px ／ 副显 11px；主显内容点击循环：已播 → 剩余 → 总时长 → 自动轮播(4s)（§4）并持久化
   - 暂停时 1Hz 闪烁（亮/灭各 500ms，同参考图）；seek 立即跳位不插值
   - 隐藏主窗即停帧（R11 ②）
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const L = (SW.led = {});

  /* 5×7 点阵字模（列优先 5bit × 7 行） */
  const F5x7 = {
    '0': [0x1f, 0x11, 0x15, 0x19, 0x1f],
    '1': [0x04, 0x0c, 0x04, 0x04, 0x0e],
    '2': [0x1f, 0x01, 0x1f, 0x10, 0x1f],
    '3': [0x1f, 0x01, 0x0f, 0x01, 0x1f],
    '4': [0x10, 0x10, 0x1f, 0x01, 0x01],
    '5': [0x1f, 0x10, 0x1f, 0x01, 0x1f],
    '6': [0x1f, 0x11, 0x1f, 0x11, 0x1f],
    '7': [0x01, 0x01, 0x02, 0x04, 0x1f],
    '8': [0x1f, 0x11, 0x1f, 0x11, 0x1f],
    '9': [0x1f, 0x11, 0x1f, 0x01, 0x1f],
    ':': [0x00, 0x0a, 0x00, 0x0a, 0x00],
    '-': [0x00, 0x00, 0x1f, 0x00, 0x00],
    ' ': [0x00, 0x00, 0x00, 0x00, 0x00],
    /* 字母（轮播标签 / 单位） */
    'E': [0x1f, 0x10, 0x1c, 0x10, 0x1f],
    'L': [0x1f, 0x10, 0x10, 0x10, 0x10],
    'A': [0x0e, 0x11, 0x1f, 0x11, 0x11],
    'P': [0x1f, 0x11, 0x1f, 0x11, 0x11],
    'S': [0x1f, 0x10, 0x0f, 0x01, 0x1f],
    'T': [0x1f, 0x04, 0x04, 0x04, 0x04],
    'O': [0x0e, 0x11, 0x11, 0x11, 0x0e],
    'F': [0x1f, 0x10, 0x1c, 0x10, 0x10],
    'R': [0x1f, 0x11, 0x1e, 0x12, 0x11],
    'M': [0x11, 0x0b, 0x07, 0x0b, 0x11],
    'B': [0x1e, 0x11, 0x0e, 0x11, 0x1e],
    'D': [0x1c, 0x12, 0x11, 0x12, 0x1c],
    'N': [0x11, 0x19, 0x15, 0x13, 0x11],
    'W': [0x11, 0x11, 0x07, 0x0b, 0x11],
    'I': [0x0e, 0x04, 0x04, 0x04, 0x0e],
    'G': [0x0f, 0x10, 0x17, 0x11, 0x0f],
    'H': [0x11, 0x11, 0x1f, 0x11, 0x11],
    'U': [0x11, 0x11, 0x11, 0x11, 0x0f]
  };

  const MODES = ['elapsed', 'remain', 'total', 'rotate'];
  const LABEL = { elapsed: 'ELAPSED', remain: 'REMAIN', total: 'TOTAL', rotate: 'AUTO' };
  let modeIdx = 0;
  let rotIdx = 0;
  let rotTimer = 0;
  let blink = true;
  let raf = 0;
  let lastT = 0;

  L.mode = () => MODES[modeIdx];
  L.setMode = function (m) {
    const i = MODES.indexOf(m);
    if (i >= 0) modeIdx = i;
    rotTimer = 0;
    L.paint();
  };

  /* 主显/副显内容 */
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
    return (h ? String(h) + ':' : '') + String(m).padStart(2, '0') + ':' + String(r).padStart(2, '0');
  }
  function mainText() {
    const x = times();
    let mode = MODES[modeIdx];
    if (mode === 'rotate') mode = ['elapsed', 'remain', 'total'][rotIdx % 3];
    if (mode === 'elapsed') return hhmmss(x.pos);
    if (mode === 'remain') return '-' + hhmmss(x.left);
    return hhmmss(x.dur);
  }
  function labelText() {
    let mode = MODES[modeIdx];
    if (mode === 'rotate') mode = ['elapsed', 'remain', 'total'][rotIdx % 3];
    return LABEL[mode];
  }

  /* 点阵绘制：cell=点边长，gap=点间隙；灭位 α.12 也画（§5 LED 降级说明） */
  function drawStr(ctx, str, x, y, cell, gap, on, dim) {
    let cx = x;
    for (const ch of str) {
      const g = F5x7[ch] || F5x7[' '];
      for (let c = 0; c < 5; c++) {
        const col = g[c];
        for (let r = 0; r < 7; r++) {
          const lit = (col >> r) & 1;
          ctx.fillStyle = lit ? on : dim;
          ctx.fillRect(cx + c * (cell + gap), y + r * (cell + gap), cell, cell);
        }
      }
      cx += 5 * (cell + gap) + cell + gap;      /* 字距＝一个点宽 */
    }
    return cx;
  }
  function strW(str, cell, gap) { return str.length ? str.length * (5 * (cell + gap) + cell + gap) - (cell + gap) : 0; }

  const cv = () => document.getElementById('ledCanvas');
  L.paint = function () {
    const c = cv();
    if (!c) return;
    const ctx = c.getContext('2d');
    const W = c.width, H = c.height;
    ctx.clearRect(0, 0, W, H);
    /* 屏底：lcd.bg + 顶部反光（拟物显示屏） */
    ctx.fillStyle = '#14171a'; ctx.fillRect(0, 0, W, H);
    const gl = ctx.createLinearGradient(0, 0, 0, H);
    gl.addColorStop(0, 'rgba(255,255,255,.06)'); gl.addColorStop(.5, 'rgba(255,255,255,0)');
    ctx.fillStyle = gl; ctx.fillRect(0, 0, W, H);

    const s = SW.store.get();
    const paused = !s.play.playing;
    /* 暂停 1Hz 闪烁：亮/灭各 500ms */
    const mainOn = !(paused && !blink);
    const onCol = mainOn ? '#E6E8EA' : 'rgba(230,232,234,.10)';
    const dimCol = 'rgba(230,232,234,.12)';

    const dpr = 2;
    /* 主显 18px ≈ cell 4 / gap 1（5×7 → 24×34 含边距） */
    const mc = 3 * dpr, mg = 1 * dpr;
    const txt = mainText();
    const mw = strW(txt, mc, mg);
    drawStr(ctx, txt, Math.max(2, (W - mw) / 2), 3 * dpr, mc, mg, onCol, dimCol);
    /* 副显 11px ≈ cell 2 / gap 1 */
    const sc = 1.5 * dpr, sg = 1 * dpr;
    const lab = labelText();
    const sub = hhmmss(times().dur);
    const lw = strW(lab, sc, sg), sw = strW(sub, sc, sg);
    drawStr(ctx, lab, 3 * dpr, 25 * dpr - 4, sc, sg, 'rgba(240,153,60,.85)', dimCol);
    drawStr(ctx, sub, W - sw - 3 * dpr, 25 * dpr - 4, sc, sg, mainOn ? 'rgba(214,218,221,.8)' : dimCol, dimCol);
  };

  /* 30fps 与频谱同节拍（暂停闪烁需 500ms 翻转，故单独计时） */
  function loop(now) {
    raf = requestAnimationFrame(loop);
    if (now - lastT < 1000 / 30) return;
    lastT = now;
    const s = SW.store.get();
    if (!s.play.playing) {
      const b = Math.floor(now / 500) % 2 === 0;
      if (b !== blink) { blink = b; }
    } else blink = true;
    if (MODES[modeIdx] === 'rotate') {
      rotTimer += 33;
      if (rotTimer >= 4000) { rotTimer = 0; rotIdx = (rotIdx + 1) % 3; }   /* 轮播 4s */
    }
    L.paint();
  }
  L.start = function () { if (!raf) { lastT = 0; raf = requestAnimationFrame(loop); } };
  L.stop = function () { if (raf) { cancelAnimationFrame(raf); raf = 0; } };
  L.running = () => !!raf;

  /* 点击循环（§4） */
  L.cycle = function () {
    modeIdx = (modeIdx + 1) % MODES.length;
    rotTimer = 0;
    SW.store.set({ settings: { ledMode: MODES[modeIdx] } });      // 持久化（R14）
    L.paint();
    SW.toast('LED 显示：' + LABEL[MODES[modeIdx]] + '（点击循环 · 已持久化）', 'info', 2200);
  };
})();
