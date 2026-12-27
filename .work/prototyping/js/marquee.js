/* SwallowMusic 原型 · 曲名 marquee（rev.3 §4 曲名滚动）
   规则：文本宽 > 可视区才滚；起滚前停 1500ms；24px/s 无缝循环（首尾隔 1 空格）；
        末尾停 1500ms 再回卷；暂停＝停滚回起点；切歌立即重置；hover＝暂停便于阅读。
   降级（§5）：容器 overflow + transform 线性循环，只动 transform。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const Q = (SW.marquee = {});

  const SPEED = 24;                 // px/s
  const HOLD = 1500;                // 起滚前 / 末尾停顿
  let raf = 0;
  let t0 = 0;
  let phase = 'hold';               // hold | roll | tail
  let dist = 0;                     // 已滚距离
  let scrollable = 0;               // 文本宽 − 可视宽
  let hover = false;
  let text = '';

  const box = () => document.getElementById('mqBox');
  const el = () => document.getElementById('mqText');

  Q.set = function (html) {
    const e = el();
    if (!e) return;
    if (html === text) return;
    text = html;
    e.innerHTML = html;
    Q.reset();
  };
  /* 切歌 / 暂停 → 立即重置（§4） */
  Q.reset = function () {
    dist = 0; phase = 'hold'; t0 = performance.now();
    const e = el();
    if (e) e.style.transform = 'translateX(0)';
    measure();
    if (!raf) raf = requestAnimationFrame(tick);
  };
  function measure() {
    const b = box(), e = el();
    if (!b || !e) { scrollable = 0; return; }
    /* 首尾隔 1 空格：把文本复制一份用于无缝循环的度量 */
    const tw = e.scrollWidth;
    scrollable = Math.max(0, tw - b.clientWidth + 12);
    b.dataset.scrollable = String(scrollable > 0);
  }
  Q.scrollable = () => scrollable;
  Q.offset = () => dist;

  function tick(now) {
    raf = requestAnimationFrame(tick);
    const s = SW.store.get();
    const e = el();
    if (!e) return;
    /* 暂停＝停滚回起点（§4） */
    if (!s.play.playing) {
      if (dist !== 0) { dist = 0; e.style.transform = 'translateX(0)'; }
      t0 = now; phase = 'hold';
      return;
    }
    if (hover) { t0 = now; return; }                       /* hover＝暂停便于阅读 */
    if (scrollable <= 0) return;                            /* 文本未溢出 → 不滚 */
    const dt = Math.min(200, now - t0);
    t0 = now;
    if (phase === 'hold') {
      dist = 0;
      if (now - (tick.holdFrom || (tick.holdFrom = now)) < HOLD) return;
      if (now - tick.holdFrom >= HOLD) { phase = 'roll'; }
    } else if (phase === 'roll') {
      dist += (SPEED * dt) / 1000;
      if (dist >= scrollable) { dist = scrollable; phase = 'tail'; t0 = now; }
    } else {
      if (now - t0 >= HOLD) { phase = 'hold'; dist = 0; tick.holdFrom = now; }
    }
    e.style.transform = 'translateX(' + (-dist) + 'px)';
  }

  Q.start = function () {
    if (raf) return;
    t0 = performance.now();
    tick.holdFrom = t0;
    raf = requestAnimationFrame(tick);
  };
  Q.stop = function () { if (raf) { cancelAnimationFrame(raf); raf = 0; } };
  Q.hover = function (on) { hover = !!on; if (!on) { t0 = performance.now(); } };
  Q.running = () => !!raf;

  window.addEventListener('resize', measure);
})();
