/* SwallowMusic 原型 · 渲染层（rev.3 橙噪 AIMP-Field · AIMP2 经典皮肤）
   骨架：双面板堆叠（主面板 396×228 ＋ 列表面板 396×322），中间可见缝隙；
   列表面板内容区三态：list（队列/库 tab）⇄ lyric（R10）⇄ settings（方案 A，R13）。
   状态源仍为 js/store.js：主面板 / 列表 / 歌词 / 设置 / mini / 托盘 全部同源（R12 ①②）。
   屏件（LCD/LED/频谱）由 js/led.js + js/spec.js + js/marquee.js 自绘，本层只喂数据。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const U = (SW.ui = {});
  const store = SW.store;
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s == null ? '' : s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"' : '&quot;' }[c]));

  U.sort = { key: '', dir: 1 };
  U._rows = [];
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

  /* ============================ 外壳 / 标题条 / 面板态 ============================ */
  U.renderChrome = function () {
    const s = store.get();
    const root = document.documentElement;
    root.dataset.theme = s.resolvedTheme;
    root.dataset.os = s.ui.os;
    root.dataset.motion = s.settings.motion ? 'on' : 'off';
    const win = $('win');
    if (!win) return;
    win.dataset.os = s.ui.os;
    win.dataset.panel = s.ui.panelOpen === false ? 'off' : 'on';
    win.dataset.view = s.ui.page === 'settings' ? 'settings' : (U.view === 'lyric' ? 'lyric' : 'list');
    win.dataset.playing = String(!!s.play.playing);
    win.dataset.unfocused = String(!s.ui.focused);
    win.dataset.zebra = String(!!s.settings.zebra);
    win.dataset.empty = String(!s.queue.length);
    /* 窗口档位缩放（§3.5：396 宽，按档 1×/1.25×/1.5× 演示） */
    const sc = s.ui.scale || 1;
    win.style.setProperty('--win-scale', sc);
    $('winbox').style.setProperty('--win-scale', sc);
    $('winbox').style.height = Math.round((s.ui.panelOpen === false ? 228 : 560) * sc) + 'px';

    /* 标题条：三端壳差异沿用（mac 红黄绿 12px / Win·Linux 22×18 窗控） */
    $('tbSq').innerHTML = SW.icon('disc', { size: 9 });
    $('tlMin').innerHTML = SW.icon('minus', { size: 8, strokeWidth: 3 });
    $('tlZoom').innerHTML = SW.icon('maximize', { size: 8, strokeWidth: 2.6 });
    $('tlClose').innerHTML = SW.icon('x', { size: 8, strokeWidth: 3 });
    $('btnWinMin').innerHTML = SW.icon('minus', { size: 10 });
    $('btnWinZoom').innerHTML = s.ui.os === 'windows' ? SW.icon('maximize', { size: 10 }) : SW.icon('plus', { size: 10 });
    $('btnWinClose').innerHTML = SW.icon('x', { size: 10 });
    $('tbTraffic').style.display = s.ui.os === 'macos' ? 'flex' : 'none';
    $('tbActions').style.display = s.ui.os === 'macos' ? 'none' : 'flex';

    /* 标题条文案（R02 ④⑤） */
    const t = SW.player.current();
    $('tbTitleText').textContent = 'SwallowMusic';
    $('tbTitleText').title = t ? 'SwallowMusic — ' + (t.title || t.file) + ' · ' + (t.artist || '未知艺术家') : 'SwallowMusic';
    $('tbScan').hidden = !s.ui.scanning;
    $('tbScan').innerHTML = s.ui.scanning ? SW.icon('refresh-cw', { size: 11 }) + '正在索引… ' + Math.round(s.ui.scanPct) + '%' : '';

    /* 列表面板标题行（R10 切换 / CLOSE 收起） */
    $('lhTitle').textContent = win.dataset.view === 'settings' ? 'SETTINGS' : (U.view === 'lyric' ? 'LYRICS' : 'PLAYLIST');
    $('btnPanelClose').textContent = s.ui.panelOpen === false ? 'OPEN' : 'CLOSE';
    $('btnPanelClose').title = s.ui.panelOpen === false ? 'OPEN＝恢复列表面板' : 'CLOSE＝收起列表面板（396×228 仅 Now Playing）';

    /* 舞台占位（R11 / R12 ④） */
    $('stageNote').classList.toggle('on', !s.ui.windowVisible && !s.quit);
    $('stageNoteIcon').innerHTML = SW.icon('headphones', { size: 30 });
    $('stageNoteText').textContent = '关闭行为：' + closeLabel(s.settings.closeBehavior) + '（设置·播放 可改）· 托盘/菜单栏图标仍在 · 频谱与 LED 已停帧（R11 ②）';
    $('btnShowMain').innerHTML = SW.icon('window-restore', { size: 12 }) + '显示主界面';
    $('btnShowMini').innerHTML = SW.icon('audio-waveform', { size: 12 }) + '打开 mini 面板';
    $('quitNote').classList.toggle('on', !!s.quit);
    $('segPage').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String((x.dataset.page === 'settings') === (s.ui.page === 'settings'))));
    SW.system.sync();
  };
  function closeLabel(b) { return b === 'hide' ? '隐藏继续播放' : b === 'tray' ? '最小化到托盘' : '退出应用'; }

  /* ============================ 主面板 396×228（R02/R03/R04/R06） ============================ */
  U.renderMain = function () {
    U.renderStatus();
    U.renderLcd();
    U.renderCover();
    U.renderSqRow();
    U.renderTransport();
    U.renderVolume();
    U.renderProgress();
    U.renderMode();
    U.renderAudioStatus();
  };

  /* 状态行：`{码率} kbps, {大小} MB ∷ {mm:ss} ∷ {艺术家} - {标题}`（marquee 由 js/marquee.js 驱动） */
  U.renderStatus = function () {
    const s = store.get();
    const t = SW.player.current();
    $('stMeta').textContent = t ? t.kbps + ' kbps, ' + t.size.toFixed(2) + ' MB' : '— kbps, — MB';
    const dur = t ? t.dur : 0;
    $('stTime').textContent = t ? SW.fmtDur(Math.max(0, dur - Math.min(s.play.pos, dur))) : '00:00';
    const label = t
      ? ((t.artist ? '<b>' + esc(t.artist) + '</b> - ' : '') + esc(t.title || t.file))
      : (s.queue.length ? '队列 ' + s.queue.length + ' 首 · 未播放' : '未在播放');
    SW.marquee.set(label);
  };

  /* 左 LCD 小屏：实时协商码率 / 采样率（R06 ①）＋ 输出状态屏 */
  U.renderLcd = function () {
    const s = store.get();
    const t = SW.player.current();
    const dev = SW.DEVICES.find((d) => d.id === s.settings.device) || SW.DEVICES[0];
    const resampled = !!t && (t.sr > dev.maxSr || t.bits > dev.maxBits || (!s.settings.bitPerfect && (t.sr !== 48000 || t.bits > 24)));
    const outSr = t ? (resampled ? Math.min(t.sr, dev.maxSr) : t.sr) : dev.maxSr;
    const outBits = t ? (resampled ? Math.min(t.bits, dev.maxBits) : t.bits) : dev.maxBits;
    $('lcdKbps').textContent = t ? String(t.kbps) : '---';
    $('lcdKhz').textContent = t ? khz(outSr) : '--';
    $('lcdSr').classList.toggle('warn', resampled);
    $('lcdOut').innerHTML =
      '<span class="hd">OUT</span>' +
      '<span class="' + (resampled ? 'warn' : 'ok') + '">' + (resampled ? 'RS ' + khz(outSr) + 'k/' + outBits : khz(outSr) + 'k/' + outBits + ' 直通') + '</span>' +
      '<span>' + esc(dev.name.split('（')[0].split(' · ')[0]) + '</span>' +
      (s.settings.gapless ? '<span class="ok">GAPLESS</span>' : '<span>普通衔接</span>') +
      (s.settings.sleepMin && SW.sleep.remaining() > 0 ? '<span class="warn">SLEEP ' + SW.sleep.remainText() + '</span>' : '');
  };

  /* 封面 / 视觉区 186×104（contain + field.glow 内发光；无封面退音波占位） */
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
        $('coverPh').innerHTML = SW.icon('audio-lines', { size: 34 }) + '<span>' + (t ? '无内嵌封面' : '未知专辑') + '</span>';
      }
      /* 频谱叠加宽度随封面有无变化（§3.1：无封面 → 频谱满宽） */
      const ov = $('specCover');
      ov.style.display = key ? 'block' : 'none';
      const main = $('specMain');
      main.width = key ? 146 : 146;
    }
    if (opts && opts.dir && s.settings.motion) {
      img.animate(
        [{ opacity: 0, transform: 'translateX(' + (opts.dir > 0 ? 8 : -8) + 'px)' }, { opacity: 1, transform: 'none' }],
        { duration: 240, easing: 'cubic-bezier(.32,.72,0,1)' }
      );
    }
    /* 铭牌位（原图 SRH 位置）：专辑 · 年份 */
    $('plateAlbum').textContent = t && t.album ? t.album : (t ? '未分类' : 'SwallowMusic · AIMP-Field');
    $('plateYear').textContent = t && t.year ? String(t.year) : 'SRH';
  };
  U.animateCoverSwap = function (dir) { U.renderCover({ dir: dir }); };

  /* 小方钮排：SH 随机 / ⟳ 循环 / ☰ 菜单 / ⏏ 弹出（R04/R05）＋ 右侧 ⏻ ▲ EQ(禁用) ≡ */
  U.renderSqRow = function () {
    const s = store.get();
    const m = s.play.mode;
    $('btnShuffle').innerHTML = SW.icon('shuffle', { size: 12 });
    $('btnShuffle').classList.toggle('on', m === 'shuffle');
    $('btnRepeat').innerHTML = SW.icon(m === 'one' ? 'repeat-1' : 'repeat', { size: 12 });
    $('btnRepeat').classList.toggle('on', m === 'repeat' || m === 'one');
    $('btnMenuMain').innerHTML = SW.icon('list-music', { size: 12 });
    $('btnEject').innerHTML = SW.icon('eject', { size: 12 });
    $('btnPower').innerHTML = SW.icon('power', { size: 9 });
    $('btnTop').innerHTML = SW.icon('chevron-up', { size: 9 });
    $('btnTop').classList.toggle('on', !!s.ui.alwaysOnTop);
    $('btnEq').innerHTML = SW.icon('sliders-horizontal', { size: 9 });
    $('btnMenu2').innerHTML = SW.icon('menu', { size: 9 });
  };

  /* 圆钮排（R03）：◀◀ ▶‖ ▶▶ ■ ⏏ */
  U.renderTransport = function () {
    const s = store.get();
    const p = $('btnPlay');
    p.dataset.state = s.play.playing ? 'playing' : 'paused';
    p.innerHTML = '<span class="cap8">PLAY</span>' + SW.icon(s.play.playing ? 'pause' : 'play', { size: 17, fill: true });
    p.title = (s.play.playing ? '暂停' : '播放') + '（空格 / 媒体键）';
    $('btnPrev').innerHTML = SW.icon('chevrons-left', { size: 15 });
    $('btnNext').innerHTML = SW.icon('chevrons-right', { size: 15 });
    $('btnStop').innerHTML = SW.icon('stop', { size: 12, fill: true });
    $('btnEject2').innerHTML = SW.icon('eject', { size: 13, fill: true });
    $('btnFPrev').innerHTML = SW.icon('skip-back', { size: 11 });
    $('btnFStop').innerHTML = SW.icon('stop', { size: 9, fill: true });
    $('btnFNext').innerHTML = SW.icon('skip-forward', { size: 11 });
    $('btnAdd').innerHTML = SW.icon('plus', { size: 11 });
    $('btnRemove').innerHTML = SW.icon('minus', { size: 11 });
    $('btnMore').innerHTML = SW.icon('more-horizontal', { size: 11 });
    $('btnUp').innerHTML = SW.icon('chevron-up', { size: 11 });
    $('btnDown').innerHTML = SW.icon('chevron-down', { size: 11 });
    $('btnExpand').innerHTML = SW.icon('chevrons-right', { size: 11 });
  };

  /* VOLUME 分段凹槽（拖拽 + 滚轮 ±5 + 点数字静音） */
  U.renderVolume = function () {
    const s = store.get();
    const v = s.play.muted ? 0 : s.play.volume;
    const fill = $('volFill'); if (fill) fill.style.width = v + '%';
    const cap = $('volCap'); if (cap) cap.textContent = s.play.muted ? 'MUTE' : String(v);
    $('volBar').setAttribute('aria-valuenow', v);
    $('volBar').classList.toggle('muted', !!s.play.muted);
    $('volLabel').classList.toggle('muted', !!s.play.muted);
    $('volLabel').title = (s.play.muted ? '恢复音量（M）' : '点击＝静音（M）') + ' · ' + s.play.volume + '% · 滚轮 ±5';
  };

  /* 进度条：24 格分段凹槽（R03 ②） */
  U.renderProgress = function () {
    const s = store.get();
    const t = SW.player.current();
    const dur = t ? t.dur : 1;
    const pos = Math.min(s.play.pos, dur);
    const pct = t ? (pos / dur) * 100 : 0;
    const fill = $('progressFill'); if (fill) fill.style.width = pct + '%';
    const knob = $('progressKnob'); if (knob) knob.style.left = pct + '%';
    const tip = $('progressTip'); if (tip) { tip.style.left = pct + '%'; tip.textContent = SW.fmtDur(pos); }
    $('progTime').textContent = SW.fmtDur(pos).padStart(5, '0') + ' / ' + (t ? SW.fmtDur(t.dur).padStart(5, '0') : '00:00');
    const tr = $('progress');
    if (tr) { tr.setAttribute('aria-valuenow', Math.round(pct)); tr.setAttribute('aria-valuetext', SW.fmtDur(pos) + ' / ' + (t ? SW.fmtDur(t.dur) : '00:00')); }
    U.renderMiniProgress();
  };
  U.flashTick = function () {
    const el = $('progTime');
    if (!el) return;
    el.style.opacity = '.4';
    setTimeout(() => { el.style.opacity = ''; }, 200);   /* 松手 ≤200ms 完成 seek（R03 ②） */
  };

  /* 播放模式（R04）：SH／⟳ 钮与 mini、菜单三处同步 */
  U.renderMode = function () {
    const s = store.get();
    U.renderSqRow();
    U.renderMiniMode();
    void s;
  };
  U.swapModeAnim = function () {
    ['btnShuffle', 'btnRepeat'].forEach((id) => {
      const b = $(id);
      if (!b) return;
      b.classList.add('pressed');
      setTimeout(() => b.classList.remove('pressed'), 180);        /* 180ms 内陷脉冲 */
    });
  };
  U.pulsePlay = function () {
    const b = $('btnPlay');
    if (!b) return;
    b.classList.add('pulse');
    setTimeout(() => b.classList.remove('pulse'), 280);            /* 末曲自动停 → ▶ 脉冲一次 */
  };

  /* 输出状态（R06/R07）：LED 屏已呈现；此处保留 API 供 player/system 调用 */
  U.renderAudioStatus = function () { U.renderLcd(); };
  U.markGapless = function () {
    gaplessFlash = Date.now();
    const el = $('lcdOut');
    if (el) { el.innerHTML += '<span class="ok">无缝接续</span>'; }
    setTimeout(() => { U.renderLcd(); }, 2600);
  };
  function gaplessFlashNow() { return gaplessFlash && Date.now() - gaplessFlash < 2600; }
  void gaplessFlashNow;

  /* ============================ 列表面板（R01/R05/R08） ============================ */
  const SORTS = { track: '时间', title: '标题', dur: '长度', bitrate: '码率' };

  U.renderList = function () {
    const s = store.get();
    U.renderTabs();
    U.renderMeta();
    U.renderRows();
    U.renderFoot();
  };
  /** 兼容旧调用点（player/menu/system）：renderLib / renderTable / renderSide ＝ 列表面板 */
  U.renderLib = function () { U.renderList(); U.renderLyricPane(); };
  U.renderTable = function () { U.renderRows(); U.renderMeta(); };
  U.renderSide = function () { U.renderTabs(); U.renderMeta(); };
  U.renderHead = function () { U.renderMeta(); };

  U.renderTabs = function () {
    const s = store.get();
    const tabs = $('lTabs');
    tabs.querySelectorAll('.tab').forEach((b) => {
      const on = b.dataset.tab === s.ui.libView;
      b.classList.toggle('on', on);
      b.setAttribute('aria-selected', String(on));
    });
    const t = SW.player.current();
    $('tabDeco').textContent = '♪ ' + (t ? (t.album || t.artist || 'Default') : 'Default');
  };

  /* 汇总行：总时长 · 首数 · 体积（同图 `00:04:26:53 91 280.69 MB`）＋ 4 枚排序键 */
  U.renderMeta = function () {
    const s = store.get();
    const rows = U._rows.length ? U._rows : rowsOf();
    U._rows = rows.length ? rows : U._rows;
    const sum = rows.reduce((a, t) => a + t.dur, 0);
    const size = rows.reduce((a, t) => a + (t.size || 0), 0);
    const ms = Math.floor((sum % 1) * 100);
    $('lmSum').textContent = fmtClockMs(sum) + ' · ' + rows.length + ' · ' + size.toFixed(2) + ' MB';
    const sc = $('lmScan');
    sc.hidden = !s.ui.scanning;
    sc.innerHTML = s.ui.scanning ? SW.icon('refresh-cw', { size: 10 }) + '正在索引… ' + Math.round(s.ui.scanPct) + '%' : '';
    document.querySelectorAll('#panelList .sortk').forEach((b) => {
      const on = U.sort.key === b.dataset.sort;
      b.classList.toggle('on', on);
      b.textContent = SORTS[b.dataset.sort] + (on ? (U.sort.dir > 0 ? ' ↑' : ' ↓') : '');
    });
  };
  function fmtClockMs(sec) {
    const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), s2 = Math.floor(sec % 60), ms = Math.floor((sec % 1) * 100);
    return String(h).padStart(2, '0') + ':' + String(m).padStart(2, '0') + ':' + String(s2).padStart(2, '0') + ':' + String(ms).padStart(2, '0');
  }

  function rowsOf() {
    const s = store.get();
    const q = (s.ui.search || '').trim().toLowerCase();
    const norm = (v) => String(v == null ? '' : v).toLowerCase().replace(/（/g, '(').replace(/）/g, ')').replace(/：/g, ':');
    const match = (t) => !q || [t.title, t.artist, t.album, t.file].some((x) => norm(x).includes(q));
    let rows;
    if (s.ui.libView === 'queue') rows = s.queue.map((id, i) => Object.assign({}, SW.track(id), { i: i })).filter((t) => t && t.id && match(t));
    else rows = SW.LIB.filter((t) => !t.hidden && !s.settings.noFolder && match(t)).map((t, i) => Object.assign({}, t, { i: i }));
    if (U.sort.key) {
      const k = U.sort.key, dir = U.sort.dir;
      rows = rows.slice().sort((a, b) => {
        const kk = k === 'bitrate' ? 'kbps' : k;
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
    const empty = s.ui.libView === 'queue' ? !s.queue.length : !SW.LIB.filter((t) => !t.hidden && !s.settings.noFolder).length;
    $('win').dataset.empty = String(empty);
    if (empty) {
      const folderGone = !!s.settings.noFolder;
      $('emptyTitle').textContent = folderGone ? '音乐库还没有内容' : '队列是空的';
      $('emptySub').textContent = folderGone ? '添加一个文件夹开始' : '点 + 从音乐库添加，或把文件拖进来';
      $('emptyIcon').innerHTML = SW.icon(folderGone ? 'folder-plus' : 'music-off', { size: 30 });
      $('btnGoLibrary').textContent = folderGone ? '添加文件夹' : '切到音乐库';
      body.innerHTML = '';
      U.renderMeta();
      return;
    }
    if (!rows.length) {
      body.innerHTML = '<div class="list-empty">' + SW.icon('search', { size: 26 }) + '<div>没有命中「' + esc(s.ui.search) + '」的条目</div><div>其余隐藏 · Esc 清空</div></div>';
      U.renderMeta();
      U.renderQuickCount(0, s.ui.libView === 'queue' ? s.queue.length : SW.LIB.filter((t) => !t.hidden).length);
      return;
    }
    const q = (s.ui.search || '').trim().toLowerCase();
    /* 性能（§3.2）：50 行/批，>300 虚拟滚动示意 */
    const BATCH = 50;
    const shown = Math.min(BATCH, rows.length);
    U._shown = shown;
    body.innerHTML = rows.slice(0, shown).map((r, i) => rowHtml(r, i, s.ui.libView, q)).join('') +
      (rows.length > BATCH ? '<div class="list-empty">虚拟滚动示意：已渲染 ' + shown + ' / ' + rows.length + ' 行（50 行/批）</div>' : '');
    bindRows(body, s.ui.libView);
    U.renderMeta();
    U.renderFoot();
    U.renderQuickCount(rows.length, s.ui.libView === 'queue' ? s.queue.length : SW.LIB.filter((t) => !t.hidden).length);
    if (s.ui.libView === 'queue') U.locateCurrent(false);
  };

  function isLossless(t) { return ['FLAC', 'ALAC', 'WAV', 'AIFF'].indexOf(t.fmt) >= 0 || t.sr >= 48000 || t.bits >= 24; }
  /* 行格式（§3.2）：`● 01. 艺术家 - 标题` ＋ `OGG ∷ 44 kHz, 141 kbps, 3.11 MB` */
  function rowHtml(t, i, view, q) {
    const s = store.get();
    const cur = s.play.trackId === t.id && view === 'queue';
    const num = view === 'queue' ? String(t.i + 1).padStart(2, '0') : String(t.track || i + 1).padStart(2, '0');
    const dotCol = SW.field.dotColor(t.art);
    const name = hl(t.artist ? t.artist + ' - ' + (t.title || t.file) : (t.title || t.file), q);
    const sub = esc(t.fmt) + ' ∷ ' + khz(t.sr) + ' kHz, ' + t.kbps + ' kbps, ' + t.size.toFixed(2) + ' MB' +
      (isLossless(t) ? ' · 无损' : '') + (t.stale ? ' · 已失效' : '');
    return '<div class="row' + (i % 2 ? ' alt' : '') + (cur ? ' current' : '') + (s.ui.selId === t.id ? ' sel' : '') + (t.stale ? ' stale' : '') + '"' +
      ' data-id="' + t.id + '" data-i="' + t.i + '" data-view="' + view + '">' +
      '<div class="r1"><span class="dot"' + (dotCol ? ' style="color:' + dotCol + '"' : '') + '>●</span>' +
      '<span class="no">' + num + '.</span><span class="nm">' + name + '</span>' +
      '<span class="dur">' + SW.fmtDur(t.dur).padStart(5, '0') + '</span></div>' +
      '<div class="r2"><span class="meta">' + sub + '</span></div>' +
      '</div>';
  }
  /* 命中字符 orange.hi 加粗（§4 快速搜索） */
  function hl(str, q) {
    const e = esc(str);
    if (!q) return e;
    const low = str.toLowerCase();
    let out = '', from = 0, k = low.indexOf(q);
    while (k >= 0) {
      out += esc(str.slice(from, k)) + '<span class="hit">' + esc(str.slice(k, k + q.length)) + '</span>';
      from = k + q.length;
      k = low.indexOf(q, from);
    }
    return out + esc(str.slice(from));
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
      el.classList.add('sel');                      /* 单击＝选中，不自动播（§4） */
      store.set({ ui: { selId: id } });
    });
    el.addEventListener('dblclick', () => {
      if (view === 'library') {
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
    let lp = 0;                                      /* 长按＝右键（§4 其他） */
    el.addEventListener('pointerdown', (e) => {
      if (e.button !== 0 || e.target.closest('.mini-act')) return;
      const x = e.clientX, y = e.clientY;
      lp = setTimeout(() => SW.menu.context(view, id, i, rectAt(x, y)), 500);
    });
    ['pointerup', 'pointercancel'].forEach((ev) => el.addEventListener(ev, () => clearTimeout(lp)));
    el.addEventListener('pointermove', (e) => { if (Math.abs(e.movementX) + Math.abs(e.movementY) > 6) clearTimeout(lp); });
  }
  function rectAt(x, y) { return { getBoundingClientRect: () => ({ left: x, top: y, right: x, bottom: y, width: 0, height: 0 }) }; }

  /* 拖行排序（§4：该行升 1px＋余行让位 fast180＋插入位 2px 橙横线） */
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
        const r = el.getBoundingClientRect();
        const above = ev.clientY < r.top + r.height / 2;
        const anchorIdx = rows.indexOf(el);
        const insertVis = anchorIdx + (above ? 0 : 1);
        targetIdx = insertVis;
        if (!line) { line = document.createElement('div'); line.className = 'drop-line'; body.appendChild(line); }
        const ref = rows[Math.min(insertVis, rows.length - 1)];
        const rr = ref.getBoundingClientRect(), br = body.getBoundingClientRect();
        line.style.top = (rr.top - br.top + body.scrollTop + (insertVis > anchorIdx ? rr.height : 0)) + 'px';
      };
      const up = () => {
        document.removeEventListener('pointermove', move);
        document.removeEventListener('pointerup', up);
        if (!dragging) return;
        el.classList.remove('dragging');
        body.classList.remove('reordering');
        if (line) { line.remove(); line = null; }
        const cur = store.get().queue.indexOf(el.dataset.id);
        let to = targetIdx > cur ? targetIdx - 1 : targetIdx;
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
    body.scrollTop = Math.max(0, top - h / 2 + 14);      /* 切歌 240ms 内定位（R05） */
  };

  U.setSort = function (key) {
    if (U.sort.key === key) U.sort.dir = -U.sort.dir;
    else { U.sort.key = key; U.sort.dir = 1; }
    U.renderRows();
    SW.toast('按' + SORTS[key] + (U.sort.dir > 0 ? '升序' : '降序') + '排列（R01 ②）', 'info', 2600);
  };

  /* 底部条：命中计数（§4 快速搜索） */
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
    $('quickLabel').style.display = s.ui.search ? 'none' : 'inline';
    void s;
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
  /** ⏏ 弹出＝清空队列（皮肤隐喻） */
  U.eject = function () { U.confirmClear(); };

  /* ============================ 歌词视图（R10：列表面板整列） ============================ */
  U.view = 'list';           // list | lyric（PLAYLIST ⇄ LYRICS）
  U.renderLyricCol = function () { U.renderLyricPane(); };
  U.renderLyricPane = function () {
    const s = store.get();
    const t = SW.player.current();
    const head = $('lqHead');
    const data = SW.lyric.for(t);
    const hasLrc = !!(data && !data.error);
    head.innerHTML = t
      ? '<span class="t">' + esc(t.title || t.file) + '</span>' +
        '<span>' + esc(t.artist || '未知') + (t.album ? ' · ' + esc(t.album) : '') + (t.year ? ' ' + t.year : '') + '</span>' +
        (hasLrc ? '' : '<span class="badge">' + SW.icon('text-cursor', { size: 10 }) + '无歌词</span>') +
        (data && data.error ? '<span class="badge b-warn">歌词无法解析</span>' : '') +
        '<span class="f">' + esc(t.file.replace(/\.[a-z0-9]+$/i, '')) + (hasLrc ? '.lrc' : '') + '</span>'
      : '<span class="t">未在播放</span><span class="f">—</span>';
    if (U.view === 'lyric') SW.lyric.render();
  };
  U.applyView = function () {
    const s = store.get();
    $('win').dataset.view = s.ui.page === 'settings' ? 'settings' : (U.view === 'lyric' ? 'lyric' : 'list');
    $('lhTitle').textContent = $('win').dataset.view === 'settings' ? 'SETTINGS' : (U.view === 'lyric' ? 'LYRICS' : 'PLAYLIST');
    if (U.view === 'lyric') SW.lyric.render();
    U.renderChrome();
  };
  U.toggleView = function () {
    const t = SW.player.current();
    const data = SW.lyric.for(t);
    const hasLrc = !!(data && !data.error);
    if (U.view === 'lyric') U.view = 'list';
    else {
      if (!hasLrc) { SW.toast('这首歌没有歌词 · 已留在 PLAYLIST（R10 ③）', 'info'); return; }
      U.view = 'lyric';
    }
    U.applyView();
  };
  /** F2 ＝ 列表面板显隐（§3.3 快捷键） */
  U.togglePanel = function () {
    const open = store.get().ui.panelOpen !== false;
    store.set({ ui: { panelOpen: !open } });
    U.renderChrome();
    SW.toast(open ? '列表面板已收起 → 396×228 仅 Now Playing（F2 / CLOSE）' : '列表面板已恢复（F2 / »）', 'info', 2600);
  };
  /** F1 ＝ 频谱 开/关/仅播放时（§3.3 快捷键） */
  U.toggleSpectrum = function () {
    const order = ['on', 'play', 'off'];
    const cur = store.get().settings.spectrum || 'on';
    const nx = order[(order.indexOf(cur) + 1) % 3];
    store.set({ settings: { spectrum: nx } });
    if (nx === 'off') SW.spec.stop(); else { SW.spec.start(); if (!store.get().ui.windowVisible) SW.spec.stop(); }
    U.renderSettings();
    SW.toast('频谱显示：' + ({ on: '常开', play: '仅播放时', off: '关闭（CPU ≤2%）' })[nx] + '（F1）', 'info', 2400);
  };
  /* 兼容旧调用点 */
  U.toggleLyric = function () { U.togglePanel(); };
  U.toggleSide = function () { U.toggleSpectrum(); };

  /* ============================ 播放器局部刷新 ============================ */
  U.renderPlayerChrome = function () {
    const s = store.get();
    $('win').dataset.playing = String(!!s.play.playing);
    U.renderStatus();
    U.renderLcd();
    U.renderTransport();
    U.renderVolume();
    U.renderProgress();
    U.renderMode();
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
    U.renderLcd();
    U.renderPlayerChrome();
    U.renderList();
    U.renderLyricPane();
    SW.spec.setTrack(SW.player.current());
    SW.player.recolor(opts);
  };

  /* ============================ 设置视图（方案 A，§3.3 / R13 五组全量） ============================ */
  const GROUPS = [
    { id: 'appearance', name: '外观', icon: 'palette' },
    { id: 'audio', name: '音频', icon: 'speaker' },
    { id: 'library', name: '音乐库', icon: 'folder' },
    { id: 'playback', name: '播放', icon: 'play' },
    { id: 'hotkeys', name: '快捷键', icon: 'keyboard' },
    { id: 'danger', name: '危险区', icon: 'alert' }
  ];

  U.renderSettings = function () {
    const s = store.get();
    const nav = $('setNav');
    nav.innerHTML = '<button type="button" class="sn-back" id="btnBackPlayer" title="返回列表面板">' + SW.icon('chevron-left', { size: 11 }) + '返回</button>' +
      GROUPS.map((g) => '<button type="button" data-g="' + g.id + '" aria-current="' + (s.ui.setGroup === g.id) + '" title="' + g.name + '">' +
        SW.icon(g.icon, { size: 11 }) + '<span>' + g.name + '</span></button>').join('');
    nav.querySelectorAll('button[data-g]').forEach((b) => { b.onclick = () => { store.set({ ui: { setGroup: b.dataset.g } }); U.renderSettings(); }; });
    const back = $('btnBackPlayer');
    if (back) back.onclick = () => U.goto('player');
    const body = $('setBody');
    body.innerHTML = GROUPS.map((g) => '<div class="set-group' + (s.ui.setGroup === g.id ? ' on' : '') + '" data-g="' + g.id + '">' + groupHtml(g.id) + '</div>').join('');
    bindSettings(body);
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

  function groupHtml(g) {
    const s = store.get();
    const st = s.settings;
    if (g === 'appearance') {
      return head('外观 · 皮肤') +
        row('皮肤主题', '暗金属·橙／浅铝·橙＝两套金属材质（🔴 C2）；屏区在任何材质下都是暗底', microSeg('theme', [['system', '跟随系统'], ['light', '浅铝'], ['dark', '暗金属']], st.theme)) +
        row('封面取色', '影响频谱色阶偏移（±18°）与封面内发光；关闭后使用中性皮肤与固定橙（§2.5）', sw('colorPick', st.colorPick)) +
        row('频谱', '常开／仅播放时／关闭（F1 同效；关闭后 CPU ≤2%）', microSeg('spectrum', [['on', '开'], ['play', '仅播放'], ['off', '关']], st.spectrum)) +
        row('LED 显示', '已播／剩余／总时长／自动轮播（点击 LED 屏同效，已持久化 R14）', microSeg('ledMode', [['elapsed', '已播'], ['remain', '剩余'], ['total', '总时长'], ['rotate', '轮播']], st.ledMode)) +
        row('交替行纹', '偶数条目 list.alt（§3.2）', sw('zebra', st.zebra)) +
        row('动效', '关闭后：频谱停帧、LED 直切、无 marquee（§4 其他）', sw('motion', st.motion));
    }
    if (g === 'audio') {
      const dev = SW.DEVICES.find((d) => d.id === st.device) || SW.DEVICES[0];
      const t = SW.player.current();
      const resampled = t ? (t.sr > dev.maxSr || t.bits > dev.maxBits || (!st.bitPerfect && (t.sr !== 48000 || t.bits > 24))) : false;
      const outSr = resampled ? Math.min(t ? t.sr : dev.maxSr, dev.maxSr) : (t ? t.sr : dev.maxSr);
      const outBits = resampled ? Math.min(t ? t.bits : dev.maxBits, dev.maxBits) : (t ? t.bits : dev.maxBits);
      return head('音频') +
        row('输出设备', '改动需重开输出（R07 ①）', sel('device', SW.DEVICES.map((d) => [d.id, d.name.split('（')[0]]), st.device) + '<span class="later">下次播放生效</span>') +
        row('实际协商', '被重采样时 LED 小屏转 warn（R06 ①）',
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
            '<button type="button" class="mini-act" data-fol="remove" title="移除文件夹">' + SW.icon('folder-x', { size: 12 }) + '</button></div>') +
        '</div>' +
        row('添加文件夹', '扫描 R08 支持格式并读取 R09 元数据（R01 ①）', '<button type="button" class="sbtn" data-act="add-folder">' + SW.icon('folder-plus', { size: 11 }) + '添加</button>') +
        row('重新扫描', '增量：文件消失标记失效，不产生重复（R01 ③④⑤）', '<button type="button" class="sbtn" data-act="rescan">' + SW.icon('refresh-cw', { size: 11 }) + '重扫</button>') +
        row('扫描结果', s.ui.scanResult ? esc(s.ui.scanResult.text) : '尚未在本轮扫描', '<span class="badge">' + SW.icon('info', { size: 10 }) + '边扫边显示</span>');
    }
    if (g === 'playback') {
      return head('播放') +
        row('默认播放模式', '重启后保持上次模式（R04 ③）', sel('defaultMode', SW.MODES.map((m) => [m.id, m.label]), st.defaultMode)) +
        row('启动自动续播', '从上次曲目与位置继续（R19 / R14 ①）', sw('resumeOnStart', st.resumeOnStart)) +
        row('关闭窗口时', '三种行为均可生效（R11 ③）', sel('closeBehavior', [['hide', '隐藏继续播'], ['tray', '最小化托盘'], ['quit', '退出应用']], st.closeBehavior)) +
        row('睡眠定时', '到点暂停或退出（R20）；托盘子菜单同效',
          (st.sleepMin && SW.sleep.remaining() > 0
            ? '<span class="badge b-warn">' + SW.icon('timer', { size: 10 }) + '剩 ' + SW.sleep.remainText() + '</span>'
            : sel('sleepMin', [[0, '关']].concat(SW.SLEEP_MIN.map((m) => [m, m + '分'])), st.sleepMin)) +
          microSeg('sleepAction', [['pause', '暂停'], ['quit', '退出']], st.sleepAction)) +
        row('自定义分钟', '内嵌数字行（15–600，步进 5）（R20 · C13）',
          '<input type="number" class="numinput" min="15" max="600" step="5" id="sleepCustom" value="' + (st.sleepMin || 30) + '" aria-label="自定义分钟">' +
          '<button type="button" class="sbtn" data-act="sleep-custom">启用</button>') +
        row('Linux 托盘退化', 'StatusNotifier 不可用 → 主窗顶 56px mini 条（澄清 4）', sw('linuxStatusNotifier', st.linuxStatusNotifier));
    }
    if (g === 'hotkeys') {
      const rows = SW.HOTKEYS.map((h) => {
        const cur = st.hotkeys[h.id] || h.key;
        const conflict = SW.keys.conflict && SW.keys.conflict.id === h.id;
        const recording = SW.keys.isRecording && SW.keys.recordTarget === h.id;
        return '<tr' + (conflict ? ' class="conflict"' : '') + '>' +
          '<td>' + esc(h.action) + '</td>' +
          '<td>' + (recording
            ? '<span class="kbd rec">按下组合键，Esc 取消</span>'
            : '<span class="kbd" tabindex="0" role="button" title="点击录入" data-rec="' + h.id + '">' + esc(cur) + '</span>') +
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
    if (g === 'danger') {
      return head('危险区') +
        row('重置全部设置', '恢复出厂设置；队列与播放位置不受影响（R13 ③）', '<button type="button" class="sbtn sbtn-danger" data-act="reset-settings">重置</button>') +
        row('重建数据库', '队列/位置/色板缓存清空，库可重扫恢复（R14 ②）', '<button type="button" class="sbtn sbtn-danger" data-act="rebuild-db">重建</button>');
    }
    return '';
  }
  function head(t) { return '<div class="set-h">' + t + '</div>'; }
  function khz(sr) { return (sr / 1000).toString().replace(/\.0$/, ''); }

  function bindSettings(body) {
    body.querySelectorAll('[data-sw]').forEach((b) => {
      b.onclick = () => {
        const k = b.dataset.sw;
        const cur = store.get().settings[k];
        store.set({ settings: { [k]: !cur } });
        if (k === 'colorPick') { SW.field.reset(); SW.player.recolor({ instant: true }); SW.toast(store.get().settings.colorPick ? '已启用封面取色（频谱色阶 + 封面内发光）' : '关闭后使用中性皮肤与固定橙（§2.5）', 'info'); }
        if (k === 'motion') { document.documentElement.dataset.motion = store.get().settings.motion ? 'on' : 'off'; }
        if (k === 'linuxStatusNotifier') U.renderMinibar();
        U.renderAll();
      };
    });
    body.querySelectorAll('[data-mseg]').forEach((box) => {
      box.querySelectorAll('button').forEach((b) => {
        b.onclick = () => {
          const k = box.dataset.mseg;
          const v = b.dataset.v;
          if (k === 'sleepAction') SW.sleep.setAction(v);
          else if (k === 'theme') { store.set({ settings: { theme: v } }); SW.system.applyTheme(); }
          else if (k === 'spectrum') { store.set({ settings: { spectrum: v } }); v === 'off' ? SW.spec.stop() : SW.spec.start(); }
          else if (k === 'ledMode') { store.set({ settings: { ledMode: v } }); SW.led.setMode(v); }
          else store.set({ settings: { [k]: v } });
          U.renderAll();
        };
      });
    });
    body.querySelectorAll('[data-sel]').forEach((se) => {
      se.onchange = () => {
        const k = se.dataset.sel;
        let v = se.value;
        if (k === 'buffer') { store.set({ settings: { buffer: +v } }); SW.toast('缓冲 ' + v + ' 帧 · 下次播放生效（R07 ②）', 'info'); U.renderSettings(); return; }
        if (k === 'sleepMin') { SW.sleep.set(+v); return; }
        if (k === 'device') { SW.system.changeDevice(v); return; }
        if (k === 'defaultMode') { store.set({ settings: { defaultMode: v } }); SW.player.setMode(v, { silent: true }); U.renderAll(); SW.toast('默认模式已设为「' + SW.MODES.find((m) => m.id === v).label + '」', 'info'); return; }
        if (k === 'closeBehavior') {
          if (v === 'quit') {
            SW.confirm({ title: '关闭窗口时退出应用？', body: '改为「退出应用」后，点 ✕ 会结束进程并停止播放（R11 ③）。确定切换吗？', ok: '改为退出' }).then((ok) => {
              if (!ok) { U.renderSettings(); return; }
              store.set({ settings: { closeBehavior: 'quit' } });
              SW.toast('关闭行为已改为「退出应用」', 'warn');
              U.renderSettings(); U.renderChrome();
            });
            return;
          }
          store.set({ settings: { closeBehavior: v } });
          SW.toast('关闭行为已设为「' + closeLabel(v) + '」（即时生效 R13 ①）', 'info');
        }
        U.renderSettings();
        U.renderAudioStatus();
      };
    });
    body.querySelectorAll('[data-rec]').forEach((k) => {
      k.onclick = () => SW.keys.startRecord(k.dataset.rec);
      k.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); SW.keys.startRecord(k.dataset.rec); } };
    });
    body.querySelectorAll('[data-hk-def]').forEach((b) => b.onclick = () => SW.keys.resetOne(b.dataset.hkDef));
    body.querySelectorAll('[data-media]').forEach((b) => b.onclick = () => SW.system.mediaKey(b.dataset.media));
    body.querySelectorAll('[data-act]').forEach((b) => {
      b.onclick = async () => {
        const a = b.dataset.act;
        if (a === 'add-folder') {
          if (store.get().settings.noFolder) { store.set({ settings: { noFolder: false } }); U.renderAll(); }
          store.set({ ui: { scanning: true } });
          U.renderChrome(); U.renderMeta();
          setTimeout(() => SW.library.finishScan(), 1800);
          SW.toast('已添加文件夹（模拟）：' + SW.MUSIC_FOLDER, 'info');
        } else if (a === 'rescan') SW.library.startScan();
        else if (a === 'hk-reset') SW.keys.resetAll();
        else if (a === 'sleep-custom') {
          const el = $('sleepCustom');
          const n = parseInt(el && el.value, 10);
          if (!n || n < 15 || n > 600) { SW.toast('请输入 15–600 的分钟数（步进 5）', 'warn'); return; }
          SW.sleep.set(n);
        } else if (a === 'reset-settings') {
          if (!await SW.confirm({ title: '重置全部设置？', body: '皮肤主题、音频、播放、快捷键恢复默认值（R13 ③）。', ok: '重置', danger: true })) return;
          store.resetSettings(); SW.system.applyTheme(); U.renderAll(); SW.toast('已重置全部设置', 'info');
        } else if (a === 'rebuild-db') {
          if (!await SW.confirm({ title: '重建数据库？', body: '模拟数据库损坏后自动重建（R14 ②）：队列、播放位置与色板缓存被清空，音乐库可重扫恢复。', ok: '重建数据库', danger: true })) return;
          store.rebuildDb(); store.clearPersist(); U.renderAll();
          SW.toast('数据库已重建（音乐库可重扫恢复）', 'warn');
        }
      };
    });
    const rmFol = body.querySelector('[data-fol="remove"]');
    if (rmFol) rmFol.onclick = async () => {
      if (!await SW.confirm({ title: '从音乐库移除文件夹？', body: '移除后其曲目从库中清除（R01 ③）；磁盘文件不会被删除。', ok: '移除', danger: true })) return;
      store.set({ settings: { noFolder: true } });
      SW.library.removeFolder();
    };
  }

  /* ============================ 视图切换（列表面板 ⇄ 设置） ============================ */
  U.goto = function (page) {
    store.set({ ui: { page: page, panelOpen: true } });
    if (page === 'settings') U.renderSettings();
    if (page === 'player') { U.renderList(); U.renderLyricPane(); }
    U.renderChrome();
  };
  /** 标题行 PLAYLIST ⇄ LYRICS（R10）；无歌词 → 回落并挂徽标 */
  U.swapListLyric = function () {
    if (store.get().ui.page === 'settings') { U.goto('player'); return; }
    U.toggleView();
  };

  /* ============================ mini 面板（§3.4 结构零改动 · 材质 rev.3） ============================ */
  U.renderMini = function () {
    const s = store.get();
    const el = $('mini');
    if (!el) return;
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
      '<div class="groove" id="miniProgress" role="slider" aria-label="进度" style="flex:1"><span class="g-fill" style="width:' + pos + '%"></span><span class="g-knob" style="left:' + pos + '%"></span><span class="g-tip">0:00</span></div>' +
      '<span>' + (t ? SW.fmtDur(t.dur) : '0:00') + '</span></div>' +
      '<div class="m-ctl">' +
      '<button type="button" class="rbtn" id="miniPrev" title="上一曲">' + SW.icon('chevrons-left', { size: 12 }) + '</button>' +
      '<button type="button" class="rbtn main" id="miniPlay" title="播放/暂停">' + SW.icon(s.play.playing ? 'pause' : 'play', { size: 14, fill: true }) + '</button>' +
      '<button type="button" class="rbtn" id="miniNext" title="下一曲">' + SW.icon('chevrons-right', { size: 12 }) + '</button>' +
      '<button type="button" class="rbtn ' + (m.id !== 'order' ? 'on' : '') + '" id="miniMode" title="播放模式：' + m.label + '">' + SW.icon(m.icon, { size: 12 }) + '</button>' +
      '<span class="mc-spacer"></span>' +
      '<button type="button" class="rbtn" id="miniVolIcon" title="静音/恢复">' + SW.icon(volIcon(s.play.volume, s.play.muted), { size: 12 }) + '</button>' +
      '<div class="groove m-vol" id="miniVolTrack" role="slider" aria-label="音量"><span class="g-fill" style="width:' + vol + '%"></span><span class="g-knob" style="left:' + vol + '%"></span></div>' +
      '</div>' +
      '<div class="m-foot">' +
      '<button type="button" class="sbtn" id="miniShow">' + SW.icon('window-restore', { size: 11 }) + '显示主界面</button>' +
      '<span class="mf-mode">' + m.label + (st_sleepOn(s) ? ' · 定时剩 ' + SW.sleep.remainText() : '') + '</span></div>';
    bindMini(el);
    U.placeMini();
  };
  function st_sleepOn(s) { return s.settings.sleepMin && SW.sleep.remaining() > 0; }
  function volIcon(v, muted) { if (muted || v === 0) return 'volume-x'; if (v < 34) return 'volume-1'; return 'volume-2'; }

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
      el.style.top = '34px'; el.style.bottom = 'auto';
    }
  };

  function cycleMode() {
    const cur = store.get().play.mode;
    const i = SW.MODES.findIndex((m) => m.id === cur);
    SW.player.setMode(SW.MODES[(i + 1) % SW.MODES.length].id);
    U.swapModeAnim();
  }

  /* Linux 无 StatusNotifier 退化：主窗顶 56px mini 条 */
  U.renderMinibar = function () {
    const s = store.get();
    const el = $('minibar');
    if (!el) return;
    const show = s.ui.os === 'linux' && s.settings.linuxStatusNotifier === false && s.ui.windowVisible;
    el.classList.toggle('on', show);
    if (!show) { el.innerHTML = ''; return; }
    const t = SW.player.current();
    const pos = t ? Math.min(100, (s.play.pos / t.dur) * 100) : 0;
    const vol = s.play.muted ? 0 : s.play.volume;
    const m = SW.MODES.find((x) => x.id === s.play.mode) || SW.MODES[0];
    el.innerHTML =
      '<div class="mb-cover">' + (t && t.art ? '<img src="' + esc(SW.artUrl(t.art)) + '" alt="">' : '') + '</div>' +
      '<div class="mb-text"><span class="t">' + esc(t ? (t.title || t.file) : '未在播放') + '</span><span class="s">' + esc(t && t.artist ? t.artist : 'StatusNotifier 不可用 · 已退化为悬浮 mini 条') + '</span></div>' +
      '<button type="button" class="rbtn" id="mbPrev">' + SW.icon('skip-back', { size: 10 }) + '</button>' +
      '<button type="button" class="rbtn" id="mbPlay">' + SW.icon(s.play.playing ? 'pause' : 'play', { size: 11, fill: true }) + '</button>' +
      '<button type="button" class="rbtn" id="mbNext">' + SW.icon('skip-forward', { size: 10 }) + '</button>' +
      '<button type="button" class="rbtn ' + (m.id !== 'order' ? 'on' : '') + '" id="mbMode" title="播放模式">' + SW.icon(m.icon, { size: 10 }) + '</button>' +
      '<div class="groove mb-prog" id="mbProgress"><span class="g-fill" style="width:' + pos + '%"></span><span class="g-knob" style="left:' + pos + '%"></span></div>' +
      '<button type="button" class="rbtn" id="mbVol">' + SW.icon(volIcon(s.play.volume, s.play.muted), { size: 10 }) + '</button>' +
      '<div class="groove" id="mbVolTrack" style="width:70px"><span class="g-fill" style="width:' + vol + '%"></span><span class="g-knob" style="left:' + vol + '%"></span></div>';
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
    U.renderLcd();
  };

  /* ============================ 凹槽交互（进度 / 音量，rev.3 分段凹槽） ============================ */
  function bindGroove(el, kind) {
    if (!el || el.dataset.bound) return;
    el.dataset.bound = '1';
    const ratio = (x) => { const r = el.getBoundingClientRect(); return Math.max(0, Math.min(1, (x - r.left) / r.width)); };
    const paint = (p) => {
      const t = SW.player.current();
      const f = el.querySelector('.g-fill'), k = el.querySelector('.g-knob'), tip = el.querySelector('.g-tip');
      const v = kind === 'volume' ? p * 100 : p * 100;
      if (f) f.style.width = v + '%';
      if (k) k.style.left = v + '%';
      if (tip) tip.textContent = SW.fmtDur(p * (t ? t.dur : 0));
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
      SW.player.setVolume(store.get().play.volume + (e.deltaY < 0 ? 5 : -5));      /* 滚轮 ±5 */
      U.renderMini();
    }, { passive: false });
  }
  U.bindGroove = bindGroove;

  /* 主面板进度 / 音量（分段凹槽件，非 .groove 结构，单独绑定） */
  function bindSegTrack(el, fillSel, knobSel, tipSel, kind) {
    if (!el || el.dataset.bound) return;
    el.dataset.bound = '1';
    const ratio = (x) => { const r = el.getBoundingClientRect(); return Math.max(0, Math.min(1, (x - r.left) / r.width)); };
    const paint = (p) => {
      const f = $(fillSel), k = knobSel && $(knobSel), tip = tipSel && $(tipSel);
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
    bindSegTrack($('progress'), 'progressFill', 'progressKnob', 'progressTip', 'progress');
    bindSegTrack($('volBar'), 'volFill', null, null, 'volume');
  };
  /* 兼容旧调用点 */
  U.bindProgressTrack = function (el) { if (el) bindGroove(el, 'progress'); };
  U.bindVolumeTrack = function (el) { if (el) bindGroove(el, 'volume'); };
  U.toggleVolPop = function () { SW.player.toggleMute(); };
  U.renderVolPop = function () {};

  /* ============================ 取色链路自检面板（原型工具，非应用 UI） ============================ */
  U.renderFieldInfo = function () {
    const p = $('fieldPanel');
    if (!p) return;
    const s = store.get();
    const st = SW.field.stat || {};
    const gi = SW.field.guardInfo || {};
    const shift = SW.field.specShift();
    const row2 = (k, v) => '<div class="kvrow"><span class="k">' + k + '</span><span class="v">' + v + '</span></div>';
    p.innerHTML =
      '<div class="kd-h">' + SW.icon('palette', { size: 14 }) + '封面取色链路（rev.3 §2.5 · 落点已改：频谱 ±18° + 封面内发光）</div>' +
      '<div class="kv">' +
      row2('输入', '降采样 64×64（' + (s.settings.colorPick ? '真实像素' : '已关闭') + '）') +
      row2('主色 H₀', st.hue != null ? st.hue + '° · ' + (st.primaryHex || '') : (st.cache ? '缓存' : '—')) +
      row2('过滤后像素', (st.filtered != null ? st.filtered : '—') + ' / ' + (st.total || 4096) + '（步 1）') +
      row2('MMCQ 色箱', (st.boxes || 0) + ' 个 → 取前 5（步 2–3）') +
      row2('缓存', st.cache || '—') +
      row2('MD5 摘要', st.digest ? '<code style="font-size:10px">' + st.digest.slice(0, 16) + '…</code>' : '—') +
      row2('频谱色阶偏移', (shift ? (shift > 0 ? '+' : '') + shift.toFixed(1) + '°（clamp ±18）' : '不偏移（H₀ 落橙区 15–45° 或取色关）')) +
      row2('WCAG 守卫', gi.ok === undefined ? '—' : (gi.ok ? '达标' : '不达 → 回固定橙') +
        (gi.lcd != null ? '<br><span style="color:var(--text-tertiary)">accent∷lcd ' + gi.lcd.toFixed(2) + ':1 · ∷list ' + gi.list.toFixed(2) + ':1（需 ≥3:1）</span>' : '')) +
      row2('rev.3 落点', 'accent→频谱色阶偏移＋标题条下沿 1px 发光线；field.glow→封面 8px 内发光 α.20；palette→行首 ●；<b>field.a/b 铺底作废（🔴 C4）</b>') +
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

  /* ============================ 快捷键演示面板（R16） ============================ */
  U.renderKeysPanel = function () {
    const p = $('keysPanel');
    if (!p) return;
    const list = [
      ['Space', '播放 / 暂停'], ['⌥← / →', '上一曲 / 下一曲'], ['← / →', 'seek ∓5s'],
      ['+ / −', '音量 ±5'], ['M', '静音'], ['F1', '频谱 开/仅播放/关'], ['F2', '列表面板显隐'], ['⌘F', '快速搜索']
    ];
    $('kdHead').innerHTML = SW.icon('keyboard', { size: 14 }) + '键盘快捷键（R16 全局生效 · rev.3 口径）';
    $('kdList').innerHTML = list.map((r) => '<span class="kbd">' + r[0] + '</span><span>' + r[1] + '</span>').join('');
    const last = SW.keys.last;
    $('kdLast').innerHTML = last
      ? '<span class="kbd">' + esc(last.combo) + '</span><span>→ ' + esc(last.label) + '</span>' +
        '<span style="margin-left:auto;color:var(--text-tertiary);font-size:var(--fs-screen)">' + new Date(last.at).toLocaleTimeString('zh-CN', { hour12: false }) + '</span>'
      : '<span style="color:var(--text-tertiary)">在页面任意处按键即可触发；自定义与冲突提示见 设置·快捷键</span>';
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
      U.renderLcd();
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
      U.renderChrome(); U.renderMeta();
      const iv = setInterval(() => {
        const p = store.get().ui.scanPct + 8 + Math.random() * 9;
        if (p >= 100) { clearInterval(iv); SW.library.finishScan(); return; }
        store.set({ ui: { scanPct: p } });
        U.renderMeta();
        $('tbScan').innerHTML = SW.icon('refresh-cw', { size: 11 }) + '正在索引… ' + Math.round(p) + '%';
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
