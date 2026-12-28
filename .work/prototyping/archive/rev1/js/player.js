/* SwallowMusic 原型 · 播放内核 + 取色编排 + 歌词引擎
   - 进度用 250ms tick 推进（R03 验收「≤250ms 刷新」/ DESIGN tick 250ms linear）
   - 四种播放模式（R04 验收含队列首尾边界、随机不长期重复）
   - 切歌 → 取色：新色未出则沿用上一首色（§4 防闪变 ②）
   - 歌词同步（R10）：当前行高亮 + 自动滚动 + 手动滚动「恢复跟随」
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const P = (SW.player = {});
  const store = SW.store;

  let timer = null;
  let lastTick = 0;

  /* ============================ 队列操作（R05） ============================ */
  P.queue = () => store.get().queue.slice();
  P.current = () => SW.track(store.get().play.trackId);
  P.index = () => store.get().queue.indexOf(store.get().play.trackId);

  P.addIds = function (ids, opts) {
    const s = store.get();
    const valid = ids.filter((id) => {
      const t = SW.track(id);
      return t && !t.stale;                       // 失效文件不可入队（R01 ③ / R05）
    });
    const skipped = ids.length - valid.length;
    const q = (opts && opts.replace) ? valid : s.queue.concat(valid);
    store.set({ queue: q }, { reason: 'queue' });
    SW.ui.renderLib();
    if (opts && opts.play) P.playTrack(valid[opts.at || 0] || valid[0]);
    return { added: valid.length, skipped: skipped };
  };
  P.removeAt = function (i) {
    const s = store.get();
    const q = s.queue.slice();
    const wasCurrent = q[i] === s.play.trackId;
    q.splice(i, 1);
    store.set({ queue: q }, { reason: 'queue' });
    if (wasCurrent) {
      if (q.length) {                              /* 删除当前项自动播下一首（R05 ④） */
        const nx = Math.min(i, q.length - 1);
        P.playTrack(q[nx]);
      } else {
        P.stop();
      }
    }
    SW.ui.renderLib();
  };
  P.clear = function () {
    store.set({
      queue: [],
      play: { trackId: null, playing: false, pos: 0, shuffleOrder: [], shuffleIdx: -1 }
    }, { reason: 'clear' });
    SW.ui.renderAll();
  };
  P.move = function (from, to) {
    const s = store.get();
    const q = s.queue.slice();
    if (from < 0 || from >= q.length) return;
    const [id] = q.splice(from, 1);
    let t = to > from ? to - 1 : to;
    t = Math.max(0, Math.min(q.length, t));
    q.splice(t, 0, id);
    store.set({ queue: q }, { reason: 'queue' });   /* 排序后即按新顺序播放（R05 ②） */
    SW.ui.renderLib();
  };

  /* ============================ 播放控制（R03/R04） ============================ */
  P.play = function () {
    const s = store.get();
    if (!s.queue.length || !s.play.trackId) {
      if (s.queue.length) return P.playTrack(s.queue[0]);
      SW.toast('队列为空', 'warn');                 /* R03 ④ 空态提示不报错 */
      SW.ui.pulsePlay();
      return;
    }
    store.set({ play: { playing: true } }, { reason: 'play' });
    P.ensureTimer();
    SW.ui.renderPlayerChrome();
    SW.system.sync();
  };
  P.pause = function () {
    store.set({ play: { playing: false } }, { reason: 'play' });
    SW.ui.renderPlayerChrome();
    SW.system.sync();
  };
  P.toggle = function () {
    store.get().play.playing ? P.pause() : P.play();
  };
  P.stop = function () {
    store.set({ play: { playing: false, pos: 0, trackId: store.get().queue[0] || null } }, { reason: 'play' });
    SW.ui.renderAll();
    SW.system.sync();
  };
  P.setTrack = function (id, opts) {
    opts = opts || {};
    const t = SW.track(id);
    if (!t) return;
    if (t.stale) { SW.toast('该文件已失效，无法播放', 'danger'); return; }   /* R01 ③ */
    const prev = store.get().play.trackId;
    const patch = { trackId: id, pos: opts.pos || 0, playing: opts.playing !== false, resumeNote: opts.resumeNote || null };
    if (typeof opts.shuffleIdx === 'number') patch.shuffleIdx = opts.shuffleIdx;
    store.set({ play: patch }, { reason: 'track' });
    if (id !== prev) {
      SW.ui.renderPlayerAll({ dir: opts.dir || 1 });   /* 封面进出方向（§4 封面切换） */
      SW.lyric.jump(true);
    }
    P.ensureTimer();
    SW.ui.renderPlayerChrome();
    SW.ui.renderLib();
    SW.system.sync();                                   /* R15：系统播控信息同源 */
    if (opts.resumeNote) SW.toast(opts.resumeNote, 'info');
  };
  P.playTrack = function (id, opts) { P.setTrack(id, Object.assign({ playing: true }, opts || {})); };

  /** 双击库中曲目：整库设为队列并从本曲播放（R05 / DESIGN §3.3 库视图） */
  P.playFromLibrary = function (id) {
    const ids = SW.LIB.filter((t) => !t.stale).map((t) => t.id);
    store.set({ queue: ids }, { reason: 'queue' });
    P.playTrack(id);
    SW.toast('已将音乐库设为播放队列', 'info');
  };
  P.playNextOf = function (id) {           /* 右键「下一曲播放」 */
    const s = store.get();
    const q = s.queue.slice();
    const cur = q.indexOf(id);
    if (cur >= 0) q.splice(cur, 1);
    const i = P.index();
    q.splice(i + 1, 0, id);
    store.set({ queue: q }, { reason: 'queue' });
    SW.ui.renderLib();
    SW.toast('已排到下一曲', 'info');
  };

  P.seek = function (sec, opts) {
    const t = P.current();
    if (!t) { SW.toast('队列为空', 'warn'); return; }
    const pos = Math.max(0, Math.min(t.dur - 0.2, sec));
    store.set({ play: { pos: pos } }, { reason: 'seek' });
    SW.ui.renderProgress();
    SW.lyric.jump(!opts || opts.animateLyric !== false);   /* 歌词同帧跳位（§4 进度条） */
    if (!opts || !opts.silent) SW.ui.flashTick();
  };
  P.seekBy = function (d) { P.seek(store.get().play.pos + d); };

  P.setVolume = function (v) {
    const s = store.get();
    const vol = Math.max(0, Math.min(100, Math.round(v)));
    store.set({ play: { volume: vol, muted: vol === 0 ? s.play.muted : false, lastVol: vol > 0 ? vol : s.play.lastVol } }, { reason: 'volume' });
    SW.ui.renderVolume();
    SW.ui.renderPlayerChrome();
  };
  P.toggleMute = function () {
    const s = store.get();
    if (s.play.muted || s.play.volume === 0) {
      store.set({ play: { muted: false, volume: s.play.lastVol || 50 } }, { reason: 'volume' });
    } else {
      store.set({ play: { muted: true, lastVol: s.play.volume } }, { reason: 'volume' });
    }
    SW.ui.renderVolume();
    SW.ui.renderPlayerChrome();
  };

  P.setMode = function (m, opts) {
    const s = store.get();
    store.set({ play: { mode: m, shuffleOrder: m === 'shuffle' ? P.buildShuffle() : [] , shuffleIdx: 0 } }, { reason: 'mode' });
    if (!opts || !opts.silent) {
      SW.ui.renderMode(m);
      SW.ui.renderSettings();
      SW.ui.renderMiniMode();
      P.nextBubble();
    }
  };

  /* ============================ 上下曲 / 模式（R04 边界） ============================ */
  P.buildShuffle = function () {
    const q = store.get().queue.slice();
    for (let i = q.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [q[i], q[j]] = [q[j], q[i]];
    }
    return q;                      /* 一轮内不重复（R04 ②），一轮结束重排 */
  };

  P.prev = function () {
    const s = store.get(), q = s.queue;
    if (!q.length) { SW.toast('队列为空', 'warn'); return; }
    if (s.play.pos > 3) { P.seek(0); return; }         /* 常见播放器行为：>3s 先回从头 */
    const i = P.index();
    let ni;
    if (s.play.mode === 'shuffle') {
      ni = Math.max(0, s.play.shuffleIdx - 1);
      if (s.play.shuffleIdx === 0) { SW.toast('随机顺序内已是第一首', 'info'); return; }
      P.setTrack(s.play.shuffleOrder[ni], { dir: -1, playing: s.play.playing, shuffleIdx: ni });
      return;
    }
    if (i <= 0) {
      if (s.play.mode === 'repeat') { ni = q.length - 1; }
      else { P.seek(0); SW.toast('已是第一首', 'info'); return; }     /* 顺序模式开头边界 */
    } else ni = i - 1;
    P.setTrack(q[ni], { dir: -1, playing: s.play.playing });
  };

  P.next = function (auto) {
    const s = store.get(), q = s.queue;
    if (!q.length) { SW.toast('队列为空', 'warn'); return; }
    if (auto && s.play.mode === 'one') { P.seek(0, { silent: true }); P.play(); return; }  /* 单曲循环 */
    const i = P.index();
    if (s.play.mode === 'shuffle') {
      let idx = s.play.shuffleIdx + 1;
      let order = s.play.shuffleOrder;
      if (!order.length || idx >= order.length) {
        order = P.buildShuffle(); idx = 0;                 /* 重排新一批，仍不长期重复 */
        store.set({ play: { shuffleOrder: order } }, { reason: 'shuffle-reshuffle' });
      }
      P.setTrack(order[idx], { dir: 1, playing: true, shuffleIdx: idx });
      return;
    }
    if (i >= q.length - 1) {
      if (s.play.mode === 'repeat') { P.setTrack(q[0], { dir: 1, playing: true }); return; }
      /* 顺序播放末曲：自动停止 → 按钮脉冲一次（§4） */
      P.pause();
      P.seek(0, { silent: true });
      SW.ui.pulsePlay();
      SW.toast(auto ? '播放结束（顺序模式不循环）' : '已是最后一首', 'info');
      return;
    }
    P.setTrack(q[i + 1], { dir: 1, playing: auto ? true : s.play.playing });
  };

  P.onTrackEnd = function () {
    const s = store.get();
    const gap = s.settings.gapless;
    P.next(true);
    if (gap) SW.ui.markGapless();       /* 曲间无间隙指示（R06 ②演示态） */
  };

  /* ============================ 定时器 ============================ */
  P.ensureTimer = function () {
    if (timer) return;
    lastTick = performance.now();
    timer = setInterval(() => {
      const s = store.get();
      const now = performance.now();
      const dt = (now - lastTick) / 1000;
      lastTick = now;
      if (!s.play.playing) return;
      const t = P.current();
      if (!t) return;
      let pos = s.play.pos + dt;
      if (pos >= t.dur) {
        store.set({ play: { pos: t.dur } }, { reason: 'tick' });
        SW.ui.renderProgress();
        P.onTrackEnd();
        return;
      }
      store.set({ play: { pos: pos } }, { reason: 'tick' });
      SW.ui.renderProgress();
      SW.lyric.auto();
      SW.system.sync();
      SW.sleep.tick(dt);
    }, 250);
  };

  /* ============================ 启动（R14/R17/R19） ============================ */
  P.boot = function () {
    const s = store.get();
    const q = s.queue.length ? s.queue : [];
    const id = q.includes(s.persist.trackId) ? s.persist.trackId : q[0] || null;
    store.set({ play: { mode: s.play.mode || s.settings.defaultMode, volume: s.play.volume } }, { reason: 'boot' });
    if (!id) { SW.ui.renderAll(); return; }
    const resume = s.settings.resumeOnStart && s.persist.pos > 3 && id === s.persist.trackId;
    P.setTrack(id, {
      pos: resume ? Math.min(s.persist.pos, (SW.track(id).dur || 60) - 5) : 0,
      playing: false,
      resumeNote: resume ? '从上次的位置继续（' + SW.fmtDur(s.persist.pos) + '）' : null   /* R19 / §5 */
    });
    if (s.play.mode === 'shuffle') store.set({ play: { shuffleOrder: P.buildShuffle(), shuffleIdx: 0 } }, { reason: 'shuffle' });
  };

  /* ============================ 取色编排（§2.2 / §4 防闪变） ============================ */
  let seq = 0;
  P.recolor = function (opts) {
    opts = opts || {};
    const s = store.get();
    const theme = s.resolvedTheme;
    const my = ++seq;
    /* 防闪变 ②：取色进行中不做任何背景变化（沿用上一首色） */
    if (!s.settings.colorPick) {
      SW.field.reset();
      return SW.field.apply(SW.field.fallback(theme, '取色关闭'), theme, { instant: opts.instant }).then(() => SW.ui.renderFieldInfo());
    }
    const t = P.current();
    return SW.field.compute(t, theme).then((tok) => {
      if (my !== seq) return;                     /* 400ms 内连续切歌：旧结果作废，从当前位置重启（防闪变 ④） */
      return SW.field.apply(tok, theme, { instant: opts.instant }).then(() => SW.ui.renderFieldInfo());
    });
  };

  /* 模式切换气泡（§4：右上出 1.2s 文字气泡） */
  P.nextBubble = function () {
    const m = SW.MODES.find((x) => x.id === store.get().play.mode);
    SW.toast('播放模式：' + (m ? m.label : ''), 'info');
  };
})();
