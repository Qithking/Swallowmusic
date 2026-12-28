/* SwallowMusic 原型 · 渲染层（v4 高保真 · 上下双面板骨架）
   骨架 = wireframe-v4.html：上＝正在播放面板（封面/曲名marquee/艺术家专辑/格式徽标/LCD时钟/
   频谱/播控+进度+音量/输出徽标），下＝播放列表面板（列表⇄歌词tab/快速搜索/表头排序/
   双行曲目条目/交替纹/当前行高亮/汇总行/设置入口）；设置为独立小窗。
   状态源仍为 js/store.js；屏件由 js/spec.js + js/led-v4.js + js/marquee.js 自绘，本层只喂数据。
   取色 accent 仅用于强调位（当前行/进度/歌词高亮/时钟/徽标），不铺底（v4 解读 R:field）。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const U = (SW.ui = {});
  const store = SW.store;
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s == null ? '' : s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
  const khz = (sr) => (sr / 1000).toString().replace(/\.0$/, '');

  U.sort = { key: '', dir: 1 };
  U._rows = [];
  U.view = 'list';           // list | lyric（列表面板 tab）
  let paintLoop = 0;
  let gaplessFlash = 0;

  /* ============================ 总入口 ============================ */
  U.renderAll = function () {
    U.renderChrome();
    U.renderMain();
    U.renderList();
    U.renderLyricPane();
    U.renderSettings();
    U.renderFoot();
    U.renderMini();
    U.renderMinibar();
    U.renderKeysPanel();
    U.renderFieldInfo();
  };

  /* ============================ 窗口壳 / 区域态（v6 四区域 + 磁吸） ============================ */
  U.renderChrome = function () {
    const s = store.get();
    const root = document.documentElement;
    root.dataset.theme = s.resolvedTheme;
    root.dataset.os = s.ui.os;
    root.dataset.motion = s.settings.motion ? 'on' : 'off';
    const win = $('win');
    if (!win) return;
    /* 状态位落在每个 frame 上（区域可能被搬到 frame1/frame2，样式选择器保持 v5 口径） */
    const flags = {
      os: s.ui.os, panel: s.ui.panelOpen === false ? 'off' : 'on', playing: String(!!s.play.playing),
      unfocused: String(!s.ui.focused), zebra: String(!!s.settings.zebra), spec: s.settings.spectrum || 'on'
    };
    const empty = isEmpty();
    flags.empty = String(empty);
    document.querySelectorAll('.frame').forEach((f) => Object.keys(flags).forEach((k) => { f.dataset[k] = flags[k]; }));
    root.dataset.panel = flags.panel;
    root.dataset.playing = flags.playing;
    root.dataset.spec = flags.spec;
    root.dataset.empty = flags.empty;
    root.dataset.zebra = flags.zebra;
    root.dataset.unfocused = flags.unfocused;
    if (!SW.dock) return;
    SW.dock.apply();                           /* 区域搬运 + 标题栏折叠 + 外框尺寸位置（磁吸渲染） */

    /* 统一标题栏（= 组合首位区域的标题栏；播放区域永远是首位） */
    $('tbLogo').innerHTML = SW.icon('disc', { size: 12 });
    $('tlMin').innerHTML = SW.icon('minus', { size: 9, strokeWidth: 2.6 });
    $('tlZoom').innerHTML = SW.icon('plus', { size: 8, strokeWidth: 2.6 });
    $('tlClose').innerHTML = SW.icon('x', { size: 9, strokeWidth: 2.6 });
    $('btnWinMin').innerHTML = SW.icon('minus', { size: 12 });
    $('btnWinZoom').innerHTML = SW.icon('maximize', { size: 11 });
    $('btnWinClose').innerHTML = SW.icon('x', { size: 12 });
    $('btnMenuMain').innerHTML = SW.icon('menu', { size: 12 });
    $('tbTraffic').style.display = s.ui.os === 'macos' ? 'flex' : 'none';
    $('tbActions').style.display = s.ui.os === 'macos' ? 'none' : 'flex';
    U.renderToolbar();                       /* 标题栏 / 工具条的歌词面板钮态随状态同步 */
    const t = SW.player.current();
    $('tbTitleText').textContent = 'SwallowMusic';
    $('tbTitleText').title = t ? 'SwallowMusic — ' + (t.title || t.file) + ' · ' + (t.artist || '未知艺术家') : 'SwallowMusic';
    $('tbScan').hidden = !s.ui.scanning;
    $('tbScan').innerHTML = s.ui.scanning ? SW.icon('refresh-cw', { size: 11 }) + '正在索引… ' + Math.round(s.ui.scanPct) + '%' : '';

    /* 舞台占位（R11 / R12 ④） */
    $('stageNote').classList.toggle('on', !s.ui.windowVisible && !s.quit);
    $('stageNoteIcon').innerHTML = SW.icon('headphones', { size: 26 });
    $('stageNoteText').textContent = '关闭行为：' + closeLabel(s.settings.closeBehavior) + '（设置·播放 可改）· 托盘/菜单栏图标仍在 · 频谱与 LED 已停帧（R11 ②）';
    $('btnShowMain').innerHTML = SW.icon('window-restore', { size: 12 }) + '显示主界面';
    $('btnShowMini').innerHTML = SW.icon('audio-waveform', { size: 12 }) + '打开 mini 面板';
    $('quitNote').classList.toggle('on', !!s.quit);
    $('quitIcon').innerHTML = SW.icon('power', { size: 26 });
    const restart = $('btnRestart');
    if (restart) restart.innerHTML = SW.icon('refresh-cw', { size: 12 }) + '重新启动（恢复队列/位置/设置 R14）';
    SW.system.sync();
  };
  function closeLabel(b) { return b === 'hide' ? '隐藏继续播放' : b === 'tray' ? '最小化到托盘' : '退出应用'; }

  function isEmpty() {
    const s = store.get();
    if (s.ui.libView === 'fav') return !(s.favs || []).length;
    return s.ui.libView === 'queue' ? !s.queue.length : !SW.LIB.filter((t) => !t.hidden && !s.settings.noFolder).length;
  }

  /* ============================ 上：正在播放面板 ============================ */
  U.renderMain = function () {
    U.renderStatus();
    U.renderCover();
    U.renderTransport();
    U.renderMode();
    U.renderVolume();
    U.renderProgress();
    U.renderChips();
  };

  /* AIMP 状态行：主显「艺术家 - 标题」跑马灯 · 副显专辑(年份) · 同行尾格式/采样/体积纯文本 · 右侧数字时钟 */
  U.renderStatus = function () {
    const s = store.get();
    const t = SW.player.current();
    /* v6.1 草稿口径：主行大字＝歌曲名称（marquee），作者/专辑在副行 niArtist */
    const label = t
      ? esc(t.title || t.file)
      : (s.queue.length ? '队列 ' + s.queue.length + ' 首 · 未播放' : '未在播放');
    SW.marquee.set(label);
    /* v6.1（2026-12-28 13:30 草稿口径）：nowSub 独立副行取消，专辑信息并入 niArtist */
    /* 草稿主行：歌曲名称 / 作者信息 + 标签 ＋ 右上心形收藏钮 */
    const nt = $('niTitle'), na = $('niArtist'), fav = $('btnFav');
    if (nt) { nt.textContent = t ? (t.title || t.file) : '未在播放'; nt.title = nt.textContent; }
    if (na) na.innerHTML = t
      ? esc(t.artist || '未知艺术家') + '<em> · ' + esc(t.album || '未分类') + (t.year ? ' · ' + t.year : '') + '</em>'
      : '—';
    if (fav) {
      const on = !!t && U.isFav(t.id);
      fav.innerHTML = SW.icon('heart', { size: 16 });
      fav.classList.toggle('on', on);
      fav.dataset.id = t ? t.id : '';
      fav.title = (on ? '取消收藏' : '收藏') + '（我的收藏 · 演示数据，03 表二 #11）';
      fav.setAttribute('aria-pressed', String(on));
    }
    /* v6.2（2026-12-28 13:44）：nowMeta 元数据行删除，该位置并入控制钮行；
       格式/采样/体积信息移至封面悬停 title（R08 ① 信息由来保留，展示降级为 tooltip） */
    const cover = $('coverBox');
    if (cover) cover.title = t
      ? t.fmt + ' · ' + t.kbps + ' kbps · ' + khz(t.sr) + 'k/' + t.bits + ' · ' + Number(t.size || 0).toFixed(2) + ' MB'
      : '';
  };

  /* 封面（取色来源；切换淡入 420ms） */
  U.renderCover = function (opts) {
    const s = store.get();
    const t = SW.player.current();
    const box = $('coverBox');
    const img = $('coverImg');
    const key = t && t.art ? t.art : '';
    if (box.dataset.key !== key) {
      box.dataset.key = key;
      if (key) {
        img.src = SW.artUrl(key);
        img.classList.add('on');
        box.classList.add('has-art');
        img.alt = (t.title || t.file) + ' 专辑封面';
      } else {
        img.classList.remove('on');
        img.removeAttribute('src');
        box.classList.remove('has-art');
        $('coverPh').innerHTML = SW.icon('audio-lines', { size: 30 }) + '<span>' + (t ? '无内嵌封面' : '未知专辑') + '</span>';
      }
    }
    if (opts && opts.dir && s.settings.motion) {
      /* 封面切换动画 420ms：淡入 + 位移 */
      img.animate(
        [{ opacity: 0, transform: 'scale(1.04) translateX(' + (opts.dir > 0 ? 10 : -10) + 'px)' }, { opacity: 1, transform: 'none' }],
        { duration: 420, easing: 'cubic-bezier(.22,.61,.36,1)' }
      );
    }
  };
  U.animateCoverSwap = function (dir) { U.renderCover({ dir: dir }); };

  /* 播控钮 + 分隔条 + 底部工具条（Lucide 内联 SVG，禁 emoji） */
  U.renderTransport = function () {
    const s = store.get();
    const p = $('btnPlay');
    p.dataset.state = s.play.playing ? 'playing' : 'paused';
    p.innerHTML = SW.icon(s.play.playing ? 'pause' : 'play', { size: 18, fill: true });
    p.title = (s.play.playing ? '暂停' : '播放') + '（空格 / 媒体键）';
    $('btnPrev').innerHTML = SW.icon('skip-back', { size: 14 });
    $('btnNext').innerHTML = SW.icon('skip-forward', { size: 14 });
    const bs = $('btnStop'); if (bs) bs.innerHTML = SW.icon('stop', { size: 11, fill: true }); /* v6.2 严格图：停止钮移出主行（右键/快捷键仍可用） */
    $('quickIcon').innerHTML = SW.icon('search', { size: 13 });
    $('quickClear').innerHTML = SW.icon('x', { size: 11 });
    $('btnSettings').innerHTML = SW.icon('settings', { size: 12 });
    $('btnSettings').title = '设置（独立小窗）';
    $('btnClearQueue').innerHTML = SW.icon('list-x', { size: 13 });
    /* 底部工具条（AIMP：+ − ↑ ↓） */
    $('btnTbAdd').innerHTML = SW.icon('plus', { size: 13 });
    $('btnTbRemove').innerHTML = SW.icon('minus', { size: 13 });
    $('btnTbUp').innerHTML = SW.icon('arrow-up', { size: 13 });
    $('btnTbDown').innerHTML = SW.icon('arrow-down', { size: 13 });
    const queue = s.ui.libView === 'queue';
    const noSel = !s.ui.selId;
    $('btnTbRemove').disabled = !queue || noSel;
    $('btnTbUp').disabled = !queue || noSel;
    $('btnTbDown').disabled = !queue || noSel;
    /* tab 文案（草稿标题行：我的收藏 | 音乐库 ＋ v5 队列视图）由 renderToolbar 同步选中态 */
    const tf = $('tabFav');
    if (tf) tf.textContent = '我的收藏';
    $('tabQueue').textContent = '播放队列';
    $('tabLibrary').textContent = '音乐库';
  };

  /* 我的收藏 ⇄ 音乐库 ⇄ 播放队列（tab 切换，R01 / R05 / 03 表二 #10） */
  U.setLibView = function (v) {
    if (store.get().ui.libView === v) return;
    store.set({ ui: { libView: v } });
    U.renderList();
    U.renderToolbar();
    SW.toast(v === 'queue' ? '已切到播放队列（Default）'
      : v === 'fav' ? '已切到我的收藏（演示数据 ＝ 心形点亮的曲目，03 表二 #11 待确认）'
      : '已切到音乐库：双击曲目＝整库设为队列并从本曲播放（R05 ②）', 'info');
  };

  /* 底部工具条动作：加入 / 移出 / 上移 / 下移（R05） */
  U.tbAdd = function () {
    const q = store.get().queue;
    const pool = SW.LIB.filter((t) => !t.hidden && !t.stale && q.indexOf(t.id) < 0);
    if (!pool.length) { SW.toast(q.length ? '队列已包含全部可播放曲目' : '音乐库为空：先在 设置·音乐库 添加文件夹（R01）', 'warn'); return; }
    const r = SW.player.addIds(pool.map((t) => t.id));
    store.set({ ui: { libView: 'queue' } });
    U.renderAll();
    SW.toast('已把 ' + r.added + ' 首加入队列' + (r.skipped ? '，跳过 ' + r.skipped + ' 首失效文件（R01 ③）' : '') + '（R05 ①）', 'info');
  };
  U.tbRemove = function () { U.moveSel(0); };
  U.tbMove = function (d) { U.moveSel(d); };
  U.moveSel = function (d) {
    const s = store.get();
    if (s.ui.libView !== 'queue') { SW.toast('仅队列（Default）可调整曲目（R05）', 'info'); return; }
    const id = s.ui.selId;
    if (!id) { SW.toast('先单击选中一行，再上移 / 下移 / 移出', 'info'); return; }
    const i = s.queue.indexOf(id);
    if (i < 0) return;
    if (d === 0) {
      SW.player.removeAt(i);
      store.set({ ui: { selId: null } });
      U.renderAll();
      SW.toast('已移出队列' + (id === s.play.trackId ? '，自动播放下一首（R05 ④）' : ''), 'info');
      return;
    }
    const to = d < 0 ? i - 1 : i + 2;   /* P.move 以「原数组插入锚点」为准：下移需 +2（同菜单 上移/下移） */
    if (to === i || to < 0 || to >= s.queue.length + 1) { SW.toast(d < 0 ? '已经是第一首' : '已经是最后一首', 'info'); return; }
    SW.player.move(i, to);
    U.renderAll();
    SW.toast('已' + (d < 0 ? '上移' : '下移') + '到第 ' + (to + 1) + ' 首，按新顺序播放（R05 ②）', 'info');
  };

  /* 播放模式钮（四模式循环 + 旋转反馈） */
  U.renderMode = function () {
    const s = store.get();
    const m = SW.MODES.find((x) => x.id === s.play.mode) || SW.MODES[0];
    const b = $('btnMode');
    b.innerHTML = SW.icon(m.icon, { size: 14 });
    b.title = '播放模式：' + m.label + '（点击循环 / Ctrl+Shift+M）';
    b.classList.toggle('on', m.id !== 'order');
    const sh = $('btnShuffle'), rp = $('btnRepeat');      /* 可选宽窗附加钮（默认 400 宽仅 5 钮，同 v4 线框） */
    if (sh) { sh.innerHTML = SW.icon('shuffle', { size: 14 }); sh.classList.toggle('on', m.id === 'shuffle'); }
    if (rp) { rp.innerHTML = SW.icon(m.id === 'one' ? 'repeat-1' : 'repeat', { size: 14 }); rp.classList.toggle('on', m.id === 'repeat' || m.id === 'one'); }
    U.renderMiniMode();
  };
  U.swapModeAnim = function () {
    ['btnMode', 'btnShuffle', 'btnRepeat'].forEach((id) => {
      const b = $(id);
      if (!b) return;
      b.classList.add('spin');
      setTimeout(() => b.classList.remove('spin'), 260);   /* 模式切换旋转反馈 */
    });
  };
  U.pulsePlay = function () {
    const b = $('btnPlay');
    if (!b) return;
    b.classList.add('pulse');
    setTimeout(() => b.classList.remove('pulse'), 280);    /* 末曲自动停 → ▶ 脉冲 */
  };

  /* 音量（轨道 + 图标 + 静音） */
  U.renderVolume = function () {
    const s = store.get();
    const v = s.play.muted ? 0 : s.play.volume;
    const fill = $('volFill'); if (fill) fill.style.width = v + '%';
    const knob = $('volKnob'); if (knob) knob.style.left = v + '%';
    const vn = $('volNum');
    if (vn) vn.textContent = s.play.muted ? 'MUTE' : v + '%';
    const vi = $('btnVolIcon');                              /* v6.2 严格图：百分比并入喇叭 title */
    if (vi) vi.title = '静音 / 恢复（M）· ' + (s.play.muted ? 'MUTE' : v + '%');
    const bar = $('volBar');
    bar.setAttribute('aria-valuenow', v);
    bar.classList.toggle('muted', !!s.play.muted);
    $('btnVolIcon').innerHTML = SW.icon(volIcon(s.play.volume, s.play.muted), { size: 15 });
    $('btnVolIcon').classList.toggle('muted', !!s.play.muted);
    $('btnVolIcon').title = (s.play.muted ? '恢复音量（M）' : '静音（M）') + ' · ' + s.play.volume + '% · 滚轮 ±5';
  };
  function volIcon(v, muted) { if (muted || v === 0) return 'volume-x'; if (v < 34) return 'volume-1'; return 'volume-2'; }

  /* 进度（平滑填充 + 悬浮气泡 + 时间） */
  U.renderProgress = function () {
    const s = store.get();
    const t = SW.player.current();
    const dur = t ? t.dur : 1;
    const pos = Math.min(s.play.pos, dur);
    const pct = t ? (pos / dur) * 100 : 0;
    const fill = $('progressFill'); if (fill) fill.style.width = pct + '%';
    const knob = $('progressKnob'); if (knob) knob.style.left = pct + '%';
    const tip = $('progressTip'); if (tip) { tip.style.left = pct + '%'; tip.textContent = SW.fmtDur(pos); }
    $('timeNow').textContent = SW.fmtDur(pos);
    $('timeTotal').textContent = t ? SW.fmtDur(t.dur) : '0:00';
    const tr = $('progress');
    if (tr) { tr.setAttribute('aria-valuenow', Math.round(pct)); tr.setAttribute('aria-valuetext', SW.fmtDur(pos) + ' / ' + (t ? SW.fmtDur(t.dur) : '0:00')); }
    U.renderMiniProgress();
  };
  U.flashTick = function () {
    const el = document.querySelector('.times');
    if (!el) return;
    el.classList.add('flash');
    setTimeout(() => el.classList.remove('flash'), 200);   /* 松手 ≤200ms 完成 seek（R03 ②） */
  };

  /* 输出状态（音量行右端）：设备常驻，其余仅非默认态才提示（rev.6 降噪） */
  U.renderChips = function () { U.renderAudioStatus(); };
  U.renderAudioStatus = function () {
    const s = store.get();
    const t = SW.player.current();
    const dev = SW.DEVICES.find((d) => d.id === s.settings.device) || SW.DEVICES[0];
    const resampled = !!t && (t.sr > dev.maxSr || t.bits > dev.maxBits || (!s.settings.bitPerfect && (t.sr !== 48000 || t.bits > 24)));
    const outSr = t ? (resampled ? Math.min(t.sr, dev.maxSr) : t.sr) : dev.maxSr;
    const outBits = t ? (resampled ? Math.min(t.bits, dev.maxBits) : t.bits) : dev.maxBits;
    const chips = [];
    /* 设备名取「·」后段（型号）并允许省略号截断，避免挤压音量滑轨 */
    const dn = dev.name.split('（')[0].split('·').pop().trim();
    chips.push('<span class="chip">' + SW.icon(dev.exclusive ? 'speaker' : 'monitor', { size: 11 }) +
      '<i class="ct">' + esc(dn) + '</i></span>');
    if (resampled) chips.push('<span class="chip warn">' + SW.icon('alert', { size: 11 }) +
      '<i class="ct">重采样 ' + khz(outSr) + 'k/' + outBits + '</i></span>');
    if (s.settings.sleepMin && SW.sleep.remaining() > 0) chips.push('<span class="chip warn">' + SW.icon('timer', { size: 11 }) + '<i class="ct">定时 ' + SW.sleep.remainText() + '</i></span>');
    if (gaplessFlashNow()) chips.push('<span class="chip gap">' + SW.icon('corner-down-left', { size: 11 }) + '<i class="ct">无缝接续</i></span>');
    const cr = $('chipRow');
    if (cr) cr.innerHTML = chips.join('');   /* v6.3：播放区设备行已删（03 #15），无容器即跳过 */
  };
  U.markGapless = function () {
    gaplessFlash = Date.now();
    U.renderChips();
    setTimeout(() => U.renderChips(), 2600);
  };
  function gaplessFlashNow() { return gaplessFlash && Date.now() - gaplessFlash < 2600; }

  /* ============================ 下：播放列表面板 ============================ */
  const SORTS = { track: '曲目号', title: '标题', dur: '时长', bitrate: '码率' };

  U.renderList = function () {
    U.renderTabs();
    U.renderRows();
    U.renderFoot();
  };
  U.renderLib = function () { U.renderList(); U.renderLyricPane(); };
  U.renderTable = function () { U.renderRows(); };
  U.renderSide = function () { U.renderTabs(); };
  U.renderHead = function () { };

  U.renderTabs = function () { U.renderToolbar(); };
  /* 区域标题栏 / tab 行 / 磁吸钮 / 底部条 的图标与状态（v6 三区各自可隐藏标题栏） */
  U.renderToolbar = function () {
    const s = store.get();
    const view = s.ui.libView || 'queue';
    const lt = $('listTitle');
    if (lt) lt.textContent = view === 'fav' ? '我的收藏' : view === 'library' ? '音乐库' : '播放列表';
    const ll = $('listLogo');
    if (ll) ll.innerHTML = SW.icon(view === 'fav' ? 'heart' : view === 'library' ? 'library' : 'list-music', { size: 12 });
    /* tab：我的收藏 / 音乐库 / 播放队列（草稿标题行） */
    [['tabFav', 'fav'], ['tabLibrary', 'library'], ['tabQueue', 'queue']].forEach(([id, v]) => {
      const b = $(id);
      if (!b) return;
      b.classList.toggle('on', view === v);
      b.classList.toggle('fav', v === 'fav');
      b.setAttribute('aria-selected', String(view === v));
    });
    const lp = $('btnLyricPanel');
    if (lp) {
      const open = s.ui.lyricOpen !== false;
      lp.innerHTML = SW.icon('align-left', { size: 12 }) + (open ? '隐藏歌词' : '歌词秀');
      lp.classList.toggle('on', open);
      lp.title = (open ? '隐藏' : '显示') + '歌词区域（L）· 草稿底部「歌词秀」开关钮';
    }
    const lb = $('btnLyricBar');
    if (lb) {
      const open = s.ui.lyricOpen !== false;
      lb.innerHTML = SW.icon(open ? 'panel-right-close' : 'panel-right', { size: 12 });
      lb.classList.toggle('on', open);
      lb.setAttribute('aria-pressed', String(open));
      lb.title = '歌词区域 显示 / 隐藏（L）';
    }
    const pb = $('btnPanelToggle');
    if (pb) {
      const open = s.ui.panelOpen !== false;
      pb.innerHTML = SW.icon(open ? 'panel-bottom-close' : 'panel-bottom', { size: 12 });
      pb.classList.toggle('on', !open);
      pb.title = (open ? '隐藏' : '显示') + '列表区域（F2）';
    }
    const lc = $('btnLyricClose');
    if (lc) lc.innerHTML = SW.icon('x', { size: 13 });
    const pc = $('btnPanelClose');
    if (pc) pc.innerHTML = SW.icon('x', { size: 13 });
    const lg = $('lqLogo');
    if (lg) lg.innerHTML = SW.icon('align-left', { size: 12 });
    /* 歌词区域标题（草稿右上「歌词名称/作者」= 当前曲名 / 艺术家） */
    const t = SW.player.current();
    const lbt = $('lyricBarTitle');
    if (lbt) {
      lbt.textContent = t ? (t.title || t.file) + ' / ' + (t.artist || '未知艺术家') : '歌词名称/作者';
      lbt.title = lbt.textContent;
    }
    U.renderDockChrome();
  };
  /* 磁吸钮（三区标题栏）+ 首位统一标题栏的窗控钮态 */
  U.renderDockChrome = function () {
    if (!SW.dock) return;
    const map = [['btnDockNow', 'now'], ['btnDockList', 'list'], ['btnDockLyric', 'lyric']];
    map.forEach(([id, region]) => {
      const b = $(id);
      if (!b) return;
      const merged = SW.dock.isMerged(region);
      b.innerHTML = SW.icon(region === 'lyric' ? 'circle-dot' : 'magnet', { size: 12 });
      b.classList.toggle('on', merged);
      b.dataset.region = region;
      b.title = region === 'now'
        ? '磁吸：' + (SW.dock.layout().length === 1 ? '全部区域已并成一个面板 → 点击拆为独立窗口' : '点击把三区并成一个面板')
        : merged ? '已磁吸进组合面板 → 点击拆为独立窗口' : '磁吸到播放区域（合并后本标题栏隐藏）· 或拖动本窗靠近组合边缘吸附';
    });
    const dots = $('lqFollow');
    if (dots) dots.dataset.docked = String(SW.dock.isMerged('lyric'));
  };

  function rowsOf() {
    const s = store.get();
    const q = (s.ui.search || '').trim().toLowerCase();
    const norm = (v) => String(v == null ? '' : v).toLowerCase().replace(/（/g, '(').replace(/）/g, ')').replace(/：/g, ':');
    const match = (t) => !q || [t.title, t.artist, t.album, t.file].some((x) => norm(x) && norm(x).includes(q));
    let rows;
    if (s.ui.libView === 'queue') rows = s.queue.map((id, i) => Object.assign({}, SW.track(id), { i: i })).filter((t) => t && t.id && match(t));
    else if (s.ui.libView === 'fav') rows = (s.favs || []).map((id, i) => Object.assign({}, SW.track(id), { i: i })).filter((t) => t && !t.hidden && match(t));
    else rows = SW.LIB.filter((t) => !t.hidden && !s.settings.noFolder && match(t)).map((t, i) => Object.assign({}, t, { i: i }));
    if (U.sort.key) {
      const k = U.sort.key, dir = U.sort.dir;
      rows = rows.slice().sort((a, b) => {
        const kk = k === 'bitrate' ? 'kbps' : k === 'track' ? 'track' : k;
        const va = a[kk] || 0, vb = b[kk] || 0;
        if (typeof va === 'number' || typeof vb === 'number') return (Number(va) - Number(vb)) * dir;
        return String(va).localeCompare(String(vb), 'zh-CN') * dir;
      });
    }
    return rows;
  }

  U.renderRows = function () {
    const s = store.get();
    const rows = rowsOf();
    U._rows = rows;
    const body = $('listBody');
    if (isEmpty()) {
      const folderGone = !!s.settings.noFolder;
      const favEmpty = s.ui.libView === 'fav';
      $('emptyTitle').textContent = favEmpty ? '还没有收藏的曲目' : folderGone ? '音乐库还没有内容' : '队列是空的';
      $('emptySub').textContent = favEmpty ? '点播放区域右上 ♥ 收藏当前曲目（演示数据，03 表二 #11）'
        : folderGone ? '在 设置·音乐库 添加文件夹，或把文件拖进来' : '切到音乐库双击曲目，或把文件拖进来（R05 ①）';
      $('emptyIcon').innerHTML = SW.icon(favEmpty ? 'heart' : folderGone ? 'folder-plus' : 'music-off', { size: 28 });
      $('btnGoLibrary').innerHTML = favEmpty ? SW.icon('music', { size: 12 }) + '切到音乐库'
        : folderGone ? SW.icon('folder-plus', { size: 12 }) + '添加文件夹' : SW.icon('folder', { size: 12 }) + '切到音乐库';
      $('emptyState').classList.add('on');
      U.renderSum();
      return;
    }
    $('emptyState').classList.remove('on');
    if (!rows.length) {
      body.innerHTML = '<div class="list-empty">' + SW.icon(s.ui.libView === 'fav' ? 'heart' : 'search', { size: 24 }) +
        (s.ui.libView === 'fav' && !s.ui.search
          ? '<div>还没有收藏的曲目</div><div>点播放区域右上 ♥ 即可加入（演示数据）</div>'
          : '<div>没有命中「<b>' + esc(s.ui.search) + '</b>」的条目</div><div>其余隐藏 · Esc 清空</div>') + '</div>';
      U.renderSum();
      U.renderQuickCount(0, U.totalOfView());
      return;
    }
    const q = (s.ui.search || '').trim().toLowerCase();
    const BATCH = 50;                                   /* 性能：50 行/批（§3.2） */
    const shown = Math.min(BATCH, rows.length);
    U._shown = shown;
    body.innerHTML = rows.slice(0, shown).map((r, i) => rowHtml(r, i, s.ui.libView, q)).join('') +
      (rows.length > BATCH ? '<div class="list-empty">虚拟滚动示意：已渲染 ' + shown + ' / ' + rows.length + ' 行（50 行/批）</div>' : '');
    bindRows(body, s.ui.libView);
    U.renderSum();
    U.renderQuickCount(rows.length, U.totalOfView());
    U.locateCurrent(false);
  };
  /* 当前 tab 的条目总数（命中计数分母） */
  U.totalOfView = function () {
    const s = store.get();
    if (s.ui.libView === 'queue') return s.queue.length;
    if (s.ui.libView === 'fav') return (s.favs || []).length;
    return SW.LIB.filter((t) => !t.hidden && !s.settings.noFolder).length;
  };
  /* 收藏（演示数据，03 表二 #11） */
  U.isFav = function (id) { return (store.get().favs || []).indexOf(id) >= 0; };
  U.toggleFav = function (id) {
    const cur = (store.get().favs || []).slice();
    const i = cur.indexOf(id);
    if (i >= 0) cur.splice(i, 1); else cur.push(id);
    store.set({ favs: cur });
    store.persist();
    U.renderStatus();
    U.renderList();
    const t = SW.track(id);
    SW.toast(i >= 0 ? '已取消收藏「' + (t ? t.title : id) + '」（我的收藏 tab 同步）' : '已收藏「' + (t ? t.title : id) + '」→ 我的收藏 tab', 'info', 2400);
    return i < 0;
  };

  /* 草稿双行条目：主行「艺术家 – 标题」／副行「专辑 · 采样率, 码率, 体积」（R08 副行口径）＋ 格式徽标着色 ＋ 时长 */
  function isLossless(t) { return !!t && (['FLAC', 'ALAC', 'WAV', 'AIFF'].indexOf(t.fmt) >= 0 || t.sr >= 48000 || t.bits >= 24); }
  function rowHtml(t, i, view, q) {
    const s = store.get();
    const cur = s.play.trackId === t.id;
    const num = view === 'queue' ? String(t.i + 1).padStart(2, '0') : String(t.track || i + 1).padStart(2, '0');
    const fmtCol = SW.field.formatColor(t.fmt, t.art);
    const title = hl((t.artist ? t.artist + ' - ' : '') + (t.title || t.file), q);
    const meta = khz(t.sr) + ' kHz, ' + (t.kbps || 0) + ' kbps, ' + (Number(t.size) || 0).toFixed(2) + ' MB';
    const sub = hl((t.album ? t.album + ' · ' : '') + meta, q) + (t.stale ? ' · <span style="color:var(--state-danger)">已失效</span>' : '');
    return '<div class="row' + (i % 2 ? ' alt' : '') + (cur ? ' current' : '') + (s.ui.selId === t.id ? ' sel' : '') + (t.stale ? ' stale' : '') + '"' +
      ' data-id="' + t.id + '" data-i="' + t.i + '" data-view="' + view + '">' +
      (cur ? '<span class="eq" title="正在播放"><i></i><i></i><i></i><i></i></span>' : '<span class="n">' + num + '</span>') +
      '<span class="nm"><b>' + title + '</b><span>' + sub + '</span></span>' +
      '<span class="fm"' + (fmtCol ? ' style="color:' + fmtCol + ';border-color:' + fmtCol + '55"' : '') + '>' + esc(t.fmt) + '</span>' +
      '<span class="dur">' + SW.fmtDur(t.dur) + '</span>' +
      '</div>';
  }
  /* 命中字符 accent 加粗（快速搜索） */
  function hl(str, q) {
    const e = esc(str);
    if (!q) return e;
    const low = String(str).toLowerCase();
    let out = '', from = 0, k = low.indexOf(q);
    while (k >= 0) {
      out += esc(String(str).slice(from, k)) + '<span class="hit">' + esc(String(str).slice(k, k + q.length)) + '</span>';
      from = k + q.length;
      k = low.indexOf(q, from);
    }
    return out + esc(String(str).slice(from));
  }

  function bindRows(body, view) {
    body.querySelectorAll('.row').forEach((el) => bindRow(el, view));
  }
  function bindRow(el, view) {
    const id = el.dataset.id, i = +el.dataset.i;
    const t = SW.track(id);
    el.addEventListener('click', (e) => {
      if (e.target.closest('.mini-act')) return;
      el.parentElement.querySelectorAll('.row.sel').forEach((x) => x.classList.remove('sel'));
      el.classList.add('sel');                       /* 单击＝选中，不自动播（§4） */
      store.set({ ui: { selId: id } });
    });
    el.addEventListener('dblclick', () => {
      if (view !== 'queue') {
        if (t && t.stale) { SW.toast('该文件已失效，无法播放（R01 ③）', 'danger'); return; }
        SW.player.playFromLibrary(id);
        U.renderAll();
        SW.toast('已设为队列并从本曲播放（R05 ②）', 'info');
      } else SW.player.playTrack(id);
    });
    el.addEventListener('contextmenu', (e) => {
      e.preventDefault();
      SW.menu.context(view, id, i, rectAt(e.clientX, e.clientY));
    });
    if (view === 'queue') makeDraggable(el, i);
    let lp = 0;                                      /* 长按＝右键 */
    el.addEventListener('pointerdown', (e) => {
      if (e.button !== 0 || e.target.closest('.mini-act')) return;
      const x = e.clientX, y = e.clientY;
      lp = setTimeout(() => SW.menu.context(view, id, i, rectAt(x, y)), 500);
    });
    ['pointerup', 'pointercancel'].forEach((ev) => el.addEventListener(ev, () => clearTimeout(lp)));
    el.addEventListener('pointermove', (e) => { if (Math.abs(e.movementX) + Math.abs(e.movementY) > 6) clearTimeout(lp); });
  }
  function rectAt(x, y) { return { getBoundingClientRect: () => ({ left: x, top: y, right: x, bottom: y, width: 0, height: 0 }) }; }

  /* 拖行排序（插入线跟随指针所在行，R05 ②） */
  function makeDraggable(el, idx) {
    let startX = 0, startY = 0, dragging = false, line = null, targetIdx = idx;
    const body = $('listBody');
    el.addEventListener('pointerdown', (e) => {
      if (e.target.closest('.mini-act') || e.button !== 0) return;
      startX = e.clientX; startY = e.clientY;
      const move = (ev) => {
        if (!dragging && Math.hypot(ev.clientX - startX, ev.clientY - startY) < 4) return;
        if (!dragging) { dragging = true; el.classList.add('dragging'); body.classList.add('reordering'); }
        const rows = Array.from(body.querySelectorAll('.row'));
        const anchorIdx = rows.indexOf(el);
        /* 指针落在哪一行的上半/下半 → 视觉插入位（0..rows.length） */
        let insertVis = rows.length;
        for (let k = 0; k < rows.length; k++) {
          const rr = rows[k].getBoundingClientRect();
          if (ev.clientY < rr.top + rr.height / 2) { insertVis = k; break; }
        }
        targetIdx = insertVis;
        if (!line) { line = document.createElement('div'); line.className = 'drop-line'; body.appendChild(line); }
        const br = body.getBoundingClientRect();
        let top;
        if (insertVis >= rows.length) {
          const rr = rows[rows.length - 1].getBoundingClientRect();
          top = rr.bottom - br.top + body.scrollTop;
        } else {
          const rr = rows[insertVis].getBoundingClientRect();
          top = rr.top - br.top + body.scrollTop - (insertVis > anchorIdx ? 0 : 0);
        }
        line.style.top = Math.max(0, top - 1) + 'px';
      };
      const up = () => {
        document.removeEventListener('pointermove', move);
        document.removeEventListener('pointerup', up);
        if (!dragging) return;
        el.classList.remove('dragging');
        body.classList.remove('reordering');
        if (line) { line.remove(); line = null; }
        const cur = store.get().queue.indexOf(el.dataset.id);
        /* 视觉插入位 → 队列索引（搜索过滤时两者不等，按插入点参照行的队列位置换算） */
        const rows = Array.from(body.querySelectorAll('.row'));
        const q = store.get().queue;
        let to;
        if (targetIdx >= rows.length) to = q.length;
        else {
          const refId = rows[targetIdx].dataset.id;
          to = q.indexOf(refId);
          if (to < 0) to = cur;
        }
        if (to !== cur) { SW.player.move(cur, to); SW.toast('已按新顺序播放（R05 ②）', 'info'); }
        dragging = false;
      };
      document.addEventListener('pointermove', move);
      document.addEventListener('pointerup', up);
    });
  }

  U.locateCurrent = function (animate) {
    const body = $('listBody');
    if (!body) return;
    const cur = body.querySelector('.row.current');
    if (!cur) return;
    const top = cur.offsetTop, h = body.clientHeight;
    body.style.scrollBehavior = animate === false ? 'auto' : 'smooth';
    body.scrollTop = Math.max(0, top - h / 2 + 14);      /* 切歌后 240ms 内定位（R05） */
  };

  U.setSort = function (key) {
    if (U.sort.key === key) U.sort.dir = -U.sort.dir;
    else { U.sort.key = key; U.sort.dir = 1; }
    document.querySelectorAll('#listHead .th').forEach((b) => {
      const on = b.dataset.sort === U.sort.key;
      b.classList.toggle('on', on);
      b.classList.toggle('desc', on && U.sort.dir < 0);
    });
    U.renderRows();
    SW.toast('按' + SORTS[key] + (U.sort.dir > 0 ? '升序' : '降序') + '排列（R01 ②）', 'info', 2600);
  };

  /* 汇总行（草稿：`7首 · 01:25:11 · 584.14MB`，时长 h:mm:ss） */
  U.renderSum = function () {
    const s = store.get();
    const rows = U._rows.length ? U._rows : rowsOf();
    const sum = rows.reduce((a, t) => a + t.dur, 0);
    const size = rows.reduce((a, t) => a + (Number(t.size) || 0), 0);
    const h = Math.floor(sum / 3600), m = Math.floor((sum % 3600) / 60), sec = Math.floor(sum % 60);
    $('lmSum').textContent = rows.length + '首 · ' + String(h).padStart(2, '0') + ':' + String(m).padStart(2, '0') + ':' + String(sec).padStart(2, '0');
    $('lmSize').textContent = (size >= 1024 ? (size / 1024).toFixed(2) + 'GB' : size.toFixed(2) + 'MB');
    const sc = $('lmScan');
    sc.hidden = !s.ui.scanning;
    sc.innerHTML = s.ui.scanning ? SW.icon('refresh-cw', { size: 10 }) + '正在索引… ' + Math.round(s.ui.scanPct) + '%' : '';
  };
  U.renderMeta = function () { U.renderSum(); U.renderTabs(); };

  /* 快速搜索命中计数 */
  U.renderQuickCount = function (hits, total) {
    const el = $('quickCount');
    const q = (store.get().ui.search || '').trim();
    el.innerHTML = q ? '命中 <b>' + hits + '</b> / ' + total : '';
  };
  U.renderFoot = function () {
    const s = store.get();
    const inp = $('quickInput');
    if (inp && inp.value !== s.ui.search) inp.value = s.ui.search;
    $('quickClear').hidden = !s.ui.search;
  };

  U.filterBy = function (field, val) {
    const ids = SW.LIB.filter((t) => !t.stale && String(t[field]) === val).map((t) => t.id);
    store.set({ queue: ids }, { reason: 'filter' });
    store.set({ ui: { libView: 'queue', search: '' } });
    U.renderAll();
    SW.toast('已按' + (field === 'artist' ? '艺术家' : '专辑') + '「' + val + '」筛入队列（' + ids.length + ' 首）', 'info');
  };
  U.hideFromLibrary = function (id) {
    const t = SW.track(id);
    if (!t) return;
    t.hidden = true;
    store.update('queue', (q) => q.filter((x) => x !== id));
    U.renderAll();
    SW.toast('已从库隐藏「' + (t.title || t.file) + '」（重新扫描可恢复）', 'info');
  };
  U.removeFile = function (id) {
    const i = SW.LIB.findIndex((t) => t.id === id);
    if (i < 0) return;
    const t = SW.LIB[i];
    SW.LIB.splice(i, 1);
    store.update('queue', (q) => q.filter((x) => x !== id));
    if (store.get().play.trackId === id) {
      const q = store.get().queue;
      if (q.length) SW.player.playTrack(q[0]); else SW.player.stop();
    }
    U.renderAll();
    SW.toast('已删除并移除文件：' + (t.title || t.file) + '（原型不触碰磁盘）', 'danger');
  };
  U.confirmClear = async function () {
    if (!store.get().queue.length) { SW.toast('队列已经是空的', 'info'); return; }
    const ok = await SW.confirm({ title: '清空整个播放队列？', body: '清空后停止播放并显示空态（R05 ③）。音乐库不受影响。', ok: '清空队列', danger: true });
    if (!ok) return;
    SW.player.clear();
    SW.toast('队列已清空，播放已停止', 'info');
  };
  U.eject = function () { U.confirmClear(); };

  /* 歌词区域（草稿右侧）：深蓝底逐行 + 当前行高亮底条；显隐＝区域节点 hidden（磁吸态同样适用）
     内容：当前行居中高亮 + 上下渐隐（.lc-fade）+ 点行 seek + 手滚「恢复跟随」（js/lyric.js 复用）。 */
  U.renderLyricCol = function () { U.renderLyricPane(); };
  U.renderLyricPane = function () {
    const s = store.get();
    const reg = $('regLyric');
    if (!reg) return;
    const open = s.ui.lyricOpen !== false;
    reg.hidden = !open;
    const t = SW.player.current();
    const data = SW.lyric.for(t);
    const hasLrc = !!(data && !data.error);
    const meta = $('lqMeta');
    if (meta) {
      meta.innerHTML = t
        ? '<span class="lm-t">' + esc(t.title || t.file) + '</span>' +
          '<span class="lm-s">' + esc(t.artist || '未知艺术家') + (t.album ? ' · ' + esc(t.album) : '') + (t.year ? ' ' + t.year : '') + '</span>' +
          '<span class="lm-f">' + esc(t.file.replace(/\.[a-z0-9]+$/i, '')) + (hasLrc ? '.lrc' : (data && data.error ? '.lrc（无法解析）' : '.lrc（无）')) + '</span>'
        : '<span class="lm-t">未在播放</span><span class="lm-s">歌词秀 · 本地同名 .lrc（R10）</span><span class="lm-f">—</span>';
    }
    if (open) SW.lyric.render();
    U.renderLyricFoot();
  };
  /* 歌词面板底栏 + 头部跟随态（lyric.js 在行变化时回调此函数） */
  U.renderLyricFoot = function () {
    if (store.get().ui.lyricOpen === false) return;
    const foot = $('lqFoot');
    const fo = $('lqFollow');
    const ln = SW.lyric.lineCount();
    const manual = SW.lyric.isManual();
    if (fo) {
      fo.className = 'lq-follow' + (manual ? ' manual' : '');
      fo.innerHTML = SW.icon(manual ? 'hand' : 'corner-down-left', { size: 11 }) + (manual ? '手动滚动' : '跟随中');
      fo.title = manual ? '已暂停跟随 · 点「恢复跟随」或 3 秒后自动恢复' : '当前行居中跟随（R10 ②）';
    }
    if (foot) {
      foot.innerHTML = SW.icon('text-cursor', { size: 10 }) +
        '<span>' + (ln ? '第 <b>' + (SW.lyric.curIndex() + 1) + '</b> / ' + ln + ' 行' : '无歌词') + '</span>' +
        '<span class="lf-spacer"></span><span>点行 seek · 滚轮暂停跟随</span>';
    }
  };
  U.lyricOpen = () => store.get().ui.lyricOpen !== false;
  /** 显示 / 隐藏歌词区域（磁吸态同样生效；无歌词也允许打开 → 面板内显示提示卡，R10 ③ 不报错） */
  U.toggleLyricPanel = function (force) {
    const open = typeof force === 'boolean' ? force : !(store.get().ui.lyricOpen !== false);
    store.set({ ui: { lyricOpen: open } });
    U.renderLyricPane();
    U.renderChrome();
    const merged = SW.dock && SW.dock.isMerged('lyric');
    SW.toast(open
      ? '歌词区域已显示' + (merged ? '（磁吸在组合面板内 · 缝上「分离」可拆为独立窗口）' : '（独立小窗 · 拖近组合边缘可磁吸）')
      : '歌词区域已隐藏（L 同效）', 'info', 2600);
    return open;
  };
  /* 兼容旧调用点（keys h10 / 菜单 / 演示钮）：语义改为歌词面板显隐 */
  U.swapListLyric = function () { U.toggleLyricPanel(); };
  U.toggleView = function () { U.toggleLyricPanel(); };
  U.setView = function (v) { U.toggleLyricPanel(v === 'lyric'); };
  U.applyView = function () { U.renderLyricPane(); U.renderToolbar(); };
  U.togglePanel = function () {
    const open = store.get().ui.panelOpen !== false;
    store.set({ ui: { panelOpen: !open } });
    U.renderChrome();      /* dock.apply 同步区域 hidden + 外框贴合 */
    U.renderTransport();
    SW.toast(open ? '列表区域已隐藏 → 仅播放区域（F2）' : '列表区域已恢复（F2）', 'info', 2400);
  };
  U.toggleSpectrum = function () {
    const order = ['on', 'play', 'off'];
    const cur = store.get().settings.spectrum || 'on';
    const nx = order[(order.indexOf(cur) + 1) % 3];
    store.set({ settings: { spectrum: nx } });
    if (nx === 'off') SW.spec.stop(); else { SW.spec.start(); if (!store.get().ui.windowVisible) SW.spec.stop(); }
    U.renderChrome();
    U.renderSettings();
    SW.toast('频谱：' + ({ on: '常开', play: '仅播放时', off: '关闭（省 CPU）' })[nx] + '（F1）', 'info', 2400);
  };
  U.toggleLyric = function () { U.togglePanel(); };
  U.toggleSide = function () { U.toggleSpectrum(); };

  /* 视图路由：v4 中「设置」是独立小窗（03 表二 #4），goto 兼容旧调用点 */
  U.goto = function (page) {
    if (page === 'settings') { U.openSettings(); return; }
    store.set({ ui: { page: 'player' } });
    U.renderList();
    U.renderLyricPane();
    U.renderChrome();
  };

  /* ============================ 设置 · 独立小窗（五组 R13） ============================ */
  const GROUPS = [
    { id: 'appearance', name: '外观', icon: 'palette' },
    { id: 'audio', name: '音频', icon: 'speaker' },
    { id: 'library', name: '音乐库', icon: 'folder' },
    { id: 'playback', name: '播放', icon: 'play' },
    { id: 'hotkeys', name: '快捷键', icon: 'keyboard' }
  ];   /* v4 线框 ② 固定五组；rev.1「危险区」折入：重置＝小窗页脚「恢复默认」，重建库→音乐库组 */

  U.openSettings = function (group) {
    store.set({ ui: { page: 'settings', setGroup: group || store.get().ui.setGroup || 'appearance' } });
    const w = $('settingsWin');
    if (!w) return;
    w.hidden = false;
    $('setLogo').innerHTML = SW.icon('settings', { size: 12 });
    $('btnSetClose').innerHTML = SW.icon('x', { size: 9, strokeWidth: 2.6 });
    $('btnSetMin').innerHTML = SW.icon('minus', { size: 9, strokeWidth: 2.6 });
    $('btnSetNop').innerHTML = SW.icon('maximize', { size: 8, strokeWidth: 2.6 });
    $('btnSetClose2').innerHTML = SW.icon('x', { size: 12 });
    const traffic = $('setTraffic'), actions = $('setActions');
    const os = store.get().ui.os;
    traffic.style.display = os === 'macos' ? 'flex' : 'none';
    actions.style.display = os === 'macos' ? 'none' : 'flex';
    U.placeSettings();
    U.renderSettings();
    U.renderChrome();
  };
  U.closeSettings = function () {
    const w = $('settingsWin');
    if (w) w.hidden = true;
    store.set({ ui: { page: 'player' } });
    U.renderChrome();
  };
  U.placeSettings = function () {
    const w = $('settingsWin'), box = $('win');
    if (!w || !box || w.hidden) return;
    const sr = $('stage').getBoundingClientRect();
    const br = box.getBoundingClientRect();
    const SW_W = 560, GAP = 18;
    let boxLeft = br.left - sr.left;
    let left = boxLeft + br.width + GAP;
    /* 舞台放不下「组合面板 + 设置小窗」时，未手动拖动过则整体左移组合，避免遮挡 */
    if (left + SW_W > sr.width - 8) {
      const need = br.width + GAP + SW_W + 16;
      if (!box.style.left && need <= sr.width) {
        boxLeft = Math.max(8, Math.round((sr.width - need) / 2));
        box.style.left = boxLeft + 'px';
        box.style.transform = 'none';
        left = boxLeft + br.width + GAP;
      } else {
        left = Math.max(8, sr.width - SW_W - 8);
      }
    }
    w.style.left = Math.round(left) + 'px';
    w.style.top = Math.round(br.top - sr.top) + 'px';
  };
  U.settingsOpen = () => { const w = $('settingsWin'); return !!w && !w.hidden; };

  U.renderSettings = function () {
    const nav = $('setNav');
    if (!nav) return;
    const s = store.get();
    nav.innerHTML = GROUPS.map((g) => '<button type="button" data-g="' + g.id + '" aria-current="' + (s.ui.setGroup === g.id) + '">' +
      SW.icon(g.icon, { size: 14 }) + '<span>' + g.name + '</span></button>').join('');
    nav.querySelectorAll('button[data-g]').forEach((b) => { b.onclick = () => { store.set({ ui: { setGroup: b.dataset.g } }); U.renderSettings(); }; });
    const body = $('setBody');
    body.innerHTML = GROUPS.map((g) => '<div class="set-group' + (s.ui.setGroup === g.id ? ' on' : '') + '" data-g="' + g.id + '">' + groupHtml(g.id) + '</div>').join('');
    bindSettings(body);
    const hint = $('setHint');
    if (hint) hint.textContent = U.settingsDirty ? '有未保存的改动 — 点「保存并关闭」写入 SQLite（R13 ①）' : '改动即时生效并持久化（R13 ① / R14）';
  };

  function row(name, desc, ctl, extra) {
    return '<div class="srow' + (extra && extra.cls ? ' ' + extra.cls : '') + '"' + (extra && extra.id ? ' id="' + extra.id + '"' : '') + '>' +
      '<div class="sr-text"><div class="sr-name">' + name + '</div>' +
      (desc ? '<div class="sr-desc">' + desc + '</div>' : '') + '</div>' +
      '<div class="sr-ctl">' + ctl + '</div></div>';
  }
  function sw(name, on) { return '<button type="button" class="switch" role="switch" data-sw="' + name + '" aria-checked="' + !!on + '" aria-label="' + name + '"></button>'; }
  function sel(name, opts, val) {
    return '<select class="select" data-sel="' + name + '">' + opts.map((o) =>
      '<option value="' + o[0] + '"' + (String(o[0]) === String(val) ? ' selected' : '') + '>' + o[1] + '</option>').join('') + '</select>';
  }
  function microSeg(name, opts, val) {
    return '<div class="mini-seg" data-mseg="' + name + '">' + opts.map((o) =>
      '<button type="button" data-v="' + o[0] + '" aria-pressed="' + (String(o[0]) === String(val)) + '">' + o[1] + '</button>').join('') + '</div>';
  }
  function head(t) { return '<div class="set-h">' + t + '</div>'; }

  function groupHtml(g) {
    const s = store.get();
    const st = s.settings;
    if (g === 'appearance') {
      return head('外观') +
        row('主题', '浅色 / 深色 / 跟随系统（R13 ①）', microSeg('theme', [['system', '跟随系统'], ['light', '浅色'], ['dark', '深色']], st.theme)) +
        row('封面取色强调', '当前行 / 进度 / 歌词高亮 / 时钟 / 频谱色阶用取色 accent，不铺底', sw('colorPick', st.colorPick)) +
        row('频谱可视化', '常开 / 仅播放时 / 关闭（F1 同效；关闭可省 CPU/内存）', microSeg('spectrum', [['on', '开'], ['play', '仅播放'], ['off', '关']], st.spectrum)) +
        row('交替行纹', '列表偶数行加底纹（§3.2）', sw('zebra', st.zebra)) +
        row('动效', '关闭后：频谱停帧、LED 直切、无 marquee', sw('motion', st.motion));
    }
    if (g === 'audio') {
      const dev = SW.DEVICES.find((d) => d.id === st.device) || SW.DEVICES[0];
      const t = SW.player.current();
      const resampled = t ? (t.sr > dev.maxSr || t.bits > dev.maxBits || (!st.bitPerfect && (t.sr !== 48000 || t.bits > 24))) : false;
      const outSr = resampled ? Math.min(t ? t.sr : dev.maxSr, dev.maxSr) : (t ? t.sr : dev.maxSr);
      const outBits = resampled ? Math.min(t ? t.bits : dev.maxBits, dev.maxBits) : (t ? t.bits : dev.maxBits);
      return head('音频') +
        row('输出设备', '改动需重开输出（R07 ①）', sel('device', SW.DEVICES.map((d) => [d.id, d.name.split('（')[0]]), st.device)) +
        row('实际协商', '被重采样时状态徽标转 warn（R06 ①）',
          '<span class="badge ' + (resampled ? 'b-warn' : 'b-on') + '">' + SW.icon(resampled ? 'alert' : 'shield-check', { size: 10 }) + khz(outSr) + 'kHz/' + outBits + 'bit</span>') +
        row('缓冲大小', '帧数越小延迟越低（R07 ②）', sel('buffer', [[128, '128 帧'], [256, '256 帧'], [512, '512 帧'], [1024, '1024 帧']], st.buffer)) +
        row('Gapless', '曲间无静音缝隙（R06 ②）', sw('gapless', st.gapless)) +
        row('位完美', '开＝原始采样率直通；关＝系统混音共享', sw('bitPerfect', st.bitPerfect));
    }
    if (g === 'library') {
      const per = SW.LIB.filter((x) => !x.hidden);
      return head('音乐库') +
        '<div class="folder-list">' +
        (st.noFolder
          ? '<div class="folder-row" style="color:var(--text-tertiary)">' + SW.icon('ban', { size: 12 }) + '<span>尚未添加文件夹 · 曲目已清除（R01 ③）</span></div>'
          : '<div class="folder-row">' + SW.icon('folder', { size: 12 }) + '<span>' + esc(SW.MUSIC_FOLDER) + '</span><span class="fr-spacer"></span>' +
            '<span class="fr-count">' + per.length + ' 首</span>' +
            '<button type="button" class="mini-act danger" data-fol="remove" title="移除文件夹">' + SW.icon('folder-x', { size: 12 }) + '</button></div>') +
        '</div>' +
        row('添加文件夹', '扫描 R08 支持格式并读取 R09 元数据（R01 ①）', '<button type="button" class="sbtn" data-act="add-folder">' + SW.icon('folder-plus', { size: 11 }) + '添加</button>') +
        row('重新扫描', '增量：文件消失标记失效，不产生重复（R01 ③④⑤）', '<button type="button" class="sbtn" data-act="rescan">' + SW.icon('refresh-cw', { size: 11 }) + '重扫</button>') +
        row('扫描结果', s.ui.scanResult ? esc(s.ui.scanResult.text) : '尚未在本轮扫描', '<span class="badge">' + SW.icon('info', { size: 10 }) + '边扫边显示</span>') +
        row('重建数据库', '模拟数据库损坏后自动重建（R14 ②）：队列/位置/色板缓存清空', '<button type="button" class="sbtn sbtn-danger" data-act="rebuild-db">' + SW.icon('alert', { size: 11 }) + '重建</button>');
    }
    if (g === 'playback') {
      return head('播放') +
        row('默认播放模式', '重启后保持上次模式（R04 ③）', sel('defaultMode', SW.MODES.map((m) => [m.id, m.label]), st.defaultMode)) +
        row('启动自动续播', '从上次曲目与位置继续（R19 / R14 ①）', sw('resumeOnStart', st.resumeOnStart)) +
        row('关闭窗口时', '三种行为均可生效（R11 ③）', sel('closeBehavior', [['hide', '隐藏继续播'], ['tray', '最小化托盘'], ['quit', '退出应用']], st.closeBehavior)) +
        row('睡眠定时', '到点暂停或退出（R20）；托盘子菜单同效',
          (st.sleepMin && SW.sleep.remaining() > 0
            ? '<span class="badge b-warn">' + SW.icon('timer', { size: 10 }) + '剩 ' + SW.sleep.remainText() + '</span>'
            : sel('sleepMin', [[0, '关']].concat(SW.SLEEP_MIN.map((m) => [m, m + ' 分钟'])), st.sleepMin))) +
        row('自定义分钟', '应用内数字输入（15–600，步进 5）（R20 · 03 表二 #9）',
          '<input type="number" class="numinput" min="15" max="600" step="5" id="sleepCustom" value="' + (st.sleepMin || 30) + '" aria-label="自定义分钟">' +
          '<button type="button" class="sbtn" data-act="sleep-custom">启用</button>') +
        row('到点动作', null, microSeg('sleepAction', [['pause', '暂停'], ['quit', '退出']], st.sleepAction)) +
        row('Linux 托盘退化', 'StatusNotifier 不可用 → 主窗顶 56px mini 条（03 表二 #7）', sw('linuxStatusNotifier', st.linuxStatusNotifier));
    }
    if (g === 'hotkeys') {
      const rows = SW.HOTKEYS.map((h) => {
        const cur = st.hotkeys[h.id] || h.key;
        const conflict = SW.keys.conflict && SW.keys.conflict.id === h.id;
        const recording = SW.keys.isRecording && SW.keys.recordTarget === h.id;
        return '<tr' + (conflict ? ' class="conflict"' : '') + '>' +
          '<td>' + esc(h.action) + '</td>' +
          '<td>' + (recording
            ? '<span class="kbd rec" id="kbdRecording">按下组合键，Esc 取消</span>'
            : '<span class="kbd" tabindex="0" role="button" title="点击录制自定义" data-rec="' + h.id + '">' + esc(cur) + '</span>') +
          (cur !== h.key ? '<button type="button" class="mini-act" data-hk-def="' + h.id + '" title="恢复默认">' + SW.icon('rotate-ccw', { size: 11 }) + '</button>' : '') +
          '</td>' +
          '<td><span class="kbd">' + esc(h.mac) + '</span></td>' +
          '<td>' + (conflict ? '<span style="color:var(--state-warn)">冲突，保留原设置</span>' : (h.sys ? '<span class="badge b-warn">系统占用</span>' : '<span class="badge">默认</span>')) + '</td>' +
          '</tr>';
      }).join('');
      return head('快捷键') +
        '<table class="hot-table"><thead><tr><th>动作</th><th>主键</th><th>macOS</th><th>状态</th></tr></thead><tbody>' + rows + '</tbody></table>' +
        row('恢复默认', '自定义后即时生效并持久化（R16 ②）；冲突提示并保留原值（R16 ③）',
          '<button type="button" class="sbtn" data-act="hk-reset">' + SW.icon('rotate-ccw', { size: 11 }) + '全部默认</button>') +
        row('媒体键 / 系统播控', '播放暂停·上一曲·下一曲；每平台一条接管路径（R15 ③）',
          '<button type="button" class="mini-act" data-media="prev">' + SW.icon('skip-back', { size: 12 }) + '</button>' +
          '<button type="button" class="mini-act" data-media="play">' + SW.icon('play', { size: 12 }) + '</button>' +
          '<button type="button" class="mini-act" data-media="next">' + SW.icon('skip-forward', { size: 12 }) + '</button>');
    }
    return '';
  }

  U.settingsDirty = false;
  function markDirty() {
    U.settingsDirty = true;
    const hint = $('setHint');
    if (hint) { hint.textContent = '改动已生效（原型 = localStorage；第三步写 SQLite）— 「保存并关闭」确认退出'; }
  }

  function bindSettings(body) {
    body.querySelectorAll('[data-sw]').forEach((b) => {
      b.onclick = () => {
        const k = b.dataset.sw;
        const cur = store.get().settings[k];
        store.set({ settings: { [k]: !cur } });
        if (k === 'colorPick') { SW.field.reset(); SW.player.recolor({ instant: true }); SW.toast(store.get().settings.colorPick ? '已启用封面取色（accent 强调位 + 频谱色阶）' : '关闭后使用固定青绿 accent', 'info'); }
        if (k === 'motion') { document.documentElement.dataset.motion = store.get().settings.motion ? 'on' : 'off'; }
        if (k === 'linuxStatusNotifier') U.renderMinibar();
        markDirty();
        U.renderAll();
      };
    });
    body.querySelectorAll('[data-mseg]').forEach((box) => {
      box.querySelectorAll('button').forEach((b) => {
        b.onclick = () => {
          const k = box.dataset.mseg;
          const v = b.dataset.v;
          if (k === 'sleepAction') SW.sleep.setAction(v);
          else if (k === 'theme') { store.set({ settings: { theme: v } }); SW.system.applyTheme(); syncConsoleTheme(); }
          else if (k === 'spectrum') { store.set({ settings: { spectrum: v } }); v === 'off' ? SW.spec.stop() : SW.spec.start(); }
          else if (k === 'ledMode') { store.set({ settings: { ledMode: v } }); SW.led.setMode(v); }
          else store.set({ settings: { [k]: v } });
          markDirty();
          U.renderAll();
        };
      });
    });
    body.querySelectorAll('[data-sel]').forEach((se) => {
      se.onchange = () => {
        const k = se.dataset.sel;
        let v = se.value;
        if (k === 'buffer') { store.set({ settings: { buffer: +v } }); SW.toast('缓冲 ' + v + ' 帧 · 下次播放生效（R07 ②）', 'info'); markDirty(); U.renderSettings(); return; }
        if (k === 'sleepMin') { SW.sleep.set(+v); return; }
        if (k === 'device') { SW.system.changeDevice(v); markDirty(); return; }
        if (k === 'defaultMode') { store.set({ settings: { defaultMode: v } }); SW.player.setMode(v, { silent: true }); markDirty(); U.renderAll(); SW.toast('默认模式已设为「' + SW.MODES.find((m) => m.id === v).label + '」', 'info'); return; }
        if (k === 'closeBehavior') {
          if (v === 'quit') {
            SW.confirm({ title: '关闭窗口时退出应用？', body: '改为「退出应用」后，点 ✕ 会结束进程并停止播放（R11 ③）。确定切换吗？', ok: '改为退出' }).then((ok) => {
              if (!ok) { U.renderSettings(); return; }
              store.set({ settings: { closeBehavior: 'quit' } });
              SW.toast('关闭行为已改为「退出应用」', 'warn');
              markDirty();
              U.renderSettings(); U.renderChrome();
            });
            return;
          }
          store.set({ settings: { closeBehavior: v } });
          SW.toast('关闭行为已设为「' + closeLabel(v) + '」（即时生效 R13 ①）', 'info');
        }
        markDirty();
        U.renderSettings();
        U.renderAudioStatus();
      };
    });
    body.querySelectorAll('[data-rec]').forEach((k) => {
      k.onclick = () => SW.keys.startRecord(k.dataset.rec);
      k.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); SW.keys.startRecord(k.dataset.rec); } };
    });
    body.querySelectorAll('[data-hk-def]').forEach((b) => b.onclick = () => { SW.keys.resetOne(b.dataset.hkDef); markDirty(); });
    body.querySelectorAll('[data-media]').forEach((b) => b.onclick = () => SW.system.mediaKey(b.dataset.media));
    body.querySelectorAll('[data-act]').forEach((b) => {
      b.onclick = async () => {
        const a = b.dataset.act;
        if (a === 'add-folder') {
          if (store.get().settings.noFolder) { store.set({ settings: { noFolder: false } }); U.renderAll(); }
          store.set({ ui: { scanning: true } });
          U.renderChrome(); U.renderSum();
          setTimeout(() => SW.library.finishScan(), 1800);
          SW.toast('已添加文件夹（模拟）：' + SW.MUSIC_FOLDER, 'info');
        } else if (a === 'rescan') SW.library.startScan();
        else if (a === 'hk-reset') { SW.keys.resetAll(); markDirty(); }
        else if (a === 'sleep-custom') {
          const el = $('sleepCustom');
          const n = parseInt(el && el.value, 10);
          if (!n || n < 15 || n > 600) { SW.toast('请输入 15–600 的分钟数（步进 5）', 'warn'); return; }
          SW.sleep.set(n);
        } else if (a === 'reset-settings') {
          if (!await SW.confirm({ title: '重置全部设置？', body: '主题、音频、播放、快捷键恢复默认值（R13 ③）。', ok: '重置', danger: true })) return;
          store.resetSettings(); SW.system.applyTheme(); syncConsoleTheme(); U.renderAll(); U.renderSettings(); SW.toast('已重置全部设置', 'info');
        } else if (a === 'rebuild-db') {
          if (!await SW.confirm({ title: '重建数据库？', body: '模拟数据库损坏后自动重建（R14 ②）：队列、播放位置与色板缓存被清空，音乐库可重扫恢复。', ok: '重建数据库', danger: true })) return;
          store.rebuildDb(); store.clearPersist(); U.renderAll(); U.closeSettings();
          SW.toast('数据库已重建（音乐库可重扫恢复）', 'warn');
        }
      };
    });
    const rmFol = body.querySelector('[data-fol="remove"]');
    if (rmFol) rmFol.onclick = async () => {
      if (!await SW.confirm({ title: '从音乐库移除文件夹？', body: '移除后其曲目从库中清除（R01 ③）；磁盘文件不会被删除。', ok: '移除', danger: true })) return;
      store.set({ settings: { noFolder: true } });
      SW.library.removeFolder();
      U.renderSettings();
    };
  }
  function syncConsoleTheme() {
    const seg = $('segTheme');
    if (!seg) return;
    seg.querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x.dataset.theme === store.get().settings.theme)));
  }

  /* ============================ 播放器局部刷新 ============================ */
  U.renderPlayerChrome = function () {
    const s = store.get();
    $('win').dataset.playing = String(!!s.play.playing);
    U.renderStatus();
    U.renderTransport();
    U.renderVolume();
    U.renderProgress();
    U.renderMode();
    U.renderChips();
    U.renderMini();
    U.renderMinibar();
    U.renderChrome();
    SW.marquee.reset();
  };
  U.renderPlayerAll = function (opts) {
    opts = opts || {};
    U.renderChrome();
    U.renderCover({ dir: opts.dir });
    U.renderStatus();
    U.renderPlayerChrome();
    U.renderList();
    U.renderLyricPane();
    SW.spec.setTrack(SW.player.current());
    SW.player.recolor(opts);
  };

  /* ============================ mini 面板（320×204 固定） ============================ */
  U.renderMini = function () {
    const el = $('mini');
    if (!el) return;
    const s = store.get();
    const t = SW.player.current();
    const os = s.ui.os;
    el.dataset.os = os;
    el.classList.toggle('on', !!s.ui.miniOpen && (os !== 'linux' || s.settings.linuxStatusNotifier !== false));
    const pos = t ? Math.min(100, (s.play.pos / t.dur) * 100) : 0;
    const m = SW.MODES.find((x) => x.id === s.play.mode) || SW.MODES[0];
    const vol = s.play.muted ? 0 : s.play.volume;
    el.innerHTML =
      (os === 'macos' ? '<span class="mini-arrow"></span>' : '') +
      '<div class="m-head">' +
      '<div class="m-cover">' + (t && t.art ? '<img src="' + esc(SW.artUrl(t.art)) + '" alt="">' : SW.icon('audio-lines', { size: 24 })) + '</div>' +
      '<div class="m-text" id="miniTitle" title="双击面板＝显示主界面"><div class="mt-title">' + esc(t ? (t.title || t.file) : '未在播放') + '</div>' +
      '<div class="mt-sub">' + esc(t && t.artist ? t.artist + (t.album ? ' — ' + t.album : '') : '队列 ' + s.queue.length + ' 首') + '</div></div>' +
      (os === 'windows' ? '<button type="button" class="m-close" id="miniClose" title="关闭面板">' + SW.icon('x', { size: 10 }) + '</button>' : '') +
      (os === 'macos' ? '<span class="m-mode">' + m.label + '</span>' : '') +
      '</div>' +
      '<div class="m-prog"><span>' + SW.fmtDur(s.play.pos) + '</span>' +
      '<div class="groove" id="miniProgress" role="slider" aria-label="进度" style="flex:1"><span class="g-fill" style="width:' + pos + '%"></span><span class="g-knob" style="left:' + pos + '%"></span></div>' +
      '<span>' + (t ? SW.fmtDur(t.dur) : '0:00') + '</span></div>' +
      '<div class="m-ctl">' +
      '<button type="button" class="rbtn" id="miniPrev" title="上一曲">' + SW.icon('skip-back', { size: 12 }) + '</button>' +
      '<button type="button" class="rbtn main" id="miniPlay" title="播放/暂停">' + SW.icon(s.play.playing ? 'pause' : 'play', { size: 14, fill: true }) + '</button>' +
      '<button type="button" class="rbtn" id="miniNext" title="下一曲">' + SW.icon('skip-forward', { size: 12 }) + '</button>' +
      '<button type="button" class="rbtn ' + (m.id !== 'order' ? 'on' : '') + '" id="miniMode" title="播放模式：' + m.label + '">' + SW.icon(m.icon, { size: 12 }) + '</button>' +
      '<span class="mc-spacer"></span>' +
      '<button type="button" class="rbtn" id="miniVolIcon" title="静音/恢复">' + SW.icon(volIcon(s.play.volume, s.play.muted), { size: 12 }) + '</button>' +
      '<div class="groove ' + (s.play.muted ? 'muted' : '') + '" id="miniVolTrack" role="slider" aria-label="音量"><span class="g-fill" style="width:' + vol + '%"></span><span class="g-knob" style="left:' + vol + '%"></span></div>' +
      '</div>' +
      '<div class="m-foot">' +
      '<button type="button" class="sbtn" id="miniShow">' + SW.icon('window-restore', { size: 11 }) + '显示主界面</button>' +
      '<span class="mf-mode">' + m.label + (s.settings.sleepMin && SW.sleep.remaining() > 0 ? ' · 定时剩 ' + SW.sleep.remainText() : '') + '</span></div>';
    bindMini(el);
    U.placeMini();
  };

  function bindMini(el) {
    const P = SW.player;
    const q = (id) => el.querySelector('#' + id);
    if (q('miniPlay')) q('miniPlay').onclick = () => P.toggle();
    if (q('miniPrev')) q('miniPrev').onclick = () => P.prev();
    if (q('miniNext')) q('miniNext').onclick = () => P.next();
    if (q('miniMode')) q('miniMode').onclick = () => cycleMode();
    if (q('miniShow')) q('miniShow').onclick = () => SW.system.showMain();
    if (q('miniClose')) q('miniClose').onclick = () => SW.system.closeMini();
    if (q('miniTitle')) q('miniTitle').onclick = () => SW.system.showMain();
    if (q('miniVolIcon')) q('miniVolIcon').onclick = () => P.toggleMute();
    bindGroove(q('miniProgress'), 'progress');
    bindGroove(q('miniVolTrack'), 'volume');
    el.ondblclick = () => SW.system.showMain();
    el.oncontextmenu = (e) => { e.preventDefault(); SW.menu.tray(el, { align: 'below-center' }); };
  }

  U.placeMini = function () {
    const s = store.get();
    const el = $('mini');
    const stage = $('stage');
    if (!el || !stage) return;
    const clampToStage = (left) => { const sr = stage.getBoundingClientRect(); return Math.max(8, Math.min(sr.width - 320 - 8, left)); };
    const os = s.ui.os;
    const sr = stage.getBoundingClientRect();
    if (os === 'macos') {
      const anchor = SW.system.menuBarEl();
      if (!anchor) return;
      const r = anchor.getBoundingClientRect();
      const left = clampToStage(Math.round(r.left - sr.left + r.width / 2 - 160));
      el.style.left = left + 'px';
      el.style.top = '30px';
      el.style.right = 'auto'; el.style.bottom = 'auto';
      const arr = el.querySelector('.mini-arrow');
      if (arr) arr.style.left = Math.max(14, Math.min(300, r.left - sr.left + r.width / 2 - left)) + 'px';
    } else if (os === 'windows') {
      el.style.top = 'auto'; el.style.bottom = '52px'; el.style.right = '14px'; el.style.left = 'auto';
      if (sr.width < 360) { el.style.right = 'auto'; el.style.left = clampToStage(8) + 'px'; }
    } else {
      el.style.left = clampToStage(sr.width - 334) + 'px'; el.style.right = 'auto';
      el.style.top = '38px'; el.style.bottom = 'auto';
    }
  };

  function cycleMode() {
    const cur = store.get().play.mode;
    const i = SW.MODES.findIndex((m) => m.id === cur);
    SW.player.setMode(SW.MODES[(i + 1) % SW.MODES.length].id);
    U.swapModeAnim();
  }

  /* Linux 无 StatusNotifier 退化（03 表二 #7） */
  U.renderMinibar = function () {
    const el = $('minibar');
    if (!el) return;
    const s = store.get();
    const show = s.ui.os === 'linux' && s.settings.linuxStatusNotifier === false && s.ui.windowVisible;
    el.classList.toggle('on', show);
    if (!show) { el.innerHTML = ''; return; }
    const t = SW.player.current();
    const pos = t ? Math.min(100, (s.play.pos / t.dur) * 100) : 0;
    const vol = s.play.muted ? 0 : s.play.volume;
    const m = SW.MODES.find((x) => x.id === s.play.mode) || SW.MODES[0];
    el.innerHTML =
      '<div class="mb-cover">' + (t && t.art ? '<img src="' + esc(SW.artUrl(t.art)) + '" alt="">' : SW.icon('music', { size: 16 })) + '</div>' +
      '<div class="mb-text"><span class="t">' + esc(t ? (t.title || t.file) : '未在播放') + '</span><span class="s">' + esc(t && t.artist ? t.artist : 'StatusNotifier 不可用 · 已退化为悬浮 mini 条') + '</span></div>' +
      '<button type="button" class="rbtn" id="mbPrev">' + SW.icon('skip-back', { size: 10 }) + '</button>' +
      '<button type="button" class="rbtn" id="mbPlay">' + SW.icon(s.play.playing ? 'pause' : 'play', { size: 11, fill: true }) + '</button>' +
      '<button type="button" class="rbtn" id="mbNext">' + SW.icon('skip-forward', { size: 10 }) + '</button>' +
      '<button type="button" class="rbtn ' + (m.id !== 'order' ? 'on' : '') + '" id="mbMode" title="播放模式">' + SW.icon(m.icon, { size: 10 }) + '</button>' +
      '<div class="groove mb-prog" id="mbProgress"><span class="g-fill" style="width:' + pos + '%"></span><span class="g-knob" style="left:' + pos + '%"></span></div>' +
      '<button type="button" class="rbtn" id="mbVol">' + SW.icon(volIcon(s.play.volume, s.play.muted), { size: 10 }) + '</button>' +
      '<div class="groove ' + (s.play.muted ? 'muted' : '') + '" id="mbVolTrack" style="width:70px"><span class="g-fill" style="width:' + vol + '%"></span><span class="g-knob" style="left:' + vol + '%"></span></div>';
    el.querySelector('#mbPlay').onclick = () => SW.player.toggle();
    el.querySelector('#mbPrev').onclick = () => SW.player.prev();
    el.querySelector('#mbNext').onclick = () => SW.player.next();
    el.querySelector('#mbMode').onclick = cycleMode;
    el.querySelector('#mbVol').onclick = () => SW.player.toggleMute();
    bindGroove(el.querySelector('#mbProgress'), 'progress');
    bindGroove(el.querySelector('#mbVolTrack'), 'volume');
  };

  U.renderMiniProgress = function () {
    const s = store.get();
    const t = SW.player.current();
    const pos = t ? Math.min(100, (s.play.pos / t.dur) * 100) : 0;
    ['miniProgress', 'mbProgress'].forEach((id) => {
      const el = $(id) || (document.getElementById('mini') && document.getElementById('mini').querySelector('#' + id));
      if (!el || el.classList.contains('drag')) return;
      const f = el.querySelector('.g-fill'), k = el.querySelector('.g-knob');
      if (f) f.style.width = pos + '%';
      if (k) k.style.left = pos + '%';
    });
    const vol = s.play.muted ? 0 : s.play.volume;
    ['miniVolTrack', 'mbVolTrack'].forEach((id) => {
      const el = $(id) || (document.getElementById('mini') && document.getElementById('mini').querySelector('#' + id));
      if (!el || el.classList.contains('drag')) return;
      const f = el.querySelector('.g-fill'), k = el.querySelector('.g-knob');
      if (f) f.style.width = vol + '%';
      if (k) k.style.left = vol + '%';
      el.classList.toggle('muted', !!s.play.muted);
    });
  };
  U.renderMiniMode = function () {
    const el = $('mini');
    if (el && el.classList.contains('on')) U.renderMini();
    if (store.get().ui.os === 'linux' && store.get().settings.linuxStatusNotifier === false) U.renderMinibar();
  };

  /* ============================ 滑轨交互 ============================ */
  function bindGroove(el, kind) {
    if (!el || el.dataset.bound) return;
    el.dataset.bound = '1';
    const ratio = (x) => { const r = el.getBoundingClientRect(); return Math.max(0, Math.min(1, (x - r.left) / r.width)); };
    const paint = (p) => {
      const t = SW.player.current();
      const f = el.querySelector('.g-fill'), k = el.querySelector('.g-knob');
      if (f) f.style.width = p * 100 + '%';
      if (k) k.style.left = p * 100 + '%';
    };
    el.addEventListener('pointerdown', (e) => {
      if (kind === 'progress' && !SW.player.current()) { SW.toast('队列为空', 'warn'); return; }   /* R03 ④ */
      el.classList.add('drag');
      try { el.setPointerCapture(e.pointerId); } catch (err) {}
      paint(ratio(e.clientX));
      const move = (ev) => paint(ratio(ev.clientX));
      const up = (ev) => {
        el.classList.remove('drag');
        document.removeEventListener('pointermove', move);
        document.removeEventListener('pointerup', up);
        const p = ratio(ev.clientX);
        if (kind === 'volume') { SW.player.setVolume(p * 100); U.renderMini(); }
        else {
          const t = SW.player.current();
          if (t) SW.player.seek(p * t.dur);
          U.renderMini();
        }
      };
      document.addEventListener('pointermove', move);
      document.addEventListener('pointerup', up);
    });
    el.addEventListener('wheel', (e) => {
      e.preventDefault();
      if (kind !== 'volume') return;
      SW.player.setVolume(store.get().play.volume + (e.deltaY < 0 ? 5 : -5));
      U.renderMini();
    }, { passive: false });
  }
  U.bindGroove = bindGroove;

  /* 主面板进度 / 音量轨道（拖拽 + 滚轮 ±5 + 键盘） */
  function bindTrack(el, fillId, knobId, tipId, kind) {
    if (!el || el.dataset.bound) return;
    el.dataset.bound = '1';
    const ratio = (x) => { const r = el.getBoundingClientRect(); return Math.max(0, Math.min(1, (x - r.left) / r.width)); };
    const paint = (p) => {
      const f = $(fillId), k = knobId && $(knobId), tip = tipId && $(tipId);
      if (f) f.style.width = p * 100 + '%';
      if (k) k.style.left = p * 100 + '%';
      const t = SW.player.current();
      if (tip) { tip.style.left = p * 100 + '%'; tip.textContent = kind === 'progress' ? SW.fmtDur(p * (t ? t.dur : 0)) : Math.round(p * 100) + '%'; }
    };
    el.addEventListener('pointerdown', (e) => {
      if (kind === 'progress' && !SW.player.current()) { SW.toast('队列为空', 'warn'); return; }
      el.classList.add('drag');
      try { el.setPointerCapture(e.pointerId); } catch (err) {}
      paint(ratio(e.clientX));
      const move = (ev) => paint(ratio(ev.clientX));
      const up = (ev) => {
        el.classList.remove('drag');
        document.removeEventListener('pointermove', move);
        document.removeEventListener('pointerup', up);
        const p = ratio(ev.clientX);
        if (kind === 'volume') SW.player.setVolume(p * 100);
        else { const t = SW.player.current(); if (t) SW.player.seek(p * t.dur); }
      };
      document.addEventListener('pointermove', move);
      document.addEventListener('pointerup', up);
    });
    el.addEventListener('wheel', (e) => {
      e.preventDefault();
      if (kind !== 'volume') return;
      SW.player.setVolume(store.get().play.volume + (e.deltaY < 0 ? 5 : -5));
    }, { passive: false });
    el.addEventListener('keydown', (e) => {
      if (kind === 'progress') {
        if (e.key === 'ArrowRight') { e.preventDefault(); SW.player.seekBy(e.altKey ? 30 : 5); }
        if (e.key === 'ArrowLeft') { e.preventDefault(); SW.player.seekBy(e.altKey ? -30 : -5); }
      } else {
        if (e.key === 'ArrowRight' || e.key === 'ArrowUp') { e.preventDefault(); SW.player.setVolume(store.get().play.volume + 5); }
        if (e.key === 'ArrowLeft' || e.key === 'ArrowDown') { e.preventDefault(); SW.player.setVolume(store.get().play.volume - 5); }
      }
    });
  }
  U.bindMainTracks = function () {
    bindTrack($('progress'), 'progressFill', 'progressKnob', 'progressTip', 'progress');
    bindTrack($('volBar'), 'volFill', 'volKnob', null, 'volume');
  };

  /* ============================ 取色链路自检面板 ============================ */
  U.renderFieldInfo = function () {
    const p = $('fieldPanel');
    if (!p) return;
    const s = store.get();
    const st = SW.field.stat || {};
    const gi = SW.field.guardInfo || {};
    const row2 = (k, v) => '<div class="kvrow"><span class="k">' + k + '</span><span class="v">' + v + '</span></div>';
    p.innerHTML =
      '<div class="kd-h">' + SW.icon('palette', { size: 14 }) + '封面取色链路（MMCQ → accent 派生）</div>' +
      '<div class="kv">' +
      row2('输入', '降采样 64×64（' + (s.settings.colorPick ? '真实像素 / file:// tainted 回退复绘' : '已关闭') + '）') +
      row2('主色 H₀', st.hue != null ? st.hue + '° · ' + (st.primaryHex || '') : (st.cache ? '缓存' : '—')) +
      row2('过滤后像素', (st.filtered != null ? st.filtered : '—') + ' / ' + (st.total || 4096) + '（步 1）') +
      row2('MMCQ 色箱', (st.boxes || 0) + ' 个 → 取前 5（步 2–3）') +
      row2('缓存', st.cache || '—') +
      row2('摘要 MD5', st.digest ? '<code style="font-size:10px">' + st.digest.slice(0, 16) + '…</code>' : '—') +
      row2('频谱色阶偏移', (gi.shift ? (gi.shift > 0 ? '+' : '') + gi.shift.toFixed(1) + '°（clamp ±18）' : '不偏移')) +
      row2('WCAG 守卫', gi.ok === undefined ? '—' : (gi.ok ? '达标（≥3:1）' : '不达 → 回固定 accent')) +
      row2('v4 落点', 'accent → 当前行 / 进度 / 音量 / 歌词高亮 / 时钟 / tab 指示；glow → 封面内发光；palette → 格式徽标；<b>不铺底</b>') +
      '</div>';
  };

  /* ============================ 元数据弹窗（R09） ============================ */
  U.showMeta = function (t) {
    if (!t) return;
    const mask = $('modalMask'), m = $('modal');
    const dev = SW.DEVICES.find((d) => d.id === store.get().settings.device) || SW.DEVICES[0];
    const kvs = [
      ['标题', t.title || '（无标签，显示文件名）'], ['艺术家', t.artist || '—'], ['专辑', t.album || '—'],
      ['年份', t.year || '—'], ['曲目号', t.track || '—'], ['格式', t.fmt],
      ['采样率', t.sr + ' Hz'], ['位深', t.bits + ' bit'], ['码率', t.kbps + ' kbps'], ['体积', t.size + ' MB'],
      ['时长', SW.fmtDur(t.dur)],
      ['文件', SW.MUSIC_FOLDER + '/' + (t.album || '未分类') + '/' + t.file],
      ['封面', t.art ? '内嵌封面 ' + t.art : '无内嵌封面 → 占位图'],
      ['歌词', t.lyric ? '同名 .lrc（UTF-8/GBK 自动识别）' : '无'],
      ['输出', (t.sr > dev.maxSr ? '被重采样至 ' + dev.maxSr + ' Hz' : '原始直通（bit-perfect）') + ' · ' + dev.name],
      ['状态', t.stale ? '已失效（文件消失）' : '正常']
    ];
    m.innerHTML = '<div class="md-title">' + esc(t.title || t.file) + '</div>' +
      '<div class="kv">' + kvs.map((kv) => '<div class="kvrow"><span class="k">' + kv[0] + '</span><span class="v">' + esc(String(kv[1])) + '</span></div>').join('') + '</div>' +
      '<div class="md-act"><button type="button" class="btn btn-primary" data-close>好</button></div>';
    mask.classList.add('on');
    m.querySelector('[data-close]').onclick = () => mask.classList.remove('on');
    mask.onclick = (e) => { if (e.target === mask) mask.classList.remove('on'); };
  };

  /* ============================ 快捷键演示面板 ============================ */
  U.renderKeysPanel = function () {
    const p = $('keysPanel');
    if (!p) return;
    const list = [
      ['Space', '播放 / 暂停'], ['⌥← / →', '上一曲 / 下一曲'], ['← / →', 'seek ∓5s'],
      ['+ / −', '音量 ±5'], ['M', '静音'], ['F1', '频谱 开/仅播放/关'], ['F2', '列表面板显隐'], ['⌘F', '快速搜索'], ['L', '列表 ⇄ 歌词']
    ];
    $('kdHead').innerHTML = SW.icon('keyboard', { size: 14 }) + '键盘快捷键（R16 全局生效）';
    $('kdList').innerHTML = list.map((r) => '<span class="kbd">' + r[0] + '</span><span>' + r[1] + '</span>').join('');
    const last = SW.keys.last;
    $('kdLast').innerHTML = last
      ? '<span class="kbd">' + esc(last.combo) + '</span><span>→ ' + esc(last.label) + '</span>' +
        '<span style="margin-left:auto;color:var(--text-3);font-size:var(--fs-micro)">' + new Date(last.at).toLocaleTimeString('zh-CN', { hour12: false }) + '</span>'
      : '<span style="color:var(--text-3)">在页面任意处按键即可触发；自定义与冲突提示见 设置·快捷键</span>';
  };

  U.toastResume = function () {
    const t = SW.player.current();
    if (t) SW.toast('已切换输出，从原进度 ' + SW.fmtDur(store.get().play.pos) + ' 继续播放（R07 ③）', 'info');
  };

  /* ============================ 渲染循环（R11 ② 隐藏即停帧） ============================ */
  U.startPaintLoop = function () {
    if (paintLoop) return;
    paintLoop = setInterval(() => {
      const s = store.get();
      if (!s.ui.windowVisible) return;
      U.renderMiniProgress();
      U.renderChips();
    }, 250);
    SW.spec.start();
    SW.led.start();
    SW.marquee.start();
  };
  U.stopPaintLoop = function () {
    clearInterval(paintLoop); paintLoop = 0;
    SW.spec.stop();
    SW.led.stop();
    SW.marquee.stop();
  };

  /* ============================ 扫描（R01） ============================ */
  SW.library = {
    startScan() {
      store.set({ ui: { scanning: true, scanPct: 0 } });
      U.renderChrome(); U.renderSum();
      const iv = setInterval(() => {
        const p = store.get().ui.scanPct + 8 + Math.random() * 9;
        if (p >= 100) { clearInterval(iv); SW.library.finishScan(); return; }
        store.set({ ui: { scanPct: p } });
        U.renderSum();
        const el = $('tbScan');
        if (el) el.innerHTML = SW.icon('refresh-cw', { size: 11 }) + '正在索引… ' + Math.round(p) + '%';
      }, 220);
    },
    finishScan() {
      const add = 0, rm = 0, skip = 2;
      store.set({ ui: { scanning: false, scanPct: 0, scanResult: { text: '新增 ' + add + ' · 移除 ' + rm + ' · 跳过 ' + skip + '（无权限或已损坏）', at: new Date().toLocaleTimeString('zh-CN', { hour12: false, hour: '2-digit', minute: '2-digit' }) } } });
      U.renderList(); U.renderSettings(); U.renderChrome();
      SW.toast('新增 ' + add + ' · 移除 ' + rm + ' · 跳过 ' + skip + '（无权限或已损坏）', skip ? 'warn' : 'info', 5000);
    },
    removeFolder() {
      store.set({ settings: { noFolder: true } });
      store.set({ queue: [] });
      SW.player.stop();
      U.renderAll();
      SW.toast('已移除文件夹，其曲目从库中清除（R01 ③）；重新扫描可恢复', 'danger');
    },
    restoreFolder() { store.set({ settings: { noFolder: false } }); U.renderAll(); },
    rescanFolder() { SW.library.startScan(); }
  };
})();
