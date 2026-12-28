/* SwallowMusic 原型 · 歌词（R10 / 03 表二 #5：歌词＝独立「歌词秀」副面板，参考 TTPlayer）
   整列逐行滚动：行高 26、当前行 accent.hi **垂直居中**跟随、
   已唱行 @.30、未唱行 @.50（紧邻下一行 @.62）、面板上下渐隐遮罩（.lc-fade）；
   手滚/方向键 → 暂停跟随并浮〔恢复跟随〕（点按钮或 3s 自动恢复）；点行 → seek 至该行时间戳（R10 ②）；
   无歌词／歌词无法解析 → 面板内显示提示卡（R10 ③ 不报错）；
   面板显隐由 js/ui-v4.js 的 U.renderLyricPane / U.toggleLyricPanel 负责，本模块只管滚动与跟随。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const L = (SW.lyric = {});
  const store = SW.store;
  const ROW_H = 26;

  let rows = [];
  let curIdx = -1;
  let manual = false;
  let manualTimer = 0;
  let curOffset = 0;

  L.for = function (t) {
    if (!t || !t.lyric) return null;
    const raw = SW.LRC[t.lyric];
    if (!raw) return { error: true };
    if (!Array.isArray(raw) || !raw.length || raw.some((r) => typeof r[0] !== 'number' || typeof r[1] !== 'string')) return { error: true };
    return { lines: raw.slice().sort((a, b) => a[0] - b[0]) };
  };

  L.render = function () {
    const pane = document.getElementById('paneLyric');
    if (!pane) return;
    const t = SW.player.current();
    const data = L.for(t);
    if (!data || data.error) {
      pane.innerHTML =
        '<div class="lyric-empty">' + SW.icon(data ? 'file-question' : 'text-cursor', { size: 22 }) +
        '<div>' + (data ? '歌词无法解析' : '这首歌没有歌词') + '</div>' +
        '<div style="font-size:var(--fs-secondary);color:var(--text-3)">' +
        (data ? '已退回信息卡（R10 ③ 不报错）' : '把同名 .lrc 放在音频旁边') + '</div></div>';
      rows = [];
      curIdx = -1;
      manual = false;
      paintFoot();
      return;
    }
    rows = data.lines;
    pane.innerHTML =
      '<div class="lyric" id="lyricWin" tabindex="0" aria-label="歌词">' +
      '<div class="lyric-track" id="lyricTrack">' +
      rows.map((r, i) => '<div class="lyric-row" data-i="' + i + '" data-t="' + r[0] + '">' + esc(r[1]) + '</div>').join('') +
      '</div></div>' +
      '<button class="follow-btn" id="followBtn" type="button">' + SW.icon('corner-down-left', { size: 13 }) + '恢复跟随</button>';
    const win = document.getElementById('lyricWin');
    win.addEventListener('wheel', onWheel, { passive: false });
    win.addEventListener('keydown', (e) => {
      if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
      e.preventDefault(); e.stopPropagation();
      manual = true; showFollow(true);
      curOffset += e.key === 'ArrowDown' ? ROW_H : -ROW_H;
      setOffset(curOffset);
      armAutoResume();
      paintFoot();
    });
    if (!pane.dataset.bound) {
      pane.dataset.bound = '1';
      pane.addEventListener('click', (e) => {
        const row = e.target.closest('.lyric-row');
        if (!row) return;
        L.seekTo(+row.dataset.t);
      });
    }
    curIdx = -1;
    L.jump(true);
  };

  function esc(s) { return String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c])); }

  function setOffset(y) {
    const tr = document.getElementById('lyricTrack');
    if (tr) tr.style.transform = 'translateY(' + (-y) + 'px)';
  }

  function targetOffset(idx) {
    const tr = document.getElementById('lyricTrack');
    const win = document.getElementById('lyricWin');
    if (!tr || !win || idx < 0) return curOffset;
    const row = tr.children[idx];
    if (!row) return curOffset;
    return row.offsetTop + row.offsetHeight / 2 - win.clientHeight / 2;   /* 当前行垂直居中 */
  }

  function paintState(tr, idx) {
    if (!tr) return;
    Array.from(tr.children).forEach((el, i) => {
      el.classList.toggle('cur', i === idx);
      el.classList.toggle('past', i < idx);      /* 已唱 @.30 / 未唱 @.50 / 下一行 @.62 */
      el.classList.toggle('next', i === idx + 1);
    });
  }
  /* 面板底栏计数 + 头部跟随态（由渲染层实现，避免本模块直接操作面板 DOM） */
  function paintFoot() {
    if (SW.ui && SW.ui.renderLyricFoot) SW.ui.renderLyricFoot();
  }

  L.auto = function () {
    const s = store.get();
    const t = SW.player.current();
    if (!t || !rows.length) return;
    const pos = s.play.pos;
    let idx = -1;
    for (let i = 0; i < rows.length; i++) if (rows[i][0] <= pos) idx = i; else break;
    if (idx !== curIdx) { curIdx = idx; paintState(document.getElementById('lyricTrack'), idx); paintFoot(); }
    if (manual) return;
    curOffset = targetOffset(Math.max(0, idx));
    setOffset(curOffset);
  };

  /** 切歌 / seek 后位置正确跟随（R10 ②） */
  L.jump = function (instant) {
    manual = false;
    showFollow(false);
    if (!rows.length) { paintFoot(); return; }
    const pos = store.get().play.pos;
    let idx = 0;
    for (let i = 0; i < rows.length; i++) if (rows[i][0] <= pos) idx = i; else break;
    curIdx = idx;
    const tr = document.getElementById('lyricTrack');
    paintState(tr, idx);
    curOffset = targetOffset(idx);
    if (instant && tr) {
      const keep = tr.style.transition;
      tr.style.transition = 'none';
      setOffset(curOffset);
      requestAnimationFrame(() => { tr.style.transition = keep; });
    } else setOffset(curOffset);
    paintFoot();
  };

  L.seekTo = function (sec) {
    manual = false;
    showFollow(false);
    SW.player.seek(sec);
    L.jump(false);
  };

  function onWheel(e) {
    if (!rows.length) return;
    e.preventDefault(); e.stopPropagation();
    manual = true; showFollow(true);
    curOffset += e.deltaY;
    setOffset(curOffset);
    armAutoResume();
    paintFoot();
  }
  function armAutoResume() {
    clearTimeout(manualTimer);
    manualTimer = setTimeout(() => { L.restoreFollow(); }, 3000);   /* 3s 自动恢复跟随 */
  }
  L.restoreFollow = function () {
    manual = false;
    clearTimeout(manualTimer);
    showFollow(false);
    L.jump(false);
  };
  function showFollow(on) {
    const b = document.getElementById('followBtn');
    if (b) b.classList.toggle('on', !!on);
  }
  document.addEventListener('click', (e) => {
    if (e.target.closest && e.target.closest('#followBtn')) L.restoreFollow();
  });
  L.isManual = () => manual;
  L.lineCount = () => rows.length;
  L.curIndex = () => curIdx;
})();
